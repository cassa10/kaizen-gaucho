import { NavLink } from "react-router";
import { strings } from "../../shared/lib/i18n";
import "./ReadingsPage.css";

export function LearningTabs() {
  return (
    <nav className="learning-tabs" aria-label={strings.learning.title}>
      <NavLink to="/aprendizaje/para-leer">{strings.readings.tab}</NavLink>
      <NavLink to="/aprendizaje/notas">{strings.notes.tab}</NavLink>
      <NavLink to="/aprendizaje/recursos">{strings.learning.resources}</NavLink>
    </nav>
  );
}
