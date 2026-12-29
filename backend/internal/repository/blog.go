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
	ErrBlogReviewNotFound = errors.New("blog post or review not found")
	ErrBlogReviewConflict = errors.New("blog post slug conflicts with existing data")
	ErrBlogReviewInvalid  = errors.New("blog post or review references invalid data")
)

type BlogReviews struct {
	pool *pgxpool.Pool
}

func NewBlogReviews(pool *pgxpool.Pool) *BlogReviews {
	return &BlogReviews{pool: pool}
}

func (r *BlogReviews) CountPublicPosts(ctx context.Context, query string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM blog_posts p
		WHERE p.status = 'published' AND p.published_at <= now()
		  AND ($1 = '' OR strpos(lower(p.title), lower($1)) > 0
		    OR strpos(lower(p.slug), lower($1)) > 0
		    OR strpos(lower(COALESCE(p.excerpt, '')), lower($1)) > 0
		    OR strpos(lower(p.content), lower($1)) > 0)`, query).Scan(&total)
	return total, err
}

func (r *BlogReviews) ListPublicPosts(ctx context.Context, query string, limit, offset int64) ([]entity.BlogPost, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		JOIN users u ON u.id = p.author_id
		WHERE p.status = 'published' AND p.published_at <= now()
		  AND ($1 = '' OR strpos(lower(p.title), lower($1)) > 0
		    OR strpos(lower(p.slug), lower($1)) > 0
		    OR strpos(lower(COALESCE(p.excerpt, '')), lower($1)) > 0
		    OR strpos(lower(p.content), lower($1)) > 0)
		ORDER BY p.published_at DESC, p.id DESC
		LIMIT $2 OFFSET $3`, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBlogRows(rows, scanBlogPost)
}

func (r *BlogReviews) GetPublicPostBySlug(ctx context.Context, slug string) (entity.BlogPost, error) {
	post, err := scanBlogPost(r.pool.QueryRow(ctx, `
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		JOIN users u ON u.id = p.author_id
		WHERE p.slug = $1 AND p.status = 'published' AND p.published_at <= now()`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.BlogPost{}, ErrBlogReviewNotFound
	}
	return post, err
}

func (r *BlogReviews) CountAdminPosts(ctx context.Context, status, query string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM blog_posts p
		WHERE ($1 = '' OR p.status = $1)
		  AND ($2 = '' OR strpos(lower(p.title), lower($2)) > 0
		    OR strpos(lower(p.slug), lower($2)) > 0
		    OR strpos(lower(COALESCE(p.excerpt, '')), lower($2)) > 0
		    OR strpos(lower(p.content), lower($2)) > 0)`, status, query).Scan(&total)
	return total, err
}

func (r *BlogReviews) ListAdminPosts(ctx context.Context, status, query string, limit, offset int64) ([]entity.BlogPost, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		JOIN users u ON u.id = p.author_id
		WHERE ($1 = '' OR p.status = $1)
		  AND ($2 = '' OR strpos(lower(p.title), lower($2)) > 0
		    OR strpos(lower(p.slug), lower($2)) > 0
		    OR strpos(lower(COALESCE(p.excerpt, '')), lower($2)) > 0
		    OR strpos(lower(p.content), lower($2)) > 0)
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT $3 OFFSET $4`, status, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBlogRows(rows, scanBlogPost)
}

func (r *BlogReviews) GetAdminPostByID(ctx context.Context, id int64) (entity.BlogPost, error) {
	post, err := scanBlogPost(r.pool.QueryRow(ctx, `
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		JOIN users u ON u.id = p.author_id
		WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.BlogPost{}, ErrBlogReviewNotFound
	}
	return post, err
}

func (r *BlogReviews) CreatePost(ctx context.Context, input entity.BlogPost) (entity.BlogPost, error) {
	post, err := scanBlogPost(r.pool.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO blog_posts (author_id, slug, title, excerpt, content, cover_image_url, status, published_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING *
		)
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM inserted p
		JOIN users u ON u.id = p.author_id`,
		input.AuthorID, input.Slug, input.Title, input.Excerpt, input.Content,
		input.CoverImageURL, input.Status, input.PublishedAt))
	return post, classifyBlogReviewWriteError(err)
}

func (r *BlogReviews) UpdatePost(ctx context.Context, id int64, update entity.BlogPostUpdate) (entity.BlogPost, error) {
	post, err := scanBlogPost(r.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE blog_posts p
			SET slug = COALESCE($2, p.slug),
			    title = COALESCE($3, p.title),
			    excerpt = CASE WHEN $4 THEN $5::text ELSE p.excerpt END,
			    content = COALESCE($6, p.content),
			    cover_image_url = CASE WHEN $7 THEN $8::text ELSE p.cover_image_url END,
			    status = COALESCE($9, p.status),
			    published_at = CASE WHEN $10 THEN $11::timestamptz ELSE p.published_at END,
			    updated_at = now()
			WHERE p.id = $1
			RETURNING p.*
		)
		SELECT p.id, p.author_id, u.name, p.slug, p.title, p.excerpt, p.content,
		       p.cover_image_url, p.status, p.published_at, p.created_at, p.updated_at
		FROM updated p
		JOIN users u ON u.id = p.author_id`,
		id, update.Slug, update.Title, update.ExcerptSet, update.Excerpt,
		update.Content, update.CoverImageURLSet, update.CoverImageURL,
		update.Status, update.PublishedAtSet, update.PublishedAt))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.BlogPost{}, ErrBlogReviewNotFound
	}
	return post, classifyBlogReviewWriteError(err)
}

func (r *BlogReviews) DeletePost(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM blog_posts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrBlogReviewNotFound
	}
	return nil
}

func (r *BlogReviews) CountPublicReviews(ctx context.Context) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM reviews WHERE is_published = TRUE`).Scan(&total)
	return total, err
}

func (r *BlogReviews) ListPublicReviews(ctx context.Context, limit, offset int64) ([]entity.Review, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, author_name, author_school, rating, content, created_at, updated_at
		FROM reviews
		WHERE is_published = TRUE
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBlogRows(rows, scanPublicReview)
}

func (r *BlogReviews) GetPublicReviewByID(ctx context.Context, id int64) (entity.Review, error) {
	review, err := scanPublicReview(r.pool.QueryRow(ctx, `
		SELECT id, author_name, author_school, rating, content, created_at, updated_at
		FROM reviews
		WHERE id = $1 AND is_published = TRUE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Review{}, ErrBlogReviewNotFound
	}
	return review, err
}

func (r *BlogReviews) CountAdminReviews(ctx context.Context, isPublished *bool) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM reviews
		WHERE $1::boolean IS NULL OR is_published = $1`, isPublished).Scan(&total)
	return total, err
}

func (r *BlogReviews) ListAdminReviews(ctx context.Context, isPublished *bool, limit, offset int64) ([]entity.Review, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, author_name, author_school, rating, content, is_published, created_at, updated_at
		FROM reviews
		WHERE $1::boolean IS NULL OR is_published = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, isPublished, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBlogRows(rows, scanAdminReview)
}

func (r *BlogReviews) GetAdminReviewByID(ctx context.Context, id int64) (entity.Review, error) {
	review, err := scanAdminReview(r.pool.QueryRow(ctx, `
		SELECT id, user_id, author_name, author_school, rating, content, is_published, created_at, updated_at
		FROM reviews WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Review{}, ErrBlogReviewNotFound
	}
	return review, err
}

func (r *BlogReviews) CreateReview(ctx context.Context, input entity.Review) (entity.Review, error) {
	review, err := scanAdminReview(r.pool.QueryRow(ctx, `
		INSERT INTO reviews (user_id, author_name, author_school, rating, content, is_published)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, author_name, author_school, rating, content, is_published, created_at, updated_at`,
		input.UserID, input.AuthorName, input.AuthorSchool, input.Rating, input.Content, input.IsPublished))
	return review, classifyBlogReviewWriteError(err)
}

func (r *BlogReviews) UpdateReview(ctx context.Context, id int64, update entity.ReviewUpdate) (entity.Review, error) {
	review, err := scanAdminReview(r.pool.QueryRow(ctx, `
		UPDATE reviews
		SET user_id = CASE WHEN $2 THEN $3::bigint ELSE user_id END,
		    author_name = COALESCE($4, author_name),
		    author_school = CASE WHEN $5 THEN $6::text ELSE author_school END,
		    rating = COALESCE($7, rating),
		    content = COALESCE($8, content),
		    is_published = COALESCE($9, is_published),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, user_id, author_name, author_school, rating, content, is_published, created_at, updated_at`,
		id, update.UserIDSet, update.UserID, update.AuthorName,
		update.AuthorSchoolSet, update.AuthorSchool, update.Rating,
		update.Content, update.IsPublished))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Review{}, ErrBlogReviewNotFound
	}
	return review, classifyBlogReviewWriteError(err)
}

func (r *BlogReviews) DeleteReview(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM reviews WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrBlogReviewNotFound
	}
	return nil
}

type blogRowScanner interface {
	Scan(...any) error
}

func collectBlogRows[T any](rows pgx.Rows, scan func(blogRowScanner) (T, error)) ([]T, error) {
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

func scanBlogPost(row blogRowScanner) (entity.BlogPost, error) {
	var post entity.BlogPost
	var status string
	err := row.Scan(&post.ID, &post.AuthorID, &post.AuthorName, &post.Slug, &post.Title,
		&post.Excerpt, &post.Content, &post.CoverImageURL, &status, &post.PublishedAt,
		&post.CreatedAt, &post.UpdatedAt)
	post.Status = status
	return post, err
}

func scanPublicReview(row blogRowScanner) (entity.Review, error) {
	var review entity.Review
	err := row.Scan(&review.ID, &review.AuthorName, &review.AuthorSchool, &review.Rating,
		&review.Content, &review.CreatedAt, &review.UpdatedAt)
	return review, err
}

func scanAdminReview(row blogRowScanner) (entity.Review, error) {
	var review entity.Review
	err := row.Scan(&review.ID, &review.UserID, &review.AuthorName, &review.AuthorSchool,
		&review.Rating, &review.Content, &review.IsPublished, &review.CreatedAt, &review.UpdatedAt)
	return review, err
}

func classifyBlogReviewWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrBlogReviewConflict
		case "23503":
			return ErrBlogReviewInvalid
		}
	}
	return err
}
