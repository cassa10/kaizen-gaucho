-- Proyecto En Pausa (RN-46) y postergaciones de la fecha objetivo (RN-47). Forward-only: no lleva bloque Down.
-- +goose Up
-- La CHECK de projects.status nació sin nombre en 00003: Postgres la llamó projects_status_check. Se rehace con paused.
ALTER TABLE projects DROP CONSTRAINT projects_status_check;
ALTER TABLE projects
    ADD CONSTRAINT projects_status_check CHECK (status IN ('active', 'paused', 'future', 'completed', 'archived'));

-- Historial de postergaciones de la fecha objetivo: fecha anterior, fecha nueva, motivo y cuándo pasó. Solo se agrega: no se edita ni se borra salvo con el proyecto o el usuario.
-- Las fechas son el inicio del día en la zona del usuario (ADR-0014). El motivo sigue la regla del dominio: de 1 a 500 caracteres sin contar los espacios de los extremos.
CREATE TABLE project_postponements (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    project_id uuid NOT NULL,
    previous_date timestamptz NOT NULL,
    new_date timestamptz NOT NULL,
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- Postergar es llevar la fecha hacia adelante: la nueva es posterior a la anterior.
    CONSTRAINT project_postponements_dates_order CHECK (new_date > previous_date),
    -- El proyecto es del mismo usuario (RN-19). Borrar el proyecto borra su historial.
    FOREIGN KEY (project_id, user_id) REFERENCES projects (id, user_id) ON DELETE CASCADE
);

CREATE INDEX project_postponements_project ON project_postponements (user_id, project_id, created_at);
