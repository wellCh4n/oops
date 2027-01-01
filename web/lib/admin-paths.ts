const ADMIN_ONLY_PREFIXES = [
  "/clusters/nodes",
  "/networks/domains",
  "/settings/users",
  "/settings/environments",
  "/settings/namespaces",
] as const

export function isAdminOnlyPath(pathname: string): boolean {
  return ADMIN_ONLY_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(prefix + "/")
  )
}
