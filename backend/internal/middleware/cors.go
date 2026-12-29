package middleware

import (
	"net/http"
	"strings"
)

const (
	allowedMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	allowedHeaders = "Content-Type, Authorization"
	exposeHeaders  = "Content-Disposition, Content-Length"
)

// CORS allows credentialed browser requests from the configured origins.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if origin == "" || origin == "*" {
			continue
		}
		allowed[origin] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			addVary(w.Header(), "Origin")
			if preflight {
				addVary(w.Header(), "Access-Control-Request-Method")
				addVary(w.Header(), "Access-Control-Request-Headers")
			}

			if origin != "" {
				if _, ok := allowed[origin]; !ok {
					writeCORSForbidden(w)
					return
				}
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Expose-Headers", exposeHeaders)
			}

			if preflight {
				if origin == "" {
					writeCORSForbidden(w)
					return
				}
				if !isAllowedMethod(r.Header.Get("Access-Control-Request-Method")) {
					writeCORSForbidden(w)
					return
				}
				if !areRequestedHeadersAllowed(r.Header.Get("Access-Control-Request-Headers")) {
					writeCORSForbidden(w)
					return
				}
				w.Header().Set("Access-Control-Allow-Methods", allowedMethods)
				w.Header().Set("Access-Control-Allow-Headers", allowedHeaders)
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isAllowedMethod(method string) bool {
	switch strings.TrimSpace(method) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

func areRequestedHeadersAllowed(value string) bool {
	for _, header := range strings.Split(value, ",") {
		if strings.TrimSpace(header) == "" {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(header), "Content-Type") && !strings.EqualFold(strings.TrimSpace(header), "Authorization") {
			return false
		}
	}
	return true
}

func addVary(header http.Header, value string) {
	for _, existing := range header.Values("Vary") {
		for _, token := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(token), value) {
				return
			}
		}
	}
	header.Add("Vary", value)
}

func writeCORSForbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "FORBIDDEN", "Origin atau preflight request tidak diizinkan")
}
