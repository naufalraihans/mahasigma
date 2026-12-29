package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"

	"github.com/jackc/pgx/v5"
)

var (
	ErrLastVerifiedAdmin = errors.New("cannot remove the last active verified admin")
	ErrInvalidUserPage   = errors.New("invalid user pagination")
)

type AdminUsersTransactionStarter interface {
	Begin(context.Context) (pgx.Tx, error)
}

type AdminUsersRepository interface {
	Count(context.Context, string, *string, *bool) (int, error)
	List(context.Context, string, *string, *bool, int64, int64) ([]entity.User, error)
	UserByID(context.Context, int64) (entity.User, error)
	LockMutations(context.Context, pgx.Tx) error
	UserByIDTx(context.Context, pgx.Tx, int64) (entity.User, error)
	CountOtherActiveVerifiedAdmins(context.Context, pgx.Tx, int64) (int, error)
	Update(context.Context, pgx.Tx, int64, *string, *bool) (entity.User, error)
}

type AdminUserFilter struct {
	Query    string
	Role     *string
	IsActive *bool
	Page     int
	PerPage  int
}

type AdminUserPage struct {
	Users      []entity.User
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type AdminUsers struct {
	transactions AdminUsersTransactionStarter
	repository   AdminUsersRepository
}

func NewAdminUsers(transactions AdminUsersTransactionStarter, repository AdminUsersRepository) *AdminUsers {
	return &AdminUsers{transactions: transactions, repository: repository}
}

func (s *AdminUsers) List(ctx context.Context, filter AdminUserFilter) (AdminUserPage, error) {
	if filter.Page < 1 || filter.PerPage < 1 || filter.PerPage > 100 || int64(filter.Page-1) > math.MaxInt64/int64(filter.PerPage) {
		return AdminUserPage{}, ErrInvalidUserPage
	}
	filter.Query = strings.TrimSpace(filter.Query)
	total, err := s.repository.Count(ctx, filter.Query, filter.Role, filter.IsActive)
	if err != nil {
		return AdminUserPage{}, err
	}
	users, err := s.repository.List(ctx, filter.Query, filter.Role, filter.IsActive, int64(filter.PerPage), int64(filter.Page-1)*int64(filter.PerPage))
	if err != nil {
		return AdminUserPage{}, err
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + filter.PerPage - 1) / filter.PerPage
	}
	return AdminUserPage{Users: users, Page: filter.Page, PerPage: filter.PerPage, Total: total, TotalPages: totalPages}, nil
}

func (s *AdminUsers) UserByID(ctx context.Context, id int64) (entity.User, error) {
	return s.repository.UserByID(ctx, id)
}

func (s *AdminUsers) Update(ctx context.Context, id int64, role *string, isActive *bool) (entity.User, error) {
	if role == nil && isActive == nil {
		return entity.User{}, ErrInvalidAdminUserUpdate
	}
	if role != nil && *role != "user" && *role != "admin" {
		return entity.User{}, ErrInvalidAdminUserUpdate
	}

	tx, err := s.transactions.Begin(ctx)
	if err != nil {
		return entity.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repository.LockMutations(ctx, tx); err != nil {
		return entity.User{}, err
	}
	current, err := s.repository.UserByIDTx(ctx, tx, id)
	if err != nil {
		return entity.User{}, err
	}
	newRole := current.Role
	if role != nil {
		newRole = *role
	}
	newActive := current.IsActive
	if isActive != nil {
		newActive = *isActive
	}
	removingVerifiedAdmin := current.Role == "admin" && current.IsActive && current.EmailVerifiedAt != nil && (newRole != "admin" || !newActive)
	if removingVerifiedAdmin {
		others, err := s.repository.CountOtherActiveVerifiedAdmins(ctx, tx, id)
		if err != nil {
			return entity.User{}, err
		}
		if others == 0 {
			return entity.User{}, ErrLastVerifiedAdmin
		}
	}

	updated, err := s.repository.Update(ctx, tx, id, role, isActive)
	if err != nil {
		return entity.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.User{}, err
	}
	return updated, nil
}

var ErrInvalidAdminUserUpdate = errors.New("invalid admin user update")

var _ AdminUsersRepository = (*repository.AdminUsers)(nil)
