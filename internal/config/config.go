package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	UpdateMode    string
	BotToken      string
	WebhookURL    string
	WebhookSecret string
	APIBaseURL    string
	Port          string
	Debug         bool

	AdminIDs        []int64
	BusinessOwnerID int64 // 0 = не задан

	AIProvider     string
	OpenAIAPIKey   string
	OpenAIModel    string
	OpenAIBaseURL  string
	OllamaURL      string
	OllamaModel    string
	AIMaxTokens    int
	AITemperature  float64
	AISystemPrompt string

	ChatHistorySize int
	ProxyURL        string

	RateLimitWindow      int
	RateLimitMaxRequests int

	MinResponseDelay        int
	MaxResponseDelay        int
	ChatResponseProbability float64
	IgnoreUserIDs           []int64
	IgnoreUserPatterns      []string
	MaxMessageLength        int

	PollingTimeout int
}

func Load() (*Config, error) {
	c := &Config{
		UpdateMode:              strings.ToLower(env("UPDATE_MODE", "webhook")),
		BotToken:                env("BOT_TOKEN", ""),
		WebhookURL:              env("TELEGRAM_WEBHOOK_URL", ""),
		WebhookSecret:           env("TELEGRAM_WEBHOOK_SECRET", ""),
		APIBaseURL:              env("TELEGRAM_API_BASE_URL", "https://api.telegram.org"),
		Port:                    env("PORT", "80"),
		Debug:                   env("DEBUG", "false") == "true",
		AIProvider:              env("AI_PROVIDER", ""),
		OpenAIAPIKey:            env("OPENAI_API_KEY", ""),
		OpenAIModel:             env("OPENAI_MODEL", "gpt-3.5-turbo"),
		OpenAIBaseURL:           env("OPENAI_BASE_URL", ""),
		OllamaURL:               env("OLLAMA_URL", "http://host.docker.internal:11434"),
		OllamaModel:             env("OLLAMA_MODEL", "llama3.2"),
		AIMaxTokens:             envInt("AI_MAX_TOKENS", 500),
		AITemperature:           envFloat("AI_TEMPERATURE", 0.7),
		AISystemPrompt:          env("AI_SYSTEM_PROMPT", ""),
		ChatHistorySize:         envInt("CHAT_HISTORY_SIZE", 10),
		ProxyURL:                env("PROXY_URL", ""),
		RateLimitWindow:         envInt("RATE_LIMIT_WINDOW", 60),
		RateLimitMaxRequests:    envInt("RATE_LIMIT_MAX_REQUESTS", 5),
		MinResponseDelay:        envInt("MIN_RESPONSE_DELAY", 3000),
		MaxResponseDelay:        envInt("MAX_RESPONSE_DELAY", 8000),
		ChatResponseProbability: envFloat("CHAT_RESPONSE_PROBABILITY", 1.0),
		IgnoreUserPatterns:      splitList(env("IGNORE_USER_PATTERNS", "")),
		MaxMessageLength:        envInt("MAX_MESSAGE_LENGTH", 4096),
		PollingTimeout:          envInt("POLLING_TIMEOUT", 30),
	}
	c.AdminIDs = parseIDs(env("ADMIN_USER_IDS", ""))
	c.IgnoreUserIDs = parseIDs(env("IGNORE_USER_IDS", ""))
	if v := env("BUSINESS_USER_ID", ""); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			c.BusinessOwnerID = id
		}
	}

	if c.UpdateMode != "webhook" && c.UpdateMode != "polling" {
		return nil, fmt.Errorf("invalid UPDATE_MODE: '%s'. Must be 'webhook' or 'polling'", c.UpdateMode)
	}
	if c.BotToken == "" {
		return nil, fmt.Errorf("BOT_TOKEN must be set")
	}
	if c.UpdateMode == "webhook" && c.WebhookURL == "" {
		return nil, fmt.Errorf("TELEGRAM_WEBHOOK_URL must be set when UPDATE_MODE=webhook")
	}
	if c.WebhookSecret != "" && !validSecret(c.WebhookSecret) {
		return nil, fmt.Errorf("invalid TELEGRAM_WEBHOOK_SECRET: allowed 1-256 chars of A-Z, a-z, 0-9, '_', '-'")
	}
	if p, err := strconv.Atoi(c.Port); err != nil || p < 1 || p > 65535 {
		return nil, fmt.Errorf("invalid PORT: %q", c.Port)
	}
	if len(c.AdminIDs) == 0 && c.BusinessOwnerID == 0 {
		return nil, fmt.Errorf("at least one of ADMIN_USER_IDS or BUSINESS_USER_ID must be set")
	}
	if c.BusinessOwnerID != 0 && !containsID(c.AdminIDs, c.BusinessOwnerID) {
		c.AdminIDs = append(c.AdminIDs, c.BusinessOwnerID)
	}
	switch c.AIProvider {
	case "openai":
		if c.OpenAIAPIKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY must be set when AI_PROVIDER=openai")
		}
	case "ollama":
	default:
		return nil, fmt.Errorf("unsupported AI_PROVIDER: '%s'. Must be 'openai' or 'ollama'", c.AIProvider)
	}

	// Клампы числовых значений
	c.AIMaxTokens = clampInt(c.AIMaxTokens, 1, 128000)
	c.AITemperature = clampFloat(c.AITemperature, 0, 2)
	c.ChatHistorySize = clampInt(c.ChatHistorySize, 1, 1000)
	c.RateLimitWindow = clampInt(c.RateLimitWindow, 1, 86400)
	c.RateLimitMaxRequests = clampInt(c.RateLimitMaxRequests, 1, 10000)
	c.MinResponseDelay = clampInt(c.MinResponseDelay, 0, 60000)
	c.MaxResponseDelay = clampInt(c.MaxResponseDelay, 0, 60000)
	if c.MaxResponseDelay < c.MinResponseDelay {
		c.MaxResponseDelay = c.MinResponseDelay
	}
	c.ChatResponseProbability = clampFloat(c.ChatResponseProbability, 0, 1)
	c.MaxMessageLength = clampInt(c.MaxMessageLength, 4, 4096)
	c.PollingTimeout = clampInt(c.PollingTimeout, 1, 50)

	return c, nil
}

func (c *Config) IsAdmin(id int64) bool         { return containsID(c.AdminIDs, id) }
func (c *Config) IsBusinessOwner(id int64) bool { return c.BusinessOwnerID != 0 && id == c.BusinessOwnerID }

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(env(k, "")); err == nil {
		return v
	}
	return def
}

func envFloat(k string, def float64) float64 {
	if v, err := strconv.ParseFloat(env(k, ""), 64); err == nil {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseIDs(s string) []int64 {
	var out []int64
	for _, p := range splitList(s) {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func validSecret(s string) bool {
	if len(s) < 1 || len(s) > 256 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}