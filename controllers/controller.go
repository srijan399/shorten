package controllers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"

	"urlshortener/types"
	"urlshortener/utils/crud"

	"github.com/jackc/pgx/v5"
)

type Handler struct {
	BaseURL string
}

func (h *Handler) HandleShorten(res http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(res, req.Body, 1<<20)

	var input types.LongURL
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		http.Error(res, "Input body corrupted.", http.StatusBadRequest)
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
	code := req.PathValue("hash")

	// Resolve the code from PostgreSQL instead of the in-memory store.
	longURL, err := crud.GetLongURL(req.Context(), code)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(res, req)
		return
	}
	if err != nil {
		log.Printf("resolve short code: %v", err)
		http.Error(res, "Database failure.", http.StatusInternalServerError)
		return
	}

	http.Redirect(res, req, longURL, http.StatusFound)
}
