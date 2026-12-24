import type { MouseEvent } from "react";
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

/** Autor y sitio del enlace; nada si no hay ninguno. */
export function Source({ url, author }: { url: string; author: string }) {
  const site = siteOf(url);
  if (!author && !site) return null;
  return (
    <p className="reading-source">
      {author}
      {author && site && " · "}
      {site && (
        <a href={url} target="_blank" rel="noopener noreferrer" aria-label={t.openSite(site)}>
          {site}
          <Icon name="external" />
        </a>
      )}
    </p>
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
