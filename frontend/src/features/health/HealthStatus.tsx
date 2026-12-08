import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";

export function HealthStatus() {
  const health = useQuery({
    queryKey: ["health"],
    queryFn: async () => {
      const { data } = await api.GET("/health");
      if (!data) throw new Error("GET /health returned no data");
      return data;
    },
  });

  if (health.isPending) return <p role="status">{strings.health.loading}</p>;
  if (health.isError) return <p role="status">{strings.health.error}</p>;
  return <p role="status">{strings.health.version(health.data.version)}</p>;
}
