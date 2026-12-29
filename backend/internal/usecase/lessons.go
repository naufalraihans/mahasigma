package usecase

import (
	"context"
	"errors"
	"math"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/sanitize"
)

var (
	ErrInvalidLessonPage  = errors.New("invalid lesson pagination")
	ErrInvalidLessonInput = errors.New("invalid lesson input")
)

type LessonsRepository interface {
	ListCategories(context.Context, int64, int64) ([]entity.LessonCategory, error)
	CountCategories(context.Context) (int, error)
	GetCategory(context.Context, int64) (entity.LessonCategory, error)
	CreateCategory(context.Context, string, string, *string, int) (entity.LessonCategory, error)
	UpdateCategory(context.Context, int64, *string, *string, bool, *string, *int) (entity.LessonCategory, error)
	DeleteCategory(context.Context, int64) error
	ListSubtests(context.Context, *int64, int64, int64) ([]entity.LessonSubtest, error)
	CountSubtests(context.Context, *int64) (int, error)
	GetSubtest(context.Context, int64) (entity.LessonSubtest, error)
	CreateSubtest(context.Context, int64, string, string, *string, int) (entity.LessonSubtest, error)
	UpdateSubtest(context.Context, int64, *int64, *string, *string, bool, *string, *int) (entity.LessonSubtest, error)
	DeleteSubtest(context.Context, int64) error
	ListChapters(context.Context, *int64, int64, int64) ([]entity.LessonChapter, error)
	CountChapters(context.Context, *int64) (int, error)
	GetChapter(context.Context, int64) (entity.LessonChapter, error)
	CreateChapter(context.Context, int64, string, string, string, int, bool) (entity.LessonChapter, error)
	UpdateChapter(context.Context, int64, *int64, *string, *string, *string, *int, *bool) (entity.LessonChapter, error)
	DeleteChapter(context.Context, int64) error
	PublicCategories(context.Context) ([]entity.LessonCategory, error)
	PublicSubtests(context.Context, string) ([]entity.LessonSubtest, error)
	PublicChapters(context.Context, string, string) ([]entity.LessonChapter, error)
	PublicChapter(context.Context, string, string, string) (entity.LessonChapterDetail, error)
}

type LessonCategoryPage struct {
	Categories []entity.LessonCategory
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type LessonSubtestPage struct {
	Subtests   []entity.LessonSubtest
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type LessonChapterPage struct {
	Chapters   []entity.LessonChapter
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type LessonCategoryUpdate struct {
	Slug           *string
	Name           *string
	DescriptionSet bool
	Description    *string
	OrderIndex     *int
}

type LessonSubtestUpdate struct {
	CategoryID     *int64
	Slug           *string
	Name           *string
	DescriptionSet bool
	Description    *string
	OrderIndex     *int
}

type LessonChapterUpdate struct {
	SubtestID   *int64
	Slug        *string
	Title       *string
	Content     *string
	OrderIndex  *int
	IsPublished *bool
}

type Lessons struct {
	repository LessonsRepository
}

func NewLessons(repository LessonsRepository) *Lessons {
	return &Lessons{repository: repository}
}

func (s *Lessons) ListAdminCategories(ctx context.Context, page, perPage int) (LessonCategoryPage, error) {
	limit, offset, err := lessonPagination(page, perPage)
	if err != nil {
		return LessonCategoryPage{}, err
	}
	total, err := s.repository.CountCategories(ctx)
	if err != nil {
		return LessonCategoryPage{}, err
	}
	categories, err := s.repository.ListCategories(ctx, limit, offset)
	if err != nil {
		return LessonCategoryPage{}, err
	}
	return LessonCategoryPage{Categories: categories, Page: page, PerPage: perPage, Total: total, TotalPages: lessonTotalPages(total, perPage)}, nil
}

func (s *Lessons) CreateCategory(ctx context.Context, slug, name string, description *string, orderIndex int) (entity.LessonCategory, error) {
	return s.repository.CreateCategory(ctx, slug, name, description, orderIndex)
}

func (s *Lessons) GetAdminCategory(ctx context.Context, id int64) (entity.LessonCategory, error) {
	if id <= 0 {
		return entity.LessonCategory{}, repository.ErrLessonNotFound
	}
	return s.repository.GetCategory(ctx, id)
}

func (s *Lessons) UpdateCategory(ctx context.Context, id int64, update LessonCategoryUpdate) (entity.LessonCategory, error) {
	if id <= 0 {
		return entity.LessonCategory{}, repository.ErrLessonNotFound
	}
	if !hasLessonCategoryUpdate(update) {
		return entity.LessonCategory{}, ErrInvalidLessonInput
	}
	return s.repository.UpdateCategory(ctx, id, update.Slug, update.Name, update.DescriptionSet, update.Description, update.OrderIndex)
}

func (s *Lessons) DeleteCategory(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrLessonNotFound
	}
	return s.repository.DeleteCategory(ctx, id)
}

func (s *Lessons) ListAdminSubtests(ctx context.Context, categoryID *int64, page, perPage int) (LessonSubtestPage, error) {
	limit, offset, err := lessonPagination(page, perPage)
	if err != nil {
		return LessonSubtestPage{}, ErrInvalidLessonPage
	}
	total, err := s.repository.CountSubtests(ctx, categoryID)
	if err != nil {
		return LessonSubtestPage{}, err
	}
	subtests, err := s.repository.ListSubtests(ctx, categoryID, limit, offset)
	if err != nil {
		return LessonSubtestPage{}, err
	}
	return LessonSubtestPage{Subtests: subtests, Page: page, PerPage: perPage, Total: total, TotalPages: lessonTotalPages(total, perPage)}, nil
}

func (s *Lessons) GetAdminSubtest(ctx context.Context, id int64) (entity.LessonSubtest, error) {
	if id <= 0 {
		return entity.LessonSubtest{}, repository.ErrLessonNotFound
	}
	return s.repository.GetSubtest(ctx, id)
}

func (s *Lessons) CreateSubtest(ctx context.Context, categoryID int64, slug, name string, description *string, orderIndex int) (entity.LessonSubtest, error) {
	return s.repository.CreateSubtest(ctx, categoryID, slug, name, description, orderIndex)
}

func (s *Lessons) UpdateSubtest(ctx context.Context, id int64, update LessonSubtestUpdate) (entity.LessonSubtest, error) {
	if id <= 0 {
		return entity.LessonSubtest{}, repository.ErrLessonNotFound
	}
	if !hasLessonSubtestUpdate(update) {
		return entity.LessonSubtest{}, ErrInvalidLessonInput
	}
	return s.repository.UpdateSubtest(ctx, id, update.CategoryID, update.Slug, update.Name, update.DescriptionSet, update.Description, update.OrderIndex)
}

func (s *Lessons) DeleteSubtest(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrLessonNotFound
	}
	return s.repository.DeleteSubtest(ctx, id)
}

func (s *Lessons) ListAdminChapters(ctx context.Context, subtestID *int64, page, perPage int) (LessonChapterPage, error) {
	limit, offset, err := lessonPagination(page, perPage)
	if err != nil {
		return LessonChapterPage{}, ErrInvalidLessonPage
	}
	total, err := s.repository.CountChapters(ctx, subtestID)
	if err != nil {
		return LessonChapterPage{}, err
	}
	chapters, err := s.repository.ListChapters(ctx, subtestID, limit, offset)
	if err != nil {
		return LessonChapterPage{}, err
	}
	return LessonChapterPage{Chapters: chapters, Page: page, PerPage: perPage, Total: total, TotalPages: lessonTotalPages(total, perPage)}, nil
}

func (s *Lessons) GetAdminChapter(ctx context.Context, id int64) (entity.LessonChapter, error) {
	if id <= 0 {
		return entity.LessonChapter{}, repository.ErrLessonNotFound
	}
	return s.repository.GetChapter(ctx, id)
}

func (s *Lessons) CreateChapter(ctx context.Context, subtestID int64, slug, title, content string, orderIndex int, isPublished bool) (entity.LessonChapter, error) {
	return s.repository.CreateChapter(ctx, subtestID, slug, title, sanitize.ChapterHTML(content), orderIndex, isPublished)
}

func (s *Lessons) UpdateChapter(ctx context.Context, id int64, update LessonChapterUpdate) (entity.LessonChapter, error) {
	if id <= 0 {
		return entity.LessonChapter{}, repository.ErrLessonNotFound
	}
	if !hasLessonChapterUpdate(update) {
		return entity.LessonChapter{}, ErrInvalidLessonInput
	}
	if update.Content != nil {
		sanitized := sanitize.ChapterHTML(*update.Content)
		update.Content = &sanitized
	}
	return s.repository.UpdateChapter(ctx, id, update.SubtestID, update.Slug, update.Title, update.Content, update.OrderIndex, update.IsPublished)
}

func (s *Lessons) DeleteChapter(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrLessonNotFound
	}
	return s.repository.DeleteChapter(ctx, id)
}

func (s *Lessons) PublicCategories(ctx context.Context) ([]entity.LessonCategory, error) {
	return s.repository.PublicCategories(ctx)
}

func (s *Lessons) PublicSubtests(ctx context.Context, categorySlug string) ([]entity.LessonSubtest, error) {
	return s.repository.PublicSubtests(ctx, categorySlug)
}

func (s *Lessons) PublicChapters(ctx context.Context, categorySlug, subtestSlug string) ([]entity.LessonChapter, error) {
	return s.repository.PublicChapters(ctx, categorySlug, subtestSlug)
}

func (s *Lessons) PublicChapter(ctx context.Context, categorySlug, subtestSlug, chapterSlug string) (entity.LessonChapterDetail, error) {
	return s.repository.PublicChapter(ctx, categorySlug, subtestSlug, chapterSlug)
}

func lessonPagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidLessonPage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func lessonTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func hasLessonCategoryUpdate(update LessonCategoryUpdate) bool {
	return update.Slug != nil || update.Name != nil || update.DescriptionSet || update.OrderIndex != nil
}

func hasLessonSubtestUpdate(update LessonSubtestUpdate) bool {
	return update.CategoryID != nil || update.Slug != nil || update.Name != nil || update.DescriptionSet || update.OrderIndex != nil
}

func hasLessonChapterUpdate(update LessonChapterUpdate) bool {
	return update.SubtestID != nil || update.Slug != nil || update.Title != nil || update.Content != nil || update.OrderIndex != nil || update.IsPublished != nil
}

var _ LessonsRepository = (*repository.Lessons)(nil)
