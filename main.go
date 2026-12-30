package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/ai"
	"github.com/potatoenergy/telegram-ai-replier/internal/config"
	"github.com/potatoenergy/telegram-ai-replier/internal/core"
	"github.com/potatoenergy/telegram-ai-replier/internal/handler"
	"github.com/potatoenergy/telegram-ai-replier/internal/statuspage"
	"github.com/potatoenergy/telegram-ai-replier/internal/telegram"
	"github.com/potatoenergy/telegram-ai-replier/internal/transport"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration Error: %v\n", err)
		os.Exit(1)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Fatal error: %v\n", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	bot, err := telegram.NewBot(cfg.BotToken, cfg.APIBaseURL, cfg.ProxyURL)
	if err != nil {
		return err
	}
	provider, err := buildProvider(cfg)
	if err != nil {
		return err
	}
	rl := core.NewRateLimiter(cfg.RateLimitWindow, cfg.RateLimitMaxRequests)
	history := core.NewChatHistory(cfg.ChatHistorySize)
	safety := core.NewSafetyFilter(cfg.IgnoreUserIDs, cfg.IgnoreUserPatterns,
		cfg.ChatResponseProbability, cfg.MinResponseDelay, cfg.MaxResponseDelay, cfg.MaxMessageLength)
	h := handler.New(bot, provider, cfg, rl, history, safety)
	var wg sync.WaitGroup

	if cfg.UpdateMode == "polling" {
		log.Println("Starting in POLLING mode...")
		log.Println("Deleting existing webhook...")
		if err := bot.DeleteWebhook(ctx, true); err != nil {
			return fmt.Errorf("failed to delete webhook: %w", err)
		}
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", transport.Healthz)
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if (r.URL.Path != "/" && r.URL.Path != "/bot.php") ||
				(r.Method != http.MethodGet && r.Method != http.MethodHead) {
				http.NotFound(w, r)
				return
			}
			renderStatus(r.Context(), w, cfg, bot, rl, nil)
		})
		srv := newServer(cfg, mux)
		go serve(srv)
		transport.RunPolling(ctx, bot, h, cfg.PollingTimeout)
		log.Println("Received shutdown signal...")
		return shutdown(srv, &wg)
	}

	log.Println("Starting in WEBHOOK mode...")
	if err := ensureWebhook(ctx, bot, cfg); err != nil {
		return err
	}
	srv := newServer(cfg, transport.WebhookHandler(h, func(w http.ResponseWriter, r *http.Request) {
		info, err := bot.GetWebhookInfo(r.Context())
		if err != nil {
			log.Printf("getWebhookInfo: %v", err)
			info = nil
		}
		renderStatus(r.Context(), w, cfg, bot, rl, info)
	}, cfg.WebhookSecret, &wg))
	go serve(srv)
	<-ctx.Done()
	log.Println("Received shutdown signal...")
	return shutdown(srv, &wg)
}

func newServer(cfg *config.Config, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
}

func serve(srv *http.Server) {
	log.Printf("HTTP server listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("HTTP server error: %v", err)
	}
}

func buildProvider(cfg *config.Config) (ai.Provider, error) {
	if cfg.AIProvider == "openai" {
		return ai.NewOpenAIProvider(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL,
			cfg.AISystemPrompt, cfg.ProxyURL, cfg.AIMaxTokens, cfg.AITemperature)
	}
	return ai.NewOllamaProvider(cfg.OllamaURL, cfg.OllamaModel,
		cfg.AISystemPrompt, cfg.ProxyURL, cfg.AIMaxTokens, cfg.AITemperature)
}

func ensureWebhook(ctx context.Context, bot *telegram.Bot, cfg *config.Config) error {
	info, err := bot.GetWebhookInfo(ctx)
	if err != nil {
		return fmt.Errorf("failed to get webhook info (check PROXY_URL and network): %w", err)
	}
	if info.URL != cfg.WebhookURL || !sameUpdates(info.AllowedUpdates) {
		if err := bot.SetWebhook(ctx, cfg.WebhookURL, cfg.WebhookSecret); err != nil {
			return fmt.Errorf("failed to set webhook: %w", err)
		}
		log.Printf("Webhook set to: %s", cfg.WebhookURL)
	} else if cfg.Debug {
		log.Printf("Webhook already configured: %s", cfg.WebhookURL)
		if info.PendingUpdateCount > 0 {
			log.Printf("Pending updates: %d", info.PendingUpdateCount)
		}
		if info.LastErrorMessage != "" {
			log.Printf("Last webhook error: %s (date: %d)", info.LastErrorMessage, info.LastErrorDate)
		}
	}
	return nil
}

func sameUpdates(got []string) bool {
	if len(got) != len(telegram.AllowedUpdates) {
		return false
	}
	set := make(map[string]bool, len(got))
	for _, v := range got {
		set[v] = true
	}
	for _, v := range telegram.AllowedUpdates {
		if !set[v] {
			return false
		}
	}
	return true
}

func renderStatus(ctx context.Context, w http.ResponseWriter, cfg *config.Config, bot *telegram.Bot, rl *core.RateLimiter, info *telegram.WebhookInfo) {
	api := bot.CheckApiAvailability(ctx)
	rlSt := rl.Status()

	var issues []string
	webhookOK := false
	if cfg.UpdateMode == "webhook" {
		webhookOK = info != nil && info.URL == cfg.WebhookURL
		if !webhookOK {
			issues = append(issues, "Webhook is not configured correctly")
		} else if info.LastErrorMessage != "" {
			issues = append(issues, "Webhook delivery failed: "+info.LastErrorMessage)
		} else if info.PendingUpdateCount > 0 {
			issues = append(issues, fmt.Sprintf("Pending updates: %d messages waiting", info.PendingUpdateCount))
		}
	} else {
		issues = append(issues, "Running in long polling mode (webhook disabled)")
	}
	if !api.Available {
		msg := api.Error
		if msg == "" {
			msg = "Connection failed"
		}
		issues = append(issues, "Telegram API unreachable: "+msg)
	}
	if !rlSt.Available {
		issues = append(issues, "Rate Limiter is inactive")
	}
	systemOK := api.Available && rlSt.Available && (cfg.UpdateMode == "polling" || webhookOK)

	modeLabel, model := "Webhook", cfg.OllamaModel
	if cfg.UpdateMode == "polling" {
		modeLabel = "Long Polling"
	}
	if cfg.AIProvider == "openai" {
		model = cfg.OpenAIModel
	}
	ignoreIDs, patterns := "None", "None"
	if len(cfg.IgnoreUserIDs) > 0 {
		parts := make([]string, len(cfg.IgnoreUserIDs))
		for i, id := range cfg.IgnoreUserIDs {
			parts[i] = fmt.Sprint(id)
		}
		ignoreIDs = strings.Join(parts, ",")
	}
	if len(cfg.IgnoreUserPatterns) > 0 {
		patterns = strings.Join(cfg.IgnoreUserPatterns, ",")
	}
	d := statuspage.Data{
		StatusText: "Issues Detected", StatusClass: "status-error",
		Issues: issues, ModeLabel: modeLabel, AIProvider: cfg.AIProvider, AIModel: model,
		MinDelay: cfg.MinResponseDelay, MaxDelay: cfg.MaxResponseDelay,
		Probability: cfg.ChatResponseProbability, MaxLength: cfg.MaxMessageLength,
		IgnoreIDs: ignoreIDs, IgnorePatterns: patterns,
		ShowDiagnostics: true, APITime: api.Time, APIIP: api.IP,
		ProxyEnabled: cfg.ProxyURL != "", RateLimiterType: rlSt.Type,
	}
	if systemOK {
		d.StatusText, d.StatusClass = "Operational", "status-ok"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := statuspage.Render(w, d); err != nil {
		log.Printf("Status page render error: %v", err)
	}
}

func shutdown(srv *http.Server, wg *sync.WaitGroup) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		log.Println("In-flight updates abandoned after 20s")
	}
	return err
}