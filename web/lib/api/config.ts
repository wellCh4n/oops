export const API_BASE_URL = (() => {
  const configured = process.env.NEXT_PUBLIC_API_URL?.trim()
  if (configured && configured.length > 0) {
    return configured.replace(/\/$/, "")
  }
  if (process.env.NODE_ENV === "development") {
    if (typeof window !== "undefined" && window.location.hostname) {
      return `${window.location.protocol}//${window.location.hostname}:8080`
    }
    return "http://localhost:8080"
  }
  return ""
})()
