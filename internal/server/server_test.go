package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ariielm/url-shortener/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	dbPath := os.TempDir() + "/test_" + time.Now().Format("20060102150405000000") + ".db"
	t.Cleanup(func() { os.Remove(dbPath) })

	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open store: %v", err)
	}

	srv := New(s, "http://localhost:8080")
	ts := httptest.NewServer(srv.Router())

	t.Cleanup(func() {
		ts.Close()
		s.Close()
	})

	return ts, s
}

func TestShorten_Valid(t *testing.T) {
	ts, _ := newTestServer(t)

	body := ShortenRequest{URL: "https://example.com"}
	jsonBody, _ := json.Marshal(body)

	resp, err := http.Post(ts.URL+"/api/shorten", "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("want status 201, got %d", resp.StatusCode)
	}

	var result ShortenResponse
	json.NewDecoder(resp.Body).Decode(&result)

	if len(result.ShortCode) != 7 {
		t.Errorf("want short code length 7, got %d", len(result.ShortCode))
	}
	if result.OriginalURL != "https://example.com" {
		t.Errorf("want original URL, got %s", result.OriginalURL)
	}
}

func TestShorten_InvalidURL(t *testing.T) {
	ts, _ := newTestServer(t)

	tests := []string{
		"ftp://example.com",
		"not-a-url",
		"",
		"http://",
	}

	for _, url := range tests {
		body := ShortenRequest{URL: url}
		jsonBody, _ := json.Marshal(body)

		resp, err := http.Post(ts.URL+"/api/shorten", "application/json", bytes.NewReader(jsonBody))
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("for URL %q: want 400, got %d", url, resp.StatusCode)
		}
	}
}

func TestRedirect_Success(t *testing.T) {
	ts, s := newTestServer(t)

	s.CreateURL("abc1234", "https://example.com", nil)

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	resp, err := client.Get(ts.URL + "/abc1234")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound {
		t.Errorf("want status 302, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Location") != "https://example.com" {
		t.Errorf("wrong Location header: %s", resp.Header.Get("Location"))
	}
}

func TestRedirect_NotFound(t *testing.T) {
	ts, _ := newTestServer(t)

	resp, err := http.Get(ts.URL + "/nonexist")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("want status 404, got %d", resp.StatusCode)
	}
}

func TestRedirect_Expired(t *testing.T) {
	ts, s := newTestServer(t)

	expiredTime := time.Now().UTC().Add(-1 * time.Hour)
	s.CreateURL("expired", "https://example.com", &expiredTime)

	resp, err := http.Get(ts.URL + "/expired")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusGone {
		t.Errorf("want status 410, got %d", resp.StatusCode)
	}
}

func TestClickTracking(t *testing.T) {
	ts, s := newTestServer(t)

	s.CreateURL("track", "https://example.com", nil)

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	// Click once
	client.Get(ts.URL + "/track")

	// Check stats
	resp, _ := http.Get(ts.URL + "/api/stats/track")
	defer resp.Body.Close()

	var statResult store.Stats
	json.NewDecoder(resp.Body).Decode(&statResult)

	if statResult.TotalClicks != 1 {
		t.Errorf("want 1 click, got %d", statResult.TotalClicks)
	}
}

func TestListURLs(t *testing.T) {
	ts, s := newTestServer(t)

	s.CreateURL("first", "https://example.com", nil)
	s.CreateURL("second", "https://google.com", nil)

	resp, _ := http.Get(ts.URL + "/api/urls")
	defer resp.Body.Close()

	var urls []store.URL
	json.NewDecoder(resp.Body).Decode(&urls)

	if len(urls) != 2 {
		t.Errorf("want 2 URLs, got %d", len(urls))
	}
}
