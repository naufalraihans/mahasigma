package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/usecase"
)

func TestAdminUserListDefaultsAndRejectsInvalidRole(t *testing.T) {
	service := &adminUserServiceStub{page: usecase.AdminUserPage{Page: 1, PerPage: 20, TotalPages: 2, Total: 21}}
	h := handler.NewAdminUsersHandler(service)

	response, err := h.ListAdminUsers(context.Background(), api.ListAdminUsersRequestObject{})
	if err != nil {
		t.Fatal("list users returned an error")
	}
	got := response.(api.ListAdminUsers200JSONResponse)
	if got.Meta.Page != 1 || got.Meta.PerPage != 20 || service.filter.Page != 1 || service.filter.PerPage != 20 {
		t.Fatalf("default pagination = %#v, filter = %#v", got.Meta, service.filter)
	}

	badRole := api.Role("owner")
	response, err = h.ListAdminUsers(context.Background(), api.ListAdminUsersRequestObject{Params: api.ListAdminUsersParams{Role: &badRole}})
	if err != nil {
		t.Fatal("invalid role query returned an error")
	}
	if response.(api.ListAdminUsers422JSONResponse).ValidationErrorJSONResponse.Error.Code != "VALIDATION_ERROR" || service.listCalls != 1 {
		t.Fatal("invalid role query was not rejected before the service call")
	}
}

func TestAdminUserPatchAppliesFalseAndOmitsSensitiveFields(t *testing.T) {
	service := &adminUserServiceStub{user: adminUserTestEntity()}
	h := handler.NewAdminUsersHandler(service)
	active := false
	response, err := h.UpdateAdminUser(context.Background(), api.UpdateAdminUserRequestObject{
		Id:   12,
		Body: &api.AdminUserUpdate{IsActive: &active},
	})
	if err != nil {
		t.Fatal("update admin user returned an error")
	}
	if service.updateCalls != 1 || service.isActive == nil || *service.isActive {
		t.Fatal("false is_active was not passed to the service")
	}
	encoded, err := json.Marshal(response.(api.UpdateAdminUser200JSONResponse))
	if err != nil {
		t.Fatal("encode update response")
	}
	if strings.Contains(string(encoded), "password_hash") || strings.Contains(string(encoded), `"password"`) {
		t.Fatalf("admin user response exposed a sensitive field: %s", encoded)
	}
}

func TestAdminUserPatchRejectsEmptyInvalidAndUnknownFields(t *testing.T) {
	service := &adminUserServiceStub{user: adminUserTestEntity()}
	mux := http.NewServeMux()
	handler.RegisterAdminUserRoutes(mux, nil, nil, handler.NewAdminUsersHandler(service))

	for _, test := range []struct {
		name string
		body string
	}{
		{name: "empty object", body: `{}`},
		{name: "invalid role", body: `{"role":"owner"}`},
		{name: "unknown email field", body: `{"email":"other@example.test"}`},
		{name: "wrong boolean type", body: `{"is_active":"false"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPatch, "/v1/admin/users/12", strings.NewReader(test.body))
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
			}
		})
	}
	if service.updateCalls != 0 {
		t.Fatal("invalid PATCH requests reached the service")
	}
}

func adminUserTestEntity() entity.User {
	verified := time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC)
	return entity.User{
		ID:              12,
		Email:           "safe@example.test",
		PasswordHash:    "fixture-hash",
		Name:            "Safe User",
		Role:            "user",
		IsActive:        true,
		EmailVerifiedAt: &verified,
		CreatedAt:       verified,
		UpdatedAt:       verified,
	}
}

type adminUserServiceStub struct {
	page        usecase.AdminUserPage
	filter      usecase.AdminUserFilter
	user        entity.User
	err         error
	listCalls   int
	updateCalls int
	role        *string
	isActive    *bool
}

func (s *adminUserServiceStub) List(_ context.Context, filter usecase.AdminUserFilter) (usecase.AdminUserPage, error) {
	s.listCalls++
	s.filter = filter
	return s.page, s.err
}

func (s *adminUserServiceStub) UserByID(context.Context, int64) (entity.User, error) {
	return s.user, s.err
}

func (s *adminUserServiceStub) Update(_ context.Context, _ int64, role *string, isActive *bool) (entity.User, error) {
	s.updateCalls++
	s.role, s.isActive = role, isActive
	return s.user, s.err
}
