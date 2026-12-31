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

type message struct {
	tgbot.Outgoing
	album [][]byte
}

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
			err = s.send(ctx, e.ID, msg)
		}
		switch {
		case err == nil:
			s.meter.Message(e.Type, "sent")
		case errors.Is(err, entity.ErrNotFound):
			if err := s.outbox.Drop(ctx, e.ID); err != nil {
				log.Error("forget an outdated message", "error", err)
				return
			}
			continue
		case e.Type != entity.EventReview && tgbot.Unreachable(err):
			log.Info("the bot is blocked by this user")
			s.meter.Message(e.Type, "blocked")
			if err := s.users.SavePushBlocked(ctx, e.UserID, true); err != nil {
				log.Error("remember the block", "error", err)
				return
			}
			continue
		case e.Type != entity.EventReview && tgbot.Hopeless(err):
			log.Error("Telegram refused the message, dropping it", "error", err)
			s.meter.Message(e.Type, "refused")
		default:
			log.Warn("could not deliver, will retry", "error", err)
			s.meter.Message(e.Type, "retry")
			return
		}
		if err := s.outbox.Done(ctx, e.ID); err != nil {
			log.Error("mark the message done", "error", err)
			return
		}
	}
}

func (s *Service) send(ctx context.Context, event int64, m message) error {
	if len(m.album) > 0 && s.albumSent != event {
		if err := s.telegram.SendAlbum(ctx, m.ChatID, m.album); err != nil {
			if !tgbot.Hopeless(err) {
				return err
			}
			s.log.Warn("send the photos of a home", "error", err)
			m.HTML += "\n\n" + albumLost
		} else {
			s.albumSent = event
		}
	}
	err := s.telegram.Send(ctx, m.Outgoing)
	if m.Photo != nil && tgbot.Hopeless(err) && !tgbot.Unreachable(err) {
		s.log.Warn("send a message without its photo", "error", err)
		m.Photo = nil
		err = s.telegram.Send(ctx, m.Outgoing)
	}
	return err
}

func (s *Service) compose(ctx context.Context, e entity.Event) (message, error) {
	me, err := s.users.ByID(ctx, e.UserID)
	if err != nil {
		return message{}, err
	}
	if e.Type == entity.EventReview {
		return s.review(me)
	}

	card, err := s.people.Card(ctx, me, e.PeerID)
	if err != nil {
		return message{}, err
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
		return message{}, fmt.Errorf("%s is out of date: %w", e.Type, entity.ErrNotFound)
	}
	return message{Outgoing: msg}, nil
}

func (s *Service) review(u entity.User) (message, error) {
	if s.moderatorChat == 0 {
		return message{}, fmt.Errorf("no moderator chat: %w", entity.ErrNotFound)
	}
	msg := message{Outgoing: tgbot.Outgoing{
		ChatID: s.moderatorChat, HTML: reviewCard(u), Photo: s.photo(u.PhotoKey), Buttons: banButton(u.ID),
	}}
	if u.Home != nil {
		for _, key := range u.Home.PhotoKeys {
			if image := s.photo(key); image != nil {
				msg.album = append(msg.album, image)
			}
		}
	}
	return msg, nil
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
