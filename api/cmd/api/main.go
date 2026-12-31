package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/config"
	"flatmatch/api/internal/httpapi"
	"flatmatch/api/internal/metrics"
	"flatmatch/api/internal/photostore"
	"flatmatch/api/internal/postgres"
	"flatmatch/api/internal/repo/outboxrepo"
	"flatmatch/api/internal/repo/pairsrepo"
	"flatmatch/api/internal/repo/usersrepo"
	"flatmatch/api/internal/service/bot"
	"flatmatch/api/internal/service/people"
	"flatmatch/api/internal/service/profile"
	"flatmatch/api/internal/tgbot"
	"flatmatch/api/internal/tma"
	"flatmatch/api/migrations"
)

const (
	shutdownGrace = 15 * time.Second
	crowdTick     = time.Minute
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := postgres.Migrate(ctx, cfg.DatabaseURL, migrations.FS, log); err != nil {
		return err
	}
	db, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	photos, err := photostore.NewDir(cfg.PhotoDir)
	if err != nil {
		return err
	}

	meter := metrics.New(db)
	handler, botSvc, telegram := wire(cfg, db, photos, meter, log)
	go meter.Watch(ctx, crowdTick, log, usersrepo.New(db).Crowd)
	server := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	failed := make(chan error, 2)
	go func() {
		log.Info("http server listening", "addr", cfg.APIAddr)
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("http server: %w", err)
		}
	}()
	if cfg.BotEnabled {
		if cfg.ModerationChatID == 0 {
			log.Warn("MODERATION_CHAT_ID is empty: nobody will look at new profiles")
		}
		go botSvc.Run(ctx, cfg.PushTick)
		go func() {
			if err := telegram.Poll(ctx, log, botSvc.Handle); err != nil {
				failed <- fmt.Errorf("telegram bot: %w", err)
			}
		}()
		log.Info("bot polling started")
	} else {
		log.Warn("the bot is off: no greeting, no messages")
	}

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-failed:
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	return errors.Join(runErr, server.Shutdown(shutdownCtx))
}

func wire(cfg config.Config, db *pgxpool.Pool, photos *photostore.Dir, meter *metrics.Metrics, log *slog.Logger) (
	http.Handler, *bot.Service, *tgbot.Client,
) {
	users, outbox := usersrepo.New(db), outboxrepo.New(db)
	telegram := tgbot.NewClient(cfg.TelegramAPI, cfg.BotToken)
	peopleSvc := people.New(users, pairsrepo.New(db), outbox, log)
	api := httpapi.API{
		BotUsername: cfg.BotUsername, Log: log, DB: db, Validator: tma.NewValidator(cfg.BotToken, cfg.InitDataTTL), Accounts: users,
		Profile: profile.New(users, outbox, photos, telegram, log), People: peopleSvc, Photos: photos.Handler(),
		Metrics: meter.Handler(), Observe: meter.Observe,
	}
	return api.Handler(),
		bot.New(telegram, users, peopleSvc, outbox, photos, meter, cfg.AppURL, cfg.ModerationChatID, log),
		telegram
}
