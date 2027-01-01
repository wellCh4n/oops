import { API_BASE_URL } from "./config"
import { handleAuthFailure } from "@/lib/auth"

export async function apiFetch(path: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    credentials: init?.credentials ?? "include",
  })
  if (res.status === 401) {
    void handleAuthFailure()
  }
  return res
}
