"use client"

import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import {
  ChevronRight,
  File as FileIcon,
  FileSymlink,
  Folder,
  FolderPlus,
  FolderSymlink,
  Loader2,
  RefreshCw,
} from "lucide-react"
import { useTheme } from "next-themes"
import { PodFileEntry } from "@/lib/api/pod-files"
import { cn } from "@/lib/utils"
import { useLanguage } from "@/contexts/language-context"
import { toast } from "sonner"
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@/components/ui/context-menu"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  FileDeleteDialog,
  FileEditDialog,
  FileMkdirDialog,
  FileRenameDialog,
  type DeleteState,
  type EditState,
  type MkdirState,
  type RenameState,
} from "@/components/file-tree-dialogs"

export interface FileTreeProps {
  listDirectory: (path: string) => Promise<PodFileEntry[]>
  getDownloadUrl: (path: string) => string
  uploadFile?: (parentDir: string, file: File) => Promise<void>
  getFileContent?: (path: string) => Promise<string>
  saveFileContent?: (path: string, content: string) => Promise<void>
  deletePath?: (path: string) => Promise<void>
  renamePath?: (fromPath: string, toPath: string) => Promise<void>
  createDirectory?: (path: string) => Promise<void>
  rootPath?: string
}

interface NodeState {
  entries: PodFileEntry[] | null
  loading: boolean
  error: string | null
  expanded: boolean
}

const LANGUAGE_BY_EXT: Record<string, string> = {
  ts: "typescript",
  tsx: "typescript",
  js: "javascript",
  jsx: "javascript",
  json: "json",
  yaml: "yaml",
  yml: "yaml",
  sh: "shell",
  bash: "shell",
  py: "python",
  java: "java",
  go: "go",
  rs: "rust",
  html: "html",
  htm: "html",
  css: "css",
  scss: "scss",
  md: "markdown",
  markdown: "markdown",
  xml: "xml",
  sql: "sql",
  toml: "ini",
  ini: "ini",
  conf: "ini",
  properties: "properties",
}

function detectLanguage(name: string): string {
  const lower = name.toLowerCase()
  if (lower === "dockerfile" || lower.endsWith(".dockerfile")) return "dockerfile"
  const dot = lower.lastIndexOf(".")
  if (dot < 0) return "plaintext"
  return LANGUAGE_BY_EXT[lower.slice(dot + 1)] ?? "plaintext"
}

function parentDirOf(path: string): string {
  if (!path || path === "/") return "/"
  const trimmed = path.replace(/\/+$/, "")
  const idx = trimmed.lastIndexOf("/")
  if (idx <= 0) return "/"
  return trimmed.slice(0, idx)
}

function joinChildPath(parent: string, name: string): string {
  return parent === "/" ? `/${name}` : `${parent}/${name}`
}

function isInvalidEntryName(name: string): boolean {
  return name.includes("/") || name === "." || name === ".."
}

function getErrorMessage(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback
}

function isDirectoryEntry(entry: PodFileEntry): boolean {
  return entry.type === "DIRECTORY" || entry.type === "SYMLINK_DIRECTORY"
}

function isFileEntry(entry: PodFileEntry): boolean {
  return entry.type === "FILE" || entry.type === "SYMLINK_FILE"
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ["KB", "MB", "GB", "TB"]
  let value = bytes / 1024
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex += 1
  }
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unitIndex]}`
}

function triggerFileDownload(getDownloadUrl: (path: string) => string, entry: PodFileEntry, fallbackError: string) {
  try {
    const url = getDownloadUrl(entry.path)
    const a = Object.assign(document.createElement("a"), { href: url, download: entry.name })
    document.body.appendChild(a)
    a.click()
    a.remove()
  } catch (err) {
    toast.error(getErrorMessage(err, fallbackError))
  }
}

async function copyTextToClipboard(text: string, copiedLabel: string, failedLabel: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(copiedLabel)
  } catch {
    toast.error(failedLabel)
  }
}

function useDirectoryNodes(
  listDirectory: (path: string) => Promise<PodFileEntry[]>,
  rootPath: string
) {
  const { t } = useLanguage()
  const [nodes, setNodes] = useState<Record<string, NodeState>>({})

  const loadDirectory = useCallback(
    async (path: string) => {
      setNodes((prev) => ({
        ...prev,
        [path]: {
          ...(prev[path] ?? { entries: null, expanded: true }),
          loading: true,
          error: null,
          expanded: true,
        },
      }))
      try {
        const entries = await listDirectory(path)
        setNodes((prev) => ({
          ...prev,
          [path]: { entries, loading: false, error: null, expanded: true },
        }))
      } catch (err) {
        setNodes((prev) => ({
          ...prev,
          [path]: {
            entries: prev[path]?.entries ?? null,
            loading: false,
            error: getErrorMessage(err, t("terminal.files.loadFailed")),
            expanded: true,
          },
        }))
      }
    },
    [listDirectory, t]
  )

  useEffect(() => {
    void loadDirectory(rootPath)
  }, [loadDirectory, rootPath])

  const toggle = useCallback(
    (entry: PodFileEntry) => {
      if (!isDirectoryEntry(entry)) return
      const existing = nodes[entry.path]
      if (existing?.expanded) {
        setNodes((prev) => ({ ...prev, [entry.path]: { ...existing, expanded: false } }))
      } else if (existing?.entries) {
        setNodes((prev) => ({ ...prev, [entry.path]: { ...existing, expanded: true } }))
      } else {
        void loadDirectory(entry.path)
      }
    },
    [loadDirectory, nodes]
  )

  const refreshParent = useCallback(
    (path: string) => {
      const parent = parentDirOf(path)
      if (nodes[parent] || parent === rootPath) {
        void loadDirectory(parent)
      }
    },
    [nodes, loadDirectory, rootPath]
  )

  const refreshIfLoaded = useCallback(
    (dir: string) => {
      if (nodes[dir]) {
        void loadDirectory(dir)
      }
    },
    [nodes, loadDirectory]
  )

  return { nodes, loadDirectory, toggle, refreshParent, refreshIfLoaded }
}

function useFileUpload(
  uploadFile: ((parentDir: string, file: File) => Promise<void>) | undefined,
  loadDirectory: (path: string) => Promise<void>
) {
  const { t } = useLanguage()
  const [uploadingDirs, setUploadingDirs] = useState<Record<string, boolean>>({})
  const fileInputRef = useRef<HTMLInputElement>(null)
  const fileInputTargetRef = useRef<string | null>(null)

  const handleUpload = useCallback(
    async (parentDir: string, file: File) => {
      if (!uploadFile) return
      setUploadingDirs((prev) => ({ ...prev, [parentDir]: true }))
      try {
        await uploadFile(parentDir, file)
        toast.success(t("terminal.files.uploadSuccess"))
        await loadDirectory(parentDir)
      } catch (err) {
        toast.error(getErrorMessage(err, t("terminal.files.uploadFailed")))
      } finally {
        setUploadingDirs((prev) => {
          const next = { ...prev }
          delete next[parentDir]
          return next
        })
      }
    },
    [uploadFile, t, loadDirectory]
  )

  const triggerUpload = useCallback((parentDir: string) => {
    fileInputTargetRef.current = parentDir
    if (fileInputRef.current) {
      fileInputRef.current.value = ""
      fileInputRef.current.click()
    }
  }, [])

  const onFileInputChange = useCallback(
    async (event: React.ChangeEvent<HTMLInputElement>) => {
      const file = event.target.files?.[0]
      const target = fileInputTargetRef.current
      fileInputTargetRef.current = null
      if (!file || !target) return
      await handleUpload(target, file)
    },
    [handleUpload]
  )

  return { uploadingDirs, fileInputRef, handleUpload, triggerUpload, onFileInputChange }
}

function useFileEdit(
  getFileContent?: (path: string) => Promise<string>,
  saveFileContent?: (path: string, content: string) => Promise<void>
) {
  const { t } = useLanguage()
  const [edit, setEdit] = useState<EditState | null>(null)

  const openEdit = useCallback(
    async (entry: PodFileEntry) => {
      if (!getFileContent) return
      const language = detectLanguage(entry.name)
      setEdit({
        path: entry.path,
        language,
        original: "",
        draft: "",
        loading: true,
        saving: false,
        error: null,
      })
      try {
        const content = await getFileContent(entry.path)
        setEdit({
          path: entry.path,
          language,
          original: content,
          draft: content,
          loading: false,
          saving: false,
          error: null,
        })
      } catch (err) {
        setEdit({
          path: entry.path,
          language,
          original: "",
          draft: "",
          loading: false,
          saving: false,
          error: getErrorMessage(err, t("terminal.files.loadFileFailed")),
        })
      }
    },
    [getFileContent, t]
  )

  const updateEditDraft = useCallback((draft: string) => {
    setEdit((prev) => (prev ? { ...prev, draft } : prev))
  }, [])

  const saveEdit = useCallback(async () => {
    if (!edit || !saveFileContent) return
    setEdit({ ...edit, saving: true, error: null })
    try {
      await saveFileContent(edit.path, edit.draft)
      toast.success(t("terminal.files.saveSuccess"))
      setEdit(null)
    } catch (err) {
      const error = getErrorMessage(err, t("terminal.files.saveFailed"))
      setEdit((prev) => (prev ? { ...prev, saving: false, error } : prev))
    }
  }, [edit, saveFileContent, t])

  return { edit, openEdit, closeEdit: () => setEdit(null), updateEditDraft, saveEdit }
}

function useFileRename(
  renamePath: ((fromPath: string, toPath: string) => Promise<void>) | undefined,
  refreshParent: (path: string) => void
) {
  const { t } = useLanguage()
  const [rename, setRename] = useState<RenameState | null>(null)

  const openRename = useCallback((entry: PodFileEntry) => {
    setRename({ entry, draft: entry.name, saving: false, error: null })
  }, [])

  const updateRenameDraft = useCallback((draft: string) => {
    setRename((prev) => (prev ? { ...prev, draft, error: null } : prev))
  }, [])

  const confirmRename = useCallback(async () => {
    if (!rename || !renamePath) return
    const trimmed = rename.draft.trim()
    if (!trimmed || trimmed === rename.entry.name) {
      setRename(null)
      return
    }
    if (isInvalidEntryName(trimmed)) {
      setRename({ ...rename, error: t("terminal.files.renameInvalid") })
      return
    }
    const toPath = joinChildPath(parentDirOf(rename.entry.path), trimmed)
    setRename({ ...rename, saving: true, error: null })
    try {
      await renamePath(rename.entry.path, toPath)
      toast.success(t("terminal.files.renameSuccess"))
      setRename(null)
      refreshParent(rename.entry.path)
    } catch (err) {
      const error = getErrorMessage(err, t("terminal.files.renameFailed"))
      setRename((prev) => (prev ? { ...prev, saving: false, error } : prev))
    }
  }, [rename, renamePath, t, refreshParent])

  return { rename, openRename, closeRename: () => setRename(null), updateRenameDraft, confirmRename }
}

function useFileDelete(
  deletePath: ((path: string) => Promise<void>) | undefined,
  refreshParent: (path: string) => void
) {
  const { t } = useLanguage()
  const [del, setDel] = useState<DeleteState | null>(null)

  const openDelete = useCallback((entry: PodFileEntry) => {
    setDel({ entry, deleting: false })
  }, [])

  const confirmDelete = useCallback(async () => {
    if (!del || !deletePath) return
    setDel({ ...del, deleting: true })
    try {
      await deletePath(del.entry.path)
      toast.success(t("terminal.files.deleteSuccess"))
      const targetPath = del.entry.path
      setDel(null)
      refreshParent(targetPath)
    } catch (err) {
      toast.error(getErrorMessage(err, t("terminal.files.deleteFailed")))
      setDel((prev) => (prev ? { ...prev, deleting: false } : prev))
    }
  }, [del, deletePath, t, refreshParent])

  return { del, openDelete, closeDelete: () => setDel(null), confirmDelete }
}

function useFileMkdir(
  createDirectory: ((path: string) => Promise<void>) | undefined,
  refreshIfLoaded: (dir: string) => void
) {
  const { t } = useLanguage()
  const [mkdir, setMkdir] = useState<MkdirState | null>(null)

  const openMkdir = useCallback((parentDir: string) => {
    setMkdir({ parentDir, draft: "", saving: false, error: null })
  }, [])

  const updateMkdirDraft = useCallback((draft: string) => {
    setMkdir((prev) => (prev ? { ...prev, draft, error: null } : prev))
  }, [])

  const confirmMkdir = useCallback(async () => {
    if (!mkdir || !createDirectory) return
    const trimmed = mkdir.draft.trim()
    if (!trimmed || isInvalidEntryName(trimmed)) {
      setMkdir({ ...mkdir, error: t("terminal.files.renameInvalid") })
      return
    }
    const targetPath = joinChildPath(mkdir.parentDir, trimmed)
    setMkdir({ ...mkdir, saving: true, error: null })
    try {
      await createDirectory(targetPath)
      toast.success(t("terminal.files.newFolderSuccess"))
      setMkdir(null)
      refreshIfLoaded(mkdir.parentDir)
    } catch (err) {
      const error = getErrorMessage(err, "Create failed")
      setMkdir((prev) => (prev ? { ...prev, saving: false, error } : prev))
    }
  }, [mkdir, createDirectory, t, refreshIfLoaded])

  return { mkdir, openMkdir, closeMkdir: () => setMkdir(null), updateMkdirDraft, confirmMkdir }
}

export default function FileTree({
  listDirectory,
  getDownloadUrl,
  uploadFile,
  getFileContent,
  saveFileContent,
  deletePath,
  renamePath,
  createDirectory,
  rootPath = "/",
}: FileTreeProps) {
  const { resolvedTheme } = useTheme()
  const editorTheme = useMemo(() => (resolvedTheme === "dark" ? "vs-dark" : "vs-light"), [resolvedTheme])

  const { nodes, loadDirectory, toggle, refreshParent, refreshIfLoaded } = useDirectoryNodes(
    listDirectory,
    rootPath
  )
  const { uploadingDirs, fileInputRef, handleUpload, triggerUpload, onFileInputChange } = useFileUpload(
    uploadFile,
    loadDirectory
  )
  const { edit, openEdit, closeEdit, updateEditDraft, saveEdit } = useFileEdit(
    getFileContent,
    saveFileContent
  )
  const { rename, openRename, closeRename, updateRenameDraft, confirmRename } = useFileRename(
    renamePath,
    refreshParent
  )
  const { del, openDelete, closeDelete, confirmDelete } = useFileDelete(deletePath, refreshParent)
  const { mkdir, openMkdir, closeMkdir, updateMkdirDraft, confirmMkdir } = useFileMkdir(
    createDirectory,
    refreshIfLoaded
  )

  const rootState = nodes[rootPath]
  const rootUploading = Boolean(uploadingDirs[rootPath])

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      <input ref={fileInputRef} type="file" className="hidden" onChange={onFileInputChange} />
      <FileTreeHeader
        canCreateDirectory={Boolean(createDirectory)}
        loading={Boolean(rootState?.loading)}
        onNewFolder={() => openMkdir(rootPath)}
        onRefresh={() => void loadDirectory(rootPath)}
      />
      <RootDropZone
        rootPath={rootPath}
        canUpload={Boolean(uploadFile)}
        uploading={rootUploading}
        onUpload={handleUpload}
      >
        <div className="min-h-0 flex-1 overflow-auto py-1 font-mono text-xs">
          <FileTreeBody
            rootState={rootState}
            nodes={nodes}
            uploadingDirs={uploadingDirs}
            onToggle={toggle}
            getDownloadUrl={getDownloadUrl}
            canUpload={Boolean(uploadFile)}
            canEdit={Boolean(getFileContent && saveFileContent)}
            canRename={Boolean(renamePath)}
            canDelete={Boolean(deletePath)}
            canMkdir={Boolean(createDirectory)}
            onTriggerUpload={triggerUpload}
            onUploadFiles={handleUpload}
            onEdit={openEdit}
            onRename={openRename}
            onDelete={openDelete}
            onMkdir={openMkdir}
          />
        </div>
      </RootDropZone>

      <FileEditDialog
        edit={edit}
        editorTheme={editorTheme}
        onClose={closeEdit}
        onDraftChange={updateEditDraft}
        onSave={() => void saveEdit()}
      />
      <FileRenameDialog
        rename={rename}
        onClose={closeRename}
        onDraftChange={updateRenameDraft}
        onConfirm={() => void confirmRename()}
      />
      <FileDeleteDialog
        del={del}
        onClose={closeDelete}
        onConfirm={() => void confirmDelete()}
      />
      <FileMkdirDialog
        mkdir={mkdir}
        onClose={closeMkdir}
        onDraftChange={updateMkdirDraft}
        onConfirm={() => void confirmMkdir()}
      />
    </div>
  )
}

interface FileTreeHeaderProps {
  canCreateDirectory: boolean
  loading: boolean
  onNewFolder: () => void
  onRefresh: () => void
}

function FileTreeHeader({
  canCreateDirectory,
  loading,
  onNewFolder,
  onRefresh,
}: FileTreeHeaderProps) {
  const { t } = useLanguage()

  return (
    <div className="flex h-9 shrink-0 items-center justify-between gap-2 border-b border-sidebar-border px-3">
      <span className="truncate text-xs font-medium text-foreground/80">
        {t("terminal.files.title")}
      </span>
      <div className="flex items-center gap-1">
        {canCreateDirectory ? (
          <button
            type="button"
            onClick={onNewFolder}
            className="inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
            title={t("terminal.files.newFolder")}
          >
            <FolderPlus className="size-3.5" />
          </button>
        ) : null}
        <button
          type="button"
          onClick={onRefresh}
          className="inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
          title={t("common.refresh")}
        >
          {loading ? (
            <Loader2 className="size-3.5 animate-spin" />
          ) : (
            <RefreshCw className="size-3.5" />
          )}
        </button>
      </div>
    </div>
  )
}

interface TreeSharedProps {
  nodes: Record<string, NodeState>
  uploadingDirs: Record<string, boolean>
  onToggle: (entry: PodFileEntry) => void
  getDownloadUrl: (path: string) => string
  canUpload: boolean
  canEdit: boolean
  canRename: boolean
  canDelete: boolean
  canMkdir: boolean
  onTriggerUpload: (parentDir: string) => void
  onUploadFiles: (parentDir: string, file: File) => Promise<void>
  onEdit: (entry: PodFileEntry) => void
  onRename: (entry: PodFileEntry) => void
  onDelete: (entry: PodFileEntry) => void
  onMkdir: (parentDir: string) => void
}

function FileTreeBody({
  rootState,
  ...shared
}: TreeSharedProps & { rootState: NodeState | undefined }) {
  const { t } = useLanguage()

  if (rootState?.error && !rootState.entries) {
    return <div className="px-3 py-2 text-destructive">{rootState.error}</div>
  }
  if (!rootState?.entries && rootState?.loading) {
    return (
      <div className="flex items-center gap-2 px-3 py-2 text-muted-foreground">
        <Loader2 className="size-3.5 animate-spin" />
        <span>{t("common.loading")}</span>
      </div>
    )
  }
  return <TreeLevel entries={rootState?.entries ?? []} depth={0} {...shared} />
}

interface RootDropZoneProps {
  rootPath: string
  canUpload: boolean
  uploading: boolean
  onUpload: (parentDir: string, file: File) => Promise<void>
  children: React.ReactNode
}

function RootDropZone({ rootPath, canUpload, uploading, onUpload, children }: RootDropZoneProps) {
  const [isOver, setIsOver] = useState(false)

  if (!canUpload) {
    return <div className="flex min-h-0 flex-1 flex-col">{children}</div>
  }

  return (
    <div
      className={cn(
        "flex min-h-0 flex-1 flex-col relative",
        isOver && "ring-2 ring-inset ring-primary/60"
      )}
      onDragEnter={(e) => {
        if (e.dataTransfer.types.includes("Files")) {
          e.preventDefault()
          setIsOver(true)
        }
      }}
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes("Files")) {
          e.preventDefault()
          e.dataTransfer.dropEffect = "copy"
        }
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) {
          setIsOver(false)
        }
      }}
      onDrop={(e) => {
        if (!e.dataTransfer.types.includes("Files")) return
        e.preventDefault()
        setIsOver(false)
        const file = e.dataTransfer.files?.[0]
        if (file) {
          void onUpload(rootPath, file)
        }
      }}
    >
      {children}
      {uploading && (
        <div className="pointer-events-none absolute inset-x-0 bottom-0 flex items-center gap-2 border-t bg-background/90 px-3 py-1 text-[11px] text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          <span>Uploading…</span>
        </div>
      )}
    </div>
  )
}

interface TreeLevelProps extends TreeSharedProps {
  entries: PodFileEntry[]
  depth: number
}

function TreeLevel({ entries, depth, ...shared }: TreeLevelProps) {
  if (entries.length === 0) {
    return (
      <div
        className="px-3 py-1 italic text-muted-foreground"
        style={{ paddingLeft: 12 + depth * 12 }}
      >
        (empty)
      </div>
    )
  }
  return (
    <ul className="select-none">
      {entries.map((entry) => (
        <TreeRow key={entry.path} entry={entry} depth={depth} {...shared} />
      ))}
    </ul>
  )
}

interface TreeRowProps extends TreeSharedProps {
  entry: PodFileEntry
  depth: number
}

function TreeRow({ entry, depth, ...shared }: TreeRowProps) {
  const { t } = useLanguage()
  const isDir = isDirectoryEntry(entry)
  const isFile = isFileEntry(entry)
  const state = shared.nodes[entry.path]
  const expanded = isDir && Boolean(state?.expanded)
  const indent = 8 + depth * 12
  const showSize = isFile && entry.size != null
  const dirLoading = Boolean(state?.loading || (isDir && shared.uploadingDirs[entry.path]))
  const canDrop = isDir && shared.canUpload
  const [dragOver, setDragOver] = useState(false)

  const handleDragEnter = (e: React.DragEvent<HTMLDivElement>) => {
    if (!canDrop || !e.dataTransfer.types.includes("Files")) return
    e.preventDefault()
    e.stopPropagation()
    setDragOver(true)
  }

  const handleDragOver = (e: React.DragEvent<HTMLDivElement>) => {
    if (!canDrop || !e.dataTransfer.types.includes("Files")) return
    e.preventDefault()
    e.stopPropagation()
    e.dataTransfer.dropEffect = "copy"
  }

  const handleDrop = (e: React.DragEvent<HTMLDivElement>) => {
    if (!canDrop || !e.dataTransfer.types.includes("Files")) return
    e.preventDefault()
    e.stopPropagation()
    setDragOver(false)
    const file = e.dataTransfer.files?.[0]
    if (!file) return
    if (!state?.expanded) {
      shared.onToggle(entry)
    }
    void shared.onUploadFiles(entry.path, file)
  }

  return (
    <li>
      <ContextMenu>
        <ContextMenuTrigger
          render={
            <div
              className={cn("group/ctx", dragOver && "bg-primary/10")}
              onDragEnter={handleDragEnter}
              onDragOver={handleDragOver}
              onDragLeave={(e) => {
                if (e.currentTarget === e.target) setDragOver(false)
              }}
              onDrop={handleDrop}
            />
          }
        >
          <TooltipProvider delay={300}>
            <Tooltip>
              <TooltipTrigger
                render={
                  <button
                    type="button"
                    onClick={() => shared.onToggle(entry)}
                    onDoubleClick={() => {
                      if (isFile && shared.canEdit) shared.onEdit(entry)
                    }}
                    className={cn(
                      "group flex w-full items-center gap-1.5 px-2 py-0.5 text-left transition-colors hover:bg-muted group-data-open/ctx:bg-muted",
                      isDir ? "cursor-pointer" : "cursor-default text-muted-foreground"
                    )}
                    style={{ paddingLeft: indent }}
                  />
                }
              >
                <span className="flex w-3.5 shrink-0 items-center justify-center">
                  <TreeRowIndicator isDir={isDir} loading={dirLoading} expanded={expanded} />
                </span>
                <span className="flex w-4 shrink-0 items-center justify-center">
                  <TreeRowIcon entryType={entry.type} isDir={isDir} />
                </span>
                <span className="min-w-0 flex-1 truncate">{entry.name}</span>
                {showSize ? (
                  <span className="shrink-0 pl-2 tabular-nums text-[11px] text-muted-foreground/70">
                    {formatBytes(entry.size!)}
                  </span>
                ) : null}
              </TooltipTrigger>
              <TooltipContent
                side="right"
                align="center"
                className="max-w-md break-all whitespace-normal"
              >
                <div className="font-medium">{entry.name}</div>
                <div className="text-[11px] opacity-70">{entry.path}</div>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </ContextMenuTrigger>
        <TreeRowContextMenu
          entry={entry}
          isDir={isDir}
          isFile={isFile}
          canEdit={shared.canEdit}
          canMkdir={shared.canMkdir}
          canUpload={shared.canUpload}
          canRename={shared.canRename}
          canDelete={shared.canDelete}
          onEdit={shared.onEdit}
          onMkdir={shared.onMkdir}
          onTriggerUpload={shared.onTriggerUpload}
          onCopy={(text) =>
            void copyTextToClipboard(text, t("terminal.files.copied"), t("terminal.files.copyFailed"))
          }
          onDownload={() =>
            triggerFileDownload(shared.getDownloadUrl, entry, t("terminal.files.downloadFailed"))
          }
          onRename={shared.onRename}
          onDelete={shared.onDelete}
        />
      </ContextMenu>
      {expanded && (
        <TreeRowChildren state={state} depth={depth} indent={indent} {...shared} />
      )}
    </li>
  )
}

function TreeRowIndicator({
  isDir,
  loading,
  expanded,
}: {
  isDir: boolean
  loading: boolean
  expanded: boolean
}) {
  if (!isDir) return null
  if (loading) {
    return <Loader2 className="size-3 animate-spin text-muted-foreground" />
  }
  return (
    <ChevronRight
      className={cn(
        "size-3 text-muted-foreground transition-transform",
        expanded && "rotate-90"
      )}
    />
  )
}

function TreeRowIcon({ entryType, isDir }: { entryType: PodFileEntry["type"]; isDir: boolean }) {
  if (entryType === "SYMLINK_DIRECTORY") {
    return <FolderSymlink className="size-3.5 text-violet-500" />
  }
  if (entryType === "SYMLINK_FILE") {
    return <FileSymlink className="size-3.5 text-violet-500" />
  }
  if (isDir) {
    return <Folder className="size-3.5 text-sky-500" />
  }
  return <FileIcon className="size-3.5 text-muted-foreground" />
}

interface TreeRowContextMenuProps {
  entry: PodFileEntry
  isDir: boolean
  isFile: boolean
  canEdit: boolean
  canMkdir: boolean
  canUpload: boolean
  canRename: boolean
  canDelete: boolean
  onEdit: (entry: PodFileEntry) => void
  onMkdir: (parentDir: string) => void
  onTriggerUpload: (parentDir: string) => void
  onCopy: (text: string) => void
  onDownload: () => void
  onRename: (entry: PodFileEntry) => void
  onDelete: (entry: PodFileEntry) => void
}

function TreeRowContextMenu({
  entry,
  isDir,
  isFile,
  canEdit,
  canMkdir,
  canUpload,
  canRename,
  canDelete,
  onEdit,
  onMkdir,
  onTriggerUpload,
  onCopy,
  onDownload,
  onRename,
  onDelete,
}: TreeRowContextMenuProps) {
  const { t } = useLanguage()

  return (
    <ContextMenuContent>
      {isFile && canEdit && (
        <>
          <ContextMenuItem onClick={() => onEdit(entry)} className="cursor-pointer">
            {t("terminal.files.edit")}
          </ContextMenuItem>
          <ContextMenuSeparator />
        </>
      )}
      {isDir && (
        <DirectoryContextMenuItems
          path={entry.path}
          canMkdir={canMkdir}
          canUpload={canUpload}
          onMkdir={onMkdir}
          onTriggerUpload={onTriggerUpload}
        />
      )}
      <ContextMenuItem onClick={() => onCopy(entry.path)} className="cursor-pointer">
        {t("terminal.files.copyPath")}
      </ContextMenuItem>
      <ContextMenuItem onClick={() => onCopy(entry.name)} className="cursor-pointer">
        {t("terminal.files.copyName")}
      </ContextMenuItem>
      {isFile && (
        <ContextMenuItem onClick={onDownload} className="cursor-pointer">
          {t("terminal.files.download")}
        </ContextMenuItem>
      )}
      <MutationContextMenuItems
        entry={entry}
        canRename={canRename}
        canDelete={canDelete}
        onRename={onRename}
        onDelete={onDelete}
      />
    </ContextMenuContent>
  )
}

function DirectoryContextMenuItems({
  path,
  canMkdir,
  canUpload,
  onMkdir,
  onTriggerUpload,
}: {
  path: string
  canMkdir: boolean
  canUpload: boolean
  onMkdir: (parentDir: string) => void
  onTriggerUpload: (parentDir: string) => void
}) {
  const { t } = useLanguage()
  if (!canMkdir && !canUpload) return null

  return (
    <>
      {canMkdir && (
        <ContextMenuItem onClick={() => onMkdir(path)} className="cursor-pointer">
          {t("terminal.files.newFolderHere")}
        </ContextMenuItem>
      )}
      {canUpload && (
        <ContextMenuItem onClick={() => onTriggerUpload(path)} className="cursor-pointer">
          {t("terminal.files.uploadHere")}
        </ContextMenuItem>
      )}
      <ContextMenuSeparator />
    </>
  )
}

function MutationContextMenuItems({
  entry,
  canRename,
  canDelete,
  onRename,
  onDelete,
}: {
  entry: PodFileEntry
  canRename: boolean
  canDelete: boolean
  onRename: (entry: PodFileEntry) => void
  onDelete: (entry: PodFileEntry) => void
}) {
  const { t } = useLanguage()
  if (!canRename && !canDelete) return null

  return (
    <>
      <ContextMenuSeparator />
      {canRename && (
        <ContextMenuItem onClick={() => onRename(entry)} className="cursor-pointer">
          {t("terminal.files.rename")}
        </ContextMenuItem>
      )}
      {canDelete && (
        <ContextMenuItem
          onClick={() => onDelete(entry)}
          className="cursor-pointer text-destructive focus:text-destructive"
        >
          {t("terminal.files.delete")}
        </ContextMenuItem>
      )}
    </>
  )
}

function TreeRowChildren({
  state,
  depth,
  indent,
  ...shared
}: TreeSharedProps & {
  state: NodeState | undefined
  depth: number
  indent: number
}) {
  if (state?.error) {
    return (
      <div className="px-3 py-1 text-destructive" style={{ paddingLeft: indent + 16 }}>
        {state.error}
      </div>
    )
  }
  if (!state?.entries) return null
  return <TreeLevel entries={state.entries} depth={depth + 1} {...shared} />
}
