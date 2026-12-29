package handler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

type BlogReviewsService interface {
	ListPublicPosts(context.Context, string, int, int) (usecase.BlogPostPage, error)
	GetPublicPost(context.Context, string) (entity.BlogPost, error)
	ListAdminPosts(context.Context, string, string, int, int) (usecase.BlogPostPage, error)
	GetAdminPost(context.Context, int64) (entity.BlogPost, error)
	CreatePost(context.Context, entity.BlogPost) (entity.BlogPost, error)
	UpdatePost(context.Context, int64, entity.BlogPostUpdate) (entity.BlogPost, error)
	DeletePost(context.Context, int64) error
	ListPublicReviews(context.Context, int, int) (usecase.ReviewPage, error)
	GetPublicReview(context.Context, int64) (entity.Review, error)
	ListAdminReviews(context.Context, *bool, int, int) (usecase.ReviewPage, error)
	GetAdminReview(context.Context, int64) (entity.Review, error)
	CreateReview(context.Context, entity.Review) (entity.Review, error)
	UpdateReview(context.Context, int64, entity.ReviewUpdate) (entity.Review, error)
	DeleteReview(context.Context, int64) error
}

type BlogReviewsHandler struct {
	service BlogReviewsService
}

func NewBlogReviewsHandler(service BlogReviewsService) *BlogReviewsHandler {
	return &BlogReviewsHandler{service: service}
}

func (h *BlogReviewsHandler) ListBlogPosts(ctx context.Context, request api.ListBlogPostsRequestObject) (api.ListBlogPostsResponseObject, error) {
	page, perPage := blogReviewPaginationParams(request.Params.Page, request.Params.PerPage)
	var query string
	if request.Params.Q != nil {
		query = *request.Params.Q
	}
	result, err := h.service.ListPublicPosts(ctx, query, page, perPage)
	if errors.Is(err, usecase.ErrInvalidBlogReviewPage) {
		return api.ListBlogPosts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list public blog posts failed")
		return api.ListBlogPosts500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.BlogPostSummary, 0, len(result.Posts))
	for _, post := range result.Posts {
		data = append(data, blogPostSummaryResponse(post))
	}
	return api.ListBlogPosts200JSONResponse(api.BlogPostSummaryPage{Data: data, Meta: blogReviewPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *BlogReviewsHandler) GetBlogPost(ctx context.Context, request api.GetBlogPostRequestObject) (api.GetBlogPostResponseObject, error) {
	post, err := h.service.GetPublicPost(ctx, request.Slug)
	if errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.GetBlogPost404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Artikel tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get public blog post failed")
		return api.GetBlogPost500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetBlogPost200JSONResponse(blogPostDetailResponse(post)), nil
}

func (h *BlogReviewsHandler) ListReviews(ctx context.Context, request api.ListReviewsRequestObject) (api.ListReviewsResponseObject, error) {
	page, perPage := blogReviewPaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListPublicReviews(ctx, page, perPage)
	if errors.Is(err, usecase.ErrInvalidBlogReviewPage) {
		return api.ListReviews422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list public reviews failed")
		return api.ListReviews500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.Review, 0, len(result.Reviews))
	for _, review := range result.Reviews {
		data = append(data, reviewPublicResponse(review))
	}
	return api.ListReviews200JSONResponse(api.ReviewPage{Data: data, Meta: blogReviewPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *BlogReviewsHandler) GetReview(ctx context.Context, request api.GetReviewRequestObject) (api.GetReviewResponseObject, error) {
	review, err := h.service.GetPublicReview(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.GetReview404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Review tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get public review failed")
		return api.GetReview500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetReview200JSONResponse(reviewPublicResponse(review)), nil
}

func (h *BlogReviewsHandler) ListAdminPosts(ctx context.Context, request api.ListAdminPostsRequestObject) (api.ListAdminPostsResponseObject, error) {
	page, perPage := blogReviewPaginationParams(request.Params.Page, request.Params.PerPage)
	var status, query string
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	if request.Params.Q != nil {
		query = *request.Params.Q
	}
	result, err := h.service.ListAdminPosts(ctx, status, query, page, perPage)
	if errors.Is(err, usecase.ErrInvalidBlogReviewPage) || errors.Is(err, usecase.ErrInvalidBlogPost) {
		return api.ListAdminPosts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("request", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin blog posts failed")
		return api.ListAdminPosts500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.PostAdmin, 0, len(result.Posts))
	for _, post := range result.Posts {
		data = append(data, blogPostAdminResponse(post))
	}
	return api.ListAdminPosts200JSONResponse(api.PostAdminPage{Data: data, Meta: blogReviewPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *BlogReviewsHandler) CreateAdminPost(ctx context.Context, request api.CreateAdminPostRequestObject) (api.CreateAdminPostResponseObject, error) {
	if request.Body == nil || !blogReviewBodyHas(ctx, "slug", "title", "content", "status") {
		return api.CreateAdminPost422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "slug, title, content, dan status wajib diisi"))}, nil
	}
	user, ok := requestctx.User(ctx)
	if !ok || user.ID <= 0 {
		return api.CreateAdminPost401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	input := request.Body
	created, err := h.service.CreatePost(ctx, entity.BlogPost{
		AuthorID: user.ID, Slug: input.Slug, Title: input.Title, Excerpt: input.Excerpt,
		Content: input.Content, CoverImageURL: input.CoverImageUrl, Status: string(input.Status),
		PublishedAt: input.PublishedAt,
	})
	if errors.Is(err, repository.ErrBlogReviewConflict) {
		return api.CreateAdminPost409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug artikel sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidBlogPost) || errors.Is(err, repository.ErrBlogReviewInvalid) {
		return api.CreateAdminPost422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data artikel tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("create admin blog post failed")
		return api.CreateAdminPost500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminPost201JSONResponse(blogPostAdminResponse(created)), nil
}

func (h *BlogReviewsHandler) GetAdminPost(ctx context.Context, request api.GetAdminPostRequestObject) (api.GetAdminPostResponseObject, error) {
	post, err := h.service.GetAdminPost(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.GetAdminPost404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Artikel tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get admin blog post failed")
		return api.GetAdminPost500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminPost200JSONResponse(blogPostAdminResponse(post)), nil
}

func (h *BlogReviewsHandler) UpdateAdminPost(ctx context.Context, request api.UpdateAdminPostRequestObject) (api.UpdateAdminPostResponseObject, error) {
	if request.Body == nil || !blogReviewBodyHasAny(ctx) {
		return api.UpdateAdminPost422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := blogReviewBodyFields(ctx)
	update := entity.BlogPostUpdate{
		Slug: request.Body.Slug, Title: request.Body.Title,
		ExcerptSet: fields["excerpt"], Excerpt: request.Body.Excerpt,
		Content:          request.Body.Content,
		CoverImageURLSet: fields["cover_image_url"], CoverImageURL: request.Body.CoverImageUrl,
		Status:         blogPostStatusPointer(request.Body.Status),
		PublishedAtSet: fields["published_at"], PublishedAt: request.Body.PublishedAt,
	}
	updated, err := h.service.UpdatePost(ctx, int64(request.Id), update)
	if errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.UpdateAdminPost404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Artikel tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrBlogReviewConflict) {
		return api.UpdateAdminPost409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug artikel sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidBlogPost) || errors.Is(err, repository.ErrBlogReviewInvalid) {
		return api.UpdateAdminPost422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update artikel tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin blog post failed")
		return api.UpdateAdminPost500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminPost200JSONResponse(blogPostAdminResponse(updated)), nil
}

func (h *BlogReviewsHandler) DeleteAdminPost(ctx context.Context, request api.DeleteAdminPostRequestObject) (api.DeleteAdminPostResponseObject, error) {
	if err := h.service.DeletePost(ctx, int64(request.Id)); errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.DeleteAdminPost404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Artikel tidak ditemukan"))}, nil
	} else if err != nil {
		slog.Error("delete admin blog post failed")
		return api.DeleteAdminPost500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminPost204Response{}, nil
}

func (h *BlogReviewsHandler) ListAdminReviews(ctx context.Context, request api.ListAdminReviewsRequestObject) (api.ListAdminReviewsResponseObject, error) {
	page, perPage := blogReviewPaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListAdminReviews(ctx, request.Params.IsPublished, page, perPage)
	if errors.Is(err, usecase.ErrInvalidBlogReviewPage) {
		return api.ListAdminReviews422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin reviews failed")
		return api.ListAdminReviews500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.ReviewAdmin, 0, len(result.Reviews))
	for _, review := range result.Reviews {
		data = append(data, reviewAdminResponse(review))
	}
	return api.ListAdminReviews200JSONResponse(api.ReviewAdminPage{Data: data, Meta: blogReviewPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *BlogReviewsHandler) CreateAdminReview(ctx context.Context, request api.CreateAdminReviewRequestObject) (api.CreateAdminReviewResponseObject, error) {
	if request.Body == nil || !blogReviewBodyHas(ctx, "author_name", "rating", "content", "is_published") {
		return api.CreateAdminReview422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "author_name, rating, content, dan is_published wajib diisi"))}, nil
	}
	input := request.Body
	created, err := h.service.CreateReview(ctx, entity.Review{
		UserID: input.UserId, AuthorName: input.AuthorName, AuthorSchool: input.AuthorSchool,
		Rating: input.Rating, Content: input.Content, IsPublished: input.IsPublished,
	})
	if errors.Is(err, usecase.ErrInvalidReview) || errors.Is(err, repository.ErrBlogReviewInvalid) {
		return api.CreateAdminReview422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data review tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("create admin review failed")
		return api.CreateAdminReview500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminReview201JSONResponse(reviewAdminResponse(created)), nil
}

func (h *BlogReviewsHandler) UpdateAdminReview(ctx context.Context, request api.UpdateAdminReviewRequestObject) (api.UpdateAdminReviewResponseObject, error) {
	if request.Body == nil || !blogReviewBodyHasAny(ctx) {
		return api.UpdateAdminReview422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := blogReviewBodyFields(ctx)
	update := entity.ReviewUpdate{
		UserIDSet: fields["user_id"], UserID: request.Body.UserId,
		AuthorName:      request.Body.AuthorName,
		AuthorSchoolSet: fields["author_school"], AuthorSchool: request.Body.AuthorSchool,
		Rating: request.Body.Rating, Content: request.Body.Content, IsPublished: request.Body.IsPublished,
	}
	updated, err := h.service.UpdateReview(ctx, int64(request.Id), update)
	if errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.UpdateAdminReview404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Review tidak ditemukan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidReview) || errors.Is(err, repository.ErrBlogReviewInvalid) {
		return api.UpdateAdminReview422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update review tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin review failed")
		return api.UpdateAdminReview500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminReview200JSONResponse(reviewAdminResponse(updated)), nil
}

func (h *BlogReviewsHandler) DeleteAdminReview(ctx context.Context, request api.DeleteAdminReviewRequestObject) (api.DeleteAdminReviewResponseObject, error) {
	if err := h.service.DeleteReview(ctx, int64(request.Id)); errors.Is(err, repository.ErrBlogReviewNotFound) {
		return api.DeleteAdminReview404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Review tidak ditemukan"))}, nil
	} else if err != nil {
		slog.Error("delete admin review failed")
		return api.DeleteAdminReview500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminReview204Response{}, nil
}

func blogReviewPaginationParams(page *api.PageQuery, perPage *api.PerPageQuery) (int, int) {
	pageValue, perPageValue := 1, 20
	if page != nil {
		pageValue = int(*page)
	}
	if perPage != nil {
		perPageValue = int(*perPage)
	}
	return pageValue, perPageValue
}

func blogReviewPageMeta(page, perPage, total, totalPages int) api.PageMeta {
	return api.PageMeta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

func blogPostStatusPointer(status *api.PostStatus) *string {
	if status == nil {
		return nil
	}
	value := string(*status)
	return &value
}

func blogPostSummaryResponse(post entity.BlogPost) api.BlogPostSummary {
	return api.BlogPostSummary{
		Id: post.ID, Slug: post.Slug, Title: post.Title, Excerpt: post.Excerpt,
		CoverImageUrl: post.CoverImageURL, PublishedAt: blogTimestamp(post.PublishedAt),
	}
}

func blogPostDetailResponse(post entity.BlogPost) api.BlogPostDetail {
	return api.BlogPostDetail{
		Id: post.ID, Slug: post.Slug, Title: post.Title, Excerpt: post.Excerpt,
		Content: post.Content, CoverImageUrl: post.CoverImageURL, AuthorName: post.AuthorName,
		PublishedAt: blogTimestamp(post.PublishedAt),
	}
}

func blogPostAdminResponse(post entity.BlogPost) api.PostAdmin {
	return api.PostAdmin{
		Id: post.ID, AuthorId: post.AuthorID, AuthorName: post.AuthorName,
		Slug: post.Slug, Title: post.Title, Excerpt: post.Excerpt, Content: post.Content,
		CoverImageUrl: post.CoverImageURL, Status: api.PostStatus(post.Status),
		PublishedAt: blogTimestamp(post.PublishedAt), CreatedAt: timezone.InGMT7(post.CreatedAt),
		UpdatedAt: timezone.InGMT7(post.UpdatedAt),
	}
}

func reviewPublicResponse(review entity.Review) api.Review {
	return api.Review{
		Id: review.ID, AuthorName: review.AuthorName, AuthorSchool: review.AuthorSchool,
		Rating: review.Rating, Content: review.Content, CreatedAt: timezone.InGMT7(review.CreatedAt),
	}
}

func reviewAdminResponse(review entity.Review) api.ReviewAdmin {
	return api.ReviewAdmin{
		Id: review.ID, UserId: review.UserID, AuthorName: review.AuthorName,
		AuthorSchool: review.AuthorSchool, Rating: review.Rating, Content: review.Content,
		IsPublished: review.IsPublished, CreatedAt: timezone.InGMT7(review.CreatedAt),
		UpdatedAt: timezone.InGMT7(review.UpdatedAt),
	}
}

func blogTimestamp(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	converted := timezone.InGMT7(*value)
	return &converted
}
