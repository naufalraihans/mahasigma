package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const resolveGoogleUserAttempts = 3

// ErrGoogleAutoLinkNotAllowed is returned when an existing unlinked account's
// email domain is not eligible for Google auto-linking (must be Gmail/Googlemail
// or a Google Workspace account with a non-empty hosted domain).
var ErrGoogleAutoLinkNotAllowed = errors.New("google email auto-link not allowed")

const googleUserColumns = `id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at, google_sub`

// ResolveGoogleUser resolves a verified Google identity to a user row inside a
// transaction. Lookup order is google_sub, then normalized email (auto-link
// only when allowEmailAutoLink is true), otherwise insert a new verified active
// user with role "user".
//
// Concurrent inserts can race on users_email_key or users_google_sub_uidx; in
// that case the transaction is rolled back and the lookup is retried so the
// caller converges on the already-created/linked row.
func (r *Auth) ResolveGoogleUser(ctx context.Context, googleSub, email, name, placeholderPasswordHash string, allowEmailAutoLink bool) (entity.User, error) {
	var lastErr error
	for attempt := 0; attempt < resolveGoogleUserAttempts; attempt++ {
		user, err := r.resolveGoogleUserTx(ctx, googleSub, email, name, placeholderPasswordHash, allowEmailAutoLink)
		if err == nil {
			return user, nil
		}
		if !isUniqueViolation(err) {
			return entity.User{}, err
		}
		lastErr = err
	}
	return entity.User{}, lastErr
}

func (r *Auth) resolveGoogleUserTx(ctx context.Context, googleSub, email, name, placeholderPasswordHash string, allowEmailAutoLink bool) (entity.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	bySub, err := scanGoogleUser(tx.QueryRow(ctx, `
		SELECT `+googleUserColumns+`
		FROM users WHERE google_sub = $1 FOR UPDATE`, googleSub))
	if err == nil {
		if err := tx.Commit(ctx); err != nil {
			return entity.User{}, err
		}
		return bySub.user, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, err
	}

	byEmail, err := scanGoogleUser(tx.QueryRow(ctx, `
		SELECT `+googleUserColumns+`
		FROM users WHERE email = $1 FOR UPDATE`, email))
	if err == nil {
		if byEmail.googleSub != nil && *byEmail.googleSub != googleSub {
			return entity.User{}, ErrAuthConflict
		}
		// Disabled accounts are left untouched; the usecase rejects them with "inactive".
		if !byEmail.user.IsActive {
			if err := tx.Commit(ctx); err != nil {
				return entity.User{}, err
			}
			return byEmail.user, nil
		}
		// Already linked to this same subject (rare race path) — return as-is.
		if byEmail.googleSub != nil {
			if err := tx.Commit(ctx); err != nil {
				return entity.User{}, err
			}
			return byEmail.user, nil
		}
		// Auto-link is only allowed for eligible Gmail/Workspace emails.
		if !allowEmailAutoLink {
			return entity.User{}, ErrGoogleAutoLinkNotAllowed
		}
		linked, err := scanGoogleUser(tx.QueryRow(ctx, `
			UPDATE users
			SET google_sub = $2,
			    email_verified_at = COALESCE(email_verified_at, now()),
			    updated_at = now()
			WHERE id = $1
			RETURNING `+googleUserColumns, byEmail.user.ID, googleSub))
		if err != nil {
			return entity.User{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return entity.User{}, err
		}
		return linked.user, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, err
	}

	created, err := scanGoogleUser(tx.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at, google_sub)
		VALUES ($1, $2, $3, 'user', true, now(), $4)
		RETURNING `+googleUserColumns, email, placeholderPasswordHash, name, googleSub))
	if err != nil {
		return entity.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.User{}, err
	}
	return created.user, nil
}

type googleUserRow struct {
	user      entity.User
	googleSub *string
}

func scanGoogleUser(row rowScanner) (googleUserRow, error) {
	var scanned googleUserRow
	err := row.Scan(
		&scanned.user.ID,
		&scanned.user.Email,
		&scanned.user.PasswordHash,
		&scanned.user.Name,
		&scanned.user.Role,
		&scanned.user.IsActive,
		&scanned.user.EmailVerifiedAt,
		&scanned.user.CreatedAt,
		&scanned.user.UpdatedAt,
		&scanned.googleSub,
	)
	return scanned, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
