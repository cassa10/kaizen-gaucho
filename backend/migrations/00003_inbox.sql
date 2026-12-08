-- Inbox y regla de 2 minutos (E3, RN-01 y RN-01.a). Forward-only: no lleva bloque Down.
-- +goose Up
-- Segmentos por usuario. El nombre es único sin distinguir mayúsculas.
CREATE TABLE segments (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL,
    sort_order int NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Blanco de las FK compuestas: lo referenciado tiene que ser del mismo usuario (RN-19).
    UNIQUE (id, user_id)
);

CREATE UNIQUE INDEX segments_user_name ON segments (user_id, lower(name));

-- Contextos de Acción Siguiente. El code es estable por usuario.
CREATE TABLE contexts (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code text NOT NULL,
    name text NOT NULL,
    sort_order int NOT NULL DEFAULT 0,
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, code),
    UNIQUE (id, user_id)
);

-- Preferencias 1:1 con el usuario. El segmento por defecto se limpia si se borra el segmento.
CREATE TABLE user_settings (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    default_segment_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- SET NULL solo sobre default_segment_id: user_id es NOT NULL (exige PostgreSQL 15 o superior).
    FOREIGN KEY (default_segment_id, user_id) REFERENCES segments (id, user_id) ON DELETE SET NULL (default_segment_id)
);

CREATE TABLE inbox_items (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200) CHECK (btrim(title) <> ''),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processed')),
    outcome text CHECK (outcome IN ('done_now', 'next_action', 'project', 'reminder', 'discarded')),
    processed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Pendiente sin resultado; procesado con resultado y fecha (RN-01).
    CONSTRAINT inbox_items_processed_coherence CHECK (
        (status = 'pending' AND outcome IS NULL AND processed_at IS NULL) OR
        (status = 'processed' AND outcome IS NOT NULL AND processed_at IS NOT NULL)
    )
);

CREATE INDEX inbox_items_pending ON inbox_items (user_id, created_at DESC) WHERE status = 'pending';

-- Proyecto creado por el outcome project (RN-01, CA-16).
CREATE TABLE projects (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    segment_id uuid NOT NULL,
    title text NOT NULL,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'future', 'completed', 'archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (segment_id, user_id) REFERENCES segments (id, user_id)
);

CREATE TABLE next_actions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title text NOT NULL,
    context_id uuid NOT NULL,
    segment_id uuid NOT NULL,
    project_id uuid,
    done boolean NOT NULL DEFAULT false,
    done_at timestamptz,
    is_today boolean NOT NULL DEFAULT false,
    action_date date,
    is_reminder boolean NOT NULL DEFAULT false,
    -- Instante con offset (RFC 3339 en la API, HU-21).
    reminder_at timestamptz,
    delegated_to text,
    follow_up_date date,
    priority int NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 5),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Hecha si y solo si tiene done_at.
    CONSTRAINT next_actions_done_coherence CHECK (done = (done_at IS NOT NULL)),
    -- Recordatorio si y solo si tiene reminder_at (RN-01, destino reminder).
    CONSTRAINT next_actions_reminder_coherence CHECK (is_reminder = (reminder_at IS NOT NULL)),
    -- Contexto, segmento y proyecto son del mismo usuario (RN-19). Con project_id NULL la FK no se evalúa (MATCH SIMPLE).
    FOREIGN KEY (context_id, user_id) REFERENCES contexts (id, user_id),
    FOREIGN KEY (segment_id, user_id) REFERENCES segments (id, user_id),
    FOREIGN KEY (project_id, user_id) REFERENCES projects (id, user_id) ON DELETE SET NULL (project_id)
);
