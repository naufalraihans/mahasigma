package usecase

import (
	"context"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/sanitize"
)

func (s *TryoutEngine) ListQuestions(ctx context.Context, filter entity.QuestionFilter, page, perPage int) (entity.QuestionPage, error) {
	limit, offset, err := tryoutEnginePagination(page, perPage)
	if err != nil {
		return entity.QuestionPage{}, err
	}
	if filter.TryoutID <= 0 || filter.Type != "" && !validQuestionType(filter.Type) ||
		filter.Status != "" && filter.Status != "draft" && filter.Status != "ready" {
		return entity.QuestionPage{}, ErrInvalidTryoutEngineInput
	}
	total, err := s.repository.CountQuestions(ctx, filter)
	if err != nil {
		return entity.QuestionPage{}, err
	}
	items, err := s.repository.ListQuestions(ctx, filter, limit, offset)
	if err != nil {
		return entity.QuestionPage{}, err
	}
	return entity.QuestionPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: tryoutEngineTotalPages(total, perPage)}, nil
}

func (s *TryoutEngine) GetQuestion(ctx context.Context, id int64) (entity.Question, error) {
	if id <= 0 {
		return entity.Question{}, repository.ErrTryoutEngineNotFound
	}
	item, err := s.repository.GetQuestion(ctx, id)
	if err != nil {
		return entity.Question{}, err
	}
	return sanitizeQuestion(item), nil
}

func (s *TryoutEngine) CreateQuestion(ctx context.Context, item entity.Question) (entity.Question, error) {
	item = sanitizeQuestion(item)
	if item.Status == "" {
		item.Status = "ready"
	}
	if item.TryoutID <= 0 || !validQuestionForStatus(item) {
		return entity.Question{}, ErrInvalidTryoutEngineInput
	}
	created, err := s.repository.CreateQuestion(ctx, item)
	if err != nil {
		return entity.Question{}, err
	}
	return sanitizeQuestion(created), nil
}

func (s *TryoutEngine) UpdateQuestion(ctx context.Context, id int64, update entity.QuestionUpdate) (entity.Question, error) {
	if id <= 0 || !hasQuestionUpdate(update) {
		return entity.Question{}, ErrInvalidTryoutEngineInput
	}
	update = sanitizeQuestionUpdate(update)
	updated, err := s.repository.UpdateQuestion(ctx, id, update, validQuestionForStatus)
	if err != nil {
		return entity.Question{}, err
	}
	return sanitizeQuestion(updated), nil
}

func sanitizeQuestion(item entity.Question) entity.Question {
	item.Stem = sanitize.QuestionHTML(item.Stem)
	if item.Explanation != nil {
		clean := sanitize.QuestionHTML(*item.Explanation)
		item.Explanation = &clean
	}
	for index := range item.Options {
		item.Options[index].Content = sanitize.QuestionHTML(item.Options[index].Content)
	}
	return item
}

func sanitizeQuestionUpdate(update entity.QuestionUpdate) entity.QuestionUpdate {
	if update.StemSet {
		update.Stem = sanitize.QuestionHTML(update.Stem)
	}
	if update.ExplanationSet && update.Explanation != nil {
		clean := sanitize.QuestionHTML(*update.Explanation)
		update.Explanation = &clean
	}
	if update.OptionsSet {
		for index := range update.Options {
			update.Options[index].Content = sanitize.QuestionHTML(update.Options[index].Content)
		}
	}
	return update
}

func (s *TryoutEngine) DeleteQuestion(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrTryoutEngineNotFound
	}
	return s.repository.DeleteQuestion(ctx, id)
}
