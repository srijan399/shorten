package controllers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"urlshortener/store"
	"urlshortener/types"
)

type Handler struct {
	Store   *store.Store
	BaseURL string // e.g. "http://localhost:8090", no trailing slash
}

func (h *Handler) HandleShorten(res http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(res, req.Body, 1<<20) // 1 MB cap

	var longURL types.LongURL
	if err := json.NewDecoder(req.Body).Decode(&longURL); err != nil {
		http.Error(res, "Input body corrupted.", http.StatusBadRequest)
		return
	}

	u, err := url.ParseRequestURI(longURL.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		http.Error(res, "Invalid URL.", http.StatusBadRequest)
		return
	}

	code, existed := h.Store.Shorten(longURL.URL)

	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}

	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(status)
	json.NewEncoder(res).Encode(types.ShortenResponse{
		ShortURL: h.BaseURL + "/" + code,
	})
}

func (h *Handler) HandleRedirect(res http.ResponseWriter, req *http.Request) {
	hash := req.PathValue("hash")
	longURL, ok := h.Store.Get(hash)
	if !ok {
		http.NotFound(res, req)
		return
	}
	http.Redirect(res, req, longURL, http.StatusFound)
}
