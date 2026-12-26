// Package bot — всё, что Flat Match говорит в чате: приветствие, сообщения об
// откликах, ответы на кнопки и карточки для модератора.
package bot

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/service/people"
	"flatmatch/api/internal/tgbot"
)

//go:embed start.jpg
var startPhoto []byte

type Telegram interface {
	Send(ctx context.Context, m tgbot.Outgoing) error
	SetButtons(ctx context.Context, m tgbot.Message, buttons []tgbot.Button) error
	AnswerCallback(ctx context.Context, id, text string) error
}

type Users interface {
	ByID(ctx context.Context, id uuid.UUID) (entity.User, error)
	ByTelegramID(ctx context.Context, tgID int64) (entity.User, error)
	SaveShown(ctx context.Context, id uuid.UUID, shown bool) error
	SaveBanned(ctx context.Context, id uuid.UUID, banned bool) error
	SavePushBlocked(ctx context.Context, id uuid.UUID, blocked bool) error
	Away(ctx context.Context) (map[uuid.UUID]time.Time, error)
}

type People interface {
	Card(ctx context.Context, me entity.User, id uuid.UUID) (people.Card, error)
	Accept(ctx context.Context, me entity.User, id uuid.UUID) error
	Remove(ctx context.Context, me entity.User, id uuid.UUID) error
	Newcomer(ctx context.Context, me entity.User, since time.Time) (entity.User, bool, error)
}

type Outbox interface {
	Add(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error
	AskStale(ctx context.Context) error
	Pending(ctx context.Context, limit int) ([]entity.Event, error)
	Done(ctx context.Context, id int64) error
}

type Photos interface {
	Read(key string) ([]byte, error)
}

type Service struct {
	telegram      Telegram
	users         Users
	people        People
	outbox        Outbox
	photos        Photos
	appURL        string
	moderatorChat int64
	log           *slog.Logger
}

func New(telegram Telegram, users Users, people People, outbox Outbox, photos Photos,
	appURL string, moderatorChat int64, log *slog.Logger,
) *Service {
	return &Service{telegram: telegram, users: users, people: people, outbox: outbox, photos: photos,
		appURL: appURL, moderatorChat: moderatorChat, log: log}
}

// Handle отвечает на одно обновление из Telegram.
func (s *Service) Handle(ctx context.Context, u tgbot.Update) {
	var err error
	switch {
	case u.Callback != nil && u.Callback.Message != nil:
		err = s.answer(ctx, *u.Callback)
	case u.Message != nil && u.Message.Chat.Type == "private":
		err = s.greet(ctx, u.Message.Chat.ID)
	}
	if err != nil {
		s.log.Error("handle a Telegram update", "update", u.ID, "error", err)
	}
}

// greet отвечает на любое сообщение: других команд у бота нет.
func (s *Service) greet(ctx context.Context, chatID int64) error {
	u, err := s.users.ByTelegramID(ctx, chatID)
	if err == nil {
		err = s.users.SavePushBlocked(ctx, u.ID, false) // пишет сам — значит, разблокировал
	}
	if err != nil && !errors.Is(err, entity.ErrNotFound) {
		return err
	}
	return s.telegram.Send(ctx, tgbot.Outgoing{
		ChatID: chatID, Photo: startPhoto, HTML: greeting, Buttons: s.open("Начать", ""),
	})
}

// Кнопки под сообщениями: «действие» или «действие:<id человека>».
const (
	actAccept  = "yes"
	actDecline = "no"
	actSearch  = "search"
	actFound   = "found"
	actBan     = "ban"
	actUnban   = "unban"
)

func (s *Service) answer(ctx context.Context, c tgbot.Callback) error {
	action, rawID, _ := strings.Cut(c.Data, ":")
	id, _ := uuid.Parse(rawID) // без id останется uuid.Nil, такого человека нет

	var (
		reply string
		next  []tgbot.Button
		err   error
	)
	if action == actBan || action == actUnban {
		if c.Message.Chat.ID != s.moderatorChat {
			return nil
		}
		reply, next, err = s.moderate(ctx, id, action == actBan)
	} else {
		var me entity.User
		if me, err = s.users.ByTelegramID(ctx, c.From.ID); err == nil {
			reply, err = s.act(ctx, me, action, id)
		}
	}
	if err != nil {
		return errors.Join(err, s.telegram.AnswerCallback(ctx, c.ID, "Не вышло, попробуй ещё раз"))
	}
	return errors.Join(s.telegram.AnswerCallback(ctx, c.ID, reply), s.telegram.SetButtons(ctx, *c.Message, next))
}

func (s *Service) act(ctx context.Context, me entity.User, action string, id uuid.UUID) (string, error) {
	var (
		reply string
		err   error
	)
	switch action {
	case actAccept:
		err = s.people.Accept(ctx, me, id)
	case actDecline:
		reply, err = "Скрыл на неделю", s.people.Remove(ctx, me, id)
	case actSearch:
		reply, err = "Ищем дальше", s.users.SaveShown(ctx, me.ID, true)
	case actFound:
		reply, err = "Поздравляю! Карточку спрятал", s.users.SaveShown(ctx, me.ID, false)
	}
	if errors.Is(err, entity.ErrNotFound) {
		return "Отклика уже нет", nil
	}
	return reply, err
}

func (s *Service) moderate(ctx context.Context, id uuid.UUID, ban bool) (string, []tgbot.Button, error) {
	if err := s.users.SaveBanned(ctx, id, ban); err != nil {
		return "", nil, err
	}
	if ban {
		return "Забанен", []tgbot.Button{{Text: "Разбанить", Data: actUnban + ":" + id.String()}}, nil
	}
	return "Разбанен", banButton(id), nil
}

func banButton(id uuid.UUID) []tgbot.Button {
	return []tgbot.Button{{Text: "Забанить", Data: actBan + ":" + id.String()}}
}

// open — кнопка, которая открывает приложение на нужном человеке.
func (s *Service) open(text, param string) []tgbot.Button {
	link := s.appURL
	if param != "" {
		link += "?startapp=" + url.QueryEscape(param)
	}
	return []tgbot.Button{{Text: text, Web: &tgbot.WebApp{URL: link}}}
}
