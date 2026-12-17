import type { ReactNode } from "react";
import { HealthStatus } from "../features/health/HealthStatus";
import { strings } from "../shared/lib/i18n";
import "./PublicLayout.css";

export function PublicLayout({ children }: { children: ReactNode }) {
  return (
    <div className="public-layout">
      {children}
      <footer className="public-footer">
        <small>
          © {new Date().getFullYear()} {strings.appName}
        </small>
        <span aria-hidden="true">◆</span>
        <HealthStatus />
      </footer>
    </div>
  );
}
