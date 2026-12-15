import { ApiResponse, EnvironmentResourceUsageReport, ResourceUsageRange } from "./types"
import { apiFetch } from "./client"

export async function fetchEnvironmentResourceUsage(
  environment: string,
  range: ResourceUsageRange,
  signal?: AbortSignal
): Promise<ApiResponse<EnvironmentResourceUsageReport>> {
  const params = new URLSearchParams({ environment, range })
  const res = await apiFetch(`/api/resources/usage?${params.toString()}`, { signal })
  if (!res.ok) {
    throw new Error("Failed to fetch environment resource usage")
  }
  return res.json() as Promise<ApiResponse<EnvironmentResourceUsageReport>>
}
