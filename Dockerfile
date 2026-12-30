# syntax=docker/dockerfile:1.7

FROM docker.io/library/golang:1.27.5-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/telegram-ai-replier .

FROM docker.io/library/alpine:3.25.1

LABEL org.opencontainers.image.source=https://github.com/potatoenergy/telegram-ai-replier
LABEL org.opencontainers.image.description="A modular Telegram bot using AI for business replies"
LABEL org.opencontainers.image.licenses=MIT

RUN apk add --no-cache ca-certificates curl

WORKDIR /app

COPY --from=build /out/telegram-ai-replier /app/telegram-ai-replier

EXPOSE 80

USER nobody

ENTRYPOINT ["/app/telegram-ai-replier"]