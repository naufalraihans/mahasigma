package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
)

func (r *TryoutEngine) ListUserTryouts(ctx context.Context, userID int64) ([]entity.UserTryoutAccess, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.slug, t.title, t.description, t.duration_minutes, t.is_free, t.status,
		       t.created_at, t.updated_at,
	       (t.is_free OR EXISTS (
	           SELECT 1 FROM package_tryouts pt
	           JOIN entitlements e ON e.package_id = pt.package_id
	           WHERE pt.tryout_id = t.id AND e.user_id = $1 AND e.revoked_at IS NULL
	             AND (e.expires_at IS NULL OR e.expires_at > clock_timestamp())
	       )) AS has_access,
	       a.id, a.user_id, a.tryout_id, a.status, a.started_at, a.expires_at,
	       a.submitted_at, a.score, a.correct_count, a.total_questions, a.score_breakdown
		FROM tryouts t
		LEFT JOIN LATERAL (
		    SELECT * FROM tryout_attempts x
		    WHERE x.user_id = $1 AND x.tryout_id = t.id
		    ORDER BY x.started_at DESC, x.id DESC LIMIT 1
		) a ON TRUE
		WHERE t.status = 'published'
		ORDER BY t.created_at DESC, t.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.UserTryoutAccess, 0)
	for rows.Next() {
		var item entity.UserTryoutAccess
		var attemptID, attemptUserID, attemptTryoutID *int64
		var attemptStatus *string
		var startedAt, expiresAt, submittedAt *time.Time
		var score *float64
		var correctCount, totalQuestions *int
		var breakdown []byte
		if err := rows.Scan(
			&item.ID, &item.Slug, &item.Title, &item.Description, &item.DurationMinutes, &item.IsFree, &item.Status,
			&item.CreatedAt, &item.UpdatedAt, &item.HasAccess,
			&attemptID, &attemptUserID, &attemptTryoutID, &attemptStatus, &startedAt, &expiresAt,
			&submittedAt, &score, &correctCount, &totalQuestions, &breakdown); err != nil {
			return nil, err
		}
		if attemptID != nil {
			attempt := entity.TryoutAttempt{
				ID: *attemptID, UserID: *attemptUserID, TryoutID: *attemptTryoutID,
				Status: *attemptStatus, StartedAt: *startedAt, ExpiresAt: expiresAt,
				SubmittedAt: submittedAt, Score: score, CorrectCount: correctCount,
			}
			if totalQuestions != nil {
				attempt.TotalQuestions = *totalQuestions
			}
			attempt.ID = *attemptID
			attempt.TryoutSlug, attempt.TryoutTitle = item.Slug, item.Title
			if len(breakdown) > 0 {
				if err := json.Unmarshal(breakdown, &attempt.ScoreBreakdown); err != nil {
					return nil, err
				}
			}
			item.LastAttempt = &attempt
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *TryoutEngine) GetUserTryout(ctx context.Context, userID int64, slug string) (entity.UserTryoutDetail, error) {
	item, err := scanTryout(r.pool.QueryRow(ctx, `
		SELECT id, slug, title, description, duration_minutes, is_free, status, created_at, updated_at
		FROM tryouts WHERE slug = $1 AND status = 'published'`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.UserTryoutDetail{}, ErrTryoutEngineNotFound
	}
	if err != nil {
		return entity.UserTryoutDetail{}, err
	}
	item.Subtests, err = r.listTryoutSubtests(ctx, item.ID)
	if err != nil {
		return entity.UserTryoutDetail{}, err
	}
	detail := entity.UserTryoutDetail{Tryout: item, Attempts: make([]entity.TryoutAttempt, 0)}
	if err := r.pool.QueryRow(ctx, `
		SELECT $2 OR EXISTS (
		    SELECT 1 FROM package_tryouts pt JOIN entitlements e ON e.package_id = pt.package_id
		    WHERE pt.tryout_id = $1 AND e.user_id = $3 AND e.revoked_at IS NULL
		      AND (e.expires_at IS NULL OR e.expires_at > clock_timestamp())
		)`, item.ID, item.IsFree, userID).Scan(&detail.HasAccess); err != nil {
		return entity.UserTryoutDetail{}, err
	}
	detail.Attempts, err = r.listUserAttemptsByTryout(ctx, userID, &item.ID)
	if err != nil {
		return entity.UserTryoutDetail{}, err
	}
	for _, attempt := range detail.Attempts {
		if attempt.Status == "in_progress" {
			id := attempt.ID
			detail.ActiveAttemptID = &id
			break
		}
	}
	return detail, nil
}

var _ interface {
	ListUserTryouts(context.Context, int64) ([]entity.UserTryoutAccess, error)
	GetUserTryout(context.Context, int64, string) (entity.UserTryoutDetail, error)
} = (*TryoutEngine)(nil)
