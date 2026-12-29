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
	"time"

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

	"github.com/alexedwards/scs/v2"
)

func TestBlogReviewsPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F33_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F33_INTEGRATION=1 to use the configured local PostgreSQL database")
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
	adminEmail := "f33-admin-" + suffix + "@example.test"
	userEmail := "f33-user-" + suffix + "@example.test"
	passwordHash, err := auth.HashPassword("f33-integration-password")
	if err != nil {
		t.Fatal("hash integration fixture password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $3, $4, 'admin', TRUE, now()), ($2, $3, $5, 'user', TRUE, now())`,
		adminEmail, userEmail, passwordHash, "F33 Admin "+suffix, "F33 User "+suffix); err != nil {
		t.Fatal("insert integration users")
	}
	defer deleteUsers(t, pool, adminEmail, userEmail)
	defer func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM reviews WHERE content LIKE $1`, "F33 review content F33 Author "+suffix+"%"); err != nil {
			t.Error("clean integration review fixtures")
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM blog_posts WHERE slug LIKE $1`, "f33-post-"+suffix+"%"); err != nil {
			t.Error("clean integration blog fixtures")
		}
	}()

	var adminID, userID int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, adminEmail).Scan(&adminID); err != nil {
		t.Fatal("read integration admin id")
	}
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
	blogReviewsHandler := handler.NewBlogReviewsHandler(usecase.NewBlogReviews(repository.NewBlogReviews(pool)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithUniversities(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, nil, nil, nil, blogReviewsHandler)

	adminLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+adminEmail+`","password":"f33-integration-password"}`, nil)
	adminCookie := loginCookie(t, adminLogin)
	defer destroySession(t, sessions, adminCookie)
	userLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"f33-integration-password"}`, nil)
	userCookie := loginCookie(t, userLogin)
	defer destroySession(t, sessions, userCookie)

	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/posts", "", nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous admin posts status = %d, want 401", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/reviews", `{}`, userCookie); got.Code != http.StatusForbidden {
		t.Fatalf("user admin review status = %d, want 403", got.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog", "", nil); got.Code != http.StatusOK {
		t.Fatalf("anonymous public blog status = %d, want 200", got.Code)
	}

	baseSlug := "f33-post-" + suffix
	bodyContent := `<p onclick="alert(1)">F33 sanitized body <strong>Bold mark</strong><script>alert(2)</script><a href="javascript:alert(3)">bad link</a><a href="https://example.test/f33" target="_blank">safe link</a><img src="data:image/png,evil"></p>`
	postPublished := createPostFixture(t, router, adminCookie, map[string]any{
		"slug": baseSlug + "-published", "title": "F33 Unique " + suffix,
		"excerpt": "needle excerpt " + suffix, "content": bodyContent,
		"cover_image_url": "https://example.test/cover.png", "status": "published",
	})
	if postPublished.AuthorId != adminID || postPublished.AuthorName != "F33 Admin "+suffix {
		t.Fatal("post author was not derived from the authenticated admin")
	}
	if postPublished.PublishedAt == nil {
		t.Fatal("published post without published_at did not receive a server timestamp")
	}
	if _, offset := postPublished.PublishedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("default published_at was not represented in fixed GMT+7")
	}
	if postPublished.PublishedAt.Before(time.Now().Add(-time.Minute)) || postPublished.PublishedAt.After(time.Now().Add(time.Minute)) {
		t.Fatal("default published_at was outside the expected server-time window")
	}

	postPublishedNull := createPostFixture(t, router, adminCookie, map[string]any{
		"slug": baseSlug + "-published-null", "title": "F33 Null Publish " + suffix,
		"content": "Published null timestamp", "status": "published", "published_at": nil,
	})
	if postPublishedNull.PublishedAt == nil {
		t.Fatal("published post with null published_at did not receive a server timestamp")
	}

	futureTime := time.Now().Add(24 * time.Hour).In(timezone.GMT7)
	postScheduled := createPostFixture(t, router, adminCookie, map[string]any{
		"slug": baseSlug + "-scheduled", "title": "F33 Scheduled " + suffix,
		"content": "Scheduled content", "status": "published", "published_at": futureTime,
	})
	if postScheduled.PublishedAt == nil || !postScheduled.PublishedAt.After(time.Now()) {
		t.Fatal("future published_at was not preserved as a scheduled timestamp")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog/"+postScheduled.Slug, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("scheduled post detail status = %d, want 404", got.Code)
	}

	postDraft := createPostFixture(t, router, adminCookie, map[string]any{
		"slug": baseSlug + "-draft", "title": "F33 Draft " + suffix,
		"excerpt": "draft excerpt", "content": "Draft content", "cover_image_url": "https://example.test/draft.png",
		"status": "draft", "published_at": futureTime,
	})
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog/"+postDraft.Slug, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("draft post detail status = %d, want 404", got.Code)
	}
	postAdminDraft := createPostFixture(t, router, adminCookie, map[string]any{
		"slug": baseSlug + "-admin-draft", "title": "F33 Admin Draft " + suffix,
		"content": "Admin draft content", "status": "draft",
	})
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog/missing-f33-"+suffix, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("missing post detail status = %d, want 404", got.Code)
	}

	var persistedContent string
	if err := pool.QueryRow(context.Background(), `SELECT content FROM blog_posts WHERE id = $1`, postPublished.Id).Scan(&persistedContent); err != nil {
		t.Fatal("read persisted blog content")
	}
	for _, forbidden := range []string{"onclick", "alert(1)", "<script", "alert(2)", "javascript:", "<img", "data:image", "target="} {
		if strings.Contains(strings.ToLower(persistedContent), strings.ToLower(forbidden)) {
			t.Fatalf("blog sanitizer persisted forbidden markup %q", forbidden)
		}
	}
	if !strings.Contains(persistedContent, "<p>") || !strings.Contains(persistedContent, "<strong>Bold mark</strong>") || !strings.Contains(persistedContent, `href="https://example.test/f33"`) {
		t.Fatal("blog sanitizer did not preserve approved markup and the valid link")
	}
	publicDetail := apiRequest(t, router, http.MethodGet, "/v1/blog/"+postPublished.Slug, "", nil)
	var postDetail api.BlogPostDetail
	if publicDetail.Code != http.StatusOK || json.Unmarshal(publicDetail.Body.Bytes(), &postDetail) != nil || postDetail.AuthorName != "F33 Admin "+suffix || !strings.Contains(postDetail.Content, "<strong>Bold mark</strong>") {
		t.Fatal("public blog detail did not return published sanitized content and author name")
	}

	duplicateBody := map[string]any{"slug": postPublished.Slug, "title": "Duplicate", "content": "Duplicate", "status": "draft"}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/posts", jsonText(t, duplicateBody), adminCookie); got.Code != http.StatusConflict {
		t.Fatalf("duplicate post slug status = %d, want 409", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/posts", jsonText(t, map[string]any{
		"slug": baseSlug + "-extra", "title": "Extra", "content": "Extra", "status": "draft", "author_id": userID,
	}), adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("client controlled post author status = %d, want 422", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), `{}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty post PATCH status = %d, want 422", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), `{"unexpected":true}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("extra post PATCH field status = %d, want 422", got.Code)
	}
	for _, body := range []string{`{"title":null}`, `{"slug":null}`, `{"content":null}`, `{"status":null}`} {
		if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), body, adminCookie); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("nonnullable post PATCH body %s status = %d, want 422", body, got.Code)
		}
	}
	patchedPost := postResponse(t, apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), `{"title":"F33 Draft Patched"}`, adminCookie), http.StatusOK)
	if patchedPost.Title != "F33 Draft Patched" || patchedPost.Excerpt == nil || *patchedPost.Excerpt != "draft excerpt" || patchedPost.CoverImageUrl == nil || patchedPost.PublishedAt == nil {
		t.Fatal("post PATCH did not preserve absent fields")
	}
	patchedPost = postResponse(t, apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), `{"excerpt":null,"cover_image_url":null,"published_at":null,"status":"published"}`, adminCookie), http.StatusOK)
	if patchedPost.Excerpt != nil || patchedPost.CoverImageUrl != nil || patchedPost.PublishedAt != nil || patchedPost.Status != api.PostStatusPublished {
		t.Fatal("post PATCH did not clear nullable fields or preserve null publication date")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog/"+postDraft.Slug, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("published post with null date detail status = %d, want 404", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/posts/"+strconv.FormatInt(postDraft.Id, 10), `{"slug":"`+postPublished.Slug+`"}`, adminCookie); got.Code != http.StatusConflict {
		t.Fatalf("duplicate post slug PATCH status = %d, want 409", got.Code)
	}

	if _, err := pool.Exec(context.Background(), `UPDATE blog_posts SET published_at = now() WHERE id = ANY($1::bigint[])`, []int64{postPublished.Id, postPublishedNull.Id, postScheduled.Id}); err != nil {
		t.Fatal("set published post fixtures to the current publication boundary")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/blog/"+postScheduled.Slug, "", nil); got.Code != http.StatusOK {
		t.Fatalf("post at published_at boundary status = %d, want 200", got.Code)
	}
	for _, search := range []struct {
		query string
		id    int64
	}{
		{query: "f33 uNiQuE " + suffix, id: postPublished.Id},
		{query: "saniTized", id: postPublished.Id},
		{query: "NEEDLE EXCERPT", id: postPublished.Id},
	} {
		response := apiRequest(t, router, http.MethodGet, "/v1/blog?q="+strings.ReplaceAll(search.query, " ", "%20"), "", nil)
		var matches api.BlogPostSummaryPage
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &matches) != nil || matches.Meta.Total != 1 || len(matches.Data) != 1 || matches.Data[0].Id != search.id {
			t.Fatal("case-insensitive public search did not match the expected title, excerpt, or sanitized content")
		}
	}
	publicPosts := apiRequest(t, router, http.MethodGet, "/v1/blog?q="+suffix+"&per_page=2", "", nil)
	var publicPostPage api.BlogPostSummaryPage
	if publicPosts.Code != http.StatusOK || json.Unmarshal(publicPosts.Body.Bytes(), &publicPostPage) != nil || publicPostPage.Meta.Total != 3 || publicPostPage.Meta.PerPage != 2 || len(publicPostPage.Data) != 2 {
		t.Fatal("public blog filtering and pagination did not include only visible matching posts")
	}
	if publicPostPage.Data[0].Id != postScheduled.Id || publicPostPage.Data[1].Id != postPublishedNull.Id {
		t.Fatal("public blog list did not apply published_at and id descending order")
	}
	publicPostPageTwo := apiRequest(t, router, http.MethodGet, "/v1/blog?q="+suffix+"&page=2&per_page=2", "", nil)
	if publicPostPageTwo.Code != http.StatusOK || json.Unmarshal(publicPostPageTwo.Body.Bytes(), &publicPostPage) != nil || len(publicPostPage.Data) != 1 || publicPostPage.Meta.Total != 3 || publicPostPage.Data[0].Id != postPublished.Id {
		t.Fatal("public blog second page did not honor visibility and total")
	}
	for _, query := range []string{"page=0", "page=invalid", "per_page=101", "per_page=invalid"} {
		if got := apiRequest(t, router, http.MethodGet, "/v1/blog?"+query, "", nil); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid public blog pagination %q status = %d, want 422", query, got.Code)
		}
	}
	for _, query := range []string{"page=0", "per_page=101", "status=invalid"} {
		if got := apiRequest(t, router, http.MethodGet, "/v1/admin/posts?"+query, "", adminCookie); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid admin posts query %q status = %d, want 422", query, got.Code)
		}
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/user/reviews", "", userCookie); got.Code != http.StatusNotFound {
		t.Fatalf("user review submission route status = %d, want 404", got.Code)
	}
	adminPosts := apiRequest(t, router, http.MethodGet, "/v1/admin/posts?q="+suffix+"&per_page=2", "", adminCookie)
	var adminPostPage api.PostAdminPage
	if adminPosts.Code != http.StatusOK || json.Unmarshal(adminPosts.Body.Bytes(), &adminPostPage) != nil || adminPostPage.Meta.Total != 5 || adminPostPage.Meta.TotalPages != 3 || len(adminPostPage.Data) != 2 || adminPostPage.Data[0].Id != postAdminDraft.Id {
		t.Fatal("admin blog list did not include drafts with stable order and pagination")
	}
	adminPostPageTwo := apiRequest(t, router, http.MethodGet, "/v1/admin/posts?q="+suffix+"&page=2&per_page=2", "", adminCookie)
	if adminPostPageTwo.Code != http.StatusOK || json.Unmarshal(adminPostPageTwo.Body.Bytes(), &adminPostPage) != nil || len(adminPostPage.Data) != 2 || adminPostPage.Meta.Total != 5 {
		t.Fatal("admin blog list second page did not match the filtered total")
	}
	adminDrafts := apiRequest(t, router, http.MethodGet, "/v1/admin/posts?status=draft&q="+suffix, "", adminCookie)
	if adminDrafts.Code != http.StatusOK || json.Unmarshal(adminDrafts.Body.Bytes(), &adminPostPage) != nil || adminPostPage.Meta.Total != 1 || len(adminPostPage.Data) != 1 || adminPostPage.Data[0].Id != postAdminDraft.Id {
		t.Fatal("admin blog status filter did not return the matching draft")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/posts/"+strconv.FormatInt(postPublished.Id, 10), "", adminCookie); got.Code != http.StatusOK {
		t.Fatalf("admin post detail status = %d, want 200", got.Code)
	}

	badRatingZero := reviewRequestBody("F33 Author "+suffix+" invalid-zero", false, nil)
	badRatingZero["rating"] = 0
	badRatingHigh := reviewRequestBody("F33 Author "+suffix+" invalid-high", false, nil)
	badRatingHigh["rating"] = 6
	for _, body := range []map[string]any{badRatingZero, badRatingHigh} {
		if got := apiRequest(t, router, http.MethodPost, "/v1/admin/reviews", jsonText(t, body), adminCookie); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid review create rating status = %d, want 422", got.Code)
		}
	}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/reviews", `{"author_name":"missing required fields"}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("review create missing required fields status = %d, want 422", got.Code)
	}
	if got := apiRequest(t, router, http.MethodPost, "/v1/admin/reviews", `{"author_name":"x","rating":5,"content":"x","is_published":false,"unexpected":true}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("extra review create field status = %d, want 422", got.Code)
	}

	reviewDraft := createReviewFixture(t, router, adminCookie, reviewRequestBody("F33 Author "+suffix+" draft", false, &userID))
	reviewLinked := createReviewFixture(t, router, adminCookie, reviewRequestBody("F33 Author "+suffix+" linked", true, &userID))
	reviewHidden := createReviewFixture(t, router, adminCookie, reviewRequestBody("F33 Author "+suffix+" hidden", false, nil))
	reviewHiddenSecond := createReviewFixture(t, router, adminCookie, reviewRequestBody("F33 Author "+suffix+" hidden second", false, nil))
	if reviewLinked.UserId == nil || *reviewLinked.UserId != userID {
		t.Fatal("admin review did not retain the optional user association")
	}
	for _, body := range []string{`{}`, `{"unexpected":true}`, `{"author_name":null}`, `{"rating":null}`, `{"content":null}`, `{"is_published":null}`} {
		if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), body, adminCookie); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid review PATCH body %s status = %d, want 422", body, got.Code)
		}
	}
	invalidRatingPatch := apiRequest(t, router, http.MethodPatch, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), `{"rating":0}`, adminCookie)
	if invalidRatingPatch.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid review PATCH rating status = %d, want 422", invalidRatingPatch.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("unpublished review detail status = %d, want 404", got.Code)
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/reviews/9223372036854775807", "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("missing review detail status = %d, want 404", got.Code)
	}
	patchedReview := reviewResponse(t, apiRequest(t, router, http.MethodPatch, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), `{"author_name":"F33 Author Patched"}`, adminCookie), http.StatusOK)
	if patchedReview.AuthorName != "F33 Author Patched" || patchedReview.AuthorSchool == nil || *patchedReview.AuthorSchool != "F33 School" || patchedReview.IsPublished || patchedReview.UserId == nil || *patchedReview.UserId != userID {
		t.Fatal("review PATCH did not preserve absent fields")
	}
	patchedReview = reviewResponse(t, apiRequest(t, router, http.MethodPatch, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), `{"is_published":true,"author_school":null,"user_id":null}`, adminCookie), http.StatusOK)
	if !patchedReview.IsPublished || patchedReview.AuthorSchool != nil || patchedReview.UserId != nil {
		t.Fatal("review PATCH did not moderate and clear nullable fields")
	}
	publicReview := apiRequest(t, router, http.MethodGet, "/v1/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), "", nil)
	var publicReviewValue api.Review
	if publicReview.Code != http.StatusOK || json.Unmarshal(publicReview.Body.Bytes(), &publicReviewValue) != nil || publicReviewValue.Id != reviewDraft.Id || strings.Contains(publicReview.Body.String(), "user_id") {
		t.Fatal("public review response leaked the user association or omitted the moderated review")
	}
	if _, offset := publicReviewValue.CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatal("review timestamps were not represented in fixed GMT+7")
	}
	linkedPublicReview := apiRequest(t, router, http.MethodGet, "/v1/reviews/"+strconv.FormatInt(reviewLinked.Id, 10), "", nil)
	if linkedPublicReview.Code != http.StatusOK || strings.Contains(linkedPublicReview.Body.String(), "user_id") {
		t.Fatal("public linked review response exposed user_id")
	}
	reviewOrderTimestamp := time.Date(2099, time.January, 1, 0, 0, 0, 0, timezone.GMT7)
	if _, err := pool.Exec(context.Background(), `
		UPDATE reviews SET created_at = $2
		WHERE id = ANY($1::bigint[])`, []int64{reviewDraft.Id, reviewLinked.Id, reviewHidden.Id, reviewHiddenSecond.Id}, reviewOrderTimestamp); err != nil {
		t.Fatal("set review ordering fixture timestamps")
	}

	var expectedPublicReviewTotal int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM reviews WHERE is_published = TRUE`).Scan(&expectedPublicReviewTotal); err != nil {
		t.Fatal("count published review fixtures")
	}
	publicReviews := apiRequest(t, router, http.MethodGet, "/v1/reviews?per_page=1", "", nil)
	var publicReviewPage api.ReviewPage
	if publicReviews.Code != http.StatusOK || json.Unmarshal(publicReviews.Body.Bytes(), &publicReviewPage) != nil || publicReviewPage.Meta.Total != expectedPublicReviewTotal || len(publicReviewPage.Data) != 1 || publicReviewPage.Data[0].Id != reviewLinked.Id {
		t.Fatal("public review pagination did not return the published total")
	}
	publicReviewPageTwo := apiRequest(t, router, http.MethodGet, "/v1/reviews?page=2&per_page=1", "", nil)
	if publicReviewPageTwo.Code != http.StatusOK || json.Unmarshal(publicReviewPageTwo.Body.Bytes(), &publicReviewPage) != nil || len(publicReviewPage.Data) != 1 || publicReviewPage.Data[0].Id != reviewDraft.Id {
		t.Fatal("public reviews did not order equal created_at timestamps by descending id")
	}
	for _, query := range []string{"page=0", "per_page=101", "per_page=invalid"} {
		if got := apiRequest(t, router, http.MethodGet, "/v1/reviews?"+query, "", nil); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid public reviews query %q status = %d, want 422", query, got.Code)
		}
	}
	var expectedPublished, expectedUnpublished int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FILTER (WHERE is_published), count(*) FILTER (WHERE NOT is_published) FROM reviews`).Scan(&expectedPublished, &expectedUnpublished); err != nil {
		t.Fatal("count admin review fixtures")
	}
	adminReviews := apiRequest(t, router, http.MethodGet, "/v1/admin/reviews?is_published=false&per_page=1", "", adminCookie)
	var adminReviewPage api.ReviewAdminPage
	if adminReviews.Code != http.StatusOK || json.Unmarshal(adminReviews.Body.Bytes(), &adminReviewPage) != nil || adminReviewPage.Meta.Total != expectedUnpublished || adminReviewPage.Meta.TotalPages != expectedUnpublished || len(adminReviewPage.Data) != 1 || adminReviewPage.Data[0].IsPublished || adminReviewPage.Data[0].Id != reviewHiddenSecond.Id {
		t.Fatal("admin unpublished review filter or pagination did not match")
	}
	adminReviewsPageTwo := apiRequest(t, router, http.MethodGet, "/v1/admin/reviews?is_published=false&page=2&per_page=1", "", adminCookie)
	if adminReviewsPageTwo.Code != http.StatusOK || json.Unmarshal(adminReviewsPageTwo.Body.Bytes(), &adminReviewPage) != nil || len(adminReviewPage.Data) != 1 || adminReviewPage.Data[0].Id != reviewHidden.Id {
		t.Fatal("admin reviews did not order equal created_at timestamps by descending id")
	}
	adminReviewsPublished := apiRequest(t, router, http.MethodGet, "/v1/admin/reviews?is_published=true", "", adminCookie)
	if adminReviewsPublished.Code != http.StatusOK || json.Unmarshal(adminReviewsPublished.Body.Bytes(), &adminReviewPage) != nil || adminReviewPage.Meta.Total != expectedPublished {
		t.Fatal("admin published review filter did not match the database total")
	}
	if got := apiRequest(t, router, http.MethodPatch, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), `{"rating":7}`, adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("out-of-range moderation update status = %d, want 422", got.Code)
	}

	if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatal("delete linked review user fixture")
	}
	var linkedUserID *int64
	var linkedAuthorName string
	if err := pool.QueryRow(context.Background(), `SELECT user_id, author_name FROM reviews WHERE id = $1`, reviewLinked.Id).Scan(&linkedUserID, &linkedAuthorName); err != nil || linkedUserID != nil || linkedAuthorName != "F33 Author "+suffix+" linked" {
		t.Fatal("deleting a user did not retain its review with user_id set to null")
	}
	if got := apiRequest(t, router, http.MethodGet, "/v1/admin/reviews?is_published=not-a-bool", "", adminCookie); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid admin review filter status = %d, want 422", got.Code)
	}

	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/posts/"+strconv.FormatInt(postPublishedNull.Id, 10), "", adminCookie); got.Code != http.StatusNoContent {
		t.Fatalf("delete admin post status = %d, want 204", got.Code)
	}
	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/posts/9223372036854775807", "", adminCookie); got.Code != http.StatusNotFound {
		t.Fatalf("delete missing admin post status = %d, want 404", got.Code)
	}
	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/reviews/"+strconv.FormatInt(reviewDraft.Id, 10), "", adminCookie); got.Code != http.StatusNoContent {
		t.Fatalf("delete admin review status = %d, want 204", got.Code)
	}
	if got := apiRequest(t, router, http.MethodDelete, "/v1/admin/reviews/9223372036854775807", "", adminCookie); got.Code != http.StatusNotFound {
		t.Fatalf("delete missing admin review status = %d, want 404", got.Code)
	}
}

func createPostFixture(t *testing.T, router http.Handler, cookie *http.Cookie, body map[string]any) api.PostAdmin {
	t.Helper()
	response := apiRequest(t, router, http.MethodPost, "/v1/admin/posts", jsonText(t, body), cookie)
	return postResponse(t, response, http.StatusCreated)
}

func postResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.PostAdmin {
	t.Helper()
	var value api.PostAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("post response status = %d, want %d", response.Code, expectedStatus)
	}
	return value
}

func reviewRequestBody(author string, published bool, userID *int64) map[string]any {
	return map[string]any{
		"user_id": userID, "author_name": author, "author_school": "F33 School",
		"rating": 5, "content": "F33 review content " + author, "is_published": published,
	}
}

func createReviewFixture(t *testing.T, router http.Handler, cookie *http.Cookie, body map[string]any) api.ReviewAdmin {
	t.Helper()
	response := apiRequest(t, router, http.MethodPost, "/v1/admin/reviews", jsonText(t, body), cookie)
	var value api.ReviewAdmin
	if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("review response status = %d, want 201", response.Code)
	}
	return value
}

func reviewResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) api.ReviewAdmin {
	t.Helper()
	var value api.ReviewAdmin
	if response.Code != expectedStatus || json.Unmarshal(response.Body.Bytes(), &value) != nil {
		t.Fatalf("admin review response status = %d, want %d with valid JSON", response.Code, expectedStatus)
	}
	return value
}

func jsonText(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal("encode blog/review fixture")
	}
	return string(encoded)
}

func destroySession(t *testing.T, sessions *scs.SessionManager, cookie *http.Cookie) {
	t.Helper()
	ctx, err := sessions.Load(context.Background(), cookie.Value)
	if err == nil {
		if err := sessions.Destroy(ctx); err != nil {
			t.Error("destroy integration session")
		}
	}
}
