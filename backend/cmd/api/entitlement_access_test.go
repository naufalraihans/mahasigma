package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

func TestEntitlementAccessLifecycle(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("paid-tryout", false, 2)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 2})
	q1 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-paid-q1",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	env.publish(tryoutID)

	hasAccessInList := func(want bool) {
		t.Helper()
		list := env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts", nil, env.userCookie), http.StatusOK)
		body := tryoutDecodeMap(t, list)
		for _, raw := range tryoutArr(t, body["data"], "tryout list") {
			item := tryoutObj(t, raw, "tryout access")
			if tryoutStr(t, item["slug"], "slug") == slug {
				if tryoutBool(t, item["has_access"], "list has_access") != want {
					t.Fatalf("list has_access=%v, want %v", item["has_access"], want)
				}
				detail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK))
				if tryoutBool(t, detail["has_access"], "detail has_access") != want {
					t.Fatalf("detail has_access=%v, want %v", detail["has_access"], want)
				}
				return
			}
		}
		t.Fatalf("user tryout list missing %s", slug)
	}

	// No entitlement: list/detail expose has_access=false and start is 403 PAKET_DIPERLUKAN.
	hasAccessInList(false)
	env.mustError(env.start(slug, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")
	env.mustError(env.start(slug, env.otherCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")

	ctx := context.Background()
	pkgSlug := env.prefix + "-paid-package"
	var packageID int64
	if err := env.pool.QueryRow(ctx, `
		INSERT INTO packages (slug, name, description, price, duration_days, status)
		VALUES ($1, 'Contract Package', 'paid fixture', 10000, 30, 'active')
		RETURNING id`, pkgSlug).Scan(&packageID); err != nil {
		t.Fatalf("insert package fixture: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO package_tryouts (package_id, tryout_id) VALUES ($1, $2)`, packageID, tryoutID); err != nil {
		t.Fatalf("insert package_tryouts fixture: %v", err)
	}
	var entitlementID int64
	if err := env.pool.QueryRow(ctx, `
		INSERT INTO entitlements (user_id, package_id, expires_at, revoked_at)
		VALUES ($1, $2, clock_timestamp() - interval '1 minute', NULL)
		RETURNING id`, env.userID, packageID).Scan(&entitlementID); err != nil {
		t.Fatalf("insert expired entitlement fixture: %v", err)
	}
	// Expired entitlement does not grant access.
	hasAccessInList(false)
	env.mustError(env.start(slug, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")

	// Revoked entitlement (without expiry) does not grant access.
	if _, err := env.pool.Exec(ctx, `
		UPDATE entitlements SET expires_at = NULL, revoked_at = clock_timestamp() WHERE id = $1`, entitlementID); err != nil {
		t.Fatalf("revoke entitlement fixture: %v", err)
	}
	hasAccessInList(false)
	env.mustError(env.start(slug, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")

	// Active future entitlement grants access and allows start.
	if _, err := env.pool.Exec(ctx, `
		UPDATE entitlements SET expires_at = clock_timestamp() + interval '1 hour', revoked_at = NULL WHERE id = $1`, entitlementID); err != nil {
		t.Fatalf("activate entitlement fixture: %v", err)
	}
	hasAccessInList(true)
	attemptID, startBody := env.startCreated(slug, env.userCookie)
	if tryoutStr(t, startBody["status"], "status") != "in_progress" || len(tryoutArr(t, startBody["questions"], "paid start questions")) != 1 {
		t.Fatalf("paid start attempt mismatch: %#v", startBody)
	}
	env.mustStatus(env.answerStrings(attemptID, q1, []string{"A"}, env.userCookie), http.StatusOK)

	// Revoking after start: attempt remains resumable/autosave/submittable from snapshot; new attempt is forbidden.
	if _, err := env.pool.Exec(ctx, `
		UPDATE entitlements SET revoked_at = clock_timestamp() WHERE id = $1`, entitlementID); err != nil {
		t.Fatalf("revoke active entitlement: %v", err)
	}
	hasAccessInList(false)
	resumed := env.mustStatus(env.start(slug, env.userCookie), http.StatusOK)
	resumedBody := tryoutDecodeMap(t, resumed)
	if tryoutInt(t, resumedBody["id"], "resumed id") != attemptID || len(tryoutArr(t, resumedBody["questions"], "resumed questions")) != 1 {
		t.Fatalf("resume after entitlement revoke mismatch: %#v", resumedBody)
	}
	tryoutRequireNoKeyLeak(t, resumed.Body.String())
	env.mustStatus(env.answerStrings(attemptID, q1, []string{"A"}, env.userCookie), http.StatusOK)
	detail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, detail["status"], "status") != "in_progress" || len(tryoutArr(t, detail["questions"], "detail questions")) != 1 {
		t.Fatalf("attempt detail after entitlement revoke mismatch: %#v", detail)
	}
	// Finishing the single PU subtest finalizes submitted; final submit stays idempotent.
	finalFinish := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, finalFinish["status"], "finish status") != "submitted" || !tryoutApproxValue(t, finalFinish["score"], 100) {
		t.Fatalf("finish after entitlement revoke mismatch: %#v", finalFinish)
	}
	submitted := tryoutDecodeMap(t, env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, submitted["status"], "status") != "submitted" || !tryoutApproxValue(t, submitted["score"], 100) {
		t.Fatalf("submit after entitlement revoke mismatch: %#v", submitted)
	}
	env.mustError(env.start(slug, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")

	// Expired attempt + entitlement revoked: start finalizes expiry and still returns 403; expiry stays committed.
	if _, err := env.pool.Exec(ctx, `
		UPDATE entitlements SET expires_at = NULL, revoked_at = NULL WHERE id = $1`, entitlementID); err != nil {
		t.Fatalf("re-activate entitlement fixture: %v", err)
	}
	expiringID, _ := env.startCreated(slug, env.userCookie)
	env.mustStatus(env.answerStrings(expiringID, q1, []string{"A"}, env.userCookie), http.StatusOK)
	env.expireAttempt(expiringID)
	if _, err := env.pool.Exec(ctx, `
		UPDATE entitlements SET revoked_at = clock_timestamp() WHERE id = $1`, entitlementID); err != nil {
		t.Fatalf("revoke before expired start: %v", err)
	}
	env.mustError(env.start(slug, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")
	state := env.attemptState(expiringID)
	if state.Status != "expired" || state.Score != 100 || state.CorrectCount != 1 || state.SubmittedAt == nil {
		t.Fatalf("expiry was not committed when paid replacement start failed: %+v", state)
	}
	result := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/user/attempts/"+strconv.FormatInt(expiringID, 10)+"/result", nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, result["status"], "status") != "expired" || !tryoutApproxValue(t, result["score"], 100) {
		t.Fatalf("result after expired paid attempt mismatch: %#v", result)
	}
}
