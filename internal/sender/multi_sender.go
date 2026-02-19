package sender

import (
	"context"
	"fmt"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
)

type MultiSender struct {
	byChannel map[string]Sender
}

func NewMultiSender(m map[string]Sender) *MultiSender {
	return &MultiSender{byChannel: m}
}

func (s *MultiSender) Send(ctx context.Context, n domain.Notification) error {
	ch := n.Channel
	impl, ok := s.byChannel[ch]
	if !ok {
		return fmt.Errorf("unknown channel: %s", ch)
	}
	return impl.Send(ctx, n)
}
