package scheduler

import (
	"context"
	"time"

	"github.com/wb-go/wbf/zlog"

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
		tick:      5 * time.Second,
		batchSize: 50,
	}
}

func (s *RMQScheduler) Run(ctx context.Context) {
	t := time.NewTicker(s.tick)
	defer t.Stop()

	zlog.Logger.Info().
		Str("tick", s.tick.String()).
		Int("batch", s.batchSize).
		Msg("scheduler started")

	for {
		select {
		case <-ctx.Done():
			zlog.Logger.Info().Err(ctx.Err()).Msg("scheduler stopped")
			return

		case <-t.C:
			if n, err := s.store.RequeueExpiredProcessing(ctx, 100); err != nil {
				zlog.Logger.Error().Err(err).Msg("scheduler requeue stuck error")
			} else if n > 0 {
				zlog.Logger.Info().Int64("count", n).Msg("scheduler requeued stuck notifications")
			}

			ids, err := s.store.PickDueIDs(ctx, s.batchSize)
			if err != nil {
				zlog.Logger.Error().Err(err).Msg("scheduler pick due error")
				continue
			}

			if len(ids) > 0 {
				zlog.Logger.Info().Int("picked", len(ids)).Msg("scheduler picked notifications")
			}

			for _, id := range ids {
				if err := s.rabbit.PublishID(ctx, id); err != nil {
					zlog.Logger.Error().
						Err(err).
						Str("id", id).
						Msg("scheduler publish error")

					_ = s.store.BackToScheduled(ctx, id, "publish: "+err.Error())
				}
			}
		}
	}
}
