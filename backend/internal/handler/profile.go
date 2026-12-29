package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"mahasigma/backend/internal/auth"
	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/usecase"

	"github.com/alexedwards/scs/v2"
)

type ProfileService interface {
	UpdateName(context.Context, int64, string) (entity.User, error)
	ChangePassword(context.Context, int64, string, string) error
}

type ProfileHandler struct {
	service  ProfileService
	sessions *scs.SessionManager
}

func NewProfileHandler(service ProfileService, sessions *scs.SessionManager) *ProfileHandler {
	return &ProfileHandler{service: service, sessions: sessions}
}

func (h *ProfileHandler) GetUserProfile(ctx context.Context, _ api.GetUserProfileRequestObject) (api.GetUserProfileResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetUserProfile401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	return api.GetUserProfile200JSONResponse(userResponse(user)), nil
}

func (h *ProfileHandler) UpdateUserProfile(ctx context.Context, request api.UpdateUserProfileRequestObject) (api.UpdateUserProfileResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.UpdateUserProfile401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil {
		response := api.ValidationErrorJSONResponse(validationResponse("body", "Request wajib diisi"))
		return api.UpdateUserProfile422JSONResponse{ValidationErrorJSONResponse: response}, nil
	}
	if request.Body.Name == nil {
		return api.UpdateUserProfile200JSONResponse(userResponse(user)), nil
	}
	if strings.TrimSpace(*request.Body.Name) == "" {
		response := api.ValidationErrorJSONResponse(validationResponse("name", "Nama wajib diisi"))
		return api.UpdateUserProfile422JSONResponse{ValidationErrorJSONResponse: response}, nil
	}

	updated, err := h.service.UpdateName(ctx, user.ID, *request.Body.Name)
	if errors.Is(err, repository.ErrAuthNotFound) {
		return api.UpdateUserProfile401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Sesi tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("update user profile failed")
		return api.UpdateUserProfile500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdateUserProfile200JSONResponse(userResponse(updated)), nil
}

func (h *ProfileHandler) ChangeUserPassword(ctx context.Context, request api.ChangeUserPasswordRequestObject) (api.ChangeUserPasswordResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.ChangeUserPassword401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil {
		response := api.ValidationErrorJSONResponse(validationResponse("body", "Request wajib diisi"))
		return api.ChangeUserPassword422JSONResponse{ValidationErrorJSONResponse: response}, nil
	}
	if request.Body.CurrentPassword == "" {
		response := api.ValidationErrorJSONResponse(validationResponse("current_password", "Password saat ini wajib diisi"))
		return api.ChangeUserPassword422JSONResponse{ValidationErrorJSONResponse: response}, nil
	}
	if !auth.ValidPassword(request.Body.NewPassword) {
		response := api.ValidationErrorJSONResponse(validationResponse("new_password", "Password harus 8-72 byte dan minimal 8 karakter"))
		return api.ChangeUserPassword422JSONResponse{ValidationErrorJSONResponse: response}, nil
	}

	err := h.service.ChangePassword(ctx, user.ID, request.Body.CurrentPassword, request.Body.NewPassword)
	if errors.Is(err, usecase.ErrCurrentPassword) {
		response := api.BadRequestJSONResponse(errorResponse("BAD_REQUEST", "Password saat ini salah"))
		return api.ChangeUserPassword400JSONResponse{BadRequestJSONResponse: response}, nil
	}
	if errors.Is(err, repository.ErrAuthNotFound) {
		return api.ChangeUserPassword401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Sesi tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("change user password failed")
		return api.ChangeUserPassword500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	if err := h.sessions.Destroy(ctx); err != nil {
		slog.Error("destroy session after password change failed")
		return api.ChangeUserPassword500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.ChangeUserPassword204Response{}, nil
}

func strictServerOptions() api.StrictHTTPServerOptions {
	return api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			slog.Error("generated profile handler failed")
			writeAuthInternalError(w)
		},
	}
}

var _ ProfileService = (*usecase.Profile)(nil)
