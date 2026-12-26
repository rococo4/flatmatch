// Package people — лента и всё, что бывает между двумя людьми.
package people

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/stations"
)

const feedSize = 20

type Users interface {
	ByID(ctx context.Context, id uuid.UUID) (entity.User, error)
	ByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]entity.User, error)
	Listed(ctx context.Context, viewer entity.User, id uuid.UUID) (bool, error)
	Feed(ctx context.Context, viewer entity.User, q entity.FeedQuery) ([]entity.User, error)
}

type Pairs interface {
	Pass(ctx context.Context, userID, targetID uuid.UUID) error
	ClearPasses(ctx context.Context, userID uuid.UUID) error
	Respond(ctx context.Context, from, to uuid.UUID, message string) (state entity.State, changed bool, err error)
	Accept(ctx context.Context, me, from uuid.UUID) (bool, error)
	Close(ctx context.Context, me, peer uuid.UUID) (bool, error)
	Withdraw(ctx context.Context, me, peer uuid.UUID) (bool, error)
	Between(ctx context.Context, a, b uuid.UUID) (entity.Response, error)
	List(ctx context.Context, me uuid.UUID) ([]entity.Response, error)
}

type Outbox interface {
	Add(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error
	AddFirst(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error
}

// Card — человек глазами другого.
type Card struct {
	User    entity.User
	State   entity.State
	Message string // что написал откликнувшийся
	At      time.Time
}

type Service struct {
	users  Users
	pairs  Pairs
	outbox Outbox
	log    *slog.Logger
}

func New(users Users, pairs Pairs, outbox Outbox, log *slog.Logger) *Service {
	return &Service{users: users, pairs: pairs, outbox: outbox, log: log}
}

// Feed возвращает ленту. skipped — она пуста, но есть кого показать ещё раз.
func (s *Service) Feed(ctx context.Context, me entity.User) (found []entity.User, skipped bool, err error) {
	if !me.Joined {
		return nil, false, entity.ErrNotJoined
	}
	found, err = s.feed(ctx, me, entity.FeedQuery{Limit: feedSize})
	if err != nil || len(found) > 0 {
		return found, false, err
	}
	again, err := s.feed(ctx, me, entity.FeedQuery{Skipped: true, Limit: 1})
	return nil, len(again) > 0, err
}

func (s *Service) ShowSkipped(ctx context.Context, me entity.User) error {
	return s.pairs.ClearPasses(ctx, me.ID)
}

// Newcomer — лучший из тех, кто появился после since; false — никого.
func (s *Service) Newcomer(ctx context.Context, me entity.User, since time.Time) (entity.User, bool, error) {
	found, err := s.feed(ctx, me, entity.FeedQuery{Since: since, Limit: 1})
	if err != nil || len(found) == 0 {
		return entity.User{}, false, err
	}
	return found[0], true, nil
}

func (s *Service) feed(ctx context.Context, me entity.User, q entity.FeedQuery) ([]entity.User, error) {
	q.Stations = stations.In(me.Search.Okrugs)
	if me.Home != nil {
		q.Okrugs = stations.Okrugs(me.Home.Station)
	}
	return s.users.Feed(ctx, me, q)
}

// Card открывает человека, если он в поиске или между вами уже есть отклик.
// Порядок важен: отклик, пришедший между двумя запросами, найдёт второй.
func (s *Service) Card(ctx context.Context, me entity.User, id uuid.UUID) (Card, error) {
	listed, err := s.users.Listed(ctx, me, id)
	if err != nil {
		return Card{}, err
	}
	var resp entity.Response
	if !listed {
		if resp, err = s.pairs.Between(ctx, me.ID, id); err != nil {
			return Card{}, err
		}
	}
	u, err := s.users.ByID(ctx, id)
	switch {
	case err != nil:
		return Card{}, err
	case u.Banned:
		return Card{}, entity.ErrNotFound
	case listed:
		return Card{User: u, State: entity.StateNone}, nil
	default:
		return newCard(u, resp, me.ID), nil
	}
}

func (s *Service) Pass(ctx context.Context, me entity.User, id uuid.UUID) error {
	if _, err := s.Card(ctx, me, id); err != nil {
		return err
	}
	return s.pairs.Pass(ctx, me.ID, id)
}

func (s *Service) Respond(ctx context.Context, me entity.User, id uuid.UUID, message string) (entity.State, error) {
	if !me.Joined {
		return entity.StateNone, entity.ErrNotJoined
	}
	message = strings.TrimSpace(message)
	if utf8.RuneCountInString(message) > entity.MessageMaxLen {
		return entity.StateNone, &entity.InvalidError{Fields: []string{"message"}}
	}
	if _, err := s.Card(ctx, me, id); err != nil {
		return entity.StateNone, err
	}

	state, changed, err := s.pairs.Respond(ctx, me.ID, id, message)
	if err != nil || !changed {
		return state, err
	}
	if state == entity.StateMatch {
		s.announceMatch(ctx, me.ID, id)
		return state, nil
	}
	s.queued(s.outbox.Add(ctx, id, entity.EventResponse, me.ID))
	s.queued(s.outbox.AddFirst(ctx, me.ID, entity.EventFirstResponse, id))
	return state, nil
}

// Accept соглашается на отклик. Повторное согласие — не ошибка.
func (s *Service) Accept(ctx context.Context, me entity.User, id uuid.UUID) error {
	card, err := s.Card(ctx, me, id)
	if err != nil {
		return err
	}
	if card.State == entity.StateMatch {
		return nil
	}
	accepted, err := s.pairs.Accept(ctx, me.ID, id)
	if err != nil {
		return err
	}
	if !accepted {
		return entity.ErrNotFound
	}
	s.announceMatch(ctx, me.ID, id)
	return nil
}

// Remove прекращает отношения: забирает свой отклик, отказывает на чужой или
// удаляет мэтч. Второму об этом не пишем.
func (s *Service) Remove(ctx context.Context, me entity.User, id uuid.UUID) error {
	for _, remove := range []func(context.Context, uuid.UUID, uuid.UUID) (bool, error){s.pairs.Withdraw, s.pairs.Close} {
		if done, err := remove(ctx, me.ID, id); err != nil || done {
			return err
		}
	}
	return entity.ErrNotFound
}

// Responses — живые отклики и мэтчи, свежие сверху.
func (s *Service) Responses(ctx context.Context, me entity.User) ([]Card, error) {
	list, err := s.pairs.List(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, r := range list {
		ids = append(ids, peer(r, me.ID))
	}
	users, err := s.users.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	cards := make([]Card, 0, len(list))
	for _, r := range list {
		if u, ok := users[peer(r, me.ID)]; ok {
			cards = append(cards, newCard(u, r, me.ID))
		}
	}
	return cards, nil
}

func (s *Service) announceMatch(ctx context.Context, a, b uuid.UUID) {
	s.queued(s.outbox.Add(ctx, a, entity.EventMatched, b))
	s.queued(s.outbox.Add(ctx, b, entity.EventMatched, a))
}

// queued: отклик уже сохранён и виден в приложении, без сообщения бота он не
// становится ошибкой.
func (s *Service) queued(err error) {
	if err != nil {
		s.log.Warn("queue a bot message", "error", err)
	}
}

func newCard(u entity.User, r entity.Response, me uuid.UUID) Card {
	return Card{User: u, State: r.StateFor(me), Message: r.Message, At: r.CreatedAt}
}

func peer(r entity.Response, me uuid.UUID) uuid.UUID {
	if r.FromID == me {
		return r.ToID
	}
	return r.FromID
}
