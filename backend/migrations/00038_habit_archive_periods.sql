-- +goose Up
-- Tramos archivados ya cerrados: desde archived_on hasta el día en que se desarchivó, sin incluirlo.
CREATE TABLE habit_archive_periods (
    habit_id uuid NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    archived_on date NOT NULL,
    unarchived_on date NOT NULL CHECK (unarchived_on > archived_on),
    PRIMARY KEY (habit_id, archived_on)
);
