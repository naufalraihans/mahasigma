package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func attemptSubtestByName(t *testing.T, body map[string]any, name string) map[string]any {
	t.Helper()
	for _, raw := range tryoutArr(t, body["subtests"], "attempt subtests") {
		item := tryoutObj(t, raw, "attempt subtest")
		if tryoutStr(t, item["subtest"], "subtest name") == name {
			return item
		}
	}
	t.Fatalf("attempt subtests missing %q: %#v", name, body["subtests"])
	return nil
}

func attemptQuestionIDs(t *testing.T, body map[string]any) []int64 {
	t.Helper()
	ids := make([]int64, 0)
	for _, raw := range tryoutArr(t, body["questions"], "attempt questions") {
		ids = append(ids, tryoutInt(t, tryoutObj(t, raw, "attempt question")["id"], "attempt question id"))
	}
	return ids
}

func TestAttemptSubtestTimingLazyExpiryAndConcurrency(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("subtest-timer", true, 60)
	subtests := env.mustSetSubtests(tryoutID,
		subtestSpec{"PU", 1}, subtestSpec{"PPU", 2}, subtestSpec{"PK", 1})
	if tryoutInt(t, subtests["duration_minutes"], "synced duration") != 4 {
		t.Fatalf("tryout duration after subtests=%v, want 4", subtests["duration_minutes"])
	}
	qPU1 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-st-pu1",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	qPU2 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-st-pu2", "short_answer": "true",
	})
	qPPU1 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-st-ppu1",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "C", "is_correct": true, "order_index": 2},
		},
	})
	qPK1 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PK", "type": "single_choice", "stem": env.prefix + "-st-pk1",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	env.publish(tryoutID)

	assertQuestions := func(label string, body map[string]any, want ...int64) {
		t.Helper()
		got := attemptQuestionIDs(t, body)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s questions=%v, want %v", label, got, want)
		}
	}
	assertNoFinalLeak := func(label string, body map[string]any) {
		t.Helper()
		if len(tryoutArr(t, body["questions"], label+" questions")) != 0 || len(tryoutArr(t, body["answers"], label+" answers")) != 0 {
			t.Fatalf("%s final attempt leaked questions/answers: %#v", label, body)
		}
		tryoutRequireNoKeyLeak(t, fmt.Sprint(body))
	}

	// --- Attempt 1: full happy path, refresh/resume, pause between subtests. ---
	attemptID, startBody := env.startCreated(slug, env.userCookie)
	if tryoutStr(t, startBody["status"], "status") != "in_progress" || startBody["expires_at"] != nil ||
		tryoutStr(t, startBody["current_subtest"], "current_subtest") != "PU" ||
		tryoutInt(t, startBody["duration_minutes"], "duration_minutes") != 4 ||
		tryoutInt(t, startBody["total_questions"], "total_questions") != 4 {
		t.Fatalf("start body mismatch: %#v", startBody)
	}
	assertQuestions("start PU", startBody, qPU1, qPU2)
	if len(tryoutArr(t, startBody["answers"], "start answers")) != 0 {
		t.Fatalf("start answers not empty: %#v", startBody["answers"])
	}
	if body := env.start(slug, env.userCookie); body.Code != http.StatusOK {
		t.Fatalf("resume start status=%d want 200", body.Code)
	} else {
		resumed := tryoutDecodeMap(t, body)
		if tryoutInt(t, resumed["id"], "resume id") != attemptID || tryoutStr(t, resumed["current_subtest"], "resume current") != "PU" {
			t.Fatalf("resume mismatch: %#v", resumed)
		}
		if got := attemptSubtestByName(t, resumed, "PU")["expires_at"]; got != attemptSubtestByName(t, startBody, "PU")["expires_at"] {
			t.Fatalf("resume changed PU expires_at: %v vs %v", got, attemptSubtestByName(t, startBody, "PU")["expires_at"])
		}
	}
	// No future subtest question leaks.
	forbidden := []string{env.prefix + "-st-ppu1", env.prefix + "-st-pk1"}
	startRaw := fmt.Sprint(startBody)
	for _, value := range forbidden {
		if containsString(startRaw, value) {
			t.Fatalf("start leaked future subtest question %q: %s", value, startRaw)
		}
	}
	startedAt := tryoutRequireGMT7(t, startBody["started_at"], "started_at")
	pu := attemptSubtestByName(t, startBody, "PU")
	if tryoutStr(t, pu["status"], "PU status") != "in_progress" || tryoutInt(t, pu["question_count"], "PU question_count") != 2 {
		t.Fatalf("PU subtest mismatch: %#v", pu)
	}
	puStarted := tryoutRequireGMT7(t, pu["started_at"], "PU started_at")
	puExpires := tryoutRequireGMT7(t, pu["expires_at"], "PU expires_at")
	if !puStarted.Equal(startedAt) || puExpires.Sub(puStarted) != 90*time.Second {
		t.Fatalf("PU timer mismatch: started=%s expires=%s delta=%s want 90s", puStarted, puExpires, puExpires.Sub(puStarted))
	}
	if pu["ended_at"] != nil {
		t.Fatalf("PU ended_at should be null: %#v", pu)
	}
	ppu := attemptSubtestByName(t, startBody, "PPU")
	if tryoutStr(t, ppu["status"], "PPU status") != "pending" || ppu["started_at"] != nil || ppu["expires_at"] != nil || ppu["ended_at"] != nil ||
		tryoutInt(t, ppu["order_index"], "PPU order") != 1 || tryoutInt(t, ppu["duration_minutes"], "PPU duration") != 2 ||
		tryoutInt(t, ppu["question_count"], "PPU question_count") != 1 {
		t.Fatalf("PPU pending snapshot mismatch: %#v", ppu)
	}
	pk := attemptSubtestByName(t, startBody, "PK")
	if tryoutStr(t, pk["status"], "PK status") != "pending" || tryoutInt(t, pk["order_index"], "PK order") != 2 ||
		tryoutInt(t, pk["question_count"], "PK question_count") != 1 {
		t.Fatalf("PK pending snapshot mismatch: %#v", pk)
	}
	if state := env.attemptState(attemptID); state.ExpiresAt != nil || state.Status != "in_progress" {
		t.Fatalf("subtest attempt must have NULL global expires_at: %+v", state)
	}

	// Save active subtest answer; response exposes active subtest expiry info.
	saved := env.mustStatus(env.answerStrings(attemptID, qPU1, []string{"A"}, env.userCookie), http.StatusOK)
	env.mustStatus(env.answerStrings(attemptID, qPU2, []string{"true"}, env.userCookie), http.StatusOK)
	savedBody := tryoutDecodeMap(t, saved)
	if savedBody["expires_at"] != nil || tryoutStr(t, savedBody["current_subtest"], "saved current_subtest") != "PU" ||
		tryoutStr(t, savedBody["status"], "saved status") != "in_progress" {
		t.Fatalf("answer sync fields mismatch: %#v", savedBody)
	}
	if got := tryoutRequireGMT7(t, savedBody["subtest_expires_at"], "subtest_expires_at"); !got.Equal(puExpires) {
		t.Fatalf("answer subtest_expires_at=%s, want %s", got, puExpires)
	}
	tryoutRequireNoKeyLeak(t, saved.Body.String())

	// Answer for future subtest is rejected and never persisted.
	env.mustError(env.answerStrings(attemptID, qPPU1, []string{"A", "C"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	var answerCount int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM attempt_answers WHERE attempt_id = $1 AND question_id = $2`, attemptID, qPPU1).Scan(&answerCount); err != nil || answerCount != 0 {
		t.Fatalf("future subtest answer persisted: count=%d err=%v", answerCount, err)
	}
	// Submit cannot bypass pending subtests.
	env.mustError(env.submit(attemptID, env.userCookie), http.StatusConflict, "ATTEMPT_INCOMPLETE")

	// Finish PU early: paused, next stays pending, old/pending answers hidden.
	finishedPU := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, finishedPU["status"], "paused status") != "in_progress" || finishedPU["current_subtest"] != nil ||
		finishedPU["expires_at"] != nil || len(tryoutArr(t, finishedPU["questions"], "paused questions")) != 0 ||
		len(tryoutArr(t, finishedPU["answers"], "paused answers")) != 0 {
		t.Fatalf("paused state mismatch: %#v", finishedPU)
	}
	if sub := attemptSubtestByName(t, finishedPU, "PU"); tryoutStr(t, sub["status"], "PU finished status") != "completed" || sub["ended_at"] == nil {
		t.Fatalf("PU after finish mismatch: %#v", sub)
	}
	if sub := attemptSubtestByName(t, finishedPU, "PPU"); tryoutStr(t, sub["status"], "PPU still pending") != "pending" || sub["started_at"] != nil || sub["expires_at"] != nil {
		t.Fatalf("PPU must stay pending after PU finish: %#v", sub)
	}
	puEndedAt := tryoutRequireGMT7(t, attemptSubtestByName(t, finishedPU, "PU")["ended_at"], "PU ended_at")
	// Repeated finish while paused is idempotent and keeps ended_at.
	repeatedFinish := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if got := tryoutRequireGMT7(t, attemptSubtestByName(t, repeatedFinish, "PU")["ended_at"], "repeated finish ended_at"); !got.Equal(puEndedAt) {
		t.Fatalf("repeated finish changed ended_at: %s vs %s", got, puEndedAt)
	}
	if sub := attemptSubtestByName(t, repeatedFinish, "PPU"); tryoutStr(t, sub["status"], "PPU after repeated finish") != "pending" || sub["started_at"] != nil {
		t.Fatalf("repeated finish auto-started PPU: %#v", sub)
	}
	// No active subtest while paused: no answer writes for old or future subtests.
	env.mustError(env.answerStrings(attemptID, qPU1, []string{"B"}, env.userCookie), http.StatusConflict, "NO_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qPPU1, []string{"A", "C"}, env.userCookie), http.StatusConflict, "NO_ACTIVE_SUBTEST")
	// Finish during pause does not skip to next; start is explicit.
	env.mustError(env.submit(attemptID, env.userCookie), http.StatusConflict, "ATTEMPT_INCOMPLETE")

	// Start PPU explicitly: timer begins now, independent of attempt start.
	startedPPU := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, startedPPU["status"], "started PPU status") != "in_progress" || tryoutStr(t, startedPPU["current_subtest"], "started PPU current") != "PPU" {
		t.Fatalf("start PPU mismatch: %#v", startedPPU)
	}
	assertQuestions("started PPU", startedPPU, qPPU1)
	if len(tryoutArr(t, startedPPU["answers"], "started PPU answers")) != 0 {
		t.Fatalf("PPU start must not include PU answers: %#v", startedPPU["answers"])
	}
	ppuSub := attemptSubtestByName(t, startedPPU, "PPU")
	ppuStarted := tryoutRequireGMT7(t, ppuSub["started_at"], "PPU started_at")
	ppuExpires := tryoutRequireGMT7(t, ppuSub["expires_at"], "PPU expires_at")
	if ppuExpires.Sub(ppuStarted) != 150*time.Second || ppuStarted.Before(puEndedAt) {
		t.Fatalf("PPU timer mismatch: started=%s expires=%s endedPU=%s", ppuStarted, ppuExpires, puEndedAt)
	}
	if sub := attemptSubtestByName(t, startedPPU, "PK"); tryoutStr(t, sub["status"], "PK still pending") != "pending" || sub["started_at"] != nil {
		t.Fatalf("PK must remain pending while PPU active: %#v", sub)
	}
	// Repeated start while PPU active is idempotent and never resets the timer.
	restartedPPU := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK))
	if got := tryoutSubtestString(t, restartedPPU, "PPU", "expires_at"); got != ppuSub["expires_at"] {
		t.Fatalf("repeated start reset PPU timer: %v vs %v", got, ppuSub["expires_at"])
	}
	// Past subtest answer blocked; future PK blocked; active PPU accepted.
	env.mustError(env.answerStrings(attemptID, qPU1, []string{"B"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qPU2, []string{"true"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustStatus(env.answerStrings(attemptID, qPPU1, []string{"A", "C"}, env.userCookie), http.StatusOK)
	// Refresh while PPU active returns only PPU question/answer.
	refreshedPPU := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK))
	assertQuestions("refresh PPU", refreshedPPU, qPPU1)
	refreshedAnswers := tryoutArr(t, refreshedPPU["answers"], "refresh PPU answers")
	if len(refreshedAnswers) != 1 || tryoutInt(t, tryoutObj(t, refreshedAnswers[0], "refresh PPU answer")["question_id"], "answer qid") != qPPU1 {
		t.Fatalf("refresh PPU answers mismatch: %#v", refreshedAnswers)
	}

	// Finish PPU early, then start PK explicitly.
	pausedAgain := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, pausedAgain["status"], "pausedAgain status") != "in_progress" || pausedAgain["current_subtest"] != nil {
		t.Fatalf("pausedAgain mismatch: %#v", pausedAgain)
	}
	if sub := attemptSubtestByName(t, pausedAgain, "PPU"); tryoutStr(t, sub["status"], "PPU completed") != "completed" {
		t.Fatalf("PPU status after finish=%v", sub["status"])
	}
	if sub := attemptSubtestByName(t, pausedAgain, "PK"); tryoutStr(t, sub["status"], "PK pending") != "pending" || sub["started_at"] != nil {
		t.Fatalf("PK must stay pending: %#v", sub)
	}
	startedPK := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, startedPK["current_subtest"], "started PK current") != "PK" {
		t.Fatalf("expected PK active, got %#v", startedPK["current_subtest"])
	}
	assertQuestions("started PK", startedPK, qPK1)
	env.mustStatus(env.answerStrings(attemptID, qPK1, []string{"A"}, env.userCookie), http.StatusOK)
	final := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, final["status"], "final status") != "submitted" || !tryoutApproxValue(t, final["score"], 100) ||
		tryoutInt(t, final["correct_count"], "final correct_count") != 4 || tryoutInt(t, final["total_questions"], "final total") != 4 ||
		final["current_subtest"] != nil || final["expires_at"] != nil {
		t.Fatalf("final attempt mismatch: %#v", final)
	}
	assertNoFinalLeak("attempt 1 final", final)
	for _, name := range []string{"PU", "PPU", "PK"} {
		sub := attemptSubtestByName(t, final, name)
		if tryoutStr(t, sub["status"], name+" final status") != "completed" || sub["ended_at"] == nil {
			t.Fatalf("%s final snapshot mismatch: %#v", name, sub)
		}
	}
	if state := env.attemptState(attemptID); state.Status != "submitted" || state.Score != 100 || state.CorrectCount != 4 || state.SubmittedAt == nil || state.ExpiresAt != nil {
		t.Fatalf("DB final state mismatch: %+v", state)
	}
	submittedResult := tryoutDecodeMap(t, env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, submittedResult["status"], "idempotent final submit") != "submitted" || !tryoutApproxValue(t, submittedResult["score"], 100) {
		t.Fatalf("final submit result mismatch: %#v", submittedResult)
	}
	env.mustError(env.answerStrings(attemptID, qPK1, []string{"A"}, env.userCookie), http.StatusConflict, "ATTEMPT_FINAL")
	review := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusOK))
	if len(tryoutArr(t, review["items"], "review items")) != 4 || tryoutStr(t, review["status"], "review status") != "submitted" {
		t.Fatalf("review mismatch: %#v", review)
	}

	// --- Attempt 2: lazy expiry on GET marks active expired, never auto-starts next. ---
	attempt2, _ := env.startCreated(slug, env.userCookie)
	env.mustStatus(env.answerStrings(attempt2, qPU1, []string{"A"}, env.userCookie), http.StatusOK)
	env.expireAttempt(attempt2)
	expiredActive := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attempt2), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, expiredActive["status"], "lazy GET status") != "in_progress" || expiredActive["current_subtest"] != nil ||
		len(tryoutArr(t, expiredActive["questions"], "lazy GET questions")) != 0 || len(tryoutArr(t, expiredActive["answers"], "lazy GET answers")) != 0 {
		t.Fatalf("lazy GET expiry mismatch: %#v", expiredActive)
	}
	if sub := attemptSubtestByName(t, expiredActive, "PU"); tryoutStr(t, sub["status"], "PU expired") != "expired" || sub["ended_at"] == nil {
		t.Fatalf("PU should be expired: %#v", sub)
	}
	if sub := attemptSubtestByName(t, expiredActive, "PPU"); tryoutStr(t, sub["status"], "PPU pending") != "pending" || sub["started_at"] != nil {
		t.Fatalf("PPU auto-started after expiry: %#v", sub)
	}
	env.mustError(env.answerStrings(attempt2, qPPU1, []string{"A", "C"}, env.userCookie), http.StatusConflict, "NO_ACTIVE_SUBTEST")
	// Explicitly start PPU: fresh timer starts now, not at attempt/PU time.
	startedAfterExpiry := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attempt2, env.userCookie), http.StatusOK))
	ppuAfterExpiry := attemptSubtestByName(t, startedAfterExpiry, "PPU")
	ppuAfterStart := tryoutRequireGMT7(t, ppuAfterExpiry["started_at"], "PPU after expiry started")
	ppuAfterExpires := tryoutRequireGMT7(t, ppuAfterExpiry["expires_at"], "PPU after expiry expires")
	if ppuAfterExpires.Sub(ppuAfterStart) != 150*time.Second {
		t.Fatalf("PPU fresh timer mismatch: %s", ppuAfterExpires.Sub(ppuAfterStart))
	}
	// Finish PPU, start PK, finish PK normally: attempt remains expired because PU expired.
	paused2 := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt2, env.userCookie), http.StatusOK))
	if tryoutStr(t, paused2["status"], "paused2 status") != "in_progress" {
		t.Fatalf("attempt2 paused status mismatch: %#v", paused2)
	}
	startedPK2 := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attempt2, env.userCookie), http.StatusOK))
	if tryoutStr(t, startedPK2["current_subtest"], "attempt2 PK current") != "PK" {
		t.Fatalf("attempt2 expected PK active: %#v", startedPK2["current_subtest"])
	}
	final2 := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt2, env.userCookie), http.StatusOK))
	if tryoutStr(t, final2["status"], "attempt2 final status") != "expired" || !tryoutApproxValue(t, final2["score"], 16.67) ||
		tryoutInt(t, final2["correct_count"], "attempt2 correct") != 1 || tryoutInt(t, final2["total_questions"], "attempt2 total") != 4 {
		t.Fatalf("attempt2 expired final mismatch: %#v", final2)
	}
	assertNoFinalLeak("attempt 2 final", final2)

	// --- Attempt 3: lazy expiry through SaveAnswer; last subtest expiry finalizes expired. ---
	attempt3, _ := env.startCreated(slug, env.userCookie)
	env.expireAttempt(attempt3)
	env.mustError(env.answerStrings(attempt3, qPU1, []string{"A"}, env.userCookie), http.StatusConflict, "SUBTEST_EXPIRED")
	if state := env.attemptState(attempt3); state.Status != "in_progress" {
		t.Fatalf("attempt3 must stay in_progress while pending subtests remain: %+v", state)
	}
	states := env.subtestStates(attempt3)
	if states[0].Status != "expired" || states[0].EndedAt == nil || states[1].Status != "pending" || states[1].StartedAt != nil {
		t.Fatalf("attempt3 subtests after SUBTEST_EXPIRED mismatch: %+v", states)
	}
	env.mustStatus(env.startSubtest(attempt3, env.userCookie), http.StatusOK)  // PPU
	env.mustStatus(env.finishSubtest(attempt3, env.userCookie), http.StatusOK) // PPU completed, PK pending
	env.mustStatus(env.startSubtest(attempt3, env.userCookie), http.StatusOK)  // PK last active
	env.expireAttempt(attempt3)
	env.mustError(env.answerStrings(attempt3, qPK1, []string{"A"}, env.userCookie), http.StatusConflict, "ATTEMPT_EXPIRED")
	if state := env.attemptState(attempt3); state.Status != "expired" || state.Score != 0 || state.SubmittedAt == nil {
		t.Fatalf("attempt3 final DB state mismatch: %+v", state)
	}
	history := env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts?tryout_id=%d&status=expired&per_page=100", tryoutID), nil, env.userCookie), http.StatusOK)
	historyBody := tryoutDecodeMap(t, history)
	if !stringsContainsAttempt(historyBody, attempt3, "expired", 0) || !stringsContainsAttempt(historyBody, attempt2, "expired", 16.67) {
		t.Fatalf("history lazy expiry missing attempts: %s", history.Body.String())
	}
	tryoutRequireNoKeyLeak(t, history.Body.String())
	final3 := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attempt3), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, final3["status"], "attempt3 GET status") != "expired" {
		t.Fatalf("attempt3 GET mismatch: %#v", final3)
	}
	assertNoFinalLeak("attempt 3 final", final3)
	// Paused attempt (between subtests) is resumable after list calls, no timer burning.
	attempt4, _ := env.startCreated(slug, env.userCookie)
	env.mustStatus(env.finishSubtest(attempt4, env.userCookie), http.StatusOK)
	_ = env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts", nil, env.userCookie), http.StatusOK)
	_ = env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK)
	_ = env.mustStatus(env.request(http.MethodGet, "/v1/user/attempts?status=in_progress&per_page=100", nil, env.userCookie), http.StatusOK)
	if state := env.attemptState(attempt4); state.Status != "in_progress" {
		t.Fatalf("paused attempt should remain in_progress after list lazy expiry: %+v", state)
	}
	states4 := env.subtestStates(attempt4)
	if states4[1].Status != "pending" || states4[1].StartedAt != nil || states4[1].ExpiresAt != nil {
		t.Fatalf("paused attempt timer burned: %+v", states4)
	}
	resumedPaused := tryoutDecodeMap(t, env.mustStatus(env.start(slug, env.userCookie), http.StatusOK))
	if tryoutInt(t, resumedPaused["id"], "resumed paused id") != attempt4 || tryoutStr(t, resumedPaused["status"], "resumed paused status") != "in_progress" ||
		resumedPaused["current_subtest"] != nil {
		t.Fatalf("resume paused attempt mismatch: %#v", resumedPaused)
	}

	// --- Attempt 4: expiry via Finish endpoint. ---
	env.mustStatus(env.startSubtest(attempt4, env.userCookie), http.StatusOK) // PPU active
	env.expireAttempt(attempt4)
	expiredFinish := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt4, env.userCookie), http.StatusOK))
	if tryoutStr(t, expiredFinish["status"], "expired finish status") != "in_progress" || expiredFinish["current_subtest"] != nil ||
		tryoutStr(t, attemptSubtestByName(t, expiredFinish, "PU")["status"], "PU completed via finish") != "completed" ||
		tryoutStr(t, attemptSubtestByName(t, expiredFinish, "PPU")["status"], "PPU expired via finish") != "expired" ||
		tryoutStr(t, attemptSubtestByName(t, expiredFinish, "PK")["status"], "PK pending via finish") != "pending" {
		t.Fatalf("finish lazy expiry mismatch: %#v", expiredFinish)
	}
	env.mustStatus(env.startSubtest(attempt4, env.userCookie), http.StatusOK) // PK last active
	env.expireAttempt(attempt4)
	lastExpired := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt4, env.userCookie), http.StatusOK))
	if tryoutStr(t, lastExpired["status"], "last expired status") != "expired" || !tryoutApproxValue(t, lastExpired["score"], 0) {
		t.Fatalf("last expired finish mismatch: %#v", lastExpired)
	}
	assertNoFinalLeak("attempt 4 final", lastExpired)
	// Repeated finish after final is idempotent 200.
	afterFinalFinish := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt4, env.userCookie), http.StatusOK))
	if tryoutStr(t, afterFinalFinish["status"], "final finish idempotent") != "expired" || !tryoutApproxValue(t, afterFinalFinish["score"], 0) {
		t.Fatalf("finish after final mismatch: %#v", afterFinalFinish)
	}
	// Start after final is rejected.
	env.mustError(env.startSubtest(attempt4, env.userCookie), http.StatusConflict, "ATTEMPT_FINAL")

	// --- Attempt 5: other-user isolation on all attempt/subtest endpoints. ---
	attempt5, _ := env.startCreated(slug, env.userCookie)
	other := env.otherCookie
	for _, cookie := range []*http.Cookie{other, env.adminCookie} {
		env.mustError(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attempt5), nil, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.answerStrings(attempt5, qPU1, []string{"A"}, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.finishSubtest(attempt5, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.startSubtest(attempt5, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.submit(attempt5, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/result", attempt5), nil, cookie), http.StatusNotFound, "NOT_FOUND")
		env.mustError(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attempt5), nil, cookie), http.StatusNotFound, "NOT_FOUND")
	}
	// Other user's own attempt list must not include attempt5.
	otherHistory := env.mustStatus(env.request(http.MethodGet, "/v1/user/attempts?per_page=100", nil, other), http.StatusOK)
	if containsNumber(otherHistory.Body.String(), attempt5) {
		t.Fatalf("other user history leaked attempt %d: %s", attempt5, otherHistory.Body.String())
	}
	env.mustStatus(env.finishSubtest(attempt5, env.userCookie), http.StatusOK) // PU completed, paused
	env.mustStatus(env.startSubtest(attempt5, env.userCookie), http.StatusOK)  // PPU
	env.mustStatus(env.finishSubtest(attempt5, env.userCookie), http.StatusOK) // PPU completed
	env.mustStatus(env.startSubtest(attempt5, env.userCookie), http.StatusOK)  // PK
	finished5 := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attempt5, env.userCookie), http.StatusOK))
	if tryoutStr(t, finished5["status"], "attempt5 final status") != "submitted" {
		t.Fatalf("attempt5 finalization mismatch: %#v", finished5)
	}

	// --- Attempt 6: concurrent start/finish/answer/start/finish race. ---
	attempt6, _ := env.startCreated(slug, env.userCookie)
	const concurrency = 8
	runConcurrent := func(label string, request func(index int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
		t.Helper()
		results := make([]*httptest.ResponseRecorder, concurrency)
		gate := make(chan struct{})
		var wg sync.WaitGroup
		for index := 0; index < concurrency; index++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				<-gate
				results[index] = request(index)
			}(index)
		}
		close(gate)
		wg.Wait()
		for index, result := range results {
			if result.Code != http.StatusOK {
				t.Fatalf("%s concurrent %d status=%d body=%s", label, index, result.Code, result.Body.String())
			}
		}
		return results
	}
	// Concurrent repeated start while PU active: all idempotent, same PU deadline, no reset.
	startResults := runConcurrent("start-active", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/start", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	firstPUExpires := ""
	for index, result := range startResults {
		body := tryoutDecodeMap(t, &tryoutResponse{ResponseRecorder: result})
		if tryoutStr(t, body["current_subtest"], "concurrent start current") != "PU" {
			t.Fatalf("concurrent start %d current=%v want PU", index, body["current_subtest"])
		}
		expires := tryoutStr(t, attemptSubtestByName(t, body, "PU")["expires_at"], "concurrent start expires")
		if firstPUExpires == "" {
			firstPUExpires = expires
		} else if expires != firstPUExpires {
			t.Fatalf("concurrent start reset timer: %s vs %s", expires, firstPUExpires)
		}
	}
	// Concurrent answers against active PU.
	runConcurrent("answers", func(index int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		qid, answer := qPU1, []string{"A"}
		if index%2 == 1 {
			qid, answer = qPU2, []string{"true"}
		}
		req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/v1/user/attempts/%d/answers/%d", attempt6, qid), strings.NewReader(fmt.Sprintf(`{"answer":["%s"]}`, answer[0])))
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	// Concurrent finish PU: exactly one completes; all responses paused/idempotent.
	finishPUResults := runConcurrent("finish-PU", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/finish", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	pausedEndedAt := ""
	for index, result := range finishPUResults {
		body := tryoutDecodeMap(t, &tryoutResponse{ResponseRecorder: result})
		if tryoutStr(t, body["status"], "finish PU status") != "in_progress" || body["current_subtest"] != nil {
			t.Fatalf("concurrent finish PU %d mismatch: %#v", index, body)
		}
		ended := tryoutStr(t, attemptSubtestByName(t, body, "PU")["ended_at"], "finish PU ended_at")
		if pausedEndedAt == "" {
			pausedEndedAt = ended
		} else if ended != pausedEndedAt {
			t.Fatalf("concurrent finish PU changed ended_at: %s vs %s", ended, pausedEndedAt)
		}
	}
	// Concurrent start PPU: exactly one starts; all see PPU active with same timer.
	startPPUResults := runConcurrent("start-PPU", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/start", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	firstPPUExpires := ""
	for index, result := range startPPUResults {
		body := tryoutDecodeMap(t, &tryoutResponse{ResponseRecorder: result})
		if tryoutStr(t, body["current_subtest"], "concurrent start PPU current") != "PPU" {
			t.Fatalf("concurrent start PPU %d current=%v want PPU", index, body["current_subtest"])
		}
		expires := tryoutStr(t, attemptSubtestByName(t, body, "PPU")["expires_at"], "concurrent start PPU expires")
		if firstPPUExpires == "" {
			firstPPUExpires = expires
		} else if expires != firstPPUExpires {
			t.Fatalf("concurrent start PPU reset timer: %s vs %s", expires, firstPPUExpires)
		}
	}
	// Answer active PPU question concurrently (idempotent upsert), then finish PPU → PK, then finish PK.
	runConcurrent("answer-PPU", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/v1/user/attempts/%d/answers/%d", attempt6, qPPU1), strings.NewReader(`{"answer":["A","C"]}`))
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	runConcurrent("finish-PPU", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/finish", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	runConcurrent("start-PK", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/start", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	// Finish PK concurrently: all final responses identical submitted score (PU 2/2, PPU 1/1, PK 0/1 => 66.67).
	finalResults := runConcurrent("finish-PK", func(int) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/user/attempts/%d/subtests/finish", attempt6), nil)
		req.AddCookie(env.userCookie)
		env.router.ServeHTTP(recorder, req)
		return recorder
	})
	for index, result := range finalResults {
		body := tryoutDecodeMap(t, &tryoutResponse{ResponseRecorder: result})
		if tryoutStr(t, body["status"], "concurrent final status") != "submitted" || !tryoutApproxValue(t, body["score"], 66.67) {
			t.Fatalf("concurrent final %d mismatch: %#v", index, body)
		}
		assertNoFinalLeak("concurrent final", body)
	}
	if state := env.attemptState(attempt6); state.Status != "submitted" || state.Score != 66.67 || state.SubmittedAt == nil {
		t.Fatalf("concurrent final DB state mismatch: %+v", state)
	}
	states6 := env.subtestStates(attempt6)
	if len(states6) != 3 || states6[0].Status != "completed" || states6[1].Status != "completed" || states6[2].Status != "completed" {
		t.Fatalf("concurrent final subtests mismatch: %+v", states6)
	}
	var inProgressSubtests int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM attempt_subtests WHERE attempt_id = $1 AND status = 'in_progress'`, attempt6).Scan(&inProgressSubtests); err != nil || inProgressSubtests != 0 {
		t.Fatalf("in-progress subtests after final=%d err=%v", inProgressSubtests, err)
	}

	// Concurrent new attempt creation: exactly one 201, others 200 with same id.
	type startOutcome struct {
		status int
		body   []byte
	}
	outcomes := make([]startOutcome, concurrency)
	gate := make(chan struct{})
	var wg sync.WaitGroup
	for index := 0; index < concurrency; index++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/v1/user/tryouts/"+slug+"/attempts", nil)
			req.AddCookie(env.userCookie)
			recorder := httptest.NewRecorder()
			<-gate
			env.router.ServeHTTP(recorder, req)
			outcomes[index] = startOutcome{status: recorder.Code, body: append([]byte(nil), recorder.Body.Bytes()...)}
		}(index)
	}
	close(gate)
	wg.Wait()
	createdCount := 0
	var winnerID int64
	for index, outcome := range outcomes {
		if outcome.status == http.StatusCreated {
			createdCount++
		} else if outcome.status != http.StatusOK {
			t.Fatalf("concurrent start %d status=%d body=%s", index, outcome.status, outcome.body)
		}
		var body map[string]any
		if err := json.Unmarshal(outcome.body, &body); err != nil {
			t.Fatalf("decode concurrent start %d: %v", index, err)
		}
		id := tryoutInt(t, body["id"], "concurrent attempt id")
		if winnerID == 0 {
			winnerID = id
		} else if id != winnerID {
			t.Fatalf("concurrent start returned different ids: %d vs %d", id, winnerID)
		}
		if body["expires_at"] != nil || tryoutStr(t, body["current_subtest"], "concurrent new current") != "PU" {
			t.Fatalf("concurrent new attempt body mismatch: %#v", body)
		}
	}
	if createdCount != 1 {
		t.Fatalf("concurrent start 201 count=%d, want 1", createdCount)
	}
	var inProgress int
	if err := env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM tryout_attempts
		WHERE user_id = $1 AND tryout_id = $2 AND status = 'in_progress'`, env.userID, tryoutID).Scan(&inProgress); err != nil || inProgress != 1 {
		t.Fatalf("in-progress attempts after concurrent start=%d err=%v want 1", inProgress, err)
	}
}

func tryoutSubtestString(t *testing.T, body map[string]any, name, field string) string {
	t.Helper()
	return tryoutStr(t, attemptSubtestByName(t, body, name)[field], name+" "+field)
}

func stringsContainsAttempt(body map[string]any, id int64, status string, score float64) bool {
	rawData, ok := body["data"].([]any)
	if !ok {
		return false
	}
	for _, raw := range rawData {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		entryID, _ := entry["id"].(float64)
		entryStatus, _ := entry["status"].(string)
		entryScore, _ := entry["score"].(float64)
		if int64(entryID) == id && entryStatus == status && entryScore > score-0.0001 && entryScore < score+0.0001 {
			return true
		}
	}
	return false
}

func historyItemByID(t *testing.T, body map[string]any, id int64) map[string]any {
	t.Helper()
	rawData, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("history data is not an array: %#v", body["data"])
	}
	for _, raw := range rawData {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		entryID, _ := entry["id"].(float64)
		if int64(entryID) == id {
			return entry
		}
	}
	return nil
}
