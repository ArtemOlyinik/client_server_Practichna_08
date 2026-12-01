// Command server роздає HLS-потік і демонстраційну сторінку плеєра.
//
//	go run ./cmd/server -addr :8080
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ArtemOlyinik/client_server_Practichna_08/internal/media"
)

func main() {
	addr := flag.String("addr", ":8080", "адреса HTTP-сервера")
	hlsDir := flag.String("hls", "hls", "каталог із маніфестом і сегментами HLS")
	staticDir := flag.String("static", "static", "каталог зі статичними файлами плеєра")
	flag.Parse()

	logger := log.New(os.Stdout, "", log.LstdFlags)
	srv := &media.Server{HLSDir: *hlsDir, StaticDir: *staticDir, Logger: logger}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Printf("[SERVER] Media streaming server started on http://localhost%s", *addr)
		logger.Printf("[SERVER] Manifest: http://localhost%s/hls/playlist.m3u8", *addr)
		logger.Printf("[SERVER] Player:   http://localhost%s/", *addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("[SERVER] [FATAL] %v", err)
		}
	}()

	<-ctx.Done()
	logger.Printf("[SERVER] Shutdown signal received, stopping HTTP server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Printf("[SERVER] [ERROR] graceful shutdown: %v", err)
	}
	logger.Printf("[SERVER] Server stopped")
}
