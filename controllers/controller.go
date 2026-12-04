package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"urlshortener/internal/db"
	"urlshortener/types"
	"urlshortener/utils/crud"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

type Handler struct {
	BaseURL      string
	CacheEnabled bool
}

func (h *Handler) HandleShorten(res http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(res, req.Body, 1<<20)

	var input types.LongURL
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		http.Error(res, "Input body corrupted.", http.StatusBadRequest)
		return
	}

	if input.URL == "" {
		http.Error(res, "long_url is required.", http.StatusBadRequest)
		return
	}

	u, err := url.ParseRequestURI(input.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		http.Error(res, "Invalid URL.", http.StatusBadRequest)
		return
	}

	// CRUD owns the transaction and handles concurrent duplicate URLs.
	// Pass the request context through to the database.
	code, existed, err := crud.Shorten(req.Context(), input.URL)
	if err != nil {
		log.Printf("shorten URL: %v", err)
		http.Error(res, "Database failure.", http.StatusInternalServerError)
		return
	}

	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}

	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(status)

	if err := json.NewEncoder(res).Encode(types.ShortenResponse{
		ShortURL: h.BaseURL + "/" + code,
	}); err != nil {
		log.Printf("write shorten response: %v", err)
	}
}

func (h *Handler) HandleRedirect(res http.ResponseWriter, req *http.Request) {
	start := time.Now()
	source := "postgres_only"
	dbLookup := false

	defer func() {
		log.Printf(
			"redirect source=%s db_lookup=%t duration=%s",
			source,
			dbLookup,
			time.Since(start),
		)
	}()

	code := req.PathValue("hash")

	if h.CacheEnabled {
		// Bound the Redis lookup separately from the whole request.
		ctx, cancel := context.WithTimeout(req.Context(), 100*time.Millisecond)
		longURL, err := db.Redis.Get(ctx, code).Result()
		cancel()

		if err == nil {
			source = "cache_hit"
			http.Redirect(res, req, longURL, http.StatusFound)
			return
		}

		source = "cache_miss"
		if !errors.Is(err, redis.Nil) {
			source = "cache_error"
			log.Printf("Redis GET failed: %v", err)
		}
	}

	dbLookup = true
	longURL, err := crud.GetLongURL(req.Context(), code)

	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(res, req)
		return
	}
	if err != nil {
		log.Printf("Resolve short code: %v", err)
		http.Error(res, "Database failure.", http.StatusInternalServerError)
		return
	}

	if h.CacheEnabled {
		ctx, cancel := context.WithTimeout(req.Context(), 100*time.Millisecond)
		err := db.Redis.Set(ctx, code, longURL, 5*time.Minute).Err()
		cancel()

		if err != nil {
			log.Printf("Redis SET failed: %v", err)
		}
	}

	http.Redirect(res, req, longURL, http.StatusFound)
}
