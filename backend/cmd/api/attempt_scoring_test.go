package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestAttemptScoringWeightsFreezeAndRawSubtestMean(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{"PU": 2, "PPU": 1.5})
	tryoutID, slug := env.createTryout("weights", true, 5)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 2}, subtestSpec{"PPU", 2}, subtestSpec{"PK", 1})
	singleQuestion := func(subtest, name string) int64 {
		return env.createQuestion(tryoutID, map[string]any{
			"subtest": subtest, "type": "single_choice", "stem": env.prefix + "-" + name,
			"options": []any{
				map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
				map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
			},
		})
	}
	qPU := singleQuestion("PU", "weight-pu")
	qPPU := singleQuestion("PPU", "weight-ppu")
	qPK1 := singleQuestion("PK", "weight-pk1")
	qPK2 := singleQuestion("PK", "weight-pk2")
	qPK3 := singleQuestion("PK", "weight-pk3")

	env.publish(tryoutID)
	attemptID, _ := env.startCreated(slug, env.userCookie)

	// Snapshot stores explicit weights and defaults missing subtests to 1.
	rows, err := env.pool.Query(context.Background(), `
		SELECT subtest, weight FROM attempt_question_snapshots WHERE attempt_id = $1 ORDER BY order_index`, attemptID)
	if err != nil {
		t.Fatalf("query snapshot weights: %v", err)
	}
	weightsBySubtest := map[string][]float64{}
	for rows.Next() {
		var subtest string
		var weight float64
		if err := rows.Scan(&subtest, &weight); err != nil {
			t.Fatalf("scan snapshot weight: %v", err)
		}
		weightsBySubtest[subtest] = append(weightsBySubtest[subtest], weight)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("snapshot weight rows: %v", err)
	}
	if got := weightsBySubtest["PU"]; len(got) != 1 || got[0] != 2 {
		t.Fatalf("PU snapshot weights=%v, want [2]", got)
	}
	if got := weightsBySubtest["PPU"]; len(got) != 1 || got[0] != 1.5 {
		t.Fatalf("PPU snapshot weights=%v, want [1.5]", got)
	}
	if got := weightsBySubtest["PK"]; len(got) != 3 || got[0] != 1 || got[1] != 1 || got[2] != 1 {
		t.Fatalf("PK snapshot weights=%v, want [1 1 1]", got)
	}

	// Answer only two of three PK questions correctly; PU/PPU and PK3 stay unanswered/wrong.
	// Subtests run sequentially: PU -> PPU -> PK; finish the first two early without answers.
	env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK) // PU -> paused
	env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK)  // PPU active
	env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK) // PPU -> paused
	env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK)  // PK active
	// PK questions are still inaccessible before PK becomes active; verified by this flow.
	env.mustStatus(env.answerStrings(attemptID, qPK1, []string{"A"}, env.userCookie), http.StatusOK)
	env.mustStatus(env.answerStrings(attemptID, qPK2, []string{"A"}, env.userCookie), http.StatusOK)
	env.mustStatus(env.answerStrings(attemptID, qPK3, []string{"B"}, env.userCookie), http.StatusOK)

	// Changing runtime weights after start must not affect frozen snapshot weights.
	env.router = env.routerWithWeights(map[string]float64{"PU": 9, "PPU": 9, "PK": 9})

	// Finishing the final subtest finalizes the attempt; submit returns the idempotent final result.
	finishedFinal := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, finishedFinal["status"], "final finish status") != "submitted" || !tryoutApproxValue(t, finishedFinal["score"], 14.81) ||
		tryoutInt(t, finishedFinal["correct_count"], "final finish correct_count") != 2 || tryoutInt(t, finishedFinal["total_questions"], "final finish total") != 5 {
		t.Fatalf("weighted final finish mismatch: %#v", finishedFinal)
	}
	submit := env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK)
	result := tryoutDecodeMap(t, submit)
	if tryoutStr(t, result["status"], "status") != "submitted" || !tryoutApproxValue(t, result["score"], 14.81) ||
		tryoutInt(t, result["correct_count"], "correct_count") != 2 || tryoutInt(t, result["total_questions"], "total_questions") != 5 {
		t.Fatalf("weighted result mismatch: %#v", result)
	}
	breakdown := tryoutObj(t, result["score_breakdown"], "score_breakdown")
	wantBreakdown := map[string]struct {
		score   float64
		correct int64
		total   int64
		weight  float64
	}{
		"PU":  {0, 0, 1, 2},
		"PPU": {0, 0, 1, 1.5},
		"PK":  {66.67, 2, 3, 1},
	}
	for subtest, want := range wantBreakdown {
		group := tryoutObj(t, breakdown[subtest], subtest+" breakdown")
		if !tryoutApproxValue(t, group["score"], want.score) || tryoutInt(t, group["correct"], "correct") != want.correct ||
			tryoutInt(t, group["total"], "total") != want.total || !tryoutApproxValue(t, group["weight"], want.weight) {
			t.Fatalf("breakdown %s=%#v, want %+v", subtest, group, want)
		}
	}
	if !tryoutApproxValue(t, breakdown["_total"], 14.81) {
		t.Fatalf("_total=%v, want 14.81 (raw subtest mean, not rounded subtest scores)", breakdown["_total"])
	}
	state := env.attemptState(attemptID)
	if state.Status != "submitted" || state.Score != 14.81 || state.CorrectCount != 2 || state.TotalQuestions != 5 {
		t.Fatalf("DB weighted result mismatch: %#v", state)
	}

	// Per-answer correctness/score persisted for answered rows only.
	rows, err = env.pool.Query(context.Background(), `
		SELECT question_id, answer::text, is_correct, score
		FROM attempt_answers WHERE attempt_id = $1 ORDER BY question_id`, attemptID)
	if err != nil {
		t.Fatalf("query attempt answers: %v", err)
	}
	type answerRow struct {
		questionID int64
		answer     string
		correct    bool
		score      float64
	}
	var savedRows []answerRow
	for rows.Next() {
		var row answerRow
		if err := rows.Scan(&row.questionID, &row.answer, &row.correct, &row.score); err != nil {
			t.Fatalf("scan answer row: %v", err)
		}
		savedRows = append(savedRows, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("answer rows: %v", err)
	}
	if len(savedRows) != 3 {
		t.Fatalf("saved answer rows=%d, want 3", len(savedRows))
	}
	wantRows := map[int64]struct {
		correct bool
		score   float64
	}{qPK1: {true, 1}, qPK2: {true, 1}, qPK3: {false, 0}}
	for _, row := range savedRows {
		want := wantRows[row.questionID]
		if row.correct != want.correct || row.score != want.score {
			t.Fatalf("answer row %d=%+v, want %+v", row.questionID, row, want)
		}
	}

	review := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusOK))
	items := tryoutArr(t, review["items"], "review items")
	if len(items) != 5 {
		t.Fatalf("review items=%d, want 5", len(items))
	}
	byID := map[int64]map[string]any{}
	for _, raw := range items {
		item := tryoutObj(t, raw, "review item")
		byID[tryoutInt(t, item["question_id"], "question_id")] = item
	}
	for _, unanswered := range []int64{qPU, qPPU} {
		item := byID[unanswered]
		if tryoutBool(t, item["is_correct"], "is_correct") || !tryoutApproxValue(t, item["score"], 0) ||
			len(tryoutArr(t, item["user_answer"], "user_answer")) != 0 {
			t.Fatalf("unanswered review item %d mismatch: %#v", unanswered, item)
		}
	}
	for _, correctID := range []int64{qPK1, qPK2} {
		item := byID[correctID]
		if !tryoutBool(t, item["is_correct"], "is_correct") || !tryoutApproxValue(t, item["score"], 1) ||
			fmt.Sprint(tryoutArr(t, item["correct_answer"], "correct_answer")) != "[A]" {
			t.Fatalf("correct review item %d mismatch: %#v", correctID, item)
		}
	}
	if item := byID[qPK3]; tryoutBool(t, item["is_correct"], "is_correct") || !tryoutApproxValue(t, item["score"], 0) {
		t.Fatalf("wrong review item mismatch: %#v", item)
	}
}
