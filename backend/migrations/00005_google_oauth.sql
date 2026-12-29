-- +goose Up
-- Google OAuth identity link. Existing email/password users keep their credentials;
-- google_sub is populated on first Google login (auto-link) or Google registration.
ALTER TABLE users ADD COLUMN google_sub text NULL;
CREATE UNIQUE INDEX users_google_sub_uidx ON users (google_sub) WHERE google_sub IS NOT NULL;

-- +goose Down
DROP INDEX users_google_sub_uidx;
ALTER TABLE users DROP COLUMN google_sub;
