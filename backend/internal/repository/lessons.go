package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrLessonNotFound = errors.New("lesson record not found")
	ErrLessonConflict = errors.New("lesson record conflicts with existing data")
)

type Lessons struct {
	pool *pgxpool.Pool
}

func NewLessons(pool *pgxpool.Pool) *Lessons {
	return &Lessons{pool: pool}
}

func (r *Lessons) ListCategories(ctx context.Context, limit, offset int64) ([]entity.LessonCategory, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_categories
		ORDER BY order_index, id
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonCategory)
}

func (r *Lessons) CountCategories(ctx context.Context) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM lesson_categories`).Scan(&total)
	return total, err
}

func (r *Lessons) GetCategory(ctx context.Context, id int64) (entity.LessonCategory, error) {
	category, err := scanLessonCategory(r.pool.QueryRow(ctx, `
		SELECT id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_categories WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonCategory{}, ErrLessonNotFound
	}
	return category, err
}

func (r *Lessons) CreateCategory(ctx context.Context, slug, name string, description *string, orderIndex int) (entity.LessonCategory, error) {
	category, err := scanLessonCategory(r.pool.QueryRow(ctx, `
		INSERT INTO lesson_categories (slug, name, description, order_index)
		VALUES ($1, $2, $3, $4)
		RETURNING id, slug, name, description, order_index, created_at, updated_at`, slug, name, description, orderIndex))
	return category, classifyLessonWriteError(err, false)
}

func (r *Lessons) UpdateCategory(ctx context.Context, id int64, slug, name *string, descriptionSet bool, description *string, orderIndex *int) (entity.LessonCategory, error) {
	category, err := scanLessonCategory(r.pool.QueryRow(ctx, `
		UPDATE lesson_categories
		SET slug = COALESCE($2, slug),
		    name = COALESCE($3, name),
		    description = CASE WHEN $4 THEN $5::text ELSE description END,
		    order_index = COALESCE($6, order_index),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, slug, name, description, order_index, created_at, updated_at`, id, slug, name, descriptionSet, description, orderIndex))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonCategory{}, ErrLessonNotFound
	}
	return category, classifyLessonWriteError(err, false)
}

func (r *Lessons) DeleteCategory(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM lesson_categories WHERE id = $1`, id)
	if err != nil {
		return classifyLessonWriteError(err, false)
	}
	if result.RowsAffected() == 0 {
		return ErrLessonNotFound
	}
	return nil
}

func (r *Lessons) ListSubtests(ctx context.Context, categoryID *int64, limit, offset int64) ([]entity.LessonSubtest, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, category_id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_subtests
		WHERE $1::bigint IS NULL OR category_id = $1
		ORDER BY order_index, id
		LIMIT $2 OFFSET $3`, categoryID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonSubtest)
}

func (r *Lessons) CountSubtests(ctx context.Context, categoryID *int64) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM lesson_subtests
		WHERE $1::bigint IS NULL OR category_id = $1`, categoryID).Scan(&total)
	return total, err
}

func (r *Lessons) GetSubtest(ctx context.Context, id int64) (entity.LessonSubtest, error) {
	subtest, err := scanLessonSubtest(r.pool.QueryRow(ctx, `
		SELECT id, category_id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_subtests WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonSubtest{}, ErrLessonNotFound
	}
	return subtest, err
}

func (r *Lessons) CreateSubtest(ctx context.Context, categoryID int64, slug, name string, description *string, orderIndex int) (entity.LessonSubtest, error) {
	subtest, err := scanLessonSubtest(r.pool.QueryRow(ctx, `
		INSERT INTO lesson_subtests (category_id, slug, name, description, order_index)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, category_id, slug, name, description, order_index, created_at, updated_at`, categoryID, slug, name, description, orderIndex))
	return subtest, classifyLessonWriteError(err, true)
}

func (r *Lessons) UpdateSubtest(ctx context.Context, id int64, categoryID *int64, slug, name *string, descriptionSet bool, description *string, orderIndex *int) (entity.LessonSubtest, error) {
	subtest, err := scanLessonSubtest(r.pool.QueryRow(ctx, `
		UPDATE lesson_subtests
		SET category_id = COALESCE($2, category_id),
		    slug = COALESCE($3, slug),
		    name = COALESCE($4, name),
		    description = CASE WHEN $5 THEN $6::text ELSE description END,
		    order_index = COALESCE($7, order_index),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, category_id, slug, name, description, order_index, created_at, updated_at`, id, categoryID, slug, name, descriptionSet, description, orderIndex))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonSubtest{}, ErrLessonNotFound
	}
	return subtest, classifyLessonWriteError(err, true)
}

func (r *Lessons) DeleteSubtest(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM lesson_subtests WHERE id = $1`, id)
	if err != nil {
		return classifyLessonWriteError(err, false)
	}
	if result.RowsAffected() == 0 {
		return ErrLessonNotFound
	}
	return nil
}

func (r *Lessons) ListChapters(ctx context.Context, subtestID *int64, limit, offset int64) ([]entity.LessonChapter, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, subtest_id, slug, title, content, order_index, is_published, created_at, updated_at
		FROM lesson_chapters
		WHERE $1::bigint IS NULL OR subtest_id = $1
		ORDER BY order_index, id
		LIMIT $2 OFFSET $3`, subtestID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonChapter)
}

func (r *Lessons) CountChapters(ctx context.Context, subtestID *int64) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM lesson_chapters
		WHERE $1::bigint IS NULL OR subtest_id = $1`, subtestID).Scan(&total)
	return total, err
}

func (r *Lessons) GetChapter(ctx context.Context, id int64) (entity.LessonChapter, error) {
	chapter, err := scanLessonChapter(r.pool.QueryRow(ctx, `
		SELECT id, subtest_id, slug, title, content, order_index, is_published, created_at, updated_at
		FROM lesson_chapters WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonChapter{}, ErrLessonNotFound
	}
	return chapter, err
}

func (r *Lessons) CreateChapter(ctx context.Context, subtestID int64, slug, title, content string, orderIndex int, isPublished bool) (entity.LessonChapter, error) {
	chapter, err := scanLessonChapter(r.pool.QueryRow(ctx, `
		INSERT INTO lesson_chapters (subtest_id, slug, title, content, order_index, is_published)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, subtest_id, slug, title, content, order_index, is_published, created_at, updated_at`, subtestID, slug, title, content, orderIndex, isPublished))
	return chapter, classifyLessonWriteError(err, true)
}

func (r *Lessons) UpdateChapter(ctx context.Context, id int64, subtestID *int64, slug, title, content *string, orderIndex *int, isPublished *bool) (entity.LessonChapter, error) {
	chapter, err := scanLessonChapter(r.pool.QueryRow(ctx, `
		UPDATE lesson_chapters
		SET subtest_id = COALESCE($2, subtest_id),
		    slug = COALESCE($3, slug),
		    title = COALESCE($4, title),
		    content = COALESCE($5, content),
		    order_index = COALESCE($6, order_index),
		    is_published = COALESCE($7, is_published),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, subtest_id, slug, title, content, order_index, is_published, created_at, updated_at`, id, subtestID, slug, title, content, orderIndex, isPublished))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonChapter{}, ErrLessonNotFound
	}
	return chapter, classifyLessonWriteError(err, true)
}

func (r *Lessons) DeleteChapter(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM lesson_chapters WHERE id = $1`, id)
	if err != nil {
		return classifyLessonWriteError(err, false)
	}
	if result.RowsAffected() == 0 {
		return ErrLessonNotFound
	}
	return nil
}

func (r *Lessons) PublicCategories(ctx context.Context) ([]entity.LessonCategory, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_categories ORDER BY order_index, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonCategory)
}

func (r *Lessons) PublicSubtests(ctx context.Context, categorySlug string) ([]entity.LessonSubtest, error) {
	var categoryID int64
	err := r.pool.QueryRow(ctx, `SELECT id FROM lesson_categories WHERE slug = $1`, categorySlug).Scan(&categoryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLessonNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, category_id, slug, name, description, order_index, created_at, updated_at
		FROM lesson_subtests WHERE category_id = $1
		ORDER BY order_index, id`, categoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonSubtest)
}

func (r *Lessons) PublicChapters(ctx context.Context, categorySlug, subtestSlug string) ([]entity.LessonChapter, error) {
	var subtestID int64
	err := r.pool.QueryRow(ctx, `
		SELECT s.id
		FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2`, categorySlug, subtestSlug).Scan(&subtestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLessonNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, subtest_id, slug, title, content, order_index, is_published, created_at, updated_at
		FROM lesson_chapters WHERE subtest_id = $1 AND is_published = TRUE
		ORDER BY order_index, id`, subtestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRows(rows, scanLessonChapter)
}

func (r *Lessons) PublicChapter(ctx context.Context, categorySlug, subtestSlug, chapterSlug string) (entity.LessonChapterDetail, error) {
	detail := entity.LessonChapterDetail{}
	err := r.pool.QueryRow(ctx, `
		SELECT ch.id, ch.subtest_id, ch.slug, ch.title, ch.content, ch.order_index, ch.is_published, ch.created_at, ch.updated_at,
		       s.id, s.slug, s.name, c.id, c.slug, c.name
		FROM lesson_chapters ch
		JOIN lesson_subtests s ON s.id = ch.subtest_id
		JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2 AND ch.slug = $3 AND ch.is_published = TRUE`,
		categorySlug, subtestSlug, chapterSlug).Scan(
		&detail.Chapter.ID, &detail.Chapter.SubtestID, &detail.Chapter.Slug, &detail.Chapter.Title, &detail.Chapter.Content,
		&detail.Chapter.OrderIndex, &detail.Chapter.IsPublished, &detail.Chapter.CreatedAt, &detail.Chapter.UpdatedAt,
		&detail.Subtest.ID, &detail.Subtest.Slug, &detail.Subtest.Name,
		&detail.Category.ID, &detail.Category.Slug, &detail.Category.Name,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.LessonChapterDetail{}, ErrLessonNotFound
	}
	return detail, err
}

type lessonRowScanner interface {
	Scan(...any) error
}

func collectRows[T any](rows pgx.Rows, scan func(lessonRowScanner) (T, error)) ([]T, error) {
	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func scanLessonCategory(row lessonRowScanner) (entity.LessonCategory, error) {
	var category entity.LessonCategory
	err := row.Scan(&category.ID, &category.Slug, &category.Name, &category.Description, &category.OrderIndex, &category.CreatedAt, &category.UpdatedAt)
	return category, err
}

func scanLessonSubtest(row lessonRowScanner) (entity.LessonSubtest, error) {
	var subtest entity.LessonSubtest
	err := row.Scan(&subtest.ID, &subtest.CategoryID, &subtest.Slug, &subtest.Name, &subtest.Description, &subtest.OrderIndex, &subtest.CreatedAt, &subtest.UpdatedAt)
	return subtest, err
}

func scanLessonChapter(row lessonRowScanner) (entity.LessonChapter, error) {
	var chapter entity.LessonChapter
	err := row.Scan(&chapter.ID, &chapter.SubtestID, &chapter.Slug, &chapter.Title, &chapter.Content, &chapter.OrderIndex, &chapter.IsPublished, &chapter.CreatedAt, &chapter.UpdatedAt)
	return chapter, err
}

func classifyLessonWriteError(err error, foreignKeyMeansNotFound bool) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrLessonConflict
		case "23001":
			return ErrLessonConflict
		case "23503":
			if foreignKeyMeansNotFound {
				return ErrLessonNotFound
			}
			return ErrLessonConflict
		}
	}
	return err
}
