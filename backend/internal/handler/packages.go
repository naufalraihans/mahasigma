package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/upload"
	"mahasigma/backend/internal/usecase"
)

type PackagesService interface {
	ListPublic(context.Context, int, int) (usecase.PublicPackagePage, error)
	GetPublic(context.Context, string) (entity.PackageWithTryouts, error)
	ListAdmin(context.Context, string, int, int) (usecase.PackagePage, error)
	GetAdmin(context.Context, int64) (entity.PackageWithTryouts, error)
	Create(context.Context, entity.Package) (entity.Package, error)
	Update(context.Context, int64, entity.PackageUpdate) (entity.Package, error)
	Delete(context.Context, int64) error
	ReplaceTryouts(context.Context, int64, []int64) (entity.PackageWithTryouts, error)
}

type PackagesHandler struct {
	service PackagesService
	uploads *upload.Store
}

func NewPackagesHandler(service PackagesService, uploads *upload.Store) *PackagesHandler {
	return &PackagesHandler{service: service, uploads: uploads}
}

func (h *PackagesHandler) ListPackages(ctx context.Context, request api.ListPackagesRequestObject) (api.ListPackagesResponseObject, error) {
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListPublic(ctx, page, perPage)
	if errors.Is(err, usecase.ErrInvalidPackagePage) {
		return api.ListPackages422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list public packages failed")
		return api.ListPackages500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.Package, 0, len(result.Packages))
	for _, item := range result.Packages {
		data = append(data, publicPackageResponse(item.Package, item.TryoutCount))
	}
	return api.ListPackages200JSONResponse(api.PackagePage{Data: data, Meta: packagePageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *PackagesHandler) GetPackage(ctx context.Context, request api.GetPackageRequestObject) (api.GetPackageResponseObject, error) {
	item, err := h.service.GetPublic(ctx, request.Slug)
	if errors.Is(err, repository.ErrPackageNotFound) {
		return api.GetPackage404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get public package failed")
		return api.GetPackage500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetPackage200JSONResponse(publicPackageDetailResponse(item)), nil
}

func (h *PackagesHandler) ListAdminPackages(ctx context.Context, request api.ListAdminPackagesRequestObject) (api.ListAdminPackagesResponseObject, error) {
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	result, err := h.service.ListAdmin(ctx, status, page, perPage)
	if errors.Is(err, usecase.ErrInvalidPackagePage) || errors.Is(err, usecase.ErrInvalidPackageInput) {
		return api.ListAdminPackages422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("status", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin packages failed")
		return api.ListAdminPackages500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.PackageAdmin, 0, len(result.Packages))
	for _, item := range result.Packages {
		data = append(data, packageAdminResponse(item))
	}
	return api.ListAdminPackages200JSONResponse(api.PackageAdminPage{Data: data, Meta: packagePageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *PackagesHandler) CreateAdminPackage(ctx context.Context, request api.CreateAdminPackageRequestObject) (api.CreateAdminPackageResponseObject, error) {
	if request.Body == nil || !packageBodyHas(ctx, "slug", "name", "price", "duration_days", "status") {
		return api.CreateAdminPackage422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "slug, name, price, duration_days, dan status wajib diisi"))}, nil
	}
	input := request.Body
	created, err := h.service.Create(ctx, entity.Package{
		Slug: input.Slug, Name: input.Name, Description: input.Description,
		Price: input.Price, OriginalPrice: input.OriginalPrice, DurationDays: input.DurationDays,
		CoverImageURL: input.CoverImageUrl, Status: string(input.Status),
	})
	if errors.Is(err, repository.ErrPackageConflict) {
		return api.CreateAdminPackage409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug paket sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidPackageInput) || errors.Is(err, repository.ErrPackageInvalid) {
		return api.CreateAdminPackage422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Data paket tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("create admin package failed")
		return api.CreateAdminPackage500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminPackage201JSONResponse(packageAdminResponse(created)), nil
}

func (h *PackagesHandler) GetAdminPackage(ctx context.Context, request api.GetAdminPackageRequestObject) (api.GetAdminPackageResponseObject, error) {
	item, err := h.service.GetAdmin(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrPackageNotFound) {
		return api.GetAdminPackage404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get admin package failed")
		return api.GetAdminPackage500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminPackage200JSONResponse(packageAdminDetailResponse(item)), nil
}

func (h *PackagesHandler) UpdateAdminPackage(ctx context.Context, request api.UpdateAdminPackageRequestObject) (api.UpdateAdminPackageResponseObject, error) {
	if request.Body == nil || !packageBodyHasAny(ctx) {
		return api.UpdateAdminPackage422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := packageBodyFields(ctx)
	updated, err := h.service.Update(ctx, int64(request.Id), entity.PackageUpdate{
		Slug: request.Body.Slug, Name: request.Body.Name,
		DescriptionSet: fields["description"], Description: request.Body.Description,
		Price:            request.Body.Price,
		OriginalPriceSet: fields["original_price"], OriginalPrice: request.Body.OriginalPrice,
		DurationDays:     request.Body.DurationDays,
		CoverImageURLSet: fields["cover_image_url"], CoverImageURL: request.Body.CoverImageUrl,
		Status: packageStatusPointer(request.Body.Status),
	})
	if errors.Is(err, repository.ErrPackageNotFound) {
		return api.UpdateAdminPackage404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrPackageConflict) {
		return api.UpdateAdminPackage409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug paket sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidPackageInput) || errors.Is(err, repository.ErrPackageInvalid) {
		return api.UpdateAdminPackage422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update paket tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin package failed")
		return api.UpdateAdminPackage500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminPackage200JSONResponse(packageAdminResponse(updated)), nil
}

func (h *PackagesHandler) DeleteAdminPackage(ctx context.Context, request api.DeleteAdminPackageRequestObject) (api.DeleteAdminPackageResponseObject, error) {
	err := h.service.Delete(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrPackageNotFound) {
		return api.DeleteAdminPackage404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrPackageConflict) {
		return api.DeleteAdminPackage409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Paket masih digunakan order atau entitlement"))}, nil
	}
	if err != nil {
		slog.Error("delete admin package failed")
		return api.DeleteAdminPackage500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminPackage204Response{}, nil
}

func (h *PackagesHandler) SetAdminPackageTryouts(ctx context.Context, request api.SetAdminPackageTryoutsRequestObject) (api.SetAdminPackageTryoutsResponseObject, error) {
	if request.Body == nil || !packageBodyHas(ctx, "tryout_ids") {
		return api.SetAdminPackageTryouts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("tryout_ids", "tryout_ids wajib diisi"))}, nil
	}
	item, err := h.service.ReplaceTryouts(ctx, int64(request.Id), request.Body.TryoutIds)
	if errors.Is(err, repository.ErrPackageNotFound) {
		return api.SetAdminPackageTryouts404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidPackageInput) || errors.Is(err, repository.ErrPackageInvalid) || errors.Is(err, repository.ErrPackageConflict) {
		return api.SetAdminPackageTryouts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("tryout_ids", "ID tryout duplikat atau tidak dikenal"))}, nil
	}
	if err != nil {
		slog.Error("replace admin package tryouts failed")
		return api.SetAdminPackageTryouts500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.SetAdminPackageTryouts200JSONResponse(packageAdminDetailResponse(item)), nil
}

func (h *PackagesHandler) UploadAdminFile(_ context.Context, request api.UploadAdminFileRequestObject) (api.UploadAdminFileResponseObject, error) {
	if request.Body == nil || h.uploads == nil {
		return api.UploadAdminFile422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("file", "File gambar tidak valid"))}, nil
	}
	content, err := readUploadPart(request.Body)
	if err != nil {
		return api.UploadAdminFile422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("file", "File wajib berupa JPEG, PNG, atau WebP dengan ukuran maksimal 5 MiB"))}, nil
	}
	stored, err := h.uploads.Save(content)
	if errors.Is(err, upload.ErrInvalidFile) {
		return api.UploadAdminFile422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("file", "File wajib berupa JPEG, PNG, atau WebP dengan ukuran maksimal 5 MiB"))}, nil
	}
	if err != nil {
		slog.Error("save uploaded file failed")
		return api.UploadAdminFile500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UploadAdminFile201JSONResponse(api.UploadResponse{
		Url: "/uploads/" + stored.Filename, Filename: stored.Filename,
		Size: stored.Size, Mime: stored.MIME,
	}), nil
}

func readUploadPart(reader *multipart.Reader) ([]byte, error) {
	part, err := reader.NextPart()
	if err != nil {
		return nil, upload.ErrInvalidFile
	}
	defer part.Close()
	if part.FormName() != "file" || part.FileName() == "" {
		return nil, upload.ErrInvalidFile
	}
	content, err := io.ReadAll(io.LimitReader(part, upload.MaxFileSize+1))
	if err != nil || len(content) == 0 || len(content) > upload.MaxFileSize {
		return nil, upload.ErrInvalidFile
	}
	if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
		return nil, upload.ErrInvalidFile
	}
	return content, nil
}

func packagePaginationParams(page *api.PageQuery, perPage *api.PerPageQuery) (int, int) {
	pageValue, perPageValue := 1, 20
	if page != nil {
		pageValue = int(*page)
	}
	if perPage != nil {
		perPageValue = int(*perPage)
	}
	return pageValue, perPageValue
}

func packagePageMeta(page, perPage, total, totalPages int) api.PageMeta {
	return api.PageMeta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

func packageStatusPointer(status *api.PackageStatus) *string {
	if status == nil {
		return nil
	}
	value := string(*status)
	return &value
}

func publicPackageResponse(item entity.Package, tryoutCount int) api.Package {
	return api.Package{
		Id: item.ID, Slug: item.Slug, Name: item.Name, Description: item.Description,
		Price: item.Price, OriginalPrice: item.OriginalPrice, DurationDays: item.DurationDays,
		CoverImageUrl: item.CoverImageURL, TryoutCount: tryoutCount,
	}
}

func publicPackageDetailResponse(item entity.PackageWithTryouts) api.PackageDetail {
	refs := make([]api.PackageTryoutRef, 0, len(item.Tryouts))
	for _, tryout := range item.Tryouts {
		refs = append(refs, packageTryoutResponse(tryout))
	}
	return api.PackageDetail{
		Id: item.ID, Slug: item.Slug, Name: item.Name, Description: item.Description,
		Price: item.Price, OriginalPrice: item.OriginalPrice, DurationDays: item.DurationDays,
		CoverImageUrl: item.CoverImageURL, TryoutCount: item.TryoutCount, Tryouts: refs,
	}
}

func packageAdminResponse(item entity.Package) api.PackageAdmin {
	return api.PackageAdmin{
		Id: item.ID, Slug: item.Slug, Name: item.Name, Description: item.Description,
		Price: item.Price, OriginalPrice: item.OriginalPrice, DurationDays: item.DurationDays,
		CoverImageUrl: item.CoverImageURL, Status: api.PackageStatus(item.Status),
		CreatedAt: timezone.InGMT7(item.CreatedAt), UpdatedAt: timezone.InGMT7(item.UpdatedAt),
	}
}

func packageAdminDetailResponse(item entity.PackageWithTryouts) api.PackageAdminDetail {
	refs := make([]api.PackageTryoutRef, 0, len(item.Tryouts))
	for _, tryout := range item.Tryouts {
		refs = append(refs, packageTryoutResponse(tryout))
	}
	return api.PackageAdminDetail{
		Id: item.ID, Slug: item.Slug, Name: item.Name, Description: item.Description,
		Price: item.Price, OriginalPrice: item.OriginalPrice, DurationDays: item.DurationDays,
		CoverImageUrl: item.CoverImageURL, Status: api.PackageStatus(item.Status),
		CreatedAt: timezone.InGMT7(item.CreatedAt), UpdatedAt: timezone.InGMT7(item.UpdatedAt), Tryouts: refs,
	}
}

func packageTryoutResponse(item entity.PackageTryout) api.PackageTryoutRef {
	return api.PackageTryoutRef{Id: item.ID, Slug: item.Slug, Title: item.Title, IsFree: item.IsFree}
}

var _ PackagesService = (*usecase.Packages)(nil)
