"use client"

import { useState, useEffect, useEffectEvent, useCallback, useRef } from "react"
import { useRouter } from "next/navigation"
import {
  Command,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandGroup,
  CommandItem,
  CommandSeparator,
} from "@/components/ui/command"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog"
import { Application } from "@/lib/api/types"
import { AppIdentityMark } from "@/components/app-identity-mark"
import { searchAllApplications } from "@/lib/api/applications"
import { Activity, Rocket, Loader2, Terminal, GitBranch, LayoutGrid } from "lucide-react"
import { useLanguage } from "@/contexts/language-context"
import { useRecentAppStore, type RecentApp } from "@/store/recent-app"
import { toast } from "sonner"

type CommandType = "status" | "deploy" | "ide" | "pipeline" | "app" | null

interface CommandOption {
  id: Exclude<CommandType, null>
  name: string
  description: string
  icon: React.ReactNode
}

interface CommandPaletteProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

function buildCommandOptions(t: (key: string) => string): CommandOption[] {
  return [
    {
      id: "status",
      name: "Status",
      description: t("cmd.statusDesc"),
      icon: <Activity className="size-4" />,
    },
    {
      id: "deploy",
      name: "Deploy",
      description: t("cmd.deployDesc"),
      icon: <Rocket className="size-4" />,
    },
    {
      id: "ide",
      name: "IDEs",
      description: t("cmd.ideDesc"),
      icon: <Terminal className="size-4" />,
    },
    {
      id: "pipeline",
      name: "Pipeline",
      description: t("cmd.pipelineDesc"),
      icon: <GitBranch className="size-4" />,
    },
    {
      id: "app",
      name: "App",
      description: t("cmd.appDesc"),
      icon: <LayoutGrid className="size-4" />,
    },
  ]
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable
}

function filterCommandItem(value: string, search: string): number {
  const normalizedValue = value.toLowerCase()
  const normalizedSearch = search.toLowerCase()
  // App items are namespace/name format — already filtered server-side
  if (normalizedValue.includes("/")) return 1
  return normalizedValue.startsWith(normalizedSearch) ? 1 : 0
}

function getDefaultCommandValue(
  selectedCommand: CommandType,
  recentApp: RecentApp | null,
  applications: Application[]
): string {
  if (!selectedCommand) return ""
  if (recentApp) return `${recentApp.namespace}/${recentApp.name}`
  if (applications.length > 0) return `${applications[0].namespace}/${applications[0].name}`
  return ""
}

function resolveAppDestination(
  command: Exclude<CommandType, null>,
  app: Application,
  t: (key: string) => string
): { path: string } | { error: string } {
  // Every destination is fully spelled out in its URL; the list pages take the
  // application as a plain filter scoped to its own namespace.
  const listQuery = `?namespace=${encodeURIComponent(app.namespace)}&app=${encodeURIComponent(app.name)}`

  switch (command) {
    case "status":
      return { path: `/apps/${app.namespace}/${app.name}/status` }
    case "deploy":
      return { path: `/apps/${app.namespace}/${app.name}/publish` }
    case "ide":
      if (app.sourceType && app.sourceType !== "GIT") {
        return { error: t("ide.zipUnsupported") }
      }
      return { path: `/ides${listQuery}` }
    case "pipeline":
      return { path: `/pipelines${listQuery}` }
    case "app":
      return { path: `/apps/${app.namespace}/${app.name}` }
  }
}

function recentAppToApplication(recentApp: RecentApp): Application {
  return {
    id: `${recentApp.namespace}/${recentApp.name}`,
    workspaceId: "",
    name: recentApp.name,
    description: recentApp.description,
    namespace: recentApp.namespace,
    ownerName: recentApp.ownerName,
    icon: recentApp.icon,
  }
}

export function CommandPalette({ open, onOpenChange }: CommandPaletteProps) {
  const [inputValue, setInputValue] = useState("")
  const [selectedCommand, setSelectedCommand] = useState<CommandType>(null)
  const [applications, setApplications] = useState<Application[]>([])
  const [loading, setLoading] = useState(false)
  const [searchQuery, setSearchQuery] = useState("")
  const [commandValue, setCommandValue] = useState("")
  const router = useRouter()
  const { t } = useLanguage()
  const inputRef = useRef<HTMLInputElement>(null)
  const recentApp = useRecentAppStore((state) => state.app)
  const rememberApp = useRecentAppStore((state) => state.remember)

  const commands = buildCommandOptions(t)

  const handleKeyDownEvent = useEffectEvent((e: KeyboardEvent) => {
    // Open with / key, but not when typing in input/textarea
    if (e.key === "/" && !e.metaKey && !e.ctrlKey && !isEditableTarget(e.target)) {
      e.preventDefault()
      onOpenChange(true)
    }

    // Close with Escape
    if (e.key === "Escape" && open) {
      onOpenChange(false)
    }
  })

  // Handle keyboard shortcut
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => handleKeyDownEvent(e)
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [])

  // Focus input when opened
  useEffect(() => {
    if (!open || !inputRef.current) return
    const timeoutId = setTimeout(() => inputRef.current?.focus(), 100)
    return () => clearTimeout(timeoutId)
  }, [open])

  // Reset state when closed
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (!open) {
      setInputValue("")
      setSelectedCommand(null)
      setApplications([])
      setSearchQuery("")
      setCommandValue("")
    }
  }

  // Auto-select the first app when the list loads or updates
  const firstCommandValue = getDefaultCommandValue(selectedCommand, recentApp, applications)
  const commandSelectionKey = `${selectedCommand ?? ""}:${firstCommandValue}:${applications.length}`
  const [commandSelection, setCommandSelection] = useState(commandSelectionKey)
  if (commandSelectionKey !== commandSelection) {
    setCommandSelection(commandSelectionKey)
    if (selectedCommand) {
      setCommandValue(firstCommandValue)
    }
  }

  const searchSeqRef = useRef(0)

  const performSearch = useCallback(async (keyword: string) => {
    const seq = ++searchSeqRef.current
    setLoading(true)
    try {
      const res = await searchAllApplications(keyword)
      if (searchSeqRef.current === seq) {
        setApplications(res.data)
      }
    } catch (error) {
      console.error("Failed to search applications:", error)
      if (searchSeqRef.current === seq) {
        setApplications([])
      }
    } finally {
      if (searchSeqRef.current === seq) {
        setLoading(false)
      }
    }
  }, [])

  // Debounced search
  useEffect(() => {
    if (!selectedCommand) return

    const query = inputValue.trim()
    if (query === searchQuery) return

    const timer = setTimeout(() => {
      setSearchQuery(query)
      void performSearch(query)
    }, 150)

    return () => clearTimeout(timer)
  }, [inputValue, selectedCommand, searchQuery, performSearch])

  const handleCommandSelect = (commandId: Exclude<CommandType, null>) => {
    setSelectedCommand(commandId)
    setInputValue("")
    setSearchQuery("")
    setApplications([])
    void performSearch("")
  }

  const handleAppSelect = (app: Application) => {
    if (!selectedCommand) return

    rememberApp({
      namespace: app.namespace,
      name: app.name,
      description: app.description,
      ownerName: app.ownerName,
      icon: app.icon,
    })

    onOpenChange(false)

    const destination = resolveAppDestination(selectedCommand, app, t)
    if ("error" in destination) {
      toast.error(destination.error)
      return
    }
    router.push(destination.path)
  }

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Backspace" && inputValue === "" && selectedCommand) {
      e.preventDefault()
      setSelectedCommand(null)
      setInputValue("")
      setApplications([])
      setSearchQuery("")
      setCommandValue("")
    }
  }

  const activeCommand = selectedCommand
    ? commands.find((cmd) => cmd.id === selectedCommand) ?? null
    : null

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="p-0 gap-0 max-w-2xl overflow-hidden fixed top-[20%] translate-y-0 -translate-x-1/2"
      >
        <DialogTitle className="sr-only">{t("cmd.title")}</DialogTitle>
        <DialogDescription className="sr-only">{t("cmd.description")}</DialogDescription>
        <Command
          className="rounded-lg border shadow-md"
          value={commandValue}
          onValueChange={setCommandValue}
          filter={filterCommandItem}
        >
          <CommandPaletteHeader
            inputRef={inputRef}
            activeCommand={activeCommand}
            inputValue={inputValue}
            loading={loading}
            onInputValueChange={setInputValue}
            onKeyDown={handleKeyDown}
          />
          <CommandList className="max-h-[400px]">
            {!selectedCommand ? (
              <CommandMenuItems commands={commands} onSelect={handleCommandSelect} />
            ) : (
              <AppSearchResults
                recentApp={recentApp}
                applications={applications}
                inputValue={inputValue}
                searchQuery={searchQuery}
                loading={loading}
                onSelectApp={handleAppSelect}
              />
            )}
          </CommandList>
          <CommandPaletteFooter hasSelectedCommand={Boolean(selectedCommand)} />
        </Command>
      </DialogContent>
    </Dialog>
  )
}

interface CommandPaletteHeaderProps {
  inputRef: React.RefObject<HTMLInputElement | null>
  activeCommand: CommandOption | null
  inputValue: string
  loading: boolean
  onInputValueChange: (value: string) => void
  onKeyDown: (e: React.KeyboardEvent) => void
}

function CommandPaletteHeader({
  inputRef,
  activeCommand,
  inputValue,
  loading,
  onInputValueChange,
  onKeyDown,
}: CommandPaletteHeaderProps) {
  const { t } = useLanguage()

  return (
    <div className="flex items-center border-b px-3">
      {activeCommand && (
        <div className="flex items-center gap-1 mr-2">
          <span className="text-muted-foreground">{activeCommand.icon}</span>
          <span className="text-muted-foreground text-xs font-semibold">
            {activeCommand.name}
          </span>
        </div>
      )}
      <CommandInput
        ref={inputRef}
        placeholder={activeCommand ? t("cmd.searchAppPlaceholder") : t("cmd.placeholder")}
        value={inputValue}
        onValueChange={onInputValueChange}
        onKeyDown={onKeyDown}
        className="flex-1 h-12"
      />
      {loading && <Loader2 className="size-4 animate-spin text-muted-foreground" />}
    </div>
  )
}

interface CommandMenuItemsProps {
  commands: CommandOption[]
  onSelect: (commandId: Exclude<CommandType, null>) => void
}

function CommandMenuItems({ commands, onSelect }: CommandMenuItemsProps) {
  const { t } = useLanguage()

  return (
    <>
      <CommandEmpty>{t("cmd.noCommands")}</CommandEmpty>
      <CommandGroup heading={t("cmd.availableCommands")}>
        {commands.map((cmd) => (
          <CommandItem
            key={cmd.id}
            value={cmd.id}
            onSelect={() => onSelect(cmd.id)}
            className="flex items-center gap-2 py-3 cursor-pointer"
          >
            {cmd.icon}
            <span className="font-medium">{cmd.name}</span>
            <span className="text-muted-foreground ml-2">{cmd.description}</span>
          </CommandItem>
        ))}
      </CommandGroup>
    </>
  )
}

interface AppResultItemProps {
  app: Pick<Application, "namespace" | "name" | "ownerName" | "description" | "icon">
  onSelect: () => void
}

function AppResultItem({ app, onSelect }: AppResultItemProps) {
  const { t } = useLanguage()
  const key = `${app.namespace}/${app.name}`

  return (
    <CommandItem
      value={key}
      onSelect={onSelect}
      className="flex flex-col items-start gap-1 py-3 cursor-pointer"
    >
      <div className="flex items-center gap-2 w-full">
        <AppIdentityMark seed={app} />
        <span className="font-medium truncate">{app.name}</span>
        <span className="text-xs text-muted-foreground bg-muted px-1.5 py-0.5 rounded-sm">
          {t("common.namespace")}: {app.namespace}
        </span>
        {app.ownerName && (
          <span className="text-xs text-muted-foreground bg-muted px-1.5 py-0.5 rounded-sm">
            {t("common.owner")}: {app.ownerName}
          </span>
        )}
      </div>
      {app.description && (
        <span className="text-sm text-muted-foreground truncate w-full">
          {app.description}
        </span>
      )}
    </CommandItem>
  )
}

interface AppSearchResultsProps {
  recentApp: RecentApp | null
  applications: Application[]
  inputValue: string
  searchQuery: string
  loading: boolean
  onSelectApp: (app: Application) => void
}

function AppSearchResults({
  recentApp,
  applications,
  inputValue,
  searchQuery,
  loading,
  onSelectApp,
}: AppSearchResultsProps) {
  const { t } = useLanguage()
  const showRecent = Boolean(recentApp && !inputValue)
  const isSettled = inputValue.trim() === searchQuery
  const visibleApps = applications.filter(
    (app) => !showRecent || !recentApp || app.namespace !== recentApp.namespace || app.name !== recentApp.name
  )

  return (
    <>
      {showRecent && recentApp && (
        <CommandGroup heading={t("cmd.recent")}>
          <AppResultItem
            key={`${recentApp.namespace}/${recentApp.name}`}
            app={recentApp}
            onSelect={() => onSelectApp(recentAppToApplication(recentApp))}
          />
        </CommandGroup>
      )}
      {showRecent && applications.length > 0 && <CommandSeparator />}
      {applications.length > 0 && isSettled && (
        <CommandGroup heading={t("cmd.searchResults")}>
          {visibleApps.map((app) => (
            <AppResultItem
              key={`${app.namespace}/${app.name}`}
              app={app}
              onSelect={() => onSelectApp(app)}
            />
          ))}
        </CommandGroup>
      )}
      {!isSettled && (
        <div className="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" />
          {t("cmd.searching")}
        </div>
      )}
      {isSettled && !loading && applications.length === 0 && !showRecent && (
        <CommandEmpty>{t("cmd.noApps")}</CommandEmpty>
      )}
    </>
  )
}

function CommandPaletteFooter({ hasSelectedCommand }: { hasSelectedCommand: boolean }) {
  const { t } = useLanguage()

  return (
    <div className="flex items-center justify-between px-3 py-2 border-t text-xs text-muted-foreground">
      <div className="flex items-center gap-4">
        <span className="flex items-center gap-1">
          <kbd className="bg-muted px-1.5 py-0.5 rounded-sm">/</kbd>
          {t("cmd.toggle")}
        </span>
        {hasSelectedCommand && (
          <span className="flex items-center gap-1">
            <kbd className="bg-muted px-1.5 py-0.5 rounded-sm">←</kbd>
            {t("cmd.back")}
          </span>
        )}
        <span className="flex items-center gap-1">
          <kbd className="bg-muted px-1.5 py-0.5 rounded-sm">esc</kbd>
          {t("cmd.close")}
        </span>
      </div>
      <span className="flex items-center gap-1">
        <kbd className="bg-muted px-1.5 py-0.5 rounded-sm">↵</kbd>
        {t("cmd.select")}
      </span>
    </div>
  )
}
