package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/model"
)

// Processor - обробник завдань конвеєра: десеріалізує VideoTask, перевіряє
// його та імітує ресурсомістку підготовку медіапотоку.
type Processor struct {
	Logger *log.Logger
	Delay  time.Duration
}

// Handle реалізує інтерфейс Handler. Пошкоджений JSON або завдання з
// непідтримуваною роздільною здатністю повертають помилку, і пул відправляє
// таке повідомлення в Dead Letter Exchange.
func (p *Processor) Handle(ctx context.Context, workerID int, delivery amqp.Delivery) error {
	prefix := fmt.Sprintf("[WORKER-%d]", workerID)

	var task model.VideoTask
	if err := json.Unmarshal(delivery.Body, &task); err != nil {
		p.Logger.Printf("%s [ERROR] Unmarshaling failed: %v (payload=%q) -> Sending NACK (requeue=false) to DLX",
			prefix, err, shorten(delivery.Body, 60))
		return fmt.Errorf("decode task: %w", err)
	}
	if err := task.Validate(); err != nil {
		p.Logger.Printf("%s [ERROR] Invalid task ID=%q: %v -> Sending NACK (requeue=false) to DLX",
			prefix, task.ID, err)
		return fmt.Errorf("validate task: %w", err)
	}

	p.Logger.Printf("%s Received task ID=%s Filename=%q Res=%q", prefix, task.ID, task.Filename, task.Resolution)
	p.Logger.Printf("%s [PROCESS] Transcoding %q to %s (estimated %s)", prefix, task.Filename, task.Resolution, p.Delay)

	// Імітація ресурсомісткої обробки відео. Навмисно не перериваємо її за
	// контекстом: під час Graceful Shutdown уже взяте завдання доводиться до кінця.
	time.Sleep(p.Delay)

	p.Logger.Printf("%s [DONE] Task ID=%s processed successfully -> Sending ACK", prefix, task.ID)
	return nil
}

// shorten обрізає тіло повідомлення для журналу, щоб пошкоджений payload не
// засмічував вивід.
func shorten(body []byte, limit int) string {
	if len(body) <= limit {
		return string(body)
	}
	return string(body[:limit]) + "..."
}
