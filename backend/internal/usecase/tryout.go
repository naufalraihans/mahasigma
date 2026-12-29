package usecase

import (
	"context"
	"math"
	"strings"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

const (
	maxTryoutSubtests         = 50
	maxTryoutSubtestNameRunes = 100
)

func (s *TryoutEngine) ListTryouts(ctx context.Context, status string, page, perPage int) (entity.TryoutPage, error) {
	limit, offset, err := tryoutEnginePagination(page, perPage)
	if err != nil {
		return entity.TryoutPage{}, err
	}
	if status != "" && status != "draft" && status != "published" {
		return entity.TryoutPage{}, ErrInvalidTryoutEngineInput
	}
	total, err := s.repository.CountTryouts(ctx, status)
	if err != nil {
		return entity.TryoutPage{}, err
	}
	items, err := s.repository.ListTryouts(ctx, status, limit, offset)
	if err != nil {
		return entity.TryoutPage{}, err
	}
	return entity.TryoutPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: tryoutEngineTotalPages(total, perPage)}, nil
}

func (s *TryoutEngine) GetTryout(ctx context.Context, id int64) (entity.Tryout, error) {
	if id <= 0 {
		return entity.Tryout{}, repository.ErrTryoutEngineNotFound
	}
	return s.repository.GetTryout(ctx, id)
}

func (s *TryoutEngine) CreateTryout(ctx context.Context, item entity.Tryout) (entity.Tryout, error) {
	if !validTryout(item) {
		return entity.Tryout{}, ErrInvalidTryoutEngineInput
	}
	return s.repository.CreateTryout(ctx, item)
}

func (s *TryoutEngine) UpdateTryout(ctx context.Context, id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
	if id <= 0 || !hasTryoutUpdate(update) {
		return entity.Tryout{}, ErrInvalidTryoutEngineInput
	}
	current, err := s.repository.GetTryout(ctx, id)
	if err != nil {
		return entity.Tryout{}, err
	}
	merged := current
	if update.Slug != nil {
		merged.Slug = *update.Slug
	}
	if update.Title != nil {
		merged.Title = *update.Title
	}
	if update.DescriptionSet {
		merged.Description = update.Description
	}
	if update.DurationMinutes != nil && len(current.Subtests) > 0 {
		return entity.Tryout{}, repository.ErrTryoutDurationDerived
	}
	if update.DurationMinutes != nil {
		merged.DurationMinutes = *update.DurationMinutes
	}
	if update.IsFree != nil {
		merged.IsFree = *update.IsFree
	}
	if update.Status != nil {
		merged.Status = *update.Status
	}
	if !validTryout(merged) {
		return entity.Tryout{}, ErrInvalidTryoutEngineInput
	}
	return s.repository.UpdateTryout(ctx, id, update)
}

func (s *TryoutEngine) DeleteTryout(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrTryoutEngineNotFound
	}
	return s.repository.DeleteTryout(ctx, id)
}

func (s *TryoutEngine) ReplaceTryoutSubtests(ctx context.Context, tryoutID int64, subtests []entity.TryoutSubtest) (entity.Tryout, error) {
	if tryoutID <= 0 {
		return entity.Tryout{}, repository.ErrTryoutEngineNotFound
	}
	if len(subtests) > maxTryoutSubtests {
		return entity.Tryout{}, ErrInvalidTryoutEngineInput
	}
	normalized := make([]entity.TryoutSubtest, 0, len(subtests))
	seen := make(map[string]struct{}, len(subtests))
	total := 0
	for index, item := range subtests {
		name := strings.TrimSpace(item.Name)
		if name == "" || len([]rune(name)) > maxTryoutSubtestNameRunes ||
			item.DurationMinutes < 1 || int64(item.DurationMinutes) > math.MaxInt32 {
			return entity.Tryout{}, ErrInvalidTryoutEngineInput
		}
		if _, duplicate := seen[name]; duplicate {
			return entity.Tryout{}, ErrInvalidTryoutEngineInput
		}
		seen[name] = struct{}{}
		if int64(total) > math.MaxInt32-int64(item.DurationMinutes) {
			return entity.Tryout{}, ErrInvalidTryoutEngineInput
		}
		total += item.DurationMinutes
		normalized = append(normalized, entity.TryoutSubtest{
			Name: name, DurationMinutes: item.DurationMinutes, OrderIndex: index,
		})
	}
	return s.repository.ReplaceTryoutSubtests(ctx, tryoutID, normalized)
}

func (s *TryoutEngine) ReorderTryoutQuestions(ctx context.Context, tryoutID int64, questionIDs []int64) (entity.Tryout, error) {
	if tryoutID <= 0 {
		return entity.Tryout{}, repository.ErrTryoutEngineNotFound
	}
	seen := make(map[int64]struct{}, len(questionIDs))
	for _, id := range questionIDs {
		if id <= 0 {
			return entity.Tryout{}, ErrInvalidTryoutEngineInput
		}
		if _, exists := seen[id]; exists {
			return entity.Tryout{}, ErrInvalidTryoutEngineInput
		}
		seen[id] = struct{}{}
	}
	return s.repository.ReorderTryoutQuestions(ctx, tryoutID, questionIDs)
}

func (s *TryoutEngine) ListUserTryouts(ctx context.Context, userID int64) ([]entity.UserTryoutAccess, error) {
	if err := s.expireUserAttempts(ctx, userID); err != nil {
		return nil, err
	}
	items, err := s.repository.ListUserTryouts(ctx, userID)
	if err != nil {
		return nil, err
	}
	for index := range items {
		if items[index].LastAttempt != nil && items[index].LastAttempt.Status == "in_progress" {
			attempt, err := s.repository.GetAttempt(ctx, userID, items[index].LastAttempt.ID, s.scoreAttempt)
			if err != nil {
				return nil, err
			}
			items[index].LastAttempt = &attempt
		}
	}
	return items, nil
}

func (s *TryoutEngine) GetUserTryout(ctx context.Context, userID int64, slug string) (entity.UserTryoutDetail, error) {
	if err := s.expireUserAttempts(ctx, userID); err != nil {
		return entity.UserTryoutDetail{}, err
	}
	item, err := s.repository.GetUserTryout(ctx, userID, slug)
	if err != nil {
		return entity.UserTryoutDetail{}, err
	}
	for index := range item.Attempts {
		if item.Attempts[index].Status == "in_progress" {
			attempt, err := s.repository.GetAttempt(ctx, userID, item.Attempts[index].ID, s.scoreAttempt)
			if err != nil {
				return entity.UserTryoutDetail{}, err
			}
			item.Attempts[index] = attempt
			if attempt.Status == "in_progress" {
				id := attempt.ID
				item.ActiveAttemptID = &id
			} else {
				item.ActiveAttemptID = nil
			}
		}
	}
	return item, nil
}
