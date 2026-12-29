package handler

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
)

type tryoutCreateServiceStub struct {
	TryoutEngineService
	created entity.Tryout
	calls   int
}

func (s *tryoutCreateServiceStub) CreateTryout(_ context.Context, item entity.Tryout) (entity.Tryout, error) {
	s.calls++
	s.created = item
	item.ID = 11
	item.CreatedAt = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	item.UpdatedAt = item.CreatedAt
	return item, nil
}

func tryoutCreateBodyContext(fields ...string) context.Context {
	values := make(map[string]json.RawMessage, len(fields))
	for _, field := range fields {
		values[field] = json.RawMessage(`"x"`)
	}
	return context.WithValue(context.Background(), tryoutEngineBodyContextKey{}, values)
}

func TestCreateAdminTryoutDefaultsOmittedDurationToZero(t *testing.T) {
	service := &tryoutCreateServiceStub{}
	h := NewTryoutEngineHandler(service)
	ctx := tryoutCreateBodyContext("slug", "title", "is_free", "status")

	response, err := h.CreateAdminTryout(ctx, api.CreateAdminTryoutRequestObject{Body: &api.TryoutInput{
		Slug: "draft-baru", Title: "Draft Baru", IsFree: true, Status: api.TryoutStatusDraft,
	}})
	if err != nil {
		t.Fatal(err)
	}
	created, ok := response.(api.CreateAdminTryout201JSONResponse)
	if !ok {
		t.Fatalf("response=%T, want CreateAdminTryout201JSONResponse", response)
	}
	if service.calls != 1 || service.created.DurationMinutes != 0 {
		t.Fatalf("service calls=%d duration=%d, want 1 call with duration 0", service.calls, service.created.DurationMinutes)
	}
	if created.DurationMinutes != 0 || created.Slug != "draft-baru" || created.Status != api.TryoutStatusDraft || !created.IsFree {
		t.Fatalf("created response mismatch: %+v", created)
	}

	legacyDuration := 45
	response, err = h.CreateAdminTryout(ctx, api.CreateAdminTryoutRequestObject{Body: &api.TryoutInput{
		Slug: "legacy-baru", Title: "Legacy Baru", DurationMinutes: &legacyDuration, IsFree: false, Status: api.TryoutStatusDraft,
	}})
	if err != nil {
		t.Fatal(err)
	}
	legacy, ok := response.(api.CreateAdminTryout201JSONResponse)
	if !ok {
		t.Fatalf("response=%T, want CreateAdminTryout201JSONResponse", response)
	}
	if service.created.DurationMinutes != 45 || legacy.DurationMinutes != 45 {
		t.Fatalf("legacy duration service=%d response=%d, want 45", service.created.DurationMinutes, legacy.DurationMinutes)
	}
}

func TestCreateAdminTryoutRequiresCoreFields(t *testing.T) {
	service := &tryoutCreateServiceStub{}
	h := NewTryoutEngineHandler(service)
	ctx := tryoutCreateBodyContext("slug", "title", "status")

	response, err := h.CreateAdminTryout(ctx, api.CreateAdminTryoutRequestObject{Body: &api.TryoutInput{
		Slug: "draft-baru", Title: "Draft Baru", Status: api.TryoutStatusDraft,
	}})
	if err != nil {
		t.Fatal(err)
	}
	invalid, ok := response.(api.CreateAdminTryout422JSONResponse)
	if !ok {
		t.Fatalf("response=%T, want CreateAdminTryout422JSONResponse", response)
	}
	if invalid.ValidationErrorJSONResponse.Error.Code != "VALIDATION_ERROR" || service.calls != 0 {
		t.Fatalf("missing required field was not rejected before service call: %+v", invalid)
	}
}
