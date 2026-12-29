package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const tryoutEngineJSONBodyLimit = 1 << 20

type tryoutEngineBodyContextKey struct{}

func StrictTryoutEngineRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		schema, required, handles := tryoutEngineRequestSchema(r)
		if !handles {
			next.ServeHTTP(w, r)
			return
		}
		bodyLimit := int64(tryoutEngineJSONBodyLimit)
		if r.Method == http.MethodPatch && tryoutEngineAnswerPath(r.URL.Path) {
			bodyLimit = 4 << 10
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeAuthValidationError(w, "body", "Request JSON tidak valid atau terlalu besar")
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(body))
		var values map[string]json.RawMessage
		if err := decoder.Decode(&values); err != nil || values == nil {
			writeAuthValidationError(w, "body", "Request harus berupa objek JSON")
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		for field, raw := range values {
			kind, ok := schema[field]
			if !ok {
				writeAuthValidationError(w, field, "Field tidak dikenal")
				return
			}
			if !validTryoutEngineField(raw, kind) {
				writeAuthValidationError(w, field, "Tipe nilai tidak valid")
				return
			}
		}
		for _, field := range required {
			if _, exists := values[field]; !exists {
				writeAuthValidationError(w, field, "Field wajib diisi")
				return
			}
		}
		if r.Method == http.MethodPatch && len(values) == 0 {
			writeAuthValidationError(w, "body", "Minimal satu field harus diisi")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), tryoutEngineBodyContextKey{}, values))
		next.ServeHTTP(w, r)
	})
}

type tryoutEngineJSONKind int

const (
	tryoutEngineString tryoutEngineJSONKind = iota
	tryoutEngineNullableString
	tryoutEngineInteger
	tryoutEngineInt64
	tryoutEngineBoolean
	tryoutEngineQuestionType
	tryoutEngineQuestionStatus
	tryoutEngineTryoutStatus
	tryoutEngineOptions
	tryoutEngineNullableOptions
	tryoutEngineQuestionIDs
	tryoutEngineSubtests
	tryoutEngineAnswer
)

func tryoutEngineRequestSchema(r *http.Request) (map[string]tryoutEngineJSONKind, []string, bool) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/questions":
		return questionCreateSchema(), []string{"tryout_id", "subtest", "type", "stem"}, true
	case r.Method == http.MethodPatch && tryoutEngineIDPath(r.URL.Path, "/v1/admin/questions/"):
		return questionUpdateSchema(), nil, true
	case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/tryouts":
		return map[string]tryoutEngineJSONKind{
			"slug": tryoutEngineString, "title": tryoutEngineString, "description": tryoutEngineNullableString,
			"duration_minutes": tryoutEngineInteger, "is_free": tryoutEngineBoolean, "status": tryoutEngineTryoutStatus,
		}, []string{"slug", "title", "is_free", "status"}, true
	case r.Method == http.MethodPatch && tryoutEngineIDPath(r.URL.Path, "/v1/admin/tryouts/"):
		return map[string]tryoutEngineJSONKind{
			"slug": tryoutEngineString, "title": tryoutEngineString, "description": tryoutEngineNullableString,
			"duration_minutes": tryoutEngineInteger, "is_free": tryoutEngineBoolean, "status": tryoutEngineTryoutStatus,
		}, nil, true
	case r.Method == http.MethodPut && tryoutEngineTryoutQuestionsPath(r.URL.Path):
		return map[string]tryoutEngineJSONKind{"question_ids": tryoutEngineQuestionIDs}, []string{"question_ids"}, true
	case r.Method == http.MethodPut && tryoutEngineTryoutSubtestsPath(r.URL.Path):
		return map[string]tryoutEngineJSONKind{"subtests": tryoutEngineSubtests}, []string{"subtests"}, true
	case r.Method == http.MethodPatch && tryoutEngineAnswerPath(r.URL.Path):
		return map[string]tryoutEngineJSONKind{"answer": tryoutEngineAnswer}, []string{"answer"}, true
	default:
		return nil, nil, false
	}
}

func questionCreateSchema() map[string]tryoutEngineJSONKind {
	schema := questionBaseSchema()
	schema["tryout_id"] = tryoutEngineInt64
	return schema
}

func questionUpdateSchema() map[string]tryoutEngineJSONKind {
	return questionBaseSchema()
}

func questionBaseSchema() map[string]tryoutEngineJSONKind {
	return map[string]tryoutEngineJSONKind{
		"subtest": tryoutEngineString, "type": tryoutEngineQuestionType, "stem": tryoutEngineString,
		"status":      tryoutEngineQuestionStatus,
		"explanation": tryoutEngineNullableString, "short_answer": tryoutEngineNullableString,
		"options": tryoutEngineOptions,
	}
}

func validTryoutEngineField(raw json.RawMessage, kind tryoutEngineJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return kind == tryoutEngineNullableString || kind == tryoutEngineNullableOptions
	}
	switch kind {
	case tryoutEngineString:
		var value string
		return json.Unmarshal(raw, &value) == nil
	case tryoutEngineNullableString:
		var value string
		return json.Unmarshal(raw, &value) == nil
	case tryoutEngineInteger:
		_, ok := parseTryoutEngineInteger(raw, 32)
		return ok
	case tryoutEngineInt64:
		_, ok := parseTryoutEngineInteger(raw, 64)
		return ok
	case tryoutEngineBoolean:
		var value bool
		return json.Unmarshal(raw, &value) == nil
	case tryoutEngineQuestionType:
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return value == "single_choice" || value == "multi_choice" || value == "true_false" || value == "short_text"
	case tryoutEngineQuestionStatus:
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return value == "draft" || value == "ready"
	case tryoutEngineTryoutStatus:
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return value == "draft" || value == "published"
	case tryoutEngineOptions, tryoutEngineNullableOptions:
		var options []json.RawMessage
		if json.Unmarshal(raw, &options) != nil || options == nil {
			return false
		}
		for _, option := range options {
			var fields map[string]json.RawMessage
			if json.Unmarshal(option, &fields) != nil || fields == nil || len(fields) != 4 {
				return false
			}
			if !hasFields(fields, "label", "content", "is_correct", "order_index") ||
				!validTryoutEngineField(fields["label"], tryoutEngineString) || !validTryoutEngineField(fields["content"], tryoutEngineString) ||
				!validTryoutEngineField(fields["is_correct"], tryoutEngineBoolean) || !validTryoutEngineField(fields["order_index"], tryoutEngineInteger) {
				return false
			}
		}
		return true
	case tryoutEngineQuestionIDs:
		var ids []json.RawMessage
		if json.Unmarshal(raw, &ids) != nil || ids == nil {
			return false
		}
		for _, id := range ids {
			if !validTryoutEngineField(id, tryoutEngineInt64) {
				return false
			}
		}
		return true
	case tryoutEngineSubtests:
		var subtests []json.RawMessage
		if json.Unmarshal(raw, &subtests) != nil || subtests == nil || len(subtests) > 50 {
			return false
		}
		for _, subtest := range subtests {
			var fields map[string]json.RawMessage
			if json.Unmarshal(subtest, &fields) != nil || fields == nil || len(fields) != 2 {
				return false
			}
			if !hasFields(fields, "name", "duration_minutes") ||
				!validTryoutEngineField(fields["name"], tryoutEngineString) ||
				!validTryoutEngineField(fields["duration_minutes"], tryoutEngineInteger) {
				return false
			}
		}
		return true
	case tryoutEngineAnswer:
		var values []json.RawMessage
		if json.Unmarshal(raw, &values) != nil || values == nil || len(values) > 10 {
			return false
		}
		for _, value := range values {
			var text string
			if json.Unmarshal(value, &text) != nil || len(text) > 200 {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func parseTryoutEngineInteger(raw json.RawMessage, bitSize int) (int64, bool) {
	trimmed := bytes.TrimSpace(raw)
	// json.Number is a string-kind and also accepts quoted JSON strings, so
	// reject quoted literals explicitly to keep numeric fields strict.
	if len(trimmed) == 0 || trimmed[0] == '"' {
		return 0, false
	}
	var value json.Number
	if json.Unmarshal(trimmed, &value) != nil {
		return 0, false
	}
	parsed, err := strconv.ParseInt(value.String(), 10, bitSize)
	return parsed, err == nil
}

func hasFields(fields map[string]json.RawMessage, names ...string) bool {
	for _, name := range names {
		if _, ok := fields[name]; !ok {
			return false
		}
	}
	return true
}

func tryoutEngineBodyFields(ctx context.Context) map[string]json.RawMessage {
	fields, _ := ctx.Value(tryoutEngineBodyContextKey{}).(map[string]json.RawMessage)
	return fields
}

func tryoutEngineBodyHas(ctx context.Context, names ...string) bool {
	return hasFields(tryoutEngineBodyFields(ctx), names...)
}

func tryoutEngineIDPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	id := strings.TrimPrefix(path, prefix)
	return id != "" && !strings.Contains(id, "/")
}

func tryoutEngineTryoutQuestionsPath(path string) bool {
	if !strings.HasPrefix(path, "/v1/admin/tryouts/") || !strings.HasSuffix(path, "/questions") {
		return false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, "/v1/admin/tryouts/"), "/questions")
	return id != "" && !strings.Contains(id, "/")
}

func tryoutEngineTryoutSubtestsPath(path string) bool {
	if !strings.HasPrefix(path, "/v1/admin/tryouts/") || !strings.HasSuffix(path, "/subtests") {
		return false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, "/v1/admin/tryouts/"), "/subtests")
	return id != "" && !strings.Contains(id, "/")
}

func tryoutEngineAnswerPath(path string) bool {
	return strings.HasPrefix(path, "/v1/user/attempts/") && strings.Contains(path, "/answers/")
}
