-- +goose Up
-- Singleton admin-managed vision provider settings for the PDF tools
-- feature. The API key is stored only as AES-GCM ciphertext derived from the
-- server SESSION_SECRET; raw keys are never persisted in PostgreSQL.
CREATE TABLE pdf_tool_settings (
    id smallint PRIMARY KEY CHECK (id = 1),
    base_url text NOT NULL CHECK (btrim(base_url) <> '' AND char_length(base_url) <= 2048),
    model_name text NOT NULL CHECK (btrim(model_name) <> '' AND char_length(model_name) <= 200),
    api_key_ciphertext text NOT NULL CHECK (char_length(api_key_ciphertext) > 0),
    updated_by bigint REFERENCES users(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS pdf_tool_settings;
