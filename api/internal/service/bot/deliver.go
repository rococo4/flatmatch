package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/ru"
	"flatmatch/api/internal/tgbot"
)

const (
	batch     = 100
	scanEvery = time.Hour
)

// Run рассылает очередь каждые tick и раз в час ищет, кому написать самому.
func (s *Service) Run(ctx context.Context, tick time.Duration) {
	var lastScan time.Time
	for ctx.Err() == nil {
		if time.Since(lastScan) >= scanEvery {
			lastScan = time.Now()
			s.Scan(ctx)
		}
		s.Deliver(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(tick):
		}
	}
}

// Scan ставит в очередь то, что происходит само: вопрос пропавшим и нового
// человека тем, кто сегодня не заходил.
func (s *Service) Scan(ctx context.Context) {
	if err := s.outbox.AskStale(ctx); err != nil {
		s.log.Error("ask the silent", "error", err)
	}
	away, err := s.users.Away(ctx)
	if err != nil {
		s.log.Error("find who to offer a new person", "error", err)
		return
	}
	for id, seen := range away {
		if err := s.offer(ctx, id, seen); err != nil {
			s.log.Error("offer a new person", "user", id, "error", err)
		}
	}
}

func (s *Service) offer(ctx context.Context, id uuid.UUID, since time.Time) error {
	me, err := s.users.ByID(ctx, id)
	if err != nil {
		return err
	}
	found, ok, err := s.people.Newcomer(ctx, me, since)
	if err != nil || !ok {
		return err
	}
	return s.outbox.Add(ctx, id, entity.EventNewPerson, found.ID)
}

// Deliver отправляет очередь. Что устарело, пока ждало, молча пропускает.
func (s *Service) Deliver(ctx context.Context) {
	events, err := s.outbox.Pending(ctx, batch)
	if err != nil {
		s.log.Error("read the outbox", "error", err)
		return
	}
	for _, e := range events {
		log := s.log.With("event", e.ID, "type", e.Type, "user", e.UserID)
		msg, err := s.compose(ctx, e)
		if err == nil {
			err = s.telegram.Send(ctx, msg)
		}
		switch {
		case err == nil, errors.Is(err, entity.ErrNotFound):
		case tgbot.Unreachable(err) && e.Type != entity.EventReview:
			log.Info("the bot is blocked by this user")
			if err := s.users.SavePushBlocked(ctx, e.UserID, true); err != nil {
				log.Error("remember the block", "error", err)
			}
		case tgbot.Hopeless(err):
			log.Error("Telegram refused the message, dropping it", "error", err)
		default: // сеть, база или 429: попробуем на следующем круге
			log.Warn("could not deliver, will retry", "error", err)
			return
		}
		if err := s.outbox.Done(ctx, e.ID); err != nil {
			log.Error("mark the message done", "error", err)
			return
		}
	}
}

// compose собирает сообщение. ErrNotFound — говорить уже не о чем.
func (s *Service) compose(ctx context.Context, e entity.Event) (tgbot.Outgoing, error) {
	me, err := s.users.ByID(ctx, e.UserID)
	if err != nil {
		return tgbot.Outgoing{}, err
	}
	switch e.Type {
	case entity.EventReview:
		return s.review(me)
	case entity.EventHomeAdded:
		if me.Home == nil {
			return tgbot.Outgoing{}, fmt.Errorf("the home is gone: %w", entity.ErrNotFound)
		}
		return tgbot.Outgoing{ChatID: me.TelegramID, HTML: homeAdded(*me.Home)}, nil
	case entity.EventStillSearching:
		return tgbot.Outgoing{ChatID: me.TelegramID, HTML: stillSearching, Buttons: []tgbot.Button{
			{Text: "Да, ищу", Data: actSearch}, {Text: "Нашёл", Data: actFound},
		}}, nil
	}

	card, err := s.people.Card(ctx, me, e.PeerID)
	if err != nil {
		return tgbot.Outgoing{}, err
	}
	peer, msg := card.User, tgbot.Outgoing{ChatID: me.TelegramID}
	name := ru.Decline(peer.Name, peer.About.Gender == entity.Female)
	switch {
	case e.Type == entity.EventFirstResponse && card.State == entity.StateWaiting:
		msg.HTML = firstResponse(name)
	case e.Type == entity.EventMatched && card.State == entity.StateMatch:
		msg.HTML = matched(name, peer.TelegramID)
		msg.Buttons = s.open("Открыть", personLink(peer.ID))
	case e.Type == entity.EventNewPerson && card.State == entity.StateNone:
		msg.HTML = newPerson(peer)
		msg.Buttons = s.open("Посмотреть", personLink(peer.ID))
		msg.Photo = s.photo(peer.PhotoKey)
	case e.Type == entity.EventResponse && card.State == entity.StateIncoming:
		msg.HTML = response(peer, card.Message)
		msg.Buttons = []tgbot.Button{
			{Text: "Не подходит", Data: actDecline + ":" + peer.ID.String()},
			{Text: "Познакомиться", Data: actAccept + ":" + peer.ID.String()},
		}
		msg.Photo = s.photo(peer.PhotoKey)
	default:
		return tgbot.Outgoing{}, fmt.Errorf("%s is out of date: %w", e.Type, entity.ErrNotFound)
	}
	return msg, nil
}

// review — карточка модератору. Анкета уже видна всем, решать надо, только если
// с ней что-то не так.
func (s *Service) review(u entity.User) (tgbot.Outgoing, error) {
	if s.moderatorChat == 0 {
		return tgbot.Outgoing{}, fmt.Errorf("no moderator chat: %w", entity.ErrNotFound)
	}
	return tgbot.Outgoing{
		ChatID: s.moderatorChat, HTML: reviewCard(u), Photo: s.photo(u.PhotoKey), Buttons: banButton(u.ID),
	}, nil
}

func (s *Service) photo(key string) []byte {
	image, err := s.photos.Read(key)
	if err != nil {
		s.log.Warn("read a photo for a message", "key", key, "error", err)
		return nil // уйдёт текстом
	}
	return image
}

func personLink(id uuid.UUID) string { return "p_" + id.String() }
