package repository_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/repository"
)

func TestResolveGoogleUserPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_GOOGLE_OAUTH_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_GOOGLE_OAUTH_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured PostgreSQL database")
	}
	defer pool.Close()

	var randomPart [12]byte
	if _, err := rand.Read(randomPart[:]); err != nil {
		t.Fatal("create unique integration suffix")
	}
	suffix := hex.EncodeToString(randomPart[:])
	repo := repository.NewAuth(pool)
	ctx := context.Background()

	var emails []string
	trackEmail := func(email string) string {
		emails = append(emails, email)
		return email
	}
	defer func() {
		for _, email := range emails {
			_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email)
		}
	}()

	placeholderHash, err := auth.HashPassword("placeholder-" + suffix)
	if err != nil {
		t.Fatal("hash placeholder password")
	}

	t.Run("new google user is created verified active role user", func(t *testing.T) {
		sub := "google-sub-new-" + suffix
		email := trackEmail("google-new-" + suffix + "@example.test")
		user, err := repo.ResolveGoogleUser(ctx, sub, email, "Google New User", placeholderHash, false)
		if err != nil {
			t.Fatalf("ResolveGoogleUser() error = %v", err)
		}
		if user.Email != email || user.Name != "Google New User" || user.Role != "user" || !user.IsActive || user.EmailVerifiedAt == nil || user.PasswordHash != placeholderHash {
			t.Fatalf("new Google user = %+v, want verified active role=user with placeholder hash", user)
		}
		var googleSub string
		if err := pool.QueryRow(ctx, "SELECT google_sub FROM users WHERE id = $1", user.ID).Scan(&googleSub); err != nil || googleSub != sub {
			t.Fatalf("stored google_sub = %q (%v), want %q", googleSub, err, sub)
		}
		if auth.CheckPassword("placeholder-"+suffix, user.PasswordHash) == false {
			// sanity check: the hash is a real bcrypt hash of the test placeholder
			t.Fatal("test placeholder hash did not verify")
		}

		same, err := repo.ResolveGoogleUser(ctx, sub, trackEmail("google-new-other-"+suffix+"@example.test"), "Other Name", placeholderHash, false)
		if err != nil || same.ID != user.ID {
			t.Fatalf("repeat sub lookup = (%+v, %v), want same user %d", same, err, user.ID)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE google_sub = $1", sub).Scan(&count); err != nil || count != 1 {
			t.Fatalf("users with google_sub = %d (%v), want 1", count, err)
		}
	})

	t.Run("existing unverified admin auto-links and preserves credentials role name", func(t *testing.T) {
		email := trackEmail("google-link-admin-" + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("existing-admin-password")
		if err != nil {
			t.Fatal("hash existing password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Existing Admin', 'admin', true, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert existing admin fixture")
		}

		sub := "google-sub-admin-" + suffix
		user, err := repo.ResolveGoogleUser(ctx, sub, email, "Google Display Name", placeholderHash, true)
		if err != nil {
			t.Fatalf("ResolveGoogleUser() error = %v", err)
		}
		if user.ID != existingID || user.Role != "admin" || user.Name != "Existing Admin" || user.PasswordHash != passwordHash || !user.IsActive || user.EmailVerifiedAt == nil {
			t.Fatalf("auto-linked admin = %+v, want preserved role/name/password and verified email", user)
		}
		var googleSub string
		if err := pool.QueryRow(ctx, "SELECT google_sub FROM users WHERE id = $1", existingID).Scan(&googleSub); err != nil || googleSub != sub {
			t.Fatalf("stored google_sub = %q (%v), want %q", googleSub, err, sub)
		}
		if !auth.CheckPassword("existing-admin-password", user.PasswordHash) {
			t.Fatal("existing password hash changed during auto-link")
		}
	})

	t.Run("existing verified user keeps verification timestamp and role user", func(t *testing.T) {
		email := trackEmail("google-link-user-" + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("existing-user-password")
		if err != nil {
			t.Fatal("hash existing password")
		}
		verifiedAt := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Existing User', 'user', true, $3)
			RETURNING id`, email, passwordHash, verifiedAt).Scan(&existingID); err != nil {
			t.Fatal("insert existing user fixture")
		}

		sub := "google-sub-user-" + suffix
		user, err := repo.ResolveGoogleUser(ctx, sub, email, "Google Name", placeholderHash, true)
		if err != nil {
			t.Fatalf("ResolveGoogleUser() error = %v", err)
		}
		if user.ID != existingID || user.Role != "user" || user.Name != "Existing User" || user.PasswordHash != passwordHash || user.EmailVerifiedAt == nil || !user.EmailVerifiedAt.Equal(verifiedAt) {
			t.Fatalf("auto-linked user = %+v, want role user and existing verification time %s", user, verifiedAt)
		}
	})

	t.Run("inactive user is returned untouched without linking", func(t *testing.T) {
		email := trackEmail("google-link-inactive-" + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("inactive-password")
		if err != nil {
			t.Fatal("hash inactive password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Inactive User', 'user', false, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert inactive user fixture")
		}

		sub := "google-sub-inactive-" + suffix
		user, err := repo.ResolveGoogleUser(ctx, sub, email, "Google Name", placeholderHash, true)
		if err != nil {
			t.Fatalf("ResolveGoogleUser() error = %v", err)
		}
		if user.ID != existingID || user.IsActive || user.EmailVerifiedAt != nil {
			t.Fatalf("inactive user = %+v, want inactive returned untouched", user)
		}
		var googleSub *string
		if err := pool.QueryRow(ctx, "SELECT google_sub FROM users WHERE id = $1", existingID).Scan(&googleSub); err != nil || googleSub != nil {
			t.Fatalf("inactive user google_sub = %v (%v), want NULL", googleSub, err)
		}
	})

	t.Run("email already linked to another google subject conflicts", func(t *testing.T) {
		email := trackEmail("google-link-owner-" + suffix + "@example.test")
		ownerSub := "google-sub-owner-" + suffix
		passwordHash, err := auth.HashPassword("owner-password")
		if err != nil {
			t.Fatal("hash owner password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at, google_sub)
			VALUES ($1, $2, 'Owner User', 'user', true, now(), $3)
			RETURNING id`, email, passwordHash, ownerSub).Scan(&existingID); err != nil {
			t.Fatal("insert linked user fixture")
		}

		_, err = repo.ResolveGoogleUser(ctx, "google-sub-intruder-"+suffix, email, "Intruder", placeholderHash, true)
		if !errors.Is(err, repository.ErrAuthConflict) {
			t.Fatalf("ResolveGoogleUser() error = %v, want ErrAuthConflict", err)
		}
		var googleSub string
		if err := pool.QueryRow(ctx, "SELECT google_sub FROM users WHERE id = $1", existingID).Scan(&googleSub); err != nil || googleSub != ownerSub {
			t.Fatalf("google_sub after conflict = %q (%v), want owner %q", googleSub, err, ownerSub)
		}
	})

	t.Run("concurrent google registrations converge on one user", func(t *testing.T) {
		sub := "google-sub-race-" + suffix
		email := trackEmail("google-race-" + suffix + "@example.test")
		const workers = 4
		results := make([]int64, workers)
		errs := make([]error, workers)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				<-start
				user, err := repo.ResolveGoogleUser(context.Background(), sub, email, "Race User", placeholderHash, true)
				results[index] = user.ID
				errs[index] = err
			}(i)
		}
		close(start)
		wg.Wait()

		for i := 0; i < workers; i++ {
			if errs[i] != nil {
				t.Fatalf("worker %d ResolveGoogleUser() error = %v", i, errs[i])
			}
			if results[i] == 0 || results[i] != results[0] {
				t.Fatalf("worker %d user ID = %d, want shared ID %d", i, results[i], results[0])
			}
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE google_sub = $1 OR email = $2", sub, email).Scan(&count); err != nil || count != 1 {
			t.Fatalf("users after concurrent resolve = %d (%v), want 1", count, err)
		}
	})

	t.Run("concurrent auto-link converges without losing role or password", func(t *testing.T) {
		email := trackEmail("google-race-link-" + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("race-link-password")
		if err != nil {
			t.Fatal("hash race link password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Race Admin', 'admin', true, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert race link fixture")
		}

		sub := "google-sub-race-link-" + suffix
		const workers = 4
		results := make([]int64, workers)
		errs := make([]error, workers)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				<-start
				user, err := repo.ResolveGoogleUser(context.Background(), sub, email, "Race Name", placeholderHash, true)
				results[index] = user.ID
				errs[index] = err
			}(i)
		}
		close(start)
		wg.Wait()
		for i := 0; i < workers; i++ {
			if errs[i] != nil || results[i] != existingID {
				t.Fatalf("worker %d result = (%d, %v), want (%d, nil)", i, results[i], errs[i], existingID)
			}
		}
		var role, storedHash string
		var googleSub string
		if err := pool.QueryRow(ctx, "SELECT role::text, password_hash, google_sub FROM users WHERE id = $1", existingID).Scan(&role, &storedHash, &googleSub); err != nil {
			t.Fatal("reload race-linked admin")
		}
		if role != "admin" || storedHash != passwordHash || googleSub != sub {
			t.Fatalf("race-linked admin = (role=%q, hashChanged=%v, sub=%q), want preserved admin/hash and linked sub", role, storedHash != passwordHash, googleSub)
		}
	})

	t.Run("existing unlinked email rejects auto-link when policy disallows then links when allowed", func(t *testing.T) {
		email := trackEmail("google-link-policy-" + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("policy-password")
		if err != nil {
			t.Fatal("hash policy password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Policy User', 'user', true, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert policy fixture")
		}
		sub := "google-sub-policy-" + suffix

		if _, err := repo.ResolveGoogleUser(ctx, sub, email, "Google Policy", placeholderHash, false); !errors.Is(err, repository.ErrGoogleAutoLinkNotAllowed) {
			t.Fatalf("ResolveGoogleUser(disallowed) error = %v, want ErrGoogleAutoLinkNotAllowed", err)
		}
		var googleSub *string
		var verifiedAt *time.Time
		if err := pool.QueryRow(ctx, "SELECT google_sub, email_verified_at FROM users WHERE id = $1", existingID).Scan(&googleSub, &verifiedAt); err != nil {
			t.Fatal("reload policy user after rejected link")
		}
		if googleSub != nil || verifiedAt != nil {
			t.Fatal("rejected auto-link mutated the existing user")
		}

		user, err := repo.ResolveGoogleUser(ctx, sub, email, "Google Policy", placeholderHash, true)
		if err != nil || user.ID != existingID || user.EmailVerifiedAt == nil {
			t.Fatalf("ResolveGoogleUser(allowed) = (%+v, %v), want linked verified existing user", user, err)
		}
	})
}
