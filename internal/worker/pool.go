// Package worker містить конкурентний пул обробників черги: фіксовану
// кількість горутин, які незалежно вичитують повідомлення зі спільного каналу
// доставки та підтверджують їх обробку через ACK або NACK.
package worker

import (
	"context"
	"log"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Handler обробляє одне повідомлення. Повернутий nil означає успішну обробку
// (пул надішле ACK), будь-яка помилка - відхилення повідомлення
// (пул надішле NACK із requeue=false, тобто в Dead Letter Exchange).
type Handler func(ctx context.Context, workerID int, delivery amqp.Delivery) error

// Pool - пул із фіксованою кількістю горутин-воркерів.
type Pool struct {
	Size    int
	Handler Handler
	Logger  *log.Logger
}

// Run запускає Size горутин і блокується доти, доки всі вони не завершаться.
// Горутини читають зі спільного каналу deliveries: RabbitMQ сам розподіляє
// повідомлення між ними (round-robin), а QoS prefetch обмежує кількість
// непідтверджених доставок на каналі.
func (p *Pool) Run(ctx context.Context, deliveries <-chan amqp.Delivery) {
	var wg sync.WaitGroup
	for id := 1; id <= p.Size; id++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			p.loop(ctx, workerID, deliveries)
		}(id)
	}
	wg.Wait()
}

// loop - цикл одного воркера. Після скасування контексту горутина дочитує
// поточне повідомлення й завершується: так Graceful Shutdown не втрачає
// завдання, яке вже взято в роботу, і не бере нових.
func (p *Pool) loop(ctx context.Context, workerID int, deliveries <-chan amqp.Delivery) {
	for {
		select {
		case <-ctx.Done():
			return
		case delivery, ok := <-deliveries:
			if !ok {
				return
			}
			if ctx.Err() != nil {
				// Зупинка вже запитана, але в каналі встигло з'явитися
				// повідомлення. Повертаємо його брокеру без обробки.
				if err := delivery.Nack(false, true); err != nil {
					p.Logger.Printf("[WORKER-%d] [ERROR] requeue on shutdown failed: %v", workerID, err)
				}
				return
			}
			p.process(ctx, workerID, delivery)
		}
	}
}

// process викликає обробник і перетворює його результат на підтвердження
// або відхилення доставки.
func (p *Pool) process(ctx context.Context, workerID int, delivery amqp.Delivery) {
	if err := p.Handler(ctx, workerID, delivery); err != nil {
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			p.Logger.Printf("[WORKER-%d] [ERROR] NACK failed: %v", workerID, nackErr)
		}
		return
	}
	if ackErr := delivery.Ack(false); ackErr != nil {
		p.Logger.Printf("[WORKER-%d] [ERROR] ACK failed: %v", workerID, ackErr)
	}
}
