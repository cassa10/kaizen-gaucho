-- Los contextos del sistema tienen lógica en la app: la base tampoco deja borrarlos ni cambiarles code o is_system (RN-42). Forward-only: no lleva bloque Down.
-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION contexts_protect_system() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        -- Sin dueño es la cascada del borrado de la cuenta: se deja pasar.
        IF NOT EXISTS (SELECT 1 FROM users WHERE id = OLD.user_id) THEN
            RETURN OLD;
        END IF;
        RAISE EXCEPTION 'el contexto del sistema % no se puede borrar', OLD.code USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.code IS DISTINCT FROM OLD.code OR NEW.is_system IS DISTINCT FROM OLD.is_system THEN
        RAISE EXCEPTION 'el contexto del sistema % no cambia code ni is_system', OLD.code USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER contexts_protect_system BEFORE DELETE OR UPDATE ON contexts
    FOR EACH ROW WHEN (OLD.is_system) EXECUTE FUNCTION contexts_protect_system();
