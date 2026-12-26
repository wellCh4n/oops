/** Last path segment of a ZIP source URL, ignoring the query string used by presigned downloads. */
export function zipSourceLabel(source: string): string {
  const withoutQuery = source.split("?")[0]
  const lastSlash = withoutQuery.lastIndexOf("/")
  return lastSlash >= 0 && lastSlash < withoutQuery.length - 1
    ? withoutQuery.slice(lastSlash + 1)
    : withoutQuery
}
