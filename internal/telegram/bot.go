package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"time"

	"github.com/potatoenergy/telegram-ai-replier/internal/httputil"
)

var AllowedUpdates = []string{
	"message", "edited_message",
	"business_connection", "business_message",
	"edited_business_message", "deleted_business_messages",
}

type Bot struct {
	apiURL    string
	client    *http.Client
	proxyHost string
}

func NewBot(token, baseURL, proxyURL string) (*Bot, error) {
	client, err := httputil.NewClient(proxyURL, 0) // таймауты — per-request через ctx
	if err != nil {
		return nil, err
	}
	if baseURL == "" {
		baseURL = "https://api.telegram.org"
	}
	b := &Bot{apiURL: strings.TrimRight(baseURL, "/") + "/bot" + token + "/", client: client}
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil {
			b.proxyHost = u.Hostname()
		}
	}
	return b, nil
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

func (b *Bot) call(ctx context.Context, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.apiURL+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	var ar apiResponse
	if err := json.Unmarshal(data, &ar); err != nil {
		return fmt.Errorf("%s: HTTP %d: invalid JSON response", method, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || !ar.OK {
		return fmt.Errorf("%s: HTTP %d: %s", method, resp.StatusCode, ar.Description)
	}
	if result != nil && len(ar.Result) > 0 {
		return json.Unmarshal(ar.Result, result)
	}
	return nil
}

func (b *Bot) SendMessage(ctx context.Context, p SendMessageParams) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	err := b.call(ctx, "sendMessage", p, nil)
	// AI может вернуть невалидный HTML — фолбэк на plain text
	if err != nil && p.ParseMode != "" && strings.Contains(err.Error(), "can't parse entities") {
		p.ParseMode = ""
		return b.call(ctx, "sendMessage", p, nil)
	}
	return err
}

func (b *Bot) GetWebhookInfo(ctx context.Context) (*WebhookInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var info WebhookInfo
	if err := b.call(ctx, "getWebhookInfo", struct{}{}, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (b *Bot) SetWebhook(ctx context.Context, webhookURL, secret string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p := map[string]any{"url": webhookURL, "allowed_updates": AllowedUpdates}
	if secret != "" {
		p["secret_token"] = secret
	}
	return b.call(ctx, "setWebhook", p, nil)
}

func (b *Bot) DeleteWebhook(ctx context.Context, dropPendingUpdates bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return b.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": dropPendingUpdates}, nil)
}

func (b *Bot) GetUpdates(ctx context.Context, offset int64, timeout int) ([]Update, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout+15)*time.Second)
	defer cancel()
	params := map[string]any{
		"offset":          offset,
		"limit":           100,
		"timeout":         timeout,
		"allowed_updates": AllowedUpdates,
	}
	var updates []Update
	if err := b.call(ctx, "getUpdates", params, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (b *Bot) CheckApiAvailability(ctx context.Context) APIStatus {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st := APIStatus{IP: "N/A", ProxyUsed: "No"}
	if b.proxyHost != "" {
		st.ProxyUsed = "Yes (" + b.proxyHost + ")"
	}
	var remoteIP string
	trace := &httptrace.ClientTrace{
		GotConn: func(ci httptrace.GotConnInfo) {
			if host, _, err := net.SplitHostPort(ci.Conn.RemoteAddr().String()); err == nil {
				remoteIP = host
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, b.apiURL+"getMe", nil)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	start := time.Now()
	resp, err := b.client.Do(req)
	st.Time = math.Round(time.Since(start).Seconds()*1000) / 1000
	if err != nil {
		st.Error = err.Error()
		return st
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	st.HTTPCode = resp.StatusCode
	st.Available = resp.StatusCode == http.StatusOK
	if remoteIP != "" {
		st.IP = remoteIP
	}
	return st
}