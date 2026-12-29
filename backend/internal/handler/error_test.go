package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteError(t *testing.T) {
	recorder := httptest.NewRecorder()
	details := []ErrorDetail{{Field: "email", Message: "format tidak valid"}}

	err := WriteError(recorder, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Input tidak valid", details...)
	if err != nil {
		t.Fatalf("WriteError() error = %v", err)
	}
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusUnprocessableEntity)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}

	var got ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if got.Error.Code != "VALIDATION_ERROR" || got.Error.Message != "Input tidak valid" {
		t.Errorf("error envelope = %#v", got.Error)
	}
	if got.Error.Details == nil || len(*got.Error.Details) != 1 || (*got.Error.Details)[0] != details[0] {
		t.Errorf("error details = %#v, want %#v", got.Error.Details, details)
	}
}

func TestWriteErrorOmitsEmptyDetails(t *testing.T) {
	recorder := httptest.NewRecorder()

	if err := WriteError(recorder, http.StatusInternalServerError, "INTERNAL_ERROR", "Kesalahan internal"); err != nil {
		t.Fatalf("WriteError() error = %v", err)
	}

	var got map[string]map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if _, ok := got["error"]["details"]; ok {
		t.Errorf("error details should be omitted, response = %s", recorder.Body.Bytes())
	}
}
