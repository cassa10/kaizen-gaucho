-- Least-privilege roles. The one source for roles and grants, in dev and on the VPS.
-- The passwords below are placeholders, not secrets. On the VPS, set the real ones with \password in psql
-- after running this file; never edit them into the file.
-- Dev: the postgres image runs it as superuser on database kaizen. VPS: run it as the postgres OS user (README, bootstrap).

REVOKE CONNECT ON DATABASE kaizen FROM PUBLIC;

CREATE ROLE kaizen_migrator LOGIN PASSWORD 'local-only-migrator' NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE kaizen_app LOGIN PASSWORD 'local-only-app' NOSUPERUSER NOCREATEDB NOCREATEROLE;

GRANT CONNECT ON DATABASE kaizen TO kaizen_migrator, kaizen_app;

-- citext (migración 00002) la instala el superusuario. CREATE EXTENSION exige CREATE en la base, que kaizen_migrator no tiene.
-- Con la extensión ya instalada, CREATE EXTENSION IF NOT EXISTS de la migración no necesita privilegios.
CREATE EXTENSION IF NOT EXISTS citext;

-- The migrator owns the schema (DDL). The app gets DML only, on tables the migrator creates later.
ALTER SCHEMA public OWNER TO kaizen_migrator;
GRANT USAGE ON SCHEMA public TO kaizen_app;
ALTER DEFAULT PRIVILEGES FOR ROLE kaizen_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO kaizen_app;

-- OPERATOR STEP, once, AFTER THE FIRST MIGRATE (this script runs before any table exists, so it cannot do it):
--   REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM kaizen_app;
-- The default privileges above also grant the app writes on goose_db_version, which goose creates.
-- Keep the SELECT grant: /readyz reads goose_db_version.

