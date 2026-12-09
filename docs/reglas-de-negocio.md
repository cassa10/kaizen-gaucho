# Reglas de negocio

Solo las reglas que el código hace cumplir. Los IDs son fijos.

- **RN-01 · Procesamiento del Inbox:** El Usuario indica si el ítem se resuelve en menos de 2 minutos. Si sí, el `outcome` es `done_now` y no se agenda nada. Si no, el destino es `next_action`, `project`, `reminder`, `resource` (V1), `note` (V1) o `discarded`. Al procesar, `status` pasa a `processed` y se registra `processed_at`. La app no mide el tiempo: la regla es una autoevaluación del Usuario.
- **RN-01.a · Destinos del Inbox en MVP:** Los destinos `resource` y `note` requieren entidades de V1. En MVP el Inbox ofrece `done_now`, `next_action`, `project`, `reminder` y `discarded`. En V1 se suman `resource` y `note`.
- **RN-19 · Ownership:** toda lectura y escritura filtra por el `user_id` del usuario autenticado. Un recurso ajeno responde 404, igual que uno inexistente.
- **RN-20 · Registro público y cuenta inicial:** no hay registro público. La cuenta admin inicial se crea con `kaizen admin create`, con la contraseña por stdin, y solo puede existir un admin.
- **RN-30 · Estados de proyecto:** un proyecto está `active`, `future`, `completed` o `archived`. Al crearlo (alta de proyectos o procesamiento del Inbox) solo se admiten `active` y `future`; `completed` y `archived` son estados de cierre: no se crean con ese estado. `future` es la Bolsa de Proyectos: solo organiza.
- **RN-31 · Cierre con acciones abiertas:** un proyecto pasa a `completed` o `archived` con acciones abiertas solo con confirmación explícita (`close_open_actions=true`). Sin confirmación, la API responde 409 con la cantidad de acciones abiertas. Con confirmación, esas acciones pasan a hechas en la misma operación.
- **RN-32 · Progreso de un proyecto:** el progreso es acciones hechas sobre acciones totales del proyecto, contando las hechas y las pendientes. Un proyecto sin acciones tiene 0 %. La API devuelve `actions_done` y `actions_total`; el porcentaje lo calcula el cliente.
- **RN-33 · Aviso de foco en Activos:** si hay más de 5 proyectos activos, la interfaz muestra un aviso suave en la pestaña Activos. El aviso nunca bloquea: se pueden crear y listar más. Cuenta solo los proyectos `active`, no la Bolsa (`future`) ni los `completed`. La API no pone tope; el conteo lo hace el cliente.
