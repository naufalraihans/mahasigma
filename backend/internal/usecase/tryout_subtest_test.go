package usecase

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

type subtestRepository struct {
	TryoutEngineRepository
	get     entity.Tryout
	replace func(int64, []entity.TryoutSubtest) (entity.Tryout, error)
	update  func(int64, entity.TryoutUpdate) (entity.Tryout, error)
}

func (r *subtestRepository) GetTryout(context.Context, int64) (entity.Tryout, error) {
	return r.get, nil
}

func (r *subtestRepository) ReplaceTryoutSubtests(_ context.Context, id int64, subtests []entity.TryoutSubtest) (entity.Tryout, error) {
	if r.replace == nil {
		return entity.Tryout{}, errors.New("unexpected repository call")
	}
	return r.replace(id, subtests)
}

func (r *subtestRepository) UpdateTryout(_ context.Context, id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
	if r.update == nil {
		return entity.Tryout{}, errors.New("unexpected repository call")
	}
	return r.update(id, update)
}

func TestReplaceTryoutSubtestsValidatesBeforeRepository(t *testing.T) {
	many := make([]entity.TryoutSubtest, 51)
	for index := range many {
		many[index] = entity.TryoutSubtest{Name: "S" + strings.Repeat("x", index), DurationMinutes: 1}
	}
	invalid := []struct {
		name     string
		tryoutID int64
		subtests []entity.TryoutSubtest
		want     error
	}{
		{"non-positive tryout", 0, nil, repository.ErrTryoutEngineNotFound},
		{"too many subtests", 1, many, ErrInvalidTryoutEngineInput},
		{"blank name", 1, []entity.TryoutSubtest{{Name: "   ", DurationMinutes: 5}}, ErrInvalidTryoutEngineInput},
		{"name too long", 1, []entity.TryoutSubtest{{Name: strings.Repeat("x", 101), DurationMinutes: 5}}, ErrInvalidTryoutEngineInput},
		{"zero duration", 1, []entity.TryoutSubtest{{Name: "PU", DurationMinutes: 0}}, ErrInvalidTryoutEngineInput},
		{"negative duration", 1, []entity.TryoutSubtest{{Name: "PU", DurationMinutes: -1}}, ErrInvalidTryoutEngineInput},
		{"duplicate trimmed names", 1, []entity.TryoutSubtest{
			{Name: "PU", DurationMinutes: 5}, {Name: " PU ", DurationMinutes: 5},
		}, ErrInvalidTryoutEngineInput},
		{"total overflow", 1, []entity.TryoutSubtest{
			{Name: "A", DurationMinutes: math.MaxInt32}, {Name: "B", DurationMinutes: 1},
		}, ErrInvalidTryoutEngineInput},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			r := &subtestRepository{replace: func(int64, []entity.TryoutSubtest) (entity.Tryout, error) {
				t.Fatal("invalid subtests reached repository")
				return entity.Tryout{}, nil
			}}
			_, err := NewTryoutEngine(r, nil).ReplaceTryoutSubtests(context.Background(), test.tryoutID, test.subtests)
			if !errors.Is(err, test.want) {
				t.Fatalf("error=%v, want %v", err, test.want)
			}
		})
	}
}

func TestReplaceTryoutSubtestsTrimsNamesAndAssignsOrder(t *testing.T) {
	var captured []entity.TryoutSubtest
	r := &subtestRepository{replace: func(id int64, subtests []entity.TryoutSubtest) (entity.Tryout, error) {
		if id != 7 {
			t.Fatalf("tryout id=%d, want 7", id)
		}
		captured = append([]entity.TryoutSubtest(nil), subtests...)
		return entity.Tryout{ID: id, DurationMinutes: 35, Subtests: subtests}, nil
	}}
	got, err := NewTryoutEngine(r, nil).ReplaceTryoutSubtests(context.Background(), 7, []entity.TryoutSubtest{
		{Name: "  PU  ", DurationMinutes: 20},
		{Name: "Pengetahuan Kuantitatif", DurationMinutes: 15},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(captured) != 2 || captured[0] != (entity.TryoutSubtest{Name: "PU", DurationMinutes: 20, OrderIndex: 0}) ||
		captured[1] != (entity.TryoutSubtest{Name: "Pengetahuan Kuantitatif", DurationMinutes: 15, OrderIndex: 1}) {
		t.Fatalf("normalized subtests=%+v", captured)
	}
	if got.DurationMinutes != 35 || len(got.Subtests) != 2 {
		t.Fatalf("result mismatch: %+v", got)
	}
	// An empty list is valid at usecase level (draft clears config; repository
	// rejects it for published tryouts).
	if _, err := NewTryoutEngine(r, nil).ReplaceTryoutSubtests(context.Background(), 7, nil); err != nil {
		t.Fatalf("empty subtest list rejected by usecase: %v", err)
	}
}

func TestUpdateTryoutRejectsDerivedDurationWhenSubtestsExist(t *testing.T) {
	duration := 99
	base := entity.Tryout{ID: 3, Slug: "s", Title: "t", DurationMinutes: 30, Status: "draft"}

	withSubtests := &subtestRepository{
		get: base,
		update: func(int64, entity.TryoutUpdate) (entity.Tryout, error) {
			t.Fatal("derived duration patch reached repository")
			return entity.Tryout{}, nil
		},
	}
	current := base
	current.Subtests = []entity.TryoutSubtest{{Name: "PU", DurationMinutes: 30}}
	withSubtests.get = current
	if _, err := NewTryoutEngine(withSubtests, nil).UpdateTryout(context.Background(), 3, entity.TryoutUpdate{DurationMinutes: &duration}); !errors.Is(err, repository.ErrTryoutDurationDerived) {
		t.Fatalf("error=%v, want ErrTryoutDurationDerived", err)
	}

	withoutSubtests := &subtestRepository{
		get: base,
		update: func(id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
			if id != 3 || update.DurationMinutes == nil || *update.DurationMinutes != 99 {
				t.Fatalf("unexpected update id=%d update=%+v", id, update)
			}
			return entity.Tryout{ID: 3, DurationMinutes: 99, Status: "draft"}, nil
		},
	}
	updated, err := NewTryoutEngine(withoutSubtests, nil).UpdateTryout(context.Background(), 3, entity.TryoutUpdate{DurationMinutes: &duration})
	if err != nil || updated.DurationMinutes != 99 {
		t.Fatalf("draft duration update failed: updated=%+v err=%v", updated, err)
	}
}
