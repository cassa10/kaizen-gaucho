-- +goose Up
-- Lugar de una nota (RN-71): a lo sumo un proyecto, área o recurso. Una archivada lo conserva como origen.
ALTER TABLE resources ADD CONSTRAINT resources_id_user_id UNIQUE (id, user_id);
ALTER TABLE saved_items
    ADD COLUMN project_id uuid,
    ADD COLUMN area_id uuid,
    ADD COLUMN resource_id uuid,
    ADD COLUMN archived boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT saved_items_one_place CHECK (num_nonnulls(project_id, area_id, resource_id) <= 1),
    -- Una lectura no tiene lugar.
    ADD CONSTRAINT saved_items_place_needs_note CHECK (noted_at IS NOT NULL OR (num_nonnulls(project_id, area_id, resource_id) = 0 AND NOT archived)),
    -- Compuestas: el destino es de la misma cuenta. Eliminarlo nunca elimina la nota.
    ADD CONSTRAINT saved_items_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES projects (id, user_id) ON DELETE SET NULL (project_id),
    ADD CONSTRAINT saved_items_area_id_user_id_fkey FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id) ON DELETE SET NULL (area_id),
    ADD CONSTRAINT saved_items_resource_id_user_id_fkey FOREIGN KEY (resource_id, user_id) REFERENCES resources (id, user_id) ON DELETE SET NULL (resource_id);
-- Los borrados de proyectos, áreas y recursos buscan sus notas.
CREATE INDEX saved_items_project_id ON saved_items (project_id, user_id) WHERE project_id IS NOT NULL;
CREATE INDEX saved_items_area_id ON saved_items (area_id, user_id) WHERE area_id IS NOT NULL;
CREATE INDEX saved_items_resource_id ON saved_items (resource_id, user_id) WHERE resource_id IS NOT NULL;
