import { Greeting } from "../features/auth/Greeting";
import { LogoutButton } from "../features/auth/LogoutButton";
import { HealthStatus } from "../features/health/HealthStatus";
import { strings } from "../shared/lib/i18n";

export function HomePage() {
  return (
    <main>
      <h1>{strings.appName}</h1>
      <Greeting />
      <HealthStatus />
      <LogoutButton />
    </main>
  );
}
