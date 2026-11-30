package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"urlshortener/controllers"
	"urlshortener/internal/db"
	"urlshortener/store"
)

func main() {
	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8090"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	if err := db.ConnectMain(); err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.InitSchema(ctx); err != nil {
		log.Print(err)
		return
	}

	h := &controllers.Handler{Store: store.New(), BaseURL: baseURL}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(res http.ResponseWriter, req *http.Request) {
		fmt.Fprint(res, "Home: Welcome to URL Shortening service")
	})
	mux.HandleFunc("POST /shorten", h.HandleShorten)
	mux.HandleFunc("GET /{hash}", h.HandleRedirect)

	srv := &http.Server{
		Addr:              ":8090",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	log.Printf("Running server on %s (base URL %s)", srv.Addr, baseURL)
	log.Fatal(srv.ListenAndServe())
}
