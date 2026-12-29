package handler

import (
	"context"
	"errors"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

type LessonsService interface {
	ListAdminCategories(context.Context, int, int) (usecase.LessonCategoryPage, error)
	GetAdminCategory(context.Context, int64) (entity.LessonCategory, error)
	CreateCategory(context.Context, string, string, *string, int) (entity.LessonCategory, error)
	UpdateCategory(context.Context, int64, usecase.LessonCategoryUpdate) (entity.LessonCategory, error)
	DeleteCategory(context.Context, int64) error
	ListAdminSubtests(context.Context, *int64, int, int) (usecase.LessonSubtestPage, error)
	GetAdminSubtest(context.Context, int64) (entity.LessonSubtest, error)
	CreateSubtest(context.Context, int64, string, string, *string, int) (entity.LessonSubtest, error)
	UpdateSubtest(context.Context, int64, usecase.LessonSubtestUpdate) (entity.LessonSubtest, error)
	DeleteSubtest(context.Context, int64) error
	ListAdminChapters(context.Context, *int64, int, int) (usecase.LessonChapterPage, error)
	GetAdminChapter(context.Context, int64) (entity.LessonChapter, error)
	CreateChapter(context.Context, int64, string, string, string, int, bool) (entity.LessonChapter, error)
	UpdateChapter(context.Context, int64, usecase.LessonChapterUpdate) (entity.LessonChapter, error)
	DeleteChapter(context.Context, int64) error
	PublicCategories(context.Context) ([]entity.LessonCategory, error)
	PublicSubtests(context.Context, string) ([]entity.LessonSubtest, error)
	PublicChapters(context.Context, string, string) ([]entity.LessonChapter, error)
	PublicChapter(context.Context, string, string, string) (entity.LessonChapterDetail, error)
}

type LessonsHandler struct {
	service LessonsService
}

func NewLessonsHandler(service LessonsService) *LessonsHandler {
	return &LessonsHandler{service: service}
}

func (h *LessonsHandler) ListLessonCategories(ctx context.Context, _ api.ListLessonCategoriesRequestObject) (api.ListLessonCategoriesResponseObject, error) {
	categories, err := h.service.PublicCategories(ctx)
	if err != nil {
		return api.ListLessonCategories500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.LessonCategory, 0, len(categories))
	for _, category := range categories {
		data = append(data, lessonCategoryPublicResponse(category))
	}
	return api.ListLessonCategories200JSONResponse(api.LessonCategoryList{Data: data}), nil
}

func (h *LessonsHandler) ListLessonSubtests(ctx context.Context, request api.ListLessonSubtestsRequestObject) (api.ListLessonSubtestsResponseObject, error) {
	subtests, err := h.service.PublicSubtests(ctx, request.Category)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.ListLessonSubtests404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori lessons tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.ListLessonSubtests500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.LessonSubtest, 0, len(subtests))
	for _, subtest := range subtests {
		data = append(data, lessonSubtestPublicResponse(subtest))
	}
	return api.ListLessonSubtests200JSONResponse(api.LessonSubtestList{Data: data}), nil
}

func (h *LessonsHandler) ListLessonChapters(ctx context.Context, request api.ListLessonChaptersRequestObject) (api.ListLessonChaptersResponseObject, error) {
	chapters, err := h.service.PublicChapters(ctx, request.Category, request.Subtest)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.ListLessonChapters404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori atau subtes lessons tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.ListLessonChapters500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.LessonChapterSummary, 0, len(chapters))
	for _, chapter := range chapters {
		data = append(data, api.LessonChapterSummary{Id: chapter.ID, Slug: chapter.Slug, Title: chapter.Title, OrderIndex: chapter.OrderIndex})
	}
	return api.ListLessonChapters200JSONResponse(api.LessonChapterSummaryList{Data: data}), nil
}

func (h *LessonsHandler) GetLessonChapter(ctx context.Context, request api.GetLessonChapterRequestObject) (api.GetLessonChapterResponseObject, error) {
	detail, err := h.service.PublicChapter(ctx, request.Category, request.Subtest, request.Chapter)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.GetLessonChapter404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Chapter lessons tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.GetLessonChapter500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	chapter := detail.Chapter
	return api.GetLessonChapter200JSONResponse(api.LessonChapterDetail{
		Id:         chapter.ID,
		Slug:       chapter.Slug,
		Title:      chapter.Title,
		Content:    chapter.Content,
		OrderIndex: chapter.OrderIndex,
		Subtest:    api.LessonSubtestRef{Id: detail.Subtest.ID, Slug: detail.Subtest.Slug, Name: detail.Subtest.Name},
		Category:   api.LessonCategoryRef{Id: detail.Category.ID, Slug: detail.Category.Slug, Name: detail.Category.Name},
	}), nil
}

func (h *LessonsHandler) ListAdminLessonCategories(ctx context.Context, request api.ListAdminLessonCategoriesRequestObject) (api.ListAdminLessonCategoriesResponseObject, error) {
	page, perPage := lessonPaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListAdminCategories(ctx, page, perPage)
	if errors.Is(err, usecase.ErrInvalidLessonPage) {
		return api.ListAdminLessonCategories422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		return api.ListAdminLessonCategories500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.LessonCategoryAdmin, 0, len(result.Categories))
	for _, category := range result.Categories {
		data = append(data, lessonCategoryAdminResponse(category))
	}
	return api.ListAdminLessonCategories200JSONResponse(api.LessonCategoryAdminPage{Data: data, Meta: lessonPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *LessonsHandler) CreateAdminLessonCategory(ctx context.Context, request api.CreateAdminLessonCategoryRequestObject) (api.CreateAdminLessonCategoryResponseObject, error) {
	if request.Body == nil || !lessonBodyHas(ctx, "slug", "name", "order_index") {
		return api.CreateAdminLessonCategory422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "slug, name, dan order_index wajib diisi"))}, nil
	}
	created, err := h.service.CreateCategory(ctx, request.Body.Slug, request.Body.Name, request.Body.Description, request.Body.OrderIndex)
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.CreateAdminLessonCategory422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data kategori tidak valid"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.CreateAdminLessonCategory409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug kategori sudah digunakan"))}, nil
	}
	if err != nil {
		return api.CreateAdminLessonCategory500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminLessonCategory201JSONResponse(lessonCategoryAdminResponse(created)), nil
}

func (h *LessonsHandler) GetAdminLessonCategory(ctx context.Context, request api.GetAdminLessonCategoryRequestObject) (api.GetAdminLessonCategoryResponseObject, error) {
	category, err := h.service.GetAdminCategory(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.GetAdminLessonCategory404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori lessons tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.GetAdminLessonCategory500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminLessonCategory200JSONResponse(lessonCategoryAdminResponse(category)), nil
}

func (h *LessonsHandler) UpdateAdminLessonCategory(ctx context.Context, request api.UpdateAdminLessonCategoryRequestObject) (api.UpdateAdminLessonCategoryResponseObject, error) {
	if request.Body == nil || !lessonBodyHasAny(ctx) {
		return api.UpdateAdminLessonCategory422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := lessonBodyFields(ctx)
	updated, err := h.service.UpdateCategory(ctx, request.Id, usecase.LessonCategoryUpdate{
		Slug:           request.Body.Slug,
		Name:           request.Body.Name,
		DescriptionSet: fields["description"],
		Description:    request.Body.Description,
		OrderIndex:     request.Body.OrderIndex,
	})
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.UpdateAdminLessonCategory404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.UpdateAdminLessonCategory409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug kategori sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.UpdateAdminLessonCategory422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update kategori tidak valid"))}, nil
	}
	if err != nil {
		return api.UpdateAdminLessonCategory500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminLessonCategory200JSONResponse(lessonCategoryAdminResponse(updated)), nil
}

func (h *LessonsHandler) DeleteAdminLessonCategory(ctx context.Context, request api.DeleteAdminLessonCategoryRequestObject) (api.DeleteAdminLessonCategoryResponseObject, error) {
	err := h.service.DeleteCategory(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.DeleteAdminLessonCategory404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.DeleteAdminLessonCategory409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Kategori masih memiliki subtes"))}, nil
	}
	if err != nil {
		return api.DeleteAdminLessonCategory500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminLessonCategory204Response{}, nil
}

func (h *LessonsHandler) ListAdminSubtests(ctx context.Context, request api.ListAdminSubtestsRequestObject) (api.ListAdminSubtestsResponseObject, error) {
	page, perPage := lessonPaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListAdminSubtests(ctx, request.Params.CategoryId, page, perPage)
	if errors.Is(err, usecase.ErrInvalidLessonPage) {
		return api.ListAdminSubtests422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination atau category_id tidak valid"))}, nil
	}
	if err != nil {
		return api.ListAdminSubtests500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.LessonSubtestAdmin, 0, len(result.Subtests))
	for _, subtest := range result.Subtests {
		data = append(data, lessonSubtestAdminResponse(subtest))
	}
	return api.ListAdminSubtests200JSONResponse(api.LessonSubtestAdminPage{Data: data, Meta: lessonPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *LessonsHandler) GetAdminSubtest(ctx context.Context, request api.GetAdminSubtestRequestObject) (api.GetAdminSubtestResponseObject, error) {
	subtest, err := h.service.GetAdminSubtest(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.GetAdminSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Subtes tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.GetAdminSubtest500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminSubtest200JSONResponse(lessonSubtestAdminResponse(subtest)), nil
}

func (h *LessonsHandler) CreateAdminSubtest(ctx context.Context, request api.CreateAdminSubtestRequestObject) (api.CreateAdminSubtestResponseObject, error) {
	if request.Body == nil || !lessonBodyHas(ctx, "category_id", "slug", "name", "order_index") {
		return api.CreateAdminSubtest422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "category_id, slug, name, dan order_index wajib diisi"))}, nil
	}
	created, err := h.service.CreateSubtest(ctx, request.Body.CategoryId, request.Body.Slug, request.Body.Name, request.Body.Description, request.Body.OrderIndex)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.CreateAdminSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kategori lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.CreateAdminSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug subtes sudah digunakan dalam kategori"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.CreateAdminSubtest422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data subtes tidak valid"))}, nil
	}
	if err != nil {
		return api.CreateAdminSubtest500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminSubtest201JSONResponse(lessonSubtestAdminResponse(created)), nil
}

func (h *LessonsHandler) UpdateAdminSubtest(ctx context.Context, request api.UpdateAdminSubtestRequestObject) (api.UpdateAdminSubtestResponseObject, error) {
	if request.Body == nil || !lessonBodyHasAny(ctx) {
		return api.UpdateAdminSubtest422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := lessonBodyFields(ctx)
	updated, err := h.service.UpdateSubtest(ctx, request.Id, usecase.LessonSubtestUpdate{
		CategoryID:     request.Body.CategoryId,
		Slug:           request.Body.Slug,
		Name:           request.Body.Name,
		DescriptionSet: fields["description"],
		Description:    request.Body.Description,
		OrderIndex:     request.Body.OrderIndex,
	})
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.UpdateAdminSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Subtes atau kategori lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.UpdateAdminSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug subtes sudah digunakan dalam kategori"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.UpdateAdminSubtest422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update subtes tidak valid"))}, nil
	}
	if err != nil {
		return api.UpdateAdminSubtest500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminSubtest200JSONResponse(lessonSubtestAdminResponse(updated)), nil
}

func (h *LessonsHandler) DeleteAdminSubtest(ctx context.Context, request api.DeleteAdminSubtestRequestObject) (api.DeleteAdminSubtestResponseObject, error) {
	err := h.service.DeleteSubtest(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.DeleteAdminSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Subtes tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.DeleteAdminSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Subtes masih memiliki chapter"))}, nil
	}
	if err != nil {
		return api.DeleteAdminSubtest500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminSubtest204Response{}, nil
}

func (h *LessonsHandler) ListAdminChapters(ctx context.Context, request api.ListAdminChaptersRequestObject) (api.ListAdminChaptersResponseObject, error) {
	page, perPage := lessonPaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListAdminChapters(ctx, request.Params.SubtestId, page, perPage)
	if errors.Is(err, usecase.ErrInvalidLessonPage) {
		return api.ListAdminChapters422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination atau subtest_id tidak valid"))}, nil
	}
	if err != nil {
		return api.ListAdminChapters500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.ChapterAdmin, 0, len(result.Chapters))
	for _, chapter := range result.Chapters {
		data = append(data, lessonChapterAdminResponse(chapter))
	}
	return api.ListAdminChapters200JSONResponse(api.ChapterAdminPage{Data: data, Meta: lessonPageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *LessonsHandler) GetAdminChapter(ctx context.Context, request api.GetAdminChapterRequestObject) (api.GetAdminChapterResponseObject, error) {
	chapter, err := h.service.GetAdminChapter(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.GetAdminChapter404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Chapter tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.GetAdminChapter500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminChapter200JSONResponse(lessonChapterAdminResponse(chapter)), nil
}

func (h *LessonsHandler) CreateAdminChapter(ctx context.Context, request api.CreateAdminChapterRequestObject) (api.CreateAdminChapterResponseObject, error) {
	if request.Body == nil || !lessonBodyHas(ctx, "subtest_id", "slug", "title", "content", "order_index", "is_published") {
		return api.CreateAdminChapter422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Semua field chapter wajib diisi"))}, nil
	}
	created, err := h.service.CreateChapter(ctx, request.Body.SubtestId, request.Body.Slug, request.Body.Title, request.Body.Content, request.Body.OrderIndex, request.Body.IsPublished)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.CreateAdminChapter404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Subtes lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.CreateAdminChapter409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug chapter sudah digunakan dalam subtes"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.CreateAdminChapter422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data chapter tidak valid"))}, nil
	}
	if err != nil {
		return api.CreateAdminChapter500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminChapter201JSONResponse(lessonChapterAdminResponse(created)), nil
}

func (h *LessonsHandler) UpdateAdminChapter(ctx context.Context, request api.UpdateAdminChapterRequestObject) (api.UpdateAdminChapterResponseObject, error) {
	if request.Body == nil || !lessonBodyHasAny(ctx) {
		return api.UpdateAdminChapter422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	updated, err := h.service.UpdateChapter(ctx, request.Id, usecase.LessonChapterUpdate{
		SubtestID:   request.Body.SubtestId,
		Slug:        request.Body.Slug,
		Title:       request.Body.Title,
		Content:     request.Body.Content,
		OrderIndex:  request.Body.OrderIndex,
		IsPublished: request.Body.IsPublished,
	})
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.UpdateAdminChapter404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Chapter atau subtes lessons tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrLessonConflict) {
		return api.UpdateAdminChapter409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug chapter sudah digunakan dalam subtes"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidLessonInput) {
		return api.UpdateAdminChapter422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update chapter tidak valid"))}, nil
	}
	if err != nil {
		return api.UpdateAdminChapter500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminChapter200JSONResponse(lessonChapterAdminResponse(updated)), nil
}

func (h *LessonsHandler) DeleteAdminChapter(ctx context.Context, request api.DeleteAdminChapterRequestObject) (api.DeleteAdminChapterResponseObject, error) {
	err := h.service.DeleteChapter(ctx, request.Id)
	if errors.Is(err, repository.ErrLessonNotFound) {
		return api.DeleteAdminChapter404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Chapter tidak ditemukan"))}, nil
	}
	if err != nil {
		return api.DeleteAdminChapter500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminChapter204Response{}, nil
}

func lessonPaginationParams(page *api.PageQuery, perPage *api.PerPageQuery) (int, int) {
	pageValue, perPageValue := 1, 20
	if page != nil {
		pageValue = int(*page)
	}
	if perPage != nil {
		perPageValue = int(*perPage)
	}
	return pageValue, perPageValue
}

func lessonPageMeta(page, perPage, total, totalPages int) api.PageMeta {
	return api.PageMeta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

func lessonCategoryPublicResponse(category entity.LessonCategory) api.LessonCategory {
	return api.LessonCategory{Id: category.ID, Slug: category.Slug, Name: category.Name, Description: category.Description, OrderIndex: category.OrderIndex}
}

func lessonSubtestPublicResponse(subtest entity.LessonSubtest) api.LessonSubtest {
	return api.LessonSubtest{Id: subtest.ID, Slug: subtest.Slug, Name: subtest.Name, Description: subtest.Description, OrderIndex: subtest.OrderIndex}
}

func lessonCategoryAdminResponse(category entity.LessonCategory) api.LessonCategoryAdmin {
	return api.LessonCategoryAdmin{
		Id: category.ID, Slug: category.Slug, Name: category.Name, Description: category.Description, OrderIndex: category.OrderIndex,
		CreatedAt: timezone.InGMT7(category.CreatedAt), UpdatedAt: timezone.InGMT7(category.UpdatedAt),
	}
}

func lessonSubtestAdminResponse(subtest entity.LessonSubtest) api.LessonSubtestAdmin {
	return api.LessonSubtestAdmin{
		Id: subtest.ID, CategoryId: subtest.CategoryID, Slug: subtest.Slug, Name: subtest.Name, Description: subtest.Description, OrderIndex: subtest.OrderIndex,
		CreatedAt: timezone.InGMT7(subtest.CreatedAt), UpdatedAt: timezone.InGMT7(subtest.UpdatedAt),
	}
}

func lessonChapterAdminResponse(chapter entity.LessonChapter) api.ChapterAdmin {
	return api.ChapterAdmin{
		Id: chapter.ID, SubtestId: chapter.SubtestID, Slug: chapter.Slug, Title: chapter.Title, Content: chapter.Content,
		OrderIndex: chapter.OrderIndex, IsPublished: chapter.IsPublished,
		CreatedAt: timezone.InGMT7(chapter.CreatedAt), UpdatedAt: timezone.InGMT7(chapter.UpdatedAt),
	}
}

var _ LessonsService = (*usecase.Lessons)(nil)
