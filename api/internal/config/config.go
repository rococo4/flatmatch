package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	APIAddr          string
	LogLevel         slog.Level
	DatabaseURL      string
	PhotoDir         string
	BotToken         string
	BotUsername      string
	AppURL           string
	TelegramAPI      string
	InitDataTTL      time.Duration
	BotEnabled       bool
	PushTick         time.Duration
	ModerationChatID int64
}

func LoadDotEnv() error {
	for _, path := range []string{".env", "../.env"} {
		if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	return nil
}

func Load() (Config, error) {
	if err := LoadDotEnv(); err != nil {
		return Config{}, err
	}

	var problems []error
	check := func(key string, err error) {
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", key, err))
		}
	}

	cfg := Config{
		APIAddr:     env("API_ADDR", ":8080"),
		DatabaseURL: env("DATABASE_URL", ""),
		PhotoDir:    env("PHOTO_DIR", "./.data/photos"),
		BotToken:    env("BOT_TOKEN", ""),
		BotUsername: env("BOT_USERNAME", "flatmatch_finder_bot"),
		AppURL:      env("APP_URL", ""),
		TelegramAPI: env("TELEGRAM_API_URL", "https://api.telegram.org"),
	}
	var err error
	check("LOG_LEVEL", cfg.LogLevel.UnmarshalText([]byte(env("LOG_LEVEL", "info"))))
	cfg.InitDataTTL, err = duration(env("TMA_INITDATA_TTL", "24h"))
	check("TMA_INITDATA_TTL", err)
	cfg.PushTick, err = duration(env("PUSH_TICK", "5s"))
	check("PUSH_TICK", err)
	cfg.BotEnabled, err = strconv.ParseBool(env("BOT_POLLING_ENABLED", "true"))
	check("BOT_POLLING_ENABLED", err)
	cfg.ModerationChatID, err = strconv.ParseInt(env("MODERATION_CHAT_ID", "0"), 10, 64)
	check("MODERATION_CHAT_ID", err)

	if cfg.DatabaseURL == "" {
		check("DATABASE_URL", errors.New("is required"))
	}
	if cfg.BotToken == "" {
		check("BOT_TOKEN", errors.New("is required, get one from @BotFather (/newbot)"))
	}
	if cfg.BotEnabled && !strings.HasPrefix(cfg.AppURL, "https://") {
		check("APP_URL", fmt.Errorf("Telegram opens a Mini App only over https://, got %q", cfg.AppURL))
	}
	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(raw)
	if err == nil && d <= 0 {
		err = fmt.Errorf("must be positive, got %s", raw)
	}
	return d, err
}
