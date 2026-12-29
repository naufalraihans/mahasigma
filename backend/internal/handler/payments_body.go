package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

const paymentsJSONBodyLimit = 1 << 20

type paymentsJSONKind int

const (
	paymentsInteger paymentsJSONKind = iota
)

func StrictPaymentsRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		schema, required, handles := paymentsRequestSchema(r)
		if !handles {
			next.ServeHTTP(w, r)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, paymentsJSONBodyLimit)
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
			if !validPaymentsJSONValue(raw, kind) {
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
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

func paymentsRequestSchema(r *http.Request) (map[string]paymentsJSONKind, []string, bool) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/user/orders":
		return map[string]paymentsJSONKind{"package_id": paymentsInteger}, []string{"package_id"}, true
	case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/entitlements":
		return map[string]paymentsJSONKind{"user_id": paymentsInteger, "package_id": paymentsInteger}, []string{"user_id", "package_id"}, true
	default:
		return nil, nil, false
	}
}

func validPaymentsJSONValue(raw json.RawMessage, kind paymentsJSONKind) bool {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return false
	}
	switch kind {
	case paymentsInteger:
		var value json.Number
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		_, err := strconv.ParseInt(value.String(), 10, 64)
		return err == nil
	default:
		return false
	}
}
