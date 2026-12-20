-- +goose Up
CREATE TABLE creation_keys (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    request_key uuid NOT NULL,
    fingerprint bytea NOT NULL,
    response bytea,
    expires_at timestamptz NOT NULL DEFAULT (clock_timestamp() + interval '24 hours'),
    PRIMARY KEY (user_id, request_key)
);
CREATE INDEX creation_keys_expiry ON creation_keys (user_id, expires_at);
