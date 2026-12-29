package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAttemptSnapshotAndTryoutAssociation(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})

	createDraft := env.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": env.prefix + "-main", "title": "Main tryout", "description": "desc", "is_free": true, "status": "draft",
	}, env.adminCookie)
	env.mustStatus(createDraft, http.StatusCreated)
	draftBody := tryoutDecodeMap(t, createDraft)
	tryoutID := tryoutInt(t, draftBody["id"], "tryout id")
	slug := tryoutStr(t, draftBody["slug"], "slug")
	if tryoutStr(t, draftBody["status"], "status") != "draft" || tryoutStr(t, draftBody["description"], "description") != "desc" ||
		tryoutInt(t, draftBody["duration_minutes"], "initial duration") != 0 {
		t.Fatalf("draft tryout mismatch: %#v", draftBody)
	}
	tryoutRequireGMT7(t, draftBody["created_at"], "tryout created_at")
	tryoutRequireGMT7(t, draftBody["updated_at"], "tryout updated_at")
	if synced := env.mustSetSubtests(tryoutID, subtestSpec{"PU", 1}, subtestSpec{"PPU", 1}); tryoutInt(t, synced["duration_minutes"], "synced duration") != 2 {
		t.Fatalf("tryout duration after subtest save=%v, want 2", synced["duration_minutes"])
	}

	qPU := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-pu-original",
		"explanation": "orig ex PU",
		"options": []any{
			map[string]any{"label": "A", "content": "orig A PU", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "orig B PU", "is_correct": false, "order_index": 1},
		},
	})
	qPPU := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-ppu-original",
		"explanation": "orig ex PPU",
		"options": []any{
			map[string]any{"label": "A", "content": "orig A PPU", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "orig B PPU", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "orig C PPU", "is_correct": true, "order_index": 2},
		},
	})
	qTF := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-tf-original", "short_answer": "true",
		"explanation": "orig ex TF",
	})
	qST := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "short_text", "stem": env.prefix + "-st-original", "short_answer": "New York",
		"explanation": "orig ex ST",
	})

	// IDs beyond 32-bit range must pass strict body validation and path parsing.
	const bigQuestionID int64 = 5000000000
	bigDraftID, _ := env.createTryout("big-draft", true, 1)
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO questions (id, tryout_id, order_index, subtest, type, stem, short_answer)
		VALUES ($1, $2, 0, 'PU', 'short_text', $3, 'big')`, bigQuestionID, bigDraftID, env.prefix+"-big"); err != nil {
		t.Fatalf("insert int64 question fixture: %v", err)
	}
	bigDetail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/tryouts/%d", bigDraftID), nil, env.adminCookie), http.StatusOK))
	bigQuestions := tryoutArr(t, bigDetail["questions"], "big questions")
	if len(bigQuestions) != 1 || tryoutInt(t, tryoutObj(t, bigQuestions[0], "big q")["id"], "big q id") != bigQuestionID ||
		tryoutInt(t, tryoutObj(t, bigQuestions[0], "big q")["order_index"], "big q order") != 0 {
		t.Fatalf("int64 question ownership failed: %s", bigDetail)
	}
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", bigQuestionID), nil, env.adminCookie), http.StatusNoContent)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", bigDraftID), nil, env.adminCookie), http.StatusNoContent)

	emptyPublished := env.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": env.prefix + "-empty-pub", "title": "Empty", "duration_minutes": 1, "is_free": true, "status": "published",
	}, env.adminCookie)
	env.mustStatus(emptyPublished, http.StatusUnprocessableEntity)

	// Reorder-only association: duplicate, unknown, non-positive, missing,
	// extra, and malformed bodies are rejected without mutating ownership.
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPU, qPU}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPU, 9223372036854775807}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{0}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPU}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPU, qPPU, qTF, qST, qPU}), http.StatusUnprocessableEntity)
	env.mustStatus(env.request(http.MethodPut, fmt.Sprintf("/v1/admin/tryouts/%d/questions", tryoutID), map[string]any{"question_ids": "x"}, env.adminCookie), http.StatusUnprocessableEntity)
	env.mustStatus(env.request(http.MethodPut, fmt.Sprintf("/v1/admin/tryouts/%d/questions", tryoutID), map[string]any{"question_ids": []int64{qPU}, "extra": true}, env.adminCookie), http.StatusUnprocessableEntity)

	ordered := env.mustStatus(env.putQuestions(tryoutID, []int64{qPPU, qPU, qTF, qST}), http.StatusOK)
	orderedQuestions := tryoutArr(t, tryoutDecodeMap(t, ordered)["questions"], "ordered questions")
	wantOrder := []int64{qPPU, qPU, qTF, qST}
	for index, wantID := range wantOrder {
		item := tryoutObj(t, orderedQuestions[index], "ordered question")
		if tryoutInt(t, item["id"], "id") != wantID || tryoutInt(t, item["order_index"], "order_index") != int64(index) ||
			tryoutStr(t, item["status"], "status") != "ready" {
			t.Fatalf("association order mismatch at %d: %#v", index, item)
		}
	}
	// Reorder-only PUT cannot drop questions or empty a non-empty draft tryout.
	env.mustStatus(env.putQuestions(tryoutID, []int64{}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPPU, qPU, qTF}), http.StatusUnprocessableEntity)
	adminDetail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), nil, env.adminCookie), http.StatusOK))
	if len(tryoutArr(t, adminDetail["questions"], "admin detail questions")) != 4 {
		t.Fatal("tryout association did not persist 4 questions")
	}

	// An empty draft accepts an empty permutation but cannot be published.
	emptyDraftID, _ := env.createTryout("empty-draft", true, 1)
	env.mustStatus(env.putQuestions(emptyDraftID, []int64{}), http.StatusOK)
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/tryouts/%d", emptyDraftID), map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity)
	unchangedDraft := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/tryouts/%d", emptyDraftID), nil, env.adminCookie), http.StatusOK))
	if tryoutStr(t, unchangedDraft["status"], "status") != "draft" {
		t.Fatal("failed publish changed empty draft status")
	}
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", emptyDraftID), nil, env.adminCookie), http.StatusNoContent)

	env.publish(tryoutID)
	// Published tryout cannot be emptied, duplicate IDs are rejected, and failed
	// reorders keep the old order.
	env.mustStatus(env.putQuestions(tryoutID, []int64{}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPU, qPU}), http.StatusUnprocessableEntity)
	env.mustStatus(env.putQuestions(tryoutID, []int64{qPPU, qPU, qTF}), http.StatusUnprocessableEntity)
	afterFailedReplace := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), nil, env.adminCookie), http.StatusOK))
	afterFailedQuestions := tryoutArr(t, afterFailedReplace["questions"], "questions after failed replace")
	if len(afterFailedQuestions) != 4 {
		t.Fatal("failed association replacement changed existing association")
	}
	for index, wantID := range wantOrder {
		item := tryoutObj(t, afterFailedQuestions[index], "question after failed reorder")
		if tryoutInt(t, item["id"], "id") != wantID {
			t.Fatalf("failed reorder mutated order at %d: %#v", index, item)
		}
	}

	// Delete rules: published tryout may remove a question while keeping at least
	// one ready question per subtest, but cannot remove the last question.
	deleteTryoutID, _ := env.createTryout("delete-rules", true, 1)
	env.mustSetSubtests(deleteTryoutID, subtestSpec{"PU", 1})
	qDelA := env.createQuestion(deleteTryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-del-a", "short_answer": "true",
	})
	qDelB := env.createQuestion(deleteTryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-del-b", "short_answer": "false",
	})
	env.publish(deleteTryoutID)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qDelA), nil, env.adminCookie), http.StatusNoContent)
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qDelB), nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", deleteTryoutID), nil, env.adminCookie), http.StatusNoContent)

	// Start attempt: immutable snapshot in submitted order, first subtest (PU)
	// becomes active immediately with timer = its duration + 30s grace. Attempt
	// has no global deadline (expires_at null) and only active subtest questions leak.
	attemptID, startBody := env.startCreated(slug, env.userCookie)
	if tryoutStr(t, startBody["status"], "status") != "in_progress" || tryoutInt(t, startBody["total_questions"], "total_questions") != 4 ||
		tryoutInt(t, startBody["duration_minutes"], "duration_minutes") != 2 ||
		tryoutStr(t, startBody["current_subtest"], "current_subtest") != "PU" || startBody["expires_at"] != nil {
		t.Fatalf("start attempt fields mismatch: %#v", startBody)
	}
	startedAt := tryoutRequireGMT7(t, startBody["started_at"], "started_at")
	serverTime := tryoutRequireGMT7(t, startBody["server_time"], "server_time")
	puSub := attemptSubtestByName(t, startBody, "PU")
	puStarted := tryoutRequireGMT7(t, puSub["started_at"], "PU started_at")
	puExpires := tryoutRequireGMT7(t, puSub["expires_at"], "PU expires_at")
	if !puStarted.Equal(startedAt) || puExpires.Sub(puStarted) != 90*time.Second {
		t.Fatalf("PU expires_at - started_at = %s, want exactly 90s (1m + 30s grace)", puExpires.Sub(puStarted))
	}
	if serverTime.Before(startedAt) || serverTime.After(puExpires) {
		t.Fatalf("server_time %s outside [%s, %s]", serverTime, startedAt, puExpires)
	}
	state := env.attemptState(attemptID)
	if state.ExpiresAt != nil {
		t.Fatalf("subtest attempt DB expires_at=%v, want NULL", state.ExpiresAt)
	}
	puStates := env.subtestStates(attemptID)
	if len(puStates) != 2 || puStates[0].Status != "in_progress" || puStates[1].Status != "pending" ||
		puStates[0].ExpiresAt == nil || puStates[0].ExpiresAt.Sub(*puStates[0].StartedAt) != 90*time.Second {
		t.Fatalf("DB subtest snapshot mismatch: %+v", puStates)
	}
	tryoutRequireNoKeyLeak(t, startBody["questions"].([]any)[0].(map[string]any)["stem"].(string))
	tryoutRequireNoKeyLeak(t, env.start(slug, env.userCookie).Body.String())
	startQuestions := tryoutArr(t, startBody["questions"], "start questions")
	if len(startQuestions) != 2 {
		t.Fatalf("start active subtest questions len=%d, want 2 (PU only): %#v", len(startQuestions), startQuestions)
	}
	// Snapshot order is [qPPU(0), qPU(1), qTF(2), qST(3)]; active PU exposes qPU,qTF with original order_index.
	activeWant := []struct {
		id    int64
		order int64
	}{{qPU, 1}, {qTF, 2}}
	for index, want := range activeWant {
		item := tryoutObj(t, startQuestions[index], "start question")
		if tryoutInt(t, item["id"], "question id") != want.id || tryoutInt(t, item["order_index"], "order_index") != want.order ||
			tryoutStr(t, item["subtest"], "question subtest") != "PU" {
			t.Fatalf("start active snapshot mismatch at %d: %#v", index, item)
		}
	}
	startQuestionByID := map[int64]map[string]any{}
	for _, raw := range startQuestions {
		item := tryoutObj(t, raw, "start question by id")
		startQuestionByID[tryoutInt(t, item["id"], "id")] = item
	}
	{
		item := startQuestionByID[qPU]
		options := tryoutArr(t, item["options"], "qPU options")
		if len(options) != 2 || tryoutStr(t, tryoutObj(t, options[0], "qPU A")["content"], "content") != "orig A PU" ||
			tryoutStr(t, tryoutObj(t, options[1], "qPU B")["content"], "content") != "orig B PU" {
			t.Fatalf("qPU snapshot options mismatch: %#v", options)
		}
		if item := startQuestionByID[qTF]; item["options"] != nil {
			t.Fatalf("non-choice question qTF options=%#v, want null", item["options"])
		}
	}
	// The second start returned the same in-progress attempt (200).
	resumeInitial := env.start(slug, env.userCookie)
	env.mustStatus(resumeInitial, http.StatusOK)
	if env.attemptIDFrom(resumeInitial) != attemptID {
		t.Fatal("second start did not return the active attempt")
	}

	// Mutate source questions, remove some from the published tryout, and add a
	// new one after snapshot creation. Existing snapshots must stay immutable.
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPU), map[string]any{
		"stem": env.prefix + "-pu-changed", "explanation": "changed ex",
		"options": []any{
			map[string]any{"label": "A", "content": "changed A", "is_correct": false, "order_index": 0},
			map[string]any{"label": "B", "content": "changed B", "is_correct": true, "order_index": 1},
		},
	}, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPPU), map[string]any{
		"explanation": "changed ex PPU",
		"options": []any{
			map[string]any{"label": "A", "content": "changed A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "changed B", "is_correct": true, "order_index": 1},
			map[string]any{"label": "C", "content": "changed C", "is_correct": false, "order_index": 2},
		},
	}, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qTF), map[string]any{"short_answer": "false"}, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qST), map[string]any{"short_answer": "London"}, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qPU), nil, env.adminCookie), http.StatusNoContent)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qPPU), nil, env.adminCookie), http.StatusNoContent)
	qNew := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "short_text", "stem": env.prefix + "-new-source", "short_answer": "new",
	})
	env.reorderQuestions(tryoutID, []int64{qNew, qST, qTF})

	// Active attempt keeps original snapshot and resumes even when tryout is unpublished.
	// The active PU subtest exposes only its own questions (qPU, qTF), never qPPU/qST.
	snapshotAfter := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK))
	snapshotQuestions := tryoutArr(t, snapshotAfter["questions"], "snapshot after source mutation")
	if len(snapshotQuestions) != 2 {
		t.Fatalf("active snapshot len=%d after source mutation, want 2 (PU only)", len(snapshotQuestions))
	}
	activeWantAfter := []struct {
		id    int64
		order int64
	}{{qPU, 1}, {qTF, 2}}
	for index, want := range activeWantAfter {
		item := tryoutObj(t, snapshotQuestions[index], "snapshot question")
		if tryoutInt(t, item["id"], "id") != want.id || tryoutInt(t, item["order_index"], "order_index") != want.order {
			t.Fatalf("snapshot question order changed at %d: %#v", index, item)
		}
	}
	puIndex := 0
	if tryoutStr(t, tryoutObj(t, snapshotQuestions[puIndex], "snapshot qPU")["stem"], "stem") != env.prefix+"-pu-original" {
		t.Fatal("snapshot stem changed after source update")
	}
	puOptions := tryoutArr(t, tryoutObj(t, snapshotQuestions[puIndex], "snapshot qPU")["options"], "snapshot qPU options")
	if tryoutStr(t, tryoutObj(t, puOptions[0], "snapshot qPU A")["content"], "content") != "orig A PU" ||
		tryoutStr(t, tryoutObj(t, puOptions[1], "snapshot qPU B")["content"], "content") != "orig B PU" {
		t.Fatal("snapshot options changed after source update")
	}
	var snapStem string
	var snapOptions []byte
	var snapWeight float64
	if err := env.pool.QueryRow(context.Background(), `
		SELECT stem, options, weight FROM attempt_question_snapshots
		WHERE attempt_id = $1 AND question_id = $2`, attemptID, qPU).Scan(&snapStem, &snapOptions, &snapWeight); err != nil {
		t.Fatalf("load qPU snapshot: %v", err)
	}
	if snapStem != env.prefix+"-pu-original" || snapWeight != 1 {
		t.Fatalf("DB snapshot qPU stem/weight mismatch: stem=%q weight=%v", snapStem, snapWeight)
	}
	var snapOptionList []struct {
		ID        int64  `json:"id"`
		Label     string `json:"label"`
		Content   string `json:"content"`
		IsCorrect bool   `json:"is_correct"`
		Order     int    `json:"order_index"`
	}
	if err := json.Unmarshal(snapOptions, &snapOptionList); err != nil || len(snapOptionList) != 2 ||
		snapOptionList[0].Content != "orig A PU" || !snapOptionList[0].IsCorrect || snapOptionList[1].IsCorrect {
		t.Fatalf("DB snapshot qPU options mismatch: %s err=%v", snapOptions, err)
	}

	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), map[string]any{"status": "draft"}, env.adminCookie), http.StatusOK)
	unpublishedResume := env.start(slug, env.userCookie)
	env.mustStatus(unpublishedResume, http.StatusOK)
	unpublishedResumeBody := tryoutDecodeMap(t, unpublishedResume)
	if env.attemptIDFrom(unpublishedResume) != attemptID || len(tryoutArr(t, unpublishedResumeBody["questions"], "unpublished questions")) != 2 ||
		tryoutStr(t, unpublishedResumeBody["current_subtest"], "unpublished current") != "PU" {
		t.Fatal("active attempt was not resumed from snapshot after unpublish")
	}
	env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusNotFound)
	// Publishing again requires all subtests to keep at least one ready question:
	// qNew+qST cover PPU and qTF covers PU.
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), map[string]any{"status": "published"}, env.adminCookie), http.StatusOK)

	// Autosave against snapshot-only questions (source already deleted) for the
	// active PU subtest; PPU questions (qPPU/qST) are rejected until PPU starts.
	for _, save := range []struct {
		questionID int64
		answer     []string
	}{
		{qPU, []string{"A"}},
		{qTF, []string{"true"}},
	} {
		saved := env.mustStatus(env.answerStrings(attemptID, save.questionID, save.answer, env.userCookie), http.StatusOK)
		savedBody := tryoutDecodeMap(t, saved)
		if tryoutInt(t, savedBody["question_id"], "question_id") != save.questionID || tryoutStr(t, savedBody["status"], "status") != "in_progress" ||
			tryoutStr(t, savedBody["current_subtest"], "saved current_subtest") != "PU" || savedBody["expires_at"] != nil {
			t.Fatalf("answer save mismatch: %#v", savedBody)
		}
		for _, field := range []string{"answered_at", "updated_at", "server_time"} {
			tryoutRequireGMT7(t, savedBody[field], "answer "+field)
		}
		if parsed := tryoutRequireGMT7(t, savedBody["subtest_expires_at"], "answer subtest_expires_at"); !parsed.Equal(puExpires) {
			t.Fatalf("answer subtest_expires_at=%s, want %s", parsed, puExpires)
		}
		tryoutRequireNoKeyLeak(t, saved.Body.String())
	}
	env.mustError(env.answerStrings(attemptID, qPPU, []string{"A", "C"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qST, []string{"  new   york  "}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")

	// Finish PU early, then start PPU explicitly and save its snapshot answers.
	pausedSnapshot := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, pausedSnapshot["status"], "paused snapshot status") != "in_progress" || pausedSnapshot["current_subtest"] != nil ||
		len(tryoutArr(t, pausedSnapshot["questions"], "paused snapshot questions")) != 0 || len(tryoutArr(t, pausedSnapshot["answers"], "paused snapshot answers")) != 0 {
		t.Fatalf("paused snapshot state mismatch: %#v", pausedSnapshot)
	}
	startedPPU := tryoutDecodeMap(t, env.mustStatus(env.startSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, startedPPU["current_subtest"], "started snapshot PPU current") != "PPU" {
		t.Fatalf("expected PPU active, got %#v", startedPPU["current_subtest"])
	}
	ppuStartedSub := attemptSubtestByName(t, startedPPU, "PPU")
	ppuExpires := tryoutRequireGMT7(t, ppuStartedSub["expires_at"], "snapshot PPU expires_at")
	for _, save := range []struct {
		questionID int64
		answer     []string
	}{
		{qPPU, []string{"A", "C"}},
		{qST, []string{"  new   york  "}},
	} {
		saved := env.mustStatus(env.answerStrings(attemptID, save.questionID, save.answer, env.userCookie), http.StatusOK)
		savedBody := tryoutDecodeMap(t, saved)
		if tryoutInt(t, savedBody["question_id"], "question_id") != save.questionID || tryoutStr(t, savedBody["status"], "status") != "in_progress" ||
			tryoutStr(t, savedBody["current_subtest"], "saved PPU current") != "PPU" || savedBody["expires_at"] != nil {
			t.Fatalf("PPU answer save mismatch: %#v", savedBody)
		}
		if parsed := tryoutRequireGMT7(t, savedBody["subtest_expires_at"], "PPU answer subtest_expires_at"); !parsed.Equal(ppuExpires) {
			t.Fatalf("PPU answer subtest_expires_at=%s, want %s", parsed, ppuExpires)
		}
		tryoutRequireNoKeyLeak(t, saved.Body.String())
	}
	// Resume state returns only the active PPU snapshot questions and their saved
	// answers, never PU questions/answers and never without keys.
	activeResume := env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, activeResume.Body.String())
	activeBody := tryoutDecodeMap(t, activeResume)
	if tryoutStr(t, activeBody["status"], "status") != "in_progress" || tryoutStr(t, activeBody["current_subtest"], "active current_subtest") != "PPU" ||
		len(tryoutArr(t, activeBody["questions"], "resume questions")) != 2 {
		t.Fatalf("active resume state mismatch: %#v", activeBody)
	}
	if got := attemptQuestionIDs(t, activeBody); fmt.Sprint(got) != fmt.Sprint([]int64{qPPU, qST}) {
		t.Fatalf("active resume questions=%v, want PPU [%d %d]", got, qPPU, qST)
	}
	resumedAnswers := tryoutArr(t, activeBody["answers"], "resume answers")
	if len(resumedAnswers) != 2 {
		t.Fatalf("active resume answers len=%d, want 2 (active PPU only)", len(resumedAnswers))
	}
	wantSavedAnswers := map[int64]string{
		qPPU: "[A C]",
		qST:  "[  new   york  ]",
	}
	for _, raw := range resumedAnswers {
		entry := tryoutObj(t, raw, "resume answer")
		questionID := tryoutInt(t, entry["question_id"], "resume answer question_id")
		if got := fmt.Sprint(tryoutArr(t, entry["answer"], "resume answer value")); got != wantSavedAnswers[questionID] {
			t.Fatalf("resume answer %d=%s, want %s", questionID, got, wantSavedAnswers[questionID])
		}
	}
	// Past PU answer cannot be changed while PPU is active.
	env.mustError(env.answerStrings(attemptID, qPU, []string{"B"}, env.userCookie), http.StatusConflict, "QUESTION_NOT_IN_ACTIVE_SUBTEST")
	env.mustError(env.answerStrings(attemptID, qNew, []string{"new"}, env.userCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.answerStrings(attemptID, 9223372036854775807, []string{"x"}, env.userCookie), http.StatusNotFound, "NOT_FOUND")

	// Ownership: other users (including an admin acting as a user) always get 404.
	for _, cookie := range []*http.Cookie{env.otherCookie, env.adminCookie} {
		env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, cookie), http.StatusNotFound)
		env.mustStatus(env.answerStrings(attemptID, qTF, []string{"true"}, cookie), http.StatusNotFound)
		env.mustStatus(env.submit(attemptID, cookie), http.StatusNotFound)
		env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/result", attemptID), nil, cookie), http.StatusNotFound)
		env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, cookie), http.StatusNotFound)
	}
	env.mustError(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/result", attemptID), nil, env.userCookie), http.StatusConflict, "ATTEMPT_BELUM_SELESAI")
	env.mustError(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusConflict, "ATTEMPT_BELUM_SELESAI")

	// No key leaks in user lists/details while the attempt is active.
	history := env.mustStatus(env.request(http.MethodGet, "/v1/user/attempts", nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, history.Body.String())
	if !containsJSONField(history.Body.String(), "status", "in_progress") || !containsNumber(history.Body.String(), attemptID) {
		t.Fatalf("history missing active attempt: %s", history.Body.String())
	}
	tryoutList := env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts", nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, tryoutList.Body.String())
	if !containsString(tryoutList.Body.String(), slug) || !containsNumber(tryoutList.Body.String(), attemptID) {
		t.Fatalf("user tryout list missing active tryout/attempt: %s", tryoutList.Body.String())
	}
	tryoutDetail := env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, tryoutDetail.Body.String())
	detailBody := tryoutDecodeMap(t, tryoutDetail)
	if tryoutInt(t, detailBody["active_attempt_id"], "active_attempt_id") != attemptID || len(tryoutArr(t, detailBody["attempts"], "detail attempts")) != 1 {
		t.Fatalf("tryout detail active attempt mismatch: %#v", detailBody)
	}

	// Submit cannot bypass the active PPU subtest; finishing it finalizes the attempt.
	env.mustError(env.submit(attemptID, env.userCookie), http.StatusConflict, "ATTEMPT_INCOMPLETE")
	finishedSnapshot := tryoutDecodeMap(t, env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK))
	if tryoutStr(t, finishedSnapshot["status"], "final finish status") != "submitted" || !tryoutApproxValue(t, finishedSnapshot["score"], 100) ||
		tryoutInt(t, finishedSnapshot["correct_count"], "final finish correct") != 4 || tryoutInt(t, finishedSnapshot["total_questions"], "final finish total") != 4 ||
		len(tryoutArr(t, finishedSnapshot["questions"], "final finish questions")) != 0 || len(tryoutArr(t, finishedSnapshot["answers"], "final finish answers")) != 0 {
		t.Fatalf("final finish attempt mismatch: %#v", finishedSnapshot)
	}
	// Submit after final: all four snapshot answers are correct; source changes/deletions are ignored.
	submit := env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, submit.Body.String())
	result := tryoutDecodeMap(t, submit)
	if tryoutStr(t, result["status"], "status") != "submitted" || !tryoutApproxValue(t, result["score"], 100) ||
		tryoutInt(t, result["correct_count"], "correct_count") != 4 || tryoutInt(t, result["total_questions"], "total_questions") != 4 {
		t.Fatalf("submit result mismatch: %#v", result)
	}
	tryoutRequireGMT7(t, result["started_at"], "result started_at")
	submittedAt := tryoutRequireGMT7(t, result["submitted_at"], "result submitted_at")
	breakdown := tryoutObj(t, result["score_breakdown"], "score_breakdown")
	for _, subtest := range []string{"PU", "PPU", "PK"} {
		if subtest == "PK" {
			if _, exists := breakdown["PK"]; exists {
				t.Fatalf("unexpected PK breakdown: %#v", breakdown)
			}
			continue
		}
		group := tryoutObj(t, breakdown[subtest], subtest+" breakdown")
		if !tryoutApproxValue(t, group["score"], 100) || tryoutInt(t, group["correct"], "correct") != 2 ||
			tryoutInt(t, group["total"], "total") != 2 || !tryoutApproxValue(t, group["weight"], 1) {
			t.Fatalf("breakdown %s mismatch: %#v", subtest, group)
		}
	}
	if !tryoutApproxValue(t, breakdown["_total"], 100) {
		t.Fatalf("breakdown _total mismatch: %#v", breakdown["_total"])
	}

	secondSubmit := env.mustStatus(env.submit(attemptID, env.userCookie), http.StatusOK)
	secondResult := tryoutDecodeMap(t, secondSubmit)
	if tryoutStr(t, secondResult["status"], "status") != "submitted" || !tryoutApproxValue(t, secondResult["score"], 100) ||
		!tryoutRequireGMT7(t, secondResult["submitted_at"], "second submitted_at").Equal(submittedAt) {
		t.Fatalf("idempotent submit mismatch: %#v", secondResult)
	}
	if got := env.attemptState(attemptID); got.Status != "submitted" || !got.SubmittedAt.Equal(submittedAt) || !tryoutApproxValue(t, got.Score, 100) {
		t.Fatalf("DB state after idempotent submit mismatch: %#v", got)
	}
	env.mustError(env.answerStrings(attemptID, qTF, []string{"false"}, env.userCookie), http.StatusConflict, "ATTEMPT_FINAL")

	finalResult := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/result", attemptID), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, finalResult["status"], "status") != "submitted" || !tryoutApproxValue(t, finalResult["score"], 100) {
		t.Fatalf("GET result mismatch: %#v", finalResult)
	}
	finalAttempt := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, finalAttempt["status"], "status") != "submitted" || len(tryoutArr(t, finalAttempt["questions"], "final questions")) != 0 ||
		len(tryoutArr(t, finalAttempt["answers"], "final answers")) != 0 {
		t.Fatalf("final attempt object mismatch: %#v", finalAttempt)
	}
	tryoutRequireNoKeyLeak(t, env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", attemptID), nil, env.userCookie).Body.String())

	review := env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusOK)
	reviewBody := tryoutDecodeMap(t, review)
	if tryoutStr(t, reviewBody["status"], "status") != "submitted" || !tryoutApproxValue(t, reviewBody["score"], 100) {
		t.Fatalf("review summary mismatch: %#v", reviewBody)
	}
	reviewItems := tryoutArr(t, reviewBody["items"], "review items")
	if len(reviewItems) != 4 {
		t.Fatalf("review items len=%d, want 4", len(reviewItems))
	}
	byID := map[int64]map[string]any{}
	for _, raw := range reviewItems {
		item := tryoutObj(t, raw, "review item")
		byID[tryoutInt(t, item["question_id"], "review question_id")] = item
	}
	puReview := byID[qPU]
	if tryoutStr(t, puReview["stem"], "stem") != env.prefix+"-pu-original" || tryoutStr(t, puReview["explanation"], "explanation") != "orig ex PU" ||
		!tryoutBool(t, puReview["is_correct"], "is_correct") || !tryoutApproxValue(t, puReview["score"], 1) ||
		fmt.Sprint(tryoutArr(t, puReview["correct_answer"], "correct_answer")) != "[A]" ||
		fmt.Sprint(tryoutArr(t, puReview["user_answer"], "user_answer")) != "[A]" {
		t.Fatalf("qPU review mismatch: %#v", puReview)
	}
	puReviewOptions := tryoutArr(t, puReview["options"], "qPU review options")
	if len(puReviewOptions) != 2 || tryoutStr(t, tryoutObj(t, puReviewOptions[0], "oA")["content"], "content") != "orig A PU" ||
		!tryoutBool(t, tryoutObj(t, puReviewOptions[0], "oA")["is_correct"], "oA correct") ||
		tryoutBool(t, tryoutObj(t, puReviewOptions[1], "oB")["is_correct"], "oB correct") {
		t.Fatalf("qPU review options mismatch: %#v", puReviewOptions)
	}
	ppuReview := byID[qPPU]
	if tryoutStr(t, ppuReview["explanation"], "explanation") != "orig ex PPU" || !tryoutBool(t, ppuReview["is_correct"], "is_correct") ||
		fmt.Sprint(tryoutArr(t, ppuReview["correct_answer"], "correct_answer")) != "[A C]" ||
		fmt.Sprint(tryoutArr(t, ppuReview["user_answer"], "user_answer")) != "[A C]" {
		t.Fatalf("qPPU review mismatch: %#v", ppuReview)
	}
	tfReview := byID[qTF]
	if !tryoutBool(t, tfReview["is_correct"], "is_correct") || fmt.Sprint(tryoutArr(t, tfReview["correct_answer"], "correct_answer")) != "[true]" ||
		len(tryoutArr(t, tfReview["options"], "tf options")) != 0 {
		t.Fatalf("qTF review mismatch: %#v", tfReview)
	}
	stReview := byID[qST]
	if !tryoutBool(t, stReview["is_correct"], "is_correct") || fmt.Sprint(tryoutArr(t, stReview["correct_answer"], "correct_answer")) != "[New York]" {
		t.Fatalf("qST review mismatch: %#v", stReview)
	}

	// Tryout referenced by attempts cannot be deleted. Published tryout source
	// questions can still be removed while each subtest keeps at least one ready
	// question; deleting the last question of a subtest is rejected, and
	// snapshots keep historical review intact.
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), nil, env.adminCookie), http.StatusConflict, "CONFLICT")
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qST), nil, env.adminCookie), http.StatusNoContent)
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qNew), nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qTF), nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	reviewAfterSourceDeletes := env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d/review", attemptID), nil, env.userCookie), http.StatusOK)
	if len(tryoutArr(t, tryoutDecodeMap(t, reviewAfterSourceDeletes)["items"], "review items after source delete")) != 4 {
		t.Fatalf("snapshot review changed after source question deletion: %s", reviewAfterSourceDeletes.Body.String())
	}
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID), nil, env.adminCookie), http.StatusConflict)
}

func TestAttemptSnapshotPersistsSanitizedLegacyQuestionHTML(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("legacy-snapshot", true, 5)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 5})
	questionID := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-legacy-snapshot",
		"explanation": "Safe explanation",
		"options": []any{
			map[string]any{"label": "A", "content": "Safe A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "Safe B", "is_correct": false, "order_index": 1},
		},
	})
	legacyStem := env.prefix + `-legacy-stem<script>bad()</script><img src="javascript:bad()" onerror="bad()">`
	legacyExplanation := `<p onclick="bad()">Legacy explanation<script>bad()</script></p>`
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE questions SET stem = $2, explanation = $3 WHERE id = $1`, questionID, legacyStem, legacyExplanation); err != nil {
		t.Fatalf("seed unsafe legacy question HTML: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE question_options SET content = $2 WHERE question_id = $1 AND label = 'A'`, questionID,
		`<p onclick="bad()">Legacy option<script>bad()</script></p>`); err != nil {
		t.Fatalf("seed unsafe legacy option HTML: %v", err)
	}

	env.publish(tryoutID)
	attemptID, _ := env.startCreated(slug, env.userCookie)

	var stem string
	var explanation *string
	var optionsJSON []byte
	if err := env.pool.QueryRow(context.Background(), `
		SELECT stem, explanation, options FROM attempt_question_snapshots
		WHERE attempt_id = $1 AND question_id = $2`, attemptID, questionID).Scan(&stem, &explanation, &optionsJSON); err != nil {
		t.Fatalf("load sanitized attempt snapshot: %v", err)
	}
	if stem != env.prefix+"-legacy-stem" || explanation == nil || *explanation != "<p>Legacy explanation</p>" {
		t.Fatalf("snapshot stem/explanation = (%q, %v), want sanitized legacy HTML", stem, explanation)
	}
	var options []struct {
		Label   string `json:"label"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(optionsJSON, &options); err != nil {
		t.Fatalf("decode snapshot options: %v", err)
	}
	if len(options) != 2 || options[0].Label != "A" || options[0].Content != "<p>Legacy option</p>" {
		t.Fatalf("snapshot options = %+v, want sanitized legacy option", options)
	}
}

func TestQuestionEdraMathAndCalloutPersistenceAndSnapshot(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("edra-snapshot", true, 5)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 5})
	const editorHTML = `<p>Rumus <span data-type="inline-math" data-latex="x^2 + 1"></span> dan $x$.</p><div data-type="block-math" data-latex="\frac{-b \pm \sqrt{b^2-4ac}}{2a}"></div><div class="callout" emoji="💡"><p>Ingat <strong>rumus</strong>.</p><p>Pakai <span data-type="inline-math" data-latex="x &lt; y"></span>.</p></div>`
	wantStem := env.prefix + "-edra-" + editorHTML
	questionID := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": wantStem, "explanation": editorHTML,
		"options": []any{
			map[string]any{"label": "A", "content": editorHTML, "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "Safe B", "is_correct": false, "order_index": 1},
		},
	})
	assertStoredSource := func(stage string) {
		t.Helper()
		var stem, explanation, option string
		if err := env.pool.QueryRow(context.Background(), `
			SELECT q.stem, q.explanation, o.content FROM questions q
			JOIN question_options o ON o.question_id = q.id AND o.label = 'A'
			WHERE q.id = $1`, questionID).Scan(&stem, &explanation, &option); err != nil {
			t.Fatalf("%s: reload stored Edra HTML: %v", stage, err)
		}
		if stem != wantStem || explanation != editorHTML || option != editorHTML {
			t.Fatalf("%s: stored Edra HTML changed: stem=%q explanation=%q option=%q", stage, stem, explanation, option)
		}
	}
	assertQuestion := func(stage string, question map[string]any, withExplanation bool) {
		t.Helper()
		if tryoutStr(t, question["stem"], "stem") != wantStem {
			t.Fatalf("%s: response changed exact Edra stem", stage)
		}
		if withExplanation && tryoutStr(t, question["explanation"], "explanation") != editorHTML {
			t.Fatalf("%s: response changed exact Edra explanation", stage)
		}
		options := tryoutArr(t, question["options"], "options")
		if len(options) != 2 || tryoutStr(t, tryoutObj(t, options[0], "option A")["content"], "content") != editorHTML {
			t.Fatalf("%s: response changed exact Edra option", stage)
		}
	}
	assertStoredSource("create")
	questionPath := fmt.Sprintf("/v1/admin/questions/%d", questionID)
	assertQuestion("admin GET", tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, questionPath, nil, env.adminCookie), http.StatusOK)), true)

	legacyHTML := strings.Replace(editorHTML, `<p>`, `<p onclick="bad()">`, 1) + `<script>bad()</script>`
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE question_options SET content = $2 WHERE question_id = $1 AND label = 'A'`, questionID, legacyHTML); err != nil {
		t.Fatalf("seed legacy Edra option: %v", err)
	}
	patched := env.mustStatus(env.request(http.MethodPatch, questionPath, map[string]any{"status": "ready"}, env.adminCookie), http.StatusOK)
	assertQuestion("metadata PATCH", tryoutDecodeMap(t, patched), true)
	assertStoredSource("metadata PATCH")
	t.Log("exact Math/Callout retained in stored stem, explanation and option after create, admin GET and metadata-only PATCH")

	// Bypass writes to emulate unsafe legacy data: the snapshot boundary must
	// sanitize it while retaining every exact math/callout marker and payload.
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE questions SET stem = $2, explanation = $3 WHERE id = $1`, questionID, env.prefix+"-edra-"+legacyHTML, legacyHTML); err != nil {
		t.Fatalf("seed legacy Edra question: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE question_options SET content = $2 WHERE question_id = $1 AND label = 'A'`, questionID, legacyHTML); err != nil {
		t.Fatalf("seed legacy Edra snapshot option: %v", err)
	}
	env.publish(tryoutID)
	attemptID, startBody := env.startCreated(slug, env.userCookie)
	var stem, explanation string
	var optionsJSON []byte
	if err := env.pool.QueryRow(context.Background(), `
		SELECT stem, explanation, options FROM attempt_question_snapshots
		WHERE attempt_id = $1 AND question_id = $2`, attemptID, questionID).Scan(&stem, &explanation, &optionsJSON); err != nil {
		t.Fatalf("load stored Edra snapshot: %v", err)
	}
	var options []map[string]any
	if err := json.Unmarshal(optionsJSON, &options); err != nil {
		t.Fatalf("decode stored Edra snapshot options: %v", err)
	}
	if stem != wantStem || explanation != editorHTML || len(options) != 2 || options[0]["content"] != editorHTML {
		t.Fatalf("stored snapshot changed exact Edra HTML: stem=%q explanation=%q options=%+v", stem, explanation, options)
	}
	startQuestions := tryoutArr(t, startBody["questions"], "start questions")
	if len(startQuestions) != 1 {
		t.Fatalf("start questions=%d, want 1", len(startQuestions))
	}
	assertQuestion("start snapshot", tryoutObj(t, startQuestions[0], "start question"), false)
	attemptPath := fmt.Sprintf("/v1/user/attempts/%d", attemptID)
	active := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, attemptPath, nil, env.userCookie), http.StatusOK))
	activeQuestions := tryoutArr(t, active["questions"], "active questions")
	if len(activeQuestions) != 1 {
		t.Fatalf("active questions=%d, want 1", len(activeQuestions))
	}
	assertQuestion("active GET", tryoutObj(t, activeQuestions[0], "active question"), false)
	env.mustStatus(env.finishSubtest(attemptID, env.userCookie), http.StatusOK)
	review := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, attemptPath+"/review", nil, env.userCookie), http.StatusOK))
	items := tryoutArr(t, review["items"], "review items")
	if len(items) != 1 {
		t.Fatalf("review items=%d, want 1", len(items))
	}
	assertQuestion("review GET", tryoutObj(t, items[0], "review question"), true)
	t.Log("exact Math/Callout retained in persisted sanitized snapshot, start response, active GET and submitted review GET")
}

func containsJSONField(body, field, value string) bool {
	return strings.Contains(body, `"`+field+`":"`+value+`"`)
}

func containsNumber(body string, number int64) bool {
	return strings.Contains(body, fmt.Sprint(number))
}

func containsString(body, value string) bool {
	return strings.Contains(body, value)
}

func tryoutApproxValue(t *testing.T, value any, want float64) bool {
	t.Helper()
	got := tryoutNum(t, value, "numeric value")
	if diff := got - want; diff > 0.0001 || diff < -0.0001 {
		return false
	}
	return true
}
