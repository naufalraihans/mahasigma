package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
)

func TestAdminUsersProtectsLastVerifiedAdmin(t *testing.T) {
	service, repository, starter := newAdminUsersTestService(verifiedAdmin(1))
	role := "user"
	_, err := service.Update(context.Background(), 1, &role, nil)
	if !errors.Is(err, ErrLastVerifiedAdmin) {
		t.Fatalf("Update() error = %v, want ErrLastVerifiedAdmin", err)
	}
	if repository.updateCalls != 0 || starter.transactions[0].committed || !starter.transactions[0].rolledBack {
		t.Fatal("last-admin conflict was not rolled back before updating")
	}
}

func TestAdminUsersPatchFalseAndConcurrentLastAdminChanges(t *testing.T) {
	active := false
	service, repository, starter := newAdminUsersTestService(entity.User{ID: 3, Role: "user", IsActive: true})
	updated, err := service.Update(context.Background(), 3, nil, &active)
	if err != nil {
		t.Fatalf("Update(is_active=false) error = %v", err)
	}
	if updated.IsActive || repository.lastActive == nil || *repository.lastActive || !starter.transactions[0].committed {
		t.Fatal("false is_active did not apply and commit")
	}

	admins := []entity.User{verifiedAdmin(11), verifiedAdmin(12)}
	service, repository, _ = newAdminUsersTestService(admins...)
	var wait sync.WaitGroup
	errorsFound := make(chan error, len(admins))
	for _, admin := range admins {
		wait.Add(1)
		go func(id int64) {
			defer wait.Done()
			role := "user"
			_, err := service.Update(context.Background(), id, &role, nil)
			errorsFound <- err
		}(admin.ID)
	}
	wait.Wait()
	close(errorsFound)
	conflicts, successes := 0, 0
	for err := range errorsFound {
		switch {
		case errors.Is(err, ErrLastVerifiedAdmin):
			conflicts++
		case err == nil:
			successes++
		default:
			t.Fatalf("concurrent Update() error = %v", err)
		}
	}
	if conflicts != 1 || successes != 1 || repository.activeVerifiedAdminCount() != 1 {
		t.Fatalf("concurrent demotions: conflicts=%d successes=%d active verified admins=%d; want 1, 1, 1", conflicts, successes, repository.activeVerifiedAdminCount())
	}
}

func newAdminUsersTestService(users ...entity.User) (*AdminUsers, *adminUsersRepositoryStub, *adminUsersTransactionStarterStub) {
	repository := &adminUsersRepositoryStub{users: make(map[int64]entity.User)}
	for _, user := range users {
		repository.users[user.ID] = user
	}
	starter := &adminUsersTransactionStarterStub{}
	return NewAdminUsers(starter, repository), repository, starter
}

func verifiedAdmin(id int64) entity.User {
	verifiedAt := time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC)
	return entity.User{ID: id, Role: "admin", IsActive: true, EmailVerifiedAt: &verifiedAt}
}

type adminUsersTransactionStarterStub struct {
	mu           sync.Mutex
	transactions []*adminUsersTransactionStub
}

func (s *adminUsersTransactionStarterStub) Begin(context.Context) (pgx.Tx, error) {
	tx := &adminUsersTransactionStub{}
	s.mu.Lock()
	s.transactions = append(s.transactions, tx)
	s.mu.Unlock()
	return tx, nil
}

type adminUsersTransactionStub struct {
	pgx.Tx
	mu         sync.Mutex
	completed  bool
	committed  bool
	rolledBack bool
	onDone     func()
}

func (tx *adminUsersTransactionStub) Commit(context.Context) error {
	tx.finish(true)
	return nil
}

func (tx *adminUsersTransactionStub) Rollback(context.Context) error {
	tx.finish(false)
	return nil
}

func (tx *adminUsersTransactionStub) finish(committed bool) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.completed {
		return
	}
	tx.completed = true
	tx.committed = committed
	tx.rolledBack = !committed
	if tx.onDone != nil {
		tx.onDone()
	}
}

type adminUsersRepositoryStub struct {
	mu          sync.Mutex
	users       map[int64]entity.User
	updateCalls int
	lastActive  *bool
}

func (*adminUsersRepositoryStub) Count(context.Context, string, *string, *bool) (int, error) {
	return 0, nil
}

func (*adminUsersRepositoryStub) List(context.Context, string, *string, *bool, int64, int64) ([]entity.User, error) {
	return nil, nil
}

func (r *adminUsersRepositoryStub) UserByID(_ context.Context, id int64) (entity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.users[id], nil
}

func (r *adminUsersRepositoryStub) LockMutations(_ context.Context, tx pgx.Tx) error {
	r.mu.Lock()
	tx.(*adminUsersTransactionStub).onDone = r.mu.Unlock
	return nil
}

func (r *adminUsersRepositoryStub) UserByIDTx(_ context.Context, _ pgx.Tx, id int64) (entity.User, error) {
	user, ok := r.users[id]
	if !ok {
		return entity.User{}, errors.New("not found")
	}
	return user, nil
}

func (r *adminUsersRepositoryStub) CountOtherActiveVerifiedAdmins(_ context.Context, _ pgx.Tx, id int64) (int, error) {
	count := 0
	for userID, user := range r.users {
		if userID != id && user.Role == "admin" && user.IsActive && user.EmailVerifiedAt != nil {
			count++
		}
	}
	return count, nil
}

func (r *adminUsersRepositoryStub) Update(_ context.Context, _ pgx.Tx, id int64, role *string, isActive *bool) (entity.User, error) {
	user := r.users[id]
	if role != nil {
		user.Role = *role
	}
	if isActive != nil {
		value := *isActive
		r.lastActive = &value
		user.IsActive = value
	}
	r.users[id] = user
	r.updateCalls++
	return user, nil
}

func (r *adminUsersRepositoryStub) activeVerifiedAdminCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, user := range r.users {
		if user.Role == "admin" && user.IsActive && user.EmailVerifiedAt != nil {
			count++
		}
	}
	return count
}

var _ AdminUsersRepository = (*adminUsersRepositoryStub)(nil)
var _ AdminUsersTransactionStarter = (*adminUsersTransactionStarterStub)(nil)
