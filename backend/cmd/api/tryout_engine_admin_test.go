package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestQuestionMetadataPatchPersistsSanitizedLegacyOption(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, _ := env.createTryout("legacy-option", true, 1)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 1})
	questionID := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-legacy-option",
		"options": []any{
			map[string]any{"label": "A", "content": "Safe A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "Safe B", "is_correct": false, "order_index": 1},
		},
	})
	if _, err := env.pool.Exec(context.Background(), `
		UPDATE question_options SET content = $2 WHERE question_id = $1`, questionID,
		`<p onclick="bad()">Legacy option<script>bad()</script></p>`); err != nil {
		t.Fatalf("seed unsafe legacy option: %v", err)
	}

	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", questionID), map[string]any{
		"status": "ready",
	}, env.adminCookie), http.StatusOK)

	var storedContent string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT content FROM question_options WHERE question_id = $1`, questionID).Scan(&storedContent); err != nil {
		t.Fatalf("reload stored legacy option: %v", err)
	}
	if storedContent != "<p>Legacy option</p>" {
		t.Fatalf("stored option after metadata PATCH = %q, want sanitized HTML", storedContent)
	}
}

func TestTryoutEngineAdminCRUDListingAndQueryValidation(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})

	questionTryoutID, questionSlug := env.createTryout("admin-questions", true, 15)
	env.mustSetSubtests(questionTryoutID, subtestSpec{"PU", 5}, subtestSpec{"PPU", 10})
	otherQuestionTryoutID, _ := env.createTryout("admin-other-questions", true, 15)
	env.mustSetSubtests(otherQuestionTryoutID, subtestSpec{"PU", 15})

	q1 := env.createQuestion(questionTryoutID, map[string]any{
		"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-list-alpha",
		"explanation": "needle-one",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	q2 := env.createQuestion(questionTryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-list-beta",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		},
	})
	q3 := env.createQuestion(questionTryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-list-gamma",
		"short_answer": "true",
	})
	qOther := env.createQuestion(otherQuestionTryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-list-other",
		"short_answer": "false",
	})

	// Question list is always scoped to one tryout, ordered by order_index/id.
	listQuestionIDs := func(query string, wantTryoutID int64) ([]int64, map[string]any) {
		t.Helper()
		response := env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions?"+query, nil, env.adminCookie), http.StatusOK)
		body := tryoutDecodeMap(t, response)
		ids := make([]int64, 0)
		for _, raw := range tryoutArr(t, body["data"], "question list data") {
			item := tryoutObj(t, raw, "question list item")
			ids = append(ids, tryoutInt(t, item["id"], "question list id"))
			if tryoutInt(t, item["tryout_id"], "question tryout_id") != wantTryoutID {
				t.Fatalf("question list item tryout_id=%v, want %d: %#v", item["tryout_id"], wantTryoutID, item)
			}
			if tryoutInt(t, item["order_index"], "question order_index") < 0 {
				t.Fatalf("question list item order_index invalid: %#v", item)
			}
			if tryoutStr(t, item["status"], "question status") == "" {
				t.Fatalf("question list item status missing: %#v", item)
			}
			if _, exists := item["is_correct"]; exists {
				t.Fatalf("question list item leaked options/key: %#v", item)
			}
			if _, exists := item["difficulty"]; exists {
				t.Fatalf("question list item leaked removed difficulty field: %#v", item)
			}
			tryoutRequireGMT7(t, item["created_at"], "question list created_at")
		}
		meta, ok := body["meta"].(map[string]any)
		if !ok {
			t.Fatalf("question list meta missing: %#v", body)
		}
		return ids, meta
	}

	baseQuery := "tryout_id=" + fmt.Sprint(questionTryoutID) + "&q=" + env.prefix + "-list"
	allIDs, meta := listQuestionIDs(baseQuery+"&per_page=100", questionTryoutID)
	if len(allIDs) != 3 {
		t.Fatalf("unfiltered question list len=%d, want 3 (ids=%v)", len(allIDs), allIDs)
	}
	if fmt.Sprint(allIDs) != fmt.Sprint([]int64{q1, q2, q3}) {
		t.Fatalf("question list order=%v, want order_index order [%d %d %d]", allIDs, q1, q2, q3)
	}
	if tryoutInt(t, meta["page"], "page") != 1 || tryoutInt(t, meta["per_page"], "per_page") != 100 ||
		tryoutInt(t, meta["total"], "total") != 3 || tryoutInt(t, meta["total_pages"], "total_pages") != 1 {
		t.Fatalf("question list meta mismatch: %#v", meta)
	}
	if ids, _ := listQuestionIDs("tryout_id="+fmt.Sprint(questionTryoutID)+"&q="+env.prefix+"-list-other", questionTryoutID); len(ids) != 0 {
		t.Fatalf("question list leaked another tryout's question: %v", ids)
	}
	if ids, _ := listQuestionIDs("tryout_id="+fmt.Sprint(otherQuestionTryoutID)+"&q="+env.prefix+"-list", otherQuestionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{qOther}) {
		t.Fatalf("other tryout question list ids=%v, want [%d]", ids, qOther)
	}

	page1, meta1 := listQuestionIDs(baseQuery+"&page=1&per_page=2", questionTryoutID)
	page2, meta2 := listQuestionIDs(baseQuery+"&page=2&per_page=2", questionTryoutID)
	page3, meta3 := listQuestionIDs(baseQuery+"&page=3&per_page=2", questionTryoutID)
	if fmt.Sprint(page1) != fmt.Sprint([]int64{q1, q2}) || fmt.Sprint(page2) != fmt.Sprint([]int64{q3}) || len(page3) != 0 {
		t.Fatalf("question pagination mismatch: p1=%v p2=%v p3=%v", page1, page2, page3)
	}
	if tryoutInt(t, meta1["total_pages"], "p1 total_pages") != 2 || tryoutInt(t, meta2["total_pages"], "p2 total_pages") != 2 ||
		tryoutInt(t, meta2["page"], "p2 page") != 2 || tryoutInt(t, meta3["total_pages"], "p3 total_pages") != 2 {
		t.Fatalf("question pagination meta mismatch: %#v %#v %#v", meta1, meta2, meta3)
	}

	if ids, _ := listQuestionIDs(baseQuery+"&subtest=PU", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q1, q3}) {
		t.Fatalf("subtest filter ids=%v, want [%d %d]", ids, q1, q3)
	}
	if ids, _ := listQuestionIDs(baseQuery+"&type=multi_choice", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q2}) {
		t.Fatalf("type filter ids=%v, want [%d]", ids, q2)
	}
	if ids, _ := listQuestionIDs(baseQuery+"&type=multi_choice&subtest=PPU", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q2}) {
		t.Fatalf("combined filter ids=%v, want [%d]", ids, q2)
	}
	// Parameter difficulty sudah dihapus dari kontrak; nilai lama diabaikan dan tidak memfilter.
	if ids, _ := listQuestionIDs(baseQuery+"&difficulty=medium", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q1, q2, q3}) {
		t.Fatalf("removed difficulty query must not filter ids=%v, want [%d %d %d]", ids, q1, q2, q3)
	}
	if ids, _ := listQuestionIDs(baseQuery+"&status=draft", questionTryoutID); len(ids) != 0 {
		t.Fatalf("draft status filter ids=%v, want none", ids)
	}
	if ids, _ := listQuestionIDs("tryout_id="+fmt.Sprint(questionTryoutID)+"&q="+env.prefix+"-list-beta", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q2}) {
		t.Fatalf("q stem filter ids=%v, want [%d]", ids, q2)
	}
	if ids, _ := listQuestionIDs("tryout_id="+fmt.Sprint(questionTryoutID)+"&q=needle-one", questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q1}) {
		t.Fatalf("q explanation filter ids=%v, want [%d]", ids, q1)
	}

	invalidQueries := []string{
		"/v1/admin/questions",
		"/v1/admin/questions?tryout_id=abc",
		"/v1/admin/questions?tryout_id=0",
		"/v1/admin/questions?tryout_id=-1",
		"/v1/admin/questions?tryout_id=1&page=0",
		"/v1/admin/questions?tryout_id=1&page=-1",
		"/v1/admin/questions?tryout_id=1&page=abc",
		"/v1/admin/questions?tryout_id=1&per_page=0",
		"/v1/admin/questions?tryout_id=1&per_page=101",
		"/v1/admin/questions?tryout_id=1&per_page=1.5",
		"/v1/admin/questions?tryout_id=1&type=essay",
		"/v1/admin/questions?tryout_id=1&status=weird",
		"/v1/admin/tryouts?status=archived",
		"/v1/admin/tryouts?page=0",
		"/v1/admin/tryouts?per_page=101",
		"/v1/admin/tryouts?page=not-a-number",
		"/v1/admin/questions/not-a-number",
		"/v1/admin/tryouts/not-a-number",
		"/v1/user/attempts?status=weird",
		"/v1/user/attempts?tryout_id=0",
		"/v1/user/attempts?tryout_id=abc",
		"/v1/user/attempts?page=0",
		"/v1/user/attempts?per_page=101",
		"/v1/user/attempts/not-a-number",
		"/v1/user/attempts/not-a-number/result",
		"/v1/user/attempts/not-a-number/review",
	}
	for _, path := range invalidQueries {
		cookie := env.adminCookie
		if strings.HasPrefix(path, "/v1/user/") {
			cookie = env.userCookie
		}
		response := env.request(http.MethodGet, path, nil, cookie)
		env.mustError(response, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	env.mustError(env.request(http.MethodPost, "/v1/user/attempts/not-a-number/submit", nil, env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodPatch, "/v1/user/attempts/not-a-number/answers/1", map[string]any{"answer": []string{"A"}}, env.userCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodPut, "/v1/admin/tryouts/not-a-number/questions", map[string]any{"question_ids": []any{}}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodGet, "/v1/admin/questions/0", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.request(http.MethodGet, "/v1/admin/questions/-5", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.request(http.MethodGet, "/v1/admin/tryouts/0", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.request(http.MethodDelete, "/v1/admin/tryouts/999999999", nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")

	// Tryout creation validation including published-without-questions and duplicate slug.
	invalidTryouts := []map[string]any{
		{"slug": env.prefix + "-bad-dur-neg", "title": "Bad", "duration_minutes": -1, "is_free": true, "status": "draft"},
		{"slug": env.prefix + "-bad-dur-overflow", "title": "Bad", "duration_minutes": 2147483648, "is_free": true, "status": "draft"},
		{"slug": "   ", "title": "Bad", "is_free": true, "status": "draft"},
		{"slug": env.prefix + "-bad-title", "title": "  ", "is_free": true, "status": "draft"},
		{"slug": env.prefix + "-bad-status", "title": "Bad", "is_free": true, "status": "archived"},
		{"slug": env.prefix + "-pub-empty", "title": "Empty", "is_free": true, "status": "published"},
		{"slug": env.prefix + "-bad-extra", "title": "Bad", "is_free": true, "status": "draft", "extra": 1},
	}
	for index, body := range invalidTryouts {
		response := env.request(http.MethodPost, "/v1/admin/tryouts", body, env.adminCookie)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"VALIDATION_ERROR"`) {
			t.Fatalf("invalid tryout %d status=%d body=%s, want 422 VALIDATION_ERROR", index, response.Code, response.Body.String())
		}
	}

	// Question creation requires a valid existing tryout_id and appends to its order.
	baseQuestion := func() map[string]any {
		return map[string]any{
			"subtest": "PU", "type": "true_false", "stem": env.prefix + "-create-validation", "short_answer": "true",
		}
	}
	missingTryout := baseQuestion()
	env.mustError(env.request(http.MethodPost, "/v1/admin/questions", missingTryout, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	for _, tryoutIDValue := range []any{"x", 1.5, 0, -3, 999999999} {
		body := baseQuestion()
		body["tryout_id"] = tryoutIDValue
		env.mustError(env.request(http.MethodPost, "/v1/admin/questions", body, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}

	// PATCH cannot change ownership or order; both fields are rejected as unknown.
	for _, path := range []string{
		fmt.Sprintf("/v1/admin/questions/%d", q1),
	} {
		env.mustError(env.request(http.MethodPatch, path, map[string]any{"tryout_id": otherQuestionTryoutID}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		env.mustError(env.request(http.MethodPatch, path, map[string]any{"order_index": 0}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	unchangedQ1 := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/questions/%d", q1), nil, env.adminCookie), http.StatusOK))
	if tryoutInt(t, unchangedQ1["tryout_id"], "q1 tryout_id") != questionTryoutID || tryoutInt(t, unchangedQ1["order_index"], "q1 order_index") != 0 {
		t.Fatalf("rejected ownership PATCH mutated question: %#v", unchangedQ1)
	}

	draftID, draftSlug := env.createTryout("admin-draft", true, 15)
	otherID, otherSlug := env.createTryout("admin-other", false, 20)
	// Duplicate slug on create and PATCH -> 409 CONFLICT.
	env.mustError(env.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": draftSlug, "title": "Dup", "is_free": true, "status": "draft",
	}, env.adminCookie), http.StatusConflict, "CONFLICT")
	env.mustError(env.request(http.MethodPatch, "/v1/admin/tryouts/"+fmt.Sprint(draftID), map[string]any{
		"slug": otherSlug,
	}, env.adminCookie), http.StatusConflict, "CONFLICT")

	// PATCH preserves absent fields, supports explicit null description, and validates merged values.
	setDescription := env.mustStatus(env.request(http.MethodPatch, "/v1/admin/tryouts/"+fmt.Sprint(draftID), map[string]any{
		"description": "deskripsi awal",
	}, env.adminCookie), http.StatusOK)
	if tryoutStr(t, tryoutDecodeMap(t, setDescription)["title"], "title") != "Tryout admin-draft" ||
		tryoutStr(t, tryoutDecodeMap(t, setDescription)["description"], "description") != "deskripsi awal" {
		t.Fatalf("tryout description PATCH mismatch: %s", setDescription.Body.String())
	}
	clearDescription := env.mustStatus(env.request(http.MethodPatch, "/v1/admin/tryouts/"+fmt.Sprint(draftID), map[string]any{
		"description": nil,
	}, env.adminCookie), http.StatusOK)
	cleared := tryoutDecodeMap(t, clearDescription)
	if cleared["description"] != nil || tryoutStr(t, cleared["title"], "title") != "Tryout admin-draft" ||
		tryoutInt(t, cleared["duration_minutes"], "duration_minutes") != 15 || !tryoutBool(t, cleared["is_free"], "is_free") ||
		tryoutStr(t, cleared["slug"], "slug") != draftSlug || tryoutStr(t, cleared["status"], "status") != "draft" {
		t.Fatalf("tryout description:null did not preserve fields: %#v", cleared)
	}
	for _, body := range []map[string]any{
		{"duration_minutes": -1},
		{"duration_minutes": 2147483648},
		{"slug": ""},
		{"title": nil},
		{"status": "archived"},
		{"status": "published"},
		{},
		{"unknown": true},
	} {
		response := env.request(http.MethodPatch, "/v1/admin/tryouts/"+fmt.Sprint(draftID), body, env.adminCookie)
		env.mustStatus(response, http.StatusUnprocessableEntity)
	}
	if state := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(draftID), nil, env.adminCookie), http.StatusOK)); state["description"] != nil ||
		tryoutStr(t, state["status"], "status") != "draft" {
		t.Fatalf("failed tryout PATCH mutated row: %#v", state)
	}

	// Reorder-only PUT validation (strict body + permutation semantics).
	putInvalidBodies := []string{
		``, `null`, `[]`, `{}`, `{"question_ids":null}`, `{"question_ids":"1"}`, `{"question_ids":[1.5]}`,
		`{"question_ids":["1"]}`, `{"question_ids":[1],"extra":true}`, `{"question_ids":[1]} {"question_ids":[2]}`,
	}
	for index, raw := range putInvalidBodies {
		response := env.request(http.MethodPut, "/v1/admin/tryouts/"+fmt.Sprint(questionTryoutID)+"/questions", raw, env.adminCookie)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"VALIDATION_ERROR"`) {
			t.Fatalf("invalid PUT body %d status=%d body=%s", index, response.Code, response.Body.String())
		}
	}
	for _, ids := range [][]int64{
		{q1, q1},
		{q1, 999999999999},
		{0},
		{-1, q1},
		{q1, q2},
		{q1, q2, qOther},
		{q1, q2, q3, qOther},
		{},
	} {
		env.mustError(env.putQuestions(questionTryoutID, ids), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	env.mustError(env.putQuestions(999999999, []int64{q1}), http.StatusNotFound, "NOT_FOUND")

	// Empty draft tryout accepts an empty permutation but cannot be published.
	emptyDraftID, _ := env.createTryout("admin-empty", true, 1)
	emptyReorder := env.mustStatus(env.putQuestions(emptyDraftID, []int64{}), http.StatusOK)
	if len(tryoutArr(t, tryoutDecodeMap(t, emptyReorder)["questions"], "empty draft questions")) != 0 {
		t.Fatalf("empty draft reorder returned questions: %s", emptyReorder.Body.String())
	}
	env.mustError(env.request(http.MethodPatch, "/v1/admin/tryouts/"+fmt.Sprint(emptyDraftID), map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	emptyDetail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(emptyDraftID), nil, env.adminCookie), http.StatusOK))
	if tryoutStr(t, emptyDetail["status"], "status") != "draft" || len(tryoutArr(t, emptyDetail["questions"], "empty detail questions")) != 0 {
		t.Fatalf("failed publish mutated empty draft: %#v", emptyDetail)
	}
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/tryouts/"+fmt.Sprint(emptyDraftID), nil, env.adminCookie), http.StatusNoContent)

	orderedPut := env.mustStatus(env.putQuestions(questionTryoutID, []int64{q3, q1, q2}), http.StatusOK)
	orderedQuestions := tryoutArr(t, tryoutDecodeMap(t, orderedPut)["questions"], "tryout detail questions")
	if len(orderedQuestions) != 3 {
		t.Fatalf("ordered questions len=%d, want 3", len(orderedQuestions))
	}
	for index, raw := range orderedQuestions {
		item := tryoutObj(t, raw, "ordered question")
		wantID := []int64{q3, q1, q2}[index]
		if tryoutInt(t, item["id"], "id") != wantID || tryoutInt(t, item["order_index"], "order_index") != int64(index) ||
			tryoutStr(t, item["status"], "status") != "ready" {
			t.Fatalf("ordered question %d=%#v, want id %d order %d", index, item, wantID, index)
		}
	}
	if ids, _ := listQuestionIDs(baseQuery, questionTryoutID); fmt.Sprint(ids) != fmt.Sprint([]int64{q3, q1, q2}) {
		t.Fatalf("question list did not follow reordered order: %v", ids)
	}
	// Failed reorder on a draft tryout must not mutate existing order.
	env.mustError(env.putQuestions(questionTryoutID, []int64{q1, q1, q2}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	afterFailedDraftPut := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(questionTryoutID), nil, env.adminCookie), http.StatusOK))
	draftQuestionsAfter := tryoutArr(t, afterFailedDraftPut["questions"], "draft questions after failed PUT")
	for index, raw := range draftQuestionsAfter {
		item := tryoutObj(t, raw, "draft question after failed PUT")
		if tryoutInt(t, item["id"], "id") != []int64{q3, q1, q2}[index] || tryoutInt(t, item["order_index"], "order_index") != int64(index) {
			t.Fatalf("failed draft reorder mutated order: %#v", afterFailedDraftPut)
		}
	}

	// Published tryout rules: reorder stays reorder-only, cannot empty, draft
	// question creation/demotion is rejected, ready content edits are allowed,
	// and deletion cannot remove the last question.
	publishedID, publishedSlug := env.createTryout("admin-published", true, 30)
	env.mustSetSubtests(publishedID, subtestSpec{"PU", 30})
	p1 := env.createQuestion(publishedID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-pub-1", "short_answer": "true",
	})
	p2 := env.createQuestion(publishedID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-pub-2", "short_answer": "false",
	})
	env.publish(publishedID)
	pubDraft := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": publishedID, "subtest": "PU", "type": "true_false", "status": "draft", "stem": env.prefix + "-pub-draft",
	}, env.adminCookie)
	env.mustError(pubDraft, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	p3 := env.createQuestion(publishedID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-pub-3", "short_answer": "true",
	})
	p3Detail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/admin/questions/%d", p3), nil, env.adminCookie), http.StatusOK))
	if tryoutInt(t, p3Detail["tryout_id"], "p3 tryout_id") != publishedID || tryoutInt(t, p3Detail["order_index"], "p3 order_index") != 2 {
		t.Fatalf("ready question appended to published tryout with wrong placement: %#v", p3Detail)
	}
	pubReordered := env.mustStatus(env.putQuestions(publishedID, []int64{p2, p3, p1}), http.StatusOK)
	pubQuestions := tryoutArr(t, tryoutDecodeMap(t, pubReordered)["questions"], "published reordered questions")
	for index, wantID := range []int64{p2, p3, p1} {
		item := tryoutObj(t, pubQuestions[index], "published reordered question")
		if tryoutInt(t, item["id"], "id") != wantID || tryoutInt(t, item["order_index"], "order_index") != int64(index) {
			t.Fatalf("published reorder mismatch at %d: %#v", index, item)
		}
	}
	env.mustError(env.putQuestions(publishedID, []int64{}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.putQuestions(publishedID, []int64{p1, p1, p2}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.putQuestions(publishedID, []int64{p1, p2}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.putQuestions(publishedID, []int64{p1, p2, q1}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	afterFailedPubPut := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(publishedID), nil, env.adminCookie), http.StatusOK))
	afterPubQuestions := tryoutArr(t, afterFailedPubPut["questions"], "published questions after failed PUT")
	for index, raw := range afterPubQuestions {
		item := tryoutObj(t, raw, "published question after failed PUT")
		if tryoutInt(t, item["id"], "id") != []int64{p2, p3, p1}[index] {
			t.Fatalf("failed published PUT mutated association: %#v", afterFailedPubPut)
		}
	}
	env.mustError(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", p1), map[string]any{"status": "draft"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	updatedP1 := env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", p1), map[string]any{"stem": env.prefix + "-pub-1-updated"}, env.adminCookie), http.StatusOK)
	if tryoutStr(t, tryoutDecodeMap(t, updatedP1)["stem"], "stem") != env.prefix+"-pub-1-updated" ||
		tryoutStr(t, tryoutDecodeMap(t, updatedP1)["status"], "status") != "ready" {
		t.Fatalf("ready content PATCH on published tryout failed: %s", updatedP1.Body.String())
	}
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", p2), nil, env.adminCookie), http.StatusNoContent)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", p3), nil, env.adminCookie), http.StatusNoContent)
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", p1), nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if remainingPub := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(publishedID), nil, env.adminCookie), http.StatusOK)); len(tryoutArr(t, remainingPub["questions"], "remaining published questions")) != 1 {
		t.Fatalf("published tryout lost last question or extra questions: %#v", remainingPub)
	}

	// Draft tryout may delete its last question.
	singleDraftID, _ := env.createTryout("admin-single-draft", true, 1)
	env.mustSetSubtests(singleDraftID, subtestSpec{"PU", 1})
	singleQ := env.createQuestion(singleDraftID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-single-draft", "short_answer": "true",
	})
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", singleQ), nil, env.adminCookie), http.StatusNoContent)
	singleDetail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(singleDraftID), nil, env.adminCookie), http.StatusOK))
	if len(tryoutArr(t, singleDetail["questions"], "single draft remaining questions")) != 0 {
		t.Fatalf("draft tryout delete last question failed: %#v", singleDetail)
	}
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/tryouts/"+fmt.Sprint(singleDraftID), nil, env.adminCookie), http.StatusNoContent)

	// Tryout list filter and pagination metadata consistency.
	tryoutList := func(query string) ([]string, map[string]any) {
		t.Helper()
		response := env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts?"+query, nil, env.adminCookie), http.StatusOK)
		body := tryoutDecodeMap(t, response)
		slugs := make([]string, 0)
		for _, raw := range tryoutArr(t, body["data"], "tryout list data") {
			item := tryoutObj(t, raw, "tryout list item")
			slugs = append(slugs, tryoutStr(t, item["slug"], "tryout slug"))
			if _, exists := item["questions"]; exists {
				t.Fatalf("tryout list item unexpectedly includes questions: %#v", item)
			}
		}
		meta, ok := body["meta"].(map[string]any)
		if !ok {
			t.Fatalf("tryout list meta missing: %#v", body)
		}
		return slugs, meta
	}
	draftSlugs, draftMeta := tryoutList("status=draft&per_page=100")
	if !containsStringValue(draftSlugs, draftSlug) || !containsStringValue(draftSlugs, otherSlug) ||
		!containsStringValue(draftSlugs, questionSlug) || containsStringValue(draftSlugs, publishedSlug) {
		t.Fatalf("draft tryout filter mismatch: %v", draftSlugs)
	}
	totalDraft := tryoutInt(t, draftMeta["total"], "draft total")
	if int64(len(draftSlugs)) != totalDraft || tryoutInt(t, draftMeta["total_pages"], "draft total_pages") != 1 {
		t.Fatalf("draft tryout list meta mismatch: len=%d meta=%#v", len(draftSlugs), draftMeta)
	}
	publishedSlugs, publishedMeta := tryoutList("status=published&per_page=100")
	if !containsStringValue(publishedSlugs, publishedSlug) || containsStringValue(publishedSlugs, draftSlug) {
		t.Fatalf("published tryout filter mismatch: %v", publishedSlugs)
	}
	if tryoutInt(t, publishedMeta["total"], "published total") < 1 {
		t.Fatalf("published tryout total=%v, want >= 1", publishedMeta["total"])
	}
	firstPage, firstMeta := tryoutList("per_page=1&page=1")
	if len(firstPage) != 1 || tryoutInt(t, firstMeta["total"], "tryout total") < 2 ||
		tryoutInt(t, firstMeta["total_pages"], "tryout total_pages") != tryoutInt(t, firstMeta["total"], "tryout total") {
		t.Fatalf("tryout pagination mismatch: data=%v meta=%#v", firstPage, firstMeta)
	}

	// Deleting an unreferenced draft tryout succeeds; admin detail lists stored order and status.
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/tryouts/"+fmt.Sprint(otherID), nil, env.adminCookie), http.StatusNoContent)
	env.mustError(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(otherID), nil, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	detail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/tryouts/"+fmt.Sprint(questionTryoutID), nil, env.adminCookie), http.StatusOK))
	detailQuestions := tryoutArr(t, detail["questions"], "tryout detail questions")
	if len(detailQuestions) != 3 {
		t.Fatalf("tryout detail questions len=%d, want 3", len(detailQuestions))
	}
	if first := tryoutObj(t, detailQuestions[0], "detail question 0"); tryoutInt(t, first["id"], "id") != q3 ||
		tryoutStr(t, first["subtest"], "subtest") != "PU" || tryoutStr(t, first["type"], "type") != "true_false" ||
		tryoutStr(t, first["status"], "status") != "ready" || tryoutInt(t, first["order_index"], "order_index") != 0 {
		t.Fatalf("tryout detail first question mismatch: %#v", first)
	}
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/tryouts/"+fmt.Sprint(publishedID), nil, env.adminCookie), http.StatusNoContent)
	if q3 == q2 || q3 == q1 || q2 == q1 {
		t.Fatal("fixture question IDs are not distinct")
	}
}

func containsStringValue(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
