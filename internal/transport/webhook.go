package transport

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/handler"
	"github.com/potatoenergy/telegram-ai-replier/internal/telegram"
)

func Healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	io.WriteString(w, "ok")
}

func WebhookHandler(h *handler.UpdateHandler, status http.HandlerFunc, secret string, wg *sync.WaitGroup) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", Healthz)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/bot.php" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodPost:
			if secret != "" {
				got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
				if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
					http.Error(w, "Forbidden", http.StatusForbidden)
					return
				}
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
			if err != nil {
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			if len(body) == 0 {
				w.WriteHeader(http.StatusOK)
				return
			}
			var u telegram.Update
			if err := json.Unmarshal(body, &u); err != nil {
				log.Printf("JSON Decode Error: %v", err)
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			// Мгновенный 200 + отвязанный контекст: обрыв соединения
			// Telegram не отменяет генерацию и отправку ответа.
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				h.Handle(ctx, &u)
			}()
			w.WriteHeader(http.StatusOK)
		case http.MethodGet, http.MethodHead:
			status(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	return mux
}