package worker

import (
	"context"
	"log"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/sender"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Worker struct {
	store       *store.PGStore
	sender      sender.Sender
	maxAttempts int
}

func New(st *store.PGStore, snd sender.Sender) *Worker {
	return &Worker{store: st, sender: snd, maxAttempts: 10}
}

func (w *Worker) Run(ctx context.Context, msgs <-chan amqp.Delivery) {
	log.Printf("[worker] started")
	for {
		select {
		case <-ctx.Done():
			log.Printf("[worker] stopped: %v", ctx.Err())
			return
		case msg, ok := <-msgs:
			if !ok {
				log.Printf("[worker] messages channel closed")
				return
			}
			w.handle(ctx, msg)
		}
	}
}

func (w *Worker) handle(ctx context.Context, msg amqp.Delivery) {
	id := string(msg.Body)

	n, err := w.store.Get(ctx, id)
	if err != nil {
		log.Printf("[worker] get not found id=%s", id)
		_ = msg.Ack(false)
		return
	}

	if n.Status == "canceled" {
		_ = msg.Ack(false)
		return
	}

	if err := w.sender.Send(ctx, n); err == nil {
		if e := w.store.MarkSent(ctx, id); e != nil {
			log.Printf("[worker] mark sent error id=%s: %v", id, e)
		}
		_ = msg.Ack(false)
		return
	} else {
		attempts := n.Attempts + 1
		next := time.Now().UTC().Add(schedulerBackoff(attempts))
		_ = w.store.ScheduleRetry(ctx, id, attempts, next, err.Error(), w.maxAttempts)
		_ = msg.Ack(false)
		return
	}
}

func schedulerBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := time.Second << (attempt - 1)
	if d > time.Hour {
		return time.Hour
	}
	return d
}
