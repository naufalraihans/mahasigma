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
	ErrInvalidPackagePage  = errors.New("invalid package pagination")
	ErrInvalidPackageInput = errors.New("invalid package input")
)

type PackagesRepository interface {
	CountPublic(context.Context) (int, error)
	ListPublic(context.Context, int64, int64) ([]entity.PackageWithTryouts, error)
	GetPublicBySlug(context.Context, string) (entity.PackageWithTryouts, error)
	CountAdmin(context.Context, string) (int, error)
	ListAdmin(context.Context, string, int64, int64) ([]entity.Package, error)
	GetAdminByID(context.Context, int64) (entity.PackageWithTryouts, error)
	Create(context.Context, entity.Package) (entity.Package, error)
	Update(context.Context, int64, entity.PackageUpdate) (entity.Package, error)
	Delete(context.Context, int64) error
	ReplaceTryouts(context.Context, int64, []int64) error
}

type PackagePage struct {
	Packages   []entity.Package
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type PublicPackagePage struct {
	Packages   []entity.PackageWithTryouts
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type Packages struct {
	repository PackagesRepository
}

func NewPackages(repository PackagesRepository) *Packages {
	return &Packages{repository: repository}
}

func (s *Packages) ListPublic(ctx context.Context, page, perPage int) (PublicPackagePage, error) {
	limit, offset, err := packagePagination(page, perPage)
	if err != nil {
		return PublicPackagePage{}, err
	}
	total, err := s.repository.CountPublic(ctx)
	if err != nil {
		return PublicPackagePage{}, err
	}
	items, err := s.repository.ListPublic(ctx, limit, offset)
	if err != nil {
		return PublicPackagePage{}, err
	}
	return PublicPackagePage{Packages: items, Page: page, PerPage: perPage, Total: total, TotalPages: packageTotalPages(total, perPage)}, nil
}

func (s *Packages) GetPublic(ctx context.Context, slug string) (entity.PackageWithTryouts, error) {
	return s.repository.GetPublicBySlug(ctx, slug)
}

func (s *Packages) ListAdmin(ctx context.Context, status string, page, perPage int) (PackagePage, error) {
	limit, offset, err := packagePagination(page, perPage)
	if err != nil {
		return PackagePage{}, err
	}
	if status != "" && !validPackageStatus(status) {
		return PackagePage{}, ErrInvalidPackageInput
	}
	total, err := s.repository.CountAdmin(ctx, status)
	if err != nil {
		return PackagePage{}, err
	}
	items, err := s.repository.ListAdmin(ctx, status, limit, offset)
	if err != nil {
		return PackagePage{}, err
	}
	return PackagePage{Packages: items, Page: page, PerPage: perPage, Total: total, TotalPages: packageTotalPages(total, perPage)}, nil
}

func (s *Packages) GetAdmin(ctx context.Context, id int64) (entity.PackageWithTryouts, error) {
	if id <= 0 {
		return entity.PackageWithTryouts{}, repository.ErrPackageNotFound
	}
	return s.repository.GetAdminByID(ctx, id)
}

func (s *Packages) Create(ctx context.Context, item entity.Package) (entity.Package, error) {
	if !validPackage(item) {
		return entity.Package{}, ErrInvalidPackageInput
	}
	return s.repository.Create(ctx, item)
}

func (s *Packages) Update(ctx context.Context, id int64, update entity.PackageUpdate) (entity.Package, error) {
	if id <= 0 {
		return entity.Package{}, repository.ErrPackageNotFound
	}
	if !hasPackageUpdate(update) || !validPackageUpdate(update) {
		return entity.Package{}, ErrInvalidPackageInput
	}
	current, err := s.repository.GetAdminByID(ctx, id)
	if err != nil {
		return entity.Package{}, err
	}
	merged := current.Package
	if update.Slug != nil {
		merged.Slug = *update.Slug
	}
	if update.Name != nil {
		merged.Name = *update.Name
	}
	if update.DescriptionSet {
		merged.Description = update.Description
	}
	if update.Price != nil {
		merged.Price = *update.Price
	}
	if update.OriginalPriceSet {
		merged.OriginalPrice = update.OriginalPrice
	}
	if update.DurationDays != nil {
		merged.DurationDays = *update.DurationDays
	}
	if update.CoverImageURLSet {
		merged.CoverImageURL = update.CoverImageURL
	}
	if update.Status != nil {
		merged.Status = *update.Status
	}
	if !validPackage(merged) {
		return entity.Package{}, ErrInvalidPackageInput
	}
	return s.repository.Update(ctx, id, update)
}

func (s *Packages) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrPackageNotFound
	}
	return s.repository.Delete(ctx, id)
}

func (s *Packages) ReplaceTryouts(ctx context.Context, packageID int64, tryoutIDs []int64) (entity.PackageWithTryouts, error) {
	if packageID <= 0 {
		return entity.PackageWithTryouts{}, repository.ErrPackageNotFound
	}
	seen := make(map[int64]struct{}, len(tryoutIDs))
	for _, id := range tryoutIDs {
		if id <= 0 {
			return entity.PackageWithTryouts{}, ErrInvalidPackageInput
		}
		if _, exists := seen[id]; exists {
			return entity.PackageWithTryouts{}, ErrInvalidPackageInput
		}
		seen[id] = struct{}{}
	}
	if err := s.repository.ReplaceTryouts(ctx, packageID, tryoutIDs); err != nil {
		return entity.PackageWithTryouts{}, err
	}
	return s.GetAdmin(ctx, packageID)
}

func packagePagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidPackagePage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func packageTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func validPackageStatus(status string) bool {
	return status == "draft" || status == "active" || status == "archived"
}

func validPackage(item entity.Package) bool {
	return strings.TrimSpace(item.Slug) != "" && strings.TrimSpace(item.Name) != "" &&
		item.Price >= 0 && item.Price <= math.MaxInt32 && item.DurationDays >= 0 && item.DurationDays <= math.MaxInt32 &&
		(item.OriginalPrice == nil || (*item.OriginalPrice >= item.Price && *item.OriginalPrice <= math.MaxInt32)) &&
		validPackageStatus(item.Status)
}

func validPackageUpdate(update entity.PackageUpdate) bool {
	return (update.Slug == nil || strings.TrimSpace(*update.Slug) != "") &&
		(update.Name == nil || strings.TrimSpace(*update.Name) != "") &&
		(update.Price == nil || (*update.Price >= 0 && *update.Price <= math.MaxInt32)) &&
		(update.OriginalPrice == nil || (*update.OriginalPrice >= 0 && *update.OriginalPrice <= math.MaxInt32)) &&
		(update.DurationDays == nil || (*update.DurationDays >= 0 && *update.DurationDays <= math.MaxInt32)) &&
		(update.Status == nil || validPackageStatus(*update.Status))
}

func hasPackageUpdate(update entity.PackageUpdate) bool {
	return update.Slug != nil || update.Name != nil || update.DescriptionSet || update.Price != nil ||
		update.OriginalPriceSet || update.DurationDays != nil || update.CoverImageURLSet || update.Status != nil
}

var _ PackagesRepository = (*repository.Packages)(nil)
