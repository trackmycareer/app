package emailtoken

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound covers unknown and expired tokens alike.
var ErrNotFound = errors.New("email action token not found")

const dbTimeout = 5 * time.Second

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Create stores the hash of a freshly minted token.
func (r *Repository) Create(ctx context.Context, userID uuid.UUID, purpose string, hash []byte, expiresAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO email_action_tokens (user_id, purpose, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)`,
		userID, purpose, hash, expiresAt,
	)
	if err != nil {
		return fmt.Errorf("inserting email action token: %w", err)
	}
	return nil
}

// Lookup returns the owner and purpose of an unexpired token.
func (r *Repository) Lookup(ctx context.Context, hash []byte, now time.Time) (uuid.UUID, string, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var (
		userID  uuid.UUID
		purpose string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT user_id, purpose FROM email_action_tokens
		WHERE token_hash = $1 AND expires_at > $2`,
		hash, now,
	).Scan(&userID, &purpose)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, "", ErrNotFound
		}
		return uuid.Nil, "", fmt.Errorf("looking up email action token: %w", err)
	}
	return userID, purpose, nil
}

// Touch records that a token was used for an action.
func (r *Repository) Touch(ctx context.Context, hash []byte) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	_, err := r.pool.Exec(ctx,
		`UPDATE email_action_tokens SET last_used_at = NOW() WHERE token_hash = $1`, hash)
	if err != nil {
		return fmt.Errorf("touching email action token: %w", err)
	}
	return nil
}

// PruneExpired deletes expired tokens and returns how many went.
func (r *Repository) PruneExpired(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tag, err := r.pool.Exec(ctx, `DELETE FROM email_action_tokens WHERE expires_at < NOW()`)
	if err != nil {
		return 0, fmt.Errorf("pruning email action tokens: %w", err)
	}
	return tag.RowsAffected(), nil
}
