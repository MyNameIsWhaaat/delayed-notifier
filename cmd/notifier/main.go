package main

import (
	"context"
	"net/http"
	"time"

	pgxdriver "github.com/wb-go/wbf/dbpg/pgx-driver"
	"github.com/wb-go/wbf/logger"
	"github.com/wb-go/wbf/zlog"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/cache"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/config"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/httpapi"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/queue"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/scheduler"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/sender"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/ui"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/worker"
)

func main() {
	zlog.InitConsole()

	cfg, err := config.Load()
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

	pg, err := pgxdriver.New(cfg.DBURL, appLogger)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("failed to connect to db")
	}
	defer pg.Close()

	if err := pg.Ping(ctx); err != nil {
		zlog.Logger.Fatal().Err(err).Msg("db ping failed")
	}
	zlog.Logger.Info().Msg("database connected")

	rb, err := queue.Connect(cfg.RabbitURL)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("rabbit connect failed")
	}
	defer rb.Close()
	zlog.Logger.Info().Msg("rabbit connected")

	st := store.NewPGStore(pg.Pool)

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

func runWorker(st *store.PGStore, rb *queue.Rabbit, cfg config.Config) {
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

func runAPI(st *store.PGStore, rb *queue.Rabbit, cch *cache.Cache, cfg config.Config) {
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
