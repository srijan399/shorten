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
)

func main() {
	// setup base url
	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8090"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	// connect db
	if err := db.ConnectMain(); err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rdcontext := context.Background()
	err := db.InitRedis(rdcontext)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Redis.Close()

	// seed db
	if err := db.InitSchema(ctx); err != nil {
		log.Print(err)
		return
	}

	h := &controllers.Handler{
		BaseURL:      baseURL,
		CacheEnabled: os.Getenv("CACHE_ENABLED") != "false",
	}
	mux := http.NewServeMux()

	// home route '/'
	mux.HandleFunc("GET /{$}", func(res http.ResponseWriter, req *http.Request) {
		fmt.Fprint(res, "Home: Welcome to URL Shortening service")
	})

	// posting long url to server
	mux.HandleFunc("POST /shorten", h.HandleShorten)

	// handler for short url
	mux.HandleFunc("GET /{hash}", h.HandleRedirect)

	instance, hostnameErr := os.Hostname()
	if hostnameErr != nil {
		log.Fatal(hostnameErr)
	}

	handler := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set("X-App-Instance", instance)
		log.Printf("instance=%s method=%s path=%s",
			instance, req.Method, req.URL.Path)

		mux.ServeHTTP(res, req)
	})

	// server log
	srv := &http.Server{
		Addr:              ":8090",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	log.Printf("Running server on %s (base URL %s)", srv.Addr, baseURL)
	log.Fatal(srv.ListenAndServe())
}
