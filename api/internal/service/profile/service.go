// Package profile — всё, что человек рассказывает о себе.
package profile

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/stations"
)

const importTimeout = 5 * time.Second

type Users interface {
	ByID(ctx context.Context, id uuid.UUID) (entity.User, error)
	SaveAbout(ctx context.Context, id uuid.UUID, a entity.About) error
	SavePhoto(ctx context.Context, id uuid.UUID, key string) error
	SaveLife(ctx context.Context, id uuid.UUID, l entity.Life) error
	SaveSearch(ctx context.Context, id uuid.UUID, s entity.Search) error
	SaveShown(ctx context.Context, id uuid.UUID, shown bool) error
	SaveSource(ctx context.Context, id uuid.UUID, source string) error
	SaveHome(ctx context.Context, id uuid.UUID, h entity.Home) (added bool, err error)
	DeleteHome(ctx context.Context, id uuid.UUID) error
}

type Outbox interface {
	Add(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error
	AddReview(ctx context.Context, userID uuid.UUID) error
}

type Photos interface {
	Save(owner uuid.UUID, image []byte) (key string, err error)
	Delete(key string) error
}

type Telegram interface {
	ProfilePhoto(ctx context.Context, userID int64) ([]byte, error)
}

type Service struct {
	users    Users
	outbox   Outbox
	photos   Photos
	telegram Telegram
	log      *slog.Logger
}

func New(users Users, outbox Outbox, photos Photos, telegram Telegram, log *slog.Logger) *Service {
	return &Service{users: users, outbox: outbox, photos: photos, telegram: telegram, log: log}
}

// Me возвращает свою анкету. Пока фото нет, пробует взять его из Telegram.
func (s *Service) Me(ctx context.Context, u entity.User) entity.User {
	if u.PhotoKey != "" {
		return u
	}
	fetchCtx, cancel := context.WithTimeout(ctx, importTimeout)
	defer cancel()
	image, err := s.telegram.ProfilePhoto(fetchCtx, u.TelegramID)
	if err != nil {
		s.log.Warn("take the photo from Telegram", "user", u.ID, "error", err)
		return u
	}
	if image == nil {
		return u
	}
	if updated, err := s.SavePhoto(ctx, u, image); err == nil {
		return updated
	}
	return u
}

func (s *Service) SaveAbout(ctx context.Context, u entity.User, a entity.About) (entity.User, error) {
	a.Text = strings.TrimSpace(a.Text)
	if err := a.Validate(); err != nil {
		return entity.User{}, err
	}
	if u.PhotoKey == "" {
		return entity.User{}, &entity.InvalidError{Fields: []string{"photo"}}
	}
	if err := s.users.SaveAbout(ctx, u.ID, a); err != nil {
		return entity.User{}, err
	}
	return s.changed(ctx, u.ID)
}

func (s *Service) SavePhoto(ctx context.Context, u entity.User, image []byte) (entity.User, error) {
	key, err := s.photos.Save(u.ID, image)
	if err != nil {
		return entity.User{}, err
	}
	if err := s.users.SavePhoto(ctx, u.ID, key); err != nil {
		s.drop(key)
		return entity.User{}, err
	}
	s.drop(u.PhotoKey)
	return s.changed(ctx, u.ID)
}

func (s *Service) SaveLife(ctx context.Context, u entity.User, l entity.Life) (entity.User, error) {
	if err := l.Validate(); err != nil {
		return entity.User{}, err
	}
	if err := s.users.SaveLife(ctx, u.ID, l); err != nil {
		return entity.User{}, err
	}
	return s.users.ByID(ctx, u.ID)
}

func (s *Service) SaveSearch(ctx context.Context, u entity.User, search entity.Search) (entity.User, error) {
	if err := search.Validate(); err != nil {
		return entity.User{}, err
	}
	if err := s.users.SaveSearch(ctx, u.ID, search); err != nil {
		return entity.User{}, err
	}
	return s.users.ByID(ctx, u.ID)
}

func (s *Service) SaveShown(ctx context.Context, u entity.User, shown bool) (entity.User, error) {
	if err := s.users.SaveShown(ctx, u.ID, shown); err != nil {
		return entity.User{}, err
	}
	return s.users.ByID(ctx, u.ID)
}

// AddHomePhoto только кладёт файл: в жильё он попадёт, когда сохранят форму.
func (s *Service) AddHomePhoto(u entity.User, image []byte) (string, error) {
	return s.photos.Save(u.ID, image)
}

func (s *Service) SaveHome(ctx context.Context, u entity.User, h entity.Home) (entity.User, error) {
	h.Residents = strings.TrimSpace(h.Residents)
	if err := h.Validate(); err != nil {
		return entity.User{}, err
	}
	if !stations.Known(h.Station) {
		return entity.User{}, &entity.InvalidError{Fields: []string{"station"}}
	}
	if slices.ContainsFunc(h.PhotoKeys, func(key string) bool { return !photostore.Owns(u.ID, key) }) {
		return entity.User{}, &entity.InvalidError{Fields: []string{"photos"}}
	}

	added, err := s.users.SaveHome(ctx, u.ID, h)
	if err != nil {
		return entity.User{}, err
	}
	s.dropHomePhotos(u, h.PhotoKeys)
	if added {
		if err := s.outbox.Add(ctx, u.ID, entity.EventHomeAdded, uuid.Nil); err != nil {
			s.log.Warn("queue the home message", "user", u.ID, "error", err)
		}
	}
	return s.changed(ctx, u.ID)
}

func (s *Service) DeleteHome(ctx context.Context, u entity.User) (entity.User, error) {
	if err := s.users.DeleteHome(ctx, u.ID); err != nil {
		return entity.User{}, err
	}
	s.dropHomePhotos(u, nil)
	return s.users.ByID(ctx, u.ID)
}

var sourceCode = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// SaveSource запоминает код рекламного размещения из ссылки startapp=src_<код>.
func (s *Service) SaveSource(ctx context.Context, u entity.User, source string) error {
	if !sourceCode.MatchString(source) {
		return &entity.InvalidError{Fields: []string{"source"}}
	}
	return s.users.SaveSource(ctx, u.ID, source)
}

// changed перечитывает анкету после правки того, что смотрит модератор.
func (s *Service) changed(ctx context.Context, id uuid.UUID) (entity.User, error) {
	u, err := s.users.ByID(ctx, id)
	if err != nil {
		return entity.User{}, err
	}
	if u.Joined {
		if err := s.outbox.AddReview(ctx, id); err != nil {
			s.log.Warn("queue the review", "user", id, "error", err)
		}
	}
	return u, nil
}

func (s *Service) dropHomePhotos(u entity.User, keep []string) {
	if u.Home == nil {
		return
	}
	for _, key := range u.Home.PhotoKeys {
		if !slices.Contains(keep, key) {
			s.drop(key)
		}
	}
}

func (s *Service) drop(key string) {
	if key == "" {
		return
	}
	if err := s.photos.Delete(key); err != nil {
		s.log.Warn("delete an unused photo", "key", key, "error", err)
	}
}
