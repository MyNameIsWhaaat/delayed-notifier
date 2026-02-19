package domain

import "time"

type Status string

const (
	StatusScheduled  Status = "scheduled"
	StatusProcessing Status = "processing"
	StatusSent       Status = "sent"
	StatusFailed     Status = "failed"
	StatusCanceled   Status = "canceled"
)

type Notification struct {
	ID              string
	Status          Status
	Channel         string
	Recipient       string
	Payload         []byte
	SendAt          time.Time
	NextAttemptAt   time.Time
	Attempts        int
	LastError       *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	SentAt          *time.Time
	CanceledAt      *time.Time
	ProcessingUntil *time.Time
}
