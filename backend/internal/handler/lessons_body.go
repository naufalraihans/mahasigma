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

type lessonBodyContextKey struct{}

type lessonJSONKind int

const (
	lessonJSONString lessonJSONKind = iota
	lessonJSONNullableString
	lessonJSONInteger
	lessonJSONBoolean
)

func StrictLessonRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		schema, handles := lessonRequestSchema(r)
		if !handles {
			next.ServeHTTP(w, r)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(body))
		var fields map[string]json.RawMessage
		if err := decoder.Decode(&fields); err != nil || fields == nil {
			writeAuthValidationError(w, "body", "Request harus berupa objek JSON")
			return
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		for field, value := range fields {
			kind, ok := schema[field]
			if !ok {
				writeAuthValidationError(w, field, "Field tidak dikenal")
				return
			}
			if !validLessonJSONValue(value, kind) {
				writeAuthValidationError(w, field, "Tipe nilai tidak valid")
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), lessonBodyContextKey{}, fields))
		next.ServeHTTP(w, r)
	})
}

func lessonRequestSchema(r *http.Request) (map[string]lessonJSONKind, bool) {
	method := r.Method
	path := r.URL.Path
	if method == http.MethodPost && path == "/v1/admin/lesson-categories" {
		return map[string]lessonJSONKind{"slug": lessonJSONString, "name": lessonJSONString, "description": lessonJSONNullableString, "order_index": lessonJSONInteger}, true
	}
	if method == http.MethodPatch && lessonResourceIDPath(path, "/v1/admin/lesson-categories/") {
		return map[string]lessonJSONKind{"slug": lessonJSONString, "name": lessonJSONString, "description": lessonJSONNullableString, "order_index": lessonJSONInteger}, true
	}
	if method == http.MethodPost && path == "/v1/admin/subtests" {
		return map[string]lessonJSONKind{"category_id": lessonJSONInteger, "slug": lessonJSONString, "name": lessonJSONString, "description": lessonJSONNullableString, "order_index": lessonJSONInteger}, true
	}
	if method == http.MethodPatch && lessonResourceIDPath(path, "/v1/admin/subtests/") {
		return map[string]lessonJSONKind{"category_id": lessonJSONInteger, "slug": lessonJSONString, "name": lessonJSONString, "description": lessonJSONNullableString, "order_index": lessonJSONInteger}, true
	}
	if method == http.MethodPost && path == "/v1/admin/chapters" {
		return map[string]lessonJSONKind{"subtest_id": lessonJSONInteger, "slug": lessonJSONString, "title": lessonJSONString, "content": lessonJSONString, "order_index": lessonJSONInteger, "is_published": lessonJSONBoolean}, true
	}
	if method == http.MethodPatch && lessonResourceIDPath(path, "/v1/admin/chapters/") {
		return map[string]lessonJSONKind{"subtest_id": lessonJSONInteger, "slug": lessonJSONString, "title": lessonJSONString, "content": lessonJSONString, "order_index": lessonJSONInteger, "is_published": lessonJSONBoolean}, true
	}
	return nil, false
}

func lessonResourceIDPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	id := strings.TrimPrefix(path, prefix)
	return id != "" && !strings.Contains(id, "/")
}

func validLessonJSONValue(raw json.RawMessage, kind lessonJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return kind == lessonJSONNullableString
	}
	switch kind {
	case lessonJSONString, lessonJSONNullableString:
		var value string
		return json.Unmarshal(raw, &value) == nil
	case lessonJSONInteger:
		var number json.Number
		if err := json.Unmarshal(raw, &number); err != nil {
			return false
		}
		_, err := strconv.ParseInt(number.String(), 10, 64)
		return err == nil
	case lessonJSONBoolean:
		var value bool
		return json.Unmarshal(raw, &value) == nil
	default:
		return false
	}
}

func lessonBodyFields(ctx context.Context) map[string]bool {
	raw, _ := ctx.Value(lessonBodyContextKey{}).(map[string]json.RawMessage)
	fields := make(map[string]bool, len(raw))
	for key := range raw {
		fields[key] = true
	}
	return fields
}

func lessonBodyHas(ctx context.Context, names ...string) bool {
	fields := lessonBodyFields(ctx)
	for _, name := range names {
		if !fields[name] {
			return false
		}
	}
	return true
}

func lessonBodyHasAny(ctx context.Context) bool {
	return len(lessonBodyFields(ctx)) > 0
}
