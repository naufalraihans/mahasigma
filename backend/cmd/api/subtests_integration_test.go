package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTryoutSubtestsAdminValidationAndPublishGates(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})

	tryoutID, slug := env.createTryout("subtest-admin", true, 10)
	detailURL := fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID)
	subtestsURL := fmt.Sprintf("/v1/admin/tryouts/%d/subtests", tryoutID)
	adminDetail := func() map[string]any {
		t.Helper()
		return tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, detailURL, nil, env.adminCookie), http.StatusOK))
	}
	putSubtests := func(body any) *tryoutResponse {
		t.Helper()
		return env.request(http.MethodPut, subtestsURL, body, env.adminCookie)
	}
	requireDetail := func(stage string, wantNames []string, wantDurations []int64, wantTotal int64) {
		t.Helper()
		detail := adminDetail()
		if tryoutInt(t, detail["duration_minutes"], stage+" duration") != wantTotal {
			t.Fatalf("%s duration_minutes=%v, want %d", stage, detail["duration_minutes"], wantTotal)
		}
		subtests := tryoutArr(t, detail["subtests"], stage+" subtests")
		if len(subtests) != len(wantNames) {
			t.Fatalf("%s subtests len=%d, want %d: %#v", stage, len(subtests), len(wantNames), subtests)
		}
		for index, raw := range subtests {
			item := tryoutObj(t, raw, stage+" subtest")
			if tryoutStr(t, item["name"], "name") != wantNames[index] ||
				tryoutInt(t, item["duration_minutes"], "duration_minutes") != wantDurations[index] ||
				tryoutInt(t, item["order_index"], "order_index") != int64(index) {
				t.Fatalf("%s subtest[%d]=%#v, want name=%s dur=%d order=%d", stage, index, item, wantNames[index], wantDurations[index], index)
			}
			if tryoutInt(t, item["id"], "subtest id") <= 0 {
				t.Fatalf("%s subtest[%d] missing id: %#v", stage, index, item)
			}
			if _, ok := item["question_count"]; !ok {
				t.Fatalf("%s subtest[%d] missing question_count: %#v", stage, index, item)
			}
		}
	}

	requireDetail("initial draft", nil, nil, 10)

	// Strict body validation for PUT subtests.
	strictInvalid := []string{
		``, `null`, `[]`, `"x"`, `{}`, `{"subtests":null}`, `{"subtests":"x"}`,
		`{"subtests":[{"name":"PU"}]}`,
		`{"subtests":[{"name":"PU","duration_minutes":10,"extra":1}]}`,
		`{"subtests":[{"name":"PU","duration_minutes":"10"}]}`,
		`{"subtests":[{"name":"PU","duration_minutes":1.5}]}`,
		`{"subtests":[{"name":1,"duration_minutes":10}]}`,
		`{"subtests":[{"name":"PU","duration_minutes":10}],"extra":true}`,
		`{"subtests":[{"name":"PU","duration_minutes":10}]} {"subtests":[]}`,
	}
	for index, raw := range strictInvalid {
		response := env.request(http.MethodPut, subtestsURL, raw, env.adminCookie)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"VALIDATION_ERROR"`) {
			t.Fatalf("strict subtests body %d status=%d body=%s, want 422 VALIDATION_ERROR", index, response.Code, response.Body.String())
		}
	}
	// Too many subtests exceeds the strict array cap.
	many := make([]string, 0, 51)
	for index := 0; index < 51; index++ {
		many = append(many, fmt.Sprintf(`{"name":"S%d","duration_minutes":1}`, index))
	}
	env.mustError(env.request(http.MethodPut, subtestsURL, `{"subtests":[`+strings.Join(many, ",")+`]}`, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Semantic validation (all 422, no partial mutation).
	invalidPayloads := []map[string]any{
		{"subtests": []any{map[string]any{"name": "   ", "duration_minutes": 10}}},
		{"subtests": []any{
			map[string]any{"name": "PU", "duration_minutes": 10},
			map[string]any{"name": " PU ", "duration_minutes": 5},
		}},
		{"subtests": []any{map[string]any{"name": "PU", "duration_minutes": 0}}},
		{"subtests": []any{map[string]any{"name": "PU", "duration_minutes": -5}}},
		{"subtests": []any{map[string]any{"name": "PU", "duration_minutes": 2147483648}}},
		{"subtests": []any{map[string]any{"name": strings.Repeat("x", 101), "duration_minutes": 10}}},
		{"subtests": []any{
			map[string]any{"name": "HUGE", "duration_minutes": 2147483647},
			map[string]any{"name": "EXTRA", "duration_minutes": 1},
		}},
	}
	for index, payload := range invalidPayloads {
		response := putSubtests(payload)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"VALIDATION_ERROR"`) {
			t.Fatalf("invalid subtests payload %d status=%d body=%s, want 422 VALIDATION_ERROR", index, response.Code, response.Body.String())
		}
	}
	requireDetail("after invalid payloads", nil, nil, 10)
	env.mustError(env.request(http.MethodPut, "/v1/admin/tryouts/999999999/subtests", map[string]any{"subtests": []any{}}, env.adminCookie), http.StatusNotFound, "NOT_FOUND")
	env.mustError(env.request(http.MethodPut, "/v1/admin/tryouts/not-a-number/subtests", map[string]any{"subtests": []any{}}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Ordered replace trims names and synchronizes duration_minutes to the sum.
	first := env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": " PU ", "duration_minutes": 20},
		map[string]any{"name": "Pengetahuan Kuantitatif", "duration_minutes": 15},
	}}), http.StatusOK)
	firstBody := tryoutDecodeMap(t, first)
	if tryoutInt(t, firstBody["duration_minutes"], "first total duration") != 35 {
		t.Fatalf("first replace duration=%v, want 35", firstBody["duration_minutes"])
	}
	requireDetail("after first replace", []string{"PU", "Pengetahuan Kuantitatif"}, []int64{20, 15}, 35)

	// Array order defines order_index.
	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "Pengetahuan Kuantitatif", "duration_minutes": 15},
		map[string]any{"name": "PU", "duration_minutes": 20},
	}}), http.StatusOK)
	requireDetail("after reorder", []string{"Pengetahuan Kuantitatif", "PU"}, []int64{15, 20}, 35)

	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 20},
		map[string]any{"name": "PPU", "duration_minutes": 10},
		map[string]any{"name": "PK", "duration_minutes": 5},
	}}), http.StatusOK)
	requireDetail("after three subtests", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)

	// Manual duration_minutes cannot drift while subtests exist.
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 99}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireDetail("after rejected duration patch", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)
	env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"title": "Retitled"}, env.adminCookie), http.StatusOK)
	requireDetail("after title patch", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)

	// Empty list is allowed for draft: clears subtests and preserves the draft's
	// current duration_minutes legacy value; manual duration PATCH becomes
	// available again while no subtests exist.
	emptied := tryoutDecodeMap(t, env.mustStatus(putSubtests(map[string]any{"subtests": []any{}}), http.StatusOK))
	if len(tryoutArr(t, emptied["subtests"], "emptied subtests")) != 0 || tryoutInt(t, emptied["duration_minutes"], "emptied duration") != 35 {
		t.Fatalf("empty subtests replace mismatch: %#v", emptied)
	}
	// Creating a question without configured subtests is rejected.
	env.mustError(env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "PU", "type": "true_false", "stem": env.prefix + "-sub-no-config", "short_answer": "true",
	}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// Legacy draft duration accepts 0..2147483647 while no subtests exist.
	env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 0}, env.adminCookie), http.StatusOK)
	if detail := adminDetail(); tryoutInt(t, detail["duration_minutes"], "zero draft duration") != 0 {
		t.Fatalf("zero draft duration=%v, want 0", detail["duration_minutes"])
	}
	env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 42}, env.adminCookie), http.StatusOK)
	detail := adminDetail()
	if tryoutInt(t, detail["duration_minutes"], "manual draft duration") != 42 {
		t.Fatalf("manual draft duration=%v, want 42", detail["duration_minutes"])
	}
	// Restore subtests; sum overrides the manual 42 again.
	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 20},
		map[string]any{"name": "PPU", "duration_minutes": 10},
		map[string]any{"name": "PK", "duration_minutes": 5},
	}}), http.StatusOK)
	requireDetail("restored subtests", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)

	// Question create validates subtest membership (trimmed exact names only).
	unknownQuestion := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "Tidak Ada", "type": "true_false", "stem": env.prefix + "-sub-unknown", "short_answer": "true",
	}, env.adminCookie)
	env.mustError(unknownQuestion, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	whitespaceQuestion := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": " PU ", "type": "true_false", "stem": env.prefix + "-sub-space", "short_answer": "true",
	}, env.adminCookie)
	env.mustError(whitespaceQuestion, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	qPU := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-sub-pu", "short_answer": "true",
	})
	qPPU := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "true_false", "stem": env.prefix + "-sub-ppu", "short_answer": "false",
	})
	qPK := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PK", "type": "true_false", "stem": env.prefix + "-sub-pk", "short_answer": "true",
	})
	counts := func(stage string, want ...int64) {
		t.Helper()
		subtests := tryoutArr(t, adminDetail()["subtests"], stage+" subtests")
		for index, raw := range subtests {
			item := tryoutObj(t, raw, stage+" subtest")
			if tryoutInt(t, item["question_count"], stage+" question_count") != want[index] {
				t.Fatalf("%s subtest[%d] question_count=%v, want %d", stage, index, item["question_count"], want[index])
			}
		}
	}
	counts("one per subtest", 1, 1, 1)

	// Draft tryout without subtests refuses questions entirely.
	noSubtestTryout, _ := env.createTryout("no-subtest-draft", true, 1)
	env.mustError(env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": noSubtestTryout, "subtest": "PU", "type": "true_false", "stem": env.prefix + "-no-sub-q", "short_answer": "true",
	}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Publish gate 1: every configured subtest must have at least one question.
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qPK), nil, env.adminCookie), http.StatusNoContent)
	counts("pk deleted", 1, 1, 0)
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if status := adminDetail()["status"]; status != "draft" {
		t.Fatalf("failed publish changed status to %v", status)
	}
	qPK = env.createQuestion(tryoutID, map[string]any{
		"subtest": "PK", "type": "true_false", "stem": env.prefix + "-sub-pk-recreated", "short_answer": "true",
	})

	// Publish gate 2: replacing subtests may orphan draft questions, which blocks
	// publish and blocks question edits until the label matches a configured subtest.
	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 20},
		map[string]any{"name": "PPU", "duration_minutes": 10},
	}}), http.StatusOK)
	requireDetail("pk removed from config", []string{"PU", "PPU"}, []int64{20, 10}, 30)
	env.mustError(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPK), map[string]any{"stem": env.prefix + "-sub-pk-edit"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 20},
		map[string]any{"name": "PPU", "duration_minutes": 10},
		map[string]any{"name": "PK", "duration_minutes": 5},
	}}), http.StatusOK)
	requireDetail("pk restored to config", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)

	// Publish gate 3: draft questions block publish until explicitly ready.
	draftQuestion := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "status": "draft", "stem": env.prefix + "-sub-draft",
	})
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// A draft question cannot be moved to an unconfigured subtest even before readiness checks.
	env.mustError(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", draftQuestion), map[string]any{"subtest": "Nope"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", draftQuestion), map[string]any{"short_answer": "true", "status": "ready"}, env.adminCookie), http.StatusOK)

	// All gates satisfied: publish succeeds and detail/public detail expose ordered subtests.
	env.publish(tryoutID)
	published := adminDetail()
	if tryoutStr(t, published["status"], "published status") != "published" || tryoutInt(t, published["duration_minutes"], "published duration") != 35 {
		t.Fatalf("published detail mismatch: %#v", published)
	}
	counts("published", 2, 1, 1)

	publicResp := env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, publicResp.Body.String())
	publicDetail := tryoutDecodeMap(t, publicResp)
	if tryoutInt(t, publicDetail["duration_minutes"], "public duration") != 35 {
		t.Fatalf("public detail duration=%v, want 35", publicDetail["duration_minutes"])
	}
	publicSubtests := tryoutArr(t, publicDetail["subtests"], "public subtests")
	if len(publicSubtests) != 3 {
		t.Fatalf("public subtests len=%d, want 3: %#v", len(publicSubtests), publicSubtests)
	}
	for index, want := range []struct {
		name string
		dur  int64
	}{{"PU", 20}, {"PPU", 10}, {"PK", 5}} {
		item := tryoutObj(t, publicSubtests[index], "public subtest")
		if tryoutStr(t, item["name"], "public name") != want.name || tryoutInt(t, item["duration_minutes"], "public duration") != want.dur ||
			tryoutInt(t, item["order_index"], "public order") != int64(index) {
			t.Fatalf("public subtest[%d]=%#v, want %+v", index, item, want)
		}
		if _, leaked := item["question_count"]; leaked {
			t.Fatalf("public subtest should stay compact without question_count: %#v", item)
		}
	}

	// Published tryout locks the subtest list and derived duration.
	env.mustError(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 5},
	}}), http.StatusConflict, "TRYOUT_PUBLISHED")
	env.mustError(putSubtests(map[string]any{"subtests": []any{}}), http.StatusConflict, "TRYOUT_PUBLISHED")
	requireDetail("after locked replace", []string{"PU", "PPU", "PK"}, []int64{20, 10, 5}, 35)
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 100}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Published question rules for subtest membership.
	env.mustError(env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "Unknown", "type": "true_false", "stem": env.prefix + "-pub-unknown", "short_answer": "true",
	}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPPU), map[string]any{"subtest": "PU"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.mustError(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPU), map[string]any{"subtest": "Nope"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// qPPU is the only PPU question: deleting it is rejected.
	env.mustError(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qPPU), nil, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// Adding another ready PPU question makes moving the extra question to PU
	// allowed (PPU keeps qPPU) and then deleting it from PU allowed (PU still
	// has other questions).
	qPPU2 := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "true_false", "stem": env.prefix + "-sub-ppu2", "short_answer": "true",
	})
	env.mustStatus(env.request(http.MethodPatch, fmt.Sprintf("/v1/admin/questions/%d", qPPU2), map[string]any{"subtest": "PU"}, env.adminCookie), http.StatusOK)
	counts("after moving qPPU2", 3, 1, 1)
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/questions/%d", qPPU2), nil, env.adminCookie), http.StatusNoContent)
	counts("after deleting extra PU question", 2, 1, 1)

	// Unpublish unlocks subtest edits again; attempts snapshot independently.
	env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"status": "draft"}, env.adminCookie), http.StatusOK)
	env.mustStatus(putSubtests(map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 7},
		map[string]any{"name": "PK", "duration_minutes": 3},
	}}), http.StatusOK)
	requireDetail("after unpublish replace", []string{"PU", "PK"}, []int64{7, 3}, 10)
}

func TestTryoutCreateWithoutDurationAndDerivedTotal(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})

	slug := env.prefix + "-no-duration"
	createResp := env.mustStatus(env.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": slug, "title": "Tryout tanpa durasi", "is_free": true, "status": "draft",
	}, env.adminCookie), http.StatusCreated)
	created := tryoutDecodeMap(t, createResp)
	tryoutID := tryoutInt(t, created["id"], "created id")
	if tryoutInt(t, created["duration_minutes"], "created duration") != 0 || tryoutStr(t, created["status"], "created status") != "draft" {
		t.Fatalf("create without duration mismatch: %#v", created)
	}
	detailURL := fmt.Sprintf("/v1/admin/tryouts/%d", tryoutID)
	subtestsURL := fmt.Sprintf("/v1/admin/tryouts/%d/subtests", tryoutID)
	adminDetail := func() map[string]any {
		t.Helper()
		return tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, detailURL, nil, env.adminCookie), http.StatusOK))
	}
	if detail := adminDetail(); tryoutInt(t, detail["duration_minutes"], "initial duration") != 0 || len(tryoutArr(t, detail["subtests"], "initial subtests")) != 0 {
		t.Fatalf("new draft should start with duration 0 and no subtests: %#v", detail)
	}

	// Metadata PATCH without duration keeps the neutral value; publish gate still requires subtests.
	renamed := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"title": "Tryout baru"}, env.adminCookie), http.StatusOK))
	if tryoutInt(t, renamed["duration_minutes"], "renamed duration") != 0 || tryoutStr(t, renamed["title"], "renamed title") != "Tryout baru" {
		t.Fatalf("metadata patch mismatch: %#v", renamed)
	}
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if status := adminDetail()["status"]; status != "draft" {
		t.Fatalf("publish without subtests mutated status to %v", status)
	}

	// Negative and overflow durations are rejected on create and PATCH.
	for _, body := range []map[string]any{
		{"slug": env.prefix + "-neg-duration", "title": "Neg", "duration_minutes": -1, "is_free": true, "status": "draft"},
		{"slug": env.prefix + "-overflow-duration", "title": "Big", "duration_minutes": 2147483648, "is_free": true, "status": "draft"},
	} {
		env.mustError(env.request(http.MethodPost, "/v1/admin/tryouts", body, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	for _, body := range []map[string]any{{"duration_minutes": -1}, {"duration_minutes": 2147483648}} {
		env.mustError(env.request(http.MethodPatch, detailURL, body, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}

	// Explicit 0 is accepted on a draft without subtests; positive legacy duration
	// is accepted on create only as an initial draft value and is overridden by subtest save.
	zeroPatched := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 0}, env.adminCookie), http.StatusOK))
	if tryoutInt(t, zeroPatched["duration_minutes"], "zero patched duration") != 0 {
		t.Fatalf("zero duration patch mismatch: %#v", zeroPatched)
	}
	legacyCreated := env.mustStatus(env.request(http.MethodPost, "/v1/admin/tryouts", map[string]any{
		"slug": env.prefix + "-legacy-duration", "title": "Legacy", "duration_minutes": 45, "is_free": true, "status": "draft",
	}, env.adminCookie), http.StatusCreated)
	legacyBody := tryoutDecodeMap(t, legacyCreated)
	legacyID := tryoutInt(t, legacyBody["id"], "legacy id")
	if tryoutInt(t, legacyBody["duration_minutes"], "legacy duration") != 45 {
		t.Fatalf("legacy positive duration create mismatch: %s", legacyCreated.Body.String())
	}
	legacySubtests := env.mustSetSubtests(legacyID, subtestSpec{"PU", 12}, subtestSpec{"PK", 8})
	if tryoutInt(t, legacySubtests["duration_minutes"], "legacy synced duration") != 20 {
		t.Fatalf("legacy draft duration not synced to subtest sum: %#v", legacySubtests)
	}
	env.mustStatus(env.request(http.MethodDelete, fmt.Sprintf("/v1/admin/tryouts/%d", legacyID), nil, env.adminCookie), http.StatusNoContent)

	// Saving subtests synchronizes duration_minutes to the sum.
	saved := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodPut, subtestsURL, map[string]any{"subtests": []any{
		map[string]any{"name": "PU", "duration_minutes": 20},
		map[string]any{"name": "PPU", "duration_minutes": 15},
	}}, env.adminCookie), http.StatusOK))
	if tryoutInt(t, saved["duration_minutes"], "synced duration") != 35 {
		t.Fatalf("subtest save duration=%v, want 35", saved["duration_minutes"])
	}
	// Manual duration PATCH is rejected once subtests exist.
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"duration_minutes": 99}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Publish gate still requires ready questions for every subtest.
	env.mustError(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	env.createQuestion(tryoutID, map[string]any{"subtest": "PU", "type": "true_false", "stem": env.prefix + "-nodur-pu", "short_answer": "true"})
	env.createQuestion(tryoutID, map[string]any{"subtest": "PPU", "type": "true_false", "stem": env.prefix + "-nodur-ppu", "short_answer": "false"})

	// Simulate legacy/manual duration drift in storage; publish recomputes it from subtests.
	if _, err := env.pool.Exec(context.Background(), `UPDATE tryouts SET duration_minutes = 999 WHERE id = $1`, tryoutID); err != nil {
		t.Fatalf("seed duration drift: %v", err)
	}
	published := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodPatch, detailURL, map[string]any{"status": "published"}, env.adminCookie), http.StatusOK))
	if tryoutStr(t, published["status"], "published status") != "published" || tryoutInt(t, published["duration_minutes"], "published duration") != 35 {
		t.Fatalf("published tryout should recompute duration from subtests: %#v", published)
	}
	publicDetail := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK))
	if tryoutInt(t, publicDetail["duration_minutes"], "public duration") != 35 {
		t.Fatalf("public detail duration=%v, want 35", publicDetail["duration_minutes"])
	}
}

func TestLegacyAttemptWithoutSubtestSnapshotStillWorks(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("legacy-in-progress", true, 2)

	insertLegacyAttempt := func(expiresOffset string) (int64, int64) {
		t.Helper()
		var attemptID int64
		const questionID int64 = 8800000000000001
		if err := env.pool.QueryRow(context.Background(), `
			INSERT INTO tryout_attempts (user_id, tryout_id, status, started_at, expires_at, total_questions)
			VALUES ($1, $2, 'in_progress', clock_timestamp(), clock_timestamp() + $3::interval, 1)
			RETURNING id`, env.userID, tryoutID, expiresOffset).Scan(&attemptID); err != nil {
			t.Fatalf("insert legacy attempt fixture: %v", err)
		}
		if _, err := env.pool.Exec(context.Background(), `
			INSERT INTO attempt_question_snapshots
			    (attempt_id, question_id, order_index, subtest, type, stem, short_answer, options, weight)
			VALUES ($1, $2, 0, 'PU', 'true_false', $3, 'true', '[]'::jsonb, 1)`,
			attemptID, questionID, env.prefix+"-legacy-snapshot"); err != nil {
			t.Fatalf("insert legacy snapshot fixture: %v", err)
		}
		return attemptID, questionID
	}

	// Legacy in-progress attempt resumes through start, exposes all snapshot
	// questions, saves answers, and rejects subtest endpoints with a clear 409.
	legacyID, legacyQuestionID := insertLegacyAttempt("2 minutes")
	resumed := env.mustStatus(env.start(slug, env.userCookie), http.StatusOK)
	resumedBody := tryoutDecodeMap(t, resumed)
	if tryoutInt(t, resumedBody["id"], "resumed legacy id") != legacyID || tryoutStr(t, resumedBody["status"], "legacy status") != "in_progress" ||
		resumedBody["expires_at"] == nil || resumedBody["current_subtest"] != nil || len(tryoutArr(t, resumedBody["subtests"], "legacy subtests")) != 0 ||
		len(tryoutArr(t, resumedBody["questions"], "legacy questions")) != 1 {
		t.Fatalf("legacy resume mismatch: %#v", resumedBody)
	}
	tryoutRequireGMT7(t, resumedBody["expires_at"], "legacy attempt expires_at")
	saved := tryoutDecodeMap(t, env.mustStatus(env.answerStrings(legacyID, legacyQuestionID, []string{"true"}, env.userCookie), http.StatusOK))
	if saved["expires_at"] == nil || saved["current_subtest"] != nil || saved["subtest_expires_at"] != nil || tryoutStr(t, saved["status"], "legacy save status") != "in_progress" {
		t.Fatalf("legacy answer sync fields mismatch: %#v", saved)
	}
	env.mustError(env.finishSubtest(legacyID, env.userCookie), http.StatusConflict, "SUBTEST_NOT_SUPPORTED")
	env.mustError(env.startSubtest(legacyID, env.userCookie), http.StatusConflict, "SUBTEST_NOT_SUPPORTED")
	legacyResult := tryoutDecodeMap(t, env.mustStatus(env.submit(legacyID, env.userCookie), http.StatusOK))
	if tryoutStr(t, legacyResult["status"], "legacy submit status") != "submitted" || !tryoutApproxValue(t, legacyResult["score"], 100) {
		t.Fatalf("legacy submit result mismatch: %#v", legacyResult)
	}
	env.mustError(env.answerStrings(legacyID, legacyQuestionID, []string{"false"}, env.userCookie), http.StatusConflict, "ATTEMPT_FINAL")

	// Legacy attempt past its global expires_at lazily expires on GET and answer.
	expiredID, expiredQuestionID := insertLegacyAttempt("-1 minute")
	expiredBody := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, fmt.Sprintf("/v1/user/attempts/%d", expiredID), nil, env.userCookie), http.StatusOK))
	if tryoutStr(t, expiredBody["status"], "legacy expired status") != "expired" || expiredBody["expires_at"] == nil ||
		len(tryoutArr(t, expiredBody["questions"], "legacy expired questions")) != 0 || len(tryoutArr(t, expiredBody["answers"], "legacy expired answers")) != 0 {
		t.Fatalf("legacy lazy expiry mismatch: %#v", expiredBody)
	}
	expiredSaveID, expiredSaveQuestionID := insertLegacyAttempt("-1 minute")
	env.mustError(env.answerStrings(expiredSaveID, expiredSaveQuestionID, []string{"true"}, env.userCookie), http.StatusConflict, "ATTEMPT_EXPIRED")
	if state := env.attemptState(expiredSaveID); state.Status != "expired" || state.SubmittedAt == nil {
		t.Fatalf("legacy expired save did not finalize: %+v", state)
	}
	_ = expiredQuestionID
}

func TestTryoutUserDetailHidesSubtestDataForLockedTryout(t *testing.T) {
	env := newTryoutEnv(t, map[string]float64{})
	tryoutID, slug := env.createTryout("subtest-locked", false, 4)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 2}, subtestSpec{"PPU", 2})
	env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-locked-pu", "short_answer": "true",
	})
	env.createQuestion(tryoutID, map[string]any{
		"subtest": "PPU", "type": "true_false", "stem": env.prefix + "-locked-ppu", "short_answer": "true",
	})
	env.publish(tryoutID)
	// Public detail exposes the ordered subtest metadata to users without access,
	// while full question payloads remain hidden.
	detail := env.mustStatus(env.request(http.MethodGet, "/v1/user/tryouts/"+slug, nil, env.userCookie), http.StatusOK)
	tryoutRequireNoKeyLeak(t, detail.Body.String())
	body := tryoutDecodeMap(t, detail)
	if tryoutBool(t, body["has_access"], "has_access") || len(tryoutArr(t, body["subtests"], "locked subtests")) != 2 {
		t.Fatalf("locked tryout detail mismatch: %s", detail.Body.String())
	}
	if strings.Contains(detail.Body.String(), env.prefix+"-locked-pu") {
		t.Fatalf("public detail leaked question content: %s", detail.Body.String())
	}
	// Start gate independently validates subtest setup: rename a configured
	// subtest via direct SQL to simulate inconsistent published data and expect
	// 404 on a free tryout.
	freeID, freeSlug := env.createTryout("subtest-free-gate", true, 2)
	env.mustSetSubtests(freeID, subtestSpec{"PU", 1}, subtestSpec{"PPU", 1})
	env.createQuestion(freeID, map[string]any{
		"subtest": "PU", "type": "true_false", "stem": env.prefix + "-gate-pu", "short_answer": "true",
	})
	env.createQuestion(freeID, map[string]any{
		"subtest": "PPU", "type": "true_false", "stem": env.prefix + "-gate-ppu", "short_answer": "true",
	})
	env.publish(freeID)
	if _, err := env.pool.Exec(t.Context(), `UPDATE tryout_subtests SET name = 'ORPHAN' WHERE tryout_id = $1 AND name = 'PPU'`, freeID); err != nil {
		t.Fatalf("simulate inconsistent subtest config: %v", err)
	}
	env.mustStatus(env.start(freeSlug, env.userCookie), http.StatusNotFound)
}
