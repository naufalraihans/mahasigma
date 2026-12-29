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

const (
	packageJSONBodyLimit   = 1 << 20
	packageUploadBodyLimit = 5*1024*1024 + 64*1024
)

type packageBodyContextKey struct{}

type packageJSONKind int

const (
	packageJSONString packageJSONKind = iota
	packageJSONNullableString
	packageJSONInteger
	packageJSONNullableInteger
	packageJSONStatus
	packageJSONArrayIntegers
)

func StrictPackageRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/admin/uploads" {
			r.Body = http.MaxBytesReader(w, r.Body, packageUploadBodyLimit)
			next.ServeHTTP(w, r)
			return
		}
		schema, required, handles := packageRequestSchema(r)
		if !handles {
			next.ServeHTTP(w, r)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, packageJSONBodyLimit)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeAuthValidationError(w, "body", "Request JSON tidak valid")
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
			if !validPackageJSONValue(raw, kind) {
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
		r = r.WithContext(context.WithValue(r.Context(), packageBodyContextKey{}, values))
		next.ServeHTTP(w, r)
	})
}

func packageRequestSchema(r *http.Request) (map[string]packageJSONKind, []string, bool) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/packages":
		return map[string]packageJSONKind{
			"slug": packageJSONString, "name": packageJSONString,
			"description": packageJSONNullableString, "price": packageJSONInteger,
			"original_price": packageJSONNullableInteger, "duration_days": packageJSONInteger,
			"cover_image_url": packageJSONNullableString, "status": packageJSONStatus,
		}, []string{"slug", "name", "price", "duration_days", "status"}, true
	case r.Method == http.MethodPatch && packageIDPath(r.URL.Path, "/v1/admin/packages/"):
		return map[string]packageJSONKind{
			"slug": packageJSONString, "name": packageJSONString,
			"description": packageJSONNullableString, "price": packageJSONInteger,
			"original_price": packageJSONNullableInteger, "duration_days": packageJSONInteger,
			"cover_image_url": packageJSONNullableString, "status": packageJSONStatus,
		}, nil, true
	case r.Method == http.MethodPut && packageTryoutsPath(r.URL.Path):
		return map[string]packageJSONKind{"tryout_ids": packageJSONArrayIntegers}, []string{"tryout_ids"}, true
	default:
		return nil, nil, false
	}
}

func packageIDPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	id := strings.TrimPrefix(path, prefix)
	return id != "" && !strings.Contains(id, "/")
}

func packageTryoutsPath(path string) bool {
	if !strings.HasPrefix(path, "/v1/admin/packages/") || !strings.HasSuffix(path, "/tryouts") {
		return false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, "/v1/admin/packages/"), "/tryouts")
	return id != "" && !strings.Contains(id, "/")
}

func validPackageJSONValue(raw json.RawMessage, kind packageJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return kind == packageJSONNullableString || kind == packageJSONNullableInteger
	}
	switch kind {
	case packageJSONString, packageJSONNullableString, packageJSONStatus:
		var value string
		return json.Unmarshal(raw, &value) == nil
	case packageJSONInteger, packageJSONNullableInteger:
		var value json.Number
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		_, err := strconv.ParseInt(value.String(), 10, 64)
		return err == nil
	case packageJSONArrayIntegers:
		var values []json.RawMessage
		if json.Unmarshal(raw, &values) != nil || values == nil {
			return false
		}
		for _, item := range values {
			if !validPackageJSONValue(item, packageJSONInteger) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func packageBodyFields(ctx context.Context) map[string]bool {
	raw, _ := ctx.Value(packageBodyContextKey{}).(map[string]json.RawMessage)
	fields := make(map[string]bool, len(raw))
	for key := range raw {
		fields[key] = true
	}
	return fields
}

func packageBodyHas(ctx context.Context, names ...string) bool {
	fields := packageBodyFields(ctx)
	for _, name := range names {
		if !fields[name] {
			return false
		}
	}
	return true
}

func packageBodyHasAny(ctx context.Context) bool {
	return len(packageBodyFields(ctx)) > 0
}
