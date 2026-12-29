package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAttemptAnswerValidationAndScoringShapes(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("answers", true, 5)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 2}, subtestSpec{"PPU", 3})
	qSingle := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-ans-single",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	qMulti := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-ans-multi",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "C", "is_correct": true, "order_index": 2},
		},
	})
	qTF := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-ans-tf", "short_answer": "true",
	})
	qText := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "short_text", "stem": env.prefix + "-ans-text", "short_answer": "New York",
	})

	env.publish(tryoutID)
	attemptID, startBody := env.startCreated(slug, env.userCookie)
	if tryoutStr(t, startBody["current_subtest"], "start current_subtest") != "PU" {
		t.Fatalf("start current_subtest=%v, want PU", startBody["current_subtest"])
	}
	if got := attemptQuestionIDs(t, startBody); fmt.Sprint(got) != fmt.Sprint([]int64{qSingle, qTF}) {
		t.Fatalf("start questions=%v, want only PU [%d %d]", got, qSingle, qTF)
	}
	answerPath := func(questionID int64) string {
		return fmt.Sprintf("/v1/user/attempts/%d/answers/%d", attemptID, questionID)
	}

	// Strict request-body contract: malformed JSON, non-objects, extra fields,
	// wrong element types and length limits all return 422 before the usecase.
	strictInvalid := []string{
		``,
		`null`,
		`[]`,
		`"A"`,
		`{`,
		`{"answer":null}`,
		`{"answer":"A"}`,
		`{"answer":[1]}`,
		`{"answer":[null]}`,
		`{"answer":["A"],"extra":true}`,
		`{"answer":["A"]} {"answer":["B"]}`,
		`{"answer":["` + strings.Repeat("x", 201) + `"]}`,
		`{"answer":["A","B","C","D","E","F","G","H","I","J","K"]}`,
		`{}`,
	}
	for index, raw := range strictInvalid {
		response := env.request(http.MethodPatch, answerPath(qSingle), raw, env.userCookie)
		env.mustStatus(response, http.StatusUnprocessableEntity)
		if !strings.Contains(response.Body.String(), `"code":"VALIDATION_ERROR"`) {
			t.Fatalf("strict invalid body %d status=%d body=%s, want VALIDATION_ERROR", index, response.Code, response.Body.String())
		}
	}

	// Type-specific answer validation (422) and non-mutation on rejection for
	// the active PU subtest.
	type invalidAnswer struct {
		name       string
		questionID int64
		answer     []string
	}
	invalidPUAnswers := []invalidAnswer{
		{"single/empty", qSingle, []string{}},
		{"single/two", qSingle, []string{"A", "B"}},
		{"single/unknown", qSingle, []string{"C"}},
		{"single/lowercase", qSingle, []string{"a"}},
		{"single/whitespace", qSingle, []string{" A "}},
		{"true_false/empty", qTF, []string{}},
		{"true_false/uppercase", qTF, []string{"TRUE"}},
		{"true_false/whitespace", qTF, []string{" true "}},
		{"true_false/two", qTF, []string{"true", "false"}},
		{"true_false/numeric", qTF, []string{"1"}},
	}
	for _, test := range invalidPUAnswers {
		response := env.answerStrings(attemptID, test.questionID, test.answer, env.userCookie)
		env.mustError(response, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	// Unknown snapshot question and attempt ownership are 404, not validation errors.
	env.mustError(env.answerStrings(attemptID, 9223372036854775807, []string{"A"}, env.userCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.answerStrings(attemptID, qSingle, []string{"A"}, env.otherCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.answerStrings(attemptID, qSingle, []string{"A"}, env.adminCookie), http.StatusNotFound, "NOT_FOUND")

	// Valid shape accepted only for active PU questions; PPU questions remain
	// inaccessible until their subtest is explicitly started.
	for _, save := range []struct {
		questionID int64
		answer     []string
	}{
		{qSingle, []string{"A"}},
		{qTF, []string{"true"}},
	} {
		saved := env.mustStatus(env.answerStrings(attemptID, save.questionID, save.answer, env.userCookie), http.StatusOK)
		body := tryoutDecodeMap(t, saved)
		if tryoutStr(t, body["status"], "status") != "in_progress" || tryoutStr(t, body["current_subtest"], "saved current_subtest") != "PU" ||
			body["expires_at"] != nil || body["subtest_expires_at"] == nil {
			t.Fatalf("answer response sync mismatch: %#v", body)
		}
		tryoutRequireNoKeyLeak(t, saved.Body.String())
	}
	env.mustError(env.answerStrings(attemptID, qMulti, []string{"A", "C"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qText, []string{"New York"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	// Re-save and overwrite single choice with the wrong option while PU is active;
	// scoring must use the final save before the subtest completes.
	env.mustStatus(env.answerStrings(attemptID, qSingle, []string{"B"}, env.userCookie), http.StatusOK)
	var count int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM attempt_answers WHERE attempt_id = $1`, attemptID).Scan(&count); err != nil {
		t.Fatalf("count answers after PU saves: %v", err)
	}
	if count != 2 {
		t.Fatalf("PU active saved %d answers, want 2 (PPU must be untouched)", count)
	}

	// Finish PU early; during pause no subtest is active and answers are hidden.
	paused := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, paused["status"], "paused status") != "in_progress" || paused["current_subtest"] != nil ||
		len(tryoutArr(t, paused["questions"], "paused questions")) != 0 || len(tryoutArr(t, paused["answers"], "paused answers")) != 0 {
		t.Fatalf("paused state mismatch: %#v", paused)
	}
	env.mustError(env.answerStrings(attemptID, qMulti, []string{"A", "C"}, env.userCookie), http.StatusConflict, "NO_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qSingle, []string{"A"}, env.userCookie), http.StatusConflict, "NO_ACTIVE_SUBTEST")
	env.mustError(env.submit(attemptID, env.userCookie), http.StatusConflict, "ATTEMPT_INCOMPLETE")

	// Start PPU explicitly: only PPU questions/answers are exposed and past
	// subtest answers are rejected without overwriting.
	activePPU := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, activePPU["current_subtest"], "PPU current_subtest") != "PPU" {
		t.Fatalf("PPU current_subtest=%v, want PPU", activePPU["current_subtest"])
	}
	if got := attemptQuestionIDs(t, activePPU); fmt.Sprint(got) != fmt.Sprint([]int64{qMulti, qText}) {
		t.Fatalf("PPU questions=%v, want [%d %d]", got, qMulti, qText)
	}
	if len(tryoutArr(t, activePPU["answers"], "PPU start answers")) != 0 {
		t.Fatalf("new subtest must not expose previous subtest answers: %#v", activePPU["answers"])
	}
	env.mustError(env.answerStrings(attemptID, qSingle, []string{"A"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qTF, []string{"false"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")

	invalidPPUAnswers := []invalidAnswer{
		{"multi/duplicate", qMulti, []string{"A", "A"}},
		{"multi/unknown", qMulti, []string{"A", "Z"}},
		{"multi/lowercase", qMulti, []string{"a"}},
		{"short_text/empty-array", qText, []string{}},
		{"short_text/two", qText, []string{"New", "York"}},
	}
	for _, test := range invalidPPUAnswers {
		response := env.answerStrings(attemptID, test.questionID, test.answer, env.userCookie)
		env.mustError(response, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM attempt_answers WHERE attempt_id = $1`, attemptID).Scan(&count); err != nil {
		t.Fatalf("count answers after PPU rejected saves: %v", err)
	}
	if count != 2 {
		t.Fatalf("invalid PPU saves persisted answers: count=%d want 2", count)
	}
	for _, save := range []struct {
		questionID int64
		answer     []string
	}{
		{qMulti, []string{"A", "C"}},
		{qMulti, []string{"C", "A"}},
		{qText, []string{"  NEW\tYork  "}},
	} {
		saved := env.mustStatus(env.answerStrings(attemptID, save.questionID, save.answer, env.userCookie), http.StatusOK)
		body := tryoutDecodeMap(t, saved)
		if tryoutStr(t, body["status"], "status") != "in_progress" || tryoutStr(t, body["current_subtest"], "PPU saved current") != "PPU" {
			t.Fatalf("PPU answer response mismatch: %#v", body)
		}
		tryoutRequireNoKeyLeak(t, saved.Body.String())
	}

	// Multi-choice [] clears the answer, is accepted only for multi_choice and remains stored.
	env.mustStatus(env.answerStrings(attemptID, qMulti, []string{}, env.userCookie), http.StatusOK)
	var cleared string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT answer::text FROM attempt_answers WHERE attempt_id = $1 AND question_id = $2`, attemptID, qMulti).Scan(&cleared); err != nil {
		t.Fatalf("load cleared multi answer: %v", err)
	}
	if cleared != "[]" {
		t.Fatalf("cleared multi answer stored as %s, want []", cleared)
	}
	// Re-save multi choice and verify stored text answer stays raw.
	env.mustStatus(env.answerStrings(attemptID, qMulti, []string{"A", "C"}, env.userCookie), http.StatusOK)
	var storedText string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT answer::text FROM attempt_answers WHERE attempt_id = $1 AND question_id = $2`, attemptID, qText).Scan(&storedText); err != nil {
		t.Fatalf("load short text answer: %v", err)
	}
	if storedText != `["  NEW\tYork  "]` {
		t.Fatalf("short text raw answer stored as %s", storedText)
	}
	if err := env.pool.QueryRow(context.Background(), `
		SELECT count(*) FROM attempt_answers
		WHERE attempt_id = $1 AND (is_correct IS NOT NULL OR score IS NOT NULL)`, attemptID).Scan(&count); err != nil {
		t.Fatalf("check in-progress answer grading: %v", err)
	}
	if count != 0 {
		t.Fatalf("in-progress attempt has %d graded answers, want 0", count)
	}

	// Submit before the last subtest finishes cannot bypass the subtest flow.
	env.mustError(env.submit(attemptID, env.userCookie), http.StatusConflict, "ATTEMPT_INCOMPLETE")
	// Finishing the final subtest finalizes the attempt with all snapshot answers scored.
	finishedFinal := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, finishedFinal["status"], "final finish status") != "submitted" || !tryoutApproxValue(t, finishedFinal["score"], 75) ||
		tryoutInt(t, finishedFinal["correct_count"], "final finish correct") != 3 || tryoutInt(t, finishedFinal["total_questions"], "final finish total") != 4 ||
		len(tryoutArr(t, finishedFinal["questions"], "final finish questions")) != 0 || len(tryoutArr(t, finishedFinal["answers"], "final finish answers")) != 0 {
		t.Fatalf("final finish mismatch: %#v", finishedFinal)
	}
	submit := env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK)
	result := tryoutDecodeMap(t, submit)
	// PU: one of two correct (TF; single overwritten to wrong B), PPU: two of two correct (multi + normalized text) => 75.
	if tryoutStr(t, result["status"], "status") != "submitted" || !tryoutApproxValue(t, result["score"], 75) ||
		tryoutInt(t, result["correct_count"], "correct_count") != 3 || tryoutInt(t, result["total_questions"], "total_questions") != 4 {
		t.Fatalf("answer-shape scoring mismatch: %#v", result)
	}
	review := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusOK))
	byID := map[int64]map[string]any{}
	for _, raw := range tryoutArr(t, review["items"], "review items") {
		item := tryoutObj(t, raw, "review item")
		byID[tryoutInt(t, item["question_id"], "question_id")] = item
	}
	if item := byID[qSingle]; tryoutBool(t, item["is_correct"], "single correct") ||
		fmt.Sprint(tryoutArr(t, item["user_answer"], "single user_answer")) != "[B]" {
		t.Fatalf("single choice final answer/review mismatch: %#v", item)
	}
	if item := byID[qMulti]; !tryoutBool(t, item["is_correct"], "multi correct") ||
		fmt.Sprint(tryoutArr(t, item["user_answer"], "multi user_answer")) != "[A C]" {
		t.Fatalf("multi choice final answer/review mismatch: %#v", item)
	}
	if item := byID[qTF]; !tryoutBool(t, item["is_correct"], "tf correct") {
		t.Fatalf("true_false final answer/review mismatch: %#v", item)
	}
	if item := byID[qText]; !tryoutBool(t, item["is_correct"], "text correct") {
		t.Fatalf("short_text normalized final answer/review mismatch: %#v", item)
	}

	type answerGrade struct {
		correct bool
		score   float64
	}
	expectedGrades := map[int64]answerGrade{
		qSingle: {false, 0},
		qMulti:  {true, 1},
		qTF:     {true, 1},
		qText:   {true, 1},
	}
	rows, err := env.pool.Query(context.Background(), `
		SELECT question_id, is_correct, score FROM attempt_answers WHERE attempt_id = $1`, attemptID)
	if err != nil {
		t.Fatalf("query graded answers: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var questionID int64
		var grade answerGrade
		if err := rows.Scan(&questionID, &grade.correct, &grade.score); err != nil {
			t.Fatalf("scan graded answer: %v", err)
		}
		want, exists := expectedGrades[questionID]
		if !exists || grade != want {
			t.Fatalf("graded answer %d=%+v, want %+v", questionID, grade, want)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("graded answer rows: %v", err)
	}
	// Ensure stored restored multi answer is actually the restored set.
	var multiStored []byte
	if err := env.pool.QueryRow(context.Background(), `
		SELECT answer FROM attempt_answers WHERE attempt_id = $1 AND question_id = $2`, attemptID, qMulti).Scan(&multiStored); err != nil {
		t.Fatalf("load restored multi answer: %v", err)
	}
	var multiAnswer []string
	if err := json.Unmarshal(multiStored, &multiAnswer); err != nil || fmt.Sprint(multiAnswer) != "[A C]" {
		t.Fatalf("restored multi answer=%s err=%v, want [A C]", multiStored, err)
	}
}
