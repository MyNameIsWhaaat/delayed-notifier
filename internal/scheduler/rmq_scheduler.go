package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/queue"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
)

type RMQScheduler struct {
	store     *store.PGStore
	rabbit    *queue.Rabbit
	tick      time.Duration
	batchSize int
}

func NewRMQ(st *store.PGStore, rb *queue.Rabbit) *RMQScheduler {
	return &RMQScheduler{
		store:     st,
		rabbit:    rb,
		tick:      1 * time.Second,
		batchSize: 50,
	}
}

func (s *RMQScheduler) Run(ctx context.Context) {
	t := time.NewTicker(s.tick)
	defer t.Stop()
	log.Printf("[scheduler] started tick=%s batch=%d", s.tick, s.batchSize)

	for {
		select {
		case <-ctx.Done():
			log.Printf("[scheduler] stopped: %v", ctx.Err())
			return
		case <-t.C:
			// requeue stuck processing
			log.Printf("[scheduler] tick")
			if n, err := s.store.RequeueExpiredProcessing(ctx, 100); err != nil {
				log.Printf("[scheduler] requeue stuck error: %v", err)
			} else if n > 0 {
				log.Printf("[scheduler] requeued stuck=%d", n)
			}

			ids, err := s.store.PickDueIDs(ctx, s.batchSize)
			log.Printf("[scheduler] picked=%d", len(ids))
			if err != nil {
				log.Printf("[scheduler] pick due error: %v", err)
				continue
			}

			for _, id := range ids {
				if err := s.rabbit.PublishID(ctx, id); err != nil {
					log.Printf("[scheduler] publish error id=%s: %v", id, err)
					_ = s.store.BackToScheduled(ctx, id, "publish: "+err.Error())
				}
			}
		}
	}
}
