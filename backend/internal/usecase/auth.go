package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
)

const (
	VerificationTokenLifetime  = 24 * time.Hour
	PasswordResetTokenLifetime = time.Hour
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrEmailDelivery      = errors.New("email delivery failed")
)

type AuthRepository interface {
	CreateUser(context.Context, string, string, string, string, time.Time) (entity.User, error)
	UserByEmail(context.Context, string) (entity.User, error)
	UserByID(context.Context, int64) (entity.User, error)
	CreateToken(context.Context, int64, string, string, time.Time) error
	VerifyEmail(context.Context, string) (int64, error)
	ResetPassword(context.Context, string, string) error
	ResolveGoogleUser(context.Context, string, string, string, string, bool) (entity.User, error)
}

type Mailer interface {
	Send(context.Context, string, string, string, string) error
}

type Auth struct {
	repository    AuthRepository
	mailer        Mailer
	publicBaseURL string
	now           func() time.Time
	google        GoogleOAuthClient
}

func NewAuth(repository AuthRepository, mailer Mailer, publicBaseURL string, options ...AuthOption) *Auth {
	service := &Auth{repository: repository, mailer: mailer, publicBaseURL: strings.TrimRight(publicBaseURL, "/"), now: timezone.Now}
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	return service
}

func (s *Auth) PublicBaseURL() string {
	return s.publicBaseURL
}

func (s *Auth) Register(ctx context.Context, email, password, name string) (entity.User, error) {
	email = normalizeEmail(email)
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return entity.User{}, err
	}
	token, err := newToken()
	if err != nil {
		return entity.User{}, err
	}
	user, err := s.repository.CreateUser(ctx, email, passwordHash, strings.TrimSpace(name), hashToken(token), s.now().Add(VerificationTokenLifetime))
	if errors.Is(err, repository.ErrAuthConflict) {
		return entity.User{}, repository.ErrAuthConflict
	}
	if err != nil {
		return entity.User{}, err
	}
	if err := s.sendVerification(ctx, user, token); err != nil {
		return entity.User{}, ErrEmailDelivery
	}
	return user, nil
}

func (s *Auth) Login(ctx context.Context, email, password string) (entity.User, error) {
	user, err := s.repository.UserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, repository.ErrAuthNotFound) {
		return entity.User{}, ErrInvalidCredentials
	}
	if err != nil {
		return entity.User{}, err
	}
	if !user.IsActive || !auth.CheckPassword(password, user.PasswordHash) {
		return entity.User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Auth) UserByID(ctx context.Context, id int64) (entity.User, error) {
	return s.repository.UserByID(ctx, id)
}

func (s *Auth) VerifyEmail(ctx context.Context, token string) (entity.User, error) {
	userID, err := s.repository.VerifyEmail(ctx, hashToken(token))
	if errors.Is(err, repository.ErrAuthNotFound) {
		return entity.User{}, ErrInvalidToken
	}
	if err != nil {
		return entity.User{}, err
	}
	return s.repository.UserByID(ctx, userID)
}

func (s *Auth) ResendVerification(ctx context.Context, email string) error {
	user, err := s.repository.UserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, repository.ErrAuthNotFound) || (err == nil && (!user.IsActive || user.EmailVerifiedAt != nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	if err := s.repository.CreateToken(ctx, user.ID, "email_verification", hashToken(token), s.now().Add(VerificationTokenLifetime)); err != nil {
		return err
	}
	if err := s.sendVerification(ctx, user, token); err != nil {
		return ErrEmailDelivery
	}
	return nil
}

func (s *Auth) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.repository.UserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, repository.ErrAuthNotFound) || (err == nil && !user.IsActive) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	if err := s.repository.CreateToken(ctx, user.ID, "password_reset", hashToken(token), s.now().Add(PasswordResetTokenLifetime)); err != nil {
		return err
	}
	link := s.publicBaseURL + "/reset-password?token=" + url.QueryEscape(token)
	if err := s.mailer.Send(ctx, user.Email, "Reset password Mahasigma", "Gunakan tautan ini untuk mengatur ulang password: "+link, "<p>Gunakan tautan berikut untuk mengatur ulang password:</p><p><a href=\""+link+"\">Reset password</a></p>"); err != nil {
		return ErrEmailDelivery
	}
	return nil
}

func (s *Auth) ResetPassword(ctx context.Context, token, password string) error {
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	err = s.repository.ResetPassword(ctx, hashToken(token), passwordHash)
	if errors.Is(err, repository.ErrAuthNotFound) {
		return ErrInvalidToken
	}
	return err
}

func (s *Auth) sendVerification(ctx context.Context, user entity.User, token string) error {
	link := s.publicBaseURL + "/verify-email?token=" + url.QueryEscape(token)
	text := fmt.Sprintf("Halo %s, verifikasi email Mahasigma melalui tautan ini: %s", user.Name, link)
	html := fmt.Sprintf("<p>Halo %s,</p><p>Verifikasi email Mahasigma melalui tautan berikut:</p><p><a href=\"%s\">Verifikasi email</a></p>", htmlEscape(user.Name), htmlEscape(link))
	return s.mailer.Send(ctx, user.Email, "Verifikasi email Mahasigma", text, html)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func newToken() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func htmlEscape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&#34;", "'", "&#39;").Replace(value)
}
