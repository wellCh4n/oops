const APP_COLOR_PALETTE = [
  "bg-blue-50 text-blue-700 border-blue-200 dark:bg-blue-500/18 dark:text-blue-300 dark:border-blue-400/32",
  "bg-violet-50 text-violet-700 border-violet-200 dark:bg-violet-500/18 dark:text-violet-300 dark:border-violet-400/32",
  "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-500/18 dark:text-emerald-300 dark:border-emerald-400/32",
  "bg-orange-50 text-orange-700 border-orange-200 dark:bg-orange-500/18 dark:text-orange-300 dark:border-orange-400/32",
  "bg-pink-50 text-pink-700 border-pink-200 dark:bg-pink-500/18 dark:text-pink-300 dark:border-pink-400/32",
  "bg-cyan-50 text-cyan-700 border-cyan-200 dark:bg-cyan-500/18 dark:text-cyan-300 dark:border-cyan-400/32",
  "bg-yellow-50 text-yellow-700 border-amber-200 dark:bg-yellow-500/18 dark:text-yellow-300 dark:border-yellow-400/32",
  "bg-indigo-50 text-indigo-700 border-indigo-200 dark:bg-indigo-500/18 dark:text-indigo-300 dark:border-indigo-400/32",
] as const

// Pipeline rows and recent apps have the same namespace and name, but no application id.
export function appColorClass(namespace: string, name: string): string {
  const key = `${namespace.trim()}/${name.trim()}`
  let hash = 0x811c9dc5
  for (let index = 0; index < key.length; index++) {
    hash ^= key.charCodeAt(index)
    hash = Math.imul(hash, 0x01000193)
  }
  return APP_COLOR_PALETTE[(hash >>> 0) % APP_COLOR_PALETTE.length]
}
