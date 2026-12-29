package usecase

import (
	"context"
	"errors"
	"math"
	"testing"

	"mahasigma/backend/internal/entity"
)

type tryoutWriteRepository struct {
	TryoutEngineRepository
	create func(entity.Tryout) (entity.Tryout, error)
	get    func(int64) (entity.Tryout, error)
	update func(int64, entity.TryoutUpdate) (entity.Tryout, error)
}

func (r *tryoutWriteRepository) CreateTryout(_ context.Context, item entity.Tryout) (entity.Tryout, error) {
	if r.create == nil {
		return entity.Tryout{}, errors.New("unexpected CreateTryout call")
	}
	return r.create(item)
}

func (r *tryoutWriteRepository) GetTryout(_ context.Context, id int64) (entity.Tryout, error) {
	if r.get == nil {
		return entity.Tryout{}, errors.New("unexpected GetTryout call")
	}
	return r.get(id)
}

func (r *tryoutWriteRepository) UpdateTryout(_ context.Context, id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
	if r.update == nil {
		return entity.Tryout{}, errors.New("unexpected UpdateTryout call")
	}
	return r.update(id, update)
}

func TestCreateTryoutAllowsZeroDurationAndRejectsInvalidValues(t *testing.T) {
	base := entity.Tryout{Slug: "draft", Title: "Draft", IsFree: true, Status: "draft"}

	accepted := []struct {
		name     string
		duration int
	}{
		{"omitted duration defaults to zero", 0},
		{"legacy positive duration", 45},
		{"max int32 duration", math.MaxInt32},
	}
	for _, test := range accepted {
		t.Run(test.name, func(t *testing.T) {
			var captured entity.Tryout
			r := &tryoutWriteRepository{create: func(item entity.Tryout) (entity.Tryout, error) {
				captured = item
				item.ID = 9
				return item, nil
			}}
			item := base
			item.DurationMinutes = test.duration
			created, err := NewTryoutEngine(r, nil).CreateTryout(context.Background(), item)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if captured.DurationMinutes != test.duration || created.DurationMinutes != test.duration {
				t.Fatalf("duration captured=%d created=%d, want %d", captured.DurationMinutes, created.DurationMinutes, test.duration)
			}
		})
	}

	rejected := []struct {
		name     string
		duration int
	}{
		{"negative duration", -1},
		{"duration above int32", math.MaxInt32 + 1},
	}
	for _, test := range rejected {
		t.Run(test.name, func(t *testing.T) {
			r := &tryoutWriteRepository{create: func(entity.Tryout) (entity.Tryout, error) {
				t.Fatal("invalid tryout reached repository")
				return entity.Tryout{}, nil
			}}
			item := base
			item.DurationMinutes = test.duration
			if _, err := NewTryoutEngine(r, nil).CreateTryout(context.Background(), item); !errors.Is(err, ErrInvalidTryoutEngineInput) {
				t.Fatalf("error=%v, want ErrInvalidTryoutEngineInput", err)
			}
		})
	}
}

func TestUpdateTryoutDraftDurationValidationWithoutSubtests(t *testing.T) {
	base := entity.Tryout{ID: 3, Slug: "s", Title: "t", DurationMinutes: 15, Status: "draft"}

	for _, duration := range []int{0, 42} {
		updated, err := func() (entity.Tryout, error) {
			r := &tryoutWriteRepository{
				get: func(int64) (entity.Tryout, error) { return base, nil },
				update: func(id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
					if id != 3 || update.DurationMinutes == nil || *update.DurationMinutes != duration {
						t.Fatalf("unexpected update id=%d update=%+v", id, update)
					}
					result := base
					result.DurationMinutes = duration
					return result, nil
				},
			}
			return NewTryoutEngine(r, nil).UpdateTryout(context.Background(), 3, entity.TryoutUpdate{DurationMinutes: &duration})
		}()
		if err != nil || updated.DurationMinutes != duration {
			t.Fatalf("draft duration %d update failed: updated=%+v err=%v", duration, updated, err)
		}
	}

	for _, invalid := range []int{-1, math.MaxInt32 + 1} {
		duration := invalid
		r := &tryoutWriteRepository{
			get: func(int64) (entity.Tryout, error) { return base, nil },
			update: func(int64, entity.TryoutUpdate) (entity.Tryout, error) {
				t.Fatalf("invalid duration %d reached repository", duration)
				return entity.Tryout{}, nil
			},
		}
		if _, err := NewTryoutEngine(r, nil).UpdateTryout(context.Background(), 3, entity.TryoutUpdate{DurationMinutes: &duration}); !errors.Is(err, ErrInvalidTryoutEngineInput) {
			t.Fatalf("duration %d error=%v, want ErrInvalidTryoutEngineInput", duration, err)
		}
	}
}
