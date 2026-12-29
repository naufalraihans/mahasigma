package usecase

import (
	"context"
	"errors"
	"strings"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
)

var ErrCurrentPassword = errors.New("current password is incorrect")

type ProfileRepository interface {
	UserByID(context.Context, int64) (entity.User, error)
	UpdateProfileName(context.Context, int64, string) (entity.User, error)
	UpdatePassword(context.Context, int64, string) error
}

type Profile struct {
	repository ProfileRepository
}

func NewProfile(repository ProfileRepository) *Profile {
	return &Profile{repository: repository}
}

func (s *Profile) UserByID(ctx context.Context, id int64) (entity.User, error) {
	return s.repository.UserByID(ctx, id)
}

func (s *Profile) UpdateName(ctx context.Context, id int64, name string) (entity.User, error) {
	return s.repository.UpdateProfileName(ctx, id, strings.TrimSpace(name))
}

func (s *Profile) ChangePassword(ctx context.Context, id int64, currentPassword, newPassword string) error {
	if !auth.ValidPassword(newPassword) {
		return auth.ErrInvalidPassword
	}

	user, err := s.repository.UserByID(ctx, id)
	if err != nil {
		return err
	}
	if !auth.CheckPassword(currentPassword, user.PasswordHash) {
		return ErrCurrentPassword
	}

	passwordHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repository.UpdatePassword(ctx, id, passwordHash)
}
