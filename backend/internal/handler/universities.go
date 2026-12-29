package handler

import (
	"context"
	"errors"
	"log/slog"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

type UniversitiesService interface {
	ListPublic(context.Context, string, string, int, int) (usecase.UniversityPage, error)
	GetPublic(context.Context, string) (entity.UniversityWithMajors, error)
	ListAdmin(context.Context, string, int, int) (usecase.UniversityPage, error)
	GetAdmin(context.Context, int64) (entity.UniversityWithMajors, error)
	Create(context.Context, entity.University) (entity.UniversityWithMajors, error)
	Update(context.Context, int64, entity.UniversityUpdate) (entity.UniversityWithMajors, error)
	Delete(context.Context, int64) error
	CreateMajor(context.Context, int64, entity.Major) (entity.Major, error)
	UpdateMajor(context.Context, int64, entity.MajorUpdate) (entity.Major, error)
	DeleteMajor(context.Context, int64) error
}

type UniversitiesHandler struct {
	service UniversitiesService
}

func NewUniversitiesHandler(service UniversitiesService) *UniversitiesHandler {
	return &UniversitiesHandler{service: service}
}

func (h *UniversitiesHandler) ListUniversities(ctx context.Context, request api.ListUniversitiesRequestObject) (api.ListUniversitiesResponseObject, error) {
	page, perPage := universityPaginationParams(request.Params.Page, request.Params.PerPage)
	var query, province string
	if request.Params.Q != nil {
		query = *request.Params.Q
	}
	if request.Params.Province != nil {
		province = *request.Params.Province
	}
	result, err := h.service.ListPublic(ctx, query, province, page, perPage)
	if errors.Is(err, usecase.ErrInvalidUniversityPage) {
		return api.ListUniversities422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list public universities failed")
		return api.ListUniversities500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.University, 0, len(result.Universities))
	for _, university := range result.Universities {
		data = append(data, universityPublicResponse(university))
	}
	return api.ListUniversities200JSONResponse(api.UniversityPage{Data: data, Meta: universityPageMeta(result)}), nil
}

func (h *UniversitiesHandler) GetUniversity(ctx context.Context, request api.GetUniversityRequestObject) (api.GetUniversityResponseObject, error) {
	detail, err := h.service.GetPublic(ctx, request.Slug)
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.GetUniversity404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kampus tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get public university failed")
		return api.GetUniversity500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	majors := make([]api.Major, 0, len(detail.Majors))
	for _, major := range detail.Majors {
		majors = append(majors, majorPublicResponse(major))
	}
	university := universityPublicResponse(detail.University)
	return api.GetUniversity200JSONResponse(api.UniversityDetail{
		Id: university.Id, Slug: university.Slug, Name: university.Name, ShortName: university.ShortName,
		City: university.City, Province: university.Province, LogoUrl: university.LogoUrl,
		WebsiteUrl: university.WebsiteUrl, Description: university.Description, Majors: majors,
	}), nil
}

func (h *UniversitiesHandler) ListAdminUniversities(ctx context.Context, request api.ListAdminUniversitiesRequestObject) (api.ListAdminUniversitiesResponseObject, error) {
	page, perPage := universityPaginationParams(request.Params.Page, request.Params.PerPage)
	var query string
	if request.Params.Q != nil {
		query = *request.Params.Q
	}
	result, err := h.service.ListAdmin(ctx, query, page, perPage)
	if errors.Is(err, usecase.ErrInvalidUniversityPage) {
		return api.ListAdminUniversities422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin universities failed")
		return api.ListAdminUniversities500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.UniversityAdmin, 0, len(result.Universities))
	for _, university := range result.Universities {
		data = append(data, universityAdminResponse(university))
	}
	return api.ListAdminUniversities200JSONResponse(api.UniversityAdminPage{Data: data, Meta: universityPageMeta(result)}), nil
}

func (h *UniversitiesHandler) CreateAdminUniversity(ctx context.Context, request api.CreateAdminUniversityRequestObject) (api.CreateAdminUniversityResponseObject, error) {
	if request.Body == nil || !universityBodyHas(ctx, "slug", "name") {
		return api.CreateAdminUniversity422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "slug dan name wajib diisi"))}, nil
	}
	created, err := h.service.Create(ctx, entity.University{
		Slug: request.Body.Slug, Name: request.Body.Name, ShortName: request.Body.ShortName,
		City: request.Body.City, Province: request.Body.Province, LogoURL: request.Body.LogoUrl,
		WebsiteURL: request.Body.WebsiteUrl, Description: request.Body.Description,
	})
	if errors.Is(err, repository.ErrUniversityConflict) {
		return api.CreateAdminUniversity409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug kampus sudah digunakan"))}, nil
	}
	if err != nil {
		slog.Error("create admin university failed")
		return api.CreateAdminUniversity500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminUniversity201JSONResponse(universityAdminDetailResponse(created)), nil
}

func (h *UniversitiesHandler) GetAdminUniversity(ctx context.Context, request api.GetAdminUniversityRequestObject) (api.GetAdminUniversityResponseObject, error) {
	detail, err := h.service.GetAdmin(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.GetAdminUniversity404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kampus tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get admin university failed")
		return api.GetAdminUniversity500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminUniversity200JSONResponse(universityAdminDetailResponse(detail)), nil
}

func (h *UniversitiesHandler) UpdateAdminUniversity(ctx context.Context, request api.UpdateAdminUniversityRequestObject) (api.UpdateAdminUniversityResponseObject, error) {
	if request.Body == nil || !universityBodyHasAny(ctx) {
		return api.UpdateAdminUniversity422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := universityBodyFields(ctx)
	updated, err := h.service.Update(ctx, int64(request.Id), entity.UniversityUpdate{
		Slug: request.Body.Slug, Name: request.Body.Name,
		ShortNameSet: fields["short_name"], ShortName: request.Body.ShortName,
		CitySet: fields["city"], City: request.Body.City,
		ProvinceSet: fields["province"], Province: request.Body.Province,
		LogoURLSet: fields["logo_url"], LogoURL: request.Body.LogoUrl,
		WebsiteURLSet: fields["website_url"], WebsiteURL: request.Body.WebsiteUrl,
		DescriptionSet: fields["description"], Description: request.Body.Description,
	})
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.UpdateAdminUniversity404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kampus tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrUniversityConflict) {
		return api.UpdateAdminUniversity409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug kampus sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidUniversityInput) {
		return api.UpdateAdminUniversity422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update kampus tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin university failed")
		return api.UpdateAdminUniversity500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminUniversity200JSONResponse(universityAdminDetailResponse(updated)), nil
}

func (h *UniversitiesHandler) DeleteAdminUniversity(ctx context.Context, request api.DeleteAdminUniversityRequestObject) (api.DeleteAdminUniversityResponseObject, error) {
	err := h.service.Delete(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.DeleteAdminUniversity404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kampus tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("delete admin university failed")
		return api.DeleteAdminUniversity500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminUniversity204Response{}, nil
}

func (h *UniversitiesHandler) CreateAdminMajor(ctx context.Context, request api.CreateAdminMajorRequestObject) (api.CreateAdminMajorResponseObject, error) {
	if request.Body == nil || !universityBodyHas(ctx, "name", "degree") {
		return api.CreateAdminMajor422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "name dan degree wajib diisi"))}, nil
	}
	var grade *float64
	if request.Body.PassingGrade != nil {
		value := float64(*request.Body.PassingGrade)
		grade = &value
	}
	created, err := h.service.CreateMajor(ctx, int64(request.Id), entity.Major{
		Name: request.Body.Name, Degree: string(request.Body.Degree),
		Description: request.Body.Description, PassingGrade: grade,
	})
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.CreateAdminMajor404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Kampus tidak ditemukan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidUniversityInput) {
		return api.CreateAdminMajor422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("degree", "Degree major tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("create admin major failed")
		return api.CreateAdminMajor500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.CreateAdminMajor201JSONResponse(majorAdminResponse(created)), nil
}

func (h *UniversitiesHandler) UpdateAdminMajor(ctx context.Context, request api.UpdateAdminMajorRequestObject) (api.UpdateAdminMajorResponseObject, error) {
	if request.Body == nil || !universityBodyHasAny(ctx) {
		return api.UpdateAdminMajor422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Minimal satu field harus diisi"))}, nil
	}
	fields := universityBodyFields(ctx)
	var degree *string
	if request.Body.Degree != nil {
		value := string(*request.Body.Degree)
		degree = &value
	}
	var grade *float64
	if request.Body.PassingGrade != nil {
		value := float64(*request.Body.PassingGrade)
		grade = &value
	}
	updated, err := h.service.UpdateMajor(ctx, int64(request.Id), entity.MajorUpdate{
		Name: request.Body.Name, Degree: degree,
		DescriptionSet: fields["description"], Description: request.Body.Description,
		PassingGradeSet: fields["passing_grade"], PassingGrade: grade,
	})
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.UpdateAdminMajor404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Major tidak ditemukan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidUniversityInput) {
		return api.UpdateAdminMajor422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update major tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin major failed")
		return api.UpdateAdminMajor500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminMajor200JSONResponse(majorAdminResponse(updated)), nil
}

func (h *UniversitiesHandler) DeleteAdminMajor(ctx context.Context, request api.DeleteAdminMajorRequestObject) (api.DeleteAdminMajorResponseObject, error) {
	err := h.service.DeleteMajor(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrUniversityNotFound) {
		return api.DeleteAdminMajor404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Major tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("delete admin major failed")
		return api.DeleteAdminMajor500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.DeleteAdminMajor204Response{}, nil
}

func universityPaginationParams(page *api.PageQuery, perPage *api.PerPageQuery) (int, int) {
	pageValue, perPageValue := 1, 20
	if page != nil {
		pageValue = int(*page)
	}
	if perPage != nil {
		perPageValue = int(*perPage)
	}
	return pageValue, perPageValue
}

func universityPageMeta(result usecase.UniversityPage) api.PageMeta {
	return api.PageMeta{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages}
}

func universityPublicResponse(university entity.University) api.University {
	return api.University{
		Id: university.ID, Slug: university.Slug, Name: university.Name,
		ShortName: university.ShortName, City: university.City, Province: university.Province,
		LogoUrl: university.LogoURL, WebsiteUrl: university.WebsiteURL, Description: university.Description,
	}
}

func universityAdminResponse(university entity.University) api.UniversityAdmin {
	return api.UniversityAdmin{
		Id: university.ID, Slug: university.Slug, Name: university.Name,
		ShortName: university.ShortName, City: university.City, Province: university.Province,
		LogoUrl: university.LogoURL, WebsiteUrl: university.WebsiteURL, Description: university.Description,
		CreatedAt: timezone.InGMT7(university.CreatedAt), UpdatedAt: timezone.InGMT7(university.UpdatedAt),
	}
}

func universityAdminDetailResponse(detail entity.UniversityWithMajors) api.UniversityAdminDetail {
	majors := make([]api.MajorAdmin, 0, len(detail.Majors))
	for _, major := range detail.Majors {
		majors = append(majors, majorAdminResponse(major))
	}
	university := detail.University
	return api.UniversityAdminDetail{
		Id: university.ID, Slug: university.Slug, Name: university.Name,
		ShortName: university.ShortName, City: university.City, Province: university.Province,
		LogoUrl: university.LogoURL, WebsiteUrl: university.WebsiteURL, Description: university.Description,
		CreatedAt: timezone.InGMT7(university.CreatedAt), UpdatedAt: timezone.InGMT7(university.UpdatedAt), Majors: majors,
	}
}

func majorPublicResponse(major entity.Major) api.Major {
	return api.Major{
		Id: major.ID, Name: major.Name, Degree: api.Degree(major.Degree),
		Description: major.Description, PassingGrade: majorPassingGrade(major.PassingGrade),
	}
}

func majorAdminResponse(major entity.Major) api.MajorAdmin {
	return api.MajorAdmin{
		Id: major.ID, UniversityId: major.UniversityID, Name: major.Name, Degree: api.Degree(major.Degree),
		Description: major.Description, PassingGrade: majorPassingGrade(major.PassingGrade),
		CreatedAt: timezone.InGMT7(major.CreatedAt), UpdatedAt: timezone.InGMT7(major.UpdatedAt),
	}
}

func majorPassingGrade(grade *float64) *float32 {
	if grade == nil {
		return nil
	}
	value := float32(*grade)
	return &value
}

var _ UniversitiesService = (*usecase.Universities)(nil)
