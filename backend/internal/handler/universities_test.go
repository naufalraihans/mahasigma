package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/usecase"
)

func TestUniversityHandlerMapsMissingAndInternalErrors(t *testing.T) {
	h := handler.NewUniversitiesHandler(&universitiesServiceStub{getAdminErr: repository.ErrUniversityNotFound})
	response, err := h.GetAdminUniversity(context.Background(), api.GetAdminUniversityRequestObject{})
	if err != nil {
		t.Fatal("get admin university returned an error")
	}
	if _, ok := response.(api.GetAdminUniversity404JSONResponse); !ok {
		t.Fatalf("missing id response = %T, want 404", response)
	}

	h = handler.NewUniversitiesHandler(&universitiesServiceStub{getAdminErr: errors.New("storage error")})
	response, err = h.GetAdminUniversity(context.Background(), api.GetAdminUniversityRequestObject{Id: 21})
	if err != nil {
		t.Fatal("get admin university returned an error")
	}
	if _, ok := response.(api.GetAdminUniversity500JSONResponse); !ok {
		t.Fatalf("internal error response = %T, want 500", response)
	}
}

func TestUniversityRouteMapsInvalidScalarQueryTo422(t *testing.T) {
	mux := http.NewServeMux()
	handler.RegisterPublicUniversityRoutes(mux, handler.NewUniversitiesHandler(&universitiesServiceStub{}))
	request := httptest.NewRequest(http.MethodGet, "/v1/kampus?page=not-a-number", nil)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid page query status = %d, want 422", recorder.Code)
	}
}

func TestUniversityHandlerMapsInvalidPagination(t *testing.T) {
	page := 0
	service := &universitiesServiceStub{listPublicErr: usecase.ErrInvalidUniversityPage}
	h := handler.NewUniversitiesHandler(service)
	response, err := h.ListUniversities(context.Background(), api.ListUniversitiesRequestObject{
		Params: api.ListUniversitiesParams{Page: &page},
	})
	if err != nil {
		t.Fatal("list universities returned an error")
	}
	if _, ok := response.(api.ListUniversities422JSONResponse); !ok {
		t.Fatalf("invalid pagination response = %T, want 422", response)
	}
}

type universitiesServiceStub struct {
	listPublicErr error
	getAdminErr   error
}

func (s *universitiesServiceStub) ListPublic(context.Context, string, string, int, int) (usecase.UniversityPage, error) {
	return usecase.UniversityPage{}, s.listPublicErr
}
func (*universitiesServiceStub) GetPublic(context.Context, string) (entity.UniversityWithMajors, error) {
	return entity.UniversityWithMajors{}, nil
}
func (*universitiesServiceStub) ListAdmin(context.Context, string, int, int) (usecase.UniversityPage, error) {
	return usecase.UniversityPage{}, nil
}
func (s *universitiesServiceStub) GetAdmin(context.Context, int64) (entity.UniversityWithMajors, error) {
	return entity.UniversityWithMajors{}, s.getAdminErr
}
func (s *universitiesServiceStub) Create(context.Context, entity.University) (entity.UniversityWithMajors, error) {
	return entity.UniversityWithMajors{}, nil
}
func (*universitiesServiceStub) Update(context.Context, int64, entity.UniversityUpdate) (entity.UniversityWithMajors, error) {
	return entity.UniversityWithMajors{}, nil
}
func (*universitiesServiceStub) Delete(context.Context, int64) error { return nil }
func (*universitiesServiceStub) CreateMajor(context.Context, int64, entity.Major) (entity.Major, error) {
	return entity.Major{}, nil
}
func (*universitiesServiceStub) UpdateMajor(context.Context, int64, entity.MajorUpdate) (entity.Major, error) {
	return entity.Major{}, nil
}
func (*universitiesServiceStub) DeleteMajor(context.Context, int64) error { return nil }

var _ handler.UniversitiesService = (*universitiesServiceStub)(nil)
