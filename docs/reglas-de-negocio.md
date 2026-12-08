# Reglas de negocio

Solo las reglas que el código hace cumplir. Los IDs son fijos.

- **RN-01 · Procesamiento del Inbox:** El Usuario indica si el ítem se resuelve en menos de 2 minutos. Si sí, el `outcome` es `done_now` y no se agenda nada. Si no, el destino es `next_action`, `project`, `reminder`, `resource` (V1), `note` (V1) o `discarded`. Al procesar, `status` pasa a `processed` y se registra `processed_at`. La app no mide el tiempo: la regla es una autoevaluación del Usuario.
- **RN-01.a · Destinos del Inbox en MVP:** Los destinos `resource` y `note` requieren entidades de V1. En MVP el Inbox ofrece `done_now`, `next_action`, `project`, `reminder` y `discarded`. En V1 se suman `resource` y `note`.
- **RN-19 · Ownership:** toda lectura y escritura filtra por el `user_id` del usuario autenticado. Un recurso ajeno responde 404, igual que uno inexistente.
- **RN-20 · Registro público y cuenta inicial:** no hay registro público. La cuenta admin inicial se crea con `kaizen admin create`, con la contraseña por stdin, y solo puede existir un admin.
