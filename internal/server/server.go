package server

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ariielm/url-shortener/internal/shortcode"
	"github.com/ariielm/url-shortener/internal/store"
)

type Server struct {
	store   *store.Store
	baseURL string
}

type ShortenRequest struct {
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

type ShortenResponse struct {
	ShortCode   string     `json:"shortCode"`
	ShortURL    string     `json:"shortUrl"`
	OriginalURL string     `json:"originalUrl"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
}

func New(s *store.Store, baseURL string) *Server {
	return &Server{store: s, baseURL: baseURL}
}

func (srv *Server) Router() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/shorten", srv.handleShorten)
	mux.HandleFunc("GET /api/urls", srv.handleListURLs)
	mux.HandleFunc("GET /api/stats/{code}", srv.handleStats)
	mux.HandleFunc("GET /analytics/{code}", srv.handleAnalytics)
	mux.HandleFunc("GET /{code}", srv.handleRedirect)

	return mux
}

func (srv *Server) handleShorten(w http.ResponseWriter, r *http.Request) {
	var req ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if err := validateURL(req.URL); err != nil {
		http.Error(w, `{"error":"invalid URL"}`, http.StatusBadRequest)
		return
	}

	var code string
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		code, err = shortcode.New()
		if err != nil {
			http.Error(w, `{"error":"failed to generate code"}`, http.StatusInternalServerError)
			return
		}

		err = srv.store.CreateURL(code, req.URL, req.ExpiresAt)
		if err == nil {
			break
		}
		if !strings.Contains(err.Error(), "UNIQUE") {
			http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
			return
		}
	}

	if code == "" {
		http.Error(w, `{"error":"failed to create short code"}`, http.StatusInternalServerError)
		return
	}

	createdAt := time.Now().UTC()
	resp := ShortenResponse{
		ShortCode:   code,
		ShortURL:    srv.baseURL + "/" + code,
		OriginalURL: req.URL,
		CreatedAt:   createdAt,
		ExpiresAt:   req.ExpiresAt,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

func (srv *Server) handleRedirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	urlRecord, err := srv.store.GetURL(code)
	if err != nil {
		log.Printf("error fetching URL: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if urlRecord == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	if urlRecord.ExpiresAt != nil && time.Now().UTC().After(*urlRecord.ExpiresAt) {
		http.Error(w, "gone", http.StatusGone)
		return
	}

	referrer := r.Header.Get("Referer")
	userAgent := r.Header.Get("User-Agent")
	ip := clientIP(r)

	if err := srv.store.RecordClick(code, referrer, userAgent, ip); err != nil {
		log.Printf("error recording click for %s: %v", code, err)
	}

	http.Redirect(w, r, urlRecord.OriginalURL, http.StatusFound)
}

func (srv *Server) handleListURLs(w http.ResponseWriter, r *http.Request) {
	urls, err := srv.store.ListURLs()
	if err != nil {
		log.Printf("error listing URLs: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(urls)
}

func (srv *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	urlRecord, err := srv.store.GetURL(code)
	if err != nil {
		log.Printf("error fetching URL: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if urlRecord == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	stats, err := srv.store.Stats(code)
	if err != nil {
		log.Printf("error fetching stats: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (srv *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	urlRecord, err := srv.store.GetURL(code)
	if err != nil {
		log.Printf("error fetching URL: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if urlRecord == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	stats, err := srv.store.Stats(code)
	if err != nil {
		log.Printf("error fetching stats: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	renderAnalyticsHTML(w, code, urlRecord.OriginalURL, stats)
}

func validateURL(rawURL string) error {
	if rawURL == "" {
		return errors.New("URL cannot be empty")
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only http:// and https:// schemes are allowed")
	}

	if u.Host == "" {
		return errors.New("URL must have a host")
	}

	return nil
}

func clientIP(r *http.Request) string {
	if xForwardedFor := r.Header.Get("X-Forwarded-For"); xForwardedFor != "" {
		ips := strings.Split(xForwardedFor, ",")
		if len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func renderAnalyticsHTML(w http.ResponseWriter, code, originalURL string, stats *store.Stats) {
	html := `<!DOCTYPE html>
<html>
<head>
	<title>Analytics — ` + code + `</title>
	<script src="https://cdn.jsdelivr.net/npm/chart.js@4"></script>
	<style>
		body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; margin: 0; padding: 20px; background: #f5f5f5; }
		.container { max-width: 1000px; margin: 0 auto; background: white; padding: 30px; border-radius: 8px; box-shadow: 0 1px 3px rgba(0,0,0,0.1); }
		h1 { margin-top: 0; color: #333; }
		.url { font-family: monospace; background: #f0f0f0; padding: 8px 12px; border-radius: 4px; word-break: break-all; margin: 10px 0; }
		.stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 20px; margin: 30px 0; }
		.stat-box { background: #f9f9f9; padding: 20px; border-radius: 4px; text-align: center; }
		.stat-value { font-size: 32px; font-weight: bold; color: #2563eb; }
		.stat-label { color: #666; font-size: 14px; margin-top: 5px; }
		.chart-container { position: relative; margin: 30px 0; height: 300px; }
		.referrers { margin-top: 30px; }
		.referrers table { width: 100%; border-collapse: collapse; }
		.referrers th { background: #f0f0f0; padding: 10px; text-align: left; font-weight: 600; }
		.referrers td { padding: 10px; border-bottom: 1px solid #eee; }
		.referrers tr:hover { background: #fafafa; }
	</style>
</head>
<body>
	<div class="container">
		<h1>Analytics for <code>` + code + `</code></h1>
		<div class="url"><strong>Original URL:</strong> <a href="` + originalURL + `" target="_blank">` + originalURL + `</a></div>

		<div class="stats">
			<div class="stat-box">
				<div class="stat-value">` + formatInt(stats.TotalClicks) + `</div>
				<div class="stat-label">Total Clicks</div>
			</div>
		</div>

		<h2>Clicks Over Time</h2>
		<div class="chart-container">
			<canvas id="chart"></canvas>
		</div>

		<h2>Top Referrers</h2>
		<table class="referrers">
			<thead>
				<tr>
					<th>Referrer</th>
					<th>Clicks</th>
				</tr>
			</thead>
			<tbody>`

	for _, ref := range stats.TopReferrers {
		html += `<tr><td>` + escapeHTML(ref.Referrer) + `</td><td>` + formatInt(ref.Count) + `</td></tr>`
	}

	html += `</tbody>
		</table>

		<script>
			const ctx = document.getElementById('chart').getContext('2d');
			const data = {
				labels: [` + formatChartLabels(stats.ClicksByDay) + `],
				datasets: [{
					label: 'Clicks',
					data: [` + formatChartData(stats.ClicksByDay) + `],
					borderColor: '#2563eb',
					backgroundColor: 'rgba(37, 99, 235, 0.1)',
					fill: true,
					tension: 0.4,
				}]
			};
			new Chart(ctx, {
				type: 'line',
				data: data,
				options: {
					responsive: true,
					maintainAspectRatio: false,
					plugins: { legend: { display: false } },
					scales: { y: { beginAtZero: true } }
				}
			});
		</script>
	</div>
</body>
</html>`

	w.Write([]byte(html))
}

func formatInt(i int) string {
	return strconv.Itoa(i)
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

func formatChartLabels(days []store.DayClick) string {
	var labels []string
	for _, d := range days {
		labels = append(labels, `"`+d.Date+`"`)
	}
	return strings.Join(labels, ",")
}

func formatChartData(days []store.DayClick) string {
	var data []string
	for _, d := range days {
		data = append(data, strconv.Itoa(d.Count))
	}
	return strings.Join(data, ",")
}
