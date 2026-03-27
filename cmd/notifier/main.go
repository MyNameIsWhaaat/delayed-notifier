package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	pgxdriver "github.com/wb-go/wbf/dbpg/pgx-driver"
	"github.com/wb-go/wbf/logger"
	"github.com/wb-go/wbf/zlog"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/cache"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/httpapi"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/queue"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/scheduler"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/sender"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/ui"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/worker"
)

type appConfig struct {
	Mode      string
	DBURL     string
	RabbitURL string

	RedisAddr string
	RedisPass string
	RedisDB   int

	HTTPAddr string
	AppEnv   string

	SMTPHost string
	SMTPPort string
	SMTPFrom string
	SMTPUser string
	SMTPPass string

	TelegramBotToken string
}

func main() {
	zlog.InitConsole()

	cfg, err := loadConfig()
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("failed to load config")
	}

	appLogger, err := logger.InitLogger(
		logger.ZerologEngine,
		"delayed-notifier",
		cfg.AppEnv,
	)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("failed to init app logger")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// DB
	pg, err := pgxdriver.New(cfg.DBURL, appLogger)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("failed to connect to db")
	}
	defer pg.Close()

	if err := pg.Ping(ctx); err != nil {
		zlog.Logger.Fatal().Err(err).Msg("db ping failed")
	}

	zlog.Logger.Info().Msg("database connected")

	// Rabbit
	rb, err := queue.Connect(cfg.RabbitURL)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("rabbit connect failed")
	}
	defer rb.Close()

	zlog.Logger.Info().Msg("rabbit connected")

	st := store.NewPGStore(pg.Pool)

	// Redis
	var cch *cache.Cache
	if cfg.RedisAddr != "" {
		cch = cache.New(cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)

		ctxPing, cancelPing := context.WithTimeout(context.Background(), 2*time.Second)
		if err := cch.Ping(ctxPing); err != nil {
			zlog.Logger.Warn().Err(err).Msg("redis ping failed")
		} else {
			zlog.Logger.Info().Msg("redis connected")
		}
		cancelPing()

		defer cch.Close()
	}

	switch cfg.Mode {
	case "worker":
		runWorker(st, rb, cfg)
	default:
		runAPI(st, rb, cch, cfg)
	}
}

func runWorker(st *store.PGStore, rb *queue.Rabbit, cfg appConfig) {
	msgs, err := rb.Consume()
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("consume failed")
	}

	logS := sender.NewLogSender()
	emailS := sender.NewEmailSender(
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPFrom,
		cfg.SMTPUser,
		cfg.SMTPPass,
	)

	multi := sender.NewMultiSender(map[string]sender.Sender{
		"log":      logS,
		"email":    emailS,
		"telegram": sender.NewTelegramSender(cfg.TelegramBotToken),
	})

	w := worker.New(st, multi)
	w.Run(context.Background(), msgs)
}

func runAPI(st *store.PGStore, rb *queue.Rabbit, cch *cache.Cache, cfg appConfig) {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if cch != nil {
			if err := cch.Ping(r.Context()); err != nil {
				http.Error(w, `{"status":"redis error"}`, http.StatusInternalServerError)
				return
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	ui.Register(mux)

	api := httpapi.New(st, cch)
	api.Register(mux)

	sch := scheduler.NewRMQ(st, rb)
	go sch.Run(context.Background())

	zlog.Logger.Info().Str("addr", cfg.HTTPAddr).Msg("server started")

	if err := http.ListenAndServe(cfg.HTTPAddr, mux); err != nil {
		zlog.Logger.Fatal().Err(err).Msg("http server stopped")
	}
}

func loadConfig() (appConfig, error) {
	cfg := appConfig{
		Mode:      getEnv("APP_MODE", "api"),
		DBURL:     os.Getenv("DATABASE_URL"),
		RabbitURL: os.Getenv("RABBITMQ_URL"),

		RedisAddr: os.Getenv("REDIS_ADDR"),
		RedisPass: os.Getenv("REDIS_PASS"),
		RedisDB:   getEnvAsInt("REDIS_DB", 0),

		HTTPAddr: getEnv("HTTP_ADDR", ":8080"),
		AppEnv:   getEnv("APP_ENV", "dev"),

		SMTPHost: os.Getenv("SMTP_HOST"),
		SMTPPort: os.Getenv("SMTP_PORT"),
		SMTPFrom: os.Getenv("SMTP_FROM"),
		SMTPUser: os.Getenv("SMTP_USER"),
		SMTPPass: os.Getenv("SMTP_PASS"),

		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
	}

	if len(os.Args) > 1 {
		cfg.Mode = os.Args[1]
	}

	if cfg.DBURL == "" {
		return appConfig{}, fmt.Errorf("DATABASE_URL is not set")
	}

	if cfg.RabbitURL == "" {
		return appConfig{}, fmt.Errorf("RABBITMQ_URL is not set")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func getEnvAsInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}

	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}

	return n
}