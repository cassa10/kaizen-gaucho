import type { ReactNode } from "react";
import { Icon } from "./Icon";
import "./Notice.css";

/** Aviso amarillo (advertencia): sin conexión, sesión vencida, demasiados intentos, "está tardando". El rojo es de los errores. */
export function Notice({ children, role }: { children: ReactNode; role?: "status" | "alert" }) {
  return (
    <p role={role} className="notice">
      <Icon name="upcoming" />
      {children}
    </p>
  );
}
