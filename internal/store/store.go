package store

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type URL struct {
	ShortCode   string     `json:"shortCode"`
	OriginalURL string     `json:"originalUrl"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	ClickCount  int        `json:"clickCount"`
}

type Click struct {
	ShortCode string
	Timestamp time.Time
	Referrer  string
	UserAgent string
	IP        string
}

type Stats struct {
	TotalClicks  int                  `json:"totalClicks"`
	ClicksByDay  []DayClick           `json:"clicksByDay"`
	TopReferrers []ReferrerCount      `json:"topReferrers"`
}

type DayClick struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type ReferrerCount struct {
	Referrer string `json:"referrer"`
	Count    int    `json:"count"`
}

func Open(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?cache=shared")
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	if err := migrate(db); err != nil {
		return nil, err
	}

	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS urls (
		short_code   TEXT PRIMARY KEY,
		original_url TEXT NOT NULL,
		created_at   TEXT NOT NULL,
		expires_at   TEXT
	);
	CREATE TABLE IF NOT EXISTS clicks (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		short_code TEXT NOT NULL,
		ts         TEXT NOT NULL,
		referrer   TEXT,
		user_agent TEXT,
		ip         TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_clicks_code_ts ON clicks(short_code, ts);
	`
	_, err := db.Exec(schema)
	return err
}

func (s *Store) CreateURL(code, originalURL string, expiresAt *time.Time) error {
	expiresAtStr := (*string)(nil)
	if expiresAt != nil {
		ts := expiresAt.UTC().Format(time.RFC3339)
		expiresAtStr = &ts
	}

	_, err := s.db.Exec(
		"INSERT INTO urls (short_code, original_url, created_at, expires_at) VALUES (?, ?, ?, ?)",
		code, originalURL, time.Now().UTC().Format(time.RFC3339), expiresAtStr,
	)
	return err
}

func (s *Store) GetURL(code string) (*URL, error) {
	var originalURL, createdAtStr string
	var expiresAtStr sql.NullString

	err := s.db.QueryRow(
		"SELECT original_url, created_at, expires_at FROM urls WHERE short_code = ?",
		code,
	).Scan(&originalURL, &createdAtStr, &expiresAtStr)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	createdAt, _ := time.Parse(time.RFC3339, createdAtStr)
	var expiresAt *time.Time
	if expiresAtStr.Valid {
		t, _ := time.Parse(time.RFC3339, expiresAtStr.String)
		expiresAt = &t
	}

	return &URL{
		ShortCode:   code,
		OriginalURL: originalURL,
		CreatedAt:   createdAt,
		ExpiresAt:   expiresAt,
	}, nil
}

func (s *Store) RecordClick(code string, referrer, userAgent, ip string) error {
	_, err := s.db.Exec(
		"INSERT INTO clicks (short_code, ts, referrer, user_agent, ip) VALUES (?, ?, ?, ?, ?)",
		code, time.Now().UTC().Format(time.RFC3339), referrer, userAgent, ip,
	)
	return err
}

func (s *Store) ListURLs() ([]URL, error) {
	rows, err := s.db.Query(`
		SELECT u.short_code, u.original_url, u.created_at, u.expires_at, COUNT(c.id) as click_count
		FROM urls u
		LEFT JOIN clicks c ON u.short_code = c.short_code
		GROUP BY u.short_code
		ORDER BY u.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var urls []URL
	for rows.Next() {
		var code, originalURL, createdAtStr string
		var expiresAtStr sql.NullString
		var clickCount int

		if err := rows.Scan(&code, &originalURL, &createdAtStr, &expiresAtStr, &clickCount); err != nil {
			return nil, err
		}

		createdAt, _ := time.Parse(time.RFC3339, createdAtStr)
		var expiresAt *time.Time
		if expiresAtStr.Valid {
			t, _ := time.Parse(time.RFC3339, expiresAtStr.String)
			expiresAt = &t
		}

		urls = append(urls, URL{
			ShortCode:   code,
			OriginalURL: originalURL,
			CreatedAt:   createdAt,
			ExpiresAt:   expiresAt,
			ClickCount:  clickCount,
		})
	}

	return urls, rows.Err()
}

func (s *Store) Stats(code string) (*Stats, error) {
	var totalClicks int
	err := s.db.QueryRow(
		"SELECT COUNT(*) FROM clicks WHERE short_code = ?",
		code,
	).Scan(&totalClicks)
	if err != nil {
		return nil, err
	}

	// clicksByDay: last 30 days, zero-filled, ascending
	now := time.Now().UTC()
	clicksByDay := make([]DayClick, 30)
	for i := 0; i < 30; i++ {
		day := now.AddDate(0, 0, -(29 - i))
		clicksByDay[i] = DayClick{Date: day.Format("2006-01-02"), Count: 0}
	}

	rows, err := s.db.Query(`
		SELECT DATE(ts), COUNT(*) FROM clicks WHERE short_code = ? AND ts >= datetime('now', '-30 days')
		GROUP BY DATE(ts)
	`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	dayMap := make(map[string]int)
	for rows.Next() {
		var date string
		var count int
		if err := rows.Scan(&date, &count); err != nil {
			return nil, err
		}
		dayMap[date] = count
	}

	for i := range clicksByDay {
		if count, ok := dayMap[clicksByDay[i].Date]; ok {
			clicksByDay[i].Count = count
		}
	}

	// topReferrers: top 10
	referrerRows, err := s.db.Query(`
		SELECT COALESCE(NULLIF(referrer, ''), 'direct'), COUNT(*)
		FROM clicks WHERE short_code = ?
		GROUP BY referrer
		ORDER BY COUNT(*) DESC
		LIMIT 10
	`, code)
	if err != nil {
		return nil, err
	}
	defer referrerRows.Close()

	var topReferrers []ReferrerCount
	for referrerRows.Next() {
		var referrer string
		var count int
		if err := referrerRows.Scan(&referrer, &count); err != nil {
			return nil, err
		}
		topReferrers = append(topReferrers, ReferrerCount{Referrer: referrer, Count: count})
	}

	return &Stats{
		TotalClicks:  totalClicks,
		ClicksByDay:  clicksByDay,
		TopReferrers: topReferrers,
	}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}
