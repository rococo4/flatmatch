package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"flatmatch/api/internal/entity"
	"flatmatch/api/internal/metrics"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/service/people"
	"flatmatch/api/internal/stations"
	"flatmatch/api/internal/tma"
)

type Profile interface {
	Me(ctx context.Context, u entity.User) entity.User
	SaveAbout(ctx context.Context, u entity.User, a entity.About) (entity.User, error)
	SavePhoto(ctx context.Context, u entity.User, image []byte) (entity.User, error)
	SaveLife(ctx context.Context, u entity.User, l entity.Life) (entity.User, error)
	SaveWish(ctx context.Context, u entity.User, w entity.Wish) (entity.User, error)
	SaveFilters(ctx context.Context, u entity.User, f entity.Filters) (entity.User, error)
	SaveShown(ctx context.Context, u entity.User, shown bool) (entity.User, error)
	SaveSource(ctx context.Context, u entity.User, source string) error
	SaveHome(ctx context.Context, u entity.User, h entity.Home) (entity.User, error)
	DeleteHome(ctx context.Context, u entity.User) (entity.User, error)
	AddHomePhoto(u entity.User, image []byte) (key string, err error)
}

type People interface {
	Feed(ctx context.Context, me entity.User) (found []entity.User, skipped bool, err error)
	ShowSkipped(ctx context.Context, me entity.User) error
	Card(ctx context.Context, me entity.User, id uuid.UUID) (people.Card, error)
	Pass(ctx context.Context, me entity.User, id uuid.UUID) error
	Like(ctx context.Context, me entity.User, id uuid.UUID) error
	Respond(ctx context.Context, me entity.User, id uuid.UUID, message string) (entity.State, error)
	Accept(ctx context.Context, me entity.User, id uuid.UUID) error
	Remove(ctx context.Context, me entity.User, id uuid.UUID) error
	Unmatch(ctx context.Context, me entity.User, id uuid.UUID) error
	Responses(ctx context.Context, me entity.User) ([]people.Card, error)
}

type Accounts interface {
	Seen(ctx context.Context, tgID int64, name, username string) (entity.User, error)
}

type Validator interface {
	Validate(raw string) (tma.User, error)
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type API struct {
	BotUsername string
	Log         *slog.Logger
	DB          Pinger
	Validator   Validator
	Accounts    Accounts
	Profile     Profile
	People      People
	Photos      http.Handler
	Metrics     http.Handler
	Observe     func(http.Handler) http.Handler
}

func (a API) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, a.Observe, a.logRequests, middleware.Recoverer)

	r.Get("/healthz", a.health)
	r.Handle(metrics.Path, a.Metrics)
	r.Handle(photostore.URLPrefix+"*", a.Photos)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(a.authenticate)

		r.Get("/stations", func(w http.ResponseWriter, r *http.Request) { a.json(w, stations.All()) })

		r.Get("/me", a.me)
		r.Put("/me/about", a.saveAbout)
		r.Put("/me/photo", a.savePhoto)
		r.Put("/me/life", a.saveLife)
		r.Put("/me/wish", a.saveWish)
		r.Put("/me/filters", a.saveFilters)
		r.Put("/me/shown", a.saveShown)
		r.Put("/me/source", a.saveSource)
		r.Put("/me/home", a.saveHome)
		r.Delete("/me/home", a.deleteHome)
		r.Post("/me/home/photos", a.addHomePhoto)

		r.Get("/feed", a.feed)
		r.Delete("/feed/skipped", a.showSkipped)
		r.Get("/responses", a.responses)
		r.Get("/people/{id}", a.person)
		r.Post("/people/{id}/pass", a.pass)
		r.Post("/people/{id}/like", a.like)
		r.Post("/people/{id}/response", a.respond)
		r.Post("/people/{id}/accept", a.accept)
		r.Delete("/people/{id}/response", a.remove)
		r.Delete("/people/{id}/match", a.unmatch)
	})
	return r
}

func (a API) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.DB.Ping(ctx); err != nil {
		a.Log.Error("health check", "error", err)
		http.Error(w, "database is unreachable", http.StatusServiceUnavailable)
		return
	}
	a.json(w, map[string]string{"status": "ok"})
}

func (a API) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		if r.URL.Path == metrics.Path {
			return
		}
		a.Log.Info("request", "request_id", middleware.GetReqID(r.Context()),
			"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds())
	})
}
