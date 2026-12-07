.PHONY: start build test tunnel

start:
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./...

# Publiczny dostęp: lista.yak.monster -> localhost:8080 (tunel Cloudflare "lista")
tunnel:
	cloudflared tunnel --config $(HOME)/.cloudflared/lista.yml run lista
