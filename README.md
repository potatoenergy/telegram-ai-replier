# telegram-ai-replier

A modular Telegram bot using AI for business replies. Single Go binary, stdlib only.

## Compliance Statement

⚠️ **Ethical Usage Requirements**

- Ensure your Telegram Business account complies with [Telegram's Terms of Service](https://telegram.org/tos).
- Use responsibly and avoid spamming.
- Be aware of the usage costs associated with your chosen AI provider.

## Prerequisites

- **Telegram Bot Token** from [@BotFather](https://t.me/BotFather).
- **AI provider**: OpenAI API key (or compatible API) or an Ollama instance.
- Webhook mode only: a publicly accessible HTTPS URL (reverse proxy, e.g. Traefik).

## Environment Variables

Copy `.env.example` to `.env`. Key variables:

| Variable                                                | Purpose                                                 | Default                                          |
| ------------------------------------------------------- | ------------------------------------------------------- | ------------------------------------------------ |
| `UPDATE_MODE`                                           | `webhook` or `polling`                                  | `webhook`                                        |
| `PORT`                                                  | HTTP listen port (webhook + status page)                | `80`                                             |
| `BOT_TOKEN`                                             | Telegram Bot Token                                      | —                                                |
| `ADMIN_USER_IDS`                                        | Tech admin IDs (commands in private chat)               | —                                                |
| `BUSINESS_USER_ID`                                      | Business owner ID (commands in business chats)          | —                                                |
| `TELEGRAM_WEBHOOK_URL`                                  | Webhook URL (required for webhook mode)                 | —                                                |
| `TELEGRAM_WEBHOOK_SECRET`                               | Secret token to verify incoming webhook posts           | —                                                |
| `TELEGRAM_API_BASE_URL`                                 | Custom Telegram API base URL                            | `https://api.telegram.org`                       |
| `AI_PROVIDER`                                           | `openai` or `ollama`                                    | —                                                |
| `OPENAI_API_KEY` / `OPENAI_MODEL` / `OPENAI_BASE_URL`   | OpenAI settings                                         | `gpt-3.5-turbo`                                  |
| `OLLAMA_URL` / `OLLAMA_MODEL`                           | Ollama settings                                         | `http://host.docker.internal:11434` / `llama3.2` |
| `AI_MAX_TOKENS` / `AI_TEMPERATURE` / `AI_SYSTEM_PROMPT` | Generation settings                                     | `500` / `0.7`                                    |
| `CHAT_HISTORY_SIZE`                                     | Messages kept per chat                                  | `10`                                             |
| `PROXY_URL`                                             | HTTP/SOCKS4/SOCKS5 proxy for Telegram & OpenAI          | —                                                |
| `NO_PROXY`                                              | Hosts bypassing proxy (local/private IPs always bypass) | —                                                |
| `RATE_LIMIT_WINDOW` / `RATE_LIMIT_MAX_REQUESTS`         | Per-chat sliding window                                 | `60` / `5`                                       |
| `MIN_RESPONSE_DELAY` / `MAX_RESPONSE_DELAY`             | Humanized delay (ms)                                    | `3000` / `8000`                                  |
| `CHAT_RESPONSE_PROBABILITY`                             | Response probability (0.0–1.0)                          | `1.0`                                            |
| `IGNORE_USER_IDS` / `IGNORE_USER_PATTERNS`              | Ignore lists                                            | —                                                |
| `MAX_MESSAGE_LENGTH`                                    | Max AI response length (chars)                          | `4096`                                           |
| `POLLING_TIMEOUT`                                       | Long polling timeout (seconds)                          | `30`                                             |
| `DEBUG`                                                 | Verbose logging                                         | `false`                                          |

## Features

- **Dual update modes** — webhook (instant 200 + async processing) and long polling; switch via `UPDATE_MODE`.
- **Business messages** — `business_message`, `business_connection`, `deleted_business_messages`; text and media captions.
- **Roles** — AI replies to customers only. Owner/admin messages are never AI-processed; owner runs commands in business chats, tech admins in private chat.
- **Context** — shared per-chat history (`CHAT_HISTORY_SIZE`), `/clear` to reset.
- **Safety** — ignore lists, response probability, humanized delay, truncation, per-chat rate limiting (in-memory, process-wide).
- **Commands** — `/start` (config panel), `/status` (diagnostics), `/clear`.
- **Status page** — GET `/` in both modes; lightweight healthcheck at `/healthz`.
- **Proxy** — HTTP/HTTPS/SOCKS4/SOCKS5(h) with auth; local addresses bypass automatically.
- **Graceful shutdown** — SIGTERM/SIGINT, in-flight replies are awaited.

## Setup

```bash
cp .env.example .env   # fill in values
docker compose up -d --build
```

Link the bot: Telegram Business settings → Chatbots → your bot username.

### Switching modes

```bash
# Webhook → Polling: set UPDATE_MODE=polling in .env
docker compose up -d
# Polling → Webhook: set UPDATE_MODE=webhook + TELEGRAM_WEBHOOK_URL
docker compose up -d
```

### Local development

```bash
set -a; . ./.env; set +a
go run .
```

## Technical Architecture

Single static binary (`net/http`, no external dependencies):

1. Update arrives via webhook POST or long polling.
2. `UpdateHandler` routes it (per-chat lock, panic recovery).
3. `SafetyFilter` → role check → rate limit → AI with history → humanized delay → send (HTML with plain-text fallback).
4. Webhook is configured once at startup (`allowed_updates` + optional secret).
