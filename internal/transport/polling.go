package transport

import (
	"context"
	"log"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/handler"
	"github.com/potatoenergy/telegram-ai-replier/internal/telegram"
)

func RunPolling(ctx context.Context, bot *telegram.Bot, h *handler.UpdateHandler, timeout int) {
	log.Printf("Long polling started (timeout: %ds)", timeout)
	var offset int64
	for ctx.Err() == nil {
		updates, err := bot.GetUpdates(ctx, offset, timeout)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Printf("getUpdates error: %v", err)
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
			}
			continue
		}
		for i := range updates {
			if ctx.Err() != nil {
				break
			}
			// Текущий апдейт дорабатывает даже при shutdown (как в PHP).
			hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
			h.Handle(hctx, &updates[i])
			cancel()
			offset = updates[i].UpdateID + 1
		}
	}
	log.Println("Polling stopped gracefully.")
}