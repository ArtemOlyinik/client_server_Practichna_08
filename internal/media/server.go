// Package media реалізує HTTP-сервер роздачі HLS-потоку: віддає маніфести
// .m3u8 і медіасегменти .ts з коректними MIME-типами, заголовками кешування
// та підтримкою CORS.
package media

import (
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// fileKind описує, як саме віддавати файл певного розширення.
type fileKind struct {
	contentType  string
	cacheControl string
}

// kinds - таблиця відповідності розширень файлів заголовкам HTTP.
// Саме вона гарантує, що .m3u8 не поїде як text/plain, а .ts - як
// application/octet-stream, незалежно від налаштувань системи.
var kinds = map[string]fileKind{
	".m3u8": {"application/vnd.apple.mpegurl", "no-cache"},
	".ts":   {"video/MP2T", "public, max-age=3600"},
	".m4s":  {"video/iso.segment", "public, max-age=3600"},
	".mp4":  {"video/mp4", "public, max-age=3600"},
	".vtt":  {"text/vtt; charset=utf-8", "public, max-age=3600"},
}

// Server роздає HLS-контент і демонстраційну вебсторінку.
type Server struct {
	// HLSDir - каталог із маніфестом і сегментами (за замовчуванням hls).
	HLSDir string
	// StaticDir - каталог зі статичними файлами плеєра (за замовчуванням static).
	StaticDir string
	Logger    *log.Logger
}

// Handler збирає маршрутизатор:
//   - /hls/ - медіафайли з HLSDir через middleware MIME-типів;
//   - /static/ - статичні файли плеєра;
//   - /healthz - перевірка живості сервера;
//   - / - демонстраційна сторінка index.html.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("/hls/", s.logging(MIME(http.StripPrefix("/hls/", s.hlsHandler()))))
	mux.Handle("/static/", s.logging(http.StripPrefix("/static/", http.FileServer(http.Dir(s.StaticDir)))))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", s.logging(http.FileServer(http.Dir(s.StaticDir))))

	return mux
}

// hlsHandler віддає файли з каталогу HLSDir і не дозволяє вийти за його межі
// через символи .. у шляху.
func (s *Server) hlsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		full := filepath.Join(s.HLSDir, filepath.FromSlash(clean))
		rel, err := filepath.Rel(s.HLSDir, full)
		if err != nil || strings.HasPrefix(rel, "..") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		file, err := os.Open(full)
		if err != nil {
			http.Error(w, "cannot open file", http.StatusInternalServerError)
			return
		}
		defer file.Close()

		// ServeContent, а не io.Copy: він коректно обробляє Range-запити,
		// які надсилає hls.js і VLC під час перемотування.
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	})
}

// MIME встановлює Content-Type, Cache-Control і дозволяє крос-доменне
// завантаження медіа з будь-якого походження.
func MIME(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Access-Control-Allow-Origin", "*")
		header.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		header.Set("Access-Control-Allow-Headers", "Range")
		header.Set("Access-Control-Expose-Headers", "Content-Length, Content-Range")

		if kind, ok := kinds[strings.ToLower(path.Ext(r.URL.Path))]; ok {
			header.Set("Content-Type", kind.contentType)
			header.Set("Cache-Control", kind.cacheControl)
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// statusRecorder запам'ятовує код відповіді та кількість відданих байтів,
// щоб middleware журналювання могло показати їх у логах.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	return n, err
}

// logging пише рядок на кожен запит у форматі, наведеному в завданні.
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		contentType := w.Header().Get("Content-Type")
		if contentType == "" {
			// Go видаляє Content-Type з відповідей 304 Not Modified, тому для
			// журналу беремо тип із таблиці розширень.
			if kind, ok := kinds[strings.ToLower(path.Ext(r.URL.Path))]; ok {
				contentType = kind.contentType
			} else {
				contentType = "unknown"
			}
		}
		s.Logger.Printf("[HTTP] %s %s %d %s Content-Type: %s [Bytes: %d]",
			r.Method, r.URL.Path, rec.status, http.StatusText(rec.status), contentType, rec.bytes)
	})
}
