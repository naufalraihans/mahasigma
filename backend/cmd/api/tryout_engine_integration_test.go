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
	"sync"
	"testing"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func TestTryoutEnginePostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F4_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F4_INTEGRATION=1 to use the configured local PostgreSQL database")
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
	prefix := "tryout-integration-" + suffix
	adminEmail := prefix + "-admin@example.test"
	userEmail := prefix + "-user@example.test"
	otherEmail := prefix + "-other@example.test"
	password := "tryout-integration-password"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal("hash integration password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $4, 'Tryout admin', 'admin', TRUE, now()),
		       ($2, $4, 'Tryout user', 'user', TRUE, now()),
		       ($3, $4, 'Tryout other', 'user', TRUE, now())`, adminEmail, userEmail, otherEmail, passwordHash); err != nil {
		t.Fatal("insert tryout users")
	}
	defer func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM tryout_attempts WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM tryouts WHERE slug LIKE $1`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM questions WHERE stem LIKE $1`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2, $3)`, adminEmail, userEmail, otherEmail)
	}()

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure sessions")
	}
	defer stopSessions()
	authRepository := repository.NewAuth(pool)
	authHandler := handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	tryoutHandler := handler.NewTryoutEngineHandler(usecase.NewTryoutEngine(repository.NewTryoutEngine(pool), cfg.ScoreWeights))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithTryoutEngine(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, nil, nil, nil, nil, nil, t.TempDir(), tryoutHandler)

	if response := apiRequest(t, router, http.MethodGet, "/v1/user/tryouts", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous tryout request status = %d, want 401", response.Code)
	}
	adminCookie := loginUser(t, router, adminEmail, password)
	userCookie := loginUser(t, router, userEmail, password)
	otherCookie := loginUser(t, router, otherEmail, password)

	if response := apiRequest(t, router, http.MethodGet, "/v1/admin/questions?tryout_id=1", "", userCookie); response.Code != http.StatusForbidden {
		t.Fatalf("user admin request status = %d, want 403", response.Code)
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/user/attempts", "", adminCookie); response.Code != http.StatusOK {
		t.Fatalf("verified admin user route status = %d, want 200 body=%s", response.Code, response.Body.String())
	}

	tryoutID := createTryoutFixture(t, router, adminCookie, prefix+"-free", true)
	setSubtestsFixture(t, router, adminCookie, tryoutID,
		map[string]any{"name": "PU", "duration_minutes": 1},
		map[string]any{"name": "PPU", "duration_minutes": 1})
	invalidQuestion := jsonRequest(t, router, http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "PU", "type": "single_choice", "stem": prefix + "-invalid", "options": []any{},
	}, adminCookie)
	if invalidQuestion.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid question status = %d, want 422", invalidQuestion.Code)
	}

	q1 := createQuestionFixture(t, router, adminCookie, tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": prefix + "-q1-original",
		"explanation": "original explanation",
		"options": []any{
			map[string]any{"label": "A", "content": "original A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "original B", "is_correct": false, "order_index": 1},
		},
	})
	q2 := createQuestionFixture(t, router, adminCookie, tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": prefix + "-q2-original",
		"explanation": "multi explanation",
		"options": []any{
			map[string]any{"label": "A", "content": "multi A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "multi B", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "multi C", "is_correct": true, "order_index": 2},
		},
	})
	invalidTrueFalse := jsonRequest(t, router, http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "PU", "type": "true_false", "stem": prefix + "-invalid-true-false", "short_answer": "TRUE",
	}, adminCookie)
	if invalidTrueFalse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("non-exact true_false key status = %d, want 422", invalidTrueFalse.Code)
	}
	typesID := createTryoutFixture(t, router, adminCookie, prefix+"-types", true)
	setSubtestsFixture(t, router, adminCookie, typesID, map[string]any{"name": "PU", "duration_minutes": 1})
	q3 := createQuestionFixture(t, router, adminCookie, typesID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": prefix + "-q3-true-false", "short_answer": "true",
	})
	q4 := createQuestionFixture(t, router, adminCookie, typesID, map[string]any{
		"subtest": "PU", "type": "short_text", "stem": prefix + "-q4-short-text", "short_answer": "New York",
	})
	filteredQuestions := apiRequest(t, router, http.MethodGet, "/v1/admin/questions?tryout_id="+strconv.FormatInt(tryoutID, 10)+"&subtest=PU&type=single_choice&page=1&per_page=1", "", adminCookie)
	if filteredQuestions.Code != http.StatusOK || !strings.Contains(filteredQuestions.Body.String(), "\"total\":1") {
		t.Fatalf("question filter/pagination response = %d %s", filteredQuestions.Code, filteredQuestions.Body.String())
	}

	patchNull := jsonRequest(t, router, http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(q1, 10), map[string]any{"explanation": nil}, adminCookie)
	if patchNull.Code != http.StatusOK {
		t.Fatalf("nullable question patch status = %d, want 200", patchNull.Code)
	}
	var patchedQuestion map[string]any
	decodeJSON(t, patchNull, &patchedQuestion)
	if patchedQuestion["explanation"] != nil || len(patchedQuestion["options"].([]any)) != 2 {
		t.Fatal("question PATCH did not clear nullable explanation while preserving absent options")
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(q1, 10), map[string]any{"explanation": "original explanation"}, adminCookie); response.Code != http.StatusOK {
		t.Fatalf("restore question explanation status = %d, want 200", response.Code)
	}

	emptyPublished := jsonRequest(t, router, http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": prefix + "-empty", "title": "Empty", "duration_minutes": 1, "is_free": true, "status": "published",
	}, adminCookie)
	if emptyPublished.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty published tryout status = %d, want 422", emptyPublished.Code)
	}

	// Reorder-only association validation for the free tryout's owned questions.
	invalidAssociation := jsonRequest(t, router, http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/questions", map[string]any{
		"question_ids": []int64{q1, q1},
	}, adminCookie)
	if invalidAssociation.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate question association status = %d, want 422", invalidAssociation.Code)
	}
	unknownAssociation := jsonRequest(t, router, http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/questions", map[string]any{
		"question_ids": []int64{q1, 9223372036854775807},
	}, adminCookie)
	if unknownAssociation.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown question association status = %d, want 422", unknownAssociation.Code)
	}
	ordered := jsonRequest(t, router, http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/questions", map[string]any{
		"question_ids": []int64{q2, q1},
	}, adminCookie)
	if ordered.Code != http.StatusOK {
		t.Fatalf("question association status = %d, want 200", ordered.Code)
	}
	var orderedBody map[string]any
	decodeJSON(t, ordered, &orderedBody)
	questions := orderedBody["questions"].([]any)
	if int64(questions[0].(map[string]any)["id"].(float64)) != q2 || int64(questions[1].(map[string]any)["id"].(float64)) != q1 {
		t.Fatal("tryout question order did not preserve submitted order")
	}
	published := jsonRequest(t, router, http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "published"}, adminCookie)
	if published.Code != http.StatusOK {
		t.Fatalf("publish tryout status = %d, want 200", published.Code)
	}

	paidID := createTryoutFixture(t, router, adminCookie, prefix+"-paid", false)
	setSubtestsFixture(t, router, adminCookie, paidID, map[string]any{"name": "PU", "duration_minutes": 1})
	createQuestionFixture(t, router, adminCookie, paidID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": prefix + "-paid-q", "short_answer": "true",
	})
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(paidID, 10), map[string]any{"status": "published"}, adminCookie); response.Code != http.StatusOK {
		t.Fatalf("paid tryout publish status = %d, want 200", response.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(typesID, 10), map[string]any{"status": "published"}, adminCookie); response.Code != http.StatusOK {
		t.Fatalf("typed tryout publish status = %d, want 200", response.Code)
	}

	userList := apiRequest(t, router, http.MethodGet, "/v1/user/tryouts", "", userCookie)
	if userList.Code != http.StatusOK || strings.Contains(userList.Body.String(), "is_correct") || strings.Contains(userList.Body.String(), "short_answer") {
		t.Fatalf("user tryout list status/body leaked question keys: status=%d", userList.Code)
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/tryouts/"+prefix+"-paid/attempts", "", userCookie); response.Code != http.StatusForbidden {
		t.Fatalf("paid tryout without entitlement status = %d, want 403", response.Code)
	}
	typedStart := apiRequest(t, router, http.MethodPost, "/v1/user/tryouts/"+prefix+"-types/attempts", "", userCookie)
	if typedStart.Code != http.StatusCreated {
		t.Fatalf("typed attempt start status = %d, want 201", typedStart.Code)
	}
	typedAttemptID := int64(mustJSON(t, typedStart)["id"].(float64))
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/answers/"+strconv.FormatInt(q3, 10), map[string]any{"answer": []string{}}, userCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty true_false answer status = %d, want 422", response.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/answers/"+strconv.FormatInt(q3, 10), map[string]any{"answer": []string{"true"}}, userCookie); response.Code != http.StatusOK {
		t.Fatalf("true_false answer status = %d, want 200", response.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/answers/"+strconv.FormatInt(q4, 10), map[string]any{"answer": []string{}}, userCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty short_text answer status = %d, want 422", response.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/answers/"+strconv.FormatInt(q4, 10), map[string]any{"answer": []string{" new   york "}}, userCookie); response.Code != http.StatusOK {
		t.Fatalf("short_text normalized answer status = %d, want 200", response.Code)
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/subtests/finish", "", userCookie); response.Code != http.StatusOK {
		t.Fatalf("typed attempt finish subtest status = %d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(typedAttemptID, 10)+"/submit", "", userCookie); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "\"score\":100") {
		t.Fatalf("typed attempt submit status/body = %d %s", response.Code, response.Body.String())
	}

	start := apiRequest(t, router, http.MethodPost, "/v1/user/tryouts/"+prefix+"-free/attempts", "", userCookie)
	if start.Code != http.StatusCreated {
		t.Fatalf("start attempt status = %d, want 201", start.Code)
	}
	var startBody map[string]any
	decodeJSON(t, start, &startBody)
	attemptID := int64(startBody["id"].(float64))
	if strings.Contains(start.Body.String(), "is_correct") || strings.Contains(start.Body.String(), "short_answer") || strings.Contains(start.Body.String(), "explanation") {
		t.Fatal("active attempt leaked an answer key")
	}
	if len(startBody["questions"].([]any)) != 1 || startBody["current_subtest"] != "PU" || startBody["expires_at"] != nil {
		t.Fatalf("active attempt did not expose only active subtest snapshot: %#v", startBody)
	}
	if startQuestion := startBody["questions"].([]any)[0].(map[string]any); int64(startQuestion["id"].(float64)) != q1 || startQuestion["subtest"] != "PU" {
		t.Fatalf("active PU question mismatch: %#v", startQuestion)
	}

	resumeAfterUnpublish := jsonRequest(t, router, http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "draft"}, adminCookie)
	if resumeAfterUnpublish.Code != http.StatusOK {
		t.Fatalf("unpublish active tryout status = %d, want 200", resumeAfterUnpublish.Code)
	}
	resumed := apiRequest(t, router, http.MethodPost, "/v1/user/tryouts/"+prefix+"-free/attempts", "", userCookie)
	if resumed.Code != http.StatusOK || int64(mustJSON(t, resumed)["id"].(float64)) != attemptID {
		t.Fatalf("active attempt was not resumed after unpublish: status=%d", resumed.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "published"}, adminCookie); response.Code != http.StatusOK {
		t.Fatalf("republish active tryout status = %d, want 200", response.Code)
	}

	changedSource := jsonRequest(t, router, http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(q1, 10), map[string]any{
		"stem": prefix + "-q1-changed", "explanation": "changed explanation",
		"options": []any{
			map[string]any{"label": "A", "content": "changed A", "is_correct": false, "order_index": 0},
			map[string]any{"label": "B", "content": "changed B", "is_correct": true, "order_index": 1},
		},
	}, adminCookie)
	if changedSource.Code != http.StatusOK {
		t.Fatalf("source question update status = %d, want 200", changedSource.Code)
	}
	// Keep at least one ready PU question before deleting q1 from the published
	// tryout, so the per-subtest publish invariant remains satisfied.
	createQuestionFixture(t, router, adminCookie, tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": prefix + "-free-stopgap", "short_answer": "true",
	})
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/questions/"+strconv.FormatInt(q1, 10), "", adminCookie); response.Code != http.StatusNoContent {
		t.Fatalf("delete source question from published tryout status = %d, want 204", response.Code)
	}

	activeAfterSourceDelete := apiRequest(t, router, http.MethodGet, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10), "", userCookie)
	if activeAfterSourceDelete.Code != http.StatusOK || !strings.Contains(activeAfterSourceDelete.Body.String(), prefix+"-q1-original") || strings.Contains(activeAfterSourceDelete.Body.String(), "changed explanation") {
		t.Fatalf("attempt snapshot changed after source update/delete: status=%d", activeAfterSourceDelete.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/answers/"+strconv.FormatInt(q1, 10), map[string]any{"answer": []string{"A"}}, userCookie); response.Code != http.StatusOK {
		t.Fatalf("answer saved against detached source question status = %d, want 200", response.Code)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/answers/"+strconv.FormatInt(q2, 10), map[string]any{"answer": []string{}}, userCookie); response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "QUESTION_NOT_IN_ACTIVE_SUBTEST") {
		t.Fatalf("future subtest answer status/body = %d %s, want 409 QUESTION_NOT_IN_ACTIVE_SUBTEST", response.Code, response.Body.String())
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/subtests/finish", "", userCookie); response.Code != http.StatusOK {
		t.Fatalf("finish PU status = %d, want 200 body=%s", response.Code, response.Body.String())
	}
	startPPU := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/subtests/start", "", userCookie)
	if startPPU.Code != http.StatusOK {
		t.Fatalf("start PPU status = %d, want 200 body=%s", startPPU.Code, startPPU.Body.String())
	}
	var startPPUBody map[string]any
	decodeJSON(t, startPPU, &startPPUBody)
	if startPPUBody["current_subtest"] != "PPU" {
		t.Fatalf("start PPU current_subtest=%v, want PPU", startPPUBody["current_subtest"])
	}
	ppuQuestions := startPPUBody["questions"].([]any)
	if len(ppuQuestions) != 1 || int64(ppuQuestions[0].(map[string]any)["id"].(float64)) != q2 {
		t.Fatalf("start PPU questions mismatch: %#v", ppuQuestions)
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/answers/"+strconv.FormatInt(q2, 10), map[string]any{"answer": []string{}}, userCookie); response.Code != http.StatusOK {
		t.Fatalf("empty multi choice answer status = %d, want 200", response.Code)
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/submit", "", userCookie); response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "ATTEMPT_INCOMPLETE") {
		t.Fatalf("submit before final subtest status/body = %d %s, want 409 ATTEMPT_INCOMPLETE", response.Code, response.Body.String())
	}
	finishPPU := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/subtests/finish", "", userCookie)
	if finishPPU.Code != http.StatusOK {
		t.Fatalf("finish PPU status = %d, want 200 body=%s", finishPPU.Code, finishPPU.Body.String())
	}
	var finishBody map[string]any
	decodeJSON(t, finishPPU, &finishBody)
	if finishBody["status"] != "submitted" || finishBody["score"].(float64) != 50 || finishBody["current_subtest"] != nil || len(finishBody["questions"].([]any)) != 0 || len(finishBody["answers"].([]any)) != 0 {
		t.Fatalf("finish final attempt mismatch: %#v", finishBody)
	}

	submit := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/submit", "", userCookie)
	if submit.Code != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", submit.Code)
	}
	var result map[string]any
	decodeJSON(t, submit, &result)
	if result["status"] != "submitted" || result["correct_count"].(float64) != 1 || result["total_questions"].(float64) != 2 || result["score"].(float64) != 50 {
		t.Fatalf("unweighted unanswered score = %#v, want submitted/1/2/50", result)
	}
	if strings.Contains(submit.Body.String(), "is_correct") || strings.Contains(submit.Body.String(), "correct_answer") {
		t.Fatal("result leaked answer keys")
	}
	secondSubmit := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/submit", "", userCookie)
	if secondSubmit.Code != http.StatusOK || secondSubmit.Body.String() != submit.Body.String() {
		t.Fatal("submit was not idempotent")
	}
	if response := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/answers/"+strconv.FormatInt(q2, 10), map[string]any{"answer": []string{"A"}}, userCookie); response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "ATTEMPT_FINAL") {
		t.Fatal("autosave after final did not return ATTEMPT_FINAL")
	}
	review := apiRequest(t, router, http.MethodGet, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/review", "", userCookie)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), "original explanation") || !strings.Contains(review.Body.String(), "\"correct_answer\":[\"A\"]") {
		t.Fatalf("review did not use immutable snapshot: status=%d body=%s", review.Code, review.Body.String())
	}
	if response := apiRequest(t, router, http.MethodGet, "/v1/user/attempts/"+strconv.FormatInt(attemptID, 10)+"/result", "", otherCookie); response.Code != http.StatusNotFound {
		t.Fatalf("other user result status = %d, want 404", response.Code)
	}

	var concurrentIDs [2]int64
	var concurrentStatus [2]int
	var wait sync.WaitGroup
	wait.Add(2)
	for index := range concurrentIDs {
		go func(index int) {
			defer wait.Done()
			response := apiRequest(t, router, http.MethodPost, "/v1/user/tryouts/"+prefix+"-free/attempts", "", userCookie)
			concurrentStatus[index] = response.Code
			if response.Code == http.StatusOK || response.Code == http.StatusCreated {
				concurrentIDs[index] = int64(mustJSON(t, response)["id"].(float64))
			}
		}(index)
	}
	wait.Wait()
	if concurrentIDs[0] == 0 || concurrentIDs[0] != concurrentIDs[1] || !((concurrentStatus[0] == http.StatusOK || concurrentStatus[0] == http.StatusCreated) && (concurrentStatus[1] == http.StatusOK || concurrentStatus[1] == http.StatusCreated)) {
		t.Fatalf("concurrent start did not return one winner: ids=%v statuses=%v", concurrentIDs, concurrentStatus)
	}
	activeID := concurrentIDs[0]
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(activeID, 10)+"/subtests/finish", "", userCookie); response.Code != http.StatusOK {
		t.Fatalf("finish PU of concurrent attempt status = %d body=%s", response.Code, response.Body.String())
	}
	if response := apiRequest(t, router, http.MethodPost, "/v1/user/attempts/"+strconv.FormatInt(activeID, 10)+"/subtests/start", "", userCookie); response.Code != http.StatusOK {
		t.Fatalf("start PPU of concurrent attempt status = %d body=%s", response.Code, response.Body.String())
	}
	if _, err := pool.Exec(context.Background(), `UPDATE attempt_subtests SET expires_at = clock_timestamp() - interval '1 second' WHERE attempt_id = $1 AND status = 'in_progress'`, activeID); err != nil {
		t.Fatal("expire active subtest fixture")
	}
	expiredSave := jsonRequest(t, router, http.MethodPatch, "/v1/user/attempts/"+strconv.FormatInt(activeID, 10)+"/answers/"+strconv.FormatInt(q2, 10), map[string]any{"answer": []string{"A"}}, userCookie)
	if expiredSave.Code != http.StatusConflict || !strings.Contains(expiredSave.Body.String(), "ATTEMPT_EXPIRED") {
		t.Fatalf("expired autosave status/body = %d %s", expiredSave.Code, expiredSave.Body.String())
	}
	expiredList := apiRequest(t, router, http.MethodGet, "/v1/user/attempts?status=expired", "", userCookie)
	if expiredList.Code != http.StatusOK || !strings.Contains(expiredList.Body.String(), strconv.FormatInt(activeID, 10)) {
		t.Fatalf("expired attempt was not available in history after lazy expiry")
	}
	expiredDetail := apiRequest(t, router, http.MethodGet, "/v1/user/tryouts/"+prefix+"-free", "", userCookie)
	if expiredDetail.Code != http.StatusOK || !strings.Contains(expiredDetail.Body.String(), "\"status\":\"expired\"") {
		t.Fatalf("expired attempt was not available in tryout detail")
	}

	if response := jsonRequest(t, router, http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/questions", map[string]any{"question_ids": []int64{}}, adminCookie); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty published replacement status = %d, want 422", response.Code)
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/questions/"+strconv.FormatInt(q2, 10), "", adminCookie); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("last published question deletion status = %d body=%s, want 422", response.Code, response.Body.String())
	}
	if response := apiRequest(t, router, http.MethodDelete, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), "", adminCookie); response.Code != http.StatusConflict {
		t.Fatalf("tryout with attempt deletion status = %d, want 409", response.Code)
	}
}

func setSubtestsFixture(t *testing.T, router http.Handler, cookie *http.Cookie, tryoutID int64, subtests ...map[string]any) {
	t.Helper()
	response := jsonRequest(t, router, http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/subtests", map[string]any{"subtests": subtests}, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("set subtests fixture status = %d body=%s", response.Code, response.Body.String())
	}
}

func createQuestionFixture(t *testing.T, router http.Handler, cookie *http.Cookie, tryoutID int64, body map[string]any) int64 {
	t.Helper()
	payload := make(map[string]any, len(body)+1)
	for key, value := range body {
		payload[key] = value
	}
	payload["tryout_id"] = tryoutID
	response := jsonRequest(t, router, http.MethodPost, "/v1/admin/questions", payload, cookie)
	if response.Code != http.StatusCreated {
		t.Fatalf("create question fixture status = %d body=%s", response.Code, response.Body.String())
	}
	return int64(mustJSON(t, response)["id"].(float64))
}

func createTryoutFixture(t *testing.T, router http.Handler, cookie *http.Cookie, slug string, free bool) int64 {
	t.Helper()
	response := jsonRequest(t, router, http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": slug, "title": slug, "duration_minutes": 1, "is_free": free, "status": "draft",
	}, cookie)
	if response.Code != http.StatusCreated {
		t.Fatalf("create tryout fixture status = %d body=%s", response.Code, response.Body.String())
	}
	return int64(mustJSON(t, response)["id"].(float64))
}

func jsonRequest(t *testing.T, router http.Handler, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal("encode request")
	}
	return apiRequest(t, router, method, path, string(encoded), cookie)
}

func decodeJSON(t *testing.T, response *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), destination); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, response.Body.String())
	}
}

func mustJSON(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	decodeJSON(t, response, &value)
	return value
}
