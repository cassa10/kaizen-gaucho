-- +goose Up
ALTER TABLE areas ADD COLUMN priority boolean NOT NULL DEFAULT false;
