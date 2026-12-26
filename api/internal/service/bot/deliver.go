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

const batch = 100

func (s *Service) Run(ctx context.Context, tick time.Duration) {
	for ctx.Err() == nil {
		s.Deliver(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(tick):
		}
	}
}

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
				return
			}
			continue
		case tgbot.Hopeless(err):
			log.Error("Telegram refused the message, dropping it", "error", err)
		default:
			log.Warn("could not deliver, will retry", "error", err)
			return
		}
		if err := s.outbox.Done(ctx, e.ID); err != nil {
			log.Error("mark the message done", "error", err)
			return
		}
	}
}

func (s *Service) compose(ctx context.Context, e entity.Event) (tgbot.Outgoing, error) {
	me, err := s.users.ByID(ctx, e.UserID)
	if err != nil {
		return tgbot.Outgoing{}, err
	}
	if e.Type == entity.EventReview {
		return s.review(me)
	}

	card, err := s.people.Card(ctx, me, e.PeerID)
	if err != nil {
		return tgbot.Outgoing{}, err
	}
	peer, msg := card.User, tgbot.Outgoing{ChatID: me.TelegramID}
	switch {
	case e.Type == entity.EventMatched && card.State == entity.StateMatch:
		name := ru.Decline(peer.Name, peer.About.Gender == entity.Female)
		msg.HTML = matched(name.Ins, peer.TelegramID)
		msg.Buttons = s.open("Открыть", personLink(peer.ID))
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
		return nil
	}
	return image
}

func personLink(id uuid.UUID) string { return "p_" + id.String() }
