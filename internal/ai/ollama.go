package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/httputil"
)

type OllamaProvider struct {
	client       *http.Client
	url          string
	model        string
	systemPrompt string
	maxTokens    int
	temperature  float64
}

func NewOllamaProvider(url, model, systemPrompt, proxyURL string, maxTokens int, temperature float64) (*OllamaProvider, error) {
	if url == "" {
		url = "http://host.docker.internal:11434"
	}
	if model == "" {
		model = "llama3.2"
	}
	if systemPrompt == "" {
		systemPrompt = "You are a helpful assistant for a Telegram Business account."
	}
	client, err := httputil.NewClient(proxyURL, 60*time.Second)
	if err != nil {
		return nil, err
	}
	return &OllamaProvider{
		client: client, url: strings.TrimRight(url, "/"), model: model,
		systemPrompt: systemPrompt, maxTokens: maxTokens, temperature: temperature,
	}, nil
}

func (p *OllamaProvider) GenerateResponse(ctx context.Context, prompt string, history []Message) (string, error) {
	payload := map[string]any{
		"model":    p.model,
		"messages": buildMessages(p.systemPrompt, prompt, history),
		"stream":   false,
		"options": map[string]any{
			"temperature": p.temperature,
			"num_predict": p.maxTokens,
		},
	}
	var out struct {
		Message Message `json:"message"`
	}
	if err := postJSON(ctx, p.client, p.url+"/api/chat", nil, payload, &out); err != nil {
		return "", err
	}
	if out.Message.Content == "" {
		return "", errors.New("empty message in Ollama response")
	}
	return strings.TrimSpace(out.Message.Content), nil
}