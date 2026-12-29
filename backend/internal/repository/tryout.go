package repository

import (
	"context"
	"errors"
	"math"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
)

func (r *TryoutEngine) CountTryouts(ctx context.Context, status string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM tryouts WHERE ($1 = '' OR status = $1)`, status).Scan(&total)
	return total, err
}

func (r *TryoutEngine) ListTryouts(ctx context.Context, status string, limit, offset int64) ([]entity.Tryout, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Tryout, 0)
	for rows.Next() {
		item, err := scanTryout(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *TryoutEngine) GetTryout(ctx context.Context, id int64) (entity.Tryout, error) {
	item, err := scanTryout(r.pool.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Tryout{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Questions, err = r.listTryoutQuestions(ctx, item.ID)
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Subtests, err = r.listTryoutSubtests(ctx, item.ID)
	return item, err
}

func (r *TryoutEngine) CreateTryout(ctx context.Context, item entity.Tryout) (entity.Tryout, error) {
	if item.Status == "published" {
		return entity.Tryout{}, ErrTryoutNoSubtests
	}
	created, err := scanTryout(r.pool.QueryRow(ctx, `
		INSERT INTO tryouts (slug, title, description, duration_minutes, is_free, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at`,
		item.Slug, item.Title, item.Description, item.DurationMinutes, item.IsFree, item.Status))
	return created, classifyTryoutEngineWriteError(err)
}

func (r *TryoutEngine) UpdateTryout(ctx context.Context, id int64, update entity.TryoutUpdate) (entity.Tryout, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Tryout{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, err := scanTryout(tx.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Tryout{}, ErrTryoutEngineNotFound
	}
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
	if update.DurationMinutes != nil {
		var subtestCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tryout_subtests WHERE tryout_id = $1`, id).Scan(&subtestCount); err != nil {
			return entity.Tryout{}, err
		}
		if subtestCount > 0 {
			return entity.Tryout{}, ErrTryoutDurationDerived
		}
		merged.DurationMinutes = *update.DurationMinutes
	}
	if update.IsFree != nil {
		merged.IsFree = *update.IsFree
	}
	if update.Status != nil {
		merged.Status = *update.Status
	}
	if merged.Status == "published" {
		total, err := validateTryoutPublishState(ctx, tx, id)
		if err != nil {
			return entity.Tryout{}, err
		}
		merged.DurationMinutes = total
	}
	updated, err := scanTryout(tx.QueryRow(ctx, `
		UPDATE tryouts SET slug = $2, title = $3, description = $4,
		       duration_minutes = $5, is_free = $6, status = $7, updated_at = now()
		WHERE id = $1
		RETURNING id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at`,
		id, merged.Slug, merged.Title, merged.Description, merged.DurationMinutes, merged.IsFree, merged.Status))
	if err != nil {
		return entity.Tryout{}, classifyTryoutEngineWriteError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Tryout{}, classifyTryoutEngineWriteError(err)
	}
	return updated, nil
}

// validateTryoutPublishState enforces the publish gate under the caller's
// tryout row lock: at least one configured subtest, at least one ready
// question, every question ready, every question mapped to a configured
// subtest name, and every configured subtest containing at least one question.
// It returns the total duration of the configured subtests so callers can
// synchronize tryouts.duration_minutes when publishing.
func validateTryoutPublishState(ctx context.Context, tx pgx.Tx, tryoutID int64) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT name, duration_minutes FROM tryout_subtests
		WHERE tryout_id = $1 ORDER BY order_index ASC, id ASC FOR SHARE`, tryoutID)
	if err != nil {
		return 0, err
	}
	subtests := make([]string, 0)
	configured := make(map[string]bool)
	totalDuration := int64(0)
	for rows.Next() {
		var name string
		var duration int
		if err := rows.Scan(&name, &duration); err != nil {
			rows.Close()
			return 0, err
		}
		totalDuration += int64(duration)
		subtests = append(subtests, name)
		configured[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(subtests) == 0 {
		return 0, ErrTryoutNoSubtests
	}
	if totalDuration < 1 || totalDuration > math.MaxInt32 {
		return 0, ErrTryoutEngineInvalid
	}

	rows, err = tx.Query(ctx, `
		SELECT id, subtest, status
		FROM questions
		WHERE tryout_id = $1 ORDER BY order_index ASC, id ASC FOR SHARE`, tryoutID)
	if err != nil {
		return 0, err
	}
	count := 0
	counts := make(map[string]int, len(subtests))
	for rows.Next() {
		var questionID int64
		var subtest, status string
		if err := rows.Scan(&questionID, &subtest, &status); err != nil {
			rows.Close()
			return 0, err
		}
		count++
		if status != "ready" {
			rows.Close()
			return 0, ErrTryoutIncompleteQuestions
		}
		if !configured[subtest] {
			rows.Close()
			return 0, ErrTryoutSubtestMismatch
		}
		counts[subtest]++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if count == 0 {
		return 0, ErrTryoutNoQuestions
	}
	for _, subtest := range subtests {
		if counts[subtest] == 0 {
			return 0, ErrTryoutSubtestEmpty
		}
	}
	return int(totalDuration), nil
}

// ReplaceTryoutSubtests atomically replaces the ordered subtest list of a
// draft tryout under the tryout row lock and synchronizes duration_minutes to
// the subtests' sum. An empty list clears the configuration and preserves the
// draft's current duration_minutes.
func (r *TryoutEngine) ReplaceTryoutSubtests(ctx context.Context, tryoutID int64, subtests []entity.TryoutSubtest) (entity.Tryout, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Tryout{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM tryouts WHERE id = $1 FOR UPDATE`, tryoutID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Tryout{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Tryout{}, err
	}
	if status == "published" {
		return entity.Tryout{}, ErrTryoutSubtestLocked
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tryout_subtests WHERE tryout_id = $1`, tryoutID); err != nil {
		return entity.Tryout{}, classifyTryoutEngineWriteError(err)
	}
	total := 0
	for index, subtest := range subtests {
		total += subtest.DurationMinutes
		if _, err := tx.Exec(ctx, `
			INSERT INTO tryout_subtests (tryout_id, name, duration_minutes, order_index)
			VALUES ($1, $2, $3, $4)`, tryoutID, subtest.Name, subtest.DurationMinutes, index); err != nil {
			return entity.Tryout{}, classifyTryoutEngineWriteError(err)
		}
	}
	if len(subtests) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE tryouts SET duration_minutes = $2, updated_at = now() WHERE id = $1`, tryoutID, total); err != nil {
			return entity.Tryout{}, classifyTryoutEngineWriteError(err)
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE tryouts SET updated_at = now() WHERE id = $1`, tryoutID); err != nil {
			return entity.Tryout{}, classifyTryoutEngineWriteError(err)
		}
	}
	item, err := scanTryout(tx.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE id = $1`, tryoutID))
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Questions, err = listTryoutQuestions(ctx, tx, tryoutID)
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Subtests, err = listTryoutSubtestsQueryer(ctx, tx, tryoutID)
	if err != nil {
		return entity.Tryout{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Tryout{}, classifyTryoutEngineWriteError(err)
	}
	return item, nil
}

func (r *TryoutEngine) DeleteTryout(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM tryouts WHERE id = $1`, id)
	if err != nil {
		return classifyTryoutEngineWriteError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrTryoutEngineNotFound
	}
	return nil
}

func (r *TryoutEngine) ReorderTryoutQuestions(ctx context.Context, tryoutID int64, questionIDs []int64) (entity.Tryout, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Tryout{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM tryouts WHERE id = $1 FOR UPDATE`, tryoutID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Tryout{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.Tryout{}, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, status FROM questions
		WHERE tryout_id = $1 ORDER BY order_index ASC, id ASC FOR UPDATE`, tryoutID)
	if err != nil {
		return entity.Tryout{}, err
	}
	owned := make(map[int64]string)
	for rows.Next() {
		var questionID int64
		var questionStatus string
		if err := rows.Scan(&questionID, &questionStatus); err != nil {
			rows.Close()
			return entity.Tryout{}, err
		}
		owned[questionID] = questionStatus
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return entity.Tryout{}, err
	}
	rows.Close()
	if status == "published" {
		if len(owned) == 0 {
			return entity.Tryout{}, ErrTryoutNoQuestions
		}
		for _, questionStatus := range owned {
			if questionStatus != "ready" {
				return entity.Tryout{}, ErrTryoutIncompleteQuestions
			}
		}
	}
	if len(questionIDs) != len(owned) {
		return entity.Tryout{}, ErrTryoutEngineInvalid
	}
	seen := make(map[int64]struct{}, len(questionIDs))
	for _, questionID := range questionIDs {
		if _, exists := owned[questionID]; !exists {
			return entity.Tryout{}, ErrTryoutEngineInvalid
		}
		if _, duplicate := seen[questionID]; duplicate {
			return entity.Tryout{}, ErrTryoutEngineInvalid
		}
		seen[questionID] = struct{}{}
	}
	for index, questionID := range questionIDs {
		result, err := tx.Exec(ctx, `
			UPDATE questions SET order_index = $3
			WHERE id = $1 AND tryout_id = $2`, questionID, tryoutID, index)
		if err != nil {
			return entity.Tryout{}, classifyTryoutEngineWriteError(err)
		}
		if result.RowsAffected() != 1 {
			return entity.Tryout{}, ErrTryoutEngineInvalid
		}
	}
	item, err := scanTryout(tx.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE id = $1`, tryoutID))
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Questions, err = listTryoutQuestions(ctx, tx, tryoutID)
	if err != nil {
		return entity.Tryout{}, err
	}
	item.Subtests, err = listTryoutSubtestsQueryer(ctx, tx, tryoutID)
	if err != nil {
		return entity.Tryout{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Tryout{}, classifyTryoutEngineWriteError(err)
	}
	return item, nil
}

func (r *TryoutEngine) listTryoutQuestions(ctx context.Context, tryoutID int64) ([]entity.TryoutQuestion, error) {
	return listTryoutQuestions(ctx, r.pool, tryoutID)
}

func (r *TryoutEngine) listTryoutSubtests(ctx context.Context, tryoutID int64) ([]entity.TryoutSubtest, error) {
	return listTryoutSubtestsQueryer(ctx, r.pool, tryoutID)
}

func listTryoutSubtestsQueryer(ctx context.Context, queryer tryoutEngineQueryer, tryoutID int64) ([]entity.TryoutSubtest, error) {
	rows, err := queryer.Query(ctx, `
		SELECT ts.id, ts.name, ts.duration_minutes, ts.order_index,
		       (SELECT count(*) FROM questions q
		        WHERE q.tryout_id = ts.tryout_id AND q.subtest = ts.name)::integer
		FROM tryout_subtests ts
		WHERE ts.tryout_id = $1
		ORDER BY ts.order_index ASC, ts.id ASC`, tryoutID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.TryoutSubtest, 0)
	for rows.Next() {
		var item entity.TryoutSubtest
		if err := rows.Scan(&item.ID, &item.Name, &item.DurationMinutes, &item.OrderIndex, &item.QuestionCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func listTryoutQuestions(ctx context.Context, queryer tryoutEngineQueryer, tryoutID int64) ([]entity.TryoutQuestion, error) {
	rows, err := queryer.Query(ctx, `
		SELECT id, subtest, type, status, order_index
		FROM questions
		WHERE tryout_id = $1 ORDER BY order_index ASC, id ASC`, tryoutID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.TryoutQuestion, 0)
	for rows.Next() {
		var item entity.TryoutQuestion
		if err := rows.Scan(&item.ID, &item.Subtest, &item.Type, &item.Status, &item.OrderIndex); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanTryout(row tryoutEngineRowScanner) (entity.Tryout, error) {
	var item entity.Tryout
	err := row.Scan(&item.ID, &item.Slug, &item.Title, &item.Description, &item.DurationMinutes,
		&item.IsFree, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

var _ interface {
	CountTryouts(context.Context, string) (int, error)
	ListTryouts(context.Context, string, int64, int64) ([]entity.Tryout, error)
	GetTryout(context.Context, int64) (entity.Tryout, error)
	CreateTryout(context.Context, entity.Tryout) (entity.Tryout, error)
	UpdateTryout(context.Context, int64, entity.TryoutUpdate) (entity.Tryout, error)
	DeleteTryout(context.Context, int64) error
	ReplaceTryoutSubtests(context.Context, int64, []entity.TryoutSubtest) (entity.Tryout, error)
	ReorderTryoutQuestions(context.Context, int64, []int64) (entity.Tryout, error)
} = (*TryoutEngine)(nil)
