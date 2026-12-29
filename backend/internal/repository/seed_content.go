package repository

import (
	"context"
	"errors"
	"fmt"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const seedContentAdvisoryLock = "mahasigma:seed-content"

type ContentSeed struct {
	pool *pgxpool.Pool
}

func NewContentSeed(pool *pgxpool.Pool) *ContentSeed {
	return &ContentSeed{pool: pool}
}

// SeedContent inserts the F3 sample content in a single transaction. Every
// item is matched by a natural key and skipped when it already exists, so
// reruns never duplicate rows or overwrite edits made by admins.
func (r *ContentSeed) SeedContent(ctx context.Context, plan entity.SeedContentPlan) (entity.SeedContentResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.SeedContentResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, seedContentAdvisoryLock); err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("lock seed content: %w", err)
	}

	var result entity.SeedContentResult

	authorID, inserted, err := ensureSeedAuthor(ctx, tx, plan.Author)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed author: %w", err)
	}
	recordSeedContent(&result, &result.Author, inserted)

	categoryID, inserted, err := ensureSeedLessonCategory(ctx, tx, plan.LessonCategory)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed lesson category: %w", err)
	}
	recordSeedContent(&result, &result.LessonCategories, inserted)

	subtestID, inserted, err := ensureSeedLessonSubtest(ctx, tx, categoryID, plan.LessonSubtest)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed lesson subtest: %w", err)
	}
	recordSeedContent(&result, &result.LessonSubtests, inserted)

	_, inserted, err = ensureSeedLessonChapter(ctx, tx, subtestID, plan.LessonChapter)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed lesson chapter: %w", err)
	}
	recordSeedContent(&result, &result.LessonChapters, inserted)

	universityID, inserted, err := ensureSeedUniversity(ctx, tx, plan.University)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed university: %w", err)
	}
	recordSeedContent(&result, &result.Universities, inserted)

	for _, major := range plan.Majors {
		_, inserted, err = ensureSeedMajor(ctx, tx, universityID, major)
		if err != nil {
			return entity.SeedContentResult{}, fmt.Errorf("seed major: %w", err)
		}
		recordSeedContent(&result, &result.Majors, inserted)
	}

	_, inserted, err = ensureSeedBlogPost(ctx, tx, authorID, plan.BlogPost)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed blog post: %w", err)
	}
	recordSeedContent(&result, &result.BlogPosts, inserted)

	_, inserted, err = ensureSeedReview(ctx, tx, plan.Review)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed review: %w", err)
	}
	recordSeedContent(&result, &result.Reviews, inserted)

	_, inserted, err = ensureSeedPackage(ctx, tx, plan.Package)
	if err != nil {
		return entity.SeedContentResult{}, fmt.Errorf("seed package: %w", err)
	}
	recordSeedContent(&result, &result.Packages, inserted)

	if err := tx.Commit(ctx); err != nil {
		return entity.SeedContentResult{}, err
	}
	return result, nil
}

func recordSeedContent(result *entity.SeedContentResult, count *entity.SeedContentCount, inserted bool) {
	if inserted {
		count.Inserted++
		result.TotalInserted++
		return
	}
	count.Skipped++
	result.TotalSkipped++
}

func insertSeedRow(ctx context.Context, tx pgx.Tx, query string, args ...any) (int64, bool, error) {
	var id int64
	err := tx.QueryRow(ctx, query, args...).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return 0, false, err
}

func ensureSeedAuthor(ctx context.Context, tx pgx.Tx, input entity.SeedContentAuthor) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $2, $3, 'user', FALSE, NULL)
		ON CONFLICT (email) DO NOTHING
		RETURNING id`, input.Email, input.PasswordHash, input.Name)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, input.Email).Scan(&id)
	return id, false, err
}

func ensureSeedLessonCategory(ctx context.Context, tx pgx.Tx, input entity.SeedContentLessonCategory) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO lesson_categories (slug, name, description, order_index)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (slug) DO NOTHING
		RETURNING id`, input.Slug, input.Name, input.Description, input.OrderIndex)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM lesson_categories WHERE slug = $1`, input.Slug).Scan(&id)
	return id, false, err
}

func ensureSeedLessonSubtest(ctx context.Context, tx pgx.Tx, categoryID int64, input entity.SeedContentLessonSubtest) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO lesson_subtests (category_id, slug, name, description, order_index)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (category_id, slug) DO NOTHING
		RETURNING id`, categoryID, input.Slug, input.Name, input.Description, input.OrderIndex)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM lesson_subtests WHERE category_id = $1 AND slug = $2`, categoryID, input.Slug).Scan(&id)
	return id, false, err
}

func ensureSeedLessonChapter(ctx context.Context, tx pgx.Tx, subtestID int64, input entity.SeedContentLessonChapter) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO lesson_chapters (subtest_id, slug, title, content, order_index, is_published)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (subtest_id, slug) DO NOTHING
		RETURNING id`, subtestID, input.Slug, input.Title, input.Content, input.OrderIndex, input.IsPublished)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM lesson_chapters WHERE subtest_id = $1 AND slug = $2`, subtestID, input.Slug).Scan(&id)
	return id, false, err
}

func ensureSeedUniversity(ctx context.Context, tx pgx.Tx, input entity.SeedContentUniversity) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO universities (slug, name, short_name, city, province, logo_url, website_url, description)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, $7)
		ON CONFLICT (slug) DO NOTHING
		RETURNING id`, input.Slug, input.Name, input.ShortName, input.City, input.Province, input.WebsiteURL, input.Description)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM universities WHERE slug = $1`, input.Slug).Scan(&id)
	return id, false, err
}

func ensureSeedMajor(ctx context.Context, tx pgx.Tx, universityID int64, input entity.SeedContentMajor) (int64, bool, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		SELECT id FROM majors
		WHERE university_id = $1 AND name = $2 AND degree IS NOT DISTINCT FROM $3
		ORDER BY id
		LIMIT 1`, universityID, input.Name, input.Degree).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO majors (university_id, name, degree, description, passing_grade)
		VALUES ($1, $2, $3, $4, NULL)
		RETURNING id`, universityID, input.Name, input.Degree, input.Description).Scan(&id)
	return id, true, err
}

func ensureSeedBlogPost(ctx context.Context, tx pgx.Tx, authorID int64, input entity.SeedContentBlogPost) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO blog_posts (author_id, slug, title, excerpt, content, cover_image_url, status, published_at)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, CASE WHEN $6 = 'published' THEN now() ELSE NULL END)
		ON CONFLICT (slug) DO NOTHING
		RETURNING id`, authorID, input.Slug, input.Title, input.Excerpt, input.Content, input.Status)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM blog_posts WHERE slug = $1`, input.Slug).Scan(&id)
	return id, false, err
}

func ensureSeedReview(ctx context.Context, tx pgx.Tx, input entity.SeedContentReview) (int64, bool, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		SELECT id FROM reviews
		WHERE user_id IS NULL AND author_name = $1 AND author_school IS NOT DISTINCT FROM $2
		ORDER BY id
		LIMIT 1`, input.AuthorName, input.AuthorSchool).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO reviews (user_id, author_name, author_school, rating, content, is_published)
		VALUES (NULL, $1, $2, $3, $4, $5)
		RETURNING id`, input.AuthorName, input.AuthorSchool, input.Rating, input.Content, input.IsPublished).Scan(&id)
	return id, true, err
}

func ensureSeedPackage(ctx context.Context, tx pgx.Tx, input entity.SeedContentPackage) (int64, bool, error) {
	id, inserted, err := insertSeedRow(ctx, tx, `
		INSERT INTO packages (slug, name, description, price, original_price, duration_days, cover_image_url, status)
		VALUES ($1, $2, $3, $4, $5, $6, NULL, $7)
		ON CONFLICT (slug) DO NOTHING
		RETURNING id`, input.Slug, input.Name, input.Description, input.Price, input.OriginalPrice, input.DurationDays, input.Status)
	if err != nil || inserted {
		return id, inserted, err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM packages WHERE slug = $1`, input.Slug).Scan(&id)
	return id, false, err
}
