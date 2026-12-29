package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"mahasigma/backend/internal/timezone"
)

const healthPingTimeout = time.Second

// Pinger is implemented by the database pool and can be replaced in tests.
type Pinger interface {
	Ping(context.Context) error
}

// HealthStatus is the health endpoint contract, separate from ErrorResponse.
type HealthStatus struct {
	Status string `json:"status"`
	DB     string `json:"db"`
	Time   string `json:"time"`
}

// Healthz reports API and database availability without exposing database errors.
func Healthz(pinger Pinger, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()

		statusCode := http.StatusOK
		status := HealthStatus{Status: "ok", DB: "ok"}
		err := pinger.Ping(ctx)
		if err != nil {
			statusCode = http.StatusServiceUnavailable
			status.Status = "degraded"
			status.DB = "down"
			if logger != nil {
				logger.Error("database health check failed", "error", err)
			}
		}
		status.Time = timezone.Now().Format(time.RFC3339)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		if err := json.NewEncoder(w).Encode(status); err != nil {
			if logger != nil {
				logger.Error("write health response", "error", err)
			}
		}
	}
}
