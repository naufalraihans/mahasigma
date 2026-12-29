package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type blogReviewBodyContextKey struct{}

type blogReviewJSONKind int

const (
	blogReviewJSONString blogReviewJSONKind = iota
	blogReviewJSONNullableString
	blogReviewJSONInteger
	blogReviewJSONNullableInteger
	blogReviewJSONBoolean
	blogReviewJSONNullableDateTime
)

func StrictBlogReviewRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		schema, handles := blogReviewRequestSchema(r)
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
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
			return
		}
		for field, value := range fields {
			kind, ok := schema[field]
			if !ok {
				writeAuthValidationError(w, field, "Field tidak dikenal")
				return
			}
			if !validBlogReviewJSONValue(value, kind) {
				writeAuthValidationError(w, field, "Tipe nilai tidak valid")
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), blogReviewBodyContextKey{}, fields))
		next.ServeHTTP(w, r)
	})
}

func blogReviewRequestSchema(r *http.Request) (map[string]blogReviewJSONKind, bool) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && path == "/v1/admin/posts":
		return map[string]blogReviewJSONKind{
			"slug": blogReviewJSONString, "title": blogReviewJSONString,
			"excerpt": blogReviewJSONNullableString, "content": blogReviewJSONString,
			"cover_image_url": blogReviewJSONNullableString, "status": blogReviewJSONString,
			"published_at": blogReviewJSONNullableDateTime,
		}, true
	case r.Method == http.MethodPatch && blogReviewIDPath(path, "/v1/admin/posts/"):
		return map[string]blogReviewJSONKind{
			"slug": blogReviewJSONString, "title": blogReviewJSONString,
			"excerpt": blogReviewJSONNullableString, "content": blogReviewJSONString,
			"cover_image_url": blogReviewJSONNullableString, "status": blogReviewJSONString,
			"published_at": blogReviewJSONNullableDateTime,
		}, true
	case r.Method == http.MethodPost && path == "/v1/admin/reviews":
		return map[string]blogReviewJSONKind{
			"user_id": blogReviewJSONNullableInteger, "author_name": blogReviewJSONString,
			"author_school": blogReviewJSONNullableString, "rating": blogReviewJSONInteger,
			"content": blogReviewJSONString, "is_published": blogReviewJSONBoolean,
		}, true
	case r.Method == http.MethodPatch && blogReviewIDPath(path, "/v1/admin/reviews/"):
		return map[string]blogReviewJSONKind{
			"user_id": blogReviewJSONNullableInteger, "author_name": blogReviewJSONString,
			"author_school": blogReviewJSONNullableString, "rating": blogReviewJSONInteger,
			"content": blogReviewJSONString, "is_published": blogReviewJSONBoolean,
		}, true
	default:
		return nil, false
	}
}

func blogReviewIDPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	id := strings.TrimPrefix(path, prefix)
	return id != "" && !strings.Contains(id, "/")
}

func validBlogReviewJSONValue(raw json.RawMessage, kind blogReviewJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return kind == blogReviewJSONNullableString || kind == blogReviewJSONNullableInteger || kind == blogReviewJSONNullableDateTime
	}
	switch kind {
	case blogReviewJSONString, blogReviewJSONNullableString:
		var value string
		return json.Unmarshal(raw, &value) == nil
	case blogReviewJSONInteger, blogReviewJSONNullableInteger:
		var number json.Number
		if err := json.Unmarshal(raw, &number); err != nil {
			return false
		}
		_, err := strconv.ParseInt(number.String(), 10, 64)
		return err == nil
	case blogReviewJSONBoolean:
		var value bool
		return json.Unmarshal(raw, &value) == nil
	case blogReviewJSONNullableDateTime:
		var value time.Time
		return json.Unmarshal(raw, &value) == nil
	default:
		return false
	}
}

func blogReviewBodyFields(ctx context.Context) map[string]bool {
	raw, _ := ctx.Value(blogReviewBodyContextKey{}).(map[string]json.RawMessage)
	fields := make(map[string]bool, len(raw))
	for key := range raw {
		fields[key] = true
	}
	return fields
}

func blogReviewBodyHas(ctx context.Context, names ...string) bool {
	fields := blogReviewBodyFields(ctx)
	for _, name := range names {
		if !fields[name] {
			return false
		}
	}
	return true
}

func blogReviewBodyHasAny(ctx context.Context) bool {
	return len(blogReviewBodyFields(ctx)) > 0
}
