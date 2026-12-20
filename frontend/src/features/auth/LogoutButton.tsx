import { Icon } from "../../shared/ui/Icon";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Spinner } from "../../shared/ui/Pending";
import { endSession, getSessionId } from "../../state/session";
import { HttpError } from "../inbox/queries";

/** Falla si el servidor no revocó la sesión (red caída, 5xx u otro): esta pestaña la conserva. */
async function closeOnServer(signal?: AbortSignal): Promise<void> {
  const { response } = await api.POST("/auth/logout", { body: {}, signal });
  if (!response.ok) throw new HttpError(response.status);
}

export function LogoutButton() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const showError = useErrorDialog();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(null);

  function logout() {
    if (pending) return;
    const sessionId = getSessionId();
    const run = async (signal?: AbortSignal) => {
      setError(null);
      try {
        await closeOnServer(signal);
        if (signal?.aborted || sessionId !== getSessionId()) return;
        endSession();
        queryClient.clear();
        void navigate("/login", { replace: true });
      } catch (failure) {
        if (signal?.aborted) return;
        setError(failure);
        throw failure;
      }
    };
    setPending(true);
    run()
      .catch((failure: unknown) => {
        showError(failure, { title: strings.session.logoutErrorTitle, retry: run });
      })
      .finally(() => {
        setPending(false);
      });
  }

  return (
    <>
      <button type="button" disabled={pending} aria-busy={pending} onClick={logout}>
        {pending ? <Spinner /> : <Icon name="logout" />}
        {strings.session.logout}
      </button>
      <ActionError error={error} text={() => strings.session.logoutError} />
    </>
  );
}
