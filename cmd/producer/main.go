// Command producer публікує завдання на обробку медіа в чергу RabbitMQ.
//
// Приклади:
//
//	go run ./cmd/producer -count 5
//	go run ./cmd/producer -file keynote.mp4 -resolution 1080p
//	go run ./cmd/producer -bad -unsupported   # демонстрація Dead Letter Exchange
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/broker"
	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/model"
)

func main() {
	amqpURL := flag.String("amqp", "amqp://guest:guest@localhost:5672/", "URL підключення до RabbitMQ")
	file := flag.String("file", "", "назва вхідного файлу (за замовчуванням - по одному зі списку)")
	resolution := flag.String("resolution", "", "цільова роздільна здатність (за замовчуванням - по одному зі списку)")
	count := flag.Int("count", 1, "кількість коректних завдань")
	interval := flag.Duration("interval", 150*time.Millisecond, "пауза між публікаціями")
	bad := flag.Bool("bad", false, "додатково опублікувати пошкоджений JSON")
	unsupported := flag.Bool("unsupported", false, "додатково опублікувати завдання з непідтримуваною роздільністю")
	flag.Parse()

	logger := log.New(os.Stdout, "", log.LstdFlags)
	logger.Printf("[PRODUCER] Connecting to RabbitMQ at %s...", *amqpURL)

	b, err := broker.Dial(*amqpURL)
	if err != nil {
		logger.Fatalf("[PRODUCER] [FATAL] %v", err)
	}
	defer b.Close()

	if err := broker.DeclareTopology(b.Channel()); err != nil {
		logger.Fatalf("[PRODUCER] [FATAL] %v", err)
	}
	logger.Printf("[PRODUCER] Queue %q is ready, publishing %d task(s)", broker.TaskQueue, *count)

	ctx := context.Background()
	for i := 0; i < *count; i++ {
		task := model.New(pick(*file, defaultFiles, i), pick(*resolution, model.SupportedResolutions, i))
		body, err := json.Marshal(task)
		if err != nil {
			logger.Fatalf("[PRODUCER] [FATAL] marshal task: %v", err)
		}
		if err := b.Publish(ctx, body); err != nil {
			logger.Fatalf("[PRODUCER] [FATAL] publish task: %v", err)
		}
		logger.Printf("[PRODUCER] Published task ID=%s Filename=%q Res=%q", task.ID, task.Filename, task.Resolution)
		time.Sleep(*interval)
	}

	if *bad {
		payload := []byte(`{"id":"bad-task-payload","filename":`)
		if err := b.Publish(ctx, payload); err != nil {
			logger.Fatalf("[PRODUCER] [FATAL] publish malformed payload: %v", err)
		}
		logger.Printf("[PRODUCER] Published malformed payload (%d bytes) - worker must NACK it to DLQ", len(payload))
	}

	if *unsupported {
		task := model.New("legacy-scan.mov", "8K")
		body, _ := json.Marshal(task)
		if err := b.Publish(ctx, body); err != nil {
			logger.Fatalf("[PRODUCER] [FATAL] publish unsupported task: %v", err)
		}
		logger.Printf("[PRODUCER] Published task ID=%s Filename=%q Res=%q (unsupported)", task.ID, task.Filename, task.Resolution)
	}

	logger.Printf("[PRODUCER] Done, %d message(s) sent to %q", *count+boolToInt(*bad)+boolToInt(*unsupported), broker.TaskQueue)
}

// defaultFiles - демонстраційний набір вхідних файлів для пакетної публікації.
var defaultFiles = []string{"keynote.mp4", "intro.mov", "interview.mkv", "teaser.mp4", "promo.webm"}

// pick повертає explicit, якщо він заданий, інакше - елемент списку за індексом.
func pick(explicit string, list []string, i int) string {
	if explicit != "" {
		return explicit
	}
	return list[i%len(list)]
}

// boolToInt перетворює прапорець у 0 або 1 для підрахунку надісланих повідомлень.
func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
