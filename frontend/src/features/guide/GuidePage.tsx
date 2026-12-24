import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { OPTIONAL } from "../../state/optionalQuery";
import { ParaContent } from "../learning/ParaGuide";
import { useSettings } from "../settings/queries";
import "../../shared/ui/brand.css";
import "./GuidePage.css";

const t = strings.guide;

// Decidir se hace en el mismo Inbox: no lleva enlace.
const STEPS = [
  { ...t.steps.capture, to: "/" },
  t.steps.decide,
  { ...t.steps.choose, to: "/hoy" },
  { ...t.steps.advance, to: "/kanban" },
  { ...t.steps.review, to: "/revision" },
];

/** RN-40: el enlace propio solo vale si es una URL https absoluta; si no, queda undefined y rige la guía del build. */
function ownGuideUrl(url: string | null | undefined): string | undefined {
  if (!url) return undefined;
  try {
    return new URL(url).protocol === "https:" ? url : undefined;
  } catch {
    return undefined;
  }
}

function ExternalLink({ href, label }: { href: string; label: string }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {label} <Icon name="external" />
      <span className="visually-hidden">{t.newTab}</span>
    </a>
  );
}

/** El enlace a la guía de la cuenta (RN-40). Mientras carga o si falla no muestra nada, para no afirmar lo que no sabe. */
function GuideLink() {
  const { data } = useSettings(OPTIONAL);
  if (!data) return null;
  const own = ownGuideUrl(data.notebooklm_url);
  const fallback = (import.meta.env.VITE_GUIDE_URL ?? "").trim();
  return (
    <section>
      <h2>{t.linkTitle}</h2>
      {own ? (
        <>
          <p>{t.ownIntro}</p>
          <ExternalLink href={own} label={t.openOwn} />
        </>
      ) : fallback ? (
        <ExternalLink href={fallback} label={t.openDefault} />
      ) : (
        <p>
          {t.noLink} <Link to="/configuracion">{strings.shell.settings}</Link>.
        </p>
      )}
    </section>
  );
}

export function GuidePage() {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);

  return (
    <div className="guide-page">
      <header>
        <h1 ref={heading} tabIndex={-1}>
          <span className="brand-mark" aria-hidden="true" />
          {t.title}
        </h1>
        <p>{t.tagline}</p>
      </header>
      <section>
        <h2>{t.ideaTitle}</h2>
        <p>{t.idea}</p>
        <dl>
          <dt>
            {t.kaizen} (<span lang="ja">{t.kaizenKanji}</span>)
          </dt>
          <dd>{t.kaizenDetail}</dd>
          <dt>{t.gaucho}</dt>
          <dd>{t.gauchoDetail}</dd>
        </dl>
      </section>
      <section>
        <h2>{t.howToTitle}</h2>
        <ol className="guide-steps">
          {STEPS.map((step) => (
            <li key={step.verb}>
              <strong>{step.verb}</strong> {step.before}
              {"to" in step && (
                <>
                  <Link to={step.to}>{step.link}</Link>
                  {step.after}
                </>
              )}
            </li>
          ))}
        </ol>
      </section>
      <section>
        <h2>{strings.learning.guide.title}</h2>
        <ParaContent />
      </section>
      <GuideLink />
    </div>
  );
}
