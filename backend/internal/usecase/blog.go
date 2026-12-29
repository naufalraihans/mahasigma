package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/sanitize"
	"mahasigma/backend/internal/timezone"
)

var (
	ErrInvalidBlogReviewPage = errors.New("invalid blog or review pagination")
	ErrInvalidBlogPost       = errors.New("invalid blog post")
	ErrInvalidReview         = errors.New("invalid review")
)

type BlogReviewsRepository interface {
	CountPublicPosts(context.Context, string) (int, error)
	ListPublicPosts(context.Context, string, int64, int64) ([]entity.BlogPost, error)
	GetPublicPostBySlug(context.Context, string) (entity.BlogPost, error)
	CountAdminPosts(context.Context, string, string) (int, error)
	ListAdminPosts(context.Context, string, string, int64, int64) ([]entity.BlogPost, error)
	GetAdminPostByID(context.Context, int64) (entity.BlogPost, error)
	CreatePost(context.Context, entity.BlogPost) (entity.BlogPost, error)
	UpdatePost(context.Context, int64, entity.BlogPostUpdate) (entity.BlogPost, error)
	DeletePost(context.Context, int64) error
	CountPublicReviews(context.Context) (int, error)
	ListPublicReviews(context.Context, int64, int64) ([]entity.Review, error)
	GetPublicReviewByID(context.Context, int64) (entity.Review, error)
	CountAdminReviews(context.Context, *bool) (int, error)
	ListAdminReviews(context.Context, *bool, int64, int64) ([]entity.Review, error)
	GetAdminReviewByID(context.Context, int64) (entity.Review, error)
	CreateReview(context.Context, entity.Review) (entity.Review, error)
	UpdateReview(context.Context, int64, entity.ReviewUpdate) (entity.Review, error)
	DeleteReview(context.Context, int64) error
}

type BlogPostPage struct {
	Posts      []entity.BlogPost
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type ReviewPage struct {
	Reviews    []entity.Review
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type BlogReviews struct {
	repository BlogReviewsRepository
}

func NewBlogReviews(repository BlogReviewsRepository) *BlogReviews {
	return &BlogReviews{repository: repository}
}

func (s *BlogReviews) ListPublicPosts(ctx context.Context, query string, page, perPage int) (BlogPostPage, error) {
	limit, offset, err := blogReviewPagination(page, perPage)
	if err != nil {
		return BlogPostPage{}, err
	}
	query = strings.TrimSpace(query)
	total, err := s.repository.CountPublicPosts(ctx, query)
	if err != nil {
		return BlogPostPage{}, err
	}
	posts, err := s.repository.ListPublicPosts(ctx, query, limit, offset)
	if err != nil {
		return BlogPostPage{}, err
	}
	return BlogPostPage{Posts: posts, Page: page, PerPage: perPage, Total: total, TotalPages: blogReviewTotalPages(total, perPage)}, nil
}

func (s *BlogReviews) GetPublicPost(ctx context.Context, slug string) (entity.BlogPost, error) {
	return s.repository.GetPublicPostBySlug(ctx, slug)
}

func (s *BlogReviews) ListAdminPosts(ctx context.Context, status, query string, page, perPage int) (BlogPostPage, error) {
	limit, offset, err := blogReviewPagination(page, perPage)
	if err != nil {
		return BlogPostPage{}, err
	}
	if status != "" && !validPostStatus(status) {
		return BlogPostPage{}, ErrInvalidBlogPost
	}
	query = strings.TrimSpace(query)
	total, err := s.repository.CountAdminPosts(ctx, status, query)
	if err != nil {
		return BlogPostPage{}, err
	}
	posts, err := s.repository.ListAdminPosts(ctx, status, query, limit, offset)
	if err != nil {
		return BlogPostPage{}, err
	}
	return BlogPostPage{Posts: posts, Page: page, PerPage: perPage, Total: total, TotalPages: blogReviewTotalPages(total, perPage)}, nil
}

func (s *BlogReviews) GetAdminPost(ctx context.Context, id int64) (entity.BlogPost, error) {
	if id <= 0 {
		return entity.BlogPost{}, repository.ErrBlogReviewNotFound
	}
	return s.repository.GetAdminPostByID(ctx, id)
}

func (s *BlogReviews) CreatePost(ctx context.Context, post entity.BlogPost) (entity.BlogPost, error) {
	post.Content = sanitize.ChapterHTML(post.Content)
	if !validPost(post) || post.AuthorID <= 0 {
		return entity.BlogPost{}, ErrInvalidBlogPost
	}
	if post.Status == "published" && post.PublishedAt == nil {
		publishedAt := timezone.Now()
		post.PublishedAt = &publishedAt
	}
	return s.repository.CreatePost(ctx, post)
}

func (s *BlogReviews) UpdatePost(ctx context.Context, id int64, update entity.BlogPostUpdate) (entity.BlogPost, error) {
	if id <= 0 || !hasBlogPostUpdate(update) {
		return entity.BlogPost{}, ErrInvalidBlogPost
	}
	current, err := s.repository.GetAdminPostByID(ctx, id)
	if err != nil {
		return entity.BlogPost{}, err
	}
	merged := current
	if update.Content != nil {
		sanitized := sanitize.ChapterHTML(*update.Content)
		update.Content = &sanitized
	}
	if update.Slug != nil {
		merged.Slug = *update.Slug
	}
	if update.Title != nil {
		merged.Title = *update.Title
	}
	if update.ExcerptSet {
		merged.Excerpt = update.Excerpt
	}
	if update.Content != nil {
		merged.Content = *update.Content
	}
	if update.CoverImageURLSet {
		merged.CoverImageURL = update.CoverImageURL
	}
	if update.Status != nil {
		merged.Status = *update.Status
	}
	if update.PublishedAtSet {
		merged.PublishedAt = update.PublishedAt
	}
	if !validPost(merged) {
		return entity.BlogPost{}, ErrInvalidBlogPost
	}
	return s.repository.UpdatePost(ctx, id, update)
}

func (s *BlogReviews) DeletePost(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrBlogReviewNotFound
	}
	return s.repository.DeletePost(ctx, id)
}

func (s *BlogReviews) ListPublicReviews(ctx context.Context, page, perPage int) (ReviewPage, error) {
	limit, offset, err := blogReviewPagination(page, perPage)
	if err != nil {
		return ReviewPage{}, err
	}
	total, err := s.repository.CountPublicReviews(ctx)
	if err != nil {
		return ReviewPage{}, err
	}
	reviews, err := s.repository.ListPublicReviews(ctx, limit, offset)
	if err != nil {
		return ReviewPage{}, err
	}
	return ReviewPage{Reviews: reviews, Page: page, PerPage: perPage, Total: total, TotalPages: blogReviewTotalPages(total, perPage)}, nil
}

func (s *BlogReviews) GetPublicReview(ctx context.Context, id int64) (entity.Review, error) {
	if id <= 0 {
		return entity.Review{}, repository.ErrBlogReviewNotFound
	}
	return s.repository.GetPublicReviewByID(ctx, id)
}

func (s *BlogReviews) ListAdminReviews(ctx context.Context, isPublished *bool, page, perPage int) (ReviewPage, error) {
	limit, offset, err := blogReviewPagination(page, perPage)
	if err != nil {
		return ReviewPage{}, err
	}
	total, err := s.repository.CountAdminReviews(ctx, isPublished)
	if err != nil {
		return ReviewPage{}, err
	}
	reviews, err := s.repository.ListAdminReviews(ctx, isPublished, limit, offset)
	if err != nil {
		return ReviewPage{}, err
	}
	return ReviewPage{Reviews: reviews, Page: page, PerPage: perPage, Total: total, TotalPages: blogReviewTotalPages(total, perPage)}, nil
}

func (s *BlogReviews) GetAdminReview(ctx context.Context, id int64) (entity.Review, error) {
	if id <= 0 {
		return entity.Review{}, repository.ErrBlogReviewNotFound
	}
	return s.repository.GetAdminReviewByID(ctx, id)
}

func (s *BlogReviews) CreateReview(ctx context.Context, review entity.Review) (entity.Review, error) {
	if !validReview(review) {
		return entity.Review{}, ErrInvalidReview
	}
	return s.repository.CreateReview(ctx, review)
}

func (s *BlogReviews) UpdateReview(ctx context.Context, id int64, update entity.ReviewUpdate) (entity.Review, error) {
	if id <= 0 || !hasReviewUpdate(update) {
		return entity.Review{}, ErrInvalidReview
	}
	current, err := s.repository.GetAdminReviewByID(ctx, id)
	if err != nil {
		return entity.Review{}, err
	}
	merged := current
	if update.UserIDSet {
		merged.UserID = update.UserID
	}
	if update.AuthorName != nil {
		merged.AuthorName = *update.AuthorName
	}
	if update.AuthorSchoolSet {
		merged.AuthorSchool = update.AuthorSchool
	}
	if update.Rating != nil {
		merged.Rating = *update.Rating
	}
	if update.Content != nil {
		merged.Content = *update.Content
	}
	if update.IsPublished != nil {
		merged.IsPublished = *update.IsPublished
	}
	if !validReview(merged) {
		return entity.Review{}, ErrInvalidReview
	}
	return s.repository.UpdateReview(ctx, id, update)
}

func (s *BlogReviews) DeleteReview(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrBlogReviewNotFound
	}
	return s.repository.DeleteReview(ctx, id)
}

func blogReviewPagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidBlogReviewPage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func blogReviewTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func validPostStatus(status string) bool {
	return status == "draft" || status == "published"
}

func validPost(post entity.BlogPost) bool {
	return strings.TrimSpace(post.Slug) != "" && strings.TrimSpace(post.Title) != "" &&
		strings.TrimSpace(post.Content) != "" && validPostStatus(post.Status) &&
		(post.PublishedAt == nil || !post.PublishedAt.IsZero())
}

func validReview(review entity.Review) bool {
	return strings.TrimSpace(review.AuthorName) != "" && strings.TrimSpace(review.Content) != "" &&
		review.Rating >= 1 && review.Rating <= 5 && (review.UserID == nil || *review.UserID > 0)
}

func hasBlogPostUpdate(update entity.BlogPostUpdate) bool {
	return update.Slug != nil || update.Title != nil || update.ExcerptSet || update.Content != nil ||
		update.CoverImageURLSet || update.Status != nil || update.PublishedAtSet
}

func hasReviewUpdate(update entity.ReviewUpdate) bool {
	return update.UserIDSet || update.AuthorName != nil || update.AuthorSchoolSet || update.Rating != nil ||
		update.Content != nil || update.IsPublished != nil
}

var _ BlogReviewsRepository = (*repository.BlogReviews)(nil)
