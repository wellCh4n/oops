"use client"

import dynamic from "next/dynamic"
import { Loader2 } from "lucide-react"
import { PodFileEntry } from "@/lib/api/pod-files"
import { useLanguage } from "@/contexts/language-context"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

const MonacoEditor = dynamic(() => import("@monaco-editor/react"), { ssr: false })

export interface EditState {
  path: string
  language: string
  original: string
  draft: string
  loading: boolean
  saving: boolean
  error: string | null
}

export interface RenameState {
  entry: PodFileEntry
  draft: string
  saving: boolean
  error: string | null
}

export interface DeleteState {
  entry: PodFileEntry
  deleting: boolean
}

export interface MkdirState {
  parentDir: string
  draft: string
  saving: boolean
  error: string | null
}

function pathBaseName(path: string): string {
  const trimmed = path.replace(/\/+$/, "")
  const idx = trimmed.lastIndexOf("/")
  return idx >= 0 ? trimmed.slice(idx + 1) : trimmed
}

interface FileEditDialogProps {
  edit: EditState | null
  editorTheme: string
  onClose: () => void
  onDraftChange: (draft: string) => void
  onSave: () => void
}

export function FileEditDialog({
  edit,
  editorTheme,
  onClose,
  onDraftChange,
  onSave,
}: FileEditDialogProps) {
  const { t } = useLanguage()
  const saveDisabled =
    !edit || edit.loading || edit.saving || edit.draft === edit.original || Boolean(edit.error)

  return (
    <Dialog open={Boolean(edit)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-w-4xl">
        <DialogHeader>
          <DialogTitle className="font-mono text-sm">
            {edit ? pathBaseName(edit.path) : ""}
          </DialogTitle>
          <DialogDescription className="font-mono text-[11px] text-muted-foreground break-all">
            {edit?.path}
          </DialogDescription>
        </DialogHeader>
        <div className="h-[60vh] overflow-hidden rounded-md border">
          <FileEditDialogBody
            edit={edit}
            editorTheme={editorTheme}
            onDraftChange={onDraftChange}
          />
        </div>
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={onClose} disabled={edit?.saving}>
            {t("common.cancel")}
          </Button>
          <Button size="sm" onClick={onSave} disabled={saveDisabled}>
            {edit?.saving ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
                {t("terminal.files.saving")}
              </>
            ) : (
              t("terminal.files.save")
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function FileEditDialogBody({
  edit,
  editorTheme,
  onDraftChange,
}: {
  edit: EditState | null
  editorTheme: string
  onDraftChange: (draft: string) => void
}) {
  const { t } = useLanguage()

  if (!edit) return null
  if (edit.loading) {
    return (
      <div className="flex h-full items-center justify-center text-muted-foreground gap-2 text-sm">
        <Loader2 className="size-4 animate-spin" />
        <span>{t("common.loading")}</span>
      </div>
    )
  }
  if (edit.error) {
    return (
      <div className="flex h-full items-center justify-center text-destructive text-sm">
        {edit.error}
      </div>
    )
  }
  return (
    <MonacoEditor
      height="100%"
      language={edit.language}
      theme={editorTheme}
      value={edit.draft}
      onChange={(value) => onDraftChange(value ?? "")}
      options={{
        minimap: { enabled: false },
        scrollBeyondLastLine: false,
        automaticLayout: true,
        wordWrap: "on",
      }}
    />
  )
}

interface FileRenameDialogProps {
  rename: RenameState | null
  onClose: () => void
  onDraftChange: (draft: string) => void
  onConfirm: () => void
}

export function FileRenameDialog({
  rename,
  onClose,
  onDraftChange,
  onConfirm,
}: FileRenameDialogProps) {
  const { t } = useLanguage()
  const confirmDisabled =
    !rename ||
    rename.saving ||
    !rename.draft.trim() ||
    rename.draft.trim() === rename.entry.name

  return (
    <Dialog
      open={Boolean(rename)}
      onOpenChange={(open) => {
        if (!open && !rename?.saving) onClose()
      }}
    >
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t("terminal.files.rename")}</DialogTitle>
          <DialogDescription className="font-mono text-[11px] break-all">
            {rename?.entry.path}
          </DialogDescription>
        </DialogHeader>
        <Input
          value={rename?.draft ?? ""}
          onChange={(e) => onDraftChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault()
              onConfirm()
            }
          }}
          autoFocus
          disabled={rename?.saving}
        />
        {rename?.error && <div className="text-xs text-destructive">{rename.error}</div>}
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={onClose} disabled={rename?.saving}>
            {t("common.cancel")}
          </Button>
          <Button size="sm" onClick={onConfirm} disabled={confirmDisabled}>
            {rename?.saving ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
                {t("terminal.files.saving")}
              </>
            ) : (
              t("common.confirm")
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

interface FileDeleteDialogProps {
  del: DeleteState | null
  onClose: () => void
  onConfirm: () => void
}

export function FileDeleteDialog({ del, onClose, onConfirm }: FileDeleteDialogProps) {
  const { t } = useLanguage()

  return (
    <AlertDialog
      open={Boolean(del)}
      onOpenChange={(open) => {
        if (!open && !del?.deleting) onClose()
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("terminal.files.deleteConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            <span className="block">{t("terminal.files.deleteConfirmBody")}</span>
            <span className="mt-2 block break-all font-mono text-[11px]">{del?.entry.path}</span>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={del?.deleting}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction
            onClick={(e) => {
              e.preventDefault()
              onConfirm()
            }}
            disabled={del?.deleting}
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            {del?.deleting ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
                {t("terminal.files.saving")}
              </>
            ) : (
              t("terminal.files.delete")
            )}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

interface FileMkdirDialogProps {
  mkdir: MkdirState | null
  onClose: () => void
  onDraftChange: (draft: string) => void
  onConfirm: () => void
}

export function FileMkdirDialog({
  mkdir,
  onClose,
  onDraftChange,
  onConfirm,
}: FileMkdirDialogProps) {
  const { t } = useLanguage()
  const confirmDisabled = !mkdir || mkdir.saving || !mkdir.draft.trim()

  return (
    <Dialog
      open={Boolean(mkdir)}
      onOpenChange={(open) => {
        if (!open && !mkdir?.saving) onClose()
      }}
    >
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t("terminal.files.newFolderTitle")}</DialogTitle>
          <DialogDescription className="font-mono text-[11px] break-all">
            {mkdir?.parentDir}
          </DialogDescription>
        </DialogHeader>
        <Input
          value={mkdir?.draft ?? ""}
          placeholder={t("terminal.files.newFolderPlaceholder")}
          onChange={(e) => onDraftChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault()
              onConfirm()
            }
          }}
          autoFocus
          disabled={mkdir?.saving}
        />
        {mkdir?.error && <div className="text-xs text-destructive">{mkdir.error}</div>}
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={onClose} disabled={mkdir?.saving}>
            {t("common.cancel")}
          </Button>
          <Button size="sm" onClick={onConfirm} disabled={confirmDisabled}>
            {mkdir?.saving ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
                {t("terminal.files.saving")}
              </>
            ) : (
              t("common.confirm")
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
