import { useEffect, useRef, useState } from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api, refreshAccessToken } from "../../api/client";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import logoUrl from "../../../../assets/brand/kaizen-gaucho-logo.webp";
import { startSession, useSession } from "../../state/session";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { ThemePicker } from "../../shared/ui/ThemePicker";
import { HttpError } from "../inbox/queries";
import "./LoginPage.css";

/** Aviso de un login fallido que se resuelve en la pantalla. warning: advertencia amarilla (demasiados intentos); si no, las credenciales están mal (rojo). */
interface LoginFailure {
  message: string;
  warning: boolean;
}

/** Entra. Si falla, lanza: HttpError con el estado, o el TypeError de la red caída. */
async function signIn(
  queryClient: QueryClient,
  email: string,
  password: string,
  signal?: AbortSignal,
) {
  const { data, response } = await api.POST("/auth/login", { body: { email, password }, signal });
  if (signal?.aborted) return;
  if (!data) throw new HttpError(response.status);
  // Puede entrar otra persona en esta pestaña: lo que quedó de la sesión anterior no pasa a la nueva.
  queryClient.clear();
  startSession(data.access_token, data.expires_in);
}

/** Lo que la pantalla muestra en línea: credenciales mal (401, 400, 422) y demasiados intentos (429). El resto (5xx, red, desconocido) es del diálogo de error. */
function inlineFailure(error: unknown): LoginFailure | null {
  const { kind } = classifyError(error);
  if (kind === "rate-limited") return { message: strings.login.errors.rateLimited, warning: true };
  if (kind === "unauthorized" || kind === "validation") {
    return { message: strings.login.errors.invalid, warning: false };
  }
  return null;
}

export function LoginPage() {
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [visible, setVisible] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<LoginFailure | null>(null);
  // Una respuesta en línea (credenciales, 429) prueba que hay conexión: el aviso de "no pudimos conectar" ya no corresponde.
  const [answered, setAnswered] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const showError = useErrorDialog();
  const session = useSession();
  const expired = session.status === "anonymous" && session.expired === true;
  const unreachable = session.status === "unavailable" && !answered;
  const emailRef = useRef<HTMLInputElement>(null);

  // El campo está bajo el fieldset que se deshabilita mientras se envía: el foco vuelve cuando ya está habilitado.
  useEffect(() => {
    if (error) emailRef.current?.focus();
  }, [error]);

  // Reintentar del aviso de conexión: el formulario sigue igual, la sesión queda en unavailable hasta que el refresh responda.
  async function retry() {
    // aria-disabled y no disabled: un botón deshabilitado pierde el foco mientras corre.
    if (retrying) return;
    setRetrying(true);
    await refreshAccessToken();
    setRetrying(false);
  }

  async function submit() {
    setSubmitting(true);
    setError(null);
    // Reintentar del diálogo repite este mismo envío: si ahora falla con un aviso de la pantalla, se muestra acá y el diálogo se va.
    const run = async (signal?: AbortSignal) => {
      try {
        await signIn(queryClient, email, password, signal);
      } catch (failure) {
        if (signal?.aborted) return;
        const inline = inlineFailure(failure);
        if (!inline) throw failure;
        setAnswered(true);
        setError(inline);
      }
    };
    try {
      await run();
    } catch (failure) {
      const info = classifyError(failure);
      if (!showError(failure, { title: strings.login.errors.unavailableTitle, retry: run })) {
        setError({ message: info.message, warning: false });
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="login">
      <header className="login-header">
        <div className="app-brand">
          <span aria-hidden="true" style={{ maskImage: `url(${logoUrl})` }} />
          {strings.appName}
        </div>
        <ThemePicker compact />
      </header>
      <h1>{strings.login.intro}</h1>
      <form
        className="login-form"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        {expired && <Notice role="status">{strings.session.expired}</Notice>}
        {unreachable && (
          <Notice role="alert">
            <span>{strings.session.unavailableLogin}</span>
            <button
              type="button"
              className="login-retry"
              aria-disabled={retrying}
              aria-busy={retrying}
              onClick={() => {
                void retry();
              }}
            >
              {retrying && <Spinner />}
              {retrying ? strings.errors.retrying : strings.session.retry}
            </button>
          </Notice>
        )}
        <PendingFieldset pending={submitting}>
          <div className="login-field">
            <Icon name="mail" />
            <label htmlFor="login-email">{strings.login.emailLabel}</label>
            <input
              id="login-email"
              ref={emailRef}
              type="email"
              name="email"
              inputMode="email"
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              placeholder=" "
              required
              value={email}
              aria-invalid={error !== null && !error.warning}
              onChange={(event) => {
                setEmail(event.target.value);
              }}
            />
          </div>
          <div className="login-field">
            <Icon name="lock" />
            <label htmlFor="login-password">{strings.login.passwordLabel}</label>
            <input
              id="login-password"
              type={visible ? "text" : "password"}
              name="password"
              autoComplete="current-password"
              placeholder=" "
              required
              value={password}
              aria-invalid={error !== null && !error.warning}
              onChange={(event) => {
                setPassword(event.target.value);
              }}
            />
            <button
              type="button"
              className="login-toggle"
              onClick={() => {
                setVisible(!visible);
              }}
            >
              <Icon name={visible ? "eyeOff" : "eye"} />
              <span>{visible ? strings.login.hidePassword : strings.login.showPassword}</span>
            </button>
          </div>
        </PendingFieldset>
        {error?.warning ? (
          <Notice role="alert">{error.message}</Notice>
        ) : (
          <p role="alert" className="login-error">
            {error?.message}
          </p>
        )}
        <button type="submit" disabled={submitting}>
          {submitting && <Spinner />}
          {submitting ? strings.login.submitting : strings.login.submit}
        </button>
        <SlowNotice pending={submitting} />
      </form>
    </main>
  );
}
