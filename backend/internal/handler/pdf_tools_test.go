package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/middleware"
	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/pdftools"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"

	"github.com/alexedwards/scs/v2"
)

type stubPDFToolsService struct {
	mu             sync.Mutex
	createJob      func(ctx context.Context, createdBy int64, filename string, content []byte) (entity.PDFJob, error)
	listJobs       func(ctx context.Context, page, perPage int) ([]entity.PDFJob, int, error)
	getJob         func(ctx context.Context, id int64) (pdftools.JobDetail, error)
	updateMarkdown func(ctx context.Context, id int64, markdown string) (pdftools.JobDetail, error)
	deleteJob      func(ctx context.Context, id int64) error
	openAsset      func(ctx context.Context, id int64, name string) (pdftools.AssetFile, error)
	buildImportZip func(ctx context.Context, id int64) ([]byte, error)

	createCalls   int
	lastCreatedBy int64
	lastFilename  string
	lastContent   []byte
	listCalls     int
	lastPage      int
	lastPerPage   int
	updateCalls   int
	lastUpdateID  int64
	lastMarkdown  string
	openCalls     int
	lastOpenID    int64
	lastOpenName  string
	zipCalls      int
	deleteCalls   int
	lastDeleteID  int64
	getCalls      int
	lastGetID     int64
}

func (s *stubPDFToolsService) CreateJob(ctx context.Context, createdBy int64, filename string, content []byte) (entity.PDFJob, error) {
	s.mu.Lock()
	s.createCalls++
	s.lastCreatedBy = createdBy
	s.lastFilename = filename
	s.lastContent = append([]byte(nil), content...)
	fn := s.createJob
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, createdBy, filename, content)
	}
	now := time.Date(2026, 12, 24, 3, 4, 5, 0, time.UTC)
	stage, current, total := "queued", 0, 0
	return entity.PDFJob{ID: 42, CreatedBy: &createdBy, OriginalFilename: filename, Status: "queued", ProgressStage: &stage, ProgressCurrent: &current, ProgressTotal: &total, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *stubPDFToolsService) ListJobs(ctx context.Context, page, perPage int) ([]entity.PDFJob, int, error) {
	s.mu.Lock()
	s.listCalls++
	s.lastPage = page
	s.lastPerPage = perPage
	fn := s.listJobs
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, page, perPage)
	}
	return []entity.PDFJob{}, 0, nil
}

func (s *stubPDFToolsService) GetJob(ctx context.Context, id int64) (pdftools.JobDetail, error) {
	s.mu.Lock()
	s.getCalls++
	s.lastGetID = id
	fn := s.getJob
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return pdftools.JobDetail{}, pdftools.ErrJobNotFound
}

func (s *stubPDFToolsService) UpdateMarkdown(ctx context.Context, id int64, markdown string) (pdftools.JobDetail, error) {
	s.mu.Lock()
	s.updateCalls++
	s.lastUpdateID = id
	s.lastMarkdown = markdown
	fn := s.updateMarkdown
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, id, markdown)
	}
	return pdftools.JobDetail{}, pdftools.ErrJobNotFound
}

func (s *stubPDFToolsService) DeleteJob(ctx context.Context, id int64) error {
	s.mu.Lock()
	s.deleteCalls++
	s.lastDeleteID = id
	fn := s.deleteJob
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return pdftools.ErrJobNotFound
}

func (s *stubPDFToolsService) OpenAsset(ctx context.Context, id int64, name string) (pdftools.AssetFile, error) {
	s.mu.Lock()
	s.openCalls++
	s.lastOpenID = id
	s.lastOpenName = name
	fn := s.openAsset
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, id, name)
	}
	return pdftools.AssetFile{}, pdftools.ErrAssetNotFound
}

func (s *stubPDFToolsService) BuildImportZip(ctx context.Context, id int64) ([]byte, error) {
	s.mu.Lock()
	s.zipCalls++
	fn := s.buildImportZip
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return nil, pdftools.ErrJobNotFound
}

type pdfTestUserResolver struct {
	users map[int64]entity.User
}

func (r pdfTestUserResolver) UserByID(_ context.Context, id int64) (entity.User, error) {
	user, ok := r.users[id]
	if !ok {
		return entity.User{}, repository.ErrAuthNotFound
	}
	return user, nil
}

const (
	pdfAdminUserID     = int64(1)
	pdfRegularUserID   = int64(2)
	pdfUnverifiedAdmin = int64(3)
)

func pdfTestUsers() map[int64]entity.User {
	verified := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return map[int64]entity.User{
		pdfAdminUserID:     {ID: pdfAdminUserID, Email: "admin@example.test", Role: "admin", IsActive: true, EmailVerifiedAt: &verified},
		pdfRegularUserID:   {ID: pdfRegularUserID, Email: "user@example.test", Role: "user", IsActive: true, EmailVerifiedAt: &verified},
		pdfUnverifiedAdmin: {ID: pdfUnverifiedAdmin, Email: "newadmin@example.test", Role: "admin", IsActive: true},
	}
}

type stubPDFToolSettingsService struct {
	mu             sync.Mutex
	metadata       func(ctx context.Context) (pdftools.SettingsMetadata, error)
	update         func(ctx context.Context, updatedBy int64, input pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error)
	testConnection func(ctx context.Context, input pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error)
	metaCalls      int
	updateCalls    int
	testCalls      int
	lastBy         int64
	lastInput      pdftools.SettingsUpdate
	lastTestInput  pdftools.SettingsTestInput
}

func (s *stubPDFToolSettingsService) TestConnection(ctx context.Context, input pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error) {
	s.mu.Lock()
	s.testCalls++
	s.lastTestInput = input
	fn := s.testConnection
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, input)
	}
	return pdftools.SettingsTestResult{
		OK: true, Code: pdftools.ProviderCodeConnected, Message: pdftools.ProviderMessageConnected,
		LatencyMS: 123, ModelName: "provider/vision-model",
	}, nil
}

func (s *stubPDFToolSettingsService) Metadata(ctx context.Context) (pdftools.SettingsMetadata, error) {
	s.mu.Lock()
	s.metaCalls++
	fn := s.metadata
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	updated := time.Date(2026, 12, 24, 4, 5, 6, 0, time.UTC)
	return pdftools.SettingsMetadata{
		BaseURL: "https://vision.example.test/v1", ModelName: "provider/vision-model",
		APIKeySet: true, Configured: true, Source: "database", UpdatedAt: &updated,
	}, nil
}

func (s *stubPDFToolSettingsService) Update(ctx context.Context, updatedBy int64, input pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error) {
	s.mu.Lock()
	s.updateCalls++
	s.lastBy = updatedBy
	s.lastInput = input
	fn := s.update
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, updatedBy, input)
	}
	updated := time.Date(2026, 12, 24, 4, 5, 6, 0, time.UTC)
	return pdftools.SettingsMetadata{
		BaseURL: input.BaseURL, ModelName: input.ModelName,
		APIKeySet: true, Configured: true, Source: "database", UpdatedAt: &updated,
	}, nil
}

type pdfToolsTestServer struct {
	sessions *scs.SessionManager
	handler  http.Handler
}

func newPDFToolsTestServer(t *testing.T, service PDFToolsService) *pdfToolsTestServer {
	t.Helper()
	return newPDFToolsTestServerWithSettings(t, service, &stubPDFToolSettingsService{})
}

func newPDFToolsTestServerWithSettings(t *testing.T, service PDFToolsService, settings PDFToolSettingsService) *pdfToolsTestServer {
	t.Helper()
	sessions := scs.New()
	mux := http.NewServeMux()
	RegisterAdminPDFToolsRoutes(mux, NewPDFToolsHandler(service, settings, nil))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	protected := middleware.RequireAuth(sessions, pdfTestUserResolver{users: pdfTestUsers()}, middleware.RequireAdmin(mux))
	return &pdfToolsTestServer{sessions: sessions, handler: protected}
}

func (s *pdfToolsTestServer) do(t *testing.T, userID int64, method, target string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	ctx, err := s.sessions.Load(request.Context(), "")
	if err != nil {
		t.Fatalf("load test session: %v", err)
	}
	if userID > 0 {
		s.sessions.Put(ctx, "userID", userID)
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request.WithContext(ctx))
	return recorder
}

func multipartFileBody(t *testing.T, field, filename string, content []byte, extraParts ...string) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, field, filename))
	header.Set("Content-Type", "application/pdf")
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	for _, extra := range extraParts {
		if err := writer.WriteField(extra, "nilai"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes(), writer.FormDataContentType()
}

func decodeJSONBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("response is not a JSON object: %v (%s)", err, recorder.Body.String())
	}
	return decoded
}

func assertErrorEnvelope(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, status, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	decoded := decodeJSONBody(t, recorder)
	errorValue, ok := decoded["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error envelope: %s", recorder.Body.String())
	}
	if errorValue["code"] != code {
		t.Fatalf("error.code = %v, want %q (body: %s)", errorValue["code"], code, recorder.Body.String())
	}
	if _, ok := errorValue["message"].(string); !ok {
		t.Fatalf("error.message missing: %s", recorder.Body.String())
	}
	return errorValue
}

func validJobFixture(id int64, status string) entity.PDFJob {
	stage := "vision_extract"
	current, total := 2, 5
	now := time.Date(2026, 12, 24, 3, 4, 5, 0, time.UTC)
	started := now.Add(time.Minute)
	createdBy := int64(1)
	job := entity.PDFJob{
		ID: id, CreatedBy: &createdBy, OriginalFilename: "soal ujian.pdf", Status: status,
		ProgressStage: &stage, ProgressCurrent: &current, ProgressTotal: &total,
		CreatedAt: now, StartedAt: &started, UpdatedAt: now.Add(2 * time.Minute),
	}
	return job
}

func TestPDFToolsEndpointsRequireVerifiedAdmin(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	routes := []struct {
		method string
		target string
		body   []byte
		ct     string
	}{
		{http.MethodPost, "/v1/admin/pdf-tools/jobs", nil, "multipart/form-data; boundary=x"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs", nil, ""},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1", nil, ""},
		{http.MethodPut, "/v1/admin/pdf-tools/jobs/1/markdown", []byte(`{"markdown":"x"}`), "application/json"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1/download", nil, ""},
		{http.MethodDelete, "/v1/admin/pdf-tools/jobs/1", nil, ""},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1/assets/page-0001.png", nil, ""},
		{http.MethodGet, "/v1/admin/pdf-tools/settings", nil, ""},
		{http.MethodPut, "/v1/admin/pdf-tools/settings", []byte(`{"base_url":"https://vision.example.test/v1","model_name":"provider/model"}`), "application/json"},
		{http.MethodPost, "/v1/admin/pdf-tools/settings/test", []byte(`{}`), "application/json"},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.target, func(t *testing.T) {
			recorder := server.do(t, 0, route.method, route.target, route.body, route.ct)
			assertErrorEnvelope(t, recorder, http.StatusUnauthorized, "UNAUTHORIZED")

			recorder = server.do(t, pdfRegularUserID, route.method, route.target, route.body, route.ct)
			assertErrorEnvelope(t, recorder, http.StatusForbidden, "FORBIDDEN")

			recorder = server.do(t, pdfUnverifiedAdmin, route.method, route.target, route.body, route.ct)
			assertErrorEnvelope(t, recorder, http.StatusForbidden, "FORBIDDEN")

			recorder = server.do(t, pdfAdminUserID, route.method, route.target, route.body, route.ct)
			if recorder.Code == http.StatusUnauthorized || recorder.Code == http.StatusForbidden {
				t.Fatalf("admin request rejected with %d: %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestPDFToolsDisabledReturns503(t *testing.T) {
	server := newPDFToolsTestServer(t, nil)
	for _, route := range []struct{ method, target string }{
		{http.MethodPost, "/v1/admin/pdf-tools/jobs"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1"},
		{http.MethodPut, "/v1/admin/pdf-tools/jobs/1/markdown"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1/download"},
		{http.MethodDelete, "/v1/admin/pdf-tools/jobs/1"},
		{http.MethodGet, "/v1/admin/pdf-tools/jobs/1/assets/page-0001.png"},
		{http.MethodGet, "/v1/admin/pdf-tools/settings"},
		{http.MethodPut, "/v1/admin/pdf-tools/settings"},
		{http.MethodPost, "/v1/admin/pdf-tools/settings/test"},
	} {
		recorder := server.do(t, pdfAdminUserID, route.method, route.target, nil, "")
		errorValue := assertErrorEnvelope(t, recorder, http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE")
		if !strings.Contains(errorValue["message"].(string), "tidak tersedia") {
			t.Errorf("message = %v", errorValue["message"])
		}
	}
}

func TestPDFToolsUploadSuccess(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	content := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
	body, contentType := multipartFileBody(t, "file", `..\..\rahasia/Soal Ujian.pdf`, content)

	recorder := server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", body, contentType)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", recorder.Code, recorder.Body.String())
	}
	decoded := decodeJSONBody(t, recorder)
	if decoded["id"] != float64(42) || decoded["status"] != "queued" || decoded["original_filename"] != "Soal Ujian.pdf" {
		t.Errorf("response = %v", decoded)
	}
	if decoded["stage"] != "queued" || decoded["current"] != float64(0) || decoded["total"] != float64(0) {
		t.Errorf("progress fields = %v", decoded)
	}
	if _, exists := decoded["markdown"]; exists {
		t.Error("create response must not include markdown")
	}
	if decoded["created_at"] != "2026-12-24T10:04:05+07:00" {
		t.Errorf("created_at = %v, want GMT+7 RFC3339", decoded["created_at"])
	}
	if decoded["error_code"] != nil || decoded["error_message"] != nil || decoded["started_at"] != nil || decoded["finished_at"] != nil {
		t.Errorf("nullable fields = %v", decoded)
	}
	if service.createCalls != 1 || service.lastCreatedBy != pdfAdminUserID || service.lastFilename != "Soal Ujian.pdf" || !bytes.Equal(service.lastContent, content) {
		t.Errorf("service call = count %d, createdBy %d, filename %q, content match %v", service.createCalls, service.lastCreatedBy, service.lastFilename, bytes.Equal(service.lastContent, content))
	}
}

func TestPDFToolsUploadValidation(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	validBody, validType := multipartFileBody(t, "file", "soal.pdf", []byte("%PDF-1.7\n"))
	wrongFieldBody, wrongFieldType := multipartFileBody(t, "upload", "soal.pdf", []byte("%PDF-1.7\n"))
	notPDFBody, notPDFType := multipartFileBody(t, "file", "soal.pdf", []byte("<html>nope</html>"))
	emptyBody, emptyType := multipartFileBody(t, "file", "soal.pdf", nil)
	extraBody, extraType := multipartFileBody(t, "file", "soal.pdf", []byte("%PDF-1.7\n"), "catatan")
	oversized := make([]byte, pdfjobs.MaxPDFBytes+1)
	copy(oversized, "%PDF-1.7\n")
	oversizedBody, oversizedType := multipartFileBody(t, "file", "besar.pdf", oversized)

	cases := []struct {
		name        string
		body        []byte
		contentType string
		status      int
		code        string
		field       string
	}{
		{name: "missing multipart content type", body: validBody, contentType: "application/json", status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "malformed multipart", body: []byte("--x\r\n"), contentType: "multipart/form-data; boundary=x", status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "empty multipart", body: []byte("--x--\r\n"), contentType: "multipart/form-data; boundary=x", status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "missing file", body: []byte("--x--\r\n"), contentType: "multipart/form-data; boundary=x", status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "wrong field name", body: wrongFieldBody, contentType: wrongFieldType, status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "extra field", body: extraBody, contentType: extraType, status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "not a pdf", body: notPDFBody, contentType: notPDFType, status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "empty file", body: emptyBody, contentType: emptyType, status: 422, code: "VALIDATION_ERROR", field: "file"},
		{name: "oversized file", body: oversizedBody, contentType: oversizedType, status: 413, code: "PDF_TOO_LARGE", field: ""},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			recorder := server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", test.body, test.contentType)
			errorValue := assertErrorEnvelope(t, recorder, test.status, test.code)
			if test.field != "" {
				details, ok := errorValue["details"].([]any)
				if !ok || len(details) == 0 {
					t.Fatalf("missing details: %s", recorder.Body.String())
				}
				first, _ := details[0].(map[string]any)
				if first["field"] != test.field {
					t.Errorf("details[0].field = %v, want %q", first["field"], test.field)
				}
			}
		})
	}
	if service.createCalls != 0 {
		t.Errorf("invalid uploads reached the service %d times", service.createCalls)
	}

	// A file part with no filename needs an explicit multipart body; build it
	// separately to keep the boundary deterministic.
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"`)
	part, _ := writer.CreatePart(header)
	_, _ = part.Write([]byte("%PDF-1.7\n"))
	_ = writer.Close()
	recorder := server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", buffer.Bytes(), writer.FormDataContentType())
	assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Valid body sanity check so the table is not rejecting everything for an
	// unrelated reason.
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", validBody, validType)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("valid upload status = %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestPDFToolsUploadServiceErrorMapping(t *testing.T) {
	service := &stubPDFToolsService{createJob: func(context.Context, int64, string, []byte) (entity.PDFJob, error) {
		return entity.PDFJob{}, pdftools.ErrInvalidPDF
	}}
	server := newPDFToolsTestServer(t, service)
	body, contentType := multipartFileBody(t, "file", "soal.pdf", []byte("%PDF-1.7\n"))
	recorder := server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", body, contentType)
	assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	service.createJob = func(context.Context, int64, string, []byte) (entity.PDFJob, error) {
		return entity.PDFJob{}, errors.New("disk full: /var/lib/mahasigma/pdf-tools")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", body, contentType)
	errorValue := assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")
	if strings.Contains(errorValue["message"].(string), "disk full") {
		t.Error("internal error leaked details")
	}
}

func TestPDFToolsListPaginationAndShape(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 4, 5, 0, time.UTC)
	jobs := []entity.PDFJob{
		validJobFixture(12, "running"),
		validJobFixture(11, "failed"),
	}
	jobs[1].ProgressStage = nil
	jobs[1].ProgressCurrent = nil
	jobs[1].ProgressTotal = nil
	jobs[1].ErrorCode = stringPtr("TOOL_FAILED")
	jobs[1].ErrorMessage = stringPtr("Tool PDF gagal")
	jobs[1].Markdown = stringPtr("must-not-appear")
	jobs[1].ResultSummary = []byte(`{"mode":"vision-llm"}`)
	_ = now
	service := &stubPDFToolsService{listJobs: func(_ context.Context, page, perPage int) ([]entity.PDFJob, int, error) {
		return jobs, 120, nil
	}}
	server := newPDFToolsTestServer(t, service)

	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs?page=2&per_page=50", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if service.lastPage != 2 || service.lastPerPage != 50 {
		t.Errorf("service pagination = (%d, %d), want (2, 50)", service.lastPage, service.lastPerPage)
	}
	decoded := decodeJSONBody(t, recorder)
	meta, _ := decoded["meta"].(map[string]any)
	if meta["page"] != float64(2) || meta["per_page"] != float64(50) || meta["total"] != float64(120) || meta["total_pages"] != float64(3) {
		t.Errorf("meta = %v", meta)
	}
	data, ok := decoded["data"].([]any)
	if !ok || len(data) != 2 {
		t.Fatalf("data = %v", decoded["data"])
	}
	first := data[0].(map[string]any)
	for _, field := range []string{"id", "status", "original_filename", "stage", "current", "total", "progress_message", "error_code", "error_message", "created_at", "started_at", "finished_at", "updated_at"} {
		if _, exists := first[field]; !exists {
			t.Errorf("list item missing %q: %v", field, first)
		}
	}
	for _, hidden := range []string{"markdown", "markdown_bytes", "result_summary", "assets"} {
		if _, exists := first[hidden]; exists {
			t.Errorf("list item must not include %q", hidden)
		}
	}
	if first["id"] != float64(12) || first["status"] != "running" || first["stage"] != "vision_extract" || first["current"] != float64(2) || first["total"] != float64(5) {
		t.Errorf("first item = %v", first)
	}
	if first["progress_message"] != nil || first["error_message"] != nil || first["finished_at"] != nil {
		t.Errorf("expected null nullable fields: %v", first)
	}
	second := data[1].(map[string]any)
	if second["status"] != "failed" || second["error_code"] != "TOOL_FAILED" || second["error_message"] != "Tool PDF gagal" || second["stage"] != nil {
		t.Errorf("second item = %v", second)
	}
	if second["error_code"] == nil {
		t.Error("error_code missing on failed job")
	}

	// Defaults: page 1, per_page 50.
	service.listJobs = func(_ context.Context, page, perPage int) ([]entity.PDFJob, int, error) {
		return nil, 0, nil
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("default list status = %d", recorder.Code)
	}
	if service.lastPage != 1 || service.lastPerPage != 50 {
		t.Errorf("default pagination = (%d, %d), want (1, 50)", service.lastPage, service.lastPerPage)
	}
	decoded = decodeJSONBody(t, recorder)
	if data, ok := decoded["data"].([]any); !ok || len(data) != 0 {
		t.Errorf("empty list data = %v, want []", decoded["data"])
	}
	meta = decoded["meta"].(map[string]any)
	if meta["total"] != float64(0) || meta["total_pages"] != float64(0) {
		t.Errorf("empty meta = %v", meta)
	}

	for _, query := range []string{"page=0", "page=-1", "page=abc", "page=1000001", "per_page=0", "per_page=101", "per_page=abc"} {
		recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs?"+query, nil, "")
		errorValue := assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		details := errorValue["details"].([]any)
		field := details[0].(map[string]any)["field"]
		wantField := "page"
		if strings.HasPrefix(query, "per_page") {
			wantField = "per_page"
		}
		if field != wantField {
			t.Errorf("query %q field = %v, want %s", query, field, wantField)
		}
	}

	service.listJobs = func(context.Context, int, int) ([]entity.PDFJob, int, error) {
		return nil, 0, errors.New("db down")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func stringPtr(value string) *string { return &value }

func detailFixture(id int64) pdftools.JobDetail {
	job := validJobFixture(id, "succeeded")
	markdown := "---\nformat: mahasigma-questions\n---\n\nHalo ✓\n"
	job.Markdown = &markdown
	job.ResultSummary = json.RawMessage(`{"mode":"vision-llm","questions_total":3}`)
	finished := job.UpdatedAt
	job.FinishedAt = &finished
	return pdftools.JobDetail{
		Job: job,
		Assets: []pdftools.Asset{
			{Name: "figure-p0001-q0001-0001.png", Kind: "figure", Mime: "image/png", Bytes: 1234},
			{Name: "page-0001.png", Kind: "preview", Mime: "image/png", Bytes: 5678},
		},
	}
}

func TestPDFToolsGetJobDetail(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	service.getJob = func(_ context.Context, id int64) (pdftools.JobDetail, error) {
		if id == 7 {
			return detailFixture(7), nil
		}
		return pdftools.JobDetail{}, pdftools.ErrJobNotFound
	}

	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if service.lastGetID != 7 {
		t.Errorf("service id = %d, want 7", service.lastGetID)
	}
	decoded := decodeJSONBody(t, recorder)
	if decoded["status"] != "succeeded" || decoded["markdown"] != "---\nformat: mahasigma-questions\n---\n\nHalo ✓\n" {
		t.Errorf("detail = %v", decoded)
	}
	if decoded["markdown_bytes"] != float64(len("---\nformat: mahasigma-questions\n---\n\nHalo ✓\n")) {
		t.Errorf("markdown_bytes = %v, want UTF-8 byte length", decoded["markdown_bytes"])
	}
	summary, ok := decoded["result_summary"].(map[string]any)
	if !ok || summary["questions_total"] != float64(3) {
		t.Errorf("result_summary = %v", decoded["result_summary"])
	}
	assets := decoded["assets"].([]any)
	if len(assets) != 2 {
		t.Fatalf("assets = %v", assets)
	}
	first := assets[0].(map[string]any)
	if first["name"] != "figure-p0001-q0001-0001.png" || first["kind"] != "figure" || first["mime"] != "image/png" || first["bytes"] != float64(1234) || first["url"] != "/v1/admin/pdf-tools/jobs/7/assets/figure-p0001-q0001-0001.png" {
		t.Errorf("first asset = %v", first)
	}
	if strings.Contains(recorder.Body.String(), "/var/lib") || strings.Contains(recorder.Body.String(), "bundle") {
		t.Error("detail response leaked filesystem paths")
	}

	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/8", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")
	// OpenAPI strict routing rejects a non-numeric path id before the handler.
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/abc", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/0", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")

	service.getJob = func(context.Context, int64) (pdftools.JobDetail, error) {
		return pdftools.JobDetail{}, errors.New("db down")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestPDFToolsUpdateMarkdown(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	service.updateMarkdown = func(_ context.Context, id int64, markdown string) (pdftools.JobDetail, error) {
		detail := detailFixture(id)
		detail.Job.Markdown = &markdown
		return detail, nil
	}

	recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/7/markdown", []byte(`{"markdown":"# Baru ✓"}`), "application/json")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if service.lastUpdateID != 7 || service.lastMarkdown != "# Baru ✓" {
		t.Errorf("service call = id %d markdown %q", service.lastUpdateID, service.lastMarkdown)
	}
	decoded := decodeJSONBody(t, recorder)
	if decoded["markdown"] != "# Baru ✓" || decoded["markdown_bytes"] != float64(len("# Baru ✓")) {
		t.Errorf("update response = %v", decoded)
	}

	// Empty string is allowed by the handler and forwarded to the service.
	service.updateMarkdown = func(_ context.Context, id int64, markdown string) (pdftools.JobDetail, error) {
		detail := detailFixture(id)
		detail.Job.Markdown = &markdown
		return detail, nil
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/7/markdown", []byte(`{"markdown":""}`), "application/json")
	if recorder.Code != http.StatusOK || service.lastMarkdown != "" {
		t.Errorf("empty markdown update = status %d, markdown %q", recorder.Code, service.lastMarkdown)
	}

	// Strict JSON validation: none of these may reach the service.
	callsBefore := service.updateCalls
	invalidBodies := map[string][]byte{
		"unknown field":   []byte(`{"markdown":"x","extra":1}`),
		"missing field":   []byte(`{}`),
		"null markdown":   []byte(`{"markdown":null}`),
		"wrong type":      []byte(`{"markdown":5}`),
		"array body":      []byte(`["x"]`),
		"trailing object": []byte(`{"markdown":"x"}{"markdown":"y"}`),
		"invalid json":    []byte(`{"markdown":`),
		"empty body":      []byte(``),
		"invalid utf8":    []byte("{\"markdown\":\"\xff\"}"),
	}
	for name, body := range invalidBodies {
		t.Run(name, func(t *testing.T) {
			recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/7/markdown", body, "application/json")
			assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		})
	}
	if service.updateCalls != callsBefore {
		t.Errorf("invalid markdown bodies reached the service %d times", service.updateCalls-callsBefore)
	}

	// Body larger than the escaped-JSON allowance is rejected before decoding.
	oversizedBody := []byte(`{"markdown":"` + strings.Repeat("a", 6<<20) + `"}`)
	recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/7/markdown", oversizedBody, "application/json")
	assertErrorEnvelope(t, recorder, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")

	errorCases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "not editable", err: pdftools.ErrJobNotEditable, status: 409, code: "JOB_NOT_EDITABLE"},
		{name: "not found", err: pdftools.ErrJobNotFound, status: 404, code: "NOT_FOUND"},
		{name: "too large", err: pdftools.ErrMarkdownTooLarge, status: 422, code: "MARKDOWN_TOO_LARGE"},
		{name: "invalid text", err: pdftools.ErrMarkdownInvalid, status: 422, code: "VALIDATION_ERROR"},
		{name: "internal", err: errors.New("db down"), status: 500, code: "INTERNAL_ERROR"},
	}
	for _, test := range errorCases {
		t.Run(test.name, func(t *testing.T) {
			service.updateMarkdown = func(context.Context, int64, string) (pdftools.JobDetail, error) {
				return pdftools.JobDetail{}, test.err
			}
			recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/7/markdown", []byte(`{"markdown":"x"}`), "application/json")
			assertErrorEnvelope(t, recorder, test.status, test.code)
		})
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/jobs/abc/markdown", []byte(`{"markdown":"x"}`), "application/json")
	assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestPDFToolsDownloadZip(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	archive := []byte("PK\x03\x04contoh-arsip")
	service.buildImportZip = func(context.Context, int64) ([]byte, error) {
		return archive, nil
	}
	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/download", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", got)
	}
	if got := recorder.Header().Get("Content-Disposition"); got != `attachment; filename="pdf-soal-7.zip"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := recorder.Header().Get("Content-Length"); got != fmt.Sprint(len(archive)) {
		t.Errorf("Content-Length = %q, want %d", got, len(archive))
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if !bytes.Equal(recorder.Body.Bytes(), archive) {
		t.Error("download body mismatch")
	}

	errorCases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "not found", err: pdftools.ErrJobNotFound, status: 404, code: "NOT_FOUND"},
		{name: "not ready", err: pdftools.ErrJobNotReady, status: 409, code: "JOB_NOT_READY"},
		{name: "markdown too large", err: &pdftools.ExportError{Code: "MARKDOWN_TOO_LARGE", Message: "Markdown melebihi batas"}, status: 422, code: "MARKDOWN_TOO_LARGE"},
		{name: "asset missing", err: &pdftools.ExportError{Code: "ASSET_MISSING", Message: "Aset hilang"}, status: 422, code: "ASSET_MISSING"},
		{name: "asset reference invalid", err: &pdftools.ExportError{Code: "ASSET_REFERENCE_INVALID", Message: "Referensi tidak didukung"}, status: 422, code: "ASSET_REFERENCE_INVALID"},
		{name: "export too large", err: &pdftools.ExportError{Code: "EXPORT_TOO_LARGE", Message: "Terlalu besar"}, status: 422, code: "EXPORT_TOO_LARGE"},
		{name: "internal", err: errors.New("disk error"), status: 500, code: "INTERNAL_ERROR"},
	}
	for _, test := range errorCases {
		t.Run(test.name, func(t *testing.T) {
			service.buildImportZip = func(context.Context, int64) ([]byte, error) {
				return nil, test.err
			}
			recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/download", nil, "")
			errorValue := assertErrorEnvelope(t, recorder, test.status, test.code)
			var exportErr *pdftools.ExportError
			if errors.As(test.err, &exportErr) && errorValue["message"] != exportErr.Message {
				t.Errorf("message = %v, want %q", errorValue["message"], exportErr.Message)
			}
		})
	}
}

func TestPDFToolsAssetEndpoint(t *testing.T) {
	service := &stubPDFToolsService{}
	server := newPDFToolsTestServer(t, service)
	body := []byte("\x89PNG\r\n\x1a\ncontoh")
	filePath := filepath.Join(t.TempDir(), "asset.bin")
	if err := os.WriteFile(filePath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	service.openAsset = func(_ context.Context, _ int64, name string) (pdftools.AssetFile, error) {
		file, err := os.Open(filePath)
		if err != nil {
			return pdftools.AssetFile{}, err
		}
		return pdftools.AssetFile{File: file, Asset: pdftools.Asset{Name: name, Kind: "figure", Mime: "image/png", Bytes: int64(len(body))}}, nil
	}
	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/figure-p0001-q0001-0001.png", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if service.lastOpenID != 7 || service.lastOpenName != "figure-p0001-q0001-0001.png" {
		t.Errorf("service call = id %d name %q", service.lastOpenID, service.lastOpenName)
	}
	headers := map[string]string{
		"Content-Type":           "image/png",
		"Content-Length":         fmt.Sprint(len(body)),
		"Cache-Control":          "private, no-store",
		"X-Content-Type-Options": "nosniff",
	}
	for key, want := range headers {
		if got := recorder.Header().Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if !bytes.Equal(recorder.Body.Bytes(), body) {
		t.Error("asset body mismatch")
	}

	callsBefore := service.openCalls
	for _, name := range []string{"secret.svg", "notes.txt", "page-0001.pdf", "page-0001.html"} {
		recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/"+name, nil, "")
		assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")
	}
	if service.openCalls != callsBefore {
		t.Errorf("invalid asset names reached the service: %d calls", service.openCalls-callsBefore)
	}
	// A traversal-shaped request is normalized/redirected or rejected by the
	// mux and must never reach the asset service.
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/a..b.png", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")
	if service.openCalls != callsBefore {
		t.Errorf("invalid asset name reached the service: %d calls", service.openCalls-callsBefore)
	}

	service.openAsset = func(context.Context, int64, string) (pdftools.AssetFile, error) {
		return pdftools.AssetFile{}, pdftools.ErrAssetNotFound
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/missing.png", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")

	service.openAsset = func(context.Context, int64, string) (pdftools.AssetFile, error) {
		return pdftools.AssetFile{}, pdftools.ErrJobNotFound
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/missing.png", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")

	service.openAsset = func(context.Context, int64, string) (pdftools.AssetFile, error) {
		return pdftools.AssetFile{}, errors.New("io error")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/jobs/7/assets/missing.png", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestPDFToolsDeleteJob(t *testing.T) {
	service := &stubPDFToolsService{deleteJob: func(context.Context, int64) error { return nil }}
	server := newPDFToolsTestServer(t, service)
	recorder := server.do(t, pdfAdminUserID, http.MethodDelete, "/v1/admin/pdf-tools/jobs/7", nil, "")
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body: %s)", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("204 body = %q, want empty", recorder.Body.String())
	}
	if service.lastDeleteID != 7 {
		t.Errorf("service id = %d, want 7", service.lastDeleteID)
	}

	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{err: pdftools.ErrJobNotFound, status: 404, code: "NOT_FOUND"},
		{err: pdftools.ErrJobActive, status: 409, code: "JOB_ACTIVE"},
		{err: errors.New("fs error"), status: 500, code: "INTERNAL_ERROR"},
	} {
		service.deleteJob = func(context.Context, int64) error { return test.err }
		recorder = server.do(t, pdfAdminUserID, http.MethodDelete, "/v1/admin/pdf-tools/jobs/7", nil, "")
		assertErrorEnvelope(t, recorder, test.status, test.code)
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodDelete, "/v1/admin/pdf-tools/jobs/abc", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestPDFToolsUnknownRouteAndMethod(t *testing.T) {
	server := newPDFToolsTestServer(t, &stubPDFToolsService{})
	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/lain", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")

	recorder = server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs/7/download", nil, "")
	// The sub-mux has a JSON catch-all for unknown routes, so a wrong method on
	// a known path falls through to the same JSON 404 as other admin resources.
	assertErrorEnvelope(t, recorder, http.StatusNotFound, "NOT_FOUND")
}

func TestPDFToolsUploadProviderConfigErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		code string
	}{
		{name: "provider not configured", err: pdfjobs.ErrProviderNotConfigured, code: "PROVIDER_NOT_CONFIGURED"},
		{name: "stored key unreadable", err: pdfjobs.ErrProviderKeyUnreadable, code: "PROVIDER_KEY_UNREADABLE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &stubPDFToolsService{createJob: func(context.Context, int64, string, []byte) (entity.PDFJob, error) {
				return entity.PDFJob{}, test.err
			}}
			server := newPDFToolsTestServer(t, service)
			body, contentType := multipartFileBody(t, "file", "soal.pdf", []byte("%PDF-1.7\n"))
			recorder := server.do(t, pdfAdminUserID, http.MethodPost, "/v1/admin/pdf-tools/jobs", body, contentType)
			errorValue := assertErrorEnvelope(t, recorder, http.StatusConflict, test.code)
			message := errorValue["message"].(string)
			if !strings.Contains(message, "Pengaturan PDF Tools") {
				t.Errorf("message = %q, want actionable settings pointer", message)
			}
			if service.createCalls != 1 {
				t.Errorf("service calls = %d, want 1", service.createCalls)
			}
		})
	}
}

func TestPDFToolsGetSettings(t *testing.T) {
	service := &stubPDFToolsService{}
	settings := &stubPDFToolSettingsService{}
	server := newPDFToolsTestServerWithSettings(t, service, settings)

	recorder := server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	decoded := decodeJSONBody(t, recorder)
	if decoded["base_url"] != "https://vision.example.test/v1" || decoded["model_name"] != "provider/vision-model" {
		t.Errorf("settings metadata = %v", decoded)
	}
	if decoded["api_key_set"] != true || decoded["configured"] != true || decoded["source"] != "database" {
		t.Errorf("settings flags = %v", decoded)
	}
	if decoded["updated_at"] != "2026-12-24T11:05:06+07:00" {
		t.Errorf("updated_at = %v, want GMT+7 RFC3339", decoded["updated_at"])
	}
	for _, forbidden := range []string{"api_key", "api_key_ciphertext", "ciphertext"} {
		if _, exists := decoded[forbidden]; exists {
			t.Errorf("settings response must not include %q", forbidden)
		}
	}
	if len(decoded) != 6 {
		t.Errorf("settings response has %d fields, want exactly 6: %v", len(decoded), decoded)
	}

	// Env fallback / unconfigured shapes: updated_at null, empty strings preserved.
	settings.metadata = func(context.Context) (pdftools.SettingsMetadata, error) {
		return pdftools.SettingsMetadata{BaseURL: "https://env.example.test/v1", ModelName: "env-model", APIKeySet: true, Configured: true, Source: "env"}, nil
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "")
	decoded = decodeJSONBody(t, recorder)
	if recorder.Code != http.StatusOK || decoded["source"] != "env" || decoded["configured"] != true || decoded["updated_at"] != nil {
		t.Errorf("env settings response = %d %v", recorder.Code, decoded)
	}

	settings.metadata = func(context.Context) (pdftools.SettingsMetadata, error) {
		return pdftools.SettingsMetadata{APIKeySet: false, Configured: false, Source: "none"}, nil
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "")
	decoded = decodeJSONBody(t, recorder)
	if decoded["base_url"] != "" || decoded["model_name"] != "" || decoded["configured"] != false || decoded["api_key_set"] != false || decoded["source"] != "none" || decoded["updated_at"] != nil {
		t.Errorf("none settings response = %v", decoded)
	}

	settings.metadata = func(context.Context) (pdftools.SettingsMetadata, error) {
		return pdftools.SettingsMetadata{}, errors.New("db down")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")

	// Without a settings service the endpoint is unavailable even if jobs service exists.
	partial := newPDFToolsTestServerWithSettings(t, service, nil)
	recorder = partial.do(t, pdfAdminUserID, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE")
}

func TestPDFToolsUpdateSettings(t *testing.T) {
	service := &stubPDFToolsService{}
	settings := &stubPDFToolSettingsService{}
	server := newPDFToolsTestServerWithSettings(t, service, settings)
	updatedAt := time.Date(2026, 12, 24, 4, 5, 6, 0, time.UTC)
	const plainKey = "plain-secret-api-key-xyz"
	settings.update = func(_ context.Context, updatedBy int64, input pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error) {
		return pdftools.SettingsMetadata{
			BaseURL: "https://vision.example.test/v1", ModelName: "provider/vision-model",
			APIKeySet: true, Configured: true, Source: "database", UpdatedAt: &updatedAt,
		}, nil
	}

	body := []byte(`{"base_url":" https://vision.example.test/v1/ ","model_name":" provider/vision-model ","api_key":"` + plainKey + `"}`)
	recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", body, "application/json")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if settings.lastBy != pdfAdminUserID {
		t.Errorf("updated_by = %d, want %d", settings.lastBy, pdfAdminUserID)
	}
	if settings.lastInput.BaseURL != " https://vision.example.test/v1/ " || settings.lastInput.ModelName != " provider/vision-model " || settings.lastInput.APIKey != plainKey {
		t.Errorf("service input = %+v, want raw trimmed-by-service values forwarded", settings.lastInput)
	}
	if strings.Contains(recorder.Body.String(), plainKey) {
		t.Fatal("settings response echoed the API key")
	}
	decoded := decodeJSONBody(t, recorder)
	if decoded["configured"] != true || decoded["api_key_set"] != true || decoded["source"] != "database" {
		t.Errorf("response = %v", decoded)
	}
	if _, exists := decoded["api_key"]; exists {
		t.Error("response must not include api_key")
	}

	// Omitted, empty, and null api_key are forwarded as empty (service keeps existing key).
	for name, requestBody := range map[string]string{
		"omitted": `{"base_url":"https://vision.example.test/v1","model_name":"provider/vision-model"}`,
		"empty":   `{"base_url":"https://vision.example.test/v1","model_name":"provider/vision-model","api_key":""}`,
		"spaces":  `{"base_url":"https://vision.example.test/v1","model_name":"provider/vision-model","api_key":"   "}`,
		"null":    `{"base_url":"https://vision.example.test/v1","model_name":"provider/vision-model","api_key":null}`,
	} {
		t.Run("api_key_"+name, func(t *testing.T) {
			recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", []byte(requestBody), "application/json")
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
			}
			if settings.lastInput.APIKey != "" && name == "omitted" {
				t.Errorf("omitted api_key forwarded as %q", settings.lastInput.APIKey)
			}
			if name == "null" && settings.lastInput.APIKey != "" {
				t.Errorf("null api_key forwarded as %q", settings.lastInput.APIKey)
			}
		})
	}

	// Strict JSON validation happens before the service.
	callsBefore := settings.updateCalls
	invalidBodies := map[string][]byte{
		"unknown field":    []byte(`{"base_url":"https://vision.example.test/v1","model_name":"m","extra":1}`),
		"missing base_url": []byte(`{"model_name":"m"}`),
		"missing model":    []byte(`{"base_url":"https://vision.example.test/v1"}`),
		"null base_url":    []byte(`{"base_url":null,"model_name":"m"}`),
		"null model":       []byte(`{"base_url":"https://vision.example.test/v1","model_name":null}`),
		"numeric base_url": []byte(`{"base_url":5,"model_name":"m"}`),
		"numeric api_key":  []byte(`{"base_url":"https://vision.example.test/v1","model_name":"m","api_key":5}`),
		"array body":       []byte(`["x"]`),
		"trailing object":  []byte(`{"base_url":"https://vision.example.test/v1","model_name":"m"}{"x":1}`),
		"invalid json":     []byte(`{"base_url":`),
		"empty body":       []byte(``),
		"invalid utf8":     []byte("{\"base_url\":\"https://vision.example.test/v1\",\"model_name\":\"\xff\"}"),
	}
	for name, requestBody := range invalidBodies {
		t.Run("invalid_"+name, func(t *testing.T) {
			recorder := server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", requestBody, "application/json")
			assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		})
	}
	if settings.updateCalls != callsBefore {
		t.Errorf("invalid settings bodies reached the service %d times", settings.updateCalls-callsBefore)
	}

	// Body over 1 MiB is rejected before decoding.
	oversized := []byte(`{"base_url":"https://vision.example.test/v1","model_name":"m","api_key":"` + strings.Repeat("a", 1<<20) + `"}`)
	recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", oversized, "application/json")
	assertErrorEnvelope(t, recorder, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")

	// Service-side field validation maps to 422 VALIDATION_ERROR with field details.
	for _, field := range []string{"base_url", "model_name", "api_key"} {
		field := field
		settings.update = func(context.Context, int64, pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error) {
			return pdftools.SettingsMetadata{}, &pdftools.ValidationError{Field: field, Message: "nilai tidak valid"}
		}
		recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", []byte(`{"base_url":"x","model_name":"y"}`), "application/json")
		errorValue := assertErrorEnvelope(t, recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		details := errorValue["details"].([]any)
		if got := details[0].(map[string]any)["field"]; got != field {
			t.Errorf("details[0].field = %v, want %q", got, field)
		}
	}

	settings.update = func(context.Context, int64, pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error) {
		return pdftools.SettingsMetadata{}, errors.New("db down")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", []byte(`{"base_url":"https://vision.example.test/v1","model_name":"m"}`), "application/json")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")

	// Missing settings service -> 503 before body parsing.
	partial := newPDFToolsTestServerWithSettings(t, service, nil)
	recorder = partial.do(t, pdfAdminUserID, http.MethodPut, "/v1/admin/pdf-tools/settings", nil, "")
	assertErrorEnvelope(t, recorder, http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE")
}

func TestPDFToolsSettingsConnectionTest(t *testing.T) {
	service := &stubPDFToolsService{}
	settings := &stubPDFToolSettingsService{}
	server := newPDFToolsTestServerWithSettings(t, service, settings)
	const testPath = "/v1/admin/pdf-tools/settings/test"

	// Default stub: connected result, exact 5-field shape.
	recorder := server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(`{}`), "application/json")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	decoded := decodeJSONBody(t, recorder)
	if len(decoded) != 5 {
		t.Errorf("test result has %d fields, want 5: %v", len(decoded), decoded)
	}
	if decoded["ok"] != true || decoded["code"] != "CONNECTED" || decoded["message"] != "Terhubung ke provider AI." || decoded["latency_ms"] != float64(123) || decoded["model_name"] != "provider/vision-model" {
		t.Errorf("result = %v", decoded)
	}
	if settings.lastTestInput != (pdftools.SettingsTestInput{}) {
		t.Errorf("empty body forwarded as %+v, want zero overrides", settings.lastTestInput)
	}
	if service.createCalls != 0 {
		t.Error("settings test must not create jobs")
	}

	// Overrides are forwarded unchanged to the service and never echoed.
	const overrideKey = "override-secret-key-xyz"
	overrideBody := []byte(`{"base_url":"https://override.example.test/v1","model_name":"override-model","api_key":"` + overrideKey + `"}`)
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, testPath, overrideBody, "application/json")
	if recorder.Code != http.StatusOK {
		t.Fatalf("override status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), overrideKey) {
		t.Fatal("test response echoed the API key")
	}
	wantInput := pdftools.SettingsTestInput{BaseURL: "https://override.example.test/v1", ModelName: "override-model", APIKey: overrideKey}
	if settings.lastTestInput != wantInput {
		t.Errorf("override input = %+v, want %+v", settings.lastTestInput, wantInput)
	}

	// Whitespace/empty/null optional fields are forwarded as empty (service falls back).
	for name, tc := range map[string]struct {
		body string
		want pdftools.SettingsTestInput
	}{
		"spaces":     {`{"base_url":"  ","model_name":" ","api_key":"   "}`, pdftools.SettingsTestInput{BaseURL: "  ", ModelName: " ", APIKey: "   "}},
		"null key":   {`{"base_url":"https://override.example.test/v1","model_name":"m","api_key":null}`, pdftools.SettingsTestInput{BaseURL: "https://override.example.test/v1", ModelName: "m"}},
		"empty json": {`{}`, pdftools.SettingsTestInput{}},
	} {
		t.Run("optional_"+name, func(t *testing.T) {
			rec := server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(tc.body), "application/json")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
			if settings.lastTestInput != tc.want {
				t.Errorf("forwarded input = %+v, want %+v", settings.lastTestInput, tc.want)
			}
		})
	}

	// Provider failure codes are returned as 200 {ok:false,...} with fixed messages.
	for _, code := range []string{
		"PROVIDER_AUTH_FAILED", "PROVIDER_MODEL_NOT_FOUND", "PROVIDER_RATE_LIMITED",
		"PROVIDER_UNAVAILABLE", "PROVIDER_UNREACHABLE", "PROVIDER_INVALID_RESPONSE",
	} {
		t.Run(code, func(t *testing.T) {
			settings.testConnection = func(context.Context, pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error) {
				return pdftools.SettingsTestResult{
					OK: false, Code: code, Message: "Pesan aman", LatencyMS: 45, ModelName: "model-uji",
				}, nil
			}
			rec := server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(`{}`), "application/json")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 for provider failure result: %s", rec.Code, rec.Body.String())
			}
			got := decodeJSONBody(t, rec)
			if got["ok"] != false || got["code"] != code || got["message"] != "Pesan aman" || got["latency_ms"] != float64(45) || got["model_name"] != "model-uji" {
				t.Errorf("result = %v", got)
			}
		})
	}
	// Empty-content connected response passes through its specific message.
	settings.testConnection = func(context.Context, pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error) {
		return pdftools.SettingsTestResult{
			OK: true, Code: pdftools.ProviderCodeConnected, Message: pdftools.ProviderMessageConnectedEmpty,
			LatencyMS: 10, ModelName: "model-uji",
		}, nil
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(`{}`), "application/json")
	decoded = decodeJSONBody(t, recorder)
	if decoded["ok"] != true || decoded["code"] != "CONNECTED" || decoded["message"] != "Terhubung, tetapi model tidak mengembalikan konten dalam batas uji." {
		t.Errorf("empty-content connected result = %v", decoded)
	}

	// Strict JSON validation: nothing may reach the service.
	callsBefore := settings.testCalls
	invalidBodies := map[string]struct {
		body  []byte
		field string
	}{
		"unknown field":    {[]byte(`{"base_url":"https://x.test/v1","extra":1}`), "body"},
		"array body":       {[]byte(`[]`), "body"},
		"null body":        {[]byte(`null`), "body"},
		"string body":      {[]byte(`"x"`), "body"},
		"trailing object":  {[]byte(`{}{"a":1}`), "body"},
		"invalid json":     {[]byte(`{`), "body"},
		"empty body":       {[]byte(``), "body"},
		"invalid utf8":     {[]byte("{\"model_name\":\"\xff\"}"), "body"},
		"numeric base_url": {[]byte(`{"base_url":5}`), "base_url"},
		"null base_url":    {[]byte(`{"base_url":null}`), "base_url"},
		"numeric model":    {[]byte(`{"model_name":5}`), "model_name"},
		"null model":       {[]byte(`{"model_name":null}`), "model_name"},
		"numeric api_key":  {[]byte(`{"api_key":5}`), "api_key"},
		"object api_key":   {[]byte(`{"api_key":{"v":1}}`), "api_key"},
	}
	for name, tc := range invalidBodies {
		t.Run("invalid_"+name, func(t *testing.T) {
			rec := server.do(t, pdfAdminUserID, http.MethodPost, testPath, tc.body, "application/json")
			errorValue := assertErrorEnvelope(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
			details := errorValue["details"].([]any)
			if got := details[0].(map[string]any)["field"]; got != tc.field {
				t.Errorf("details[0].field = %v, want %q", got, tc.field)
			}
		})
	}
	if settings.testCalls != callsBefore {
		t.Errorf("invalid test bodies reached the service %d times", settings.testCalls-callsBefore)
	}

	oversized := []byte(`{"api_key":"` + strings.Repeat("a", 1<<20) + `"}`)
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, testPath, oversized, "application/json")
	assertErrorEnvelope(t, recorder, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")
	if settings.testCalls != callsBefore {
		t.Errorf("oversized test body reached the service")
	}

	// Service-side configuration validation maps to 422 with a field.
	for _, field := range []string{"base_url", "model_name", "api_key"} {
		field := field
		settings.testConnection = func(context.Context, pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error) {
			return pdftools.SettingsTestResult{}, &pdftools.ValidationError{Field: field, Message: "konfigurasi belum lengkap"}
		}
		t.Run("validation_"+field, func(t *testing.T) {
			rec := server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(`{}`), "application/json")
			errorValue := assertErrorEnvelope(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
			details := errorValue["details"].([]any)
			if got := details[0].(map[string]any)["field"]; got != field {
				t.Errorf("details[0].field = %v, want %q", got, field)
			}
		})
	}

	settings.testConnection = func(context.Context, pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error) {
		return pdftools.SettingsTestResult{}, errors.New("settings db down")
	}
	recorder = server.do(t, pdfAdminUserID, http.MethodPost, testPath, []byte(`{}`), "application/json")
	assertErrorEnvelope(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")

	// Missing settings service -> 503 before body parsing.
	partial := newPDFToolsTestServerWithSettings(t, service, nil)
	recorder = partial.do(t, pdfAdminUserID, http.MethodPost, testPath, nil, "")
	assertErrorEnvelope(t, recorder, http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE")
}

var _ = io.Discard
var _ = timezone.GMT7
