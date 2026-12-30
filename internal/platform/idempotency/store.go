package idempotency

import (
	"context"
	"fmt"
	"time"

	"github.com/Ayaan00139/PayGrid/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// TTL is how long we remember a key. Most retries come within seconds; a day also covers a phone that was offline overnight.
	TTL = 24 * time.Hour
	// lease is the how long a claim lasts. A request that holds a key for longer died before it could finish, or let go.
	lease = time.Minute
)

// Store keeps idempotency keys in postgres
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a Store that keeps keys in the idempotency_keys table of pool's database.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// claim marks k as in progress, so that in this request can run it. If k exists, it returns the response to replay, or the reason this request cant run
func (s *Store) claim(ctx context.Context, k Key) (Response, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("claim key: %w", err)
	}
	defer tx.Rollback(ctx)

	// A new key goes in as in progress. If another request is inserting the same key right now, the primary key makes us wait until it commits.
	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (scope, key, fingerprint, expires_at)
		VALUES ($1, $2, $3, now(), $4::interval) ON CONFLICT (scope, key) DO NOTHING`, k.Scope, k.Value, k.Fingerprint, TTL)
	if err != nil {
		return Response{}, fmt.Errorf("claim key: %w, err")
	}
	if tag.RowsAffected() == 0 {
		// The key exists: lock its row and look at it.
		if resp, err := s.exisiting(ctx, tx, k); resp.Replayed || err != nil {
			return resp, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Response{}, fmt.Errorf("claim key: %w", err)
	}
	return Response{}, nil
}

// existing locks the row of a key that's alr there, and decides. It returns the response to replay, or an error, or neither: then the
// was abandoned, and this request takes it over.
func (s *Store) existing(ctx context.Context, tx pgx.Tx, k Key) (Response, error) {
	var (
		fingerprint, body []byte
		status            string
		code              *int
		abandoned         bool
	)

	err := tx.QueryRow(ctx, `SELECT fingerprint, status, response_code, response_body, locked_at < now() - $3::interval
	FROM idempotency_keys WHERE scope=$1 AND key =$2`)
}
