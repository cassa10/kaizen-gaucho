-- +goose Up
ALTER TABLE habits
    ADD COLUMN archived_on date,
    ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT habits_deleted_after_archive CHECK (deleted_at IS NULL OR archived_on IS NOT NULL);
