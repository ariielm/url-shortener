.PHONY: run test dev help

help:
	@echo "URL Shortener — Makefile targets"
	@echo "  make run   — start the server on :8080"
	@echo "  make test  — run all tests"
	@echo "  make dev   — run with air live-reload (if installed)"

run:
	go run .

test:
	go test ./...

dev:
	which air > /dev/null && air || echo "air not installed; run 'go install github.com/cosmtrek/air@latest' for live-reload"
