package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
)

const (
	maxJSON  = 64 << 10
	maxPhoto = 10 << 20
)

var errBadRequest = errors.New("the request cannot be read")

type meKey struct{}

// authenticate узнаёт человека по подписи Telegram: Authorization: tma <initData>.
func (a API) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "tma") {
			raw = ""
		}
		user, err := a.Validator.Validate(raw)
		if err != nil {
			a.Log.Info("unauthorized", "request_id", middleware.GetReqID(r.Context()), "error", err)
			a.fail(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}
		me, err := a.Accounts.Seen(r.Context(), user.ID, cmp.Or(user.FirstName, "Без имени"), user.Username)
		if err != nil {
			a.error(w, r, err)
			return
		}
		if me.Banned {
			a.fail(w, http.StatusForbidden, "banned", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), meKey{}, me)))
	})
}

// me — кто прислал запрос. За authenticate он есть всегда.
func me(r *http.Request) entity.User { return r.Context().Value(meKey{}).(entity.User) }

func (a API) json(w http.ResponseWriter, body any) { a.write(w, http.StatusOK, body) }

func (a API) write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		a.Log.Warn("write the response", "error", err)
	}
}

func (a API) fail(w http.ResponseWriter, status int, code string, fields []string) {
	a.write(w, status, map[string]any{"code": code, "fields": fields})
}

func (a API) error(w http.ResponseWriter, r *http.Request, err error) {
	var (
		invalid *entity.InvalidError
		tooBig  *http.MaxBytesError
	)
	switch {
	case errors.As(err, &invalid):
		a.fail(w, http.StatusBadRequest, "invalid", invalid.Fields)
	case errors.As(err, &tooBig):
		a.fail(w, http.StatusRequestEntityTooLarge, "too_large", nil)
	case errors.Is(err, errBadRequest):
		a.fail(w, http.StatusBadRequest, "bad_request", nil)
	case errors.Is(err, entity.ErrBadImage):
		a.fail(w, http.StatusUnsupportedMediaType, "bad_image", nil)
	case errors.Is(err, entity.ErrNotJoined):
		a.fail(w, http.StatusConflict, "not_joined", nil)
	case errors.Is(err, entity.ErrNotFound):
		a.fail(w, http.StatusNotFound, "not_found", nil)
	default:
		a.Log.Error("request failed", "request_id", middleware.GetReqID(r.Context()), "error", err)
		a.fail(w, http.StatusInternalServerError, "internal", nil)
	}
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var body T
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON)).Decode(&body); err != nil {
		return body, errors.Join(errBadRequest, err)
	}
	return body, nil
}

func image(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhoto))
}

func personID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, entity.ErrNotFound
	}
	return id, nil
}
