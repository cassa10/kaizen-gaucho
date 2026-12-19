import { useDelayed } from "../lib/useDelayed";
import "./Skeleton.css";

/** Carga inicial: bloques mudos en el lugar del contenido, sin spinner. El lector de pantalla oye `label` una sola vez. */
export function Skeleton({ label, rows = 3 }: { label: string; rows?: number }) {
  // La región nace vacía y el texto entra en el turno siguiente: así los lectores de pantalla lo anuncian.
  const announced = useDelayed(true, 0);
  return (
    <div>
      <p role="status" className="visually-hidden">
        {announced && label}
      </p>
      {/* aria-busy solo en los bloques: la región en vivo no puede quedar bajo un aria-busy. */}
      <div className="skeleton-list" aria-busy="true">
        {Array.from({ length: rows }, (_, row) => (
          <div key={row} className="skeleton-row" aria-hidden="true">
            <span className="skeleton skeleton-title" />
            <span className="skeleton skeleton-meta" />
          </div>
        ))}
      </div>
    </div>
  );
}
