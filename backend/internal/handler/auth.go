package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"mahasigma/backend/internal/auth"
	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"

	"github.com/alexedwards/scs/v2"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	loginLimit        = 5
	emailActionLimit  = 3
	tokenAttemptLimit = 10
)

type AuthService interface {
	Register(context.Context, string, string, string) (entity.User, error)
	Login(context.Context, string, string) (entity.User, error)
	UserByID(context.Context, int64) (entity.User, error)
	VerifyEmail(context.Context, string) (entity.User, error)
	ResendVerification(context.Context, string) error
	ForgotPassword(context.Context, string) error
	ResetPassword(context.Context, string, string) error
	GoogleOAuthConfigured() bool
	GoogleAuthURL(string, string) (string, error)
	LoginWithGoogle(context.Context, string, string) (entity.User, error)
	PublicBaseURL() string
}

type AuthHandler struct {
	service  AuthService
	sessions *scs.SessionManager
	limiter  *ratelimit.Limiter
}

func NewAuthHandler(service AuthService, sessions *scs.SessionManager, limiter *ratelimit.Limiter) *AuthHandler {
	if limiter == nil {
		limiter = ratelimit.New()
	}
	return &AuthHandler{service: service, sessions: sessions, limiter: limiter}
}

func (h *AuthHandler) RegisterRoutes(mux *http.ServeMux) {
	authMux := http.NewServeMux()
	strictHandler := api.NewStrictHandlerWithOptions(strictAPIHandlers{AuthHandler: h}, []api.StrictMiddlewareFunc{h.limitLoginAttempts, h.withOAuthRequest}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.URL.Path == "/v1/auth/register" && errors.Is(err, openapi_types.ErrValidationEmail) {
				writeAuthValidationError(w, "email", "Format email tidak valid")
				return
			}
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			slog.Error("generated auth handler failed")
			writeAuthInternalError(w)
		},
	})
	api.HandlerFromMux(strictHandler, authMux)
	authMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})

	var routes http.Handler = authMux
	routes = h.sessions.LoadAndSave(routes)
	routes = h.limitIPActions(routes)
	mux.Handle("/v1/auth/", routes)
}

func (h *AuthHandler) UserByID(ctx context.Context, id int64) (entity.User, error) {
	return h.service.UserByID(ctx, id)
}

func (h *AuthHandler) limitLoginAttempts(next api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	if operationID != "Login" {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		loginRequest, ok := request.(api.LoginRequestObject)
		if !ok || loginRequest.Body == nil || !validEmail(string(loginRequest.Body.Email)) {
			return next(ctx, w, r, request)
		}
		if !h.limiter.Allow(r.RemoteAddr, "login", string(loginRequest.Body.Email), loginLimit) {
			response := api.Login429JSONResponse{TooManyRequestsJSONResponse: api.TooManyRequestsJSONResponse(tooManyRequestsResponse())}
			return response, nil
		}
		return next(ctx, w, r, request)
	}
}

func (h *AuthHandler) limitIPActions(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		group, limit := "", 0
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/v1/auth/register", "/v1/auth/resend-verification", "/v1/auth/forgot-password":
				group, limit = "email-actions", emailActionLimit
			case "/v1/auth/verify-email", "/v1/auth/reset-password":
				group, limit = "token-attempts", tokenAttemptLimit
			}
		}
		if group != "" && !h.limiter.Allow(r.RemoteAddr, group, "", limit) {
			_ = WriteError(w, http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "Terlalu banyak permintaan. Coba lagi nanti")
			return
		}
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		next.ServeHTTP(w, r)
	})
}

func (h *AuthHandler) Register(ctx context.Context, request api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	if request.Body == nil {
		return api.Register422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Request wajib diisi"))}, nil
	}
	body := request.Body
	email := string(body.Email)
	if !validEmail(email) {
		return api.Register422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("email", "Format email tidak valid"))}, nil
	}
	if !validPassword(body.Password) {
		return api.Register422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("password", "Password harus 8-72 byte dan minimal 8 karakter"))}, nil
	}
	if strings.TrimSpace(body.Name) == "" {
		return api.Register422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("name", "Nama wajib diisi"))}, nil
	}

	user, err := h.service.Register(ctx, email, body.Password, body.Name)
	if errors.Is(err, repository.ErrAuthConflict) {
		response := api.ConflictJSONResponse(errorResponse("CONFLICT", "Email sudah terdaftar"))
		return api.Register409JSONResponse{ConflictJSONResponse: response}, nil
	}
	if err != nil {
		slog.Error("register auth request failed")
		response := api.InternalErrorJSONResponse(internalErrorResponse())
		return api.Register500JSONResponse{InternalErrorJSONResponse: response}, nil
	}
	return api.Register201JSONResponse(userResponse(user)), nil
}

func (h *AuthHandler) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	if request.Body == nil {
		return api.Login422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Request wajib diisi"))}, nil
	}
	body := request.Body
	if !validEmail(string(body.Email)) {
		return api.Login422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("email", "Format email tidak valid"))}, nil
	}
	if body.Password == "" {
		return api.Login422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("password", "Password wajib diisi"))}, nil
	}

	user, err := h.service.Login(ctx, string(body.Email), body.Password)
	if errors.Is(err, usecase.ErrInvalidCredentials) {
		response := api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Email atau password salah"))
		return api.Login401JSONResponse{UnauthorizedJSONResponse: response}, nil
	}
	if err != nil {
		slog.Error("login auth request failed")
		response := api.InternalErrorJSONResponse(internalErrorResponse())
		return api.Login500JSONResponse{InternalErrorJSONResponse: response}, nil
	}
	if err := h.sessions.RenewToken(ctx); err != nil {
		slog.Error("renew auth session failed")
		response := api.InternalErrorJSONResponse(internalErrorResponse())
		return api.Login500JSONResponse{InternalErrorJSONResponse: response}, nil
	}
	h.sessions.Put(ctx, "userID", user.ID)
	h.sessions.Put(ctx, "emailVerified", user.EmailVerifiedAt != nil)
	return api.Login200JSONResponse(userResponse(user)), nil
}

func (h *AuthHandler) Logout(ctx context.Context, _ api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	if err := h.sessions.Destroy(ctx); err != nil {
		slog.Error("destroy auth session failed")
		return api.Logout500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.Logout204Response{}, nil
}

func (h *AuthHandler) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	userID := h.sessions.GetInt64(ctx, "userID")
	if userID <= 0 {
		response := api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))
		return api.GetMe401JSONResponse{UnauthorizedJSONResponse: response}, nil
	}
	user, err := h.service.UserByID(ctx, userID)
	if errors.Is(err, repository.ErrAuthNotFound) || (err == nil && !user.IsActive) {
		_ = h.sessions.Destroy(ctx)
		response := api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Sesi tidak valid"))
		return api.GetMe401JSONResponse{UnauthorizedJSONResponse: response}, nil
	}
	if err != nil {
		slog.Error("load current auth user failed")
		return api.GetMe500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	verified := user.EmailVerifiedAt != nil
	if h.sessions.GetBool(ctx, "emailVerified") != verified {
		h.sessions.Put(ctx, "emailVerified", verified)
	}
	return api.GetMe200JSONResponse(userResponse(user)), nil
}

func (h *AuthHandler) VerifyEmail(ctx context.Context, request api.VerifyEmailRequestObject) (api.VerifyEmailResponseObject, error) {
	if request.Body == nil || strings.TrimSpace(request.Body.Token) == "" {
		return api.VerifyEmail422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("token", "Token wajib diisi"))}, nil
	}
	user, err := h.service.VerifyEmail(ctx, request.Body.Token)
	if errors.Is(err, usecase.ErrInvalidToken) {
		response := api.BadRequestJSONResponse(errorResponse("BAD_REQUEST", "Token tidak valid atau kedaluwarsa"))
		return api.VerifyEmail400JSONResponse{BadRequestJSONResponse: response}, nil
	}
	if err != nil {
		slog.Error("verify email request failed")
		return api.VerifyEmail500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	if h.sessions.GetInt64(ctx, "userID") == user.ID {
		h.sessions.Put(ctx, "emailVerified", true)
	}
	return api.VerifyEmail200JSONResponse(api.VerifyEmailResponse{Verified: true}), nil
}

func (h *AuthHandler) ResendVerification(ctx context.Context, request api.ResendVerificationRequestObject) (api.ResendVerificationResponseObject, error) {
	if request.Body == nil || !validEmail(string(request.Body.Email)) {
		return api.ResendVerification422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("email", "Format email tidak valid"))}, nil
	}
	err := h.service.ResendVerification(ctx, string(request.Body.Email))
	if errors.Is(err, usecase.ErrEmailDelivery) {
		slog.Error("resend verification mail delivery failed")
		return api.ResendVerification202JSONResponse(api.SentResponse{Sent: true}), nil
	}
	if err != nil {
		slog.Error("resend verification request failed")
		return api.ResendVerification500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.ResendVerification202JSONResponse(api.SentResponse{Sent: true}), nil
}

func (h *AuthHandler) ForgotPassword(ctx context.Context, request api.ForgotPasswordRequestObject) (api.ForgotPasswordResponseObject, error) {
	if request.Body == nil || !validEmail(string(request.Body.Email)) {
		return api.ForgotPassword422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("email", "Format email tidak valid"))}, nil
	}
	if err := h.service.ForgotPassword(ctx, string(request.Body.Email)); err != nil && !errors.Is(err, usecase.ErrEmailDelivery) {
		slog.Error("forgot password request failed")
		return api.ForgotPassword500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.ForgotPassword202JSONResponse(api.SentResponse{Sent: true}), nil
}

func (h *AuthHandler) ResetPassword(ctx context.Context, request api.ResetPasswordRequestObject) (api.ResetPasswordResponseObject, error) {
	if request.Body == nil {
		return api.ResetPassword422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "Request wajib diisi"))}, nil
	}
	if strings.TrimSpace(request.Body.Token) == "" {
		return api.ResetPassword422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("token", "Token wajib diisi"))}, nil
	}
	if !validPassword(request.Body.Password) {
		return api.ResetPassword422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("password", "Password harus 8-72 byte dan minimal 8 karakter"))}, nil
	}
	err := h.service.ResetPassword(ctx, request.Body.Token, request.Body.Password)
	if errors.Is(err, usecase.ErrInvalidToken) {
		response := api.BadRequestJSONResponse(errorResponse("BAD_REQUEST", "Token tidak valid atau kedaluwarsa"))
		return api.ResetPassword400JSONResponse{BadRequestJSONResponse: response}, nil
	}
	if err != nil {
		slog.Error("reset password request failed")
		return api.ResetPassword500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.ResetPassword200JSONResponse(api.ResetPasswordResponse{Reset: true}), nil
}

func validEmail(value string) bool {
	value = strings.TrimSpace(value)
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && strings.Contains(value, "@")
}

func validPassword(value string) bool {
	return auth.ValidPassword(value)
}

func userResponse(user entity.User) api.User {
	var emailVerifiedAt *time.Time
	if user.EmailVerifiedAt != nil {
		localTime := timezone.InGMT7(*user.EmailVerifiedAt)
		emailVerifiedAt = &localTime
	}
	return api.User{
		Id:              user.ID,
		Email:           user.Email,
		Name:            user.Name,
		Role:            api.Role(user.Role),
		IsActive:        user.IsActive,
		EmailVerifiedAt: emailVerifiedAt,
		CreatedAt:       timezone.InGMT7(user.CreatedAt),
		UpdatedAt:       timezone.InGMT7(user.UpdatedAt),
	}
}

func validationResponse(field, message string) api.ErrorResponse {
	details := []api.ErrorDetail{{Field: field, Message: message}}
	return api.ErrorResponse{Error: api.Error{Code: "VALIDATION_ERROR", Message: "Request tidak valid", Details: &details}}
}

func errorResponse(code, message string) api.ErrorResponse {
	return api.ErrorResponse{Error: api.Error{Code: code, Message: message}}
}

func tooManyRequestsResponse() api.ErrorResponse {
	return errorResponse("TOO_MANY_REQUESTS", "Terlalu banyak permintaan. Coba lagi nanti")
}

func internalErrorResponse() api.ErrorResponse {
	return errorResponse("INTERNAL_ERROR", "Terjadi kesalahan internal")
}

func writeAuthValidationError(w http.ResponseWriter, field, message string) {
	_ = WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Request tidak valid", api.ErrorDetail{Field: field, Message: message})
}

func writeAuthInternalError(w http.ResponseWriter) {
	_ = WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
}
