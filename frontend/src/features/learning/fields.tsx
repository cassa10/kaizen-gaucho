import type { MouseEvent, ReactNode } from "react";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";

/** Lo que comparten lecturas y notas. */
const t = strings.readings;

/** Nombre del sitio del enlace; undefined si no es http(s), para no ofrecer un href peligroso. */
function siteOf(url: string) {
  if (!URL.canParse(url)) return undefined;
  const { protocol, hostname } = new URL(url);
  if (protocol !== "http:" && protocol !== "https:") return undefined;
  return hostname.replace(/^www\./, "");
}

// Los límites cuentan puntos de código tras recortar espacios, como en el servidor.
export const length = (value: string) => Array.from(value.trim()).length;

export function urlError(value: string) {
  const url = value.trim();
  if (url === "") return undefined;
  if (length(url) > 2048) return t.urlTooLong;
  // El servidor rechaza un % suelto fuera de la consulta; new URL lo acepta.
  if (/%(?![0-9a-f]{2})/i.test(url.replace(/\?[^#]*/, ""))) return t.urlPercent;
  // new URL acepta "https:foo" y "http:///foo"; el servidor no.
  return /^https?:\/\/[^/\\?#]/i.test(url) && URL.canParse(url) ? undefined : t.urlError;
}

/** Sin esto, el blur del enlace muestra su error, corre lo que está debajo y el clic se pierde. */
export function keepFocus(event: MouseEvent) {
  event.preventDefault();
}

/** El título con su enlace al lado, como ícono: un enlace largo no ocupa lugar y su destino se lee en el tooltip. */
export function TitleRow({ url, children }: { url: string; children: ReactNode }) {
  const site = siteOf(url);
  return (
    <div className="reading-heading">
      {children}
      {site && (
        <a
          className="reading-link"
          href={url}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={t.openSite(site)}
          data-tooltip={url}
        >
          <Icon name="link" />
        </a>
      )}
    </div>
  );
}

export function Rated({ rating }: { rating: number }) {
  return (
    <span className="reading-rated">
      <Icon name="star" />
      {t.rating(rating)}
    </span>
  );
}
