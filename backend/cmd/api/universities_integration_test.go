package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func TestUniversitiesAndMajorsPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F32_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F32_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	timezone.UseGMT7()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured local PostgreSQL database")
	}
	defer pool.Close()

	suffix := uniqueSuffix(t)
	token := "f32 " + suffix
	slugPrefix := "f32-" + suffix
	province := "Province " + suffix
	adminEmail := "f32-admin-" + suffix + "@example.test"
	userEmail := "f32-user-" + suffix + "@example.test"
	passwordHash, err := auth.HashPassword("f32-integration-password")
	if err != nil {
		t.Fatal("hash integration fixture password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $3, 'F32 admin fixture', 'admin', TRUE, now()),
		       ($2, $3, 'F32 user fixture', 'user', TRUE, now())`, adminEmail, userEmail, passwordHash); err != nil {
		t.Fatal("insert integration users")
	}
	defer deleteUsers(t, pool, adminEmail, userEmail)
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM universities WHERE slug LIKE $1`, slugPrefix+"-%")
	}()

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	authRepository := repository.NewAuth(pool)
	authHandler := handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	universitiesHandler := handler.NewUniversitiesHandler(usecase.NewUniversities(repository.NewUniversities(pool)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithUniversities(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, nil, nil, universitiesHandler)

	adminLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+adminEmail+`","password":"f32-integration-password"}`, nil)
	adminCookie := loginCookie(t, adminLogin)
	defer func() {
		ctx, err := sessions.Load(context.Background(), adminCookie.Value)
		if err == nil {
			_ = sessions.Destroy(ctx)
		}
	}()
	userLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"f32-integration-password"}`, nil)
	userCookie := loginCookie(t, userLogin)
	defer func() {
		ctx, err := sessions.Load(context.Background(), userCookie.Value)
		if err == nil {
			_ = sessions.Destroy(ctx)
		}
	}()

	if response := apiRequest(t, router, http.MethodGet, "/v1/kampus", "", nil); response.Code != http.StatusOK {
		t.Fatalf("anonymous public university list status = %d, want 200", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/universities", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous admin university list status = %d, want 401", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/universities", "", userCookie); response.Code != http.StatusForbidden {
		t.Fatalf("user admin university list status = %d, want 403", response.Code)
	}

	createUniversity := func(name, slug string, provinceValue string, shortName string) api.UniversityAdminDetail {
		t.Helper()
		body := `{"slug":"` + slug + `","name":"` + name + `","short_name":"` + shortName + `","city":"City ` + suffix + `","province":"` + provinceValue + `","logo_url":"https://example.test/logo.png","website_url":"https://example.test","description":"temporary F32 fixture"}`
		response := apiRequest(t, router, http.MethodPost, "/v1/admin/universities", body, adminCookie)
		return universityAdminDetailResponseForTest(t, response, http.StatusCreated)
	}

	first := createUniversity("Aa "+token+" University", slugPrefix+"-a", province, "SIGMA "+suffix)
	second := createUniversity("Bb "+token+" University", slugPrefix+"-b", province, "BETA "+suffix)
	third := createUniversity("Cc "+token+" University", slugPrefix+"-c", "Other "+province, "GAMMA "+suffix)
	if duplicate := apiRequest(t, router, http.MethodPost, "/v1/admin/universities", `{"slug":"`+slugPrefix+`-a","name":"Duplicate"}`, adminCookie); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate university slug status = %d, want 409", duplicate.Code)
	}
	for _, invalidBody := range []string{
		`{}`,
		`{"slug":null,"name":"Invalid"}`,
		`{"slug":"` + slugPrefix + `-invalid","name":"Invalid","unexpected":true}`,
	} {
		if response := apiRequest(t, router, http.MethodPost, "/v1/admin/universities", invalidBody, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid university create status = %d, want 422", response.Code)
		}
	}

	query := "/v1/kampus?q=" + url.QueryEscape(strings.ToUpper(token)) + "&province=" + url.QueryEscape(strings.ToLower(province)) + "&per_page=1"
	firstPageResponse := apiRequest(t, router, http.MethodGet, query, "", nil)
	var firstPage api.UniversityPage
	if firstPageResponse.Code != http.StatusOK || json.Unmarshal(firstPageResponse.Body.Bytes(), &firstPage) != nil || len(firstPage.Data) != 1 || firstPage.Data[0].Id != first.Id || firstPage.Meta.Page != 1 || firstPage.Meta.PerPage != 1 || firstPage.Meta.Total != 2 || firstPage.Meta.TotalPages != 2 {
		t.Fatal("public query filters, default page metadata, or stable first page did not match")
	}
	secondPageResponse := apiRequest(t, router, http.MethodGet, "/v1/kampus?q="+url.QueryEscape(token)+"&province="+url.QueryEscape(province)+"&page=2&per_page=1", "", nil)
	var secondPage api.UniversityPage
	if secondPageResponse.Code != http.StatusOK || json.Unmarshal(secondPageResponse.Body.Bytes(), &secondPage) != nil || len(secondPage.Data) != 1 || secondPage.Data[0].Id != second.Id || secondPage.Meta.Page != 2 || secondPage.Meta.Total != 2 {
		t.Fatal("public second page did not preserve stable name ordering")
	}
	allByQuery := apiRequest(t, router, http.MethodGet, "/v1/kampus?q="+url.QueryEscape(strings.ToUpper(token)), "", nil)
	var allPage api.UniversityPage
	if allByQuery.Code != http.StatusOK || json.Unmarshal(allByQuery.Body.Bytes(), &allPage) != nil || allPage.Meta.Total < 3 || allPage.Meta.Page != 1 || allPage.Meta.PerPage != 20 {
		t.Fatal("public q search was not case-insensitive across university names")
	}
	maxPageResponse := apiRequest(t, router, http.MethodGet, "/v1/kampus?q="+url.QueryEscape(token)+"&per_page=100", "", nil)
	var maxPage api.UniversityPage
	if maxPageResponse.Code != http.StatusOK || json.Unmarshal(maxPageResponse.Body.Bytes(), &maxPage) != nil || maxPage.Meta.PerPage != 100 {
		t.Fatal("public university pagination did not accept the maximum page size")
	}
	shortNameSearch := apiRequest(t, router, http.MethodGet, "/v1/kampus?q="+url.QueryEscape("sigma "+suffix), "", nil)
	var shortNamePage api.UniversityPage
	if shortNameSearch.Code != http.StatusOK || json.Unmarshal(shortNameSearch.Body.Bytes(), &shortNamePage) != nil || shortNamePage.Meta.Total != 1 || shortNamePage.Data[0].Id != first.Id {
		t.Fatal("public q search did not match short_name case-insensitively")
	}
	legacyDegreeUniversity := createUniversity("Legacy "+token+" University", slugPrefix+"-legacy", "Legacy "+province, "LEGACY "+suffix)
	if _, err := pool.Exec(context.Background(), `INSERT INTO majors (university_id, name, degree) VALUES ($1, $2, NULL)`, legacyDegreeUniversity.Id, "Legacy degree row "+suffix); err != nil {
		t.Fatal("insert legacy nullable degree fixture")
	}
	if legacyDetail := apiRequest(t, router, http.MethodGet, "/v1/kampus/"+legacyDegreeUniversity.Slug, "", nil); legacyDetail.Code != http.StatusInternalServerError {
		t.Fatalf("public legacy null degree detail status = %d, want 500", legacyDetail.Code)
	}
	adminList := apiRequest(t, router, http.MethodGet, "/v1/admin/universities?q="+url.QueryEscape(strings.ToUpper(token))+"&per_page=1", "", adminCookie)
	var adminPage api.UniversityAdminPage
	if adminList.Code != http.StatusOK || json.Unmarshal(adminList.Body.Bytes(), &adminPage) != nil || len(adminPage.Data) != 1 || adminPage.Data[0].Id != first.Id || adminPage.Meta.Total < 3 || adminPage.Meta.TotalPages < 3 {
		t.Fatal("admin university listing did not filter and paginate in stable order")
	}
	for _, invalidQuery := range []string{"page=0", "page=not-a-number", "per_page=101", "per_page=not-a-number"} {
		if response := apiRequest(t, router, http.MethodGet, "/v1/kampus?"+invalidQuery, "", nil); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid public pagination %q status = %d, want 422", invalidQuery, response.Code)
		}
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/universities?page=not-a-number", "", adminCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid admin pagination status = %d, want 422", response.Code)
	}

	createMajor := func(universityID int64, name, degree, description string, grade string) api.MajorAdmin {
		t.Helper()
		body := `{"name":"` + name + `","degree":"` + degree + `","description":"` + description + `","passing_grade":` + grade + `}`
		path := "/v1/admin/universities/" + strconv.FormatInt(universityID, 10) + "/majors"
		response := apiRequest(t, router, http.MethodPost, path, body, adminCookie)
		return majorAdminResponseForTest(t, response, http.StatusCreated)
	}
	if missingParent := apiRequest(t, router, http.MethodPost, "/v1/admin/universities/9223372036854775807/majors", `{"name":"Missing Parent","degree":"S1"}`, adminCookie); missingParent.Code != http.StatusNotFound {
		t.Fatalf("major with missing university status = %d, want 404", missingParent.Code)
	}
	if missingZeroParent := apiRequest(t, router, http.MethodPost, "/v1/admin/universities/0/majors", `{"name":"Missing Parent","degree":"S1"}`, adminCookie); missingZeroParent.Code != http.StatusNotFound {
		t.Fatalf("major with zero university id status = %d, want 404", missingZeroParent.Code)
	}
	if badMajor := apiRequest(t, router, http.MethodPost, "/v1/admin/universities/"+strconv.FormatInt(first.Id, 10)+"/majors", `{"name":"Invalid","degree":null}`, adminCookie); badMajor.Code != http.StatusUnprocessableEntity {
		t.Fatalf("major with null degree status = %d, want 422", badMajor.Code)
	}
	zeta := createMajor(first.Id, "Zeta Systems "+suffix, "S1", "keep description", "85.5")
	appliedOne := createMajor(first.Id, "Applied Science "+suffix, "D3", "first major", "72")
	appliedTwo := createMajor(first.Id, "Applied Science "+suffix, "D4", "second major", "null")
	createdAtDB := universityCreatedAt(t, pool, first.Id)
	if !first.CreatedAt.Equal(createdAtDB) {
		t.Fatal("university timestamp did not preserve the database instant")
	}
	if _, offset := first.CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("admin university timestamp was not represented in fixed GMT+7")
	}
	if _, offset := zeta.CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("admin major timestamp was not represented in fixed GMT+7")
	}

	publicDetailResponse := apiRequest(t, router, http.MethodGet, "/v1/kampus/"+first.Slug, "", nil)
	var publicDetail api.UniversityDetail
	if publicDetailResponse.Code != http.StatusOK || json.Unmarshal(publicDetailResponse.Body.Bytes(), &publicDetail) != nil || len(publicDetail.Majors) != 3 {
		t.Fatal("public university detail did not include its majors")
	}
	if publicDetail.Majors[0].Id != appliedOne.Id || publicDetail.Majors[1].Id != appliedTwo.Id || publicDetail.Majors[2].Id != zeta.Id {
		t.Fatal("public detail majors were not ordered by name and then id")
	}
	adminDetailResponse := apiRequest(t, router, http.MethodGet, "/v1/admin/universities/"+strconv.FormatInt(first.Id, 10), "", adminCookie)
	var adminDetail api.UniversityAdminDetail
	if adminDetailResponse.Code != http.StatusOK || json.Unmarshal(adminDetailResponse.Body.Bytes(), &adminDetail) != nil || len(adminDetail.Majors) != 3 || adminDetail.Majors[0].Id != appliedOne.Id || adminDetail.Majors[1].Id != appliedTwo.Id {
		t.Fatal("admin university detail did not include ordered major associations")
	}
	if missing := apiRequest(t, router, http.MethodGet, "/v1/kampus/does-not-exist-"+suffix, "", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("missing public university status = %d, want 404", missing.Code)
	}

	preserveUniversity := apiRequest(t, router, http.MethodPatch, "/v1/admin/universities/"+strconv.FormatInt(first.Id, 10), `{"name":"Updated `+token+` University"}`, adminCookie)
	var preserved api.UniversityAdminDetail
	if preserveUniversity.Code != http.StatusOK || json.Unmarshal(preserveUniversity.Body.Bytes(), &preserved) != nil || preserved.ShortName == nil || *preserved.ShortName != "SIGMA "+suffix || preserved.City == nil || preserved.Province == nil || *preserved.Province != province || preserved.WebsiteUrl == nil {
		t.Fatal("university PATCH did not preserve fields omitted from the request")
	}
	clearUniversity := apiRequest(t, router, http.MethodPatch, "/v1/admin/universities/"+strconv.FormatInt(first.Id, 10), `{"short_name":null,"city":null}`, adminCookie)
	var cleared api.UniversityAdminDetail
	if clearUniversity.Code != http.StatusOK || json.Unmarshal(clearUniversity.Body.Bytes(), &cleared) != nil || cleared.ShortName != nil || cleared.City != nil || cleared.Province == nil || *cleared.Province != province {
		t.Fatal("university PATCH did not clear explicit null fields while preserving omitted fields")
	}
	for _, invalidBody := range []string{`{}`, `{"slug":null}`, `{"unknown":true}`, `{"name":null}`} {
		if response := apiRequest(t, router, http.MethodPatch, "/v1/admin/universities/"+strconv.FormatInt(first.Id, 10), invalidBody, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid university PATCH status = %d, want 422", response.Code)
		}
	}

	preserveMajor := apiRequest(t, router, http.MethodPatch, "/v1/admin/majors/"+strconv.FormatInt(zeta.Id, 10), `{"name":"Updated Zeta `+suffix+`"}`, adminCookie)
	var preservedMajor api.MajorAdmin
	if preserveMajor.Code != http.StatusOK || json.Unmarshal(preserveMajor.Body.Bytes(), &preservedMajor) != nil || preservedMajor.Degree != api.S1 || preservedMajor.Description == nil || *preservedMajor.Description != "keep description" || preservedMajor.PassingGrade == nil || *preservedMajor.PassingGrade != 85.5 {
		t.Fatal("major PATCH did not preserve omitted values")
	}
	clearMajor := apiRequest(t, router, http.MethodPatch, "/v1/admin/majors/"+strconv.FormatInt(zeta.Id, 10), `{"description":null,"passing_grade":null}`, adminCookie)
	var clearedMajor api.MajorAdmin
	if clearMajor.Code != http.StatusOK || json.Unmarshal(clearMajor.Body.Bytes(), &clearedMajor) != nil || clearedMajor.Description != nil || clearedMajor.PassingGrade != nil || clearedMajor.Degree != api.S1 {
		t.Fatal("major PATCH did not clear explicit null fields and preserve omitted degree")
	}
	for _, invalidBody := range []string{`{}`, `{"degree":null}`, `{"unknown":true}`, `{"degree":"M1"}`} {
		if response := apiRequest(t, router, http.MethodPatch, "/v1/admin/majors/"+strconv.FormatInt(zeta.Id, 10), invalidBody, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid major PATCH status = %d, want 422", response.Code)
		}
	}
	if missingMajor := apiRequest(t, router, http.MethodPatch, "/v1/admin/majors/9223372036854775807", `{"name":"Missing"}`, adminCookie); missingMajor.Code != http.StatusNotFound {
		t.Fatalf("missing major PATCH status = %d, want 404", missingMajor.Code)
	}
	if deleted := apiRequest(t, router, http.MethodDelete, "/v1/admin/majors/"+strconv.FormatInt(appliedTwo.Id, 10), "", adminCookie); deleted.Code != http.StatusNoContent {
		t.Fatalf("major DELETE status = %d, want 204", deleted.Code)
	}
	if missing := apiRequest(t, router, http.MethodDelete, "/v1/admin/majors/9223372036854775807", "", adminCookie); missing.Code != http.StatusNotFound {
		t.Fatalf("missing major DELETE status = %d, want 404", missing.Code)
	}

	cascadeMajor := createMajor(third.Id, "Cascade Major "+suffix, "S1", "temporary", "null")
	if deleted := apiRequest(t, router, http.MethodDelete, "/v1/admin/universities/"+strconv.FormatInt(third.Id, 10), "", adminCookie); deleted.Code != http.StatusNoContent {
		t.Fatalf("university DELETE status = %d, want 204", deleted.Code)
	}
	var remainingMajors int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM majors WHERE id = $1`, cascadeMajor.Id).Scan(&remainingMajors); err != nil || remainingMajors != 0 {
		t.Fatal("deleting a university did not cascade to its majors")
	}
	if missing := apiRequest(t, router, http.MethodDelete, "/v1/admin/universities/9223372036854775807", "", adminCookie); missing.Code != http.StatusNotFound {
		t.Fatalf("missing university DELETE status = %d, want 404", missing.Code)
	}
}

func universityAdminDetailResponseForTest(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.UniversityAdminDetail {
	t.Helper()
	var value api.UniversityAdminDetail
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("university response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func majorAdminResponseForTest(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.MajorAdmin {
	t.Helper()
	var value api.MajorAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("major response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func universityCreatedAt(t *testing.T, pool *pgxpool.Pool, id int64) time.Time {
	t.Helper()
	var createdAt time.Time
	if err := pool.QueryRow(context.Background(), `SELECT created_at FROM universities WHERE id = $1`, id).Scan(&createdAt); err != nil {
		t.Fatal("read university timestamp")
	}
	return createdAt
}
