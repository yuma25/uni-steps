package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

type userRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) port.UserRepository {
	return &userRepository{pool: pool}
}

func (r *userRepository) UpsertByEmail(ctx context.Context, user *domain.User) (*domain.User, error) {
	const query = `
		INSERT INTO users (
			name, email, avatar_url,
			google_access_token, google_refresh_token, google_token_expiry
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (email) DO UPDATE SET
			name = EXCLUDED.name,
			avatar_url = CASE WHEN EXCLUDED.avatar_url <> '' THEN EXCLUDED.avatar_url ELSE users.avatar_url END,
			google_access_token = CASE WHEN EXCLUDED.google_access_token <> '' THEN EXCLUDED.google_access_token ELSE users.google_access_token END,
			google_refresh_token = CASE WHEN EXCLUDED.google_refresh_token <> '' THEN EXCLUDED.google_refresh_token ELSE users.google_refresh_token END,
			google_token_expiry = COALESCE(EXCLUDED.google_token_expiry, users.google_token_expiry),
			updated_at = NOW()
		RETURNING id::text, name, email, avatar_url,
		          google_access_token, google_refresh_token, google_token_expiry,
		          created_at, updated_at;
	`
	var u domain.User
	err := r.pool.QueryRow(ctx, query,
		user.Name,
		user.Email,
		user.AvatarURL,
		user.GoogleAccessToken,
		user.GoogleRefreshToken,
		user.GoogleTokenExpiry,
	).Scan(
		&u.ID,
		&u.Name,
		&u.Email,
		&u.AvatarURL,
		&u.GoogleAccessToken,
		&u.GoogleRefreshToken,
		&u.GoogleTokenExpiry,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	const query = `
		SELECT id::text, name, email, avatar_url,
		       google_access_token, google_refresh_token, google_token_expiry,
		       created_at, updated_at
		FROM users
		WHERE id = $1::uuid;
	`
	var u domain.User
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&u.ID,
		&u.Name,
		&u.Email,
		&u.AvatarURL,
		&u.GoogleAccessToken,
		&u.GoogleRefreshToken,
		&u.GoogleTokenExpiry,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) UpdateGoogleToken(ctx context.Context, userID, accessToken, refreshToken string, expiry *time.Time) error {
	const query = `
		UPDATE users
		SET google_access_token = $1,
		    google_refresh_token = CASE WHEN $2 <> '' THEN $2 ELSE google_refresh_token END,
		    google_token_expiry = $3,
		    updated_at = NOW()
		WHERE id = $4::uuid;
	`
	_, err := r.pool.Exec(ctx, query, accessToken, refreshToken, expiry, userID)
	return err
}
