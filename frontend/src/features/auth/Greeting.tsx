import { strings } from "../../shared/lib/i18n";
import { useMe } from "./queries";

export function Greeting() {
  const me = useMe();

  if (me.isPending) return <p role="status">{strings.home.loadingGreeting}</p>;
  if (me.isError) return <p role="status">{strings.home.greetingError}</p>;
  return <p>{strings.home.greeting(me.data.display_name)}</p>;
}
