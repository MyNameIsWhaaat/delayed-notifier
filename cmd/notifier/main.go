package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/cache"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/httpapi"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/queue"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/scheduler"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/sender"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/ui"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/worker"
)

func main() {
	mode := "api"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	rabbitURL := os.Getenv("RABBITMQ_URL")
	if rabbitURL == "" {
		log.Fatal("RABBITMQ_URL is not set")
	}

	// DB
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping failed: %v", err)
	}
	log.Println("database connected")

	// Rabbit
	rb, err := queue.Connect(rabbitURL)
	if err != nil {
		log.Fatalf("rabbit connect failed: %v", err)
	}
	defer rb.Close()
	log.Println("rabbit connected")

	st := store.NewPGStore(pool)

	var cch *cache.Cache
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr != "" {
		redisPass := os.Getenv("REDIS_PASS")
		db := 0
		if v := os.Getenv("REDIS_DB"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				db = n
			}
		}
		cch = cache.New(redisAddr, redisPass, db)
		ctxp, cancelp := context.WithTimeout(context.Background(), 2*time.Second)
		if err := cch.Ping(ctxp); err != nil {
			log.Printf("redis ping failed: %v", err)
		} else {
			log.Println("redis connected")
		}
		cancelp()
		defer cch.Close()
	}

	switch mode {
	case "worker":
		msgs, err := rb.Consume()
		if err != nil {
			log.Fatalf("consume failed: %v", err)
		}
		logS := sender.NewLogSender()

		smtpHost := os.Getenv("SMTP_HOST")
		smtpPort := os.Getenv("SMTP_PORT")
		smtpFrom := os.Getenv("SMTP_FROM")
		smtpUser := os.Getenv("SMTP_USER")
		smtpPass := os.Getenv("SMTP_PASS")
		tgToken := os.Getenv("TELEGRAM_BOT_TOKEN")

		emailS := sender.NewEmailSender(smtpHost, smtpPort, smtpFrom, smtpUser, smtpPass)

		multi := sender.NewMultiSender(map[string]sender.Sender{
			"log":      logS,
			"email":    emailS,
			"telegram": sender.NewTelegramSender(tgToken),
		})

		w := worker.New(st, multi)
		w.Run(context.Background(), msgs)
		return

	default:
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
			if cch != nil {
				if err := cch.Ping(r.Context()); err != nil {
					http.Error(w, `{"status":"redis error"}`, http.StatusInternalServerError)
					return
				}
			}
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"status":"ok"}`))//nolint:errcheck
		})
		ui.Register(mux)
		api := httpapi.New(st, cch)
		api.Register(mux)

		sch := scheduler.NewRMQ(st, rb)
		go sch.Run(context.Background())

		addr := os.Getenv("HTTP_ADDR")
		if addr == "" {
			addr = ":8080"
		}
		log.Printf("server started at %s", addr)
		log.Fatal(http.ListenAndServe(addr, mux))
	}
}
