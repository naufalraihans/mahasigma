package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/usecase"
)

func TestPaymentWebhookEntitlementAndAccessPostgres(t *testing.T) {
	env := newPaymentsEnv(t)
	pkgDur, _ := env.createPackage("dur", 20000, 7, "active")
	pkgLife, _ := env.createPackage("life", 30000, 0, "active")
	pkgCancel, _ := env.createPackage("cancel", 5000, 7, "active")
	pkgFail, _ := env.createPackage("fail", 6000, 7, "active")
	pkgArch, _ := env.createPackage("arch", 8000, 5, "archived")
	pkgLifeManual, _ := env.createPackage("lifemanual", 9000, 0, "active")

	order1 := env.createOrder(env.userCookie, pkgDur, http.StatusCreated)
	order1ID := int64(paymentsNum(t, order1["id"], "order1 id"))
	order1Code := order1["order_code"].(string)
	order2 := env.createOrder(env.userCookie, pkgLife, http.StatusCreated)
	order2ID := int64(paymentsNum(t, order2["id"], "order2 id"))
	order2Code := order2["order_code"].(string)

	// Failed explicit 4xx order: later SUCCESS webhook must not transition it.
	env.fake.queueCreate(http.StatusBadRequest, `{"error_messages":["bad"]}`)
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgFail}, env.otherCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	var failedOrderID int64
	if err := env.pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE user_id = $1 AND package_id = $2`, env.otherID, pkgFail).Scan(&failedOrderID); err != nil {
		t.Fatal("lookup failed order")
	}
	failedRow := env.dbOrder(failedOrderID)
	if failedRow.Status != "failed" {
		t.Fatalf("failed order status = %q", failedRow.Status)
	}
	if received := decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(failedRow.OrderCode, 6000, "SUCCESS"))); !received {
		t.Fatal("valid webhook for failed order should be received=true")
	}
	if row := env.dbOrder(failedOrderID); row.Status != "failed" || row.PaidAt != nil {
		t.Fatalf("failed order regressed: %+v", row)
	}
	if count := env.dbCount(`SELECT count(*) FROM entitlements WHERE order_id = $1`, failedOrderID); count != 0 {
		t.Fatal("failed order created entitlement")
	}

	// Canceled order never regresses.
	cancelOrder := env.createOrder(env.otherCookie, pkgCancel, http.StatusCreated)
	cancelOrderID := int64(paymentsNum(t, cancelOrder["id"], "cancel order id"))
	cancelCode := cancelOrder["order_code"].(string)
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET status = 'canceled' WHERE id = $1`, cancelOrderID); err != nil {
		t.Fatal("mark order canceled")
	}
	if received := decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(cancelCode, 5000, "SUCCESS"))); !received {
		t.Fatal("canceled order webhook should be received=true")
	}
	if row := env.dbOrder(cancelOrderID); row.Status != "canceled" || row.PaidAt != nil {
		t.Fatalf("canceled order regressed: %+v", row)
	}

	// Webhook signature/header/body validation BEFORE any DB mutation.
	validRaw := webhookJSON(order1Code, "20000.00", "SUCCESS")
	if received := decodeWebhookResponse(t, env.sendWebhook(validRaw, dokuTestClientID, "wh-req", "2026-12-18T08:00:00Z", "HMACSHA256=bad")); received {
		t.Fatal("invalid signature was received=true")
	}
	if received := decodeWebhookResponse(t, env.sendWebhook(validRaw, "", "wh-req", "2026-12-18T08:00:00Z", dokuWebhookSignature(dokuTestSecret, dokuTestClientID, "wh-req", "2026-12-18T08:00:00Z", validRaw))); received {
		t.Fatal("missing Client-Id was received=true")
	}
	if received := decodeWebhookResponse(t, env.sendWebhook(validRaw, "wrong-client", "wh-req", "2026-12-18T08:00:00Z", dokuWebhookSignature(dokuTestSecret, "wrong-client", "wh-req", "2026-12-18T08:00:00Z", validRaw))); received {
		t.Fatal("wrong Client-Id was received=true")
	}
	for _, field := range []string{"requestID", "timestamp", "signature"} {
		clientID, requestID, timestamp, signature := dokuTestClientID, "wh-req", "2026-12-18T08:00:00Z", dokuWebhookSignature(dokuTestSecret, dokuTestClientID, "wh-req", "2026-12-18T08:00:00Z", validRaw)
		switch field {
		case "requestID":
			requestID = ""
		case "timestamp":
			timestamp = ""
		case "signature":
			signature = ""
		}
		if received := decodeWebhookResponse(t, env.sendWebhook(validRaw, clientID, requestID, timestamp, signature)); received {
			t.Fatalf("missing %s was received=true", field)
		}
	}
	malformed := []byte("{not-json")
	if received := decodeWebhookResponse(t, env.sendValidWebhook(malformed)); received {
		t.Fatal("malformed JSON was received=true")
	}
	missingInvoice := []byte(`{"transaction":{"status":"SUCCESS"}}`)
	if received := decodeWebhookResponse(t, env.sendValidWebhook(missingInvoice)); received {
		t.Fatal("missing invoice_number was received=true")
	}
	oversize := bytes.Repeat([]byte("a"), usecase.MaxWebhookBodySize+1)
	if received := decodeWebhookResponse(t, env.sendValidWebhook(oversize)); received {
		t.Fatal("oversize webhook was received=true")
	}
	unknownCode := "MS-20261218-Z" + strings.ToUpper(env.prefix[len(env.prefix)-5:])
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM payment_webhooks WHERE order_code = $1`, unknownCode)
	})
	if count := env.dbCount(`SELECT count(*) FROM payment_webhooks WHERE order_code IN ($1, $2)`, failedRow.OrderCode, cancelCode); count != 2 {
		t.Fatalf("webhook rows for failed+canceled order valid webhooks = %d, want 2", count)
	}
	if row := env.dbOrder(order1ID); row.Status != "pending" || row.PaidAt != nil {
		t.Fatalf("invalid webhook mutated order1: %+v", row)
	}

	// Unknown order persists log, received true.
	unknownRaw := webhookJSON(unknownCode, "123.00", "SUCCESS")
	if received := decodeWebhookResponse(t, env.sendValidWebhook(unknownRaw)); !received {
		t.Fatal("unknown order webhook was received=false")
	}
	if count := env.dbCount(`SELECT count(*) FROM payment_webhooks WHERE order_code = $1`, unknownCode); count != 1 {
		t.Fatalf("unknown order webhook log count = %d, want 1", count)
	}

	// Amount mismatch / non-numeric / ignored statuses: received true, row logged, no transition.
	validOrder1Rows := 0
	for _, testCase := range []struct {
		name   string
		amount any
		status string
	}{
		{name: "mismatch amount string", amount: "19999.99", status: "SUCCESS"},
		{name: "non numeric amount", amount: "abc", status: "SUCCESS"},
		{name: "failed ignored", amount: 20000, status: "FAILED"},
		{name: "pending ignored", amount: 20000, status: "PENDING"},
		{name: "redirect ignored", amount: 20000, status: "REDIRECT"},
		{name: "timeout ignored", amount: 20000, status: "TIMEOUT"},
		{name: "refunded ignored", amount: 20000, status: "REFUNDED"},
		{name: "unknown status ignored", amount: 20000, status: "SOMETHING_NEW"},
	} {
		t.Run("webhook "+testCase.name, func(t *testing.T) {
			raw := webhookJSON(order1Code, testCase.amount, testCase.status)
			if !decodeWebhookResponse(t, env.sendValidWebhook(raw)) {
				t.Fatal("valid webhook was received=false")
			}
		})
		validOrder1Rows++
		if row := env.dbOrder(order1ID); row.Status != "pending" || row.PaidAt != nil {
			t.Fatalf("after %s order1 = %+v", testCase.name, row)
		}
		if count := env.dbCount(`SELECT count(*) FROM entitlements WHERE order_id = $1`, order1ID); count != 0 {
			t.Fatalf("after %s order1 got entitlement", testCase.name)
		}
	}
	missingAmountRaw := []byte(fmt.Sprintf(`{"order":{"invoice_number":%q},"transaction":{"status":"SUCCESS"}}`, order1Code))
	if !decodeWebhookResponse(t, env.sendValidWebhook(missingAmountRaw)) {
		t.Fatal("missing amount webhook was received=false")
	}
	validOrder1Rows++

	// EXPIRED from pending.
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, "20000.00", "EXPIRED"))) {
		t.Fatal("EXPIRED webhook was received=false")
	}
	validOrder1Rows++
	expiredRow := env.dbOrder(order1ID)
	if expiredRow.Status != "expired" || expiredRow.PaidAt != nil {
		t.Fatalf("EXPIRED webhook order1 = %+v", expiredRow)
	}
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, "20000.00", "EXPIRED"))) {
		t.Fatal("duplicate EXPIRED webhook was received=false")
	}
	validOrder1Rows++

	// SUCCESS from expired reconciles to paid + entitlement, without synchronous Check Status.
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, "20000.00", "SUCCESS"))) {
		t.Fatal("SUCCESS webhook from expired was received=false")
	}
	validOrder1Rows++
	paidRow := env.dbOrder(order1ID)
	if paidRow.Status != "paid" || paidRow.PaidAt == nil {
		t.Fatalf("SUCCESS webhook order1 = %+v", paidRow)
	}
	if env.fake.statusCount() != 0 {
		t.Fatalf("webhook called Check Status synchronously: count=%d", env.fake.statusCount())
	}
	var entID int64
	var entGranted time.Time
	var entExpires *time.Time
	var entRevoked *time.Time
	if err := env.pool.QueryRow(context.Background(), `
		SELECT id, granted_at, expires_at, revoked_at FROM entitlements WHERE order_id = $1`, order1ID).
		Scan(&entID, &entGranted, &entExpires, &entRevoked); err != nil {
		t.Fatalf("lookup order1 entitlement: %v", err)
	}
	if entExpires == nil || entRevoked != nil || entExpires.Sub(entGranted) != 7*24*time.Hour {
		t.Fatalf("order1 entitlement dates granted=%v expires=%v revoked=%v", entGranted, entExpires, entRevoked)
	}
	firstPaidAt := *paidRow.PaidAt

	// Duplicate SUCCESS: extra log row, no duplicate entitlement, paid_at unchanged; no regression.
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, "20000.00", "SUCCESS"))) {
		t.Fatal("duplicate SUCCESS webhook was received=false")
	}
	validOrder1Rows++
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, 20000, "EXPIRED"))) {
		t.Fatal("EXPIRED after paid was received=false")
	}
	validOrder1Rows++
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order1Code, 20000, "REFUNDED"))) {
		t.Fatal("REFUNDED after paid was received=false")
	}
	validOrder1Rows++
	afterDup := env.dbOrder(order1ID)
	if afterDup.Status != "paid" || afterDup.PaidAt == nil || !afterDup.PaidAt.Equal(firstPaidAt) {
		t.Fatalf("duplicate webhook changed paid order: before=%v after=%+v", firstPaidAt, afterDup)
	}
	if count := env.dbCount(`SELECT count(*) FROM entitlements WHERE order_id = $1`, order1ID); count != 1 {
		t.Fatalf("order1 entitlement count = %d, want 1", count)
	}
	if count := env.dbCount(`SELECT count(*) FROM payment_webhooks WHERE order_code = $1`, order1Code); count != validOrder1Rows {
		t.Fatalf("order1 webhook log count = %d, want %d", count, validOrder1Rows)
	}

	// Lifetime entitlement.
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order2Code, 30000, "SUCCESS"))) {
		t.Fatal("order2 SUCCESS webhook was received=false")
	}
	order2Row := env.dbOrder(order2ID)
	if order2Row.Status != "paid" || order2Row.PaidAt == nil {
		t.Fatalf("order2 not paid: %+v", order2Row)
	}
	var lifeExpires *time.Time
	if err := env.pool.QueryRow(context.Background(), `SELECT expires_at FROM entitlements WHERE order_id = $1`, order2ID).Scan(&lifeExpires); err != nil {
		t.Fatal("lookup lifetime entitlement")
	}
	if lifeExpires != nil {
		t.Fatalf("lifetime entitlement expires_at = %v, want null", lifeExpires)
	}
	if !decodeWebhookResponse(t, env.sendValidWebhook(webhookJSON(order2Code, 30000, "EXPIRED"))) {
		t.Fatal("EXPIRED after paid order2 was received=false")
	}
	if row := env.dbOrder(order2ID); row.Status != "paid" {
		t.Fatalf("EXPIRED regressed order2: %+v", row)
	}

	// Raw body persisted as JSONB and admin detail exposes webhooks sorted without raw_body.
	var rawMatches bool
	if err := env.pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM payment_webhooks
			WHERE order_code = $1 AND raw_body = $2::jsonb
		)`, order1Code, missingAmountRaw).Scan(&rawMatches); err != nil {
		t.Fatal("compare raw_body jsonb")
	}
	if !rawMatches {
		t.Fatal("raw_body was not persisted exactly as JSON")
	}
	var unknownStatus *string
	if err := env.pool.QueryRow(context.Background(), `SELECT transaction_status FROM payment_webhooks WHERE order_code = $1`, unknownCode).Scan(&unknownStatus); err != nil || unknownStatus == nil || *unknownStatus != "SUCCESS" {
		t.Fatalf("unknown webhook transaction_status = %v err=%v", unknownStatus, err)
	}
	adminDetailResp := env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/admin/orders/%d", order1ID), nil, env.adminCookie), http.StatusOK)
	if strings.Contains(adminDetailResp.Body.String(), "raw_body") {
		t.Fatal("admin order detail leaked raw_body")
	}
	adminDetail := env.decode(adminDetailResp)
	webhooks := paymentsSlice(t, adminDetail["webhooks"], "admin webhooks")
	if len(webhooks) != validOrder1Rows {
		t.Fatalf("admin detail webhook count = %d, want %d", len(webhooks), validOrder1Rows)
	}
	lastWebhookID := int64(0)
	for index, raw := range webhooks {
		item := paymentsMap(t, raw, "webhook item")
		id := int64(paymentsNum(t, item["id"], "webhook id"))
		if id <= lastWebhookID {
			t.Fatalf("webhooks not ascending at %d", index)
		}
		lastWebhookID = id
		if item["provider"] != "doku" || item["order_code"] != order1Code {
			t.Fatalf("unexpected webhook item: %#v", item)
		}
		assertTimeGMT7(t, item["processed_at"], "processed_at")
	}
	entMap := paymentsMap(t, adminDetail["entitlement"], "admin detail entitlement")
	if int64(paymentsNum(t, entMap["id"], "entitlement id")) != entID || int64(paymentsNum(t, entMap["order_id"], "entitlement order_id")) != order1ID {
		t.Fatalf("admin detail entitlement mismatch: %#v", entMap)
	}

	// Admin entitlements list/filter/validation.
	allEnt := env.decode(env.mustStatus(env.do(http.MethodGet, "/v1/admin/entitlements?per_page=100", nil, env.adminCookie), http.StatusOK))
	allData := paymentsSlice(t, allEnt["data"], "entitlements")
	if len(allData) < 2 {
		t.Fatalf("entitlements list len=%d, want >=2", len(allData))
	}
	// This test env may have only order1/order2 entitlements so far.
	if len(allData) != 2 {
		t.Fatalf("unexpected initial entitlement count %d", len(allData))
	}
	firstEnt := paymentsMap(t, allData[0], "first entitlement")
	secondEnt := paymentsMap(t, allData[1], "second entitlement")
	if int64(paymentsNum(t, firstEnt["order_id"], "first order_id")) != order2ID || int64(paymentsNum(t, secondEnt["order_id"], "second order_id")) != order1ID {
		t.Fatalf("entitlements not ordered granted_at DESC, id DESC: %#v", allData)
	}
	for _, path := range []string{
		"/v1/admin/entitlements?user_id=0", "/v1/admin/entitlements?package_id=-1",
		"/v1/admin/entitlements?active_only=maybe", "/v1/admin/entitlements?page=0", "/v1/admin/entitlements?per_page=101",
	} {
		env.mustError(env.do(http.MethodGet, path, nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}

	// Grant validation/errors.
	for _, body := range []any{
		map[string]any{"user_id": env.otherID, "package_id": pkgArch, "extra": 1},
		map[string]any{"user_id": env.otherID},
		map[string]any{"package_id": pkgArch},
		map[string]any{"user_id": 0, "package_id": pkgArch},
		map[string]any{"user_id": env.otherID, "package_id": -1},
		map[string]any{"user_id": "x", "package_id": pkgArch},
	} {
		env.mustError(env.do(http.MethodPost, "/v1/admin/entitlements", body, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	env.mustError(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": 999999999, "package_id": pkgArch}, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": 999999999}, env.adminCookie), http.StatusNotFound, "NOT_FOUND")

	// Manual grants: archived package allowed, lifetime nullable, duplicate active 409.
	grantArchResp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgArch}, env.adminCookie), http.StatusCreated)
	grantArch := env.decode(grantArchResp)
	archEntID := int64(paymentsNum(t, grantArch["id"], "arch entitlement id"))
	if grantArch["order_id"] != nil || grantArch["revoked_at"] != nil || int64(paymentsNum(t, grantArch["user_id"], "user_id")) != env.otherID {
		t.Fatalf("unexpected manual grant: %#v", grantArch)
	}
	archGranted := assertTimeGMT7(t, grantArch["granted_at"], "arch granted_at")
	archExpires := assertTimeGMT7(t, grantArch["expires_at"], "arch expires_at")
	if !archExpires.Equal(archGranted.Add(5 * 24 * time.Hour)) {
		t.Fatalf("arch expires_at = %v, want granted_at+5d", archExpires)
	}
	grantLifeResp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgLifeManual}, env.adminCookie), http.StatusCreated)
	grantLife := env.decode(grantLifeResp)
	if grantLife["expires_at"] != nil {
		t.Fatalf("lifetime manual grant expires_at = %#v, want null", grantLife["expires_at"])
	}
	env.mustError(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgArch}, env.adminCookie), http.StatusConflict, "CONFLICT")

	// Revoke is idempotent and preserves first revoked_at; active_only filters it out.
	env.mustStatus(env.do(http.MethodDelete, fmt.Sprintf("/v1/admin/entitlements/%d", archEntID), nil, env.adminCookie), http.StatusNoContent)
	var revokedAt1 time.Time
	if err := env.pool.QueryRow(context.Background(), `SELECT revoked_at FROM entitlements WHERE id = $1`, archEntID).Scan(&revokedAt1); err != nil {
		t.Fatal("read revoked_at")
	}
	env.mustStatus(env.do(http.MethodDelete, fmt.Sprintf("/v1/admin/entitlements/%d", archEntID), nil, env.adminCookie), http.StatusNoContent)
	var revokedAt2 time.Time
	if err := env.pool.QueryRow(context.Background(), `SELECT revoked_at FROM entitlements WHERE id = $1`, archEntID).Scan(&revokedAt2); err != nil {
		t.Fatal("read revoked_at second")
	}
	if !revokedAt1.Equal(revokedAt2) {
		t.Fatalf("revoke was not idempotent: %v then %v", revokedAt1, revokedAt2)
	}
	env.mustError(env.do(http.MethodDelete, "/v1/admin/entitlements/999999999", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodDelete, "/v1/admin/entitlements/0", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	activeFiltered := env.decode(env.mustStatus(env.do(http.MethodGet,
		fmt.Sprintf("/v1/admin/entitlements?user_id=%d&package_id=%d&active_only=true", env.otherID, pkgArch), nil, env.adminCookie), http.StatusOK))
	if len(paymentsSlice(t, activeFiltered["data"], "active filtered")) != 0 {
		t.Fatalf("active_only included revoked entitlement: %#v", activeFiltered)
	}
	allFiltered := env.decode(env.mustStatus(env.do(http.MethodGet,
		fmt.Sprintf("/v1/admin/entitlements?user_id=%d&package_id=%d", env.otherID, pkgArch), nil, env.adminCookie), http.StatusOK))
	allFilteredData := paymentsSlice(t, allFiltered["data"], "all filtered")
	if len(allFilteredData) != 1 || paymentsMap(t, allFilteredData[0], "revoked ent")["revoked_at"] == nil {
		t.Fatalf("unfiltered list missing revoked entitlement: %#v", allFiltered)
	}
	// Re-grant after revoke works; expired entitlement excluded from active_only and can be re-granted.
	regrantResp := env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgArch}, env.adminCookie), http.StatusCreated)
	regrantID := int64(paymentsNum(t, env.decode(regrantResp)["id"], "regrant id"))
	if _, err := env.pool.Exec(context.Background(), `UPDATE entitlements SET expires_at = now() - interval '1 minute' WHERE id = $1`, regrantID); err != nil {
		t.Fatal("expire regrant entitlement")
	}
	activeAfterExpire := env.decode(env.mustStatus(env.do(http.MethodGet,
		fmt.Sprintf("/v1/admin/entitlements?user_id=%d&package_id=%d&active_only=true", env.otherID, pkgArch), nil, env.adminCookie), http.StatusOK))
	if len(paymentsSlice(t, activeAfterExpire["data"], "active after expire")) != 0 {
		t.Fatal("active_only included expired entitlement")
	}
	env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgArch}, env.adminCookie), http.StatusCreated)

	// Paid tryout access follows active entitlements; revoke does not stop active attempt.
	tryoutID := createTryoutFixture(t, env.router, env.adminCookie, env.prefix+"-paid", false)
	setSubtestsFixture(t, env.router, env.adminCookie, tryoutID, map[string]any{"name": "PU", "duration_minutes": 1})
	_ = createQuestionFixture(t, env.router, env.adminCookie, tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-paid-q",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	env.mustStatus(env.do(http.MethodPatch, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), map[string]any{"status": "published"}, env.adminCookie), http.StatusOK)
	if _, err := env.pool.Exec(context.Background(), `INSERT INTO package_tryouts (package_id, tryout_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, pkgDur, tryoutID); err != nil {
		t.Fatal("link tryout to package")
	}
	start := env.mustStatus(env.do(http.MethodPost, "/v1/user/tryouts/"+env.prefix+"-paid/attempts", nil, env.userCookie), http.StatusCreated)
	attemptID := int64(paymentsNum(t, env.decode(start)["id"], "attempt id"))
	// Revoke order1 entitlement via admin endpoint.
	env.mustStatus(env.do(http.MethodDelete, fmt.Sprintf("/v1/admin/entitlements/%d", entID), nil, env.adminCookie), http.StatusNoContent)
	resumed := env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK)
	if env.decode(resumed)["status"] != "in_progress" {
		t.Fatalf("active attempt after revoke status mismatch: %s", resumed.Body.String())
	}
	env.mustStatus(env.do(http.MethodPost, "/v1/user/attempts/"+fmt.Sprintf("%d", attemptID)+"/subtests/finish", nil, env.userCookie), http.StatusOK)
	env.mustStatus(env.do(http.MethodPost, "/v1/user/attempts/"+fmt.Sprintf("%d", attemptID)+"/submit", nil, env.userCookie), http.StatusOK)
	env.mustError(env.do(http.MethodPost, "/v1/user/tryouts/"+env.prefix+"-paid/attempts", nil, env.userCookie), http.StatusForbidden, "PAKET_DIPERLUKAN")
	// Manual grant opens access for another user.
	env.mustStatus(env.do(http.MethodPost, "/v1/admin/entitlements", map[string]any{"user_id": env.otherID, "package_id": pkgDur}, env.adminCookie), http.StatusCreated)
	env.mustStatus(env.do(http.MethodPost, "/v1/user/tryouts/"+env.prefix+"-paid/attempts", nil, env.otherCookie), http.StatusCreated)
}
