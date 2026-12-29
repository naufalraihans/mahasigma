package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTryoutEngineAccessAndQuestions(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})

	// All /v1/user/* routes require login and a verified account, even free tryouts.
	env.mustError(env.request(http.MethodGet, "/v1/user/tryouts", nil, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.request(http.MethodPost, "/v1/admin/questions", map[string]any{}, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	env.mustError(env.request(http.MethodGet, "/v1/user/tryouts", nil, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.request(http.MethodPost, "/v1/user/tryouts/unknown/attempts", nil, env.unverifiedUserCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.request(http.MethodGet, "/v1/admin/questions?tryout_id=1", nil, env.unverifiedAdminCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustError(env.request(http.MethodGet, "/v1/admin/questions?tryout_id=1", nil, env.userCookie), http.StatusForbidden, "FORBIDDEN")
	env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions?tryout_id=1", nil, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodGet, "/v1/user/attempts", nil, env.adminCookie), http.StatusOK)

	tryoutID, _ := env.createTryout("access-questions", true, 5)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 2}, subtestSpec{"PPU", 3})
	validQuestionBody := func() map[string]any {
		return map[string]any{
			"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "true",
		}
	}
	env.mustStatus(env.request(http.MethodPost, "/v1/admin/questions", validQuestionBody(), env.adminCookie), http.StatusUnprocessableEntity)
	for _, tryoutIDValue := range []any{"x", 1.5, 0, -1, 999999999} {
		body := validQuestionBody()
		body["tryout_id"] = tryoutIDValue
		env.mustStatus(env.request(http.MethodPost, "/v1/admin/questions", body, env.adminCookie), http.StatusUnprocessableEntity)
	}
	invalidCreates := []struct {
		name string
		body map[string]any
	}{
		{"missing required", map[string]any{"subtest": "PU", "type": "single_choice"}},
		{"unknown field", map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "true", "extra": true}},
		{"invalid type", map[string]any{"subtest": "PU", "type": "essay", "stem": env.prefix + "-bad"}},
		{"blank subtest", map[string]any{"subtest": "   ", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "true"}},
		{"blank stem", map[string]any{"subtest": "PU", "type": "true_false", "stem": "   ", "short_answer": "true"}},
		{"removed difficulty field", map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "true", "difficulty": "easy"}},
		{"single empty options", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{}}},
		{"single one option", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
		}}},
		{"single zero correct", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": false, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"single two correct", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": true, "order_index": 1},
		}}},
		{"single with short answer", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "short_answer": "A", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"single duplicate labels", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": " A ", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"single duplicate orders", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 0},
		}}},
		{"single negative order", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": -1},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"empty option content", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": " ", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"empty option label", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": " ", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"option extra field", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0, "extra": 1},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"multi zero correct", map[string]any{"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-bad", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": false, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"multi with short answer", map[string]any{"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-bad", "short_answer": "A", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"true_false uppercase key", map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "TRUE"}},
		{"true_false missing key", map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad"}},
		{"true_false with options", map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-bad", "short_answer": "true", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"short_text missing key", map[string]any{"subtest": "PU", "type": "short_text", "stem": env.prefix + "-bad"}},
		{"short_text too long", map[string]any{"subtest": "PU", "type": "short_text", "stem": env.prefix + "-bad", "short_answer": strings.Repeat("x", 201)}},
		{"short_text blank key", map[string]any{"subtest": "PU", "type": "short_text", "stem": env.prefix + "-bad", "short_answer": "   "}},
		{"short_text with options", map[string]any{"subtest": "PU", "type": "short_text", "stem": env.prefix + "-bad", "short_answer": "ok", "options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
		}}},
		{"options null", map[string]any{"subtest": "PU", "type": "single_choice", "stem": env.prefix + "-bad", "options": nil}},
	}
	for _, test := range invalidCreates {
		t.Run("create/"+test.name, func(t *testing.T) {
			body := make(map[string]any, len(test.body)+1)
			for key, value := range test.body {
				body[key] = value
			}
			body["tryout_id"] = tryoutID
			response := env.request(http.MethodPost, "/v1/admin/questions", body, env.adminCookie)
			env.mustStatus(response, http.StatusUnprocessableEntity)
		})
	}

	create := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID,
		"subtest":   "PU", "type": "single_choice", "stem": env.prefix + "-patch-original",
		"explanation": "orig ex",
		"options": []any{
			map[string]any{"label": "A", "content": "orig A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "orig B", "is_correct": false, "order_index": 1},
		},
	}, env.adminCookie)
	env.mustStatus(create, http.StatusCreated)
	created := tryoutDecodeMap(t, create)
	qID := tryoutInt(t, created["id"], "question id")
	if tryoutStr(t, created["subtest"], "subtest") != "PU" || tryoutStr(t, created["type"], "type") != "single_choice" ||
		tryoutStr(t, created["stem"], "stem") != env.prefix+"-patch-original" || tryoutStr(t, created["explanation"], "explanation") != "orig ex" {
		t.Fatalf("created question mismatch: %#v", created)
	}
	if tryoutInt(t, created["tryout_id"], "created tryout_id") != tryoutID || tryoutInt(t, created["order_index"], "created order_index") != 0 {
		t.Fatalf("created question ownership mismatch: %#v", created)
	}
	if tryoutInt(t, created["created_by"], "created_by") != env.adminID {
		t.Fatalf("created_by=%v, want admin %d", created["created_by"], env.adminID)
	}
	if _, exists := created["difficulty"]; exists {
		t.Fatalf("created question leaked removed difficulty field: %#v", created)
	}
	tryoutRequireGMT7(t, created["created_at"], "question created_at")
	tryoutRequireGMT7(t, created["updated_at"], "question updated_at")
	originalOptions := tryoutArr(t, created["options"], "options")
	if len(originalOptions) != 2 {
		t.Fatalf("created options len=%d, want 2", len(originalOptions))
	}
	originalOptionIDs := []int64{
		tryoutInt(t, tryoutObj(t, originalOptions[0], "option 0")["id"], "option 0 id"),
		tryoutInt(t, tryoutObj(t, originalOptions[1], "option 1")["id"], "option 1 id"),
	}
	if tryoutBool(t, tryoutObj(t, originalOptions[0], "option 0")["is_correct"], "option 0 correct") != true ||
		tryoutBool(t, tryoutObj(t, originalOptions[1], "option 1")["is_correct"], "option 1 correct") != false {
		t.Fatal("created option correctness mismatch")
	}

	// Explicit null clears nullable fields; absent fields preserve values and IDs.
	patchNull := env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{"explanation": nil}, env.adminCookie)
	env.mustStatus(patchNull, http.StatusOK)
	patched := tryoutDecodeMap(t, patchNull)
	if patched["explanation"] != nil || tryoutStr(t, patched["stem"], "stem") != env.prefix+"-patch-original" {
		t.Fatalf("PATCH explanation:null did not preserve other fields: %#v", patched)
	}
	if _, exists := patched["difficulty"]; exists {
		t.Fatalf("PATCH response leaked removed difficulty field: %#v", patched)
	}
	patchedOptions := tryoutArr(t, patched["options"], "options after patch")
	if len(patchedOptions) != 2 ||
		tryoutInt(t, tryoutObj(t, patchedOptions[0], "opt0")["id"], "opt0 id") != originalOptionIDs[0] ||
		tryoutInt(t, tryoutObj(t, patchedOptions[1], "opt1")["id"], "opt1 id") != originalOptionIDs[1] {
		t.Fatalf("PATCH without options replaced option IDs: %#v", patchedOptions)
	}
	patchStem := env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{"stem": env.prefix + "-patch-updated"}, env.adminCookie)
	env.mustStatus(patchStem, http.StatusOK)
	patched = tryoutDecodeMap(t, patchStem)
	if tryoutStr(t, patched["stem"], "stem") != env.prefix+"-patch-updated" || patched["explanation"] != nil {
		t.Fatalf("PATCH stem did not preserve cleared fields: %#v", patched)
	}
	if _, exists := patched["difficulty"]; exists {
		t.Fatalf("PATCH stem response leaked removed difficulty field: %#v", patched)
	}
	patchOptions := tryoutArr(t, patched["options"], "options")
	if len(patchOptions) != 2 || tryoutInt(t, tryoutObj(t, patchOptions[0], "opt0")["id"], "opt0 id") != originalOptionIDs[0] {
		t.Fatal("PATCH stem unexpectedly changed options")
	}

	for _, body := range []map[string]any{
		{"stem": nil},
		{"subtest": nil},
		{"type": nil},
		{"options": nil},
		{"tryout_id": tryoutID},
		{"order_index": 0},
		{"difficulty": "easy"},
		{"difficulty": nil},
		{},
		{"unknown": true},
	} {
		env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), body, env.adminCookie), http.StatusUnprocessableEntity)
	}
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/999999999999", map[string]any{"stem": "x"}, env.adminCookie), http.StatusNotFound)
	env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions/999999999999", nil, env.adminCookie), http.StatusNotFound)
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/questions/999999999999", nil, env.adminCookie), http.StatusNotFound)

	// Supplied options atomically replace the complete option set.
	replaceOptions := env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{
		"options": []any{
			map[string]any{"label": "A", "content": "new A", "is_correct": false, "order_index": 0},
			map[string]any{"label": "B", "content": "new B", "is_correct": true, "order_index": 1},
			map[string]any{"label": "C", "content": "new C", "is_correct": false, "order_index": 2},
		},
	}, env.adminCookie)
	env.mustStatus(replaceOptions, http.StatusOK)
	replaced := tryoutDecodeMap(t, replaceOptions)
	replacedOptions := tryoutArr(t, replaced["options"], "replaced options")
	if len(replacedOptions) != 3 {
		t.Fatalf("replaced options len=%d, want 3", len(replacedOptions))
	}
	replacedIDs := make([]int64, 0, 3)
	for index, raw := range replacedOptions {
		option := tryoutObj(t, raw, "replaced option")
		replacedIDs = append(replacedIDs, tryoutInt(t, option["id"], "replaced option id"))
		wantLabel := []string{"A", "B", "C"}[index]
		if tryoutStr(t, option["label"], "label") != wantLabel || tryoutStr(t, option["content"], "content") != "new "+wantLabel ||
			tryoutBool(t, option["is_correct"], "correct") != (index == 1) {
			t.Fatalf("replaced option %d mismatch: %#v", index, option)
		}
	}
	if replacedIDs[0] == originalOptionIDs[0] || replacedIDs[1] == originalOptionIDs[1] {
		t.Fatal("changed options unexpectedly kept old option IDs")
	}
	// Invalid replacement must leave the previous option set untouched.
	atomicFailure := env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{
		"options": []any{
			map[string]any{"label": "A", "content": "bad A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "bad B", "is_correct": true, "order_index": 1},
		},
	}, env.adminCookie)
	env.mustStatus(atomicFailure, http.StatusUnprocessableEntity)
	afterFailure := env.request(http.MethodGet, "/v1/admin/questions/"+fmt.Sprint(qID), nil, env.adminCookie)
	env.mustStatus(afterFailure, http.StatusOK)
	unchanged := tryoutArr(t, tryoutDecodeMap(t, afterFailure)["options"], "options after atomic failure")
	if len(unchanged) != 3 {
		t.Fatalf("atomic option failure changed option count to %d", len(unchanged))
	}
	for index, raw := range unchanged {
		option := tryoutObj(t, raw, "unchanged option")
		if tryoutInt(t, option["id"], "id") != replacedIDs[index] || tryoutStr(t, option["content"], "content") != "new "+[]string{"A", "B", "C"}[index] {
			t.Fatalf("atomic option failure mutated existing option %d: %#v", index, option)
		}
	}

	// Type changes validate the merged result in the same transaction.
	toTrueFalse := env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{
		"type": "true_false", "short_answer": "true", "options": []any{},
	}, env.adminCookie)
	env.mustStatus(toTrueFalse, http.StatusOK)
	switched := tryoutDecodeMap(t, toTrueFalse)
	if tryoutStr(t, switched["type"], "type") != "true_false" || tryoutStr(t, switched["short_answer"], "short_answer") != "true" ||
		len(tryoutArr(t, switched["options"], "options")) != 0 {
		t.Fatalf("type switch to true_false mismatch: %#v", switched)
	}
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{"short_answer": "false"}, env.adminCookie), http.StatusOK)
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{"short_answer": "TRUE"}, env.adminCookie), http.StatusUnprocessableEntity)
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qID), map[string]any{"short_answer": nil}, env.adminCookie), http.StatusUnprocessableEntity)
	afterTrueFalse := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions/"+fmt.Sprint(qID), nil, env.adminCookie), http.StatusOK))
	if tryoutStr(t, afterTrueFalse["short_answer"], "short_answer") != "false" {
		t.Fatalf("failed true_false PATCH mutated key: %#v", afterTrueFalse)
	}

	qText := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "short_text", "stem": env.prefix + "-short", "short_answer": "New York",
	})
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qText), map[string]any{"short_answer": nil}, env.adminCookie), http.StatusUnprocessableEntity)
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qText), map[string]any{"short_answer": "   "}, env.adminCookie), http.StatusUnprocessableEntity)
	updateText := env.mustStatus(env.request(http.MethodPatch, "/v1/admin/questions/"+fmt.Sprint(qText), map[string]any{"short_answer": "London"}, env.adminCookie), http.StatusOK)
	if tryoutStr(t, tryoutDecodeMap(t, updateText)["short_answer"], "short_answer") != "London" {
		t.Fatal("short_text PATCH did not update key")
	}

	// Valid multi_choice creation with more than one correct option.
	qMulti := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "multi_choice", "stem": env.prefix + "-multi",
		"options": []any{
			map[string]any{"label": "A", "content": "A", "is_correct": true, "order_index": 0},
			map[string]any{"label": "B", "content": "B", "is_correct": false, "order_index": 1},
			map[string]any{"label": "C", "content": "C", "is_correct": true, "order_index": 2},
		},
	})
	fetched := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions/"+fmt.Sprint(qMulti), nil, env.adminCookie), http.StatusOK))
	if len(tryoutArr(t, fetched["options"], "options")) != 3 {
		t.Fatal("failed to fetch created multi_choice question")
	}
	env.mustStatus(env.request(http.MethodDelete, "/v1/admin/questions/"+fmt.Sprint(qMulti), nil, env.adminCookie), http.StatusNoContent)
}
