-- Un proyecto aporta a varias áreas y a varios objetivos de esas áreas (RN-57). Forward-only: no lleva bloque Down.
-- +goose Up
CREATE TABLE project_areas (
    project_id uuid NOT NULL,
    area_id    uuid NOT NULL,
    user_id    uuid NOT NULL,
    PRIMARY KEY (project_id, area_id),
    FOREIGN KEY (project_id, user_id) REFERENCES projects (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id) ON DELETE CASCADE
);
CREATE INDEX project_areas_area_id ON project_areas (area_id, user_id);

-- area_id es siempre el área del objetivo: las dos FK exigen que esa área también esté vinculada al proyecto.
CREATE TABLE project_goals (
    project_id uuid NOT NULL,
    goal_id    uuid NOT NULL,
    area_id    uuid NOT NULL,
    user_id    uuid NOT NULL,
    PRIMARY KEY (project_id, goal_id),
    FOREIGN KEY (project_id, area_id) REFERENCES project_areas (project_id, area_id) ON DELETE CASCADE,
    -- Si el objetivo cambia de área, el vínculo lo sigue; el repositorio de objetivos quita antes los de proyectos sin el área nueva.
    FOREIGN KEY (goal_id, area_id, user_id) REFERENCES goals (id, area_id, user_id) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE INDEX project_goals_goal_id ON project_goals (goal_id, area_id, user_id);

INSERT INTO project_areas (project_id, area_id, user_id)
SELECT id, area_id, user_id FROM projects WHERE area_id IS NOT NULL;
INSERT INTO project_goals (project_id, goal_id, area_id, user_id)
SELECT id, goal_id, area_id, user_id FROM projects WHERE goal_id IS NOT NULL;

-- Se van con sus FK, su CHECK y sus índices (00030).
ALTER TABLE projects DROP COLUMN goal_id, DROP COLUMN area_id;
