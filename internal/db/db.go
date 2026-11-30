package db

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var DB *pgxpool.Pool

func Connect() (*pgxpool.Pool, error) {
	connURL := os.Getenv("DOCKER_POSTGRES_CONNECTION_URL")
	if connURL == "" {
		return nil, errors.New("DOCKER_POSTGRES_CONNECTION_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connURL)
	if err != nil {
		return nil, err
	}

	// Creating a pool doesn't guarantee the database is reachable.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}
