package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

type AdminUserService interface {
	List(context.Context, usecase.AdminUserFilter) (usecase.AdminUserPage, error)
	UserByID(context.Context, int64) (entity.User, error)
	Update(context.Context, int64, *string, *bool) (entity.User, error)
}

type AdminUsersHandler struct {
	service AdminUserService
}

func NewAdminUsersHandler(service AdminUserService) *AdminUsersHandler {
	return &AdminUsersHandler{service: service}
}

func (h *AdminUsersHandler) ListAdminUsers(ctx context.Context, request api.ListAdminUsersRequestObject) (api.ListAdminUsersResponseObject, error) {
	page, perPage := 1, 20
	if request.Params.Page != nil {
		page = *request.Params.Page
	}
	if request.Params.PerPage != nil {
		perPage = *request.Params.PerPage
	}
	if page < 1 {
		return api.ListAdminUsers422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Page minimal 1"))}, nil
	}
	if perPage < 1 || perPage > 100 {
		return api.ListAdminUsers422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("per_page", "Per page harus 1-100"))}, nil
	}
	var role *string
	if request.Params.Role != nil {
		value := string(*request.Params.Role)
		if value != "user" && value != "admin" {
			return api.ListAdminUsers422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("role", "Role tidak valid"))}, nil
		}
		role = &value
	}
	filter := usecase.AdminUserFilter{Page: page, PerPage: perPage, Role: role, IsActive: request.Params.IsActive}
	if request.Params.Q != nil {
		filter.Query = *request.Params.Q
	}
	result, err := h.service.List(ctx, filter)
	if errors.Is(err, usecase.ErrInvalidUserPage) {
		return api.ListAdminUsers422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin users failed")
		return api.ListAdminUsers500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.UserSummary, 0, len(result.Users))
	for _, user := range result.Users {
		data = append(data, userSummaryResponse(user))
	}
	return api.ListAdminUsers200JSONResponse(api.UserSummaryPage{
		Data: data,
		Meta: api.PageMeta{Page: result.Page, PerPage: result.PerPage, Total: result.Total, TotalPages: result.TotalPages},
	}), nil
}

func (h *AdminUsersHandler) GetAdminUser(ctx context.Context, request api.GetAdminUserRequestObject) (api.GetAdminUserResponseObject, error) {
	user, err := h.service.UserByID(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrAuthNotFound) {
		return api.GetAdminUser404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "User tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get admin user failed")
		return api.GetAdminUser500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminUser200JSONResponse(userResponse(user)), nil
}

func (h *AdminUsersHandler) UpdateAdminUser(ctx context.Context, request api.UpdateAdminUserRequestObject) (api.UpdateAdminUserResponseObject, error) {
	if request.Body == nil || (request.Body.Role == nil && request.Body.IsActive == nil) {
		return api.UpdateAdminUser422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Role atau is_active wajib diisi"))}, nil
	}
	var role *string
	if request.Body.Role != nil {
		value := string(*request.Body.Role)
		if value != "user" && value != "admin" {
			return api.UpdateAdminUser422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("role", "Role tidak valid"))}, nil
		}
		role = &value
	}
	updated, err := h.service.Update(ctx, int64(request.Id), role, request.Body.IsActive)
	if errors.Is(err, repository.ErrAuthNotFound) {
		return api.UpdateAdminUser404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "User tidak ditemukan"))}, nil
	}
	if errors.Is(err, usecase.ErrLastVerifiedAdmin) {
		return api.UpdateAdminUser409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Admin terverifikasi aktif terakhir tidak dapat dinonaktifkan atau diturunkan rolenya"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidAdminUserUpdate) {
		return api.UpdateAdminUser422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Update user tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update admin user failed")
		return api.UpdateAdminUser500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateAdminUser200JSONResponse(userResponse(updated)), nil
}

func userSummaryResponse(user entity.User) api.UserSummary {
	var emailVerifiedAt *time.Time
	if user.EmailVerifiedAt != nil {
		localTime := timezone.InGMT7(*user.EmailVerifiedAt)
		emailVerifiedAt = &localTime
	}
	return api.UserSummary{
		Id:              user.ID,
		Email:           user.Email,
		Name:            user.Name,
		Role:            api.Role(user.Role),
		IsActive:        user.IsActive,
		EmailVerifiedAt: emailVerifiedAt,
		CreatedAt:       timezone.InGMT7(user.CreatedAt),
	}
}

func StrictAdminUserUpdateBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || !strings.HasPrefix(r.URL.Path, "/v1/admin/users/") {
			next.ServeHTTP(w, r)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		var request api.AdminUserUpdate
		if err := decoder.Decode(&request); err != nil {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

func RegisterAdminUserRoutes(mux *http.ServeMux, authHandler *AuthHandler, profileHandler *ProfileHandler, adminUsersHandler *AdminUsersHandler) {
	adminUsersMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{
		AuthHandler:       authHandler,
		ProfileHandler:    profileHandler,
		AdminUsersHandler: adminUsersHandler,
	}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter: adminUsersMux,
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeAuthValidationError(w, "query", "Parameter request tidak valid")
		},
	})
	adminUsersMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	adminUsersRoutes := StrictAdminUserUpdateBody(adminUsersMux)
	mux.Handle("/v1/admin/users", adminUsersRoutes)
	mux.Handle("/v1/admin/users/", adminUsersRoutes)
}

var _ AdminUserService = (*usecase.AdminUsers)(nil)
