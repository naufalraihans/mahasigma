package usecase

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"mahasigma/backend/internal/platform/payment"
)

const MaxWebhookBodySize = 2 << 20

type WebhookHeaders struct {
	ClientID         string
	RequestID        string
	RequestTimestamp string
	Signature        string
}

func (s *Payments) ProcessDokuWebhook(ctx context.Context, headers WebhookHeaders, rawBody []byte) (bool, error) {
	if len(rawBody) == 0 || len(rawBody) > MaxWebhookBodySize {
		slog.Warn("doku webhook ignored", "reason", "body_size")
		return false, nil
	}
	if s.gateway == nil || !s.gateway.VerifyWebhookSignature(headers.ClientID, headers.RequestID, headers.RequestTimestamp, headers.Signature, rawBody) {
		slog.Warn("doku webhook ignored", "reason", "signature")
		return false, nil
	}
	var payload struct {
		Order struct {
			InvoiceNumber string          `json:"invoice_number"`
			Amount        json.RawMessage `json:"amount"`
		} `json:"order"`
		Transaction struct {
			Status string `json:"status"`
		} `json:"transaction"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		slog.Warn("doku webhook ignored", "reason", "invalid_json")
		return false, nil
	}
	orderCode := strings.TrimSpace(payload.Order.InvoiceNumber)
	if orderCode == "" {
		slog.Warn("doku webhook ignored", "reason", "missing_invoice")
		return false, nil
	}
	var transactionStatus *string
	if status := strings.TrimSpace(payload.Transaction.Status); status != "" {
		transactionStatus = &status
	}
	if err := s.repository.InsertPaymentWebhook(ctx, "doku", orderCode, transactionStatus, rawBody); err != nil {
		return false, err
	}
	amount, ok := payment.ParseAmountRaw(payload.Order.Amount)
	if !ok {
		slog.Info("doku webhook recorded", "order_code", orderCode, "transaction_status", payload.Transaction.Status, "applied", false)
		return true, nil
	}
	if err := s.repository.ApplyWebhookStatus(ctx, orderCode, payload.Transaction.Status, amount); err != nil {
		return false, err
	}
	slog.Info("doku webhook processed", "order_code", orderCode, "transaction_status", payload.Transaction.Status)
	return true, nil
}
