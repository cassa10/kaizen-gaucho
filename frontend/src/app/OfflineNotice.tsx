import { strings } from "../shared/lib/i18n";
import { useOnline } from "../shared/lib/useOnline";
import { Notice } from "../shared/ui/Notice";

/** Aviso amarillo mientras el navegador no tiene red. Al volver, TanStack Query vuelve a pedir lo que quedó pausado. */
export function OfflineNotice() {
  const online = useOnline();
  return (
    <div role="status" className="offline-notice">
      {!online && <Notice>{strings.errors.offline}</Notice>}
    </div>
  );
}
