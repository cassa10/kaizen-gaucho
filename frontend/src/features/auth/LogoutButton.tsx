import { Icon } from "../../shared/ui/Icon";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { endSession } from "../../state/session";

/** true si el servidor revocó la sesión. Red caída o 5xx: false, y esta pestaña conserva la sesión. */
async function closeOnServer(): Promise<boolean> {
  try {
    const { response } = await api.POST("/auth/logout", { body: {} });
    return response.ok;
  } catch {
    return false;
  }
}

export function LogoutButton() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [failed, setFailed] = useState(false);

  async function logout() {
    if (!(await closeOnServer())) {
      setFailed(true);
      return;
    }
    endSession();
    queryClient.clear();
    void navigate("/login", { replace: true });
  }

  return (
    <>
      <button
        type="button"
        onClick={() => {
          void logout();
        }}
      >
        <Icon name="logout" />
        {strings.session.logout}
      </button>
      {failed && <p role="alert">{strings.session.logoutError}</p>}
    </>
  );
}
