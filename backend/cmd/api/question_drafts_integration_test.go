package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

func TestQuestionDraftWorkflowAndLearnerGatesPostgres(t *testing.T) {
	env := newTryoutEnv(t, nil)
	tryoutID, slug := env.createTryout("draft-gate", true, 1)
	env.mustSetSubtests(tryoutID, subtestSpec{"PU", 1})

	strictReady := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "PU", "type": "true_false", "stem": env.prefix + "-strict-no-key",
	}, env.adminCookie)
	env.mustStatus(strictReady, http.StatusUnprocessableEntity)

	draftID := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "status": "draft",
		"stem": "<p>Draft</p><script>alert(1)</script>",
	})
	detail := env.request(http.MethodGet, "/v1/admin/questions/"+strconv.FormatInt(draftID, 10), nil, env.adminCookie)
	env.mustStatus(detail, http.StatusOK)
	draft := tryoutDecodeMap(t, detail)
	if draft["status"] != "draft" || draft["short_answer"] != nil || draft["stem"] != "<p>Draft</p>" ||
		tryoutInt(t, draft["tryout_id"], "draft tryout_id") != tryoutID || tryoutInt(t, draft["order_index"], "draft order_index") != 0 {
		t.Fatalf("draft detail did not preserve explicit incomplete state, ownership, and sanitize HTML: %#v", draft)
	}

	listed := env.request(http.MethodGet, fmt.Sprintf("/v1/admin/questions?tryout_id=%d&status=draft&page=1&per_page=10", tryoutID), nil, env.adminCookie)
	env.mustStatus(listed, http.StatusOK)
	if !containsQuestionID(t, tryoutDecodeMap(t, listed)["data"], draftID) {
		t.Fatalf("draft question #%d missing from filtered admin list: %s", draftID, listed.Body.String())
	}

	// A draft tryout may own a draft question, but publishing must be rejected
	// while any owned question is still a draft.
	publish := env.request(http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "published"}, env.adminCookie)
	env.mustStatus(publish, http.StatusUnprocessableEntity)
	// Simulate an inconsistent published fixture via direct SQL to verify the
	// attempt-start gate independently of the publish endpoint.
	if _, err := env.pool.Exec(context.Background(), `UPDATE tryouts SET status = 'published' WHERE id = $1`, tryoutID); err != nil {
		t.Fatal("make inconsistent published fixture for attempt gate")
	}
	start := env.start(slug, env.userCookie)
	env.mustStatus(start, http.StatusNotFound)
	var attempts int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM tryout_attempts WHERE tryout_id = $1`, tryoutID).Scan(&attempts); err != nil {
		t.Fatal("count attempt rows after rejected draft start")
	}
	if attempts != 0 {
		t.Fatalf("draft tryout started %d learner attempts", attempts)
	}
	restoreDraft := env.request(http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "draft"}, env.adminCookie)
	env.mustStatus(restoreDraft, http.StatusOK)

	completeID := env.createQuestion(tryoutID, map[string]any{
		"subtest": "PU", "type": "true_false", "status": "draft", "stem": "Pernyataan untuk dilengkapi",
	})
	invalidReady := env.request(http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(completeID, 10), map[string]any{"status": "ready"}, env.adminCookie)
	env.mustStatus(invalidReady, http.StatusUnprocessableEntity)
	complete := env.request(http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(completeID, 10), map[string]any{
		"short_answer": "true", "status": "ready",
	}, env.adminCookie)
	env.mustStatus(complete, http.StatusOK)
	completed := tryoutDecodeMap(t, complete)
	if completed["status"] != "ready" || completed["short_answer"] != "true" {
		t.Fatalf("explicit completion did not transition draft to ready: %#v", completed)
	}
	// Another draft question still blocks publishing.
	env.mustStatus(env.request(http.MethodPatch, "/v1/admin/tryouts/"+strconv.FormatInt(tryoutID, 10), map[string]any{"status": "published"}, env.adminCookie), http.StatusUnprocessableEntity)

	finishDraft := env.request(http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(draftID, 10), map[string]any{
		"short_answer": "true", "status": "ready",
	}, env.adminCookie)
	env.mustStatus(finishDraft, http.StatusOK)
	env.publish(tryoutID)

	// Published tryout invariant: demoting a question to draft is forbidden,
	// while ready content edits remain allowed.
	demote := env.request(http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(draftID, 10), map[string]any{"status": "draft"}, env.adminCookie)
	env.mustError(demote, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	stillReady := tryoutDecodeMap(t, env.mustStatus(env.request(http.MethodGet, "/v1/admin/questions/"+strconv.FormatInt(draftID, 10), nil, env.adminCookie), http.StatusOK))
	if stillReady["status"] != "ready" {
		t.Fatalf("failed draft demotion mutated status: %#v", stillReady)
	}
	contentUpdate := env.request(http.MethodPatch, "/v1/admin/questions/"+strconv.FormatInt(draftID, 10), map[string]any{"stem": env.prefix + "-updated-ready"}, env.adminCookie)
	env.mustStatus(contentUpdate, http.StatusOK)
	if updated := tryoutDecodeMap(t, contentUpdate); updated["status"] != "ready" || updated["stem"] != env.prefix+"-updated-ready" {
		t.Fatalf("ready content PATCH on published tryout failed: %#v", updated)
	}
	createDraftInPublished := env.request(http.MethodPost, "/v1/admin/questions", map[string]any{
		"tryout_id": tryoutID, "subtest": "PU", "type": "true_false", "status": "draft", "stem": env.prefix + "-pub-draft",
	}, env.adminCookie)
	env.mustError(createDraftInPublished, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func containsQuestionID(t *testing.T, value any, id int64) bool {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		return false
	}
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if ok && int64(item["id"].(float64)) == id {
			return true
		}
	}
	return false
}
