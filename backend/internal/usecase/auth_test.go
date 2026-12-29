package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

func TestRegisterPersistsAccountAndTokenWhenMailFails(t *testing.T) {
	service, repo, mailer := newTestAuth()
	mailer.err = errors.New("private provider failure")

	_, err := service.Register(context.Background(), " Person@Example.COM ", "password-123", "Person")
	if !errors.Is(err, ErrEmailDelivery) {
		t.Fatalf("Register() error = %v, want mail delivery error", err)
	}
	user, err := repo.UserByEmail(context.Background(), "person@example.com")
	if err != nil {
		t.Fatalf("user was not retained after mail failure: %v", err)
	}
	if user.Role != "user" || user.EmailVerifiedAt != nil || !auth.CheckPassword("password-123", user.PasswordHash) {
		t.Fatal("created user does not match registration policy")
	}
	if len(repo.tokens) != 1 {
		t.Fatalf("stored token count = %d, want 1", len(repo.tokens))
	}
	for hash, stored := range repo.tokens {
		expectedHash := sha256.Sum256([]byte(mailer.sent[0].token))
		if hash != hex.EncodeToString(expectedHash[:]) || len(hash) != 64 {
			t.Fatal("stored token is not the SHA-256 hash of the mailed token")
		}
		if got := stored.expiresAt.Sub(repo.now); got != VerificationTokenLifetime {
			t.Errorf("verification token TTL = %s, want %s", got, VerificationTokenLifetime)
		}
	}
}

func TestExpiredVerificationAndResetTokensAreRejected(t *testing.T) {
	service, repo, _ := newTestAuth()
	user, err := service.Register(context.Background(), "person@example.com", "password-123", "Person")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	const expiredVerification = "expired-verification-token"
	const expiredReset = "expired-reset-token"
	if err := repo.CreateToken(context.Background(), user.ID, "email_verification", hashToken(expiredVerification), repo.now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateToken(context.Background(), user.ID, "password_reset", hashToken(expiredReset), repo.now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyEmail(context.Background(), expiredVerification); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired VerifyEmail() error = %v, want invalid token", err)
	}
	if err := service.ResetPassword(context.Background(), expiredReset, "new-password-456"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired ResetPassword() error = %v, want invalid token", err)
	}
}

func TestUnverifiedLoginVerificationAndSingleUseToken(t *testing.T) {
	service, _, mailer := newTestAuth()
	_, err := service.Register(context.Background(), "person@example.com", "password-123", "Person")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	user, err := service.Login(context.Background(), "PERSON@example.com", "password-123")
	if err != nil || user.EmailVerifiedAt != nil {
		t.Fatalf("unverified login = (%+v, %v), want successful login with nil verified time", user, err)
	}

	verificationToken := mailerToken(t, mailer.sent[0])
	verified, err := service.VerifyEmail(context.Background(), verificationToken)
	if err != nil || verified.EmailVerifiedAt == nil {
		t.Fatalf("VerifyEmail() = (%+v, %v), want verified user", verified, err)
	}
	if _, err := service.VerifyEmail(context.Background(), verificationToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("second VerifyEmail() error = %v, want invalid token", err)
	}
}

func TestResendAndForgotDoNotEnumerateUnknownEmail(t *testing.T) {
	service, _, mailer := newTestAuth()
	if err := service.ResendVerification(context.Background(), "missing@example.com"); err != nil {
		t.Fatalf("ResendVerification(unknown) error = %v", err)
	}
	if err := service.ForgotPassword(context.Background(), "missing@example.com"); err != nil {
		t.Fatalf("ForgotPassword(unknown) error = %v", err)
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("unknown email triggered %d emails, want none", len(mailer.sent))
	}
}

func TestResendInvalidatesPriorVerificationToken(t *testing.T) {
	service, repo, mailer := newTestAuth()
	if _, err := service.Register(context.Background(), "person@example.com", "password-123", "Person"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	oldToken := mailerToken(t, mailer.sent[0])
	if err := service.ResendVerification(context.Background(), " PERSON@example.com "); err != nil {
		t.Fatalf("ResendVerification() error = %v", err)
	}
	if _, err := service.VerifyEmail(context.Background(), oldToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("old verification token error = %v, want invalid token", err)
	}
	var activeTokens int
	for _, token := range repo.tokensFor("email_verification") {
		if token.usedAt == nil {
			activeTokens++
		}
	}
	if activeTokens != 1 {
		t.Fatalf("active verification tokens = %d, want one", activeTokens)
	}
}

func TestForgotPasswordAndResetAreSingleUse(t *testing.T) {
	service, repo, mailer := newTestAuth()
	if _, err := service.Register(context.Background(), "person@example.com", "password-123", "Person"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := service.ForgotPassword(context.Background(), "person@example.com"); err != nil {
		t.Fatalf("ForgotPassword() error = %v", err)
	}
	resetToken := mailerToken(t, mailer.sent[len(mailer.sent)-1])
	if got := repo.tokensFor("password_reset")[0].expiresAt.Sub(repo.now); got != PasswordResetTokenLifetime {
		t.Fatalf("password reset token TTL = %s, want %s", got, PasswordResetTokenLifetime)
	}
	if err := service.ResetPassword(context.Background(), resetToken, "new-password-456"); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	user, err := repo.UserByEmail(context.Background(), "person@example.com")
	if err != nil || !auth.CheckPassword("new-password-456", user.PasswordHash) || auth.CheckPassword("password-123", user.PasswordHash) {
		t.Fatal("reset did not replace the stored password")
	}
	if err := service.ResetPassword(context.Background(), resetToken, "another-password"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("second ResetPassword() error = %v, want invalid token", err)
	}
}

func TestMailerFailureOnPasswordEmailKeepsTokenAndReturnsGenericSuccess(t *testing.T) {
	service, repo, mailer := newTestAuth()
	if _, err := service.Register(context.Background(), "person@example.com", "password-123", "Person"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	mailer.err = errors.New("private provider failure")
	if err := service.ForgotPassword(context.Background(), "person@example.com"); !errors.Is(err, ErrEmailDelivery) {
		t.Fatalf("ForgotPassword() error = %v, want delivery sentinel for generic handler response", err)
	}
	if len(repo.tokensFor("password_reset")) != 1 {
		t.Fatal("password reset token was not retained after mail failure")
	}
}

func TestVerificationLinkUsesFrontendRoute(t *testing.T) {
	service, _, mailer := newTestAuth()
	service.publicBaseURL = strings.TrimRight("https://mahasigma.cloud/", "/")
	if _, err := service.Register(context.Background(), "person@example.com", "password-123", "<Person>"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if len(mailer.sent) != 1 || !strings.Contains(mailer.sent[0].text, "https://mahasigma.cloud/verify-email?token=") || strings.Contains(mailer.sent[0].html, "<Person>") {
		t.Fatal("verification message did not use the frontend route or escape HTML")
	}
	if mailer.sent[0].token == "" {
		t.Fatal("fake mailer could not recover verification token")
	}
}

type testAuthRepository struct {
	users      map[string]entity.User
	tokens     map[string]testToken
	googleSubs map[string]int64
	nextID     int64
	now        time.Time
}

type testToken struct {
	userID    int64
	typeName  string
	expiresAt time.Time
	usedAt    *time.Time
}

func newTestAuth() (*Auth, *testAuthRepository, *testMailer) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	repo := &testAuthRepository{users: make(map[string]entity.User), tokens: make(map[string]testToken), nextID: 1, now: now}
	mailer := &testMailer{}
	service := NewAuth(repo, mailer, "https://mahasigma.cloud")
	service.now = func() time.Time { return now }
	return service, repo, mailer
}

func (r *testAuthRepository) CreateUser(_ context.Context, email, passwordHash, name, tokenHash string, expiresAt time.Time) (entity.User, error) {
	if _, exists := r.users[email]; exists {
		return entity.User{}, repository.ErrAuthConflict
	}
	user := entity.User{ID: r.nextID, Email: email, PasswordHash: passwordHash, Name: name, Role: "user", IsActive: true, CreatedAt: r.now, UpdatedAt: r.now}
	r.nextID++
	r.users[email] = user
	r.tokens[tokenHash] = testToken{userID: user.ID, typeName: "email_verification", expiresAt: expiresAt}
	return user, nil
}

func (r *testAuthRepository) UserByEmail(_ context.Context, email string) (entity.User, error) {
	user, exists := r.users[email]
	if !exists {
		return entity.User{}, repository.ErrAuthNotFound
	}
	return user, nil
}

func (r *testAuthRepository) UserByID(_ context.Context, id int64) (entity.User, error) {
	for _, user := range r.users {
		if user.ID == id {
			return user, nil
		}
	}
	return entity.User{}, repository.ErrAuthNotFound
}

func (r *testAuthRepository) CreateToken(_ context.Context, userID int64, typeName, tokenHash string, expiresAt time.Time) error {
	for hash, token := range r.tokens {
		if token.userID == userID && token.typeName == typeName && token.usedAt == nil {
			now := r.now
			token.usedAt = &now
			r.tokens[hash] = token
		}
	}
	r.tokens[tokenHash] = testToken{userID: userID, typeName: typeName, expiresAt: expiresAt}
	return nil
}

func (r *testAuthRepository) VerifyEmail(_ context.Context, tokenHash string) (int64, error) {
	token, exists := r.tokens[tokenHash]
	if !exists || token.typeName != "email_verification" || token.usedAt != nil || !token.expiresAt.After(r.now) {
		return 0, repository.ErrAuthNotFound
	}
	now := r.now
	token.usedAt = &now
	r.tokens[tokenHash] = token
	user, err := r.UserByID(context.Background(), token.userID)
	if err != nil {
		return 0, err
	}
	user.EmailVerifiedAt = &now
	r.users[user.Email] = user
	return user.ID, nil
}

func (r *testAuthRepository) ResetPassword(_ context.Context, tokenHash, passwordHash string) error {
	token, exists := r.tokens[tokenHash]
	if !exists || token.typeName != "password_reset" || token.usedAt != nil || !token.expiresAt.After(r.now) {
		return repository.ErrAuthNotFound
	}
	now := r.now
	token.usedAt = &now
	r.tokens[tokenHash] = token
	user, err := r.UserByID(context.Background(), token.userID)
	if err != nil {
		return err
	}
	user.PasswordHash = passwordHash
	user.UpdatedAt = now
	r.users[user.Email] = user
	return nil
}

func (r *testAuthRepository) ResolveGoogleUser(_ context.Context, googleSub, email, name, placeholderPasswordHash string, allowEmailAutoLink bool) (entity.User, error) {
	if r.googleSubs == nil {
		r.googleSubs = make(map[string]int64)
	}
	if userID, exists := r.googleSubs[googleSub]; exists {
		return r.UserByID(context.Background(), userID)
	}
	for _, user := range r.users {
		if user.Email != email {
			continue
		}
		if !user.IsActive {
			return user, nil
		}
		if !allowEmailAutoLink {
			return entity.User{}, repository.ErrGoogleAutoLinkNotAllowed
		}
		now := r.now
		if user.EmailVerifiedAt == nil {
			user.EmailVerifiedAt = &now
		}
		user.UpdatedAt = now
		r.users[user.Email] = user
		r.googleSubs[googleSub] = user.ID
		return user, nil
	}
	user := entity.User{ID: r.nextID, Email: email, PasswordHash: placeholderPasswordHash, Name: name, Role: "user", IsActive: true, CreatedAt: r.now, UpdatedAt: r.now}
	now := r.now
	user.EmailVerifiedAt = &now
	r.nextID++
	r.users[email] = user
	r.googleSubs[googleSub] = user.ID
	return user, nil
}

func (r *testAuthRepository) tokensFor(typeName string) []testToken {
	var tokens []testToken
	for _, token := range r.tokens {
		if token.typeName == typeName {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

type testMailer struct {
	err  error
	sent []testEmail
}

type testEmail struct {
	to      string
	subject string
	text    string
	html    string
	token   string
}

func (m *testMailer) Send(_ context.Context, to, subject, text, html string) error {
	message := testEmail{to: to, subject: subject, text: text, html: html}
	if position := strings.LastIndex(text, "https://"); position >= 0 {
		link, err := url.Parse(strings.TrimSpace(text[position:]))
		if err == nil {
			message.token = link.Query().Get("token")
		}
	}
	m.sent = append(m.sent, message)
	return m.err
}

func mailerToken(t *testing.T, message testEmail) string {
	t.Helper()
	if message.token == "" {
		t.Fatal("fake mailer did not capture token")
	}
	return message.token
}
