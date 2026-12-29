package usecase

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
)

var ErrInvalidSeedAdmin = errors.New("seed admin email or password is invalid")

type SeedAdminRepository interface {
	SeedAdmin(context.Context, string, string, string) (entity.User, error)
}

type SeedAdmin struct {
	repository SeedAdminRepository
}

func NewSeedAdmin(repository SeedAdminRepository) *SeedAdmin {
	return &SeedAdmin{repository: repository}
}

func (s *SeedAdmin) Seed(ctx context.Context, email, password string) (entity.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || !strings.Contains(email, "@") || password == "" || len([]byte(password)) > 72 {
		return entity.User{}, ErrInvalidSeedAdmin
	}

	name := strings.SplitN(email, "@", 2)[0]
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return entity.User{}, err
	}
	return s.repository.SeedAdmin(ctx, email, passwordHash, name)
}
