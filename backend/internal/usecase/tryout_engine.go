package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

var (
	ErrInvalidTryoutEnginePage  = errors.New("invalid tryout engine pagination")
	ErrInvalidTryoutEngineInput = errors.New("invalid tryout engine input")
)

type TryoutEngineRepository interface {
	CountQuestions(context.Context, entity.QuestionFilter) (int, error)
	ListQuestions(context.Context, entity.QuestionFilter, int64, int64) ([]entity.Question, error)
	GetQuestion(context.Context, int64) (entity.Question, error)
	CreateQuestion(context.Context, entity.Question) (entity.Question, error)
	UpdateQuestion(context.Context, int64, entity.QuestionUpdate, func(entity.Question) bool) (entity.Question, error)
	DeleteQuestion(context.Context, int64) error
	CountTryouts(context.Context, string) (int, error)
	ListTryouts(context.Context, string, int64, int64) ([]entity.Tryout, error)
	GetTryout(context.Context, int64) (entity.Tryout, error)
	CreateTryout(context.Context, entity.Tryout) (entity.Tryout, error)
	UpdateTryout(context.Context, int64, entity.TryoutUpdate) (entity.Tryout, error)
	DeleteTryout(context.Context, int64) error
	ReplaceTryoutSubtests(context.Context, int64, []entity.TryoutSubtest) (entity.Tryout, error)
	ReorderTryoutQuestions(context.Context, int64, []int64) (entity.Tryout, error)
	ListUserTryouts(context.Context, int64) ([]entity.UserTryoutAccess, error)
	GetUserTryout(context.Context, int64, string) (entity.UserTryoutDetail, error)
	CountUserAttempts(context.Context, int64, entity.AttemptFilter) (int, error)
	ListUserAttempts(context.Context, int64, entity.AttemptFilter, int64, int64) ([]entity.TryoutAttempt, error)
	StartAttempt(context.Context, int64, string, map[string]float64, repository.AttemptScorer) (entity.TryoutAttempt, bool, error)
	GetAttempt(context.Context, int64, int64, repository.AttemptScorer) (entity.TryoutAttempt, error)
	SaveAnswer(context.Context, int64, int64, int64, []string, repository.AttemptAnswerValidator, repository.AttemptScorer) (entity.AnswerSaveResult, error)
	SubmitAttempt(context.Context, int64, int64, repository.AttemptScorer) (entity.TryoutAttempt, error)
	FinishSubtest(context.Context, int64, int64, repository.AttemptScorer) (entity.TryoutAttempt, error)
	StartSubtest(context.Context, int64, int64, repository.AttemptScorer) (entity.TryoutAttempt, error)
}

type TryoutEngine struct {
	repository TryoutEngineRepository
	weights    map[string]float64
}

func NewTryoutEngine(repository TryoutEngineRepository, weights map[string]float64) *TryoutEngine {
	copyWeights := make(map[string]float64, len(weights))
	for subtest, weight := range weights {
		copyWeights[subtest] = weight
	}
	return &TryoutEngine{repository: repository, weights: copyWeights}
}

func validQuestion(item entity.Question) bool {
	if strings.TrimSpace(item.Subtest) == "" || strings.TrimSpace(item.Stem) == "" || !validQuestionType(item.Type) {
		return false
	}
	switch item.Type {
	case "single_choice", "multi_choice":
		if item.ShortAnswer != nil || len(item.Options) < 2 {
			return false
		}
		labels, correct, orders := map[string]bool{}, 0, map[int]bool{}
		for _, option := range item.Options {
			label := strings.TrimSpace(option.Label)
			if label == "" || strings.TrimSpace(option.Content) == "" || option.OrderIndex < 0 || labels[label] || orders[option.OrderIndex] {
				return false
			}
			labels[label], orders[option.OrderIndex] = true, true
			if option.IsCorrect {
				correct++
			}
		}
		return correct > 0 && (item.Type != "single_choice" || correct == 1)
	case "true_false":
		return len(item.Options) == 0 && item.ShortAnswer != nil && (*item.ShortAnswer == "true" || *item.ShortAnswer == "false")
	case "short_text":
		return len(item.Options) == 0 && item.ShortAnswer != nil && len(*item.ShortAnswer) <= 200 && normalizeShortText(*item.ShortAnswer) != ""
	default:
		return false
	}
}

func validQuestionForStatus(item entity.Question) bool {
	if item.Status == "" {
		item.Status = "ready"
	}
	if item.Status == "ready" {
		return validQuestion(item)
	}
	if item.Status != "draft" || strings.TrimSpace(item.Subtest) == "" || strings.TrimSpace(item.Stem) == "" ||
		!validQuestionType(item.Type) {
		return false
	}
	switch item.Type {
	case "single_choice", "multi_choice":
		if item.ShortAnswer != nil {
			return false
		}
	case "true_false":
		if len(item.Options) != 0 || item.ShortAnswer != nil && *item.ShortAnswer != "true" && *item.ShortAnswer != "false" {
			return false
		}
	case "short_text":
		if len(item.Options) != 0 || item.ShortAnswer != nil && (len(*item.ShortAnswer) > 200 || normalizeShortText(*item.ShortAnswer) == "") {
			return false
		}
	default:
		return false
	}
	if item.Type == "single_choice" || item.Type == "multi_choice" {
		labels, orders := map[string]bool{}, map[int]bool{}
		correct := 0
		for _, option := range item.Options {
			label := strings.TrimSpace(option.Label)
			if label == "" || strings.TrimSpace(option.Content) == "" || option.OrderIndex < 0 || labels[label] || orders[option.OrderIndex] {
				return false
			}
			labels[label], orders[option.OrderIndex] = true, true
			if option.IsCorrect {
				correct++
			}
		}
		if item.Type == "single_choice" && correct > 1 {
			return false
		}
	}
	return true
}

func validTryout(item entity.Tryout) bool {
	return strings.TrimSpace(item.Slug) != "" && strings.TrimSpace(item.Title) != "" &&
		item.DurationMinutes >= 0 && int64(item.DurationMinutes) <= math.MaxInt32 &&
		(item.Status == "draft" || item.Status == "published")
}

func validQuestionType(value string) bool {
	return value == "single_choice" || value == "multi_choice" || value == "true_false" || value == "short_text"
}

func validAttemptStatus(value string) bool {
	return value == "in_progress" || value == "submitted" || value == "expired"
}

func hasQuestionUpdate(update entity.QuestionUpdate) bool {
	return update.SubtestSet || update.TypeSet || update.StatusSet || update.StemSet || update.ExplanationSet ||
		update.ShortAnswerSet || update.OptionsSet
}

func hasTryoutUpdate(update entity.TryoutUpdate) bool {
	return update.Slug != nil || update.Title != nil || update.DescriptionSet || update.DurationMinutes != nil || update.IsFree != nil || update.Status != nil
}

func tryoutEnginePagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidTryoutEnginePage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func tryoutEngineTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

var _ TryoutEngineRepository = (*repository.TryoutEngine)(nil)
