package db

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
)

func ConnectMain() error {
	pool, err := Connect()
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	DB = pool

	log.Println("Connected to PostgreSQL")
	if gateway := os.Getenv("PGADMIN_GATEWAY"); gateway != "" {
		log.Printf("pgAdmin: %s", gateway)
	}

	return nil
}

func RunQuery(ctx context.Context, query string, args ...any) error {
	if DB == nil {
		return errors.New("database pool is not initialized")
	}

	_, err := DB.Exec(ctx, query, args...)
	return err
}

func Close() {
	if DB != nil {
		DB.Close()
	}
}
