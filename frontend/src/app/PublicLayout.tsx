import type { ReactNode } from "react";
import { strings } from "../shared/lib/i18n";
import "./PublicLayout.css";

export function PublicLayout({ children }: { children: ReactNode }) {
  return (
    <div className="public-layout">
      {children}
      <footer className="public-footer">
        <span aria-hidden="true">◆</span>
        <small>{strings.footerCredit}</small>
      </footer>
    </div>
  );
}
