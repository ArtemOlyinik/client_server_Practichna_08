// Command worker - фоновий сервіс, що конкурентно обробляє завдання з черги
// video_tasks. Використовує ручне підтвердження доставки (autoAck=false),
// обмеження QoS prefetch і пул горутин, а некоректні повідомлення відправляє
// в Dead Letter Exchange.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/broker"
	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/worker"
)

func main() {
	amqpURL := flag.String("amqp", "amqp://guest:guest@localhost:5672/", "URL підключення до RabbitMQ")
	size := flag.Int("workers", 3, "кількість горутин у пулі")
	prefetch := flag.Int("prefetch", 3, "ліміт непідтверджених доставок (QoS prefetch)")
	delay := flag.Duration("delay", time.Second, "імітація тривалості обробки одного завдання")
	flag.Parse()

	logger := log.New(os.Stdout, "", log.LstdFlags)
	logger.Printf("[WORKER] Connecting to RabbitMQ at %s...", *amqpURL)

	b, err := broker.Dial(*amqpURL)
	if err != nil {
		logger.Fatalf("[WORKER] [FATAL] %v", err)
	}
	defer b.Close()

	ch := b.Channel()
	if err := broker.DeclareTopology(ch); err != nil {
		logger.Fatalf("[WORKER] [FATAL] %v", err)
	}
	logger.Printf("[WORKER] Successfully connected. Queues %q and %q are declared, DLX %q is bound",
		broker.TaskQueue, broker.DeadLetterQueue, broker.DeadLetterExchange)

	if err := ch.Qos(*prefetch, 0, false); err != nil {
		logger.Fatalf("[WORKER] [FATAL] set QoS: %v", err)
	}

	deliveries, err := ch.Consume(
		broker.TaskQueue,
		"",    // ім'я споживача генерує брокер
		false, // autoAck=false: підтверджуємо вручну після обробки
		false, // exclusive
		false, // noLocal
		false, // noWait
		nil,
	)
	if err != nil {
		logger.Fatalf("[WORKER] [FATAL] consume: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Printf("[WORKER] Starting Worker Pool with %d concurrent goroutines (QoS Prefetch=%d)...", *size, *prefetch)
	pool := &worker.Pool{
		Size:    *size,
		Handler: (&worker.Processor{Logger: logger, Delay: *delay}).Handle,
		Logger:  logger,
	}

	// Run блокується, доки всі горутини не завершать поточні завдання.
	pool.Run(ctx, deliveries)
	logger.Printf("[WORKER] All goroutines finished, shutting down gracefully")
}
