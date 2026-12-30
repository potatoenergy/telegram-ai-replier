package handler

import (
	"context"
	"log"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/ai"
	"github.com/potatoenergy/telegram-ai-replier/internal/commands"
	"github.com/potatoenergy/telegram-ai-replier/internal/config"
	"github.com/potatoenergy/telegram-ai-replier/internal/core"
	"github.com/potatoenergy/telegram-ai-replier/internal/telegram"
)

type UpdateHandler struct {
	bot      *telegram.Bot
	ai       ai.Provider
	cfg      *config.Config
	rl       *core.RateLimiter
	history  *core.ChatHistory
	safety   *core.SafetyFilter
	commands map[string]commands.Command
	locks    sync.Map // chatID -> *sync.Mutex
}

func New(bot *telegram.Bot, provider ai.Provider, cfg *config.Config, rl *core.RateLimiter, h *core.ChatHistory, s *core.SafetyFilter) *UpdateHandler {
	uh := &UpdateHandler{
		bot: bot, ai: provider, cfg: cfg, rl: rl, history: h, safety: s,
		commands: make(map[string]commands.Command),
	}
	for _, c := range []commands.Command{
		commands.NewStartCommand(cfg),
		commands.NewStatusCommand(cfg, rl),
		commands.NewClearCommand(h),
	} {
		uh.commands[c.Name()] = c
	}
	return uh
}

// Сериализация апдейтов одного чата: история user/assistant не перемешивается.
func (h *UpdateHandler) withChatLock(chatID int64, fn func()) {
	v, _ := h.locks.LoadOrStore(chatID, new(sync.Mutex))
	mu := v.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	fn()
}

func (h *UpdateHandler) Handle(ctx context.Context, u *telegram.Update) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Update handling panic: %v\n%s", r, debug.Stack())
		}
	}()
	if h.cfg.Debug {
		log.Printf("Received update #%d", u.UpdateID)
	}
	switch {
	case u.BusinessConnection != nil:
		c := u.BusinessConnection
		if !c.IsEnabled || !c.Rights.CanReply {
			log.Printf("[Business Connection] ID: %s - DISABLED or no can_reply rights!", c.ID)
		} else {
			log.Printf("[Business Connection] ID: %s - active.", c.ID)
		}
	case u.BusinessMessage != nil:
		m := u.BusinessMessage
		h.withChatLock(m.Chat.ID, func() { h.handleBusinessMessage(ctx, m) })
	case u.DeletedBusinessMessages != nil:
		d := u.DeletedBusinessMessages
		log.Printf("[Business Messages Deleted] Connection: %s, Chat: %d", d.BusinessConnectionID, d.Chat.ID)
	case u.Message != nil:
		m := u.Message
		h.withChatLock(m.Chat.ID, func() { h.handleMessage(ctx, m) })
	}
}

func (h *UpdateHandler) handleBusinessMessage(ctx context.Context, m *telegram.Message) {
	text := m.Text
	if text == "" {
		text = m.Caption
	}
	connID, chatID := m.BusinessConnectionID, m.Chat.ID
	var senderID int64
	var username, firstName string
	if m.From != nil {
		senderID, username, firstName = m.From.ID, m.From.Username, m.From.FirstName
	}
	if h.cfg.Debug {
		log.Printf("[Business Message] From: %d (%s), Chat: %d, ConnID: %s, Text: %.50s",
			senderID, username, chatID, connID, text)
	}
	if m.From != nil && h.safety.ShouldIgnore(senderID, username, firstName) {
		if h.cfg.Debug {
			log.Printf("[Business Message] Ignored by SafetyFilter (ID: %d).", senderID)
		}
		return
	}
	if text == "" || connID == "" || chatID == 0 || m.MessageID == 0 {
		log.Printf("[Business Message] Skipped: missing required fields (text=%t, connID=%t, chatID=%t, msgID=%t)",
			text != "", connID != "", chatID != 0, m.MessageID != 0)
		return
	}
	isOwner := h.cfg.IsBusinessOwner(senderID)
	isAdmin := h.cfg.IsAdmin(senderID)

	if cmd, ok := h.commands[strings.TrimSpace(text)]; ok {
		if isOwner {
			cmd.Execute(ctx, h.bot, chatID, connID)
		}
		return
	}
	if isOwner || isAdmin {
		if h.cfg.Debug {
			log.Printf("[Business Message] Ignored: message from Owner/Admin (ID: %d). AI is for users only.", senderID)
		}
		return
	}
	if !h.safety.ShouldRespond() {
		if h.cfg.Debug {
			log.Printf("[Business Message] Skipped by response probability (Chat: %d).", chatID)
		}
		return
	}
	if h.rl.IsRateLimited(chatID) {
		h.bot.SendMessage(ctx, telegram.SendMessageParams{
			ChatID: chatID, BusinessConnectionID: connID, Text: "⚠️ Too many requests. Please wait.",
		})
		return
	}

	response, err := h.ai.GenerateResponse(ctx, text, h.history.Get(chatID))
	if err != nil {
		log.Printf("AI provider error: %v", err)
	}
	if response != "" {
		response = h.safety.Truncate(response)
		h.history.Add(chatID, "user", text)
		h.history.Add(chatID, "assistant", response)
	}
	if d := h.safety.HumanizedDelay(); d > 0 {
		if h.cfg.Debug {
			log.Printf("[Business Message] Waiting %s before sending reply...", d)
		}
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return
		}
	}
	if response == "" {
		response = "❌ Sorry, could not generate a response."
	}
	if err := h.bot.SendMessage(ctx, telegram.SendMessageParams{
		ChatID: chatID, BusinessConnectionID: connID, Text: response,
		ParseMode: "html", DisableWebPagePreview: true,
	}); err != nil {
		log.Printf("[Business Message] FAILED to send reply. ConnID: %s, ChatID: %d, MsgID: %d: %v",
			connID, chatID, m.MessageID, err)
	}
}

func (h *UpdateHandler) handleMessage(ctx context.Context, m *telegram.Message) {
	chatID := m.Chat.ID
	if chatID == 0 {
		return
	}
	text := strings.TrimSpace(m.Text)
	var senderID int64
	if m.From != nil {
		senderID = m.From.ID
		if h.safety.ShouldIgnore(senderID, m.From.Username, m.From.FirstName) {
			if h.cfg.Debug {
				log.Printf("[Message] Ignored by SafetyFilter (ID: %d).", senderID)
			}
			return
		}
	}
	if h.cfg.Debug {
		log.Printf("[Message] From: %d, Text: %s", chatID, text)
	}
	isAdmin := h.cfg.IsAdmin(senderID)
	if cmd, ok := h.commands[text]; ok {
		if isAdmin {
			cmd.Execute(ctx, h.bot, chatID, "")
		} else {
			h.sendPublicInfo(ctx, chatID)
		}
		return
	}
	if isAdmin {
		var b strings.Builder
		b.WriteString("<b>Available Commands</b>\n\n")
		for _, name := range []string{"/start", "/status", "/clear"} {
			b.WriteString(name + " — " + h.commands[name].Description() + "\n")
		}
		h.bot.SendMessage(ctx, telegram.SendMessageParams{ChatID: chatID, Text: b.String(), ParseMode: "HTML"})
	} else {
		h.sendPublicInfo(ctx, chatID)
	}
}

func (h *UpdateHandler) sendPublicInfo(ctx context.Context, chatID int64) {
	model := h.cfg.OllamaModel
	if h.cfg.AIProvider == "openai" {
		model = h.cfg.OpenAIModel
	}
	modeLabel := "Webhook"
	if h.cfg.UpdateMode == "polling" {
		modeLabel = "Long Polling"
	}
	info := "<b>Telegram AI Replier</b>\n\n" +
		"This service automatically processes messages using AI.\n\n" +
		"Configuration:\n" +
		"├ Provider: <code>" + h.cfg.AIProvider + "</code>\n" +
		"├ Model: <code>" + model + "</code>\n" +
		"└ Mode: <code>" + modeLabel + "</code>\n\n" +
		"<a href=\"https://github.com/potatoenergy/telegram-ai-replier\">GitHub Repository</a>"
	h.bot.SendMessage(ctx, telegram.SendMessageParams{
		ChatID: chatID, Text: info, ParseMode: "HTML", DisableWebPagePreview: true,
	})
}