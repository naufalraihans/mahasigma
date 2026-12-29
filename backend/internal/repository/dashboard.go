package repository

import (
	"context"

	"mahasigma/backend/internal/entity"
)

func (r *Payments) UserDashboard(ctx context.Context, userID int64) (entity.UserDashboard, error) {
	result := entity.UserDashboard{
		Attempts:           make([]entity.TryoutAttempt, 0),
		ActiveEntitlements: make([]entity.Entitlement, 0),
		SubtestScores:      make([]entity.SubtestScore, 0),
	}
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM tryout_attempts WHERE user_id = $1`, userID).Scan(&result.AttemptsTotal); err != nil {
		return entity.UserDashboard{}, err
	}
	if err := r.pool.QueryRow(ctx, `
		SELECT MAX(score) FROM tryout_attempts
		WHERE user_id = $1 AND status IN ('submitted', 'expired') AND score IS NOT NULL`, userID).
		Scan(&result.BestScore); err != nil {
		return entity.UserDashboard{}, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT a.id, a.tryout_id, t.slug, t.title, a.status, a.started_at,
		       a.submitted_at, a.score, a.correct_count, a.total_questions
		FROM tryout_attempts a JOIN tryouts t ON t.id = a.tryout_id
		WHERE a.user_id = $1
		ORDER BY a.started_at DESC, a.id DESC
		LIMIT 5`, userID)
	if err != nil {
		return entity.UserDashboard{}, err
	}
	for rows.Next() {
		var item entity.TryoutAttempt
		if err := rows.Scan(&item.ID, &item.TryoutID, &item.TryoutSlug, &item.TryoutTitle,
			&item.Status, &item.StartedAt, &item.SubmittedAt, &item.Score,
			&item.CorrectCount, &item.TotalQuestions); err != nil {
			rows.Close()
			return entity.UserDashboard{}, err
		}
		result.Attempts = append(result.Attempts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return entity.UserDashboard{}, err
	}
	rows.Close()

	result.ActiveEntitlements, err = r.listActiveEntitlementsByUser(ctx, userID)
	if err != nil {
		return entity.UserDashboard{}, err
	}

	scoreRows, err := r.pool.Query(ctx, `
		WITH finalized AS (
			SELECT id, score_breakdown
			FROM tryout_attempts
			WHERE user_id = $1 AND status IN ('submitted', 'expired')
		),
		breakdown_rows AS (
			SELECT f.id AS attempt_id,
			       kv.key AS subtest,
			       COALESCE((kv.value->>'correct')::numeric, 0) AS correct,
			       COALESCE((kv.value->>'total')::numeric, 0) AS total,
			       COALESCE((kv.value->>'score')::numeric, 0) AS per_attempt_score
			FROM finalized f
			CROSS JOIN LATERAL jsonb_each(
				CASE WHEN jsonb_typeof(f.score_breakdown) = 'object'
				     THEN f.score_breakdown ELSE '{}'::jsonb END
			) AS kv(key, value)
			WHERE kv.key <> '_total'
			  AND jsonb_typeof(kv.value) = 'object'
			  AND kv.value ? 'score' AND kv.value ? 'correct' AND kv.value ? 'total'
		),
		snapshot_rows AS (
			SELECT f.id AS attempt_id,
			       s.subtest,
			       COUNT(*) FILTER (WHERE aa.is_correct IS TRUE)::numeric AS correct,
			       COUNT(*)::numeric AS total,
			       CASE WHEN COUNT(*) > 0
			            THEN ROUND(100.0 * COUNT(*) FILTER (WHERE aa.is_correct IS TRUE) / COUNT(*), 2)
			            ELSE 0 END AS per_attempt_score
			FROM finalized f
			JOIN attempt_question_snapshots s ON s.attempt_id = f.id
			LEFT JOIN attempt_answers aa ON aa.attempt_id = f.id AND aa.question_id = s.question_id
			WHERE NOT EXISTS (SELECT 1 FROM breakdown_rows br WHERE br.attempt_id = f.id)
			GROUP BY f.id, s.subtest
		),
		combined AS (
			SELECT * FROM breakdown_rows
			UNION ALL
			SELECT * FROM snapshot_rows
		)
		SELECT subtest,
		       COALESCE(ROUND(AVG(per_attempt_score), 2), 0)::float8,
		       COALESCE(SUM(correct), 0)::bigint,
		       COALESCE(SUM(total), 0)::bigint
		FROM combined
		GROUP BY subtest
		ORDER BY subtest ASC`, userID)
	if err != nil {
		return entity.UserDashboard{}, err
	}
	defer scoreRows.Close()
	for scoreRows.Next() {
		var item entity.SubtestScore
		var correct, total int64
		if err := scoreRows.Scan(&item.Subtest, &item.AverageScore, &correct, &total); err != nil {
			return entity.UserDashboard{}, err
		}
		item.Correct = int(correct)
		item.Total = int(total)
		result.SubtestScores = append(result.SubtestScores, item)
	}
	if err := scoreRows.Err(); err != nil {
		return entity.UserDashboard{}, err
	}
	return result, nil
}

func (r *Payments) AdminDashboard(ctx context.Context) (entity.AdminDashboard, error) {
	var result entity.AdminDashboard
	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM tryouts),
			(SELECT count(*) FROM questions),
			(SELECT count(*) FROM orders WHERE status = 'paid'),
			(SELECT COALESCE(SUM(amount), 0)::bigint FROM orders WHERE status = 'paid'),
			(SELECT count(*) FROM orders WHERE status = 'pending')`).Scan(
		&result.UsersTotal, &result.TryoutsTotal, &result.QuestionsTotal,
		&result.OrdersPaidTotal, &result.RevenueTotal, &result.PendingOrders)
	return result, err
}
