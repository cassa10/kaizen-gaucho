import { strings } from "../../shared/lib/i18n";
import { useMe } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

export function Greeting() {
  const me = useMe(OPTIONAL);

  if (me.isPending) return <p role="status">{strings.home.loadingGreeting}</p>;
  if (me.isError || !me.data.display_name) return <p role="status">{strings.home.greetingError}</p>;
  const name = me.data.display_name;
  const initials = name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => word.charAt(0))
    .join("")
    .toUpperCase();
  return (
    <p className="app-greeting" title={name}>
      <span aria-hidden="true">{initials}</span>
      <span>{strings.home.greeting(name)}</span>
    </p>
  );
}
