package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/usecase"
)

// DokuWebhook is required by the generated strict interface. The real HTTP
// route is registered manually with raw-body signature verification, so this
// decoded-body entry point must never trust or accept the payload.
func (h *PaymentsHandler) DokuWebhook(_ context.Context, _ api.DokuWebhookRequestObject) (api.DokuWebhookResponseObject, error) {
	return api.DokuWebhook200JSONResponse(api.WebhookResponse{Received: false}), nil
}

// ServeDokuWebhook handles POST /webhooks/doku without a session or generated
// JSON decoder so malformed/unsigned bodies always receive 200 received=false.
func (h *PaymentsHandler) ServeDokuWebhook(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		_ = WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, usecase.MaxWebhookBodySize)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		slog.Warn("doku webhook ignored", "reason", "body_read")
		writeWebhookResponse(w, false)
		return
	}
	received, err := h.service.ProcessDokuWebhook(r.Context(), usecase.WebhookHeaders{
		ClientID:         r.Header.Get("Client-Id"),
		RequestID:        r.Header.Get("Request-Id"),
		RequestTimestamp: r.Header.Get("Request-Timestamp"),
		Signature:        r.Header.Get("Signature"),
	}, rawBody)
	if err != nil {
		slog.Error("process doku webhook failed")
		_ = WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
		return
	}
	writeWebhookResponse(w, received)
}

func writeWebhookResponse(w http.ResponseWriter, received bool) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.WebhookResponse{Received: received})
}
