# CLAUDE.md — URL Shortener

This is a URL shortener service built during an AI coding interview (see `SCOPE.md`).

## Commands

```bash
make run    # start server on :8080
make test   # run all tests (go test ./...)
make dev    # live-reload with air (optional, requires: go install github.com/cosmtrek/air@latest)
```

## Stack

- **Go 1.25** + stdlib `net/http` (Go 1.22+ ServeMux with method+path patterns — no router dependency)
- **SQLite** via `modernc.org/sqlite` (pure Go, no CGO — critical for demo reliability)
- **Analytics UI**: server-rendered `html/template` + Chart.js from CDN, embedded via `go:embed`

## Project Structure

```
main.go                         # config (PORT, BASE_URL, DB_PATH env vars) + wiring
internal/
  shortcode/shortcode.go        # crypto/rand base62, length 7; shortcode.New()
  store/store.go                # SQLite Open(), CreateURL, GetURL, RecordClick, ListURLs, Stats
  server/server.go              # router() + all handlers + validateURL + clientIP + HTML rendering
  server/server_test.go         # integration tests (httptest + temp SQLite per test)
  shortcode/shortcode_test.go   # unit tests for code generation
```

## Key Decisions (defend these live)

| Decision | Choice | Why |
|---|---|---|
| Redirect status | **302** not 301 | 301 is cached by browsers — repeated clicks wouldn't reach the server and the analytics demo counter would freeze. "Analytics requires every click to hit the origin." |
| SQLite driver | `modernc.org/sqlite` (pure Go) | No CGO compile risk during a timed live demo. mattn/go-sqlite3 requires a C toolchain. |
| Persistence | SQLite file (`./urls.db`) | No infra setup; SQL gives `clicksByDay`/`topReferrers` aggregation for free. |
| Analytics page | Server-rendered HTML | One binary serves everything; URL is instantly shareable; no second build system. |

## Business Rules

- **URL validation**: only `http://` and `https://` schemes, non-empty host → 400 if invalid
- **Short codes**: 7 chars, `[A-Za-z0-9]`, `crypto/rand`, UNIQUE constraint + retry on collision (≤5 attempts)
- **Expiry**: `expiresAt` is optional; if set and past, redirect returns **410 Gone** (not 404)
- **Click tracking**: records `referrer`, `user_agent`, `ip`, `ts` — failure is **non-fatal** (logs + still redirects)
- **clicksByDay**: always returns exactly 30 days, zero-filled, so Chart.js gets a continuous x-axis
- **topReferrers**: empty referrer coalesced to `"direct"`, top 10, ordered by count DESC
- **No URL dedup**: shortening the same URL twice creates two independent codes

## API Endpoints

| Method | Path | Response |
|---|---|---|
| POST | `/api/shorten` | 201 `{shortCode, shortUrl, originalUrl, createdAt, expiresAt}` |
| GET | `/{code}` | 302 redirect; 404 missing; 410 expired |
| GET | `/api/urls` | 200 array of all links, newest first, with clickCount |
| GET | `/api/stats/{code}` | 200 `{totalClicks, clicksByDay[30], topReferrers[10]}` |
| GET | `/analytics/{code}` | 200 HTML page with Chart.js chart |

## Testing Approach

**Integration-first** — `httptest.NewServer` against a real temp SQLite file per test (`t.TempDir()`). Tests exercise the real HTTP contracts, routing, and SQL aggregation.

Tests cover: 201 (create), 400 (invalid URL: ftp/empty/malformed), 302 (redirect), 404 (missing), 410 (expired), click tracking (counter increments), list URLs.

## Config (env vars, all optional)

| Var | Default |
|---|---|
| `PORT` | `8080` |
| `BASE_URL` | `http://localhost:8080` |
| `DB_PATH` | `./urls.db` |

## Gotchas

- The compiled binary `url-shortener` is committed — ignore or clean with `rm url-shortener`.
- `urls.db` is the live database — delete it to start fresh.
- Tests create isolated temp DBs; they don't touch `urls.db`.
