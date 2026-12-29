package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/sanitize"

	"github.com/jackc/pgx/v5"
)

func (r *TryoutEngine) CountQuestions(ctx context.Context, filter entity.QuestionFilter) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM questions
		WHERE tryout_id = $1
		  AND ($2 = '' OR subtest = $2)
		  AND ($3 = '' OR type = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR stem ILIKE '%' || $5 || '%' OR COALESCE(explanation, '') ILIKE '%' || $5 || '%')`,
		filter.TryoutID, filter.Subtest, filter.Type, filter.Status, filter.Query).Scan(&total)
	return total, err
}

func (r *TryoutEngine) ListQuestions(ctx context.Context, filter entity.QuestionFilter, limit, offset int64) ([]entity.Question, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, tryout_id, order_index, subtest, type, status, created_at
		FROM questions
		WHERE tryout_id = $1
		  AND ($2 = '' OR subtest = $2)
		  AND ($3 = '' OR type = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR stem ILIKE '%' || $5 || '%' OR COALESCE(explanation, '') ILIKE '%' || $5 || '%')
		ORDER BY order_index ASC, id ASC
		LIMIT $6 OFFSET $7`, filter.TryoutID, filter.Subtest, filter.Type, filter.Status, filter.Query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Question, 0)
	for rows.Next() {
		var item entity.Question
		if err := rows.Scan(&item.ID, &item.TryoutID, &item.OrderIndex, &item.Subtest, &item.Type, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *TryoutEngine) GetQuestion(ctx context.Context, id int64) (entity.Question, error) {
	return loadQuestion(ctx, r.pool, id)
}

func (r *TryoutEngine) CreateQuestion(ctx context.Context, item entity.Question) (entity.Question, error) {
	item = sanitizeQuestionHTMLFields(item)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Question{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Locking the owner tryout serializes order allocation with reorders and
	// other creates, and keeps published/draft ownership rules race-free.
	var tryoutStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM tryouts WHERE id = $1 FOR UPDATE`, item.TryoutID).Scan(&tryoutStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Question{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Question{}, err
	}
	if tryoutStatus == "published" && item.Status == "draft" {
		return entity.Question{}, ErrTryoutEngineConflict
	}
	if ok, err := tryoutSubtestConfigured(ctx, tx, item.TryoutID, item.Subtest); err != nil {
		return entity.Question{}, err
	} else if !ok {
		return entity.Question{}, ErrTryoutSubtestMismatch
	}

	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(order_index) + 1, 0) FROM questions WHERE tryout_id = $1`, item.TryoutID).
		Scan(&item.OrderIndex); err != nil {
		return entity.Question{}, err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO questions (tryout_id, order_index, subtest, type, status, stem, explanation, short_answer, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`, item.TryoutID, item.OrderIndex, item.Subtest, item.Type, item.Status, item.Stem,
		item.Explanation, item.ShortAnswer, item.CreatedBy).Scan(&item.ID); err != nil {
		return entity.Question{}, classifyTryoutEngineWriteError(err)
	}
	if err := replaceQuestionOptions(ctx, tx, item.ID, item.Options); err != nil {
		return entity.Question{}, classifyTryoutEngineWriteError(err)
	}
	created, err := loadQuestion(ctx, tx, item.ID)
	if err != nil {
		return entity.Question{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Question{}, classifyTryoutEngineWriteError(err)
	}
	return created, nil
}

func (r *TryoutEngine) UpdateQuestion(ctx context.Context, id int64, update entity.QuestionUpdate, validate func(entity.Question) bool) (entity.Question, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Question{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Take the owner tryout lock before the question lock so updates serialize
	// with publish transitions and reorders without a lock-order inversion.
	var ownerTryoutID int64
	err = tx.QueryRow(ctx, `SELECT tryout_id FROM questions WHERE id = $1`, id).Scan(&ownerTryoutID)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Question{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Question{}, err
	}
	var tryoutStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM tryouts WHERE id = $1 FOR UPDATE`, ownerTryoutID).Scan(&tryoutStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Question{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Question{}, err
	}

	current, err := loadQuestionForUpdate(ctx, tx, id)
	if err != nil {
		return entity.Question{}, err
	}
	merged := current
	if update.SubtestSet {
		merged.Subtest = update.Subtest
	}
	if update.TypeSet {
		merged.Type = update.Type
	}
	if update.StatusSet {
		merged.Status = update.Status
	}
	if update.StemSet {
		merged.Stem = update.Stem
	}
	if update.ExplanationSet {
		merged.Explanation = update.Explanation
	}
	if update.ShortAnswerSet {
		merged.ShortAnswer = update.ShortAnswer
	}
	if update.OptionsSet {
		merged.Options = update.Options
	}
	merged = sanitizeQuestionHTMLFields(merged)
	if validate != nil && !validate(merged) {
		return entity.Question{}, ErrTryoutEngineInvalid
	}
	if ok, err := tryoutSubtestConfigured(ctx, tx, ownerTryoutID, merged.Subtest); err != nil {
		return entity.Question{}, err
	} else if !ok {
		return entity.Question{}, ErrTryoutSubtestMismatch
	}
	if merged.Status == "draft" && tryoutStatus == "published" {
		return entity.Question{}, ErrTryoutEngineConflict
	}
	if tryoutStatus == "published" && merged.Subtest != current.Subtest {
		var remainingInOld int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM questions
			WHERE tryout_id = $1 AND subtest = $2 AND id <> $3`,
			ownerTryoutID, current.Subtest, id).Scan(&remainingInOld); err != nil {
			return entity.Question{}, err
		}
		if remainingInOld == 0 {
			return entity.Question{}, ErrTryoutSubtestEmpty
		}
	}
	result, err := tx.Exec(ctx, `
		UPDATE questions
		SET subtest = $2, type = $3, status = $4, stem = $5, explanation = $6,
		    short_answer = $7, updated_at = now()
		WHERE id = $1`, id, merged.Subtest, merged.Type, merged.Status, merged.Stem, merged.Explanation, merged.ShortAnswer)
	if err != nil {
		return entity.Question{}, classifyTryoutEngineWriteError(err)
	}
	if result.RowsAffected() == 0 {
		return entity.Question{}, ErrTryoutEngineNotFound
	}
	if !questionOptionsEqual(current.Options, merged.Options) {
		if err := replaceQuestionOptions(ctx, tx, id, merged.Options); err != nil {
			return entity.Question{}, classifyTryoutEngineWriteError(err)
		}
	}
	updated, err := loadQuestion(ctx, tx, id)
	if err != nil {
		return entity.Question{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Question{}, classifyTryoutEngineWriteError(err)
	}
	return updated, nil
}

func sanitizeQuestionHTMLFields(item entity.Question) entity.Question {
	item.Stem = sanitize.QuestionHTML(item.Stem)
	if item.Explanation != nil {
		clean := sanitize.QuestionHTML(*item.Explanation)
		item.Explanation = &clean
	}
	item.Options = append([]entity.QuestionOption(nil), item.Options...)
	for index := range item.Options {
		item.Options[index].Content = sanitize.QuestionHTML(item.Options[index].Content)
	}
	return item
}

func questionOptionsEqual(current, next []entity.QuestionOption) bool {
	if len(current) != len(next) {
		return false
	}
	for index := range current {
		if current[index].Label != next[index].Label ||
			current[index].Content != next[index].Content ||
			current[index].IsCorrect != next[index].IsCorrect ||
			current[index].OrderIndex != next[index].OrderIndex {
			return false
		}
	}
	return true
}

func (r *TryoutEngine) DeleteQuestion(ctx context.Context, id int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ownerTryoutID int64
	var currentSubtest string
	err = tx.QueryRow(ctx, `SELECT tryout_id, subtest FROM questions WHERE id = $1`, id).Scan(&ownerTryoutID, &currentSubtest)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTryoutEngineNotFound
	}
	if err != nil {
		return err
	}
	var tryoutStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM tryouts WHERE id = $1 FOR UPDATE`, ownerTryoutID).Scan(&tryoutStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTryoutEngineNotFound
	}
	if err != nil {
		return err
	}
	var lockedID int64
	err = tx.QueryRow(ctx, `SELECT id FROM questions WHERE id = $1 FOR UPDATE`, id).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTryoutEngineNotFound
	}
	if err != nil {
		return err
	}
	if tryoutStatus == "published" {
		var remaining, ready int
		if err := tx.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE status = 'ready')
			FROM questions WHERE tryout_id = $1 AND id <> $2`, ownerTryoutID, id).
			Scan(&remaining, &ready); err != nil {
			return err
		}
		if remaining == 0 {
			return ErrTryoutNoQuestions
		}
		if ready != remaining {
			return ErrTryoutIncompleteQuestions
		}
		var remainingInSubtest int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM questions
			WHERE tryout_id = $1 AND subtest = $2 AND id <> $3`,
			ownerTryoutID, currentSubtest, id).Scan(&remainingInSubtest); err != nil {
			return err
		}
		if remainingInSubtest == 0 {
			return ErrTryoutSubtestEmpty
		}
	}
	result, err := tx.Exec(ctx, `DELETE FROM questions WHERE id = $1`, id)
	if err != nil {
		return classifyTryoutEngineWriteError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrTryoutEngineNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return classifyTryoutEngineWriteError(err)
	}
	return nil
}

func tryoutSubtestConfigured(ctx context.Context, tx pgx.Tx, tryoutID int64, name string) (bool, error) {
	var configured bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM tryout_subtests WHERE tryout_id = $1 AND name = $2)`,
		tryoutID, name).Scan(&configured)
	return configured, err
}

func loadQuestion(ctx context.Context, queryer tryoutEngineQueryer, id int64) (entity.Question, error) {
	return loadQuestionRow(ctx, queryer, id, "")
}

func loadQuestionForUpdate(ctx context.Context, tx pgx.Tx, id int64) (entity.Question, error) {
	return loadQuestionRow(ctx, tx, id, " FOR UPDATE")
}

func loadQuestionRow(ctx context.Context, queryer tryoutEngineQueryer, id int64, lockClause string) (entity.Question, error) {
	var item entity.Question
	err := queryer.QueryRow(ctx, `
		SELECT id, tryout_id, order_index, subtest, type, status, stem, explanation, short_answer, created_by, created_at, updated_at
		FROM questions WHERE id = $1`+lockClause, id).Scan(
		&item.ID, &item.TryoutID, &item.OrderIndex, &item.Subtest, &item.Type, &item.Status, &item.Stem, &item.Explanation, &item.ShortAnswer,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Question{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Question{}, err
	}
	rows, err := queryer.Query(ctx, `
		SELECT id, label, content, is_correct, order_index
		FROM question_options WHERE question_id = $1
		ORDER BY order_index ASC, id ASC`, id)
	if err != nil {
		return entity.Question{}, err
	}
	defer rows.Close()
	item.Options = make([]entity.QuestionOption, 0)
	for rows.Next() {
		var option entity.QuestionOption
		if err := rows.Scan(&option.ID, &option.Label, &option.Content, &option.IsCorrect, &option.OrderIndex); err != nil {
			return entity.Question{}, err
		}
		item.Options = append(item.Options, option)
	}
	return item, rows.Err()
}

func replaceQuestionOptions(ctx context.Context, tx pgx.Tx, questionID int64, options []entity.QuestionOption) error {
	if _, err := tx.Exec(ctx, `DELETE FROM question_options WHERE question_id = $1`, questionID); err != nil {
		return err
	}
	for _, option := range options {
		if _, err := tx.Exec(ctx, `
			INSERT INTO question_options (question_id, label, content, is_correct, order_index)
			VALUES ($1, $2, $3, $4, $5)`, questionID, option.Label, option.Content, option.IsCorrect, option.OrderIndex); err != nil {
			return err
		}
	}
	return nil
}

var _ interface {
	CountQuestions(context.Context, entity.QuestionFilter) (int, error)
	ListQuestions(context.Context, entity.QuestionFilter, int64, int64) ([]entity.Question, error)
	GetQuestion(context.Context, int64) (entity.Question, error)
	CreateQuestion(context.Context, entity.Question) (entity.Question, error)
	UpdateQuestion(context.Context, int64, entity.QuestionUpdate, func(entity.Question) bool) (entity.Question, error)
	DeleteQuestion(context.Context, int64) error
} = (*TryoutEngine)(nil)
