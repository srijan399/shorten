package types

import "time"

type LongURL struct {
	URL string `json:"long_url"`
}

type ShortenResponse struct {
	ShortURL string `json:"short_url"`
}

type LinkRow struct {
	Id         uint32    `json:"id"`
	Longurl    string    `json:"long_url"`
	Short_code string    `json:"short_code"`
	Created_at time.Time `json:"created_at"`
}
