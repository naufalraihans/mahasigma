package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

var (
	ErrInvalidUniversityPage  = errors.New("invalid university pagination")
	ErrInvalidUniversityInput = errors.New("invalid university input")
)

type UniversitiesRepository interface {
	CountPublic(context.Context, string, string) (int, error)
	ListPublic(context.Context, string, string, int64, int64) ([]entity.University, error)
	CountAdmin(context.Context, string) (int, error)
	ListAdmin(context.Context, string, int64, int64) ([]entity.University, error)
	GetPublicBySlug(context.Context, string) (entity.University, []entity.Major, error)
	GetAdminByID(context.Context, int64) (entity.University, []entity.Major, error)
	Create(context.Context, entity.University) (entity.University, error)
	Update(context.Context, int64, entity.UniversityUpdate) (entity.University, error)
	Delete(context.Context, int64) error
	CreateMajor(context.Context, int64, entity.Major) (entity.Major, error)
	UpdateMajor(context.Context, int64, entity.MajorUpdate) (entity.Major, error)
	DeleteMajor(context.Context, int64) error
}

type UniversityPage struct {
	Universities []entity.University
	Page         int
	PerPage      int
	Total        int
	TotalPages   int
}

type Universities struct {
	repository UniversitiesRepository
}

func NewUniversities(repository UniversitiesRepository) *Universities {
	return &Universities{repository: repository}
}

func (s *Universities) ListPublic(ctx context.Context, query, province string, page, perPage int) (UniversityPage, error) {
	limit, offset, err := universityPagination(page, perPage)
	if err != nil {
		return UniversityPage{}, err
	}
	query, province = strings.TrimSpace(query), strings.TrimSpace(province)
	total, err := s.repository.CountPublic(ctx, query, province)
	if err != nil {
		return UniversityPage{}, err
	}
	universities, err := s.repository.ListPublic(ctx, query, province, limit, offset)
	if err != nil {
		return UniversityPage{}, err
	}
	return UniversityPage{Universities: universities, Page: page, PerPage: perPage, Total: total, TotalPages: universityTotalPages(total, perPage)}, nil
}

func (s *Universities) GetPublic(ctx context.Context, slug string) (entity.UniversityWithMajors, error) {
	university, majors, err := s.repository.GetPublicBySlug(ctx, slug)
	return entity.UniversityWithMajors{University: university, Majors: majors}, err
}

func (s *Universities) ListAdmin(ctx context.Context, query string, page, perPage int) (UniversityPage, error) {
	limit, offset, err := universityPagination(page, perPage)
	if err != nil {
		return UniversityPage{}, err
	}
	query = strings.TrimSpace(query)
	total, err := s.repository.CountAdmin(ctx, query)
	if err != nil {
		return UniversityPage{}, err
	}
	universities, err := s.repository.ListAdmin(ctx, query, limit, offset)
	if err != nil {
		return UniversityPage{}, err
	}
	return UniversityPage{Universities: universities, Page: page, PerPage: perPage, Total: total, TotalPages: universityTotalPages(total, perPage)}, nil
}

func (s *Universities) GetAdmin(ctx context.Context, id int64) (entity.UniversityWithMajors, error) {
	if id <= 0 {
		return entity.UniversityWithMajors{}, repository.ErrUniversityNotFound
	}
	university, majors, err := s.repository.GetAdminByID(ctx, id)
	return entity.UniversityWithMajors{University: university, Majors: majors}, err
}

func (s *Universities) Create(ctx context.Context, university entity.University) (entity.UniversityWithMajors, error) {
	created, err := s.repository.Create(ctx, university)
	return entity.UniversityWithMajors{University: created, Majors: []entity.Major{}}, err
}

func (s *Universities) Update(ctx context.Context, id int64, update entity.UniversityUpdate) (entity.UniversityWithMajors, error) {
	if id <= 0 {
		return entity.UniversityWithMajors{}, repository.ErrUniversityNotFound
	}
	if !hasUniversityUpdate(update) {
		return entity.UniversityWithMajors{}, ErrInvalidUniversityInput
	}
	if _, err := s.repository.Update(ctx, id, update); err != nil {
		return entity.UniversityWithMajors{}, err
	}
	return s.GetAdmin(ctx, id)
}

func (s *Universities) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrUniversityNotFound
	}
	return s.repository.Delete(ctx, id)
}

func (s *Universities) CreateMajor(ctx context.Context, universityID int64, major entity.Major) (entity.Major, error) {
	if universityID <= 0 {
		return entity.Major{}, repository.ErrUniversityNotFound
	}
	if !validDegree(major.Degree) {
		return entity.Major{}, ErrInvalidUniversityInput
	}
	return s.repository.CreateMajor(ctx, universityID, major)
}

func (s *Universities) UpdateMajor(ctx context.Context, id int64, update entity.MajorUpdate) (entity.Major, error) {
	if id <= 0 {
		return entity.Major{}, repository.ErrUniversityNotFound
	}
	if !hasMajorUpdate(update) || (update.Degree != nil && !validDegree(*update.Degree)) {
		return entity.Major{}, ErrInvalidUniversityInput
	}
	return s.repository.UpdateMajor(ctx, id, update)
}

func (s *Universities) DeleteMajor(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrUniversityNotFound
	}
	return s.repository.DeleteMajor(ctx, id)
}

func universityPagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidUniversityPage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func universityTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func hasUniversityUpdate(update entity.UniversityUpdate) bool {
	return update.Slug != nil || update.Name != nil || update.ShortNameSet || update.CitySet || update.ProvinceSet || update.LogoURLSet || update.WebsiteURLSet || update.DescriptionSet
}

func hasMajorUpdate(update entity.MajorUpdate) bool {
	return update.Name != nil || update.Degree != nil || update.DescriptionSet || update.PassingGradeSet
}

func validDegree(degree string) bool {
	return degree == "S1" || degree == "D3" || degree == "D4"
}

var _ UniversitiesRepository = (*repository.Universities)(nil)
