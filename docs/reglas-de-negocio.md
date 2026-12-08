# Reglas de negocio

Solo las reglas que el código hace cumplir. Los IDs son fijos.

- **RN-19 · Ownership:** toda lectura y escritura filtra por el `user_id` del usuario autenticado. Un recurso ajeno responde 404, igual que uno inexistente.
- **RN-20 · Registro público y cuenta inicial:** no hay registro público. La cuenta admin inicial se crea con `kaizen admin create`, con la contraseña por stdin, y solo puede existir un admin.
