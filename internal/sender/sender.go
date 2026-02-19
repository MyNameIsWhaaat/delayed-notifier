package sender

import (
	"context"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
)

type Sender interface {
	Send(ctx context.Context, n domain.Notification) error
}
