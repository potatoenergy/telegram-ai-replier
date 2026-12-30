package commands

import (
	"context"
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"

	"github.com/potatoenergy/telegram-ai-replier/internal/config"
	"github.com/potatoenergy/telegram-ai-replier/internal/core"
	"github.com/potatoenergy/telegram-ai-replier/internal/telegram"
)

type Command interface {
	Name() string
	Description() string
	Execute(ctx context.Context, bot *telegram.Bot, chatID int64, businessConnectionID string)
}

func esc(s string) string { return html.EscapeString(s) }

func send(ctx context.Context, bot *telegram.Bot, chatID int64, connID, text string) {
	if err := bot.SendMessage(ctx, telegram.SendMessageParams{
		ChatID: chatID, Text: text, ParseMode: "HTML", BusinessConnectionID: connID,
	}); err != nil {
		log.Printf("Failed to send command response: %v", err)
	}
}

func joinIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

// ---------- /start ----------

type StartCommand struct{ cfg *config.Config }

func NewStartCommand(cfg *config.Config) *StartCommand { return &StartCommand{cfg: cfg} }
func (c *StartCommand) Name() string                   { return "/start" }
func (c *StartCommand) Description() string            { return "Show admin configuration panel" }

func (c *StartCommand) Execute(ctx context.Context, bot *telegram.Bot, chatID int64, connID string) {
	cfg := c.cfg
	modeLabel := "Webhook"
	if cfg.UpdateMode == "polling" {
		modeLabel = "Long Polling"
	}
	owner := "Not Set"
	if cfg.BusinessOwnerID != 0 {
		owner = strconv.FormatInt(cfg.BusinessOwnerID, 10)
	}
	admins := "Not Set"
	if len(cfg.AdminIDs) > 0 {
		admins = joinIDs(cfg.AdminIDs)
	}
	var b strings.Builder
	b.WriteString("<b>Telegram AI Replier - Admin Panel</b>\n\n")
	b.WriteString("<b>Update Method</b>\n└ Mode: <code>" + modeLabel + "</code>\n\n")
	b.WriteString("<b>Telegram Settings</b>\n")
	b.WriteString("├ BUSINESS_USER_ID: <code>" + esc(owner) + "</code>\n")
	b.WriteString("├ ADMIN_USER_IDS: <code>" + esc(admins) + "</code>\n")
	if cfg.UpdateMode == "webhook" {
		b.WriteString("├ WEBHOOK_URL: <code>" + esc(cfg.WebhookURL) + "</code>\n")
	}
	b.WriteString("└ API_BASE_URL: <code>" + esc(cfg.APIBaseURL) + "</code>\n\n")
	b.WriteString("<b>AI Configuration</b>\n")
	b.WriteString("├ Provider: <code>" + esc(cfg.AIProvider) + "</code>\n")
	if cfg.AIProvider == "openai" {
		b.WriteString("├ Model: <code>" + esc(cfg.OpenAIModel) + "</code>\n")
		base := cfg.OpenAIBaseURL
		if base == "" {
			base = "Default"
		}
		b.WriteString("├ Base URL: <code>" + esc(base) + "</code>\n")
	} else {
		b.WriteString("├ Ollama URL: <code>" + esc(cfg.OllamaURL) + "</code>\n")
		b.WriteString("├ Model: <code>" + esc(cfg.OllamaModel) + "</code>\n")
	}
	b.WriteString(fmt.Sprintf("├ Max Tokens: <code>%d</code>\n", cfg.AIMaxTokens))
	b.WriteString(fmt.Sprintf("├ Temperature: <code>%g</code>\n", cfg.AITemperature))
	prompt := []rune(cfg.AISystemPrompt)
	snippet := string(prompt)
	if len(prompt) > 50 {
		snippet = string(prompt[:50]) + "..."
	}
	b.WriteString("└ System Prompt: <code>" + esc(snippet) + "</code>\n\n")
	b.WriteString("<b>Network & Limits</b>\n")
	proxy := "Not Set"
	if cfg.ProxyURL != "" {
		proxy = "Configured"
	}
	b.WriteString("├ Proxy: <code>" + proxy + "</code>\n")
	b.WriteString(fmt.Sprintf("├ Rate Limit: <code>%d req / %ds</code>\n", cfg.RateLimitMaxRequests, cfg.RateLimitWindow))
	debug := "Disabled"
	if cfg.Debug {
		debug = "Enabled"
	}
	b.WriteString("└ Debug: <code>" + debug + "</code>\n\n")
	b.WriteString("<b>Safety & Timing</b>\n")
	b.WriteString(fmt.Sprintf("├ Response Delay: <code>%d-%dms</code>\n", cfg.MinResponseDelay, cfg.MaxResponseDelay))
	b.WriteString(fmt.Sprintf("├ Response Probability: <code>%g</code>\n", cfg.ChatResponseProbability))
	b.WriteString(fmt.Sprintf("├ Max Message Length: <code>%d</code>\n", cfg.MaxMessageLength))
	ignoreIDs := "None"
	if len(cfg.IgnoreUserIDs) > 0 {
		ignoreIDs = joinIDs(cfg.IgnoreUserIDs)
	}
	patterns := "None"
	if len(cfg.IgnoreUserPatterns) > 0 {
		patterns = strings.Join(cfg.IgnoreUserPatterns, ",")
	}
	b.WriteString("├ Ignore User IDs: <code>" + esc(ignoreIDs) + "</code>\n")
	b.WriteString("└ Ignore Patterns: <code>" + esc(patterns) + "</code>\n\n")
	b.WriteString("<b>Available Commands</b>\n")
	b.WriteString("├ /start — Show this panel\n")
	b.WriteString("├ /status — System diagnostics\n")
	b.WriteString("└ /clear — Reset chat history (in business chat)\n\n")
	b.WriteString("✅ Bot is active and processing messages.")
	send(ctx, bot, chatID, connID, b.String())
}

// ---------- /status ----------

type StatusCommand struct {
	cfg *config.Config
	rl  *core.RateLimiter
}

func NewStatusCommand(cfg *config.Config, rl *core.RateLimiter) *StatusCommand {
	return &StatusCommand{cfg: cfg, rl: rl}
}
func (c *StatusCommand) Name() string        { return "/status" }
func (c *StatusCommand) Description() string { return "System diagnostics and health check" }

func (c *StatusCommand) Execute(ctx context.Context, bot *telegram.Bot, chatID int64, connID string) {
	api := bot.CheckApiAvailability(ctx)
	rl := c.rl.Status()
	icon, text := "❌", "Issues Detected"
	if api.Available && rl.Available {
		icon, text = "✅", "Operational"
	}
	yesNo := func(v bool) string {
		if v {
			return "Yes"
		}
		return "No"
	}
	var b strings.Builder
	b.WriteString("<b>System Status: " + icon + " " + text + "</b>\n\n")
	b.WriteString("<b>Telegram API</b>\n")
	b.WriteString("├ Available: <code>" + yesNo(api.Available) + "</code>\n")
	b.WriteString(fmt.Sprintf("├ Response Time: <code>%gs</code>\n", api.Time))
	b.WriteString("├ Remote IP: <code>" + esc(api.IP) + "</code>\n")
	b.WriteString("└ Proxy: <code>" + esc(api.ProxyUsed) + "</code>\n\n")
	b.WriteString("<b>Rate Limiter</b>\n")
	b.WriteString("├ Type: <code>" + esc(rl.Type) + "</code>\n")
	b.WriteString(fmt.Sprintf("└ Active Keys: <code>%d</code>\n\n", rl.ActiveKeys))
	b.WriteString("<b>Update Mode</b>\n└ <code>" + strings.ToUpper(c.cfg.UpdateMode) + "</code>\n")
	send(ctx, bot, chatID, connID, b.String())
}

// ---------- /clear ----------

type ClearCommand struct{ history *core.ChatHistory }

func NewClearCommand(h *core.ChatHistory) *ClearCommand { return &ClearCommand{history: h} }
func (c *ClearCommand) Name() string                    { return "/clear" }
func (c *ClearCommand) Description() string             { return "Reset AI conversation history for current chat" }

func (c *ClearCommand) Execute(ctx context.Context, bot *telegram.Bot, chatID int64, connID string) {
	c.history.Clear(chatID)
	send(ctx, bot, chatID, connID, "🧹 Контекст диалога очищен.")
}