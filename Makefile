.PHONY: up down ps producer worker server hls test fmt clean

# Підняти RabbitMQ у Docker
up:
	docker compose up -d
	docker compose ps

# Зупинити та видалити контейнер
down:
	docker compose down

# Стан контейнера й черг
ps:
	docker compose ps
	docker exec rabbitmq-service rabbitmqctl list_queues name messages consumers

# Опублікувати 5 завдань у чергу
producer:
	go run ./cmd/producer -count 5

# Демонстрація DLX: коректне завдання + пошкоджений JSON + непідтримувана роздільність
demo-dlx:
	go run ./cmd/producer -count 1 -bad -unsupported

# Запустити пул воркерів (3 горутини, prefetch=3)
worker:
	go run ./cmd/worker -workers 3 -prefetch 3

# HTTP-сервер роздачі HLS
server:
	go run ./cmd/server -addr :8080

# Перекодувати test.mp4 у HLS-маніфест і сегменти
hls:
	mkdir -p hls
	ffmpeg -y -i test.mp4 -c:v copy -c:a copy -hls_time 3 -hls_list_size 0 \
		-hls_segment_filename "hls/segment_%03d.ts" hls/playlist.m3u8

test:
	go vet ./...
	go test -count=1 -race ./...

fmt:
	gofmt -l -w .

clean:
	rm -rf hls
