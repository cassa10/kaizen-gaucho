import { useEffect, useRef, useState } from "react";
import { Link, NavigationType, useLocation, useNavigationType, type Location } from "react-router";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import "./ReviewReturn.css";

/** Paso y semana de los que se salió de la Revisión semanal. */
export interface ReviewOrigin {
  step: string;
  week: string;
}

/** Estado de navegación: con origen, se viene de la revisión; en null, se entró por otro camino (el menú). */
export interface ReviewReturnState {
  reviewReturn?: ReviewOrigin | null;
}

const STORAGE_KEY = "review-return";
type Entries = Partial<Record<string, ReviewOrigin | null>>;

// Por entrada del historial: así cada pantalla recuerda su origen al recargar y con Atrás. Sin almacenamiento disponible, el botón anda igual hasta recargar.
function readEntries(): Entries {
  try {
    return JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? "{}") as Entries;
  } catch {
    return {};
  }
}

function writeEntries(entries: Entries) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(entries));
  } catch {
    // Ver readEntries.
  }
}

function originOf(
  { pathname, key, state }: Location,
  type: NavigationType,
  previous: ReviewOrigin | null,
): ReviewOrigin | null {
  if (pathname === "/revision") return null;
  const stored = readEntries()[key];
  if (stored !== undefined) return stored;
  const sent = (state as ReviewReturnState | null)?.reviewReturn;
  if (sent !== undefined) return sent;
  // Un enlace de la propia pantalla (p. ej. al detalle de un proyecto) no manda origen: sigue el que había.
  return type === NavigationType.Pop ? null : previous;
}

/** Botón flotante para volver a la Revisión semanal. Solo aparece si se llegó desde ahí; la «x» lo saca hasta la próxima salida desde la revisión. */
export function ReviewReturn() {
  const location = useLocation();
  const type = useNavigationType();
  const { key } = location;
  const [entry, setEntry] = useState(() => ({ key, origin: originOf(location, type, null) }));
  if (entry.key !== key) setEntry({ key, origin: originOf(location, type, entry.origin) });
  const { origin } = entry;
  const container = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (origin) writeEntries({ ...readEntries(), [key]: origin });
  }, [key, origin]);

  function dismiss() {
    // En null todas las pantallas del recorrido: con Atrás tampoco reaparece.
    writeEntries(Object.fromEntries(Object.keys(readEntries()).map((k) => [k, null])));
    setEntry({ key, origin: null });
    container.current?.focus();
    announce(strings.review.backDismissed);
  }

  return (
    // Siempre montado: al sacar el botón, el foco queda acá y no vuelve al principio de la página.
    <div ref={container} tabIndex={-1} className="review-return">
      {origin && (
        <div className="review-return-pill">
          <Link to="/revision" state={{ reviewReturn: origin } satisfies ReviewReturnState}>
            <Icon name="arrow" />
            {strings.review.back}
          </Link>
          <button
            type="button"
            aria-label={strings.review.dismissBack}
            title={strings.review.dismissBack}
            onClick={dismiss}
          >
            <Icon name="plus" />
          </button>
        </div>
      )}
    </div>
  );
}
