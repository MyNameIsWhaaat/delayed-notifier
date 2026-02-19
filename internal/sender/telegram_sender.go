package sender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
)

type TelegramSender struct {
	token string
	http  *http.Client
}

func NewTelegramSender(token string) *TelegramSender {
	return &TelegramSender{
		token: token,
		http:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *TelegramSender) Send(ctx context.Context, n domain.Notification) error {
	var p struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(n.Payload, &p); err != nil {
		return fmt.Errorf("bad payload json: %w", err)
	}
	if p.Text == "" {
		return fmt.Errorf("payload.text required")
	}

	body := map[string]any{
		"chat_id": n.Recipient,
		"text":    p.Text,
	}
	b, _ := json.Marshal(body)

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", s.token)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("telegram http %s", resp.Status)
	}
	return nil
}