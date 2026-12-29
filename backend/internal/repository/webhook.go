package repository

import (
	"context"

	"mahasigma/backend/internal/entity"
)

func (r *Payments) InsertPaymentWebhook(ctx context.Context, provider, orderCode string, transactionStatus *string, rawBody []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payment_webhooks (provider, order_code, transaction_status, raw_body)
		VALUES ($1, $2, $3, $4::jsonb)`, provider, orderCode, transactionStatus, rawBody)
	return err
}

func (r *Payments) ListPaymentWebhooks(ctx context.Context, orderCode string) ([]entity.PaymentWebhook, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, provider, order_code, transaction_status, processed_at, created_at
		FROM payment_webhooks
		WHERE order_code = $1
		ORDER BY created_at ASC, id ASC`, orderCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.PaymentWebhook, 0)
	for rows.Next() {
		var item entity.PaymentWebhook
		if err := rows.Scan(&item.ID, &item.Provider, &item.OrderCode,
			&item.TransactionStatus, &item.ProcessedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
