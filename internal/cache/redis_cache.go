package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
	wbfredis "github.com/wb-go/wbf/redis"
)

type Cache struct {
	cli *wbfredis.Client
}

func New(addr, password string, db int) *Cache {
	return &Cache{
		cli: wbfredis.New(addr, password, db),
	}
}

func (c *Cache) Close() error {
	return c.cli.Close()
}

func (c *Cache) Ping(ctx context.Context) error {
	return c.cli.Ping(ctx)
}

func (c *Cache) SetNotification(ctx context.Context, n domain.Notification, ttl time.Duration) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}

	return c.cli.SetWithExpiration(ctx, "notif:"+n.ID, b, ttl)
}

func (c *Cache) GetNotification(ctx context.Context, id string) (domain.Notification, bool, error) {
	var n domain.Notification

	s, err := c.cli.Get(ctx, "notif:"+id)
	if err != nil {
		if err == wbfredis.NoMatches {
			return n, false, nil
		}
		return n, false, err
	}

	if err := json.Unmarshal([]byte(s), &n); err != nil {
		return n, false, err
	}

	return n, true, nil
}
