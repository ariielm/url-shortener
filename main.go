package main

import (
	"log"
	"net/http"
	"os"

	"github.com/ariielm/url-shortener/internal/server"
	"github.com/ariielm/url-shortener/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:" + port
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./urls.db"
	}

	s, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("failed to open store: %v", err)
	}
	defer s.Close()

	srv := server.New(s, baseURL)

	addr := ":" + port
	log.Printf("starting server on http://localhost:%s", port)
	log.Printf("base URL: %s", baseURL)
	log.Printf("database: %s", dbPath)

	if err := http.ListenAndServe(addr, srv.Router()); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
