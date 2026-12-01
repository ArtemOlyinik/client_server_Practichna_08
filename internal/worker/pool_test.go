package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/model"
)

// fakeAcker підміняє AMQP-канал: рахує підтвердження та відхилення,
// щоб тест міг перевірити реакцію пулу на помилку обробника.
type fakeAcker struct {
	mu       sync.Mutex
	acks     int
	nacks    int
	requeues []bool
}

func (f *fakeAcker) Ack(uint64, bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks++
	return nil
}

func (f *fakeAcker) Nack(_ uint64, _ bool, requeue bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nacks++
	f.requeues = append(f.requeues, requeue)
	return nil
}

func (f *fakeAcker) Reject(uint64, bool) error { return nil }

func (f *fakeAcker) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.acks, f.nacks
}

func discardLogger() *log.Logger { return log.New(io.Discard, "", 0) }

func TestPoolAcksSuccessAndNacksFailures(t *testing.T) {
	const total = 9
	acker := &fakeAcker{}
	deliveries := make(chan amqp.Delivery, total)
	for i := 0; i < total; i++ {
		body := []byte(`{"ok":true}`)
		if i%3 == 0 {
			body = []byte(`not a json`)
		}
		deliveries <- amqp.Delivery{Body: body, Acknowledger: acker, DeliveryTag: uint64(i)}
	}
	close(deliveries)

	handler := func(_ context.Context, _ int, d amqp.Delivery) error {
		if string(d.Body) != `{"ok":true}` {
			return errors.New("malformed payload")
		}
		return nil
	}
	pool := &Pool{Size: 3, Handler: handler, Logger: discardLogger()}
	pool.Run(context.Background(), deliveries)

	acks, nacks := acker.counts()
	if acks != 6 || nacks != 3 {
		t.Fatalf("want 6 acks and 3 nacks, got %d acks and %d nacks", acks, nacks)
	}
	for _, requeue := range acker.requeues {
		if requeue {
			t.Fatal("failed tasks must be nacked with requeue=false to reach DLX")
		}
	}
}

func TestPoolStopsOnContextCancel(t *testing.T) {
	deliveries := make(chan amqp.Delivery)
	pool := &Pool{
		Size: 2,
		Handler: func(context.Context, int, amqp.Delivery) error {
			return nil
		},
		Logger: discardLogger(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		pool.Run(ctx, deliveries)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pool did not stop after context cancellation")
	}
}

// TestPoolTakesNoNewWorkAfterCancel перевіряє, що після скасування контексту
// жодне нове завдання не потрапляє в обробник, а вже доставлене повідомлення
// повертається в чергу (NACK з requeue=true).
func TestPoolTakesNoNewWorkAfterCancel(t *testing.T) {
	const pending = 6
	deliveries := make(chan amqp.Delivery, pending)
	acker := &fakeAcker{}
	for i := 0; i < pending; i++ {
		deliveries <- amqp.Delivery{Body: []byte(`{"ok":true}`), Acknowledger: acker, DeliveryTag: uint64(i)}
	}

	var handled atomic.Int32
	pool := &Pool{
		Size: 2,
		Handler: func(context.Context, int, amqp.Delivery) error {
			handled.Add(1)
			return nil
		},
		Logger: discardLogger(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pool.Run(ctx, deliveries)

	if got := handled.Load(); got != 0 {
		t.Fatalf("handler must not be called after cancel, got %d calls", got)
	}
	acks, _ := acker.counts()
	if acks != 0 {
		t.Fatalf("no ACK expected after cancel, got %d", acks)
	}
	// Частину доставок горутини можуть устигнути повернути в чергу явно,
	// решту брокер поверне після закриття каналу. У будь-якому разі
	// жодна з них не повинна бути підтверджена або оброблена.
	for _, requeue := range acker.requeues {
		if !requeue {
			t.Fatal("deliveries returned on shutdown must use requeue=true")
		}
	}
}

func TestProcessorHandlesValidTask(t *testing.T) {
	task := model.New("keynote.mp4", "1080p")
	body, _ := json.Marshal(task)

	acker := &fakeAcker{}
	proc := &Processor{Logger: discardLogger(), Delay: 5 * time.Millisecond}
	if err := proc.Handle(context.Background(), 1, amqp.Delivery{Body: body, Acknowledger: acker}); err != nil {
		t.Fatalf("valid task must be processed, got %v", err)
	}
}

func TestProcessorRejectsBrokenPayload(t *testing.T) {
	proc := &Processor{Logger: discardLogger(), Delay: time.Millisecond}

	cases := map[string][]byte{
		"malformed json":         []byte(`{"id":"bad-task-payload","filename":`),
		"unsupported resolution": mustJSON(model.New("legacy.mov", "8K")),
		"empty task":             []byte(`{}`),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			err := proc.Handle(context.Background(), 2, amqp.Delivery{Body: body, Acknowledger: &fakeAcker{}})
			if err == nil {
				t.Fatal("invalid task must return an error so the pool sends NACK")
			}
		})
	}
}

func mustJSON(task model.VideoTask) []byte {
	body, err := json.Marshal(task)
	if err != nil {
		panic(err)
	}
	return body
}
