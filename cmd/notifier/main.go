package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/httpapi"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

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

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	st := store.NewPGStore(pool)
	api := httpapi.New(st)
	api.Register(mux)

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("server started at %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
