package sender

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
)

type LogSender struct{}

func NewLogSender() *LogSender { return &LogSender{} }

func (s *LogSender) Send(ctx context.Context, n domain.Notification) error {
	var obj map[string]any
	if err := json.Unmarshal(n.Payload, &obj); err == nil {
		if v, ok := obj["fail"].(bool); ok && v {
			return errors.New("forced failure (payload.fail=true)")
		}
	}

	log.Printf("[notify] SENT id=%s channel=%s recipient=%s payload=%s",
		n.ID, n.Channel, n.Recipient, string(n.Payload))
	return nil
}
