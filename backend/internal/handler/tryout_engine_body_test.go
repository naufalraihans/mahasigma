package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQuestionBodySchemaSeparatesCreateAndUpdateOwnershipFields(t *testing.T) {
	if _, ok := questionCreateSchema()["tryout_id"]; !ok {
		t.Fatal("create question schema must accept tryout_id")
	}
	updateSchema := questionUpdateSchema()
	for _, field := range []string{"tryout_id", "order_index", "difficulty"} {
		if _, ok := updateSchema[field]; ok {
			t.Fatalf("update question schema must reject %q", field)
		}
	}
	if _, ok := questionCreateSchema()["difficulty"]; ok {
		t.Fatal("create question schema must reject removed difficulty field")
	}

	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusNoContent)
	})
	handler := StrictTryoutEngineRequestBodies(next)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"create missing tryout_id", http.MethodPost, "/v1/admin/questions", `{"subtest":"PU","type":"true_false","stem":"x","short_answer":"true"}`, http.StatusUnprocessableEntity},
		{"create accepts tryout_id", http.MethodPost, "/v1/admin/questions", `{"tryout_id":7,"subtest":"PU","type":"true_false","stem":"x","short_answer":"true"}`, http.StatusNoContent},
		{"create rejects difficulty", http.MethodPost, "/v1/admin/questions", `{"tryout_id":7,"subtest":"PU","type":"true_false","stem":"x","short_answer":"true","difficulty":"easy"}`, http.StatusUnprocessableEntity},
		{"patch rejects tryout_id", http.MethodPatch, "/v1/admin/questions/1", `{"tryout_id":7}`, http.StatusUnprocessableEntity},
		{"patch rejects order_index", http.MethodPatch, "/v1/admin/questions/1", `{"order_index":1}`, http.StatusUnprocessableEntity},
		{"patch accepts content", http.MethodPatch, "/v1/admin/questions/1", `{"status":"ready"}`, http.StatusNoContent},
		{"patch rejects difficulty", http.MethodPatch, "/v1/admin/questions/1", `{"difficulty":"easy"}`, http.StatusUnprocessableEntity},
		{"patch rejects difficulty null", http.MethodPatch, "/v1/admin/questions/1", `{"difficulty":null}`, http.StatusUnprocessableEntity},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
	if nextCalls != 2 {
		t.Fatalf("next handler calls=%d, want 2", nextCalls)
	}
}

func TestTryoutCreateBodySchemaMakesDurationOptional(t *testing.T) {
	if _, _, ok := tryoutEngineRequestSchema(mustRequest(http.MethodPost, "/v1/admin/tryouts")); !ok {
		t.Fatal("POST tryout route not handled by strict body middleware")
	}
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusNoContent)
	})
	handler := StrictTryoutEngineRequestBodies(next)
	cases := []struct {
		name string
		body string
		want int
	}{
		{"omitted duration accepted", `{"slug":"draft","title":"Draft","is_free":true,"status":"draft"}`, http.StatusNoContent},
		{"legacy duration accepted", `{"slug":"draft","title":"Draft","duration_minutes":45,"is_free":true,"status":"draft"}`, http.StatusNoContent},
		{"zero duration accepted by strict body", `{"slug":"draft","title":"Draft","duration_minutes":0,"is_free":true,"status":"draft"}`, http.StatusNoContent},
		{"negative duration reaches usecase validation", `{"slug":"draft","title":"Draft","duration_minutes":-1,"is_free":true,"status":"draft"}`, http.StatusNoContent},
		{"missing slug", `{"title":"Draft","is_free":true,"status":"draft"}`, http.StatusUnprocessableEntity},
		{"missing is_free", `{"slug":"draft","title":"Draft","status":"draft"}`, http.StatusUnprocessableEntity},
		{"missing status", `{"slug":"draft","title":"Draft","is_free":true}`, http.StatusUnprocessableEntity},
		{"duration wrong type", `{"slug":"draft","title":"Draft","duration_minutes":"45","is_free":true,"status":"draft"}`, http.StatusUnprocessableEntity},
		{"duration overflow int32", `{"slug":"draft","title":"Draft","duration_minutes":2147483648,"is_free":true,"status":"draft"}`, http.StatusUnprocessableEntity},
		{"unknown field", `{"slug":"draft","title":"Draft","is_free":true,"status":"draft","extra":1}`, http.StatusUnprocessableEntity},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/v1/admin/tryouts", strings.NewReader(test.body))
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
	if nextCalls != 4 {
		t.Fatalf("next handler calls=%d, want 4", nextCalls)
	}
}

func TestSubtestBodySchemaIsStrict(t *testing.T) {
	if _, _, ok := tryoutEngineRequestSchema(mustRequest(http.MethodPut, "/v1/admin/tryouts/7/subtests")); !ok {
		t.Fatal("PUT subtests route not handled by strict body middleware")
	}
	if _, _, ok := tryoutEngineRequestSchema(mustRequest(http.MethodPost, "/v1/user/attempts/9/subtests/start")); ok {
		t.Fatal("no-body subtest start route must not require a JSON body")
	}

	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusNoContent)
	})
	handler := StrictTryoutEngineRequestBodies(next)
	cases := []struct {
		name string
		body string
		want int
	}{
		{"valid ordered list", `{"subtests":[{"name":"PU","duration_minutes":20},{"name":"PK","duration_minutes":15}]}`, http.StatusNoContent},
		{"empty list clears draft", `{"subtests":[]}`, http.StatusNoContent},
		{"missing subtests", `{}`, http.StatusUnprocessableEntity},
		{"null subtests", `{"subtests":null}`, http.StatusUnprocessableEntity},
		{"not array", `{"subtests":"PU"}`, http.StatusUnprocessableEntity},
		{"extra top field", `{"subtests":[],"extra":1}`, http.StatusUnprocessableEntity},
		{"item missing duration", `{"subtests":[{"name":"PU"}]}`, http.StatusUnprocessableEntity},
		{"item missing name", `{"subtests":[{"duration_minutes":10}]}`, http.StatusUnprocessableEntity},
		{"item extra field", `{"subtests":[{"name":"PU","duration_minutes":10,"order_index":0}]}`, http.StatusUnprocessableEntity},
		{"duration wrong type", `{"subtests":[{"name":"PU","duration_minutes":"10"}]}`, http.StatusUnprocessableEntity},
		{"duration fraction", `{"subtests":[{"name":"PU","duration_minutes":1.5}]}`, http.StatusUnprocessableEntity},
		{"duration out of int32", `{"subtests":[{"name":"PU","duration_minutes":2147483648}]}`, http.StatusUnprocessableEntity},
		{"name wrong type", `{"subtests":[{"name":1,"duration_minutes":10}]}`, http.StatusUnprocessableEntity},
		{"trailing json", `{"subtests":[]} {"subtests":[]}`, http.StatusUnprocessableEntity},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPut, "/v1/admin/tryouts/7/subtests", strings.NewReader(test.body))
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
	if nextCalls != 2 {
		t.Fatalf("next handler calls=%d, want 2", nextCalls)
	}
}

func mustRequest(method, path string) *http.Request {
	return httptest.NewRequest(method, path, nil)
}
