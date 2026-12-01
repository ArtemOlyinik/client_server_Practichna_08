// Package broker інкапсулює роботу з RabbitMQ за протоколом AMQP 0-9-1:
// підключення, оголошення топології черг (разом із Dead Letter Exchange)
// та публікацію повідомлень.
package broker

import (
	"context"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Назви сутностей у брокері. Тримаємо їх в одному місці, щоб producer, worker
// і тести оголошували однакову топологію.
const (
	// TaskQueue - основна робоча черга із завданнями на обробку медіа.
	TaskQueue = "video_tasks"
	// DeadLetterExchange - обмінник, куди RabbitMQ перенаправляє відхилені
	// повідомлення (NACK без повторної постановки в чергу).
	DeadLetterExchange = "tasks_dlx"
	// DeadLetterQueue - черга відхилених повідомлень, підключена до DLX.
	DeadLetterQueue = "video_tasks_dlq"
	// DeadLetterRoutingKey - ключ маршрутизації між DLX і DLQ.
	DeadLetterRoutingKey = "dead_letter"
)

// Broker - тонка обгортка над з'єднанням і каналом AMQP.
type Broker struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

// Dial відкриває з'єднання з брокером за URL вигляду
// amqp://guest:guest@localhost:5672/ і створює на ньому канал.
func Dial(url string) (*Broker, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial amqp: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}
	return &Broker{conn: conn, ch: ch}, nil
}

// Channel повертає відкритий AMQP-канал.
func (b *Broker) Channel() *amqp.Channel { return b.ch }

// Close коректно закриває канал і з'єднання.
func (b *Broker) Close() error {
	if b.ch != nil {
		_ = b.ch.Close()
	}
	return b.conn.Close()
}

// DeclareTopology оголошує повний набір сутностей конвеєра:
// обмінник відхилених повідомлень, чергу DLQ, зв'язку між ними та основну
// робочу чергу з параметрами x-dead-letter-exchange / x-dead-letter-routing-key.
// Метод ідемпотентний: повторний виклик нічого не змінює, якщо параметри
// оголошення збігаються.
func DeclareTopology(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(
		DeadLetterExchange,
		amqp.ExchangeDirect,
		true,  // durable
		false, // autoDelete
		false, // internal
		false, // noWait
		nil,
	); err != nil {
		return fmt.Errorf("declare exchange %q: %w", DeadLetterExchange, err)
	}

	if _, err := ch.QueueDeclare(
		DeadLetterQueue,
		true,  // durable
		false, // autoDelete
		false, // exclusive
		false, // noWait
		nil,
	); err != nil {
		return fmt.Errorf("declare queue %q: %w", DeadLetterQueue, err)
	}

	if err := ch.QueueBind(
		DeadLetterQueue,
		DeadLetterRoutingKey,
		DeadLetterExchange,
		false, // noWait
		nil,
	); err != nil {
		return fmt.Errorf("bind queue %q: %w", DeadLetterQueue, err)
	}

	args := amqp.Table{
		"x-dead-letter-exchange":    DeadLetterExchange,
		"x-dead-letter-routing-key": DeadLetterRoutingKey,
	}
	if _, err := ch.QueueDeclare(
		TaskQueue,
		true,  // durable
		false, // autoDelete
		false, // exclusive
		false, // noWait
		args,
	); err != nil {
		return fmt.Errorf("declare queue %q: %w", TaskQueue, err)
	}

	return nil
}

// Publish публікує тіло повідомлення в основну чергу з прапорцем доставки
// amqp.Persistent: брокер збереже його на диску й не втратить після перезапуску.
func (b *Broker) Publish(ctx context.Context, body []byte) error {
	return b.ch.PublishWithContext(
		ctx,
		"",        // обмінник за замовчуванням: маршрутизація за назвою черги
		TaskQueue, // routing key = назва черги
		false,     // mandatory
		false,     // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
		},
	)
}
