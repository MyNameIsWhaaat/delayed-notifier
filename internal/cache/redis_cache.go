package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
	"github.com/redis/go-redis/v9"
)

type Cache struct {
    cli *redis.Client
}

func New(addr, password string, db int) *Cache {
    c := redis.NewClient(&redis.Options{
        Addr:     addr,
        Password: password,
        DB:       db,
    })
    return &Cache{cli: c}
}

func (c *Cache) Close() error {
    return c.cli.Close()
}

func (c *Cache) Ping(ctx context.Context) error {
    return c.cli.Ping(ctx).Err()
}

func (c *Cache) SetNotification(ctx context.Context, n domain.Notification, ttl time.Duration) error {
    b, err := json.Marshal(n)
    if err != nil {
        return err
    }
    return c.cli.Set(ctx, "notif:"+n.ID, b, ttl).Err()
}

func (c *Cache) GetNotification(ctx context.Context, id string) (domain.Notification, bool, error) {
    var n domain.Notification
    s, err := c.cli.Get(ctx, "notif:"+id).Bytes()
    if err != nil {
        if err == redis.Nil {
            return n, false, nil
        }
        return n, false, err
    }
    if err := json.Unmarshal(s, &n); err != nil {
        return n, false, err
    }
    return n, true, nil
}
