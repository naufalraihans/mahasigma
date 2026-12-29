package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/platform/payment"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

const (
	dokuTestClientID = "doku-test-client"
	dokuTestSecret   = "doku-test-secret"
	orderCodeRE      = `^MS-[0-9]{8}-[A-Z0-9]{6}$`
)

type fakeDOKUResponse struct {
	Status int
	Body   string
}

type dokuRecordedRequest struct {
	Method      string
	Path        string
	RequestID   string
	Timestamp   string
	Signature   string
	ContentType string
	Body        []byte
}

type fakeDOKU struct {
	t               *testing.T
	server          *httptest.Server
	mu              sync.Mutex
	createRequests  []dokuRecordedRequest
	statusRequests  []dokuRecordedRequest
	createQueue     []fakeDOKUResponse
	statusQueue     []fakeDOKUResponse
	signatureErrors []string
}

func newFakeDOKU(t *testing.T) *fakeDOKU {
	t.Helper()
	fake := &fakeDOKU{t: t}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.handle))
	t.Cleanup(fake.server.Close)
	t.Cleanup(func() {
		for _, signatureError := range fake.signatureErrorsSnapshot() {
			t.Errorf("fake DOKU signature/header check failed: %s", signatureError)
		}
	})
	return fake
}

func (f *fakeDOKU) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/checkout/v1/payment" {
		body, _ := io.ReadAll(r.Body)
		record := dokuRecordedRequest{
			Method: r.Method, Path: r.URL.Path,
			RequestID: r.Header.Get("Request-Id"), Timestamp: r.Header.Get("Request-Timestamp"),
			Signature: r.Header.Get("Signature"), ContentType: r.Header.Get("Content-Type"), Body: body,
		}
		problems := validateDOKUCreateRequest(record)
		if r.Header.Get("Client-Id") != dokuTestClientID {
			problems = append(problems, "Client-Id mismatch")
		}
		f.mu.Lock()
		f.createRequests = append(f.createRequests, record)
		if len(problems) > 0 {
			f.signatureErrors = append(f.signatureErrors, append(problems, "body="+string(body))...)
		}
		response := fakeDOKUResponse{}
		if len(f.createQueue) > 0 {
			response = f.createQueue[0]
			f.createQueue = f.createQueue[1:]
		}
		f.mu.Unlock()
		if len(problems) > 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if response.Status == 0 {
			response = defaultDOKUCreateResponse(body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.Status)
		_, _ = w.Write([]byte(response.Body))
		return
	}
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/orders/v1/status/") {
		record := dokuRecordedRequest{
			Method: r.Method, Path: r.URL.Path,
			RequestID: r.Header.Get("Request-Id"), Timestamp: r.Header.Get("Request-Timestamp"),
			Signature: r.Header.Get("Signature"), ContentType: r.Header.Get("Content-Type"),
		}
		problems := validateDOKUStatusRequest(record)
		if r.Header.Get("Client-Id") != dokuTestClientID {
			problems = append(problems, "Client-Id mismatch")
		}
		f.mu.Lock()
		f.statusRequests = append(f.statusRequests, record)
		if len(problems) > 0 {
			f.signatureErrors = append(f.signatureErrors, problems...)
		}
		response := fakeDOKUResponse{Status: http.StatusNotFound, Body: `{}`}
		if len(f.statusQueue) > 0 {
			response = f.statusQueue[0]
			f.statusQueue = f.statusQueue[1:]
		}
		f.mu.Unlock()
		if len(problems) > 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.Status)
		_, _ = w.Write([]byte(response.Body))
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func validateDOKUCreateRequest(record dokuRecordedRequest) []string {
	problems := make([]string, 0)
	if record.RequestID == "" || record.Timestamp == "" || record.Signature == "" {
		problems = append(problems, "missing create headers")
	}
	if record.ContentType != "application/json" {
		problems = append(problems, "unexpected content type "+record.ContentType)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", record.Timestamp); err != nil {
		problems = append(problems, "invalid Request-Timestamp "+record.Timestamp)
	}
	want := dokuCreateSignature(dokuTestClientID, dokuTestSecret, record.RequestID, record.Timestamp, record.Body)
	if record.Signature != want {
		problems = append(problems, "create signature mismatch")
	}
	return problems
}

func validateDOKUStatusRequest(record dokuRecordedRequest) []string {
	problems := make([]string, 0)
	if record.RequestID == "" || record.Timestamp == "" || record.Signature == "" {
		problems = append(problems, "missing status headers")
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", record.Timestamp); err != nil {
		problems = append(problems, "invalid status Request-Timestamp")
	}
	want := dokuStatusSignature(dokuTestClientID, dokuTestSecret, record.RequestID, record.Timestamp, record.Path)
	if record.Signature != want {
		problems = append(problems, "status signature mismatch")
	}
	return problems
}

func defaultDOKUCreateResponse(body []byte) fakeDOKUResponse {
	var parsed struct {
		Order struct {
			InvoiceNumber string `json:"invoice_number"`
		} `json:"order"`
	}
	_ = json.Unmarshal(body, &parsed)
	code := parsed.Order.InvoiceNumber
	return fakeDOKUResponse{
		Status: http.StatusOK,
		Body: fmt.Sprintf(`{"response":{"payment":{"token_id":"tok-%s","url":"https://pay.example/%s","expired_date":"20261231120000"}}}`,
			code, code),
	}
}

func (f *fakeDOKU) queueCreate(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createQueue = append(f.createQueue, fakeDOKUResponse{Status: status, Body: body})
}

func (f *fakeDOKU) queueStatus(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statusQueue = append(f.statusQueue, fakeDOKUResponse{Status: status, Body: body})
}

func (f *fakeDOKU) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createRequests = nil
	f.statusRequests = nil
	f.createQueue = nil
	f.statusQueue = nil
}

func (f *fakeDOKU) createCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.createRequests)
}

func (f *fakeDOKU) statusCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.statusRequests)
}

func (f *fakeDOKU) lastCreate() dokuRecordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.createRequests) == 0 {
		f.t.Fatal("fake DOKU received no create requests")
	}
	record := f.createRequests[len(f.createRequests)-1]
	record.Body = append([]byte(nil), record.Body...)
	return record
}

func (f *fakeDOKU) lastStatus() dokuRecordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.statusRequests) == 0 {
		f.t.Fatal("fake DOKU received no status requests")
	}
	return f.statusRequests[len(f.statusRequests)-1]
}

func (f *fakeDOKU) signatureErrorsSnapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.signatureErrors...)
}

func dokuCreateSignature(clientID, secret, requestID, timestamp string, body []byte) string {
	sum := sha256.Sum256(body)
	components := "Client-Id:" + clientID + "\n" +
		"Request-Id:" + requestID + "\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:/checkout/v1/payment\n" +
		"Digest:" + base64.StdEncoding.EncodeToString(sum[:])
	return dokuHMAC(secret, components)
}

func dokuStatusSignature(clientID, secret, requestID, timestamp, target string) string {
	components := "Client-Id:" + clientID + "\n" +
		"Request-Id:" + requestID + "\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:" + target
	return dokuHMAC(secret, components)
}

func dokuWebhookSignature(secret, clientID, requestID, timestamp string, body []byte) string {
	sum := sha256.Sum256(body)
	components := "Client-Id:" + clientID + "\n" +
		"Request-Id:" + requestID + "\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:/webhooks/doku\n" +
		"Digest:" + base64.StdEncoding.EncodeToString(sum[:])
	return dokuHMAC(secret, components)
}

func dokuHMAC(secret, components string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(components))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

type paymentsResponse struct {
	*httptest.ResponseRecorder
	method string
	path   string
}

type paymentsEnv struct {
	t      *testing.T
	cfg    config.Config
	pool   *pgxpool.Pool
	prefix string
	router http.Handler
	fake   *fakeDOKU
	// Payment invoices/codes for cleanup are derived from users/packages prefixes.

	adminCookie           *http.Cookie
	userCookie            *http.Cookie
	otherCookie           *http.Cookie
	unverifiedUserCookie  *http.Cookie
	unverifiedAdminCookie *http.Cookie

	adminID           int64
	userID            int64
	otherID           int64
	unverifiedUserID  int64
	unverifiedAdminID int64
}

func newPaymentsEnv(t *testing.T) *paymentsEnv {
	t.Helper()
	if os.Getenv("MAHASIGMA_F5_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F5_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	fake := newFakeDOKU(t)
	gateway := payment.NewDOKUWithBaseURL(dokuTestClientID, dokuTestSecret, fake.server.URL, fake.server.Client())
	return newPaymentsEnvWithGateway(t, gateway, fake)
}

func newPaymentsEnvWithGateway(t *testing.T, gateway usecase.PaymentGateway, fake *fakeDOKU) *paymentsEnv {
	t.Helper()
	if os.Getenv("MAHASIGMA_F5_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F5_INTEGRATION=1 to use the configured local PostgreSQL database")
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
	t.Cleanup(pool.Close)

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure sessions")
	}
	t.Cleanup(stopSessions)

	suffix := uniqueSuffix(t)
	prefix := "payments-" + suffix
	env := &paymentsEnv{t: t, cfg: cfg, pool: pool, prefix: prefix, fake: fake}
	password := "payments-integration-password"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal("hash integration password")
	}
	accounts := []struct {
		email    string
		role     string
		verified bool
		id       *int64
	}{
		{email: prefix + "-admin@example.test", role: "admin", verified: true, id: &env.adminID},
		{email: prefix + "-user@example.test", role: "user", verified: true, id: &env.userID},
		{email: prefix + "-other@example.test", role: "user", verified: true, id: &env.otherID},
		{email: prefix + "-unverified-user@example.test", role: "user", verified: false, id: &env.unverifiedUserID},
		{email: prefix + "-unverified-admin@example.test", role: "admin", verified: false, id: &env.unverifiedAdminID},
	}
	for _, account := range accounts {
		var verifiedAt any
		if account.verified {
			verifiedAt = time.Now()
		}
		if err := pool.QueryRow(context.Background(), `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Payments integration', $3, TRUE, $4) RETURNING id`,
			account.email, passwordHash, account.role, verifiedAt).Scan(account.id); err != nil {
			t.Fatal("insert payments integration user")
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		emailPattern := prefix + "-%"
		_, _ = pool.Exec(ctx, `DELETE FROM payment_webhooks WHERE order_code IN (
			SELECT order_code FROM orders WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1))`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM entitlements WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)
			OR package_id IN (SELECT id FROM packages WHERE slug LIKE $1)`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM orders WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)
			OR package_id IN (SELECT id FROM packages WHERE slug LIKE $1)`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM tryout_attempts WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)
			OR tryout_id IN (SELECT id FROM tryouts WHERE slug LIKE $1)`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM packages WHERE slug LIKE $1`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM tryouts WHERE slug LIKE $1`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM questions WHERE stem LIKE $1`, emailPattern)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE $1`, emailPattern)
	})

	authRepository := repository.NewAuth(pool)
	authHandler := handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	tryoutHandler := handler.NewTryoutEngineHandler(usecase.NewTryoutEngine(repository.NewTryoutEngine(pool), cfg.ScoreWeights))
	paymentsRouteHandler := handler.NewPaymentsHandler(usecase.NewPayments(repository.NewPayments(pool), gateway, cfg.PublicBaseURL, 24))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	env.router = newRouterWithPayments(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions,
		nil, nil, nil, nil, nil, t.TempDir(), tryoutHandler, paymentsRouteHandler)

	env.adminCookie = loginUser(t, env.router, prefix+"-admin@example.test", password)
	env.userCookie = loginUser(t, env.router, prefix+"-user@example.test", password)
	env.otherCookie = loginUser(t, env.router, prefix+"-other@example.test", password)
	env.unverifiedUserCookie = loginUser(t, env.router, prefix+"-unverified-user@example.test", password)
	env.unverifiedAdminCookie = loginUser(t, env.router, prefix+"-unverified-admin@example.test", password)
	return env
}

func (e *paymentsEnv) do(method, path string, body any, cookie *http.Cookie) *paymentsResponse {
	e.t.Helper()
	var reader io.Reader
	switch value := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(value)
	case []byte:
		reader = bytes.NewReader(value)
	default:
		data, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("encode payments request: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	request := httptest.NewRequest(method, path, reader)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	e.router.ServeHTTP(recorder, request)
	return &paymentsResponse{ResponseRecorder: recorder, method: method, path: path}
}

func (e *paymentsEnv) mustStatus(response *paymentsResponse, want int) *paymentsResponse {
	e.t.Helper()
	if response.Code != want {
		e.t.Fatalf("%s %s status=%d want=%d body=%s", response.method, response.path, response.Code, want, response.Body.String())
	}
	return response
}

func (e *paymentsEnv) mustError(response *paymentsResponse, status int, code string) {
	e.t.Helper()
	if response.Code != status || !strings.Contains(response.Body.String(), `"code":"`+code+`"`) {
		e.t.Fatalf("%s %s status=%d want=%d code=%s body=%s", response.method, response.path, response.Code, status, code, response.Body.String())
	}
}

func (e *paymentsEnv) decode(response *paymentsResponse) map[string]any {
	e.t.Helper()
	var value map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		e.t.Fatalf("decode response: %v body=%s", err, response.Body.String())
	}
	return value
}

func (e *paymentsEnv) createPackage(suffix string, price, durationDays int, status string) (int64, string) {
	e.t.Helper()
	slug := e.prefix + "-" + suffix
	var id int64
	if err := e.pool.QueryRow(context.Background(), `
		INSERT INTO packages (slug, name, price, duration_days, status)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		slug, "Payments "+suffix, price, durationDays, status).Scan(&id); err != nil {
		e.t.Fatal("insert payments package")
	}
	return id, slug
}

func (e *paymentsEnv) sendWebhook(raw []byte, clientID, requestID, timestamp, signature string) *httptest.ResponseRecorder {
	e.t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/webhooks/doku", bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	if clientID != "" {
		request.Header.Set("Client-Id", clientID)
	}
	if requestID != "" {
		request.Header.Set("Request-Id", requestID)
	}
	if timestamp != "" {
		request.Header.Set("Request-Timestamp", timestamp)
	}
	if signature != "" {
		request.Header.Set("Signature", signature)
	}
	recorder := httptest.NewRecorder()
	e.router.ServeHTTP(recorder, request)
	return recorder
}

func (e *paymentsEnv) sendValidWebhook(raw []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	timestamp := "2026-12-18T08:00:00Z"
	return e.sendWebhook(raw, dokuTestClientID, "wh-req", timestamp, dokuWebhookSignature(dokuTestSecret, dokuTestClientID, "wh-req", timestamp, raw))
}

func webhookJSON(invoice string, amount any, status string) []byte {
	payload := map[string]any{
		"order": map[string]any{
			"invoice_number": invoice,
			"amount":         amount,
		},
		"transaction": map[string]any{
			"status":                status,
			"date":                  "2026-12-18T08:00:00Z",
			"original_request_id":   "original-request",
			"unexpected_extra_info": "ignored",
		},
		"service": map[string]any{"id": "DOKU", "extra": "ignored"},
		"channel": map[string]any{"virtual_account_info": map[string]any{"extra": "ignored"}},
		"extra":   "unknown-field",
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return raw
}

func decodeWebhookResponse(t *testing.T, recorder *httptest.ResponseRecorder) bool {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("webhook status=%d want=200 body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Received *bool `json:"received"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response.Received == nil {
		t.Fatalf("invalid webhook response: %s", recorder.Body.String())
	}
	return *response.Received
}

func assertTimeGMT7(t *testing.T, value any, label string) time.Time {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("%s is not a timestamp string: %#v", label, value)
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatalf("%s is not RFC3339: %q (%v)", label, text, err)
	}
	_, offset := parsed.Zone()
	if offset != 7*60*60 {
		t.Fatalf("%s offset=%d, want GMT+7 (%q)", label, offset, text)
	}
	return parsed
}

func paymentsNum(t *testing.T, value any, label string) float64 {
	t.Helper()
	number, ok := value.(float64)
	if !ok {
		t.Fatalf("%s is not a JSON number: %#v", label, value)
	}
	return number
}

func paymentsMap(t *testing.T, value any, label string) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is not a JSON object: %#v", label, value)
	}
	return object
}

func paymentsSlice(t *testing.T, value any, label string) []any {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not a JSON array: %#v", label, value)
	}
	return items
}

type orderRow struct {
	ID                  int64
	OrderCode           string
	UserID              int64
	PackageID           int64
	Amount              int
	Status              string
	PaymentToken        *string
	PaymentURL          *string
	PaidAt              *time.Time
	PaymentExpiresAt    *time.Time
	PaymentRequestID    *string
	PaymentRequestBody  *string
	LastStatusCheckedAt *time.Time
}

func (e *paymentsEnv) dbOrder(id int64) orderRow {
	e.t.Helper()
	var row orderRow
	err := e.pool.QueryRow(context.Background(), `
		SELECT id, order_code, user_id, package_id, amount, status, payment_token, payment_url,
		       paid_at, payment_expires_at, payment_request_id, payment_request_body, last_status_checked_at
		FROM orders WHERE id = $1`, id).Scan(
		&row.ID, &row.OrderCode, &row.UserID, &row.PackageID, &row.Amount, &row.Status,
		&row.PaymentToken, &row.PaymentURL, &row.PaidAt, &row.PaymentExpiresAt,
		&row.PaymentRequestID, &row.PaymentRequestBody, &row.LastStatusCheckedAt)
	if err != nil {
		e.t.Fatalf("query order %d: %v", id, err)
	}
	return row
}

func (e *paymentsEnv) dbCount(query string, args ...any) int {
	e.t.Helper()
	var count int
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		e.t.Fatalf("count query failed: %v", err)
	}
	return count
}

func (e *paymentsEnv) createOrder(cookie *http.Cookie, packageID int64, wantStatus int) map[string]any {
	e.t.Helper()
	response := e.do(http.MethodPost, "/v1/user/orders", map[string]any{"package_id": packageID}, cookie)
	if response.Code != wantStatus {
		e.t.Fatalf("create order status=%d want=%d body=%s", response.Code, wantStatus, response.Body.String())
	}
	return e.decode(response)
}
