"use client"

import { useState, useEffect, useCallback, useRef } from "react"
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
import { useRecentAppStore } from "@/store/recent-app"
import { toast } from "sonner"

type CommandType = "status" | "deploy" | "ide" | "pipeline" | "app" | null

interface CommandOption {
  id: string
  name: string
  description: string
  icon: React.ReactNode
}

interface CommandPaletteProps {
  open: boolean
  onOpenChange: (open: boolean) => void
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

  const commands: CommandOption[] = [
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

  // Handle keyboard shortcut
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      // Open with / key, but not when typing in input/textarea
      if (e.key === "/" && !e.metaKey && !e.ctrlKey) {
        const target = e.target as HTMLElement
        if (
          target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.isContentEditable
        ) {
          return
        }
        e.preventDefault()
        onOpenChange(true)
      }

      // Close with Escape
      if (e.key === "Escape" && open) {
        onOpenChange(false)
      }
    }

    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [open, onOpenChange])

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
  const firstCommandValue = !selectedCommand
    ? ""
    : recentApp
      ? `${recentApp.namespace}/${recentApp.name}`
      : applications.length > 0
        ? `${applications[0].namespace}/${applications[0].name}`
        : ""
  const commandSelectionKey = `${selectedCommand ?? ""}:${firstCommandValue}:${applications.length}`
  const [commandSelection, setCommandSelection] = useState(commandSelectionKey)
  if (commandSelectionKey !== commandSelection) {
    setCommandSelection(commandSelectionKey)
    if (selectedCommand) {
      setCommandValue(firstCommandValue)
    }
  }

  const performSearch = useCallback(async (keyword: string) => {
    setLoading(true)
    try {
      const res = await searchAllApplications(keyword)
      setApplications(res.data)
    } catch (error) {
      console.error("Failed to search applications:", error)
      setApplications([])
    } finally {
      setLoading(false)
    }
  }, [])

  // Debounced search
  useEffect(() => {
    if (!selectedCommand) return

    const query = inputValue.trim()
    if (query === searchQuery) return

    const timer = setTimeout(() => {
      setSearchQuery(query)
      performSearch(query)
    }, 150)

    return () => clearTimeout(timer)
  }, [inputValue, selectedCommand, searchQuery, performSearch])

  // 初始加载空搜索以显示所有应用
  useEffect(() => {
    if (selectedCommand && applications.length === 0 && !loading && !searchQuery) {
      void (async () => {
        await performSearch("")
      })()
    }
  }, [selectedCommand, applications.length, loading, searchQuery, performSearch])

  const handleCommandSelect = (commandId: string) => {
    setSelectedCommand(commandId as CommandType)
    setInputValue("")
    setSearchQuery("")
    setApplications([])
  }

  // 过滤搜索结果，排除最近使用中的应用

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

    // Every destination is fully spelled out in its URL; the list pages take the
    // application as a plain filter scoped to its own namespace.
    const listQuery = `?namespace=${encodeURIComponent(app.namespace)}&app=${encodeURIComponent(app.name)}`

    switch (selectedCommand) {
      case "status":
        router.push(`/apps/${app.namespace}/${app.name}/status`)
        break
      case "deploy":
        router.push(`/apps/${app.namespace}/${app.name}/publish`)
        break
      case "ide":
        if (app.sourceType && app.sourceType !== "GIT") {
          toast.error(t("ide.zipUnsupported"))
          return
        }
        router.push(`/ides${listQuery}`)
        break
      case "pipeline":
        router.push(`/pipelines${listQuery}`)
        break
      case "app":
        router.push(`/apps/${app.namespace}/${app.name}`)
        break
    }
  }

  const handleBackToCommands = () => {
    setSelectedCommand(null)
    setInputValue("")
    setApplications([])
    setSearchQuery("")
    setCommandValue("")
  }

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Backspace" && inputValue === "" && selectedCommand) {
      e.preventDefault()
      handleBackToCommands()
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent showCloseButton={false} className="p-0 gap-0 max-w-2xl overflow-hidden fixed top-[20%] translate-y-0 -translate-x-1/2">
          <DialogTitle className="sr-only">{t("cmd.title")}</DialogTitle>
          <DialogDescription className="sr-only">{t("cmd.description")}</DialogDescription>
          <Command
            className="rounded-lg border shadow-md"
            value={commandValue}
            onValueChange={setCommandValue}
            filter={(value, search) => {
              const normalizedValue = value.toLowerCase()
              const normalizedSearch = search.toLowerCase()
              // App items are namespace/name format — already filtered server-side
              if (normalizedValue.includes("/")) return 1
              return normalizedValue.startsWith(normalizedSearch) ? 1 : 0
            }}
          >
            <div className="flex items-center border-b px-3">
              {selectedCommand && (
                <div className="flex items-center gap-1 mr-2">
                  {(() => {
                    const cmd = commands.find(c => c.id === selectedCommand)
                    return cmd ? (
                      <>
                        <span className="text-muted-foreground">{cmd.icon}</span>
                        <span className="text-muted-foreground text-xs font-semibold">
                          {cmd.name}
                        </span>
                      </>
                    ) : null
                  })()}
                </div>
              )}
              <CommandInput
                ref={inputRef}
                placeholder={
                  selectedCommand
                    ? t("cmd.searchAppPlaceholder")
                    : t("cmd.placeholder")
                }
                value={inputValue}
                onValueChange={setInputValue}
                onKeyDown={handleKeyDown}
                className="flex-1 h-12"
              />
              {loading && (
                <Loader2 className="size-4 animate-spin text-muted-foreground" />
              )}
            </div>
            <CommandList className="max-h-[400px]">
              {!selectedCommand ? (
                <>
                  <CommandEmpty>{t("cmd.noCommands")}</CommandEmpty>
                  <CommandGroup heading={t("cmd.availableCommands")}>
                    {commands.map((cmd) => (
                      <CommandItem
                        key={cmd.id}
                        value={cmd.id}
                        onSelect={() => handleCommandSelect(cmd.id)}
                        className="flex items-center gap-2 py-3 cursor-pointer"
                      >
                        {cmd.icon}
                        <span className="font-medium">{cmd.name}</span>
                        <span className="text-muted-foreground ml-2">
                          {cmd.description}
                        </span>
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </>
              ) : (
                <>
                  {/* Recent app section - only show when input is empty */}
                  {recentApp && !inputValue && (
                    <CommandGroup heading={t("cmd.recent")}>
                      <CommandItem
                        key={`${recentApp.namespace}/${recentApp.name}`}
                        value={`${recentApp.namespace}/${recentApp.name}`}
                        onSelect={() =>
                          handleAppSelect({
                            id: `${recentApp.namespace}/${recentApp.name}`,
                            workspaceId: "",
                            name: recentApp.name,
                            description: recentApp.description,
                            namespace: recentApp.namespace,
                            ownerName: recentApp.ownerName,
                            icon: recentApp.icon,
                          })
                        }
                        className="flex flex-col items-start gap-1 py-3 cursor-pointer"
                      >
                        <div className="flex items-center gap-2 w-full">
                          <AppIdentityMark seed={recentApp} />
                          <span className="font-medium truncate">
                            {recentApp.name}
                          </span>
                          <span className="text-xs text-muted-foreground bg-muted px-1.5 py-0.5 rounded-sm">
                            {t("common.namespace")}: {recentApp.namespace}
                          </span>
                          {recentApp.ownerName && (
                            <span className="text-xs text-muted-foreground bg-muted px-1.5 py-0.5 rounded-sm">
                              {t("common.owner")}: {recentApp.ownerName}
                            </span>
                          )}
                        </div>
                        {recentApp.description && (
                          <span className="text-sm text-muted-foreground truncate w-full">
                            {recentApp.description}
                          </span>
                        )}
                      </CommandItem>
                    </CommandGroup>
                  )}
                  {/* Separator between recent and search results */}
                  {recentApp && !inputValue && applications.length > 0 && (
                    <CommandSeparator />
                  )}
                  {/* Search results section - only show when input matches completed search */}
                  {applications.length > 0 && inputValue.trim() === searchQuery && (
                    <CommandGroup
                      heading={t("cmd.searchResults")}
                    >
                      {applications.filter((app) =>
                        inputValue || !recentApp || !(app.namespace === recentApp.namespace && app.name === recentApp.name)
                      ).map((app) => (
                        <CommandItem
                          key={`${app.namespace}/${app.name}`}
                          value={`${app.namespace}/${app.name}`}
                          onSelect={() => handleAppSelect(app)}
                          className="flex flex-col items-start gap-1 py-3 cursor-pointer"
                        >
                          <div className="flex items-center gap-2 w-full">
                            <AppIdentityMark seed={app} />
                            <span className="font-medium truncate">
                              {app.name}
                            </span>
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
                      ))}
                    </CommandGroup>
                  )}
                  {/* Searching state */}
                  {inputValue.trim() !== searchQuery && (
                    <div className="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground">
                      <Loader2 className="size-4 animate-spin" />
                      {t("cmd.searching")}
                    </div>
                  )}
                  {/* Empty state - only show when not loading and no results */}
                  {inputValue.trim() === searchQuery && !loading && applications.length === 0 && (!recentApp || !!inputValue) && (
                    <CommandEmpty>{t("cmd.noApps")}</CommandEmpty>
                  )}
                </>
              )}
            </CommandList>
            <div className="flex items-center justify-between px-3 py-2 border-t text-xs text-muted-foreground">
              <div className="flex items-center gap-4">
                <span className="flex items-center gap-1">
                  <kbd className="bg-muted px-1.5 py-0.5 rounded-sm">/</kbd>
                  {t("cmd.toggle")}
                </span>
                {selectedCommand && (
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
          </Command>
        </DialogContent>
      </Dialog>
  )
}
