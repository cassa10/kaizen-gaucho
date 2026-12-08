import { useRef, useState } from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import logoUrl from "../../../../assets/brand/kaizen-gaucho-logo.webp";
import { startSession } from "../../state/session";
import { HealthStatus } from "../health/HealthStatus";
import "./LoginPage.css";

/** Devuelve el aviso de error, o null si el login salió bien. */
async function signIn(
  queryClient: QueryClient,
  email: string,
  password: string,
): Promise<string | null> {
  try {
    const { data, response } = await api.POST("/auth/login", { body: { email, password } });
    if (data) {
      // Puede entrar otra persona en esta pestaña: lo que quedó de la sesión anterior no pasa a la nueva.
      queryClient.clear();
      startSession(data.access_token, data.expires_in);
      return null;
    }
    if (response.status === 429) return strings.login.errors.rateLimited;
    if (response.status === 401 || response.status === 422) return strings.login.errors.invalid;
    return strings.login.errors.unavailable;
  } catch {
    return strings.login.errors.unavailable;
  }
}

export function LoginPage() {
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const emailRef = useRef<HTMLInputElement>(null);

  async function submit() {
    setSubmitting(true);
    setError(null);
    const message = await signIn(queryClient, email, password);
    setSubmitting(false);
    if (message) {
      setError(message);
      emailRef.current?.focus();
    }
  }

  return (
    <main className="login">
      <img src={logoUrl} alt="" width={120} height={120} />
      <h1>{strings.appName}</h1>
      <p>{strings.login.intro}</p>
      <form
        className="login-form"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div className="login-field">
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
            required
            value={email}
            aria-invalid={error !== null}
            onChange={(event) => {
              setEmail(event.target.value);
            }}
          />
        </div>
        <div className="login-field">
          <label htmlFor="login-password">{strings.login.passwordLabel}</label>
          <input
            id="login-password"
            type="password"
            name="password"
            autoComplete="current-password"
            required
            value={password}
            aria-invalid={error !== null}
            onChange={(event) => {
              setPassword(event.target.value);
            }}
          />
        </div>
        <p role="alert" className="login-error">
          {error}
        </p>
        <button type="submit" disabled={submitting}>
          {submitting ? strings.login.submitting : strings.login.submit}
        </button>
      </form>
      <footer className="login-footer">
        <HealthStatus />
      </footer>
    </main>
  );
}
