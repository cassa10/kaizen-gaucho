-- +goose Up
ALTER TABLE user_settings
    ADD COLUMN review_history_weeks smallint NOT NULL DEFAULT 6 CHECK (review_history_weeks BETWEEN 1 AND 20);
