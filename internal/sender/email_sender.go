package sender

import (
	"context"
	"encoding/json"
	"fmt"
	"net/smtp"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
)

type EmailSender struct {
	host string
	port string
	user string
	pass string
	from string
}

func NewEmailSender(host, port, user, pass, from string) *EmailSender {
	return &EmailSender{host: host, port: port, user: user, pass: pass, from: from}
}

func (s *EmailSender) Send(ctx context.Context, n domain.Notification) error {
	to := n.Recipient

	var p struct {
		Subject string `json:"subject"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal(n.Payload, &p); err != nil {
		return fmt.Errorf("bad payload json: %w", err)
	}
	if p.Subject == "" {
		p.Subject = "Notification"
	}

	addr := s.host + ":" + s.port

	msg := []byte(
		"From: " + s.from + "\r\n" +
			"To: " + to + "\r\n" +
			"Subject: " + p.Subject + "\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n" +
			"\r\n" +
			p.Text + "\r\n")

	return smtp.SendMail(addr, nil, s.from, []string{to}, msg)
}
