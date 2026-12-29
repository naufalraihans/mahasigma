-- +goose Up
CREATE TABLE scs_sessions (
    token text PRIMARY KEY,
    data bytea NOT NULL,
    expiry timestamptz NOT NULL
);
CREATE INDEX scs_sessions_expiry_idx ON scs_sessions (expiry);

-- +goose Down
DROP TABLE scs_sessions;
