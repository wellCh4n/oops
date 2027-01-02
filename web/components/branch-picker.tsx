"use client"

import * as React from "react"
import { Check, Loader2 } from "lucide-react"
import { cn } from "@/lib/utils"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import {
  getApplicationBranchCommit,
  getApplicationBranches,
  type GitBranch,
} from "@/lib/api/applications"
import { useLanguage } from "@/contexts/language-context"

interface BranchPickerProps {
  id?: string
  value: string
  onValueChange: (value: string) => void
  /** When set, renders the resolved branch's latest commit summary below the input. */
  commitLabel?: string
  namespace: string
  applicationName: string
  env?: string
  placeholder?: string
  disabled?: boolean
  className?: string
}

type BranchKeyAction =
  | { type: "close" }
  | { type: "open" }
  | { type: "highlight"; index: number }
  | { type: "select"; index: number }

function filterBranches(branches: GitBranch[], value: string) {
  const query = value.trim().toLowerCase()
  const exact = branches.find((branch) => branch.name.toLowerCase() === query) ?? null
  const matches = exact
    ? branches
    : branches.filter((branch) => branch.name.toLowerCase().includes(query))
  return { exact, matches }
}

function resolveBranchKeyAction(
  key: string,
  open: boolean,
  highlight: number,
  matchCount: number
): BranchKeyAction | null {
  if (key === "Escape") return { type: "close" }
  if (key === "ArrowDown" || key === "ArrowUp") {
    if (!open) return { type: "open" }
    if (matchCount === 0) return null
    const step = key === "ArrowDown" ? 1 : -1
    return { type: "highlight", index: (highlight + step + matchCount) % matchCount }
  }
  if (key === "Enter" && open && highlight >= 0 && highlight < matchCount) {
    return { type: "select", index: highlight }
  }
  return null
}

/**
 * A text input that suggests the remote branches of the application repository. The typed value is
 * always what gets submitted, so tags and commit SHAs stay usable and a repository we cannot reach
 * simply degrades to a plain input.
 */
export function BranchPicker({
  id,
  value,
  onValueChange,
  commitLabel,
  namespace,
  applicationName,
  env,
  placeholder,
  disabled = false,
  className,
}: BranchPickerProps) {
  const [open, setOpen] = React.useState(false)
  const [branches, setBranches] = React.useState<GitBranch[]>([])
  const [activeRequestId, setActiveRequestId] = React.useState(0)
  const [settledRequestId, setSettledRequestId] = React.useState(0)
  const loading = activeRequestId > settledRequestId
  const [loadingCommitKey, setLoadingCommitKey] = React.useState<string | null>(null)
  const [failed, setFailed] = React.useState(false)
  const [highlight, setHighlight] = React.useState(-1)
  const containerRef = React.useRef<HTMLDivElement>(null)
  const requestIdRef = React.useRef(0)
  const commitRequestIdRef = React.useRef(0)
  const resolvedCommitKeysRef = React.useRef<Set<string>>(new Set())

  // Branches are environment-scoped (the git credential lives on the environment), so anything
  // fetched for a previous environment is dropped.
  const branchScopeKey = `${namespace}/${applicationName}/${env ?? ""}`
  const [branchScope, setBranchScope] = React.useState(branchScopeKey)
  if (branchScopeKey !== branchScope) {
    setBranchScope(branchScopeKey)
    setBranches([])
    setFailed(false)
    setOpen(false)
  }

  React.useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: MouseEvent) => {
      if (!containerRef.current?.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener("mousedown", handlePointerDown)
    return () => document.removeEventListener("mousedown", handlePointerDown)
  }, [open])

  const loadBranches = React.useCallback(async (commitBranch?: string) => {
    if (!env) return
    const requestId = ++requestIdRef.current
    const requestedBranch = commitLabel ? commitBranch?.trim() : undefined
    setActiveRequestId(requestId)
    setFailed(false)
    try {
      const response = await getApplicationBranches(namespace, applicationName, env, requestedBranch)
      if (requestIdRef.current !== requestId) return
      const nextBranches = response.data ?? []
      // Invalidate any stale per-branch commit fetch started against an earlier branch snapshot.
      commitRequestIdRef.current += 1
      setLoadingCommitKey(null)
      const resolved = new Set<string>()
      for (const branch of nextBranches) {
        if (
          branch.commitMessage != null ||
          (requestedBranch && branch.name === requestedBranch)
        ) {
          resolved.add(`${branchScopeKey}|${branch.name}@${branch.commitId}`)
        }
      }
      resolvedCommitKeysRef.current = resolved
      setBranches(nextBranches)
    } catch {
      if (requestIdRef.current !== requestId) return
      setBranches([])
      setFailed(true)
    } finally {
      setSettledRequestId((prev) => Math.max(prev, requestId))
    }
  }, [namespace, applicationName, env, commitLabel, branchScopeKey])

  const triggerInitialLoad = React.useEffectEvent(() => {
    void loadBranches(value)
  })

  // Load once per environment so the commit next to the input shows without opening the list.
  React.useEffect(() => {
    if (!env || disabled) return
    const timer = setTimeout(() => {
      triggerInitialLoad()
    }, 0)
    return () => {
      clearTimeout(timer)
      requestIdRef.current += 1
      commitRequestIdRef.current += 1
    }
  }, [env, disabled, namespace, applicationName])

  const openList = () => {
    if (disabled) return
    setOpen(true)
    setHighlight(-1)
    // Skip duplicate fetch if a branch request is already in flight; otherwise refresh live
    // from the remote so freshly pushed commits show up immediately.
    if (!loading) {
      void loadBranches(value)
    }
  }

  const { exact, matches } = filterBranches(branches, value)
  const exactBranchName = exact?.name ?? ""
  const exactCommitId = exact?.commitId ?? ""
  const exactCommitKey = exactBranchName ? `${branchScopeKey}|${exactBranchName}@${exactCommitId}` : ""
  const commitLoading = Boolean(exactCommitKey && loadingCommitKey === exactCommitKey)

  const loadSelectedCommit = React.useEffectEvent(async (branchName: string, commitKey: string) => {
    if (!env) return
    const requestId = ++commitRequestIdRef.current
    setLoadingCommitKey(commitKey)
    try {
      const response = await getApplicationBranchCommit(namespace, applicationName, env, branchName)
      if (commitRequestIdRef.current !== requestId) return
      resolvedCommitKeysRef.current.add(commitKey)
      const detail = response.data
      if (detail) {
        resolvedCommitKeysRef.current.add(`${branchScopeKey}|${detail.name}@${detail.commitId}`)
        setBranches((prev) =>
          prev.map((item) => (item.name === detail.name ? detail : item))
        )
      }
    } catch {
      if (commitRequestIdRef.current !== requestId) return
      // Mark attempted for this commit snapshot so failed remotes degrade to SHA without looping.
      resolvedCommitKeysRef.current.add(commitKey)
    } finally {
      if (commitRequestIdRef.current === requestId) {
        setLoadingCommitKey(null)
      }
    }
  })

  // Fetch commit metadata on demand when switching to a branch whose commit wasn't loaded yet.
  React.useEffect(() => {
    if (!commitLabel || !env || disabled || loading || !exactBranchName || !exactCommitKey) {
      return
    }
    if (resolvedCommitKeysRef.current.has(exactCommitKey)) {
      return
    }
    void loadSelectedCommit(exactBranchName, exactCommitKey)
  }, [commitLabel, env, disabled, loading, exactBranchName, exactCommitKey])

  const commit = (branch: GitBranch) => {
    onValueChange(branch.name)
    setOpen(false)
    setHighlight(-1)
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    const action = resolveBranchKeyAction(event.key, open, highlight, matches.length)
    if (!action) return
    if (action.type === "close") {
      setOpen(false)
    } else if (action.type === "open") {
      openList()
    } else if (action.type === "highlight") {
      event.preventDefault()
      setHighlight(action.index)
    } else {
      event.preventDefault()
      commit(matches[action.index])
    }
  }

  return (
    <div ref={containerRef} className={cn("relative", className)}>
      <Input
        id={id}
        value={value}
        autoComplete="off"
        disabled={disabled}
        placeholder={placeholder}
        onChange={(e) => {
          onValueChange(e.target.value)
          setHighlight(-1)
          if (!open) openList()
        }}
        onFocus={openList}
        onKeyDown={handleKeyDown}
      />
      {open && (
        <BranchDropdown
          loading={loading}
          failed={failed}
          matches={matches}
          value={value}
          highlight={highlight}
          onHighlight={setHighlight}
          onSelect={commit}
        />
      )}
      {commitLabel && (
        <BranchCommitSummary
          commitLabel={commitLabel}
          loading={loading}
          commitLoading={commitLoading}
          exact={exact}
        />
      )}
    </div>
  )
}

interface BranchDropdownProps {
  loading: boolean
  failed: boolean
  matches: GitBranch[]
  value: string
  highlight: number
  onHighlight: (index: number) => void
  onSelect: (branch: GitBranch) => void
}

function BranchDropdown({
  loading,
  failed,
  matches,
  value,
  highlight,
  onHighlight,
  onSelect,
}: BranchDropdownProps) {
  const { t } = useLanguage()

  return (
    <div className="absolute top-full left-0 z-50 mt-1 w-full overflow-hidden rounded-md border bg-popover text-popover-foreground shadow-md">
      {loading && (
        <div className="flex items-center gap-2 px-3 py-2 text-sm text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          {t("apps.publish.branchLoading")}
        </div>
      )}
      {!loading && failed && (
        <div className="px-3 py-2 text-sm text-muted-foreground">
          {t("apps.publish.branchLoadError")}
        </div>
      )}
      {!loading && !failed && matches.length === 0 && (
        <div className="px-3 py-2 text-sm text-muted-foreground">
          {t("apps.publish.branchEmpty")}
        </div>
      )}
      {!loading && matches.length > 0 && (
        <div className="max-h-60 overflow-y-auto py-1">
          {matches.map((branch, index) => (
            <button
              key={branch.name}
              type="button"
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => onHighlight(index)}
              onClick={() => onSelect(branch)}
              className={cn(
                "flex w-full cursor-pointer items-start gap-2 px-3 py-1.5 text-left text-sm",
                index === highlight && "bg-accent text-accent-foreground"
              )}
            >
              <Check className={cn("mt-0.5 size-4 shrink-0", branch.name === value ? "opacity-100" : "opacity-0")} />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{branch.name}</span>
                <BranchCommitLine branch={branch} className="block truncate text-xs text-muted-foreground" />
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

interface BranchCommitSummaryProps {
  commitLabel: string
  loading: boolean
  commitLoading: boolean
  exact: GitBranch | null
}

function BranchCommitSummary({ commitLabel, loading, commitLoading, exact }: BranchCommitSummaryProps) {
  return (
    <p className="mt-2 flex h-4 min-w-0 items-center gap-1 text-xs text-muted-foreground">
      <span className="shrink-0">{commitLabel}</span>
      {loading ? (
        <Skeleton className="h-3 w-64 max-w-full" />
      ) : exact && commitLoading ? (
        <>
          <span className="shrink-0">{exact.commitId.slice(0, 7)}</span>
          <Skeleton className="h-3 w-48 max-w-full" />
        </>
      ) : exact ? (
        <BranchCommitLine branch={exact} className="truncate" />
      ) : (
        <span>—</span>
      )}
    </p>
  )
}

/**
 * One-line summary of a branch tip: short SHA, then the subject, author and relative age when the
 * backend managed to read the commit itself.
 */
export function BranchCommitLine({ branch, className }: { branch: GitBranch; className?: string }) {
  const { t } = useLanguage()
  const parts: string[] = [branch.commitId.slice(0, 7)]
  if (branch.commitMessage) parts.push(branch.commitMessage)
  const meta: string[] = []
  if (branch.commitAuthor) meta.push(branch.commitAuthor)
  if (branch.committedAt) meta.push(formatRelativeTime(branch.committedAt, t))
  return (
    <span className={className} title={[...parts, ...meta].join(" · ")}>
      {parts.join(" ")}
      {meta.length > 0 && <span className="opacity-70"> · {meta.join(" · ")}</span>}
    </span>
  )
}

function formatRelativeTime(iso: string, t: (key: string) => string): string {
  const diffMs = Date.now() - new Date(iso).getTime()
  const minutes = Math.max(0, Math.floor(diffMs / 60000))
  const ago = (key: string, count: number) => t(key).replace("{count}", String(count))
  if (minutes < 60) return ago("apps.publish.commitMinutesAgo", minutes)
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return ago("apps.publish.commitHoursAgo", hours)
  const days = Math.floor(hours / 24)
  if (days < 30) return ago("apps.publish.commitDaysAgo", days)
  return new Date(iso).toLocaleDateString()
}
