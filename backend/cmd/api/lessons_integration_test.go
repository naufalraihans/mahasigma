package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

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

func TestLessonsHierarchyPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F31_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F31_INTEGRATION=1 to use the configured local PostgreSQL database")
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
	categoryA := "f31-a-" + suffix
	categoryB := "f31-b-" + suffix
	adminEmail := "f31-admin-" + suffix + "@example.test"
	passwordHash, err := auth.HashPassword("f31-integration-password")
	if err != nil {
		t.Fatal("hash integration fixture password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $2, 'Lessons Integration Admin', 'admin', TRUE, now())`, adminEmail, passwordHash); err != nil {
		t.Fatal("insert integration admin")
	}
	defer deleteUsers(t, pool, adminEmail)
	defer func() {
		_, _ = pool.Exec(context.Background(), `
			DELETE FROM lesson_chapters
			WHERE subtest_id IN (SELECT id FROM lesson_subtests WHERE category_id IN (SELECT id FROM lesson_categories WHERE slug = ANY($1)))`, []string{categoryA, categoryB})
		_, _ = pool.Exec(context.Background(), `
			DELETE FROM lesson_subtests WHERE category_id IN (SELECT id FROM lesson_categories WHERE slug = ANY($1))`, []string{categoryA, categoryB})
		_, _ = pool.Exec(context.Background(), `DELETE FROM lesson_categories WHERE slug = ANY($1)`, []string{categoryA, categoryB})
	}()

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	authRepository := repository.NewAuth(pool)
	authHandler := handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	lessonsHandler := handler.NewLessonsHandler(usecase.NewLessons(repository.NewLessons(pool)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithProfile(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, nil, lessonsHandler)

	login := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+adminEmail+`","password":"f31-integration-password"}`, nil)
	adminCookie := loginCookie(t, login)
	defer func() {
		ctx, err := sessions.Load(context.Background(), adminCookie.Value)
		if err == nil {
			_ = sessions.Destroy(ctx)
		}
	}()

	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/categories", "", nil); got.Code != http.StatusOK {
		t.Fatalf("anonymous categories status = %d, want 200", got.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/lesson-categories", "", nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous admin list status = %d, want 401", got.Code)
	}

	createdCategoryA := apiRequest(t, router, http.MethodPost, "/v1/admin/lesson-categories", `{"slug":"`+categoryA+`","name":"Category A","description":"temporary","order_index":-1000001}`, adminCookie)
	categoryAResponse := lessonsCategoryResponse(t, createdCategoryA, http.StatusCreated)
	createdCategoryB := apiRequest(t, router, http.MethodPost, "/v1/admin/lesson-categories", `{"slug":"`+categoryB+`","name":"Category B","description":null,"order_index":-1000002}`, adminCookie)
	categoryBResponse := lessonsCategoryResponse(t, createdCategoryB, http.StatusCreated)
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/lesson-categories/"+strconv.FormatInt(categoryAResponse.Id, 10), "", adminCookie); got.Code != http.StatusOK {
		t.Fatalf("admin category detail status = %d, want 200", got.Code)
	}
	categoryPatch := apiRequest(t, router, http.MethodPatch, "/v1/admin/lesson-categories/"+strconv.FormatInt(categoryAResponse.Id, 10), `{"description":null,"name":"Category A Updated"}`, adminCookie)
	patchedCategory := lessonsCategoryResponse(t, categoryPatch, http.StatusOK)
	if patchedCategory.Description != nil || patchedCategory.Name != "Category A Updated" {
		t.Fatal("category PATCH did not preserve explicit null and update the supplied name")
	}
	categoryList := apiRequest(t, router, http.MethodGet, "/v1/admin/lesson-categories?page=1&per_page=1", "", adminCookie)
	var categoryPage api.LessonCategoryAdminPage
	if categoryList.Code != http.StatusOK || json.Unmarshal(categoryList.Body.Bytes(), &categoryPage) != nil || categoryPage.Meta.Page != 1 || categoryPage.Meta.PerPage != 1 || categoryPage.Meta.TotalPages < 1 {
		t.Fatal("admin category list did not return its pagination envelope")
	}
	if _, offset := categoryPage.Data[0].CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("category timestamps were not represented in fixed GMT+7")
	}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/lesson-categories", `{"slug":"`+categoryA+`","name":"Duplicate","order_index":0}`, adminCookie); got.Code != http.StatusConflict {
		t.Fatalf("duplicate global category slug status = %d, want 409", got.Code)
	}

	missingParent := apiRequest(t, router, http.MethodPost, "/v1/admin/subtests", `{"category_id":9223372036854775807,"slug":"missing-parent","name":"Missing Parent","order_index":0}`, adminCookie)
	if missingParent.Code != http.StatusNotFound {
		t.Fatalf("missing category parent status = %d, want 404", missingParent.Code)
	}
	subtestAResponse := lessonsSubtestResponse(t, apiRequest(t, router, http.MethodPost, "/v1/admin/subtests", `{"category_id":`+strconv.FormatInt(categoryAResponse.Id, 10)+`,"slug":"pu","name":"PU","description":null,"order_index":1}`, adminCookie), http.StatusCreated)
	subtestBResponse := lessonsSubtestResponse(t, apiRequest(t, router, http.MethodPost, "/v1/admin/subtests", `{"category_id":`+strconv.FormatInt(categoryBResponse.Id, 10)+`,"slug":"pu","name":"PU B","order_index":1}`, adminCookie), http.StatusCreated)
	duplicateSubtest := apiRequest(t, router, http.MethodPost, "/v1/admin/subtests", `{"category_id":`+strconv.FormatInt(categoryAResponse.Id, 10)+`,"slug":"pu","name":"Duplicate","order_index":2}`, adminCookie)
	if duplicateSubtest.Code != http.StatusConflict {
		t.Fatalf("duplicate subtest slug in one category status = %d, want 409", duplicateSubtest.Code)
	}
	filteredSubtests := apiRequest(t, router, http.MethodGet, "/v1/admin/subtests?category_id="+strconv.FormatInt(categoryAResponse.Id, 10), "", adminCookie)
	var subtestPage api.LessonSubtestAdminPage
	if filteredSubtests.Code != http.StatusOK || json.Unmarshal(filteredSubtests.Body.Bytes(), &subtestPage) != nil || subtestPage.Meta.Total != 1 || len(subtestPage.Data) != 1 || subtestPage.Data[0].Id != subtestAResponse.Id {
		t.Fatal("admin subtest parent filter did not isolate the category")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/subtests/"+strconv.FormatInt(subtestAResponse.Id, 10), "", adminCookie); got.Code != http.StatusOK {
		t.Fatalf("admin subtest detail status = %d, want 200", got.Code)
	}
	subtestPatch := apiRequest(t, router, http.MethodPatch, "/v1/admin/subtests/"+strconv.FormatInt(subtestAResponse.Id, 10), `{"description":null,"name":"PU Updated"}`, adminCookie)
	patchedSubtest := lessonsSubtestResponse(t, subtestPatch, http.StatusOK)
	if patchedSubtest.Description != nil || patchedSubtest.Name != "PU Updated" {
		t.Fatal("subtest PATCH did not preserve explicit null and update the supplied name")
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/subtests/"+strconv.FormatInt(subtestAResponse.Id, 10), `{}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty subtest PATCH status = %d, want 422", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/subtests/"+strconv.FormatInt(subtestAResponse.Id, 10), `{"unexpected":true}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown subtest PATCH field status = %d, want 422", got.Code)
	}

	chapterContent := `<p onclick="alert(1)">Valid <strong>markup</strong> <a href="https://example.test/lesson" target="_blank">link</a><script>alert(2)</script><a href="javascript:alert(3)">bad</a><img src="data:image/svg+xml,evil"></p>`
	chapterCreateBody := `{"subtest_id":` + strconv.FormatInt(subtestAResponse.Id, 10) + `,"slug":"chapter-1","title":"Chapter One","content":` + lessonsJSON(t, chapterContent) + `,"order_index":2,"is_published":true}`
	chapterAResponse := lessonsChapterResponse(t, apiRequest(t, router, http.MethodPost, "/v1/admin/chapters", chapterCreateBody, adminCookie), http.StatusCreated)
	draftBody := `{"subtest_id":` + strconv.FormatInt(subtestAResponse.Id, 10) + `,"slug":"chapter-draft","title":"Draft Chapter","content":"<p>Draft</p>","order_index":1,"is_published":false}`
	draftResponse := lessonsChapterResponse(t, apiRequest(t, router, http.MethodPost, "/v1/admin/chapters", draftBody, adminCookie), http.StatusCreated)
	chapterBBody := `{"subtest_id":` + strconv.FormatInt(subtestBResponse.Id, 10) + `,"slug":"chapter-1","title":"Other Category Chapter","content":"<p>Category B</p>","order_index":1,"is_published":true}`
	chapterBResponse := lessonsChapterResponse(t, apiRequest(t, router, http.MethodPost, "/v1/admin/chapters", chapterBBody, adminCookie), http.StatusCreated)
	duplicateChapter := apiRequest(t, router, http.MethodPost, "/v1/admin/chapters", chapterCreateBody, adminCookie)
	if duplicateChapter.Code != http.StatusConflict {
		t.Fatalf("duplicate chapter slug in one subtest status = %d, want 409", duplicateChapter.Code)
	}
	var persistedContent string
	if err := pool.QueryRow(context.Background(), "SELECT content FROM lesson_chapters WHERE id = $1", chapterAResponse.Id).Scan(&persistedContent); err != nil {
		t.Fatal("read persisted chapter content")
	}
	for _, forbidden := range []string{"onclick", "alert(1)", "<script", "alert(2)", "javascript:", "data:image", "<img", "target="} {
		if strings.Contains(strings.ToLower(persistedContent), strings.ToLower(forbidden)) {
			t.Fatalf("chapter HTML sanitizer persisted forbidden markup %q", forbidden)
		}
	}
	if !strings.Contains(persistedContent, "<p>") || !strings.Contains(persistedContent, "<strong>markup</strong>") || !strings.Contains(persistedContent, `href="https://example.test/lesson"`) {
		t.Fatal("chapter HTML sanitizer did not preserve approved markup and the valid link")
	}

	adminChapters := apiRequest(t, router, http.MethodGet, "/v1/admin/chapters?subtest_id="+strconv.FormatInt(subtestAResponse.Id, 10)+"&per_page=1", "", adminCookie)
	var chapterPage api.ChapterAdminPage
	if adminChapters.Code != http.StatusOK || json.Unmarshal(adminChapters.Body.Bytes(), &chapterPage) != nil || chapterPage.Meta.Total != 2 || chapterPage.Meta.TotalPages != 2 || len(chapterPage.Data) != 1 || chapterPage.Data[0].Id != draftResponse.Id {
		t.Fatal("admin chapter list did not include drafts with stable order and pagination")
	}
	chapterPageTwo := apiRequest(t, router, http.MethodGet, "/v1/admin/chapters?subtest_id="+strconv.FormatInt(subtestAResponse.Id, 10)+"&page=2&per_page=1", "", adminCookie)
	if chapterPageTwo.Code != http.StatusOK || json.Unmarshal(chapterPageTwo.Body.Bytes(), &chapterPage) != nil || len(chapterPage.Data) != 1 || chapterPage.Data[0].Id != chapterAResponse.Id {
		t.Fatal("admin chapter list did not return the second ordered page")
	}
	for _, query := range []string{"page=0", "page=not-a-number", "per_page=101", "per_page=not-a-number"} {
		if got := apiRequest(t, router, http.MethodGet, "/v1/admin/chapters?"+query, "", adminCookie); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid chapter pagination query %q status = %d, want 422", query, got.Code)
		}
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/chapters/"+strconv.FormatInt(draftResponse.Id, 10), "", adminCookie); got.Code != http.StatusOK {
		t.Fatalf("admin draft chapter detail status = %d, want 200", got.Code)
	}

	publicSubtests := apiRequest(t, router, http.MethodGet, "/v1/lessons/categories/"+categoryA+"/subtests", "", nil)
	var publicSubtestList api.LessonSubtestList
	if publicSubtests.Code != http.StatusOK || json.Unmarshal(publicSubtests.Body.Bytes(), &publicSubtestList) != nil || len(publicSubtestList.Data) != 1 || publicSubtestList.Data[0].Slug != "pu" {
		t.Fatal("public subtest list did not return the requested category hierarchy")
	}
	publicChapters := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/chapters", "", nil)
	var publicChapterList api.LessonChapterSummaryList
	if publicChapters.Code != http.StatusOK || json.Unmarshal(publicChapters.Body.Bytes(), &publicChapterList) != nil || len(publicChapterList.Data) != 1 || publicChapterList.Data[0].Slug != "chapter-1" {
		t.Fatal("public chapter list included a draft or crossed the category boundary")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/chapter-draft", "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("public draft chapter detail status = %d, want 404", got.Code)
	}
	publicDetail := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/chapter-1", "", nil)
	var publicDetailBody api.LessonChapterDetail
	if publicDetail.Code != http.StatusOK || json.Unmarshal(publicDetail.Body.Bytes(), &publicDetailBody) != nil || !strings.Contains(publicDetailBody.Content, `<strong>markup</strong>`) || !strings.Contains(publicDetailBody.Content, `href="https://example.test/lesson"`) {
		t.Fatal("public chapter detail did not return the sanitized published chapter")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryB+"/pu/chapter-1", "", nil); got.Code != http.StatusOK {
		t.Fatalf("same child slugs under another category status = %d, want 200", got.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/other-category-chapter", "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("chapter under another category status = %d, want 404", got.Code)
	}

	chapterPatch := apiRequest(t, router, http.MethodPatch, "/v1/admin/chapters/"+strconv.FormatInt(draftResponse.Id, 10), `{"title":"Published Draft","content":"<h2>Now published</h2>","is_published":true}`, adminCookie)
	patchedChapter := lessonsChapterResponse(t, chapterPatch, http.StatusOK)
	if !patchedChapter.IsPublished || patchedChapter.Title != "Published Draft" || patchedChapter.Content != "<h2>Now published</h2>" {
		t.Fatal("chapter PATCH did not update content and publish state")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/chapter-draft", "", nil); got.Code != http.StatusOK {
		t.Fatalf("published chapter detail status = %d, want 200", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/chapters/"+strconv.FormatInt(draftResponse.Id, 10), `{"is_published":false}`, adminCookie); got.Code != http.StatusOK {
		t.Fatalf("unpublish chapter status = %d, want 200", got.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/lessons/"+categoryA+"/pu/chapter-draft", "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("unpublished chapter detail status = %d, want 404", got.Code)
	}
	missingSubtest := apiRequest(t, router, http.MethodPatch, "/v1/admin/chapters/"+strconv.FormatInt(chapterAResponse.Id, 10), `{"subtest_id":9223372036854775807}`, adminCookie)
	if missingSubtest.Code != http.StatusNotFound {
		t.Fatalf("missing chapter parent status = %d, want 404", missingSubtest.Code)
	}

	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/lesson-categories/"+strconv.FormatInt(categoryAResponse.Id, 10), "", adminCookie); got.Code != http.StatusConflict {
		t.Fatalf("delete category with subtests status = %d, want 409 (response %s)", got.Code, got.Body.String())
	}
	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/subtests/"+strconv.FormatInt(subtestAResponse.Id, 10), "", adminCookie); got.Code != http.StatusConflict {
		t.Fatalf("delete subtest with chapters status = %d, want 409", got.Code)
	}
	for _, chapterID := range []int64{chapterAResponse.Id, draftResponse.Id, chapterBResponse.Id} {
		if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/chapters/"+strconv.FormatInt(chapterID, 10), "", adminCookie); got.Code != http.StatusNoContent {
			t.Fatalf("delete chapter status = %d, want 204", got.Code)
		}
	}
	for _, subtestID := range []int64{subtestAResponse.Id, subtestBResponse.Id} {
		if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/subtests/"+strconv.FormatInt(subtestID, 10), "", adminCookie); got.Code != http.StatusNoContent {
			t.Fatalf("delete subtest status = %d, want 204", got.Code)
		}
	}
	for _, categoryID := range []int64{categoryAResponse.Id, categoryBResponse.Id} {
		if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/lesson-categories/"+strconv.FormatInt(categoryID, 10), "", adminCookie); got.Code != http.StatusNoContent {
			t.Fatalf("delete category status = %d, want 204", got.Code)
		}
	}
}

func lessonsCategoryResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.LessonCategoryAdmin {
	t.Helper()
	var value api.LessonCategoryAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("category response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func lessonsSubtestResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.LessonSubtestAdmin {
	t.Helper()
	var value api.LessonSubtestAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("subtest response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func lessonsChapterResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.ChapterAdmin {
	t.Helper()
	var value api.ChapterAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("chapter response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func lessonsJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal("encode chapter HTML fixture")
	}
	return string(encoded)
}
