package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/httputil"
)

type OpenAIProvider struct {
	client       *http.Client
	baseURL      string
	apiKey       string
	model        string
	systemPrompt string
	maxTokens    int
	temperature  float64
}

func NewOpenAIProvider(apiKey, model, baseURL, systemPrompt, proxyURL string, maxTokens int, temperature float64) (*OpenAIProvider, error) {
	if apiKey == "" {
		return nil, errors.New("OPENAI_API_KEY must be set")
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if model == "" {
		model = "gpt-3.5-turbo"
	}
	if systemPrompt == "" {
		systemPrompt = "You are a helpful assistant."
	}
	client, err := httputil.NewClient(proxyURL, 60*time.Second)
	if err != nil {
		return nil, err
	}
	return &OpenAIProvider{
		client: client, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey,
		model: model, systemPrompt: systemPrompt, maxTokens: maxTokens, temperature: temperature,
	}, nil
}

func (p *OpenAIProvider) GenerateResponse(ctx context.Context, prompt string, history []Message) (string, error) {
	payload := map[string]any{
		"model":       p.model,
		"messages":    buildMessages(p.systemPrompt, prompt, history),
		"max_tokens":  p.maxTokens,
		"temperature": p.temperature,
	}
	var out struct {
		Choices []struct {
			Message Message `json:"message"`
		} `json:"choices"`
	}
	err := postJSON(ctx, p.client, p.baseURL+"/chat/completions",
		map[string]string{"Authorization": "Bearer " + p.apiKey}, payload, &out)
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("empty choices in response")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}