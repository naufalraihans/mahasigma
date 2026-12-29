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

type universityBodyContextKey struct{}

type universityJSONKind uint8

const (
	universityJSONString universityJSONKind = iota
	universityJSONNullableString
	universityJSONDegree
	universityJSONNumber
	universityJSONNullableNumber
)

func StrictUniversityRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		schema, required, patch, handles := universityRequestSchema(r)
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
		if patch && len(fields) == 0 {
			writeAuthValidationError(w, "body", "Minimal satu field harus diisi")
			return
		}
		for field, value := range fields {
			kind, ok := schema[field]
			if !ok {
				writeAuthValidationError(w, field, "Field tidak dikenal")
				return
			}
			if !validUniversityJSONValue(value, kind) {
				writeAuthValidationError(w, field, "Tipe nilai tidak valid")
				return
			}
		}
		for _, field := range required {
			if _, ok := fields[field]; !ok {
				writeAuthValidationError(w, field, "Field wajib diisi")
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), universityBodyContextKey{}, fields))
		next.ServeHTTP(w, r)
	})
}

func universityRequestSchema(r *http.Request) (map[string]universityJSONKind, []string, bool, bool) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && path == "/v1/admin/universities":
		return universityInputSchema(), []string{"slug", "name"}, false, true
	case r.Method == http.MethodPatch && universityResourceIDPath(path, "/v1/admin/universities/"):
		return universityInputSchema(), nil, true, true
	case r.Method == http.MethodPost && universityMajorResourcePath(path):
		return map[string]universityJSONKind{
			"name": universityJSONString, "degree": universityJSONDegree,
			"description": universityJSONNullableString, "passing_grade": universityJSONNullableNumber,
		}, []string{"name", "degree"}, false, true
	case r.Method == http.MethodPatch && universityResourceIDPath(path, "/v1/admin/majors/"):
		return map[string]universityJSONKind{
			"name": universityJSONString, "degree": universityJSONDegree,
			"description": universityJSONNullableString, "passing_grade": universityJSONNullableNumber,
		}, nil, true, true
	default:
		return nil, nil, false, false
	}
}

func universityInputSchema() map[string]universityJSONKind {
	return map[string]universityJSONKind{
		"slug": universityJSONString, "name": universityJSONString,
		"short_name": universityJSONNullableString, "city": universityJSONNullableString,
		"province": universityJSONNullableString, "logo_url": universityJSONNullableString,
		"website_url": universityJSONNullableString, "description": universityJSONNullableString,
	}
}

func universityMajorResourcePath(path string) bool {
	const prefix = "/v1/admin/universities/"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, "/majors") {
		return false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, prefix), "/majors")
	return validUniversityResourceID(id)
}

func universityResourceIDPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	return validUniversityResourceID(strings.TrimPrefix(path, prefix))
}

func validUniversityResourceID(value string) bool {
	if value == "" || strings.Contains(value, "/") {
		return false
	}
	_, err := strconv.ParseInt(value, 10, 64)
	return err == nil
}

func validUniversityJSONValue(raw json.RawMessage, kind universityJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return kind == universityJSONNullableString || kind == universityJSONNullableNumber
	}
	switch kind {
	case universityJSONString, universityJSONNullableString, universityJSONDegree:
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return kind != universityJSONDegree || value == "S1" || value == "D3" || value == "D4"
	case universityJSONNumber, universityJSONNullableNumber:
		var value float64
		return json.Unmarshal(raw, &value) == nil
	default:
		return false
	}
}

func universityBodyFields(ctx context.Context) map[string]bool {
	raw, _ := ctx.Value(universityBodyContextKey{}).(map[string]json.RawMessage)
	fields := make(map[string]bool, len(raw))
	for key := range raw {
		fields[key] = true
	}
	return fields
}

func universityBodyHas(ctx context.Context, names ...string) bool {
	fields := universityBodyFields(ctx)
	for _, name := range names {
		if !fields[name] {
			return false
		}
	}
	return true
}

func universityBodyHasAny(ctx context.Context) bool {
	return len(universityBodyFields(ctx)) > 0
}
