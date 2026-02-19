package sender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

    // ПРОВЕРЯЕМ ТОКЕН (первые символы для безопасности)
    tokenPreview := s.token
    if len(tokenPreview) > 10 {
        tokenPreview = tokenPreview[:10] + "..."
    }
    fmt.Printf("Token length: %d, preview: %s\n", len(s.token), tokenPreview)
    
    // Формируем URL правильно
    url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", s.token)
    fmt.Println("Full URL:", url) // ПОЛНЫЙ URL для проверки
    
    req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
    if err != nil {
        return fmt.Errorf("failed to create request: %w", err)
    }
    req.Header.Set("Content-Type", "application/json")

    resp, err := s.http.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()

    // Читаем ответ от Telegram
    bodyBytes, _ := io.ReadAll(resp.Body)
    fmt.Println("Telegram response status:", resp.Status)
    fmt.Println("Telegram response body:", string(bodyBytes))

    if resp.StatusCode/100 != 2 {
        return fmt.Errorf("telegram http %s - %s; token: %s", resp.Status, string(bodyBytes), tokenPreview)
    }
    return nil
}