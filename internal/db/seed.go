package db

import "context"

func InitSchema(ctx context.Context) error {
	const query = `
		CREATE TABLE IF NOT EXISTS shortener (
			id BIGSERIAL PRIMARY KEY,
			longurl TEXT UNIQUE NOT NULL,
			short_code TEXT UNIQUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`

	return RunQuery(ctx, query)
}
