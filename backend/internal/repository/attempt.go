package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/sanitize"

	"github.com/jackc/pgx/v5"
)

type AttemptScorer func([]entity.QuestionSnapshot, []entity.AttemptAnswer) entity.AttemptScore
type AttemptAnswerValidator func([]string, entity.QuestionSnapshot) error

type attemptReconcile struct {
	Subtests      []entity.AttemptSubtest
	ActiveExpired bool
	Finalized     bool
}

// ExpireUserAttempts performs the lazy expiry needed before list endpoints
// apply status filters. It uses the same reconciliation and finalization
// transaction as the interactive attempt endpoints: legacy attempts expire via
// tryout_attempts.expires_at, while subtest-mode attempts expire only their
// active subtest and finalize when no pending subtests remain.
func (r *TryoutEngine) ExpireUserAttempts(ctx context.Context, userID int64, scorer AttemptScorer) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM tryout_attempts
		WHERE user_id = $1 AND status = 'in_progress'
		ORDER BY id
		FOR UPDATE`, userID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		attempt, err := loadAttempt(ctx, tx, id, userID)
		if err != nil {
			return err
		}
		if _, err := reconcileAttempt(ctx, tx, &attempt, scorer); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *TryoutEngine) CountUserAttempts(ctx context.Context, userID int64, filter entity.AttemptFilter) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM tryout_attempts
		WHERE user_id = $1 AND ($2::bigint IS NULL OR tryout_id = $2)
		  AND ($3 = '' OR status = $3)`, userID, filter.TryoutID, filter.Status).Scan(&total)
	return total, err
}

func (r *TryoutEngine) ListUserAttempts(ctx context.Context, userID int64, filter entity.AttemptFilter, limit, offset int64) ([]entity.TryoutAttempt, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.id, a.user_id, a.tryout_id, t.slug, t.title, a.status, a.started_at, a.expires_at,
		       a.submitted_at, a.score, a.correct_count, a.total_questions, a.score_breakdown,
		       clock_timestamp(), t.duration_minutes
		FROM tryout_attempts a JOIN tryouts t ON t.id = a.tryout_id
		WHERE a.user_id = $1 AND ($2::bigint IS NULL OR a.tryout_id = $2)
		  AND ($3 = '' OR a.status = $3)
		ORDER BY a.started_at DESC, a.id DESC
		LIMIT $4 OFFSET $5`, userID, filter.TryoutID, filter.Status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.TryoutAttempt, 0)
	for rows.Next() {
		item, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *TryoutEngine) listUserAttemptsByTryout(ctx context.Context, userID int64, tryoutID *int64) ([]entity.TryoutAttempt, error) {
	return r.ListUserAttempts(ctx, userID, entity.AttemptFilter{TryoutID: tryoutID}, 100000, 0)
}

func (r *TryoutEngine) StartAttempt(ctx context.Context, userID int64, slug string, weights map[string]float64, scorer AttemptScorer) (entity.TryoutAttempt, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var tryout entity.Tryout
	err = tx.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE slug = $1 FOR UPDATE`, slug).Scan(
		&tryout.ID, &tryout.Slug, &tryout.Title, &tryout.Description, &tryout.DurationMinutes,
		&tryout.IsFree, &tryout.Status, &tryout.CreatedAt, &tryout.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.TryoutAttempt{}, false, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}

	var activeID int64
	err = tx.QueryRow(ctx, `
		SELECT id FROM tryout_attempts
		WHERE user_id = $1 AND tryout_id = $2 AND status = 'in_progress'
		FOR UPDATE`, userID, tryout.ID).Scan(&activeID)
	if err == nil {
		active, err := loadAttempt(ctx, tx, activeID, userID)
		if err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		reconciled, err := reconcileAttempt(ctx, tx, &active, scorer)
		if err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		if reconciled.Finalized {
			// Commit the expiry on its own before creating a replacement, so a
			// later failure cannot roll it back or persist a partial new attempt.
			// The retry re-locks the tryout and returns any concurrent winner.
			if err := tx.Commit(ctx); err != nil {
				return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
			}
			return r.StartAttempt(ctx, userID, slug, weights, scorer)
		}
		active, err = loadAttemptAggregate(ctx, tx, activeID, userID)
		if err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		return active, false, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return entity.TryoutAttempt{}, false, err
	}

	if tryout.Status != "published" {
		return entity.TryoutAttempt{}, false, ErrTryoutEngineNotFound
	}
	if !tryout.IsFree {
		var hasAccess bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
			    SELECT 1 FROM package_tryouts pt JOIN entitlements e ON e.package_id = pt.package_id
			    WHERE pt.tryout_id = $1 AND e.user_id = $2 AND e.revoked_at IS NULL
			      AND (e.expires_at IS NULL OR e.expires_at > clock_timestamp())
			)`, tryout.ID, userID).Scan(&hasAccess); err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		if !hasAccess {
			return entity.TryoutAttempt{}, false, ErrTryoutEngineNoAccess
		}
	}

	subtests, err := listTryoutSubtestsQueryer(ctx, tx, tryout.ID)
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	if len(subtests) == 0 {
		return entity.TryoutAttempt{}, false, ErrTryoutNoSubtests
	}
	var total, readyTotal int
	if err := tx.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE status = 'ready')
		FROM questions
		WHERE tryout_id = $1`, tryout.ID).Scan(&total, &readyTotal); err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	if total == 0 {
		return entity.TryoutAttempt{}, false, ErrTryoutNoQuestions
	}
	if readyTotal != total {
		return entity.TryoutAttempt{}, false, ErrTryoutIncompleteQuestions
	}
	configured := make(map[string]bool, len(subtests))
	for _, subtest := range subtests {
		configured[subtest.Name] = true
	}
	subtestCounts := make(map[string]int, len(subtests))
	rows, err := tx.Query(ctx, `
		SELECT subtest, count(*)::integer FROM questions
		WHERE tryout_id = $1 GROUP BY subtest`, tryout.ID)
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			rows.Close()
			return entity.TryoutAttempt{}, false, err
		}
		if !configured[name] {
			rows.Close()
			return entity.TryoutAttempt{}, false, ErrTryoutSubtestMismatch
		}
		subtestCounts[name] += count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return entity.TryoutAttempt{}, false, err
	}
	rows.Close()
	for _, subtest := range subtests {
		if subtestCounts[subtest.Name] == 0 {
			return entity.TryoutAttempt{}, false, ErrTryoutSubtestEmpty
		}
	}

	var attemptID int64
	var attemptStartedAt time.Time
	if err := tx.QueryRow(ctx, `
		WITH ts AS MATERIALIZED (SELECT clock_timestamp() AS started_at)
		INSERT INTO tryout_attempts (user_id, tryout_id, status, started_at, expires_at, total_questions)
		SELECT $1, $2, 'in_progress', ts.started_at, NULL, $3
		FROM ts
		RETURNING id, started_at`, userID, tryout.ID, total).Scan(&attemptID, &attemptStartedAt); err != nil {
		return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
	}
	rows, err = tx.Query(ctx, `
		SELECT q.id, q.order_index, q.subtest, q.type, q.stem, q.explanation, q.short_answer,
		       COALESCE(jsonb_agg(jsonb_build_object(
		           'id', qo.id, 'label', qo.label, 'content', qo.content,
		           'is_correct', qo.is_correct, 'order_index', qo.order_index
		       ) ORDER BY qo.order_index, qo.id) FILTER (WHERE qo.id IS NOT NULL), '[]'::jsonb)
		FROM questions q
		LEFT JOIN question_options qo ON qo.question_id = q.id
		WHERE q.tryout_id = $1 AND q.status = 'ready'
		GROUP BY q.id, q.order_index
		ORDER BY q.order_index ASC, q.id ASC`, tryout.ID)
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	snapshots := make([]entity.QuestionSnapshot, 0, total)
	for rows.Next() {
		var question entity.QuestionSnapshot
		var options []byte
		if err := rows.Scan(&question.QuestionID, &question.OrderIndex, &question.Subtest, &question.Type,
			&question.Stem, &question.Explanation, &question.ShortAnswer, &options); err != nil {
			rows.Close()
			return entity.TryoutAttempt{}, false, err
		}
		question.Weight = weights[question.Subtest]
		if question.Weight <= 0 {
			question.Weight = 1
		}
		if err := json.Unmarshal(options, &question.Options); err != nil {
			rows.Close()
			return entity.TryoutAttempt{}, false, err
		}
		if question.Options == nil {
			question.Options = make([]entity.AttemptOptionSnapshot, 0)
		}
		question = sanitizeQuestionSnapshotHTML(question)
		snapshots = append(snapshots, question)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return entity.TryoutAttempt{}, false, err
	}
	rows.Close()
	for _, question := range snapshots {
		options, err := json.Marshal(question.Options)
		if err != nil {
			return entity.TryoutAttempt{}, false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attempt_question_snapshots
			    (attempt_id, question_id, order_index, subtest, type, stem, explanation, short_answer, options, weight)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)`,
			attemptID, question.QuestionID, question.OrderIndex, question.Subtest, question.Type,
			question.Stem, question.Explanation, question.ShortAnswer, options, question.Weight); err != nil {
			return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
		}
	}
	for index, subtest := range subtests {
		if index == 0 {
			// First subtest starts immediately using the same database timestamp
			// as the attempt start; every subtest keeps the legacy 30s grace.
			var expiresAt time.Time
			if err := tx.QueryRow(ctx, `
				SELECT $1::timestamptz + ($2::integer * interval '1 minute') + interval '30 seconds'`,
				attemptStartedAt, subtest.DurationMinutes).Scan(&expiresAt); err != nil {
				return entity.TryoutAttempt{}, false, err
			}
			startedAt := attemptStartedAt
			if _, err := tx.Exec(ctx, `
				INSERT INTO attempt_subtests
				    (attempt_id, subtest, order_index, duration_minutes, status, started_at, expires_at)
				VALUES ($1, $2, $3, $4, 'in_progress', $5, $6)`,
				attemptID, subtest.Name, index, subtest.DurationMinutes, startedAt, expiresAt); err != nil {
				return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attempt_subtests (attempt_id, subtest, order_index, duration_minutes, status)
			VALUES ($1, $2, $3, $4, 'pending')`,
			attemptID, subtest.Name, index, subtest.DurationMinutes); err != nil {
			return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
		}
	}
	attempt, err := loadAttemptAggregate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.TryoutAttempt{}, false, classifyTryoutEngineWriteError(err)
	}
	return attempt, true, nil
}

func sanitizeQuestionSnapshotHTML(question entity.QuestionSnapshot) entity.QuestionSnapshot {
	question.Stem = sanitize.QuestionHTML(question.Stem)
	if question.Explanation != nil {
		clean := sanitize.QuestionHTML(*question.Explanation)
		question.Explanation = &clean
	}
	for index := range question.Options {
		question.Options[index].Content = sanitize.QuestionHTML(question.Options[index].Content)
	}
	return question
}

func (r *TryoutEngine) GetAttempt(ctx context.Context, userID, attemptID int64, scorer AttemptScorer) (entity.TryoutAttempt, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := loadAttemptForUpdate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if _, err := reconcileAttempt(ctx, tx, &attempt, scorer); err != nil {
		return entity.TryoutAttempt{}, err
	}
	attempt, err = loadAttemptAggregate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.TryoutAttempt{}, err
	}
	return attempt, nil
}

func (r *TryoutEngine) FinishSubtest(ctx context.Context, userID, attemptID int64, scorer AttemptScorer) (entity.TryoutAttempt, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := loadAttemptForUpdate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if attempt.Status == "in_progress" {
		reconciled, err := reconcileAttempt(ctx, tx, &attempt, scorer)
		if err != nil {
			return entity.TryoutAttempt{}, err
		}
		if attempt.Status == "in_progress" {
			if len(reconciled.Subtests) == 0 {
				return entity.TryoutAttempt{}, ErrSubtestNotSupported
			}
			if !reconciled.ActiveExpired {
				active := findActiveSubtest(reconciled.Subtests)
				if active != nil {
					var endedAt time.Time
					if err := tx.QueryRow(ctx, `
						UPDATE attempt_subtests
						SET status = 'completed', ended_at = clock_timestamp()
						WHERE id = $1 AND status = 'in_progress'
						RETURNING ended_at`, active.ID).Scan(&endedAt); err != nil {
						return entity.TryoutAttempt{}, err
					}
					pending := 0
					for index := range reconciled.Subtests {
						if reconciled.Subtests[index].ID == active.ID {
							reconciled.Subtests[index].Status = "completed"
							reconciled.Subtests[index].EndedAt = &endedAt
						}
						if reconciled.Subtests[index].Status == "pending" {
							pending++
						}
					}
					if pending == 0 {
						if err := finalizeAttempt(ctx, tx, &attempt, "submitted", scorer); err != nil {
							return entity.TryoutAttempt{}, err
						}
					}
				}
				// No active subtest means the attempt is paused between subtests;
				// repeated finish calls are idempotent and return current state.
			}
		}
	}
	attempt, err = loadAttemptAggregate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.TryoutAttempt{}, err
	}
	return attempt, nil
}

func (r *TryoutEngine) StartSubtest(ctx context.Context, userID, attemptID int64, scorer AttemptScorer) (entity.TryoutAttempt, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := loadAttemptForUpdate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if attempt.Status != "in_progress" {
		return entity.TryoutAttempt{}, ErrAttemptFinal
	}
	reconciled, err := reconcileAttempt(ctx, tx, &attempt, scorer)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if len(reconciled.Subtests) == 0 {
		return entity.TryoutAttempt{}, ErrSubtestNotSupported
	}
	if attempt.Status != "in_progress" {
		// The last active subtest just expired during reconciliation; persist
		// the finalization before reporting the attempt as final.
		if err := tx.Commit(ctx); err != nil {
			return entity.TryoutAttempt{}, err
		}
		return entity.TryoutAttempt{}, ErrAttemptFinal
	}
	if findActiveSubtest(reconciled.Subtests) == nil {
		var next *entity.AttemptSubtest
		for index := range reconciled.Subtests {
			if reconciled.Subtests[index].Status == "pending" {
				next = &reconciled.Subtests[index]
				break
			}
		}
		if next != nil {
			var startedAt, expiresAt time.Time
			if err := tx.QueryRow(ctx, `
				WITH ts AS MATERIALIZED (SELECT clock_timestamp() AS now)
				UPDATE attempt_subtests s
				SET status = 'in_progress',
				    started_at = ts.now,
				    expires_at = ts.now + (s.duration_minutes * interval '1 minute') + interval '30 seconds',
				    ended_at = NULL
				FROM ts
				WHERE s.id = $1 AND s.status = 'pending'
				RETURNING s.started_at, s.expires_at`, next.ID).Scan(&startedAt, &expiresAt); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return entity.TryoutAttempt{}, ErrNoActiveSubtest
				}
				return entity.TryoutAttempt{}, err
			}
		}
	}
	// When an active subtest already exists this endpoint is idempotent and
	// never resets its timer.
	attempt, err = loadAttemptAggregate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.TryoutAttempt{}, err
	}
	return attempt, nil
}

func (r *TryoutEngine) SaveAnswer(ctx context.Context, userID, attemptID, questionID int64, answer []string, validate AttemptAnswerValidator, scorer AttemptScorer) (entity.AnswerSaveResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.AnswerSaveResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := loadAttemptForUpdate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.AnswerSaveResult{}, err
	}
	if attempt.Status != "in_progress" {
		return entity.AnswerSaveResult{}, ErrAttemptFinal
	}
	reconciled, err := reconcileAttempt(ctx, tx, &attempt, scorer)
	if err != nil {
		return entity.AnswerSaveResult{}, err
	}
	if reconciled.Finalized || attempt.Status != "in_progress" {
		if err := tx.Commit(ctx); err != nil {
			return entity.AnswerSaveResult{}, err
		}
		return entity.AnswerSaveResult{}, ErrAttemptExpired
	}
	if reconciled.ActiveExpired {
		// Persist the expired subtest state; the next subtest stays pending
		// until the participant explicitly starts it.
		if err := tx.Commit(ctx); err != nil {
			return entity.AnswerSaveResult{}, err
		}
		return entity.AnswerSaveResult{}, ErrSubtestExpired
	}
	var active *entity.AttemptSubtest
	if len(reconciled.Subtests) > 0 {
		active = findActiveSubtest(reconciled.Subtests)
		if active == nil {
			return entity.AnswerSaveResult{}, ErrNoActiveSubtest
		}
	}
	question, err := loadSnapshot(ctx, tx, attemptID, questionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.AnswerSaveResult{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.AnswerSaveResult{}, err
	}
	if active != nil && question.Subtest != active.Subtest {
		return entity.AnswerSaveResult{}, ErrQuestionNotInActiveSubtest
	}
	if err := validate(answer, question); err != nil {
		return entity.AnswerSaveResult{}, err
	}
	encoded, err := json.Marshal(answer)
	if err != nil {
		return entity.AnswerSaveResult{}, err
	}
	var saved entity.AnswerSaveResult
	saved.QuestionID = questionID
	var answerJSON []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO attempt_answers (attempt_id, question_id, answer)
		VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (attempt_id, question_id) DO UPDATE
		SET answer = EXCLUDED.answer, updated_at = clock_timestamp(), is_correct = NULL, score = NULL
		RETURNING answer, answered_at, updated_at`, attemptID, questionID, encoded).Scan(&answerJSON, &saved.AnsweredAt, &saved.UpdatedAt)
	if err != nil {
		return entity.AnswerSaveResult{}, classifyTryoutEngineWriteError(err)
	}
	if err := json.Unmarshal(answerJSON, &saved.Answer); err != nil {
		return entity.AnswerSaveResult{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&saved.ServerTime); err != nil {
		return entity.AnswerSaveResult{}, err
	}
	saved.ExpiresAt, saved.Status = attempt.ExpiresAt, attempt.Status
	if active != nil {
		name := active.Subtest
		saved.CurrentSubtest = &name
		saved.SubtestExpiresAt = active.ExpiresAt
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.AnswerSaveResult{}, err
	}
	return saved, nil
}

func (r *TryoutEngine) SubmitAttempt(ctx context.Context, userID, attemptID int64, scorer AttemptScorer) (entity.TryoutAttempt, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := loadAttemptForUpdate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if attempt.Status == "in_progress" {
		reconciled, err := reconcileAttempt(ctx, tx, &attempt, scorer)
		if err != nil {
			return entity.TryoutAttempt{}, err
		}
		if attempt.Status == "in_progress" {
			if len(reconciled.Subtests) > 0 {
				// Subtest-mode attempts finalize only through the explicit
				// finish/start flow; submit cannot bypass pending subtests.
				if err := tx.Commit(ctx); err != nil {
					return entity.TryoutAttempt{}, err
				}
				return entity.TryoutAttempt{}, ErrAttemptIncomplete
			}
			if err := finalizeAttempt(ctx, tx, &attempt, "submitted", scorer); err != nil {
				return entity.TryoutAttempt{}, err
			}
		}
	}
	attempt, err = loadAttemptAggregate(ctx, tx, attemptID, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.TryoutAttempt{}, err
	}
	return attempt, nil
}

func findActiveSubtest(subtests []entity.AttemptSubtest) *entity.AttemptSubtest {
	for index := range subtests {
		if subtests[index].Status == "in_progress" {
			return &subtests[index]
		}
	}
	return nil
}

// reconcileAttempt derives the subtest/attempt state from the database clock
// while the attempt row is locked. Legacy attempts expire using the attempt's
// global expires_at. Subtest-mode attempts expire only the active subtest;
// the next subtest stays pending and the attempt finalizes when no pending
// subtests remain.
func reconcileAttempt(ctx context.Context, tx pgx.Tx, attempt *entity.TryoutAttempt, scorer AttemptScorer) (attemptReconcile, error) {
	result := attemptReconcile{Subtests: make([]entity.AttemptSubtest, 0)}
	if attempt.Status != "in_progress" {
		return result, nil
	}
	subtests, err := loadAttemptSubtests(ctx, tx, attempt.ID, true)
	if err != nil {
		return result, err
	}
	result.Subtests = subtests
	if len(subtests) == 0 {
		if attempt.ExpiresAt == nil {
			return result, nil
		}
		var expired bool
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp() > $1`, *attempt.ExpiresAt).Scan(&expired); err != nil {
			return result, err
		}
		if !expired {
			return result, nil
		}
		if err := finalizeAttempt(ctx, tx, attempt, "expired", scorer); err != nil {
			return result, err
		}
		result.Finalized = true
		return result, nil
	}
	pending := 0
	for index := range result.Subtests {
		if result.Subtests[index].Status == "pending" {
			pending++
		}
	}
	active := findActiveSubtest(result.Subtests)
	if active != nil {
		var endedAt time.Time
		err := tx.QueryRow(ctx, `
			UPDATE attempt_subtests
			SET status = 'expired', ended_at = clock_timestamp()
			WHERE id = $1 AND status = 'in_progress' AND clock_timestamp() > expires_at
			RETURNING ended_at`, active.ID).Scan(&endedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		if err != nil {
			return result, err
		}
		active.Status = "expired"
		active.EndedAt = &endedAt
		result.ActiveExpired = true
		if pending == 0 {
			if err := finalizeAttempt(ctx, tx, attempt, "expired", scorer); err != nil {
				return result, err
			}
			result.Finalized = true
		}
		return result, nil
	}
	if pending == 0 {
		// Defensive repair: an in-progress attempt with all subtests final
		// must be finalized using the snapshot statuses.
		if err := finalizeAttempt(ctx, tx, attempt, "submitted", scorer); err != nil {
			return result, err
		}
		result.Finalized = true
	}
	return result, nil
}

func finalizeAttempt(ctx context.Context, tx pgx.Tx, attempt *entity.TryoutAttempt, requestedStatus string, scorer AttemptScorer) error {
	questions, answers, err := loadSnapshotAndAnswers(ctx, tx, attempt.ID)
	if err != nil {
		return err
	}
	status := requestedStatus
	var subtestTotal, subtestExpired, subtestUnfinished int
	if err := tx.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE status = 'expired'),
		       count(*) FILTER (WHERE status NOT IN ('completed', 'expired'))
		FROM attempt_subtests WHERE attempt_id = $1`, attempt.ID).Scan(&subtestTotal, &subtestExpired, &subtestUnfinished); err != nil {
		return err
	}
	if subtestTotal > 0 {
		if subtestUnfinished > 0 {
			return ErrAttemptIncomplete
		}
		if subtestExpired > 0 {
			status = "expired"
		} else {
			status = "submitted"
		}
	} else if attempt.ExpiresAt != nil {
		var expired bool
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp() > $1`, *attempt.ExpiresAt).Scan(&expired); err != nil {
			return err
		}
		if expired {
			status = "expired"
		}
	}
	score := scorer(questions, answers)
	for _, answer := range answers {
		correct := score.Answers[answer.QuestionID]
		points := 0.0
		if correct {
			points = 1
		}
		if _, err := tx.Exec(ctx, `
			UPDATE attempt_answers SET is_correct = $3, score = $4
			WHERE attempt_id = $1 AND question_id = $2`, attempt.ID, answer.QuestionID, correct, points); err != nil {
			return err
		}
	}
	breakdown, err := json.Marshal(score.Breakdown)
	if err != nil {
		return err
	}
	var submittedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE tryout_attempts
		SET status = $2, submitted_at = clock_timestamp(), score = $3, correct_count = $4,
		    total_questions = $5, score_breakdown = $6::jsonb, updated_at = clock_timestamp()
		WHERE id = $1 AND status = 'in_progress'
		RETURNING submitted_at`, attempt.ID, status, score.Score, score.CorrectCount, score.TotalQuestions, breakdown).Scan(&submittedAt)
	if err != nil {
		return err
	}
	attempt.Status, attempt.SubmittedAt = status, &submittedAt
	attempt.Score, attempt.CorrectCount = &score.Score, &score.CorrectCount
	attempt.TotalQuestions, attempt.ScoreBreakdown = score.TotalQuestions, score.Breakdown
	return nil
}

func loadAttemptForUpdate(ctx context.Context, tx pgx.Tx, id, userID int64) (entity.TryoutAttempt, error) {
	attempt, err := scanAttempt(tx.QueryRow(ctx, `
		SELECT a.id, a.user_id, a.tryout_id, t.slug, t.title, a.status, a.started_at, a.expires_at,
		       a.submitted_at, a.score, a.correct_count, a.total_questions, a.score_breakdown,
		       clock_timestamp(), t.duration_minutes
		FROM tryout_attempts a JOIN tryouts t ON t.id = a.tryout_id
		WHERE a.id = $1 AND a.user_id = $2 FOR UPDATE OF a`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.TryoutAttempt{}, ErrTryoutEngineNotFound
	}
	return attempt, err
}

func loadAttempt(ctx context.Context, queryer tryoutEngineQueryer, id, userID int64) (entity.TryoutAttempt, error) {
	attempt, err := scanAttempt(queryer.QueryRow(ctx, `
		SELECT a.id, a.user_id, a.tryout_id, t.slug, t.title, a.status, a.started_at, a.expires_at,
		       a.submitted_at, a.score, a.correct_count, a.total_questions, a.score_breakdown,
		       clock_timestamp(), t.duration_minutes
		FROM tryout_attempts a JOIN tryouts t ON t.id = a.tryout_id
		WHERE a.id = $1 AND a.user_id = $2`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.TryoutAttempt{}, ErrTryoutEngineNotFound
	}
	return attempt, err
}

func loadAttemptSubtests(ctx context.Context, queryer tryoutEngineQueryer, attemptID int64, forUpdate bool) ([]entity.AttemptSubtest, error) {
	query := `
		SELECT id, subtest, order_index, duration_minutes, status, started_at, expires_at, ended_at
		FROM attempt_subtests WHERE attempt_id = $1 ORDER BY order_index ASC, id ASC`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := queryer.Query(ctx, query, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.AttemptSubtest, 0)
	for rows.Next() {
		var item entity.AttemptSubtest
		if err := rows.Scan(&item.ID, &item.Subtest, &item.OrderIndex, &item.DurationMinutes, &item.Status,
			&item.StartedAt, &item.ExpiresAt, &item.EndedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadAttemptAggregate(ctx context.Context, queryer tryoutEngineQueryer, id, userID int64) (entity.TryoutAttempt, error) {
	attempt, err := loadAttempt(ctx, queryer, id, userID)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	attempt.Subtests, err = loadAttemptSubtests(ctx, queryer, id, false)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	allQuestions, allAnswers, err := loadSnapshotAndAnswers(ctx, queryer, id)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	attempt.Questions = allQuestions
	attempt.Answers = allAnswers
	if attempt.Subtests == nil {
		attempt.Subtests = make([]entity.AttemptSubtest, 0)
	}
	counts := make(map[string]int)
	for _, question := range allQuestions {
		counts[question.Subtest]++
	}
	for index := range attempt.Subtests {
		attempt.Subtests[index].QuestionCount = counts[attempt.Subtests[index].Subtest]
		if attempt.Subtests[index].Status == "in_progress" {
			name := attempt.Subtests[index].Subtest
			attempt.CurrentSubtest = &name
		}
	}
	if len(attempt.Subtests) == 0 || attempt.Status != "in_progress" {
		return attempt, nil
	}
	if attempt.CurrentSubtest == nil {
		// Paused between subtests: never expose future or old subtest content.
		attempt.Questions = make([]entity.QuestionSnapshot, 0)
		attempt.Answers = make([]entity.AttemptAnswer, 0)
		return attempt, nil
	}
	active := *attempt.CurrentSubtest
	questions := make([]entity.QuestionSnapshot, 0)
	activeIDs := make(map[int64]struct{})
	for _, question := range allQuestions {
		if question.Subtest == active {
			questions = append(questions, question)
			activeIDs[question.QuestionID] = struct{}{}
		}
	}
	answers := make([]entity.AttemptAnswer, 0)
	for _, answer := range allAnswers {
		if _, ok := activeIDs[answer.QuestionID]; ok {
			answers = append(answers, answer)
		}
	}
	attempt.Questions, attempt.Answers = questions, answers
	return attempt, nil
}

func loadSnapshotAndAnswers(ctx context.Context, queryer tryoutEngineQueryer, attemptID int64) ([]entity.QuestionSnapshot, []entity.AttemptAnswer, error) {
	rows, err := queryer.Query(ctx, `
		SELECT question_id, order_index, subtest, type, stem, explanation, short_answer, weight, options
		FROM attempt_question_snapshots WHERE attempt_id = $1 ORDER BY order_index, question_id`, attemptID)
	if err != nil {
		return nil, nil, err
	}
	questions := make([]entity.QuestionSnapshot, 0)
	for rows.Next() {
		var item entity.QuestionSnapshot
		var options []byte
		if err := rows.Scan(&item.QuestionID, &item.OrderIndex, &item.Subtest, &item.Type, &item.Stem,
			&item.Explanation, &item.ShortAnswer, &item.Weight, &options); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if err := json.Unmarshal(options, &item.Options); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if item.Options == nil {
			item.Options = make([]entity.AttemptOptionSnapshot, 0)
		}
		questions = append(questions, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	rows, err = queryer.Query(ctx, `
		SELECT question_id, answer, is_correct, score, answered_at, updated_at
		FROM attempt_answers WHERE attempt_id = $1 ORDER BY question_id`, attemptID)
	if err != nil {
		return nil, nil, err
	}
	answers := make([]entity.AttemptAnswer, 0)
	for rows.Next() {
		var item entity.AttemptAnswer
		var answer []byte
		if err := rows.Scan(&item.QuestionID, &answer, &item.IsCorrect, &item.Score, &item.AnsweredAt, &item.UpdatedAt); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if err := json.Unmarshal(answer, &item.Answer); err != nil {
			rows.Close()
			return nil, nil, err
		}
		answers = append(answers, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	return questions, answers, nil
}

func loadSnapshot(ctx context.Context, queryer tryoutEngineQueryer, attemptID, questionID int64) (entity.QuestionSnapshot, error) {
	var item entity.QuestionSnapshot
	var options []byte
	err := queryer.QueryRow(ctx, `
		SELECT question_id, order_index, subtest, type, stem, explanation, short_answer, weight, options
		FROM attempt_question_snapshots WHERE attempt_id = $1 AND question_id = $2`, attemptID, questionID).
		Scan(&item.QuestionID, &item.OrderIndex, &item.Subtest, &item.Type, &item.Stem,
			&item.Explanation, &item.ShortAnswer, &item.Weight, &options)
	if err != nil {
		return entity.QuestionSnapshot{}, err
	}
	if err := json.Unmarshal(options, &item.Options); err != nil {
		return entity.QuestionSnapshot{}, err
	}
	return item, nil
}

func scanAttempt(row tryoutEngineRowScanner) (entity.TryoutAttempt, error) {
	var item entity.TryoutAttempt
	var breakdown []byte
	err := row.Scan(&item.ID, &item.UserID, &item.TryoutID, &item.TryoutSlug, &item.TryoutTitle,
		&item.Status, &item.StartedAt, &item.ExpiresAt, &item.SubmittedAt, &item.Score,
		&item.CorrectCount, &item.TotalQuestions, &breakdown, &item.ServerTime, &item.DurationMinutes)
	if err != nil {
		return entity.TryoutAttempt{}, err
	}
	if len(breakdown) > 0 {
		if err := json.Unmarshal(breakdown, &item.ScoreBreakdown); err != nil {
			return entity.TryoutAttempt{}, err
		}
	}
	return item, nil
}

var _ interface {
	CountUserAttempts(context.Context, int64, entity.AttemptFilter) (int, error)
	ListUserAttempts(context.Context, int64, entity.AttemptFilter, int64, int64) ([]entity.TryoutAttempt, error)
	StartAttempt(context.Context, int64, string, map[string]float64, AttemptScorer) (entity.TryoutAttempt, bool, error)
	GetAttempt(context.Context, int64, int64, AttemptScorer) (entity.TryoutAttempt, error)
	SaveAnswer(context.Context, int64, int64, int64, []string, AttemptAnswerValidator, AttemptScorer) (entity.AnswerSaveResult, error)
	SubmitAttempt(context.Context, int64, int64, AttemptScorer) (entity.TryoutAttempt, error)
	FinishSubtest(context.Context, int64, int64, AttemptScorer) (entity.TryoutAttempt, error)
	StartSubtest(context.Context, int64, int64, AttemptScorer) (entity.TryoutAttempt, error)
} = (*TryoutEngine)(nil)
