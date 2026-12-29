package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/platform/payment"
)

func TestOrderCreateAndAdminOrdersPostgres(t *testing.T) {
	env := newPaymentsEnv(t)
	pkgActive, pkgActiveSlug := env.createPackage("active", 25000, 30, "active")
	pkgZero, _ := env.createPackage("zero", 0, 30, "active")
	pkgDraft, _ := env.createPackage("draft", 20000, 30, "draft")
	pkgArchived, _ := env.createPackage("archived", 20000, 30, "archived")
	pkgRetry, _ := env.createPackage("retry", 15000, 0, "active")
	pkgReplay, _ := env.createPackage("replay", 16000, 10, "active")
	pkgMissing, _ := env.createPackage("missing", 17000, 10, "active")
	pkgLegacy, _ := env.createPackage("legacy", 5000, 10, "active")
	pkgExpire, _ := env.createPackage("expire", 6000, 10, "active")
	pkgEntitled, _ := env.createPackage("entitled", 7000, 10, "active")
	pkgRevoked, _ := env.createPackage("revoked", 8000, 10, "active")
	pkgAdmin, _ := env.createPackage("admin", 9000, 10, "active")

	// Auth guards.
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgActive}, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgActive}, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodGet, "/v1/user/orders", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodGet, "/v1/user/orders", nil, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodGet, "/v1/admin/orders", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodGet, "/v1/admin/orders", nil, env.userCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodGet, "/v1/admin/orders", nil, env.unverifiedAdminCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustStatus(env.do(http.MethodGet, "/v1/admin/orders", nil, env.adminCookie), http.StatusOK)

	// Strict body validation.
	for _, body := range []any{
		map[string]any{"package_id": pkgActive, "extra": 1},
		map[string]any{},
		map[string]any{"package_id": nil},
		map[string]any{"package_id": "1"},
		map[string]any{"package_id": float64(1.5)},
		map[string]any{"package_id": 0},
		map[string]any{"package_id": -3},
	} {
		env.mustError(env.do(http.MethodPost, "/v1/user/orders", body, env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", "{not json", env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": 999999999}, env.userCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgDraft}, env.userCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgArchived}, env.userCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgZero}, env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if count := env.dbCount(`SELECT count(*) FROM orders WHERE user_id = $1`, env.userID); count != 0 {
		t.Fatalf("invalid create attempts created %d orders", count)
	}

	// Successful create persists request data before calling DOKU.
	created := env.createOrder(env.userCookie, pkgActive, http.StatusCreated)
	orderCode := created["order_code"].(string)
	if !regexp.MustCompile(orderCodeRE).MatchString(orderCode) {
		t.Fatalf("order_code %q does not match %s", orderCode, orderCodeRE)
	}
	orderID := int64(paymentsNum(t, created["id"], "id"))
	if created["status"] != "pending" || int(paymentsNum(t, created["amount"], "amount")) != 25000 {
		t.Fatalf("unexpected created order: %#v", created)
	}
	if created["payment_token"] != "tok-"+orderCode || created["payment_url"] != "https://pay.example/"+orderCode {
		t.Fatalf("unexpected payment fields: %#v", created)
	}
	if created["paid_at"] != nil {
		t.Fatalf("new order paid_at = %#v, want null", created["paid_at"])
	}
	assertTimeGMT7(t, created["created_at"], "created_at")
	expiresAt := assertTimeGMT7(t, created["payment_expires_at"], "payment_expires_at")
	wantExpiry := time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("GMT+7", 7*3600))
	if !expiresAt.Equal(wantExpiry) {
		t.Fatalf("payment_expires_at = %v, want %v", expiresAt, wantExpiry)
	}
	pkgRef := paymentsMap(t, created["package"], "package")
	if int64(paymentsNum(t, pkgRef["id"], "package.id")) != pkgActive || pkgRef["slug"] != pkgActiveSlug || pkgRef["name"] != "Payments active" {
		t.Fatalf("unexpected package ref: %#v", pkgRef)
	}
	if env.fake.createCount() != 1 {
		t.Fatalf("DOKU create calls = %d, want 1", env.fake.createCount())
	}
	firstCall := env.fake.lastCreate()
	if string(firstCall.Body) == "" {
		t.Fatal("fake DOKU received empty create body")
	}
	if firstCall.Path != "/checkout/v1/payment" || firstCall.Method != http.MethodPost {
		t.Fatalf("unexpected DOKU request %s %s", firstCall.Method, firstCall.Path)
	}
	var bodyMap map[string]any
	if err := json.Unmarshal(firstCall.Body, &bodyMap); err != nil {
		t.Fatal("DOKU body is not JSON")
	}
	if len(bodyMap) != 3 {
		t.Fatalf("DOKU body top-level keys = %#v, want order/payment/customer only", bodyMap)
	}
	orderPart := paymentsMap(t, bodyMap["order"], "order")
	if len(orderPart) != 3 || orderPart["invoice_number"] != orderCode || int(paymentsNum(t, orderPart["amount"], "order.amount")) != 25000 ||
		orderPart["callback_url"] != env.cfg.PublicBaseURL+"/transaksi" {
		t.Fatalf("unexpected DOKU order payload: %#v", orderPart)
	}
	paymentPart := paymentsMap(t, bodyMap["payment"], "payment")
	if len(paymentPart) != 1 || int(paymentsNum(t, paymentPart["payment_due_date"], "payment_due_date")) != 24*60 {
		t.Fatalf("unexpected DOKU payment payload: %#v", paymentPart)
	}
	customerPart := paymentsMap(t, bodyMap["customer"], "customer")
	if len(customerPart) != 1 || customerPart["email"] != env.prefix+"-user@example.test" {
		t.Fatalf("unexpected DOKU customer payload: %#v", customerPart)
	}
	if strings.Contains(string(firstCall.Body), "payment_method_types") {
		t.Fatal("DOKU body must omit payment_method_types")
	}
	row := env.dbOrder(orderID)
	if row.Status != "pending" || row.PaymentRequestID == nil || *row.PaymentRequestID != firstCall.RequestID ||
		row.PaymentRequestBody == nil || *row.PaymentRequestBody != string(firstCall.Body) {
		t.Fatalf("stored DOKU request data mismatch: %+v", row)
	}

	// Reuse pending ready order returns 200 with same token/url and no new DOKU call.
	reused := env.createOrder(env.userCookie, pkgActive, http.StatusOK)
	if int64(paymentsNum(t, reused["id"], "reused.id")) != orderID || reused["order_code"] != orderCode ||
		reused["payment_token"] != created["payment_token"] || reused["payment_url"] != created["payment_url"] {
		t.Fatalf("reused order mismatch: %#v", reused)
	}
	if env.fake.createCount() != 1 {
		t.Fatalf("reuse made extra DOKU call: count=%d", env.fake.createCount())
	}

	// User list/detail ownership and response shapes.
	list := env.mustStatus(env.do(http.MethodGet, "/v1/user/orders", nil, env.userCookie), http.StatusOK)
	if strings.Contains(list.Body.String(), "payment_token") || strings.Contains(list.Body.String(), "payment_url") {
		t.Fatalf("user order list leaked payment fields: %s", list.Body.String())
	}
	listBody := env.decode(list)
	data := paymentsSlice(t, listBody["data"], "data")
	if len(data) != 1 || int64(paymentsNum(t, paymentsMap(t, data[0], "item")["id"], "id")) != orderID {
		t.Fatalf("unexpected user order list: %#v", listBody)
	}
	meta := paymentsMap(t, listBody["meta"], "meta")
	if int(paymentsNum(t, meta["total"], "total")) != 1 || int(paymentsNum(t, meta["page"], "page")) != 1 || int(paymentsNum(t, meta["per_page"], "per_page")) != 20 {
		t.Fatalf("unexpected user order meta: %#v", meta)
	}
	for _, path := range []string{"/v1/user/orders?page=0", "/v1/user/orders?per_page=101", "/v1/user/orders?page=abc"} {
		env.mustError(env.do(http.MethodGet, path, nil, env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	detail := env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/user/orders/%d", orderID), nil, env.userCookie), http.StatusOK)
	detailBody := env.decode(detail)
	if detailBody["payment_token"] != created["payment_token"] || detailBody["payment_url"] != created["payment_url"] || detailBody["entitlement"] != nil {
		t.Fatalf("unexpected user order detail: %#v", detailBody)
	}
	env.mustError(env.do(http.MethodGet, fmt.Sprintf("/v1/user/orders/%d", orderID), nil, env.otherCookie), http.StatusNotFound, "NOT_FOUND")
	otherList := env.decode(env.mustStatus(env.do(http.MethodGet, "/v1/user/orders", nil, env.otherCookie), http.StatusOK))
	if len(paymentsSlice(t, otherList["data"], "other data")) != 0 {
		t.Fatal("other user saw user's order")
	}

	// Admin as user is allowed on user routes.
	adminOrder := env.createOrder(env.adminCookie, pkgAdmin, http.StatusCreated)
	adminOrderID := int64(paymentsNum(t, adminOrder["id"], "admin order id"))
	if adminOrderID == 0 {
		t.Fatal("admin order not created")
	}

	// Admin list summary, filters, search escaping, pagination validation.
	adminList := env.mustStatus(env.do(http.MethodGet, "/v1/admin/orders?per_page=100", nil, env.adminCookie), http.StatusOK)
	adminRaw := adminList.Body.String()
	if strings.Contains(adminRaw, "payment_token") || strings.Contains(adminRaw, "payment_url") {
		t.Fatalf("admin order list leaked payment fields")
	}
	adminBody := env.decode(adminList)
	adminData := paymentsSlice(t, adminBody["data"], "admin data")
	if len(adminData) < 2 {
		t.Fatalf("admin order list length = %d, want >=2", len(adminData))
	}
	if int64(paymentsNum(t, paymentsMap(t, adminData[0], "first admin item")["id"], "id")) != adminOrderID {
		t.Fatalf("admin order list not newest first: %#v", adminData[0])
	}
	filtered := env.decode(env.mustStatus(env.do(http.MethodGet,
		fmt.Sprintf("/v1/admin/orders?user_id=%d&package_id=%d&status=pending", env.userID, pkgActive), nil, env.adminCookie), http.StatusOK))
	filteredData := paymentsSlice(t, filtered["data"], "filtered data")
	if len(filteredData) != 1 || int64(paymentsNum(t, paymentsMap(t, filteredData[0], "filtered item")["id"], "id")) != orderID {
		t.Fatalf("admin order filters mismatch: %#v", filtered)
	}
	lowerQuery := strings.ToLower(orderCode[3:12])
	search := env.decode(env.mustStatus(env.do(http.MethodGet, "/v1/admin/orders?q="+url.QueryEscape("  "+lowerQuery+"  "), nil, env.adminCookie), http.StatusOK))
	searchData := paymentsSlice(t, search["data"], "search data")
	found := false
	for _, raw := range searchData {
		if int64(paymentsNum(t, paymentsMap(t, raw, "search item")["id"], "id")) == orderID {
			found = true
		}
	}
	if !found {
		t.Fatalf("case-insensitive trimmed q search did not find order: %#v", search)
	}
	for _, wildcard := range []string{"%", "_"} {
		result := env.decode(env.mustStatus(env.do(http.MethodGet, "/v1/admin/orders?q="+url.QueryEscape(wildcard), nil, env.adminCookie), http.StatusOK))
		if len(paymentsSlice(t, result["data"], "wildcard data")) != 0 {
			t.Fatalf("q=%q acted as a wildcard", wildcard)
		}
	}
	for _, path := range []string{
		"/v1/admin/orders?status=bogus", "/v1/admin/orders?user_id=0", "/v1/admin/orders?package_id=-1",
		"/v1/admin/orders?user_id=abc", "/v1/admin/orders?page=0", "/v1/admin/orders?per_page=101",
	} {
		env.mustError(env.do(http.MethodGet, path, nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	adminDetail := env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/admin/orders/%d", orderID), nil, env.adminCookie), http.StatusOK)
	adminDetailBody := env.decode(adminDetail)
	if adminDetailBody["payment_token"] != created["payment_token"] || adminDetailBody["payment_url"] != created["payment_url"] ||
		adminDetailBody["entitlement"] != nil || len(paymentsSlice(t, adminDetailBody["webhooks"], "webhooks")) != 0 {
		t.Fatalf("unexpected admin order detail: %#v", adminDetailBody)
	}
	if strings.Contains(adminDetail.Body.String(), "raw_body") || !strings.Contains(adminDetail.Body.String(), `"webhooks":[]`) {
		t.Fatalf("admin order detail webhooks shape mismatch: %s", adminDetail.Body.String())
	}
	env.mustError(env.do(http.MethodGet, "/v1/admin/orders/999999999", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")

	// Ambiguous 500 -> pending with stored request; retry uses identical Request-Id/body and returns 200.
	env.fake.reset()
	env.fake.queueCreate(http.StatusInternalServerError, `{"error":"temporary"}`)
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgRetry}, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	var retryOrderID int64
	if err := env.pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE user_id = $1 AND package_id = $2`, env.userID, pkgRetry).Scan(&retryOrderID); err != nil {
		t.Fatal("lookup retry order")
	}
	retryRow := env.dbOrder(retryOrderID)
	if retryRow.Status != "pending" || retryRow.PaymentURL != nil || retryRow.PaymentRequestID == nil || retryRow.PaymentRequestBody == nil {
		t.Fatalf("ambiguous failure order state = %+v", retryRow)
	}
	firstRetryCall := env.fake.lastCreate()
	retried := env.createOrder(env.userCookie, pkgRetry, http.StatusOK)
	if int64(paymentsNum(t, retried["id"], "retried id")) != retryOrderID || retried["order_code"] != retryRow.OrderCode ||
		retried["payment_url"] != "https://pay.example/"+retryRow.OrderCode {
		t.Fatalf("retry response mismatch: %#v", retried)
	}
	secondRetryCall := env.fake.lastCreate()
	if env.fake.createCount() != 2 || firstRetryCall.RequestID != secondRetryCall.RequestID ||
		!bytes.Equal(firstRetryCall.Body, secondRetryCall.Body) {
		t.Fatalf("retry did not reuse exact request: first=%+v second=%+v", firstRetryCall, secondRetryCall)
	}

	// 409 replay with token/url succeeds without regenerating request; fallback expiry uses created_at + hours.
	env.fake.reset()
	env.fake.queueCreate(http.StatusInternalServerError, `{"error":"temporary"}`)
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgReplay}, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	var replayOrderID int64
	if err := env.pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE user_id = $1 AND package_id = $2`, env.userID, pkgReplay).Scan(&replayOrderID); err != nil {
		t.Fatal("lookup replay order")
	}
	replayFirst := env.fake.lastCreate()
	env.fake.queueCreate(http.StatusConflict, `{"response":{"payment":{"token_id":"tok-replay","url":"https://pay.example/replay"}}}`)
	replayed := env.createOrder(env.userCookie, pkgReplay, http.StatusOK)
	replaySecond := env.fake.lastCreate()
	if replayed["payment_token"] != "tok-replay" || replayed["payment_url"] != "https://pay.example/replay" ||
		replayFirst.RequestID != replaySecond.RequestID || !bytes.Equal(replayFirst.Body, replaySecond.Body) {
		t.Fatalf("409 replay mismatch: response=%#v", replayed)
	}
	replayRow := env.dbOrder(replayOrderID)
	if replayRow.Status != "pending" || replayRow.PaymentToken == nil || *replayRow.PaymentToken != "tok-replay" ||
		replayRow.PaymentURL == nil || *replayRow.PaymentURL != "https://pay.example/replay" {
		t.Fatalf("409 replay DB state mismatch: %+v", replayRow)
	}
	replayCreated := assertTimeGMT7(t, replayed["created_at"], "replay created_at")
	replayExpiry := assertTimeGMT7(t, replayed["payment_expires_at"], "replay payment_expires_at")
	if !replayExpiry.Equal(replayCreated.Add(24 * time.Hour)) {
		t.Fatalf("fallback payment_expires_at = %v, want created_at+24h %v", replayExpiry, replayCreated.Add(24*time.Hour))
	}

	// 200 missing token -> pending; next explicit 400 marks failed; next create makes a new order.
	env.fake.reset()
	env.fake.queueCreate(http.StatusOK, `{"response":{"payment":{"token_id":"only-token"}}}`)
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgMissing}, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	var missingOrderID int64
	if err := env.pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE user_id = $1 AND package_id = $2`, env.userID, pkgMissing).Scan(&missingOrderID); err != nil {
		t.Fatal("lookup missing order")
	}
	missingRow := env.dbOrder(missingOrderID)
	if missingRow.Status != "pending" || missingRow.PaymentURL != nil || missingRow.PaymentRequestID == nil {
		t.Fatalf("missing-token order state = %+v", missingRow)
	}
	call1 := env.fake.lastCreate()
	env.fake.queueCreate(http.StatusBadRequest, `{"error_messages":["bad request"]}`)
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgMissing}, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	call2 := env.fake.lastCreate()
	if call1.RequestID != call2.RequestID || !bytes.Equal(call1.Body, call2.Body) {
		t.Fatal("explicit rejection retry did not reuse stored request")
	}
	if failedRow := env.dbOrder(missingOrderID); failedRow.Status != "failed" {
		t.Fatalf("explicit 400 order status = %q, want failed", failedRow.Status)
	}
	newAfterFail := env.createOrder(env.userCookie, pkgMissing, http.StatusCreated)
	call3 := env.fake.lastCreate()
	if newAfterFail["order_code"] == missingRow.OrderCode || call3.RequestID == call2.RequestID {
		t.Fatal("new order after failure reused failed order request")
	}
	if env.fake.createCount() != 3 {
		t.Fatalf("missing-token scenario create calls = %d, want 3", env.fake.createCount())
	}

	// Legacy pending row without stored request data -> marked failed, new order created.
	legacyCode := "MS-20261218-OLD" + strings.ToUpper(env.prefix[len(env.prefix)-3:])
	var legacyID int64
	if err := env.pool.QueryRow(context.Background(), `
		INSERT INTO orders (order_code, user_id, package_id, amount, status, payment_expires_at)
		VALUES ($1, $2, $3, 5000, 'pending', now() + interval '1 hour') RETURNING id`,
		legacyCode, env.userID, pkgLegacy).Scan(&legacyID); err != nil {
		t.Fatalf("insert legacy pending order: %v", err)
	}
	env.fake.queueCreate(http.StatusOK, `{"response":{"payment":{"token_id":"tok-new","url":"https://pay.example/new"}}}`)
	legacyReplaced := env.createOrder(env.userCookie, pkgLegacy, http.StatusCreated)
	if legacyReplaced["order_code"] == legacyCode {
		t.Fatal("legacy pending order was reused without stored request data")
	}
	if oldRow := env.dbOrder(legacyID); oldRow.Status != "failed" {
		t.Fatalf("legacy pending order status = %q, want failed", oldRow.Status)
	}

	// Lazy expiry on list/detail/create.
	expireCode := "MS-20261218-EXP" + strings.ToUpper(env.prefix[len(env.prefix)-3:])
	var expireID int64
	if err := env.pool.QueryRow(context.Background(), `
		INSERT INTO orders (order_code, user_id, package_id, amount, status, payment_expires_at)
		VALUES ($1, $2, $3, 6000, 'pending', now() - interval '1 minute') RETURNING id`,
		expireCode, env.userID, pkgExpire).Scan(&expireID); err != nil {
		t.Fatalf("insert expired pending order: %v", err)
	}
	env.mustStatus(env.do(http.MethodGet, "/v1/user/orders?per_page=100", nil, env.userCookie), http.StatusOK)
	if expiredRow := env.dbOrder(expireID); expiredRow.Status != "expired" {
		t.Fatalf("lazy-expired list order status = %q, want expired", expiredRow.Status)
	}
	expiredDetail := env.decode(env.mustStatus(env.do(http.MethodGet, fmt.Sprintf("/v1/user/orders/%d", expireID), nil, env.userCookie), http.StatusOK))
	if expiredDetail["status"] != "expired" {
		t.Fatalf("lazy-expired detail status = %#v", expiredDetail["status"])
	}
	newExpireOrder := env.createOrder(env.userCookie, pkgExpire, http.StatusCreated)
	if newExpireOrder["order_code"] == expireCode {
		t.Fatal("create after expiry reused expired order")
	}

	// Active entitlement blocks create; revoked entitlement does not.
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO entitlements (user_id, package_id, order_id, granted_at, expires_at)
		VALUES ($1, $2, NULL, now(), now() + interval '7 days')`, env.userID, pkgEntitled); err != nil {
		t.Fatal("insert active entitlement")
	}
	beforeConflictCalls := env.fake.createCount()
	env.mustError(env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkgEntitled}, env.userCookie), http.StatusConflict, "SUDAH_PUNYA_PAKET")
	if env.fake.createCount() != beforeConflictCalls {
		t.Fatal("SUDAH_PUNYA_PAKET still called DOKU")
	}
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO entitlements (user_id, package_id, order_id, granted_at, expires_at, revoked_at)
		VALUES ($1, $2, NULL, now(), now() + interval '7 days', now())`, env.userID, pkgRevoked); err != nil {
		t.Fatal("insert revoked entitlement")
	}
	env.fake.queueCreate(http.StatusOK, `{"response":{"payment":{"token_id":"tok-revoked","url":"https://pay.example/revoked"}}}`)
	env.createOrder(env.userCookie, pkgRevoked, http.StatusCreated)
}

func TestOrderSyncAndExpiredRecoveryPostgres(t *testing.T) {
	env := newPaymentsEnv(t)
	pkgA, _ := env.createPackage("sync-a", 22000, 30, "active")
	pkgB, _ := env.createPackage("sync-b", 23000, 30, "active")
	pkgC, _ := env.createPackage("sync-c", 24000, 30, "active")
	pkgD, _ := env.createPackage("sync-d", 25000, 30, "active")
	pkgE, _ := env.createPackage("sync-e", 26000, 30, "active")
	pkgF, _ := env.createPackage("sync-f", 27000, 30, "active")

	orderA := env.createOrder(env.userCookie, pkgA, http.StatusCreated)
	orderAID := int64(paymentsNum(t, orderA["id"], "A id"))
	orderB := env.createOrder(env.userCookie, pkgB, http.StatusCreated)
	orderBID := int64(paymentsNum(t, orderB["id"], "B id"))
	orderC := env.createOrder(env.userCookie, pkgC, http.StatusCreated)
	orderCID := int64(paymentsNum(t, orderC["id"], "C id"))
	orderD := env.createOrder(env.userCookie, pkgD, http.StatusCreated)
	orderDID := int64(paymentsNum(t, orderD["id"], "D id"))
	orderE := env.createOrder(env.userCookie, pkgE, http.StatusCreated)
	orderEID := int64(paymentsNum(t, orderE["id"], "E id"))
	orderF := env.createOrder(env.userCookie, pkgF, http.StatusCreated)
	orderFID := int64(paymentsNum(t, orderF["id"], "F id"))
	_ = orderA
	_ = orderB
	_ = orderC
	_ = orderD
	_ = orderE
	_ = orderF
	env.fake.reset()

	// Ownership/auth guards.
	env.mustError(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.otherCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.do(http.MethodPost, "/v1/user/orders/999999999/sync", nil, env.userCookie), http.StatusNotFound, "NOT_FOUND")

	// Pending check + DB-timestamp 60s throttle.
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":"22000.00"},"transaction":{"status":"PENDING"}}`)
	syncA1 := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.userCookie), http.StatusOK))
	if syncA1["status"] != "pending" || syncA1["entitlement"] != nil {
		t.Fatalf("sync A pending mismatch: %#v", syncA1)
	}
	if env.fake.statusCount() != 1 {
		t.Fatalf("status calls after sync A = %d, want 1", env.fake.statusCount())
	}
	statusCall := env.fake.lastStatus()
	if statusCall.Path != "/orders/v1/status/"+orderA["order_code"].(string) || statusCall.Method != http.MethodGet {
		t.Fatalf("unexpected status request: %+v", statusCall)
	}
	rowA := env.dbOrder(orderAID)
	if rowA.LastStatusCheckedAt == nil {
		t.Fatal("sync success did not persist last_status_checked_at")
	}
	env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.userCookie), http.StatusOK)
	if env.fake.statusCount() != 1 {
		t.Fatalf("immediate sync was not throttled: count=%d", env.fake.statusCount())
	}
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET last_status_checked_at = now() - interval '59 seconds' WHERE id = $1`, orderAID); err != nil {
		t.Fatal("set 59s check timestamp")
	}
	env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.userCookie), http.StatusOK)
	if env.fake.statusCount() != 1 {
		t.Fatalf("59s timestamp was not throttled: count=%d", env.fake.statusCount())
	}
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET last_status_checked_at = now() - interval '61 seconds' WHERE id = $1`, orderAID); err != nil {
		t.Fatal("set 61s check timestamp")
	}
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":"22000.00"},"transaction":{"status":"PENDING"}}`)
	env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderAID), nil, env.userCookie), http.StatusOK)
	if env.fake.statusCount() != 2 {
		t.Fatalf("61s timestamp still throttled: count=%d", env.fake.statusCount())
	}

	// Pending -> paid via sync; paid short-circuits without DOKU call.
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":"23000.00"},"transaction":{"status":"SUCCESS"}}`)
	syncB := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderBID), nil, env.userCookie), http.StatusOK))
	if syncB["status"] != "paid" || syncB["paid_at"] == nil || syncB["entitlement"] == nil {
		t.Fatalf("sync B paid mismatch: %#v", syncB)
	}
	entB := paymentsMap(t, syncB["entitlement"], "B entitlement")
	if int64(paymentsNum(t, entB["order_id"], "B entitlement order_id")) != orderBID {
		t.Fatalf("sync B entitlement order mismatch: %#v", entB)
	}
	callsAfterB := env.fake.statusCount()
	env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderBID), nil, env.userCookie), http.StatusOK)
	if env.fake.statusCount() != callsAfterB {
		t.Fatal("paid order sync called DOKU")
	}

	// Pending -> expired via sync; immediate throttle; then expired -> paid recovery.
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":24000},"transaction":{"status":"EXPIRED"}}`)
	syncC1 := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderCID), nil, env.userCookie), http.StatusOK))
	if syncC1["status"] != "expired" || syncC1["paid_at"] != nil || syncC1["entitlement"] != nil {
		t.Fatalf("sync C expired mismatch: %#v", syncC1)
	}
	callsAfterC1 := env.fake.statusCount()
	env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderCID), nil, env.userCookie), http.StatusOK)
	if env.fake.statusCount() != callsAfterC1 {
		t.Fatal("expired order sync was not throttled after recent check")
	}
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET last_status_checked_at = now() - interval '61 seconds' WHERE id = $1`, orderCID); err != nil {
		t.Fatal("reset C check timestamp")
	}
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":"24000.00"},"transaction":{"status":"SUCCESS"}}`)
	syncC2Resp := env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderCID), nil, env.userCookie), http.StatusOK)
	syncC2 := env.decode(syncC2Resp)
	if syncC2["status"] != "paid" || syncC2["paid_at"] == nil || syncC2["entitlement"] == nil {
		t.Fatalf("expired->paid recovery mismatch: %#v", syncC2)
	}
	if env.fake.statusCount() != callsAfterC1+1 {
		t.Fatal("expired recovery did not call DOKU once")
	}

	// Lazy-expired pending order syncs to 404/non-final -> stays expired, timestamp updated.
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET payment_expires_at = now() - interval '1 minute' WHERE id = $1`, orderDID); err != nil {
		t.Fatal("force lazy expire D")
	}
	env.fake.queueStatus(http.StatusNotFound, `{}`)
	syncD := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderDID), nil, env.userCookie), http.StatusOK))
	if syncD["status"] != "expired" || syncD["entitlement"] != nil {
		t.Fatalf("sync D 404 mismatch: %#v", syncD)
	}
	rowD := env.dbOrder(orderDID)
	if rowD.Status != "expired" || rowD.LastStatusCheckedAt == nil {
		t.Fatalf("sync D DB state = %+v", rowD)
	}

	// Amount mismatch/missing/non-numeric: no transition, timestamp still stored; then matching amount pays.
	for _, amount := range []string{`"25999.00"`, `null`, `"abc"`} {
		if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET last_status_checked_at = now() - interval '61 seconds' WHERE id = $1`, orderEID); err != nil {
			t.Fatal("reset E timestamp")
		}
		body := fmt.Sprintf(`{"order":{"amount":%s},"transaction":{"status":"SUCCESS"}}`, amount)
		env.fake.queueStatus(http.StatusOK, body)
		syncE := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderEID), nil, env.userCookie), http.StatusOK))
		if syncE["status"] != "pending" || syncE["entitlement"] != nil {
			t.Fatalf("sync E amount %s transitioned: %#v", amount, syncE)
		}
		if row := env.dbOrder(orderEID); row.Status != "pending" || row.LastStatusCheckedAt == nil {
			t.Fatalf("sync E amount %s DB state = %+v", amount, row)
		}
	}
	if _, err := env.pool.Exec(context.Background(), `UPDATE orders SET last_status_checked_at = now() - interval '61 seconds' WHERE id = $1`, orderEID); err != nil {
		t.Fatal("reset E timestamp final")
	}
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":26000},"transaction":{"status":"SUCCESS"}}`)
	syncEPaid := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderEID), nil, env.userCookie), http.StatusOK))
	if syncEPaid["status"] != "paid" || syncEPaid["entitlement"] == nil {
		t.Fatalf("sync E final paid mismatch: %#v", syncEPaid)
	}

	// Gateway 500 -> 502 without status/timestamp change; next sync is not throttled.
	env.fake.queueStatus(http.StatusInternalServerError, `oops`)
	env.mustError(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderFID), nil, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	rowF := env.dbOrder(orderFID)
	if rowF.Status != "pending" || rowF.LastStatusCheckedAt != nil {
		t.Fatalf("gateway error mutated F: %+v", rowF)
	}
	env.fake.queueStatus(http.StatusOK, `{"order":{"amount":"27000.00"},"transaction":{"status":"FAILED"}}`)
	syncF := env.decode(env.mustStatus(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderFID), nil, env.userCookie), http.StatusOK))
	if syncF["status"] != "pending" || syncF["entitlement"] != nil {
		t.Fatalf("FAILED status transitioned F: %#v", syncF)
	}
	if row := env.dbOrder(orderFID); row.LastStatusCheckedAt == nil {
		t.Fatal("FAILED status check did not store timestamp")
	}
}

func TestPaymentMissingCredentialsPostgres(t *testing.T) {
	env := newPaymentsEnvWithGateway(t, payment.NewDOKU("", "", false), nil)
	pkg, _ := env.createPackage("nocreds", 10000, 7, "active")

	createResp := env.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": pkg}, env.userCookie)
	env.mustError(createResp, http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	var orderID int64
	var orderCode string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT id, order_code FROM orders WHERE user_id = $1 AND package_id = $2`, env.userID, pkg).Scan(&orderID, &orderCode); err != nil {
		t.Fatal("missing-credentials create did not persist pending order")
	}
	row := env.dbOrder(orderID)
	if row.Status != "pending" || row.PaymentToken != nil || row.PaymentURL != nil ||
		row.PaymentRequestID == nil || *row.PaymentRequestID == "" ||
		row.PaymentRequestBody == nil || *row.PaymentRequestBody == "" {
		t.Fatalf("missing-credentials order state = %+v", row)
	}

	env.mustError(env.do(http.MethodPost, fmt.Sprintf("/v1/user/orders/%d/sync", orderID), nil, env.userCookie), http.StatusBadGateway, "PAYMENT_GATEWAY_ERROR")
	if after := env.dbOrder(orderID); after.Status != "pending" || after.LastStatusCheckedAt != nil {
		t.Fatalf("missing-credentials sync mutated order: %+v", after)
	}

	validWebhook := webhookJSON(orderCode, 10000, "SUCCESS")
	if received := decodeWebhookResponse(t, env.sendValidWebhook(validWebhook)); received {
		t.Fatal("unconfigured webhook was received=true")
	}
	if count := env.dbCount(`SELECT count(*) FROM payment_webhooks WHERE order_code = $1`, orderCode); count != 0 {
		t.Fatalf("unconfigured webhook wrote %d rows", count)
	}
	health := env.mustStatus(env.do(http.MethodGet, "/healthz", nil, nil), http.StatusOK)
	if !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz response = %s", health.Body.String())
	}
	env.mustStatus(env.do(http.MethodGet, "/v1/user/profile", nil, env.userCookie), http.StatusOK)
}
