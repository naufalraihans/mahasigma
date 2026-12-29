package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrTryoutEngineNotFound       = errors.New("tryout engine resource not found")
	ErrTryoutEngineConflict       = errors.New("tryout engine resource conflicts with existing data")
	ErrTryoutEngineInvalid        = errors.New("tryout engine resource data is invalid")
	ErrTryoutEngineNoAccess       = errors.New("tryout access is required")
	ErrAttemptExpired             = errors.New("attempt expired while saving")
	ErrAttemptFinal               = errors.New("attempt is already final")
	ErrAttemptIncomplete          = errors.New("attempt is not complete")
	ErrTryoutNoQuestions          = errors.New("published tryout must contain questions")
	ErrTryoutIncompleteQuestions  = errors.New("tryout contains incomplete questions")
	ErrTryoutNoSubtests           = errors.New("tryout must define subtests")
	ErrTryoutSubtestEmpty         = errors.New("tryout subtest must contain at least one question")
	ErrTryoutSubtestMismatch      = errors.New("question subtest is not configured on the tryout")
	ErrTryoutSubtestLocked        = errors.New("tryout subtests cannot be edited while published")
	ErrTryoutDurationDerived      = errors.New("tryout duration is derived from configured subtests")
	ErrSubtestExpired             = errors.New("active subtest expired")
	ErrNoActiveSubtest            = errors.New("attempt has no active subtest")
	ErrSubtestNotSupported        = errors.New("attempt does not use subtest timing")
	ErrQuestionNotInActiveSubtest = errors.New("question is not part of the active subtest")
)

type TryoutEngine struct {
	pool *pgxpool.Pool
}

func NewTryoutEngine(pool *pgxpool.Pool) *TryoutEngine { return &TryoutEngine{pool: pool} }

type tryoutEngineRowScanner interface{ Scan(...any) error }

type tryoutEngineQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func classifyTryoutEngineWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrTryoutEngineConflict
		case "23503", "23001":
			return ErrTryoutEngineConflict
		case "23514", "22P02":
			return ErrTryoutEngineInvalid
		}
	}
	return err
}

var _ tryoutEngineRowScanner = pgx.Row(nil)
