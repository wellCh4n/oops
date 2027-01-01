export function resolveServerApiBaseUrl(): string | null {
  const internal = process.env.INTERNAL_API_URL?.trim()
  if (internal) return internal.replace(/\/$/, "")

  const publicUrl = process.env.NEXT_PUBLIC_API_URL?.trim()
  if (publicUrl && /^https?:\/\//i.test(publicUrl)) {
    return publicUrl.replace(/\/$/, "")
  }

  const backendPort = process.env.BACKEND_PORT?.trim()
  if (backendPort) {
    return `http://127.0.0.1:${backendPort}`
  }

  if (process.env.NODE_ENV === "development") {
    return "http://localhost:8080"
  }

  return null
}
