package core

import (
	"sync"

	"github.com/potatoenergy/telegram-ai-replier/internal/ai"
)

type ChatHistory struct {
	mu   sync.Mutex
	max  int
	data map[int64][]ai.Message
}

func NewChatHistory(maxMessages int) *ChatHistory {
	if maxMessages < 1 {
		maxMessages = 1
	}
	return &ChatHistory{max: maxMessages, data: make(map[int64][]ai.Message)}
}

func (h *ChatHistory) Add(chatID int64, role, content string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	msgs := append(h.data[chatID], ai.Message{Role: role, Content: content})
	if len(msgs) > h.max {
		msgs = msgs[len(msgs)-h.max:]
	}
	h.data[chatID] = msgs
}

func (h *ChatHistory) Get(chatID int64) []ai.Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ai.Message, len(h.data[chatID]))
	copy(out, h.data[chatID])
	return out
}

func (h *ChatHistory) Clear(chatID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.data, chatID)
}