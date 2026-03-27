package queue

import (
	"context"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	wbfrabbit "github.com/wb-go/wbf/rabbitmq"
)

const QueueName = "notify.send"

type Rabbit struct {
	client *wbfrabbit.RabbitClient
	ch     *amqp.Channel
}

func Connect(url string) (*Rabbit, error) {
	client, err := wbfrabbit.NewClient(wbfrabbit.ClientConfig{
		URL: url,
	})
	if err != nil {
		return nil, err
	}

	ch, err := client.GetChannel()
	if err != nil {
		_ = client.Close()
		return nil, err
	}

	_, err = ch.QueueDeclare(
		QueueName,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		_ = ch.Close()
		_ = client.Close()
		return nil, err
	}

	if err := ch.Qos(10, 0, false); err != nil {
		_ = ch.Close()
		_ = client.Close()
		return nil, err
	}

	return &Rabbit{
		client: client,
		ch:     ch,
	}, nil
}

func (r *Rabbit) Close() {
	if r.ch != nil {
		_ = r.ch.Close()
	}
	if r.client != nil {
		_ = r.client.Close()
	}
}

func (r *Rabbit) PublishID(ctx context.Context, id string) error {
	ch, err := r.client.GetChannel()
	if err != nil {
		return err
	}
	defer func() { _ = ch.Close() }()

	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return ch.PublishWithContext(
		cctx,
		"",
		QueueName,
		false,
		false,
		amqp.Publishing{
			ContentType:  "text/plain",
			DeliveryMode: amqp.Persistent,
			Body:         []byte(id),
		},
	)
}

func (r *Rabbit) Consume() (<-chan amqp.Delivery, error) {
	return r.ch.Consume(
		QueueName,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
}
