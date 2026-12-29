package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"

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

type tryoutResponse struct {
	*httptest.ResponseRecorder
	method string
	path   string
}

type tryoutEnv struct {
	t      *testing.T
	cfg    config.Config
	pool   *pgxpool.Pool
	prefix string
	router http.Handler

	authHandler *handler.AuthHandler
	profile     *handler.ProfileHandler
	sessions    *scs.SessionManager
	logger      *slog.Logger

	adminCookie           *http.Cookie
	userCookie            *http.Cookie
	otherCookie           *http.Cookie
	unverifiedUserCookie  *http.Cookie
	unverifiedAdminCookie *http.Cookie

	adminID int64
	userID  int64
	otherID int64
}

func newTryoutEnv(t *testing.T, weights map[string]float64) *tryoutEnv {
	t.Helper()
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
	t.Cleanup(pool.Close)

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure sessions")
	}
	t.Cleanup(stopSessions)

	suffix := uniqueSuffix(t)
	prefix := "tryout-contract-" + suffix
	env := &tryoutEnv{t: t, cfg: cfg, pool: pool, prefix: prefix, sessions: sessions}
	password := "tryout-contract-password"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal("hash integration password")
	}
	type account struct {
		email    string
		role     string
		verified bool
		id       *int64
	}
	accounts := []account{
		{email: prefix + "-admin@example.test", role: "admin", verified: true, id: &env.adminID},
		{email: prefix + "-user@example.test", role: "user", verified: true, id: &env.userID},
		{email: prefix + "-other@example.test", role: "user", verified: true, id: &env.otherID},
		{email: prefix + "-unverified-user@example.test", role: "user", verified: false, id: new(int64)},
		{email: prefix + "-unverified-admin@example.test", role: "admin", verified: false, id: new(int64)},
	}
	for _, account := range accounts {
		var verifiedAt any
		if account.verified {
			verifiedAt = time.Now()
		}
		if err := pool.QueryRow(context.Background(), `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, $3, $4, TRUE, $5) RETURNING id`,
			account.email, passwordHash, "Tryout contract", account.role, verifiedAt).Scan(account.id); err != nil {
			t.Fatal("insert tryout contract user")
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM tryout_attempts WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM entitlements WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM packages WHERE slug LIKE $1`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM tryouts WHERE slug LIKE $1`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM questions WHERE stem LIKE $1`, prefix+"-%")
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE $1`, prefix+"-%")
	})

	authRepository := repository.NewAuth(pool)
	env.authHandler = handler.NewAuthHandler(usecase.NewAuth(authRepository, &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	env.profile = handler.NewProfileHandler(usecase.NewProfile(authRepository), sessions)
	env.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	if weights == nil {
		weights = cfg.ScoreWeights
	}
	env.router = env.routerWithWeights(weights)
	env.adminCookie = loginUser(t, env.router, prefix+"-admin@example.test", password)
	env.userCookie = loginUser(t, env.router, prefix+"-user@example.test", password)
	env.otherCookie = loginUser(t, env.router, prefix+"-other@example.test", password)
	env.unverifiedUserCookie = loginUser(t, env.router, prefix+"-unverified-user@example.test", password)
	env.unverifiedAdminCookie = loginUser(t, env.router, prefix+"-unverified-admin@example.test", password)
	return env
}

func (e *tryoutEnv) routerWithWeights(weights map[string]float64) http.Handler {
	tryoutHandler := handler.NewTryoutEngineHandler(usecase.NewTryoutEngine(repository.NewTryoutEngine(e.pool), weights))
	return newRouterWithTryoutEngine(e.logger, e.pool, e.cfg.AllowedOrigins, e.authHandler, e.profile, e.sessions,
		nil, nil, nil, nil, nil, e.t.TempDir(), tryoutHandler)
}

func loginUser(t *testing.T, router http.Handler, email, password string) *http.Cookie {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		t.Fatal("encode login fixture")
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(string(body)))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("fixture login %s status=%d body=%s", email, recorder.Code, recorder.Body.String())
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("fixture login %s did not set a cookie", email)
	}
	return cookies[0]
}

func (e *tryoutEnv) request(method, path string, body any, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	var reader io.Reader
	switch value := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(value)
	default:
		data, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("encode tryout request: %v", err)
		}
		reader = strings.NewReader(string(data))
	}
	request := httptest.NewRequest(method, path, reader)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	e.router.ServeHTTP(recorder, request)
	return &tryoutResponse{ResponseRecorder: recorder, method: method, path: path}
}

func (e *tryoutEnv) mustStatus(response *tryoutResponse, want int) *tryoutResponse {
	e.t.Helper()
	if response.Code != want {
		e.t.Fatalf("%s %s status=%d want=%d body=%s", response.method, response.path, response.Code, want, response.Body.String())
	}
	return response
}

func (e *tryoutEnv) mustError(response *tryoutResponse, status int, code string) {
	e.t.Helper()
	if response.Code != status || !strings.Contains(response.Body.String(), `"code":"`+code+`"`) {
		e.t.Fatalf("%s %s status/body=%d %s, want %d %s", response.method, response.path, response.Code, response.Body.String(), status, code)
	}
}

func tryoutDecode(t *testing.T, response *tryoutResponse, destination any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), destination); err != nil {
		t.Fatalf("decode tryout response: %v; body=%s", err, response.Body.String())
	}
}

func tryoutDecodeMap(t *testing.T, response *tryoutResponse) map[string]any {
	t.Helper()
	var value map[string]any
	tryoutDecode(t, response, &value)
	return value
}

func tryoutObj(t *testing.T, value any, label string) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object: %#v", label, value)
	}
	return result
}

func tryoutArr(t *testing.T, value any, label string) []any {
	t.Helper()
	result, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not an array: %#v", label, value)
	}
	return result
}

func tryoutStr(t *testing.T, value any, label string) string {
	t.Helper()
	result, ok := value.(string)
	if !ok {
		t.Fatalf("%s is not a string: %#v", label, value)
	}
	return result
}

func tryoutNum(t *testing.T, value any, label string) float64 {
	t.Helper()
	result, ok := value.(float64)
	if !ok {
		t.Fatalf("%s is not a number: %#v", label, value)
	}
	return result
}

func tryoutInt(t *testing.T, value any, label string) int64 {
	t.Helper()
	return int64(tryoutNum(t, value, label))
}

func tryoutBool(t *testing.T, value any, label string) bool {
	t.Helper()
	result, ok := value.(bool)
	if !ok {
		t.Fatalf("%s is not a boolean: %#v", label, value)
	}
	return result
}

func tryoutRequireGMT7(t *testing.T, value any, label string) time.Time {
	t.Helper()
	text := tryoutStr(t, value, label)
	if !strings.HasSuffix(text, "+07:00") {
		t.Fatalf("%s timestamp=%q, want +07:00 offset", label, text)
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("%s timestamp=%q is not RFC3339: %v", label, text, err)
	}
	return parsed
}

func tryoutRequireNoKeyLeak(t *testing.T, body string) {
	t.Helper()
	for _, forbidden := range []string{"is_correct", "short_answer", "explanation", "correct_answer"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response leaked %q: %s", forbidden, body)
		}
	}
}

func (e *tryoutEnv) createQuestion(tryoutID int64, body map[string]any) int64 {
	e.t.Helper()
	payload := make(map[string]any, len(body)+1)
	for key, value := range body {
		payload[key] = value
	}
	payload["tryout_id"] = tryoutID
	response := e.request(http.MethodPost, "/v1/admin/questions", payload, e.adminCookie)
	e.mustStatus(response, http.StatusCreated)
	return tryoutInt(e.t, tryoutDecodeMap(e.t, response)["id"], "question id")
}

func (e *tryoutEnv) createTryout(name string, free bool, duration int) (int64, string) {
	e.t.Helper()
	slug := e.prefix + "-" + name
	response := e.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": slug, "title": "Tryout " + name, "duration_minutes": duration, "is_free": free, "status": "draft",
	}, e.adminCookie)
	e.mustStatus(response, http.StatusCreated)
	return tryoutInt(e.t, tryoutDecodeMap(e.t, response)["id"], "tryout id"), slug
}

func (e *tryoutEnv) putQuestions(tryoutID int64, ids []int64) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPut, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10)+"/questions",
		map[string]any{"question_ids": ids}, e.adminCookie)
}

func (e *tryoutEnv) reorderQuestions(tryoutID int64, ids []int64) {
	e.t.Helper()
	e.mustStatus(e.putQuestions(tryoutID, ids), http.StatusOK)
}

func (e *tryoutEnv) publish(tryoutID int64) {
	e.t.Helper()
	response := e.request(http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "published"}, e.adminCookie)
	e.mustStatus(response, http.StatusOK)
}

func (e *tryoutEnv) start(slug string, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPost, "/v1/user/tryouts/"+slug+"/attempts", nil, cookie)
}

func (e *tryoutEnv) answer(attemptID, questionID int64, body any, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPatch, fmt.Sprintf("/v1/user/attempts/%d/answers/%d", attemptID, questionID), body, cookie)
}

func (e *tryoutEnv) answerStrings(attemptID, questionID int64, answer []string, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.answer(attemptID, questionID, map[string]any{"answer": answer}, cookie)
}

func (e *tryoutEnv) submit(attemptID int64, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/submit", attemptID), nil, cookie)
}

type subtestSpec struct {
	Name     string
	Duration int
}

func (e *tryoutEnv) setSubtests(tryoutID int64, specs ...subtestSpec) *tryoutResponse {
	e.t.Helper()
	items := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		items = append(items, map[string]any{"name": spec.Name, "duration_minutes": spec.Duration})
	}
	return e.request(http.MethodPut, fmt.Sprintf("/v1/admin/tryouts/%d/subtests", tryoutID),
		map[string]any{"subtests": items}, e.adminCookie)
}

func (e *tryoutEnv) mustSetSubtests(tryoutID int64, specs ...subtestSpec) map[string]any {
	e.t.Helper()
	response := e.mustStatus(e.setSubtests(tryoutID, specs...), http.StatusOK)
	return tryoutDecodeMap(e.t, response)
}

func (e *tryoutEnv) finishSubtest(attemptID int64, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/finish", attemptID), nil, cookie)
}

func (e *tryoutEnv) startSubtest(attemptID int64, cookie *http.Cookie) *tryoutResponse {
	e.t.Helper()
	return e.request(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/start", attemptID), nil, cookie)
}

// finishAndStart advances an in-progress subtest-mode attempt by one subtest.
// It returns the decoded response of the finish call and, when the attempt is
// still in progress, the decoded response of the following explicit start.
func (e *tryoutEnv) finishAndStart(attemptID int64, cookie *http.Cookie) (map[string]any, map[string]any) {
	e.t.Helper()
	finished := tryoutDecodeMap(e.t, e.mustStatus(e.finishSubtest(attemptID, cookie), http.StatusOK))
	if tryoutStr(e.t, finished["status"], "status") != "in_progress" {
		return finished, nil
	}
	started := tryoutDecodeMap(e.t, e.mustStatus(e.startSubtest(attemptID, cookie), http.StatusOK))
	return finished, started
}

func (e *tryoutEnv) expireAttempt(attemptID int64) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), `
		UPDATE attempt_subtests SET expires_at = clock_timestamp() - interval '1 second'
		WHERE attempt_id = $1 AND status = 'in_progress'`, attemptID); err != nil {
		e.t.Fatal("expire active subtest fixture")
	}
	if _, err := e.pool.Exec(context.Background(), `
		UPDATE tryout_attempts SET expires_at = clock_timestamp() - interval '1 second'
		WHERE id = $1 AND expires_at IS NOT NULL`, attemptID); err != nil {
		e.t.Fatal("expire legacy attempt fixture")
	}
}

type tryoutAttemptState struct {
	Status         string
	Score          float64
	CorrectCount   int
	TotalQuestions int
	StartedAt      time.Time
	ExpiresAt      *time.Time
	SubmittedAt    *time.Time
}

func (e *tryoutEnv) attemptState(attemptID int64) tryoutAttemptState {
	e.t.Helper()
	var state tryoutAttemptState
	if err := e.pool.QueryRow(context.Background(), `
		SELECT status, COALESCE(score, -1), COALESCE(correct_count, -1), COALESCE(total_questions, -1),
		       started_at, expires_at, submitted_at
		FROM tryout_attempts WHERE id = $1`, attemptID).Scan(
		&state.Status, &state.Score, &state.CorrectCount, &state.TotalQuestions,
		&state.StartedAt, &state.ExpiresAt, &state.SubmittedAt); err != nil {
		e.t.Fatalf("load attempt state: %v", err)
	}
	return state
}

type attemptSubtestState struct {
	Subtest         string
	OrderIndex      int
	DurationMinutes int
	Status          string
	StartedAt       *time.Time
	ExpiresAt       *time.Time
	EndedAt         *time.Time
}

func (e *tryoutEnv) subtestStates(attemptID int64) []attemptSubtestState {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `
		SELECT subtest, order_index, duration_minutes, status, started_at, expires_at, ended_at
		FROM attempt_subtests WHERE attempt_id = $1 ORDER BY order_index ASC`, attemptID)
	if err != nil {
		e.t.Fatalf("load attempt subtests: %v", err)
	}
	defer rows.Close()
	items := make([]attemptSubtestState, 0)
	for rows.Next() {
		var item attemptSubtestState
		if err := rows.Scan(&item.Subtest, &item.OrderIndex, &item.DurationMinutes, &item.Status,
			&item.StartedAt, &item.ExpiresAt, &item.EndedAt); err != nil {
			e.t.Fatalf("scan attempt subtest: %v", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatalf("iterate attempt subtests: %v", err)
	}
	return items
}

func (e *tryoutEnv) attemptIDFrom(response *tryoutResponse) int64 {
	e.t.Helper()
	return tryoutInt(e.t, tryoutDecodeMap(e.t, response)["id"], "attempt id")
}

func (e *tryoutEnv) startCreated(slug string, cookie *http.Cookie) (int64, map[string]any) {
	e.t.Helper()
	response := e.start(slug, cookie)
	e.mustStatus(response, http.StatusCreated)
	return tryoutInt(e.t, tryoutDecodeMap(e.t, response)["id"], "attempt id"), tryoutDecodeMap(e.t, response)
}
