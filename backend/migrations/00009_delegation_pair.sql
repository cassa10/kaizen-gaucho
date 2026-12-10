-- Delegar (RN-37): delegated_to y follow_up_date van de a par. La base garantiza solo eso; el contexto Delegar lo chequea el dominio. Forward-only: no lleva bloque Down.
-- +goose Up
ALTER TABLE next_actions ADD CONSTRAINT next_actions_delegation_pair CHECK ((delegated_to IS NULL) = (follow_up_date IS NULL));
