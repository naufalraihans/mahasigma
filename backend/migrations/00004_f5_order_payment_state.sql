-- +goose Up
-- Internal payment-gateway state for order creation/retry and status-check throttling.
ALTER TABLE orders
    ADD COLUMN payment_request_id text,
    ADD COLUMN payment_request_body text,
    ADD COLUMN last_status_checked_at timestamptz;

-- +goose Down
ALTER TABLE orders
    DROP COLUMN last_status_checked_at,
    DROP COLUMN payment_request_body,
    DROP COLUMN payment_request_id;
