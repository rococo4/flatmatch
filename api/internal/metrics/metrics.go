package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"flatmatch/api/internal/entity"
)

const Path = "/metrics"

type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.HistogramVec
	messages *prometheus.CounterVec
	visible  prometheus.Gauge
	choice   prometheus.Gauge
}

func New(db *pgxpool.Pool) *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "flatmatch_http_request_seconds", Help: "HTTP requests by route and status code.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		}, []string{"method", "route", "code"}),
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flatmatch_bot_messages_total", Help: "Bot messages by type and outcome.",
		}, []string{"type", "result"}),
		visible: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "flatmatch_people_visible", Help: "People shown in the feed.",
		}),
		choice: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "flatmatch_people_choice", Help: "Median number of people who suit one visible person.",
		}),
	}
	pool := func(name, help string, value func(*pgxpool.Stat) int32) prometheus.Collector {
		return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help},
			func() float64 { return float64(value(db.Stat())) })
	}
	m.registry.MustRegister(
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.requests, m.messages, m.visible, m.choice,
		pool("flatmatch_db_connections_busy", "Database connections in use.", (*pgxpool.Stat).AcquiredConns),
		pool("flatmatch_db_connections_open", "Database connections open.", (*pgxpool.Stat).TotalConns),
		pool("flatmatch_db_connections_max", "Limit of database connections.", (*pgxpool.Stat).MaxConns),
	)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		switch route {
		case Path:
			return
		case "":
			route = "unknown"
		}
		m.requests.WithLabelValues(r.Method, route, strconv.Itoa(max(ww.Status(), http.StatusOK))).
			Observe(time.Since(start).Seconds())
	})
}

func (m *Metrics) Message(typ entity.EventType, result string) {
	m.messages.WithLabelValues(string(typ), result).Inc()
}

func (m *Metrics) Watch(ctx context.Context, every time.Duration, log *slog.Logger,
	crowd func(context.Context) (visible int, choice float64, err error),
) {
	for ctx.Err() == nil {
		visible, choice, err := crowd(ctx)
		if err != nil {
			log.Warn("count the people in the feed", "error", err)
		} else {
			m.visible.Set(float64(visible))
			m.choice.Set(choice)
		}
		select {
		case <-ctx.Done():
		case <-time.After(every):
		}
	}
}
