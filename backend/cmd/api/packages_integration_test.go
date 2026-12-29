package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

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
	"mahasigma/backend/internal/upload"
	"mahasigma/backend/internal/usecase"
)

func TestPackagesAndUploadsPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F34_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F34_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	timezone.UseGMT7()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured PostgreSQL database")
	}
	defer pool.Close()

	suffix := uniqueSuffix(t)
	prefix := "f34-" + suffix
	adminEmail := prefix + "-admin@example.test"
	userEmail := prefix + "-user@example.test"
	passwordHash, err := auth.HashPassword("f34-integration-password")
	if err != nil {
		t.Fatal("hash integration fixture password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $3, 'F34 admin fixture', 'admin', TRUE, now()),
		       ($2, $3, 'F34 user fixture', 'user', TRUE, now())`, adminEmail, userEmail, passwordHash); err != nil {
		t.Fatal("insert integration users")
	}
	defer deleteUsers(t, pool, adminEmail, userEmail)
	defer func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM entitlements WHERE package_id IN (SELECT id FROM packages WHERE slug LIKE $1)`, prefix+"-%"); err != nil {
			t.Error("clean package entitlements")
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM orders WHERE package_id IN (SELECT id FROM packages WHERE slug LIKE $1)`, prefix+"-%"); err != nil {
			t.Error("clean package orders")
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM packages WHERE slug LIKE $1`, prefix+"-%"); err != nil {
			t.Error("clean package fixtures")
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM tryouts WHERE slug LIKE $1`, prefix+"-%"); err != nil {
			t.Error("clean tryout fixtures")
		}
	}()

	var userID int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, userEmail).Scan(&userID); err != nil {
		t.Fatal("read integration user id")
	}
	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	authRepository := repository.NewAuth(pool)
	authHandler := handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	uploadStore := mustUploadStore(t)
	packagesHandler := handler.NewPackagesHandler(usecase.NewPackages(repository.NewPackages(pool)), uploadStore)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithPackages(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, nil, nil, nil, nil, packagesHandler, uploadStore.Directory())

	adminLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+adminEmail+`","password":"f34-integration-password"}`, nil)
	adminCookie := loginCookie(t, adminLogin)
	defer destroySession(t, sessions, adminCookie)
	userLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"f34-integration-password"}`, nil)
	userCookie := loginCookie(t, userLogin)
	defer destroySession(t, sessions, userCookie)

	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/packages", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous admin packages status = %d, want 401", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/packages", "", userCookie); response.Code != http.StatusForbidden {
		t.Fatalf("user admin packages status = %d, want 403", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages", "", nil); response.Code != http.StatusOK {
		t.Fatalf("anonymous public packages status = %d, want 200", response.Code)
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/admin/uploads", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous upload status = %d, want 401", response.Code)
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/admin/uploads", "", userCookie); response.Code != http.StatusForbidden {
		t.Fatalf("user upload status = %d, want 403", response.Code)
	}

	publicPackage := createPackageFixture(t, router, adminCookie, map[string]any{
		"slug": prefix + "-public", "name": "F34 Public " + suffix, "description": "public description",
		"price": 100, "original_price": 150, "duration_days": 30,
		"cover_image_url": "https://example.test/f34-cover.png", "status": "active",
	})
	draftPackage := createPackageFixture(t, router, adminCookie, map[string]any{
		"slug": prefix + "-draft", "name": "F34 Draft " + suffix, "price": 0,
		"duration_days": 0, "status": "draft",
	})
	archivedPackage := createPackageFixture(t, router, adminCookie, map[string]any{
		"slug": prefix + "-archived", "name": "F34 Archived " + suffix, "price": 20,
		"duration_days": 365, "status": "archived",
	})
	patchPackage := createPackageFixture(t, router, adminCookie, map[string]any{
		"slug": prefix + "-patch", "name": "F34 Patch Original " + suffix, "description": "keep description",
		"price": 100, "original_price": 150, "duration_days": 10,
		"cover_image_url": "https://example.test/original.png", "status": "draft",
	})
	deletePackage := createPackageFixture(t, router, adminCookie, map[string]any{
		"slug": prefix + "-delete", "name": "F34 Delete " + suffix, "price": 10,
		"duration_days": 1, "status": "draft",
	})

	for _, invalidBody := range []string{
		`{}`, `{"slug":"` + prefix + `-bad-price","name":"Invalid","price":-1,"duration_days":1,"status":"draft"}`,
		`{"slug":"` + prefix + `-bad-original","name":"Invalid","price":100,"original_price":99,"duration_days":1,"status":"draft"}`,
		`{"slug":"` + prefix + `-bad-null","name":null,"price":100,"duration_days":1,"status":"draft"}`,
		`{"slug":"` + prefix + `-extra","name":"Invalid","price":1,"duration_days":1,"status":"draft","unexpected":true}`,
	} {
		if response := apiRequest(t, router, http.MethodPost, "/v1/admin/packages", invalidBody, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid package create status = %d, want 422", response.Code)
		}
	}
	duplicate := `{"slug":"` + publicPackage.Slug + `","name":"Duplicate","price":1,"duration_days":1,"status":"draft"}`
	if response := apiRequest(t, router, http.MethodPost, "/v1/admin/packages", duplicate, adminCookie); response.Code != http.StatusConflict {
		t.Fatalf("duplicate package slug status = %d, want 409", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages/"+draftPackage.Slug, "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("draft public package detail status = %d, want 404", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages/"+archivedPackage.Slug, "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("archived public package detail status = %d, want 404", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages/missing-"+suffix, "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("missing public package detail status = %d, want 404", response.Code)
	}

	publicList := apiRequest(t, router, http.MethodGet, "/v1/shop/packages?page=1&per_page=2", "", nil)
	var publicPage api.PackagePage
	if publicList.Code != http.StatusOK || json.Unmarshal(publicList.Body.Bytes(), &publicPage) != nil {
		t.Fatal("decode public package list")
	}
	var activeCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM packages WHERE status = 'active'`).Scan(&activeCount); err != nil {
		t.Fatal("count public package fixtures")
	}
	if publicPage.Meta.Page != 1 || publicPage.Meta.PerPage != 2 || publicPage.Meta.Total != activeCount || publicPage.Meta.TotalPages != packageTotalPages(activeCount, 2) || len(publicPage.Data) != min(activeCount, 2) {
		t.Fatal("public package pagination metadata or active-only count is incorrect")
	}
	if publicList.Code == http.StatusOK {
		assertPackageIDsMatchQuery(t, pool, publicPage.Data, `SELECT id FROM packages WHERE status = 'active' ORDER BY name ASC, id ASC LIMIT 2 OFFSET 0`)
	}
	publicPageTwoResponse := apiRequest(t, router, http.MethodGet, "/v1/shop/packages?page=2&per_page=2", "", nil)
	if publicPageTwoResponse.Code != http.StatusOK || json.Unmarshal(publicPageTwoResponse.Body.Bytes(), &publicPage) != nil || publicPage.Meta.Total != activeCount || publicPage.Meta.TotalPages != packageTotalPages(activeCount, 2) {
		t.Fatal("public package second page metadata is incorrect")
	}
	assertPackageIDsMatchQuery(t, pool, publicPage.Data, `SELECT id FROM packages WHERE status = 'active' ORDER BY name ASC, id ASC LIMIT 2 OFFSET 2`)
	for _, query := range []string{"page=0", "page=invalid", "per_page=101", "per_page=invalid"} {
		if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages?"+query, "", nil); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid public package pagination status = %d, want 422", response.Code)
		}
	}

	adminList := apiRequest(t, router, http.MethodGet, "/v1/admin/packages?status=draft&page=1&per_page=2", "", adminCookie)
	var adminPage api.PackageAdminPage
	if adminList.Code != http.StatusOK || json.Unmarshal(adminList.Body.Bytes(), &adminPage) != nil {
		t.Fatal("decode admin package list")
	}
	var draftCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM packages WHERE status = 'draft'`).Scan(&draftCount); err != nil {
		t.Fatal("count draft packages")
	}
	if adminPage.Meta.Page != 1 || adminPage.Meta.PerPage != 2 || adminPage.Meta.Total != draftCount || adminPage.Meta.TotalPages != packageTotalPages(draftCount, 2) || len(adminPage.Data) != min(draftCount, 2) {
		t.Fatal("admin package status filter or pagination metadata is incorrect")
	}
	assertAdminPackageIDsMatchQuery(t, pool, adminPage.Data, `SELECT id FROM packages WHERE status = 'draft' ORDER BY name ASC, id ASC LIMIT 2 OFFSET 0`)
	filteredActive := apiRequest(t, router, http.MethodGet, "/v1/admin/packages?status=active", "", adminCookie)
	if filteredActive.Code != http.StatusOK || json.Unmarshal(filteredActive.Body.Bytes(), &adminPage) != nil || adminPage.Meta.Total != activeCount {
		t.Fatal("admin active status filter returned the wrong total")
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/packages?status=invalid", "", adminCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid admin package status filter = %d, want 422", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/packages/"+strconv.FormatInt(publicPackage.Id, 10), "", adminCookie); response.Code != http.StatusOK {
		t.Fatalf("admin package detail status = %d, want 200", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/packages/9223372036854775807", "", adminCookie); response.Code != http.StatusNotFound {
		t.Fatalf("missing admin package detail status = %d, want 404", response.Code)
	}

	patchURL := "/v1/admin/packages/" + strconv.FormatInt(patchPackage.Id, 10)
	if response := apiRequest(t, router, http.MethodPatch, patchURL, `{}`, adminCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty package PATCH status = %d, want 422", response.Code)
	}
	for _, body := range []string{`{"unexpected":true}`, `{"slug":null}`, `{"name":null}`, `{"price":null}`, `{"duration_days":null}`, `{"status":null}`} {
		if response := apiRequest(t, router, http.MethodPatch, patchURL, body, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid package PATCH status = %d, want 422", response.Code)
		}
	}
	patched := packageResponse(t, apiRequest(t, router, http.MethodPatch, patchURL, `{"name":"F34 Patch Preserved"}`, adminCookie), http.StatusOK)
	if patched.Name != "F34 Patch Preserved" || patched.Description == nil || *patched.Description != "keep description" || patched.OriginalPrice == nil || *patched.OriginalPrice != 150 || patched.CoverImageUrl == nil {
		t.Fatal("package PATCH did not preserve absent nullable fields")
	}
	if _, offset := patched.UpdatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("package updated_at was not represented in fixed GMT+7")
	}
	if response := apiRequest(t, router, http.MethodPatch, patchURL, `{"price":200}`, adminCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("package price above original_price status = %d, want 422", response.Code)
	}
	patched = packageResponse(t, apiRequest(t, router, http.MethodPatch, patchURL, `{"description":null,"original_price":null,"cover_image_url":null}`, adminCookie), http.StatusOK)
	if patched.Description != nil || patched.OriginalPrice != nil || patched.CoverImageUrl != nil {
		t.Fatal("package PATCH did not clear explicit nullable fields")
	}
	if response := apiRequest(t, router, http.MethodPatch, patchURL, `{"slug":"`+publicPackage.Slug+`"}`, adminCookie); response.Code != http.StatusConflict {
		t.Fatalf("duplicate package slug PATCH status = %d, want 409", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/shop/packages/"+publicPackage.Slug, "", nil); response.Code != http.StatusOK {
		t.Fatalf("public package detail status = %d, want 200", response.Code)
	}

	tryoutIDs := createPackageTryouts(t, pool, prefix)
	setURL := "/v1/admin/packages/" + strconv.FormatInt(publicPackage.Id, 10) + "/tryouts"
	for _, body := range []string{
		`{"tryout_ids":[` + strconv.FormatInt(tryoutIDs.draft, 10) + `,` + strconv.FormatInt(tryoutIDs.draft, 10) + `]}`,
		`{"tryout_ids":[9223372036854775807]}`,
		`{"tryout_ids":null}`,
		`{"tryout_ids":[],"unexpected":true}`,
	} {
		if response := apiRequest(t, router, http.MethodPut, setURL, body, adminCookie); response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid package tryout replacement status = %d, want 422", response.Code)
		}
	}
	setBody := encodeJSONBody(t, map[string]any{"tryout_ids": []int64{tryoutIDs.draft, tryoutIDs.beta2, tryoutIDs.alpha, tryoutIDs.beta1}})
	setResponse := apiRequest(t, router, http.MethodPut, setURL, setBody, adminCookie)
	var adminDetail api.PackageAdminDetail
	if setResponse.Code != http.StatusOK || json.Unmarshal(setResponse.Body.Bytes(), &adminDetail) != nil {
		t.Fatal("replace package tryout set failed")
	}
	if len(adminDetail.Tryouts) != 4 || adminDetail.Tryouts[0].Id != tryoutIDs.alpha || adminDetail.Tryouts[1].Id != tryoutIDs.beta1 || adminDetail.Tryouts[2].Id != tryoutIDs.beta2 || adminDetail.Tryouts[3].Id != tryoutIDs.draft {
		t.Fatal("admin package tryouts were not sorted by title and id")
	}
	setBodyReordered := encodeJSONBody(t, map[string]any{"tryout_ids": []int64{tryoutIDs.beta1, tryoutIDs.alpha, tryoutIDs.draft, tryoutIDs.beta2}})
	reorderedSetResponse := apiRequest(t, router, http.MethodPut, setURL, setBodyReordered, adminCookie)
	if reorderedSetResponse.Code != http.StatusOK || json.Unmarshal(reorderedSetResponse.Body.Bytes(), &adminDetail) != nil {
		t.Fatal("replace package tryout set with a different input order failed")
	}
	if len(adminDetail.Tryouts) != 4 || adminDetail.Tryouts[0].Id != tryoutIDs.alpha || adminDetail.Tryouts[1].Id != tryoutIDs.beta1 || adminDetail.Tryouts[2].Id != tryoutIDs.beta2 || adminDetail.Tryouts[3].Id != tryoutIDs.draft {
		t.Fatal("package tryout input order affected the sorted response set")
	}
	publicDetailResponse := apiRequest(t, router, http.MethodGet, "/v1/shop/packages/"+publicPackage.Slug, "", nil)
	var publicDetail api.PackageDetail
	if publicDetailResponse.Code != http.StatusOK || json.Unmarshal(publicDetailResponse.Body.Bytes(), &publicDetail) != nil {
		t.Fatal("decode public package detail")
	}
	if publicDetail.TryoutCount != 3 || len(publicDetail.Tryouts) != 3 || publicDetail.Tryouts[0].Id != tryoutIDs.alpha || publicDetail.Tryouts[1].Id != tryoutIDs.beta1 || publicDetail.Tryouts[2].Id != tryoutIDs.beta2 {
		t.Fatal("public package included non-published tryouts or unstable tryout ordering")
	}
	emptySet := apiRequest(t, router, http.MethodPut, setURL, `{"tryout_ids":[]}`, adminCookie)
	if emptySet.Code != http.StatusOK || json.Unmarshal(emptySet.Body.Bytes(), &adminDetail) != nil || len(adminDetail.Tryouts) != 0 {
		t.Fatal("empty replacement did not remove all package tryouts")
	}
	publicDetailResponse = apiRequest(t, router, http.MethodGet, "/v1/shop/packages/"+publicPackage.Slug, "", nil)
	if publicDetailResponse.Code != http.StatusOK || json.Unmarshal(publicDetailResponse.Body.Bytes(), &publicDetail) != nil || publicDetail.TryoutCount != 0 || len(publicDetail.Tryouts) != 0 {
		t.Fatal("public package count did not update after clearing tryouts")
	}
	setResponse = apiRequest(t, router, http.MethodPut, setURL, setBody, adminCookie)
	if setResponse.Code != http.StatusOK {
		t.Fatal("restore package tryout set failed")
	}

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO orders (order_code, user_id, package_id, amount, status)
		VALUES ($1, $2, $3, 100, 'pending')`, "F34-"+suffix, userID, publicPackage.Id); err != nil {
		t.Fatal("insert package order reference")
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/packages/"+strconv.FormatInt(publicPackage.Id, 10), "", adminCookie); response.Code != http.StatusConflict {
		t.Fatalf("delete package with order reference status = %d, want 409", response.Code)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO entitlements (user_id, package_id)
		VALUES ($1, $2)`, userID, archivedPackage.Id); err != nil {
		t.Fatal("insert package entitlement reference")
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/packages/"+strconv.FormatInt(archivedPackage.Id, 10), "", adminCookie); response.Code != http.StatusConflict {
		t.Fatalf("delete package with entitlement reference status = %d, want 409", response.Code)
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/packages/"+strconv.FormatInt(deletePackage.Id, 10), "", adminCookie); response.Code != http.StatusNoContent {
		t.Fatalf("delete unreferenced package status = %d, want 204", response.Code)
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/packages/9223372036854775807", "", adminCookie); response.Code != http.StatusNotFound {
		t.Fatalf("delete missing package status = %d, want 404", response.Code)
	}

	assertPackageUploads(t, router, uploadStore.Directory(), adminCookie)
}

type packageTryoutIDs struct{ alpha, beta1, beta2, draft int64 }

func createPackageTryouts(t *testing.T, pool *pgxpool.Pool, prefix string) packageTryoutIDs {
	t.Helper()
	titles := []struct {
		suffix string
		title  string
		status string
	}{
		{suffix: "alpha", title: "F34 Alpha", status: "published"},
		{suffix: "beta-1", title: "F34 Beta", status: "published"},
		{suffix: "beta-2", title: "F34 Beta", status: "published"},
		{suffix: "draft", title: "F34 Draft", status: "draft"},
	}
	ids := make([]int64, 0, len(titles))
	for _, tryout := range titles {
		var id int64
		if err := pool.QueryRow(context.Background(), `
			INSERT INTO tryouts (slug, title, duration_minutes, is_free, status)
			VALUES ($1, $2, 20, TRUE, $3) RETURNING id`, prefix+"-tryout-"+tryout.suffix, tryout.title, tryout.status).Scan(&id); err != nil {
			t.Fatal("insert package tryout fixture")
		}
		ids = append(ids, id)
	}
	return packageTryoutIDs{alpha: ids[0], beta1: ids[1], beta2: ids[2], draft: ids[3]}
}

func createPackageFixture(t *testing.T, router http.Handler, cookie *http.Cookie, input map[string]any) api.PackageAdmin {
	t.Helper()
	response := apiRequest(t, router, http.MethodPost, "/v1/admin/packages", encodeJSONBody(t, input), cookie)
	return packageResponse(t, response, http.StatusCreated)
}

func packageResponse(t *testing.T, response *httptest.ResponseRecorder, expected int) api.PackageAdmin {
	t.Helper()
	var item api.PackageAdmin
	if response.Code != expected || json.Unmarshal(response.Body.Bytes(), &item) != nil {
		t.Fatalf("package response status = %d, want %d", response.Code, expected)
	}
	if _, offset := item.CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("package created_at was not represented in fixed GMT+7")
	}
	return item
}

func assertPackageIDsMatchQuery(t *testing.T, pool *pgxpool.Pool, actual []api.Package, query string) {
	t.Helper()
	rows, err := pool.Query(context.Background(), query)
	if err != nil {
		t.Fatal("query expected package ordering")
	}
	defer rows.Close()
	var expected []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal("scan expected package id")
		}
		expected = append(expected, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("read expected package ordering")
	}
	if len(actual) != len(expected) {
		t.Fatal("package page length did not match ordered database page")
	}
	for index := range expected {
		if actual[index].Id != expected[index] {
			t.Fatal("package page ordering or pagination did not match database order")
		}
	}
}

func assertAdminPackageIDsMatchQuery(t *testing.T, pool *pgxpool.Pool, actual []api.PackageAdmin, query string) {
	t.Helper()
	rows, err := pool.Query(context.Background(), query)
	if err != nil {
		t.Fatal("query expected admin package ordering")
	}
	defer rows.Close()
	var expected []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal("scan expected admin package id")
		}
		expected = append(expected, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("read expected admin package ordering")
	}
	if len(actual) != len(expected) {
		t.Fatal("admin package page length did not match ordered database page")
	}
	for index := range expected {
		if actual[index].Id != expected[index] {
			t.Fatal("admin package page ordering or pagination did not match database order")
		}
	}
}

func assertPackageUploads(t *testing.T, router http.Handler, directory string, adminCookie *http.Cookie) {
	t.Helper()
	images := []struct {
		content []byte
		mime    string
	}{
		{content: encodeTestImage(t, "jpeg"), mime: "image/jpeg"},
		{content: encodeTestImage(t, "png"), mime: "image/png"},
		{content: webPTestImage(t), mime: "image/webp"},
	}
	filenames := make(map[string]bool)
	for _, image := range images {
		response := packageUploadRequest(t, router, adminCookie, "file", "../../client-image.png", image.mime, image.content)
		var uploaded api.UploadResponse
		if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &uploaded) != nil {
			t.Fatalf("valid image upload status = %d, want 201", response.Code)
		}
		if uploaded.Mime != image.mime || uploaded.Size != len(image.content) || filenames[uploaded.Filename] || strings.ContainsAny(uploaded.Filename, `/\\`) || uploaded.Url != "/uploads/"+uploaded.Filename {
			t.Fatal("upload response did not use detected MIME, unique safe filename, and public URL")
		}
		filenames[uploaded.Filename] = true
		stored, err := os.ReadFile(filepath.Join(directory, uploaded.Filename))
		if err != nil || !bytes.Equal(stored, image.content) {
			t.Fatal("uploaded image was not written to the upload directory")
		}
		served := apiRequest(t, router, http.MethodGet, uploaded.Url, "", nil)
		if served.Code != http.StatusOK || !bytes.Equal(served.Body.Bytes(), image.content) {
			t.Fatal("uploaded public URL did not serve the saved image")
		}
	}
	maxContent := make([]byte, upload.MaxFileSize)
	copy(maxContent, encodeTestImage(t, "jpeg"))
	maxResponse := packageUploadRequest(t, router, adminCookie, "file", "../../exact-limit.jpg", "image/jpeg", maxContent)
	var maxUploaded api.UploadResponse
	if maxResponse.Code != http.StatusCreated || json.Unmarshal(maxResponse.Body.Bytes(), &maxUploaded) != nil {
		t.Fatalf("upload exactly 5 MiB status = %d, want 201", maxResponse.Code)
	}
	if maxUploaded.Mime != "image/jpeg" || maxUploaded.Size != upload.MaxFileSize || strings.ContainsAny(maxUploaded.Filename, `/\\`) || maxUploaded.Url != "/uploads/"+maxUploaded.Filename {
		t.Fatal("exact-limit upload metadata did not match the accepted image")
	}
	maxStat, err := os.Stat(filepath.Join(directory, maxUploaded.Filename))
	if err != nil || maxStat.Size() != upload.MaxFileSize {
		t.Fatal("upload exactly 5 MiB was not saved at the expected size")
	}
	traversal := httptest.NewRequest(http.MethodGet, "/uploads/..%2fopenapi.yaml", nil)
	traversalResponse := httptest.NewRecorder()
	router.ServeHTTP(traversalResponse, traversal)
	if traversalResponse.Code == http.StatusOK || bytes.Contains(traversalResponse.Body.Bytes(), []byte("openapi:")) {
		t.Fatal("public upload route exposed a path outside the upload directory")
	}

	invalidRequests := []struct {
		name      string
		content   []byte
		field     string
		filename  string
		mime      string
		malformed bool
	}{
		{name: "spoofed MIME", content: []byte("plain text"), field: "file", filename: "spoof.png", mime: "image/png"},
		{name: "unsupported type", content: []byte{0, 1, 2, 3, 4}, field: "file", filename: "blob.bin", mime: "application/octet-stream"},
		{name: "missing file", content: nil},
		{name: "oversized", content: append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{1}, upload.MaxFileSize)...), field: "file", filename: "large.jpg", mime: "image/jpeg"},
		{name: "malformed multipart", content: []byte("--boundary\r\nnot a header"), malformed: true},
	}
	for _, test := range invalidRequests {
		var response *httptest.ResponseRecorder
		if test.malformed {
			request := httptest.NewRequest(http.MethodPost, "/v1/admin/uploads", bytes.NewReader(test.content))
			request.AddCookie(adminCookie)
			request.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
			response = httptest.NewRecorder()
			router.ServeHTTP(response, request)
		} else {
			response = packageUploadRequest(t, router, adminCookie, test.field, test.filename, test.mime, test.content)
		}
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid image upload status = %d, want 422", response.Code)
		}
	}
}

func encodeTestImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 80, B: 35, A: 255})
		}
	}
	var encoded bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&encoded, img, nil)
	case "png":
		err = png.Encode(&encoded, img)
	default:
		t.Fatalf("unsupported test image format %q", format)
	}
	if err != nil {
		t.Fatalf("encode %s test image: %v", format, err)
	}
	return encoded.Bytes()
}

func webPTestImage(t *testing.T) []byte {
	t.Helper()
	content, err := base64.StdEncoding.DecodeString("UklGRrIBAABXRUJQVlA4TKUBAAAvSsAYAA8w//M///MfeJAkbXvaSG7m8Q3GfYSBJekwQztm/IcZlgwnmWImn2BK7aFmBtnVir6q//8VOkFE/xm4baTIu8c48ArEo6+B3zFKYln3pqClSCKX0begFTAXFOLXHSyF8cCNcZEG4OywuA4KVVfJCiArU7GAgJI8+lJP/OKMT/fBAjevg1cYB7YVkFuWga2lyPi5I0HFy5YTpWIHg0RZpkniRVW9odHAKOwosWuOGdxIyn2OvaCDvhg/we6TwadPBPbqBV58MsLmMJ8yZnOWk8SRz4N+QoyPL+MnamzMvcE1rHNEr91F9GKZPVUcS9w7PhhH36suB9qPeYb/oLk6cuTiJ0wOK3m5h1cKjW6EVZCYMK7dxcKCBdgP9HkKr9gkAO2P8GKZGWVdIAatQa+1IDpt6qyorVwdy01xdW8Jkfk6xjEXmVQQ+HQdFr6OKhIN34dXWq0+0qr6EJSCeeVLH9+gvGTLyqM65PQ44ihzlTXxQKjKbAvshXgir7Lil9w4L2bvMycmjQcqXaMCO6BlY28i+FOLzbfI1vEqxAhotocAAA==")
	if err != nil {
		t.Fatal("decode valid WebP test fixture")
	}
	return content
}

func packageUploadRequest(t *testing.T, router http.Handler, cookie *http.Cookie, field, filename, mime string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if field != "" {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="`+field+`"; filename="`+filename+`"`)
		header.Set("Content-Type", mime)
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatal("create upload part")
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal("write upload part")
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal("close upload body")
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/admin/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func encodeJSONBody(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal("encode package integration body")
	}
	return string(encoded)
}

func packageTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func mustUploadStore(t *testing.T) *upload.Store {
	t.Helper()
	store, err := upload.NewStore(t.TempDir())
	if err != nil {
		t.Fatal("create test upload store")
	}
	return store
}
