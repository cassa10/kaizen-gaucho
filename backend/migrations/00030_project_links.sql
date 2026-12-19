-- +goose Up
-- La FK compuesta de projects hacia goals exige esta clave: un proyecto solo apunta a un objetivo de su misma área y de su misma cuenta (RN-57).
ALTER TABLE goals ADD CONSTRAINT goals_id_area_id_user_id UNIQUE (id, area_id, user_id);
-- Vínculo opcional con un área y, dentro de ella, un objetivo. Los proyectos existentes quedan sin vínculo.
ALTER TABLE projects
    ADD COLUMN area_id uuid,
    ADD COLUMN goal_id uuid,
    -- Un objetivo siempre viene con su área.
    ADD CONSTRAINT projects_goal_needs_area CHECK (goal_id IS NULL OR area_id IS NOT NULL),
    -- Red de seguridad: el repositorio de áreas desvincula antes de borrar (nula área y objetivo juntos), porque la FK sola nula el área antes que el objetivo y chocaría con el CHECK.
    ADD CONSTRAINT projects_area_id_user_id_fkey FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id) ON DELETE SET NULL (area_id),
    -- Eliminar un objetivo deja el proyecto con su área.
    ADD CONSTRAINT projects_goal_id_area_id_user_id_fkey FOREIGN KEY (goal_id, area_id, user_id) REFERENCES goals (id, area_id, user_id) ON DELETE SET NULL (goal_id);
-- Los borrados de áreas y objetivos buscan los proyectos vinculados.
CREATE INDEX projects_user_id_area_id ON projects (user_id, area_id);
CREATE INDEX projects_user_id_goal_id ON projects (user_id, goal_id);
