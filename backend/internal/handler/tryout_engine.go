package handler

import (
	"context"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/usecase"
)

type TryoutEngineService interface {
	ListQuestions(context.Context, entity.QuestionFilter, int, int) (entity.QuestionPage, error)
	GetQuestion(context.Context, int64) (entity.Question, error)
	CreateQuestion(context.Context, entity.Question) (entity.Question, error)
	UpdateQuestion(context.Context, int64, entity.QuestionUpdate) (entity.Question, error)
	DeleteQuestion(context.Context, int64) error
	ListTryouts(context.Context, string, int, int) (entity.TryoutPage, error)
	GetTryout(context.Context, int64) (entity.Tryout, error)
	CreateTryout(context.Context, entity.Tryout) (entity.Tryout, error)
	UpdateTryout(context.Context, int64, entity.TryoutUpdate) (entity.Tryout, error)
	DeleteTryout(context.Context, int64) error
	ReplaceTryoutSubtests(context.Context, int64, []entity.TryoutSubtest) (entity.Tryout, error)
	ReorderTryoutQuestions(context.Context, int64, []int64) (entity.Tryout, error)
	ListUserTryouts(context.Context, int64) ([]entity.UserTryoutAccess, error)
	GetUserTryout(context.Context, int64, string) (entity.UserTryoutDetail, error)
	ListUserAttempts(context.Context, int64, entity.AttemptFilter, int, int) (entity.AttemptPage, error)
	StartAttempt(context.Context, int64, string) (entity.TryoutAttempt, bool, error)
	GetAttempt(context.Context, int64, int64) (entity.TryoutAttempt, error)
	SaveAnswer(context.Context, int64, int64, int64, []string) (entity.AnswerSaveResult, error)
	SubmitAttempt(context.Context, int64, int64) (entity.TryoutAttempt, error)
	FinishSubtest(context.Context, int64, int64) (entity.TryoutAttempt, error)
	StartSubtest(context.Context, int64, int64) (entity.TryoutAttempt, error)
}

type TryoutEngineHandler struct{ service TryoutEngineService }

func NewTryoutEngineHandler(service TryoutEngineService) *TryoutEngineHandler {
	return &TryoutEngineHandler{service: service}
}

var _ TryoutEngineService = (*usecase.TryoutEngine)(nil)
