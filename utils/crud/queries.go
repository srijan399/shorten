package crud

import (
	"context"
	"errors"
	"fmt"

	"urlshortener/internal/db"
	"urlshortener/utils"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func getCodeFromURL(ctx context.Context, longURL string) (string, error) {
	const query = `
		SELECT short_code
		FROM shortener
		WHERE longurl = $1;
	`

	var code string
	err := db.DB.QueryRow(ctx, query, longURL).Scan(&code)
	return code, err
}

func Shorten(ctx context.Context, longURL string) (string, bool, error) {
	// Reuse an existing mapping.
	code, err := getCodeFromURL(ctx, longURL)
	if err == nil {
		return code, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}

	// Both writes below must use this transaction, not db.DB.
	tx, err := db.DB.Begin(ctx)
	if err != nil {
		return "", false, err
	}

	// Roll back on any early return. After a successful commit,
	// Rollback is harmless and returns pgx.ErrTxClosed.
	defer tx.Rollback(context.Background())

	const insertQuery = `
		INSERT INTO shortener (longurl)
		VALUES ($1)
		RETURNING id;
	`

	// BIGSERIAL maps to int64. Only retrieve the ID here,
	// avoiding scanning the temporarily NULL short_code.
	var id int64
	err = tx.QueryRow(ctx, insertQuery, longURL).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError

		// Another request may have inserted this URL after our lookup.
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "shortener_longurl_key" {

			// A failed statement leaves the transaction aborted.
			// End it before querying the winning request's mapping.
			if rollbackErr := tx.Rollback(context.Background()); rollbackErr != nil {
				return "", false, fmt.Errorf(
					"rollback after duplicate URL: %w", rollbackErr,
				)
			}

			existingCode, lookupErr := getCodeFromURL(ctx, longURL)
			if lookupErr != nil {
				return "", false, lookupErr
			}

			return existingCode, true, nil
		}

		return "", false, err
	}

	// Uses your existing encoder, which currently accepts int.
	code = utils.ToBase62(int(id))

	const updateQuery = `
		UPDATE shortener
		SET short_code = $1
		WHERE id = $2;
	`

	result, err := tx.Exec(ctx, updateQuery, code, id)
	if err != nil {
		return "", false, err
	}
	if result.RowsAffected() != 1 {
		return "", false, fmt.Errorf(
			"update short code: expected one row for ID %d", id,
		)
	}

	// Return success only after both writes have committed.
	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}

	return code, false, nil
}

func GetLongURL(ctx context.Context, code string) (string, error) {
	const query = `
		SELECT longurl
		FROM shortener
		WHERE short_code = $1;
	`

	var longURL string
	err := db.DB.QueryRow(ctx, query, code).Scan(&longURL)
	return longURL, err
}
