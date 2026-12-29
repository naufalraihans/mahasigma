package main

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestDashboardsPostgres(t *testing.T) {
	env := newPaymentsEnv(t)

	// Auth guards.
	env.mustError(env.do(http.MethodGet, "/v1/user/dashboard", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodGet, "/v1/user/dashboard", nil, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodGet, "/v1/admin/dashboard", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodGet, "/v1/admin/dashboard", nil, env.unverifiedAdminCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodGet, "/v1/admin/dashboard", nil, env.userCookie), http.StatusForbidden, "FORBIDDEN")
	adminOwn := env.mustStatus(env.do(http.MethodGet, "/v1/user/dashboard", nil, env.adminCookie), http.StatusOK)
	adminOwnBody := env.decode(adminOwn)
	if int(paymentsNum(t, adminOwnBody["attempts_total"], "admin attempts_total")) != 0 || adminOwnBody["best_score"] != nil {
		t.Fatalf("unexpected admin own dashboard: %#v", adminOwnBody)
	}

	// Fixtures: free tryout with one PU and one PPU question owned by it.
	tryoutID := createTryoutFixture(t, env.router, env.adminCookie, env.prefix+"-dash", true)
	setSubtestsFixture(t, env.router, env.adminCookie, tryoutID,
		map[string]any{"name": "PU", "duration_minutes": 1},
		map[string]any{"name": "PPU", "duration_minutes": 1})
	qPU := createQuestionFixture(t, env.router, env.adminCookie, tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-dash-pu",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	qPPU := createQuestionFixture(t, env.router, env.adminCookie, tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-dash-ppu",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "C", "is_correct": true, "order_index": 2},
		},
	})
	env.mustStatus(env.do(http.MethodPatch, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), map[string]any{"status": "published"}, env.adminCookie), http.StatusOK)
	slug := env.prefix + "-dash"

	startAttempt := func() int64 {
		t.Helper()
		response := env.do(http.MethodPost, "/v1/user/tryouts/"+slug+"/attempts", nil, env.userCookie)
		if response.Code != http.StatusCreated {
			t.Fatalf("start attempt status=%d body=%s", response.Code, response.Body.String())
		}
		return int64(paymentsNum(t, env.decode(response)["id"], "attempt id"))
	}
	saveAnswer := func(attemptID, questionID int64, answer []string) {
		t.Helper()
		env.mustStatus(env.do(http.MethodPatch, fmt.Sprintf("/v1/user/attempts/%d/answers/%d", attemptID, questionID), map[string]any{"answer": answer}, env.userCookie), http.StatusOK)
	}
	submitAttempt := func(attemptID int64) map[string]any {
		t.Helper()
		response := env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/submit", attemptID), nil, env.userCookie), http.StatusOK)
		return env.decode(response)
	}
	finishSubtest := func(attemptID int64) map[string]any {
		t.Helper()
		response := env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/finish", attemptID), nil, env.userCookie), http.StatusOK)
		return env.decode(response)
	}
	startSubtest := func(attemptID int64) {
		t.Helper()
		response := env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/start", attemptID), nil, env.userCookie), http.StatusOK)
		if env.decode(response)["current_subtest"] != "PPU" {
			t.Fatalf("start PPU mismatch: %s", response.Body.String())
		}
	}
	finishBoth := func(attemptID int64) map[string]any {
		t.Helper()
		finishSubtest(attemptID)        // PU -> paused
		startSubtest(attemptID)         // PPU active
		return finishSubtest(attemptID) // PPU -> final attempt
	}

	// Attempt 1: PU correct, PPU wrong/unanswered -> 50.
	a1 := startAttempt()
	saveAnswer(a1, qPU, []string{"A"})
	if final := finishBoth(a1); final["status"] != "submitted" || paymentsNum(t, final["score"], "a1 final score") != 50 {
		t.Fatalf("attempt 1 final finish mismatch: %#v", final)
	}
	if result := submitAttempt(a1); result["status"] != "submitted" || paymentsNum(t, result["score"], "a1 score") != 50 {
		t.Fatalf("attempt 1 result mismatch: %#v", result)
	}
	// Attempt 2: both correct -> 100.
	a2 := startAttempt()
	saveAnswer(a2, qPU, []string{"A"})
	finishSubtest(a2)
	startSubtest(a2)
	saveAnswer(a2, qPPU, []string{"A", "C"})
	if final := finishSubtest(a2); final["status"] != "submitted" || paymentsNum(t, final["score"], "a2 final score") != 100 {
		t.Fatalf("attempt 2 final finish mismatch: %#v", final)
	}
	if result := submitAttempt(a2); result["status"] != "submitted" || paymentsNum(t, result["score"], "a2 score") != 100 {
		t.Fatalf("attempt 2 result mismatch: %#v", result)
	}
	// Attempt 3: PPU correct, PU unanswered -> 50.
	a3 := startAttempt()
	finishSubtest(a3)
	startSubtest(a3)
	saveAnswer(a3, qPPU, []string{"A", "C"})
	if final := finishSubtest(a3); final["status"] != "submitted" || paymentsNum(t, final["score"], "a3 final score") != 50 {
		t.Fatalf("attempt 3 final finish mismatch: %#v", final)
	}
	if result := submitAttempt(a3); result["status"] != "submitted" || paymentsNum(t, result["score"], "a3 score") != 50 {
		t.Fatalf("attempt 3 result mismatch: %#v", result)
	}
	// Attempt 4: expired on the last active subtest (no answers, score 0).
	a4 := startAttempt()
	finishSubtest(a4)
	startSubtest(a4)
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE attempt_subtests SET expires_at = now() - interval '1 minute'
		WHERE attempt_id = $1 AND status = 'in_progress'`, a4); err != nil {
		t.Fatal("force subtest expiry")
	}
	expiredResp := env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", a4), nil, env.userCookie), http.StatusOK)
	if env.decode(expiredResp)["status"] != "expired" {
		t.Fatalf("attempt 4 did not expire: %s", expiredResp.Body.String())
	}
	// Attempt 5 & 6: submitted with no answers -> 0.
	a5 := startAttempt()
	if final := finishBoth(a5); final["status"] != "submitted" || paymentsNum(t, final["score"], "a5 final score") != 0 {
		t.Fatalf("attempt 5 final finish mismatch: %#v", final)
	}
	if result := submitAttempt(a5); result["status"] != "submitted" || paymentsNum(t, result["score"], "a5 score") != 0 {
		t.Fatalf("attempt 5 result mismatch: %#v", result)
	}
	a6 := startAttempt()
	if final := finishBoth(a6); final["status"] != "submitted" || paymentsNum(t, final["score"], "a6 final score") != 0 {
		t.Fatalf("attempt 6 final finish mismatch: %#v", final)
	}
	if result := submitAttempt(a6); result["status"] != "submitted" || paymentsNum(t, result["score"], "a6 score") != 0 {
		t.Fatalf("attempt 6 result mismatch: %#v", result)
	}
	// Attempt 7: still in progress, excluded from finalized aggregation.
	a7 := startAttempt()
	_ = a7

	// Entitlements: paid order, lifetime manual grant, revoked grant, expired grant.
	pkgDash1, _ := env.createPackage("dash1", 20000, 7, "active")
	pkgDash2, _ := env.createPackage("dash2", 1000, 0, "active")
	pkgDash3, _ := env.createPackage("dash3", 1000, 5, "active")
	pkgDash4, _ := env.createPackage("dash4", 1000, 5, "active")
	dashOrder := env.createOrder(env.userCookie, pkgDash1, http.StatusCreated)
	dashOrderID := int64(paymentsNum(t, dashOrder["id"], "dash order id"))
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(dashOrder["order_code"].(string), 20000, "SUCCESS"))) {
		t.Fatal("dash order webhook was received=false")
	}
	var e1ID int64
	if err := env.pool.QueryRow(context.Background(), `SELECT id FROM entitlements WHERE order_id = $1`, dashOrderID).Scan(&e1ID); err != nil {
		t.Fatal("lookup e1")
	}
	e2Resp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.userID, "package_id": pkgDash2}, env.adminCookie), http.StatusCreated)
	e2ID := int64(paymentsNum(t, env.decode(e2Resp)["id"], "e2 id"))
	e3Resp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.userID, "package_id": pkgDash3}, env.adminCookie), http.StatusCreated)
	e3ID := int64(paymentsNum(t, env.decode(e3Resp)["id"], "e3 id"))
	env.mustStatus(env.do(http.MethodDelete, fmt.Sprintf("/v1/admin/entitlements/%d", e3ID), nil, env.adminCookie), http.StatusNoContent)
	e4Resp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.userID, "package_id": pkgDash4}, env.adminCookie), http.StatusCreated)
	e4ID := int64(paymentsNum(t, env.decode(e4Resp)["id"], "e4 id"))
	if _, err := env.pool.Exec(context.Background(), `UPDATE entitlements SET expires_at = now() - interval '1 minute' WHERE id = $1`, e4ID); err != nil {
		t.Fatal("expire e4")
	}

	// User dashboard.
	dashboardResp := env.mustStatus(env.do(http.MethodGet, "/v1/user/dashboard", nil, env.userCookie), http.StatusOK)
	dashboard := env.decode(dashboardResp)
	if int(paymentsNum(t, dashboard["attempts_total"], "attempts_total")) != 7 {
		t.Fatalf("attempts_total = %v, want 7", dashboard["attempts_total"])
	}
	if paymentsNum(t, dashboard["best_score"], "best_score") != 100 {
		t.Fatalf("best_score = %v, want 100", dashboard["best_score"])
	}
	attempts := paymentsSlice(t, dashboard["attempts"], "attempts")
	if len(attempts) != 5 {
		t.Fatalf("dashboard attempts len=%d, want 5", len(attempts))
	}
	wantAttemptIDs := []int64{a7, a6, a5, a4, a3}
	wantStatuses := []string{"in_progress", "submitted", "submitted", "expired", "submitted"}
	for index, raw := range attempts {
		item := paymentsMap(t, raw, "dashboard attempt")
		if int64(paymentsNum(t, item["id"], "attempt id")) != wantAttemptIDs[index] || item["status"] != wantStatuses[index] {
			t.Fatalf("dashboard attempt[%d] = %#v, want id=%d status=%s", index, item, wantAttemptIDs[index], wantStatuses[index])
		}
		if item["tryout_slug"] != slug || item["tryout_title"] == "" {
			t.Fatalf("dashboard attempt[%d] tryout mismatch: %#v", index, item)
		}
		assertTimeGMT7(t, item["started_at"], "started_at")
	}
	activeEnts := paymentsSlice(t, dashboard["active_entitlements"], "active_entitlements")
	if len(activeEnts) != 2 {
		t.Fatalf("active_entitlements len=%d, want 2: %#v", len(activeEnts), activeEnts)
	}
	if int64(paymentsNum(t, paymentsMap(t, activeEnts[0], "active ent 0")["id"], "id")) != e2ID ||
		int64(paymentsNum(t, paymentsMap(t, activeEnts[1], "active ent 1")["id"], "id")) != e1ID {
		t.Fatalf("active_entitlements order/ids mismatch: %#v", activeEnts)
	}
	subtests := paymentsSlice(t, dashboard["subtest_scores"], "subtest_scores")
	if len(subtests) != 2 {
		t.Fatalf("subtest_scores len=%d, want 2: %#v", len(subtests), subtests)
	}
	for index, wantSubtest := range []string{"PPU", "PU"} {
		item := paymentsMap(t, subtests[index], "subtest score")
		if item["subtest"] != wantSubtest {
			t.Fatalf("subtest_scores[%d].subtest = %v, want %s", index, item["subtest"], wantSubtest)
		}
		if math.Abs(paymentsNum(t, item["average_score"], "average_score")-33.33) > 0.0001 {
			t.Fatalf("subtest_scores[%d].average_score = %v, want 33.33", index, item["average_score"])
		}
		if int(paymentsNum(t, item["correct"], "correct")) != 2 || int(paymentsNum(t, item["total"], "total")) != 6 {
			t.Fatalf("subtest_scores[%d] totals = %#v, want correct=2 total=6", index, item)
		}
	}

	// Other user has empty dashboard with arrays (not null).
	otherEmpty := env.mustStatus(env.do(http.MethodGet, "/v1/user/dashboard", nil, env.otherCookie), http.StatusOK)
	otherBody := env.decode(otherEmpty)
	if int(paymentsNum(t, otherBody["attempts_total"], "other attempts_total")) != 0 || otherBody["best_score"] != nil ||
		len(paymentsSlice(t, otherBody["attempts"], "other attempts")) != 0 ||
		len(paymentsSlice(t, otherBody["active_entitlements"], "other entitlements")) != 0 ||
		len(paymentsSlice(t, otherBody["subtest_scores"], "other subtest_scores")) != 0 {
		t.Fatalf("unexpected other dashboard: %#v", otherBody)
	}
	if !strings.Contains(otherEmpty.Body.String(), `"attempts":[]`) ||
		!strings.Contains(otherEmpty.Body.String(), `"subtest_scores":[]`) ||
		!strings.Contains(otherEmpty.Body.String(), `"active_entitlements":[]`) {
		t.Fatalf("empty dashboard arrays are not []: %s", otherEmpty.Body.String())
	}

	// Admin dashboard: include pending orders, with one stale pending order lazily expired.
	pkgDash5, _ := env.createPackage("dash5", 1000, 1, "active")
	staleOrder := env.createOrder(env.otherCookie, pkgDash1, http.StatusCreated)
	staleOrderID := int64(paymentsNum(t, staleOrder["id"], "stale order id"))
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET payment_expires_at = now() - interval '1 minute' WHERE id = $1`, staleOrderID); err != nil {
		t.Fatal("make stale pending order")
	}
	env.createOrder(env.userCookie, pkgDash5, http.StatusCreated)
	expectedActivePending := env.dbCount(`SELECT count(*) FROM orders WHERE status = 'pending' AND (payment_expires_at IS NULL OR payment_expires_at > now())`)
	totalPendingBefore := env.dbCount(`SELECT count(*) FROM orders WHERE status = 'pending'`)
	if totalPendingBefore != expectedActivePending+1 {
		t.Fatalf("stale pending fixture mismatch: before=%d active=%d", totalPendingBefore, expectedActivePending)
	}
	adminDashResp := env.mustStatus(env.do(http.MethodGet, "/v1/admin/dashboard", nil, env.adminCookie), http.StatusOK)
	adminDash := env.decode(adminDashResp)
	if staleRow := env.dbOrder(staleOrderID); staleRow.Status != "expired" {
		t.Fatalf("admin dashboard did not lazy-expire stale pending order: %q", staleRow.Status)
	}
	if int(paymentsNum(t, adminDash["pending_orders"], "pending_orders")) != expectedActivePending {
		t.Fatalf("pending_orders = %v, want %d", adminDash["pending_orders"], expectedActivePending)
	}
	expectedUsers := env.dbCount(`SELECT count(*) FROM users`)
	expectedTryouts := env.dbCount(`SELECT count(*) FROM tryouts`)
	expectedQuestions := env.dbCount(`SELECT count(*) FROM questions`)
	expectedPaid := env.dbCount(`SELECT count(*) FROM orders WHERE status = 'paid'`)
	var expectedRevenue int64
	if err := env.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(amount), 0)::bigint FROM orders WHERE status = 'paid'`).Scan(&expectedRevenue); err != nil {
		t.Fatal("expected revenue query")
	}
	if expectedPaid < 1 || expectedRevenue < 20000 {
		t.Fatalf("paid/revenue fixtures missing: paid=%d revenue=%d", expectedPaid, expectedRevenue)
	}
	if int(paymentsNum(t, adminDash["users_total"], "users_total")) != expectedUsers ||
		int(paymentsNum(t, adminDash["tryouts_total"], "tryouts_total")) != expectedTryouts ||
		int(paymentsNum(t, adminDash["questions_total"], "questions_total")) != expectedQuestions ||
		int(paymentsNum(t, adminDash["orders_paid_total"], "orders_paid_total")) != expectedPaid ||
		int64(paymentsNum(t, adminDash["revenue_total"], "revenue_total")) != expectedRevenue {
		t.Fatalf("admin dashboard mismatch: got=%#v expected users=%d tryouts=%d questions=%d paid=%d revenue=%d",
			adminDash, expectedUsers, expectedTryouts, expectedQuestions, expectedPaid, expectedRevenue)
	}
}
