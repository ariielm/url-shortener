# URL Shortener

A minimal URL shortener service with analytics, built during an AI-coding interview.

## Stack

- **Language**: Go 1.26
- **HTTP**: stdlib `net/http` (Go 1.22+ `ServeMux` patterns, zero deps)
- **Storage**: SQLite via `modernc.org/sqlite` (pure Go, no CGO)
- **Analytics UI**: `html/template` + `go:embed` + Chart.js (CDN)

**Why these choices?** In a 1-hour live-coding setting, we prioritize finishing over perfection:
- Single binary (no separate services or builds).
- Zero external dependencies for the core logic (stdlib is enough).
- SQLite avoids infra setup; `modernc.org/sqlite` eliminates CGO compile risk during a timed demo.
- Server-rendered HTML + CDN chart lib avoid a second build system.

## Setup & Run

```bash
# Run tests (one command)
make test

# Start the server (one command)
make run

# Dev mode with live-reload (if air installed)
make dev
```

Server listens on `http://localhost:8080` by default. Database is stored in `./urls.db`.

**Environment variables** (all optional):
- `PORT` — server port (default: 8080)
- `BASE_URL` — base URL for short links (default: http://localhost:8080)
- `DB_PATH` — path to SQLite database (default: ./urls.db)

## Endpoints

- `POST /api/shorten` — create a short link
- `GET /:code` — redirect to original URL (302), track clicks
- `GET /api/urls` — list all short links with click counts
- `GET /api/stats/:code` — JSON stats (totalClicks, clicksByDay, topReferrers)
- `GET /analytics/:code` — interactive analytics page

## Demo

```bash
# Create a short link
curl -s -X POST http://localhost:8080/api/shorten \
  -H 'Content-Type: application/json' \
  -d '{"url": "https://example.com"}' | jq .

# Redirect (and track a click)
curl -i http://localhost:8080/abc1234

# View stats
curl -s http://localhost:8080/api/stats/abc1234 | jq .

# Open analytics in browser
open http://localhost:8080/analytics/abc1234
```

## Implementation Notes

- **302 redirect** (not 301): 301 is cached by browsers, breaking the analytics demo counter. We use 302 so every click reaches the server.
- **Expiry**: Links expire at the specified `expiresAt` time (returns 410 Gone if accessed after).
- **Click tracking**: Client IP, referrer, and user-agent are recorded for analytics.
- **Analytics page**: Public by code (no authentication); shareable via URL.
