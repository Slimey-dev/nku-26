import { useQuery } from "@tanstack/react-query";

export interface ApiConfig {
  read_only: boolean;
}

export async function fetchApiConfig(): Promise<ApiConfig> {
  const res = await fetch("/v1/config");
  if (!res.ok) {
    throw new Error(`Failed to fetch API config: HTTP ${res.status}`);
  }
  return res.json();
}

export function useApiConfig() {
  return useQuery({
    queryKey: ["api-config"],
    queryFn: fetchApiConfig,
    staleTime: 60_000,
  });
}
