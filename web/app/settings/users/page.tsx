"use client"

import { useEffect, useState, useCallback } from "react"
import { Plus, Eye, EyeOff, Search, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog"
import { DataTable } from "@/components/ui/data-table"
import { Pagination } from "@/components/ui/pagination"
import { toast } from "sonner"
import { useIsAdmin } from "@/hooks/use-client-auth"
import { getColumns } from "./columns"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import { useLanguage } from "@/contexts/language-context"
import { fetchUsersPage, createUser, updateUser, deleteUser, User } from "@/lib/api/users"
import { usePageSize } from "@/contexts/preferences-context"

export default function UsersPage() {
  const [users, setUsers] = useState<User[]>([])
  const [page, setPage] = useState(1)
  const { size, rememberSize } = usePageSize()
  const [totalPages, setTotalPages] = useState(0)
  const [total, setTotal] = useState(0)
  const [tableLoading, setTableLoading] = useState(true)
  const admin = useIsAdmin()
  const [search, setSearch] = useState("")
  const [appliedSearch, setAppliedSearch] = useState("")
  const [deleteTarget, setDeleteTarget] = useState<User | null>(null)
  const [editTarget, setEditTarget] = useState<User | null>(null)
  const [pwdTarget, setPwdTarget] = useState<User | null>(null)
  const { t } = useLanguage()

  const loadUsers = useCallback(async () => {
    setTableLoading(true)
    try {
      const result = await fetchUsersPage(appliedSearch || undefined, page, size)
      setUsers(result.data)
      setTotalPages(result.totalPages)
      setTotal(result.total)
    } catch {
      toast.error(t("users.fetchError"))
    } finally {
      setTableLoading(false)
    }
  }, [t, appliedSearch, page, size])

  useEffect(() => {
    void (async () => {
      await loadUsers()
    })()
  }, [loadUsers])

  const handleApplySearch = () => {
    setPage(1)
    setAppliedSearch(search)
  }

  return (
    <ContentPage title={t("users.title")}>
      <TableForm
        options={
          <div className="flex items-end justify-between gap-4">
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
                <Search className="size-4" />{t("users.searchLabel")}
              </span>
              <div className="flex items-center gap-2">
                <Input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  onKeyDown={(e) => { if (e.key === "Enter") handleApplySearch() }}
                  placeholder={t("users.searchPlaceholder")}
                  className="w-56"
                />
                <Button variant="outline" onClick={handleApplySearch}>
                  <Search className="size-4" />
                  {t("common.search")}
                </Button>
              </div>
            </div>
            {admin && <CreateUserDialog onCreated={loadUsers} />}
          </div>
        }
        table={
          <>
            <DataTable
              columns={getColumns(t)}
              data={users}
              loading={tableLoading}
              meta={{ onEdit: setEditTarget, onChangePassword: setPwdTarget, isAdmin: admin }}
            />
            <Pagination
              page={page}
              totalPages={totalPages}
              total={total}
              onPageChange={setPage}
              size={size}
              onSizeChange={(next) => { setPage(1); rememberSize(next) }}
              loading={tableLoading}
            />
          </>
        }
      />

      <EditUserDialog
        target={editTarget}
        onClose={() => setEditTarget(null)}
        onUpdated={loadUsers}
        onRequestDelete={setDeleteTarget}
      />

      <ChangePasswordDialog
        target={pwdTarget}
        onClose={() => setPwdTarget(null)}
      />

      <DeleteUserDialog
        target={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={() => {
          setEditTarget(null)
          loadUsers()
        }}
      />
    </ContentPage>
  )
}

interface PasswordToggleInputProps {
  id: string
  value: string
  visible: boolean
  required?: boolean
  ariaLabel?: string
  onChange: (value: string) => void
  onToggle: () => void
}

function PasswordToggleInput({
  id,
  value,
  visible,
  required,
  ariaLabel,
  onChange,
  onToggle,
}: PasswordToggleInputProps) {
  return (
    <div className="relative">
      <Input
        id={id}
        type={visible ? "text" : "password"}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        required={required}
        className="pr-9"
      />
      <button
        type="button"
        aria-label={ariaLabel}
        aria-pressed={ariaLabel ? visible : undefined}
        onClick={onToggle}
        className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground cursor-pointer"
        tabIndex={-1}
      >
        {visible ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
      </button>
    </div>
  )
}

function CreateUserDialog({ onCreated }: { onCreated: () => void }) {
  const { t } = useLanguage()
  const [open, setOpen] = useState(false)
  const [username, setUsername] = useState("")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const [showConfirm, setShowConfirm] = useState(false)
  const [loading, setLoading] = useState(false)

  const resetForm = () => {
    setUsername("")
    setEmail("")
    setPassword("")
    setConfirmPassword("")
    setShowPassword(false)
    setShowConfirm(false)
  }

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault()
    if (password !== confirmPassword) {
      toast.error(t("users.pwdMismatch"))
      return
    }
    setLoading(true)
    try {
      await createUser({ username, email, password })
      toast.success(t("users.createSuccess"))
      setOpen(false)
      resetForm()
      onCreated()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.createError"))
    } finally {
      setLoading(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(nextOpen) => { setOpen(nextOpen); if (!nextOpen) resetForm() }}>
      <DialogTrigger render={<Button />}>
        <Plus className="size-4" />
        {t("users.createBtn")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("users.createTitle")}</DialogTitle>
          <DialogDescription>{t("users.createDesc")}</DialogDescription>
        </DialogHeader>
        <form onSubmit={handleCreate} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="new-username">{t("users.col.username")}</Label>
            <Input
              id="new-username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="new-email">{t("users.email")}</Label>
            <Input
              id="new-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
              placeholder="user@example.com"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="new-password">{t("users.password")}</Label>
            <PasswordToggleInput
              id="new-password"
              value={password}
              visible={showPassword}
              required
              onChange={setPassword}
              onToggle={() => setShowPassword((v) => !v)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="confirm-password">{t("users.confirmPassword")}</Label>
            <PasswordToggleInput
              id="confirm-password"
              value={confirmPassword}
              visible={showConfirm}
              required
              onChange={setConfirmPassword}
              onToggle={() => setShowConfirm((v) => !v)}
            />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={loading}>
              {loading ? t("users.creating") : t("users.create")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}

interface EditUserDialogProps {
  target: User | null
  onClose: () => void
  onUpdated: () => void
  onRequestDelete: (user: User) => void
}

function EditUserDialog({ target, onClose, onUpdated, onRequestDelete }: EditUserDialogProps) {
  const { t } = useLanguage()
  const [role, setRole] = useState<string>("USER")
  const [email, setEmail] = useState<string>("")
  const [enabled, setEnabled] = useState<boolean>(true)
  const [saving, setSaving] = useState(false)
  const [prevTarget, setPrevTarget] = useState<User | null>(null)

  if (target !== prevTarget) {
    setPrevTarget(target)
    if (target) {
      setRole(target.role)
      setEmail(target.email || "")
      setEnabled(target.enabled ?? true)
    }
  }

  async function confirmEdit() {
    if (!target) return
    setSaving(true)
    try {
      await updateUser(target.id, { role, email: email || null, enabled })
      toast.success(t("users.updateSuccess"))
      onClose()
      onUpdated()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.updateError"))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={!!target} onOpenChange={(nextOpen) => { if (!nextOpen) onClose() }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("users.editTitle")}</DialogTitle>
          <DialogDescription>{t("users.editDesc")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label>{t("users.col.username")}</Label>
            <p className="text-sm font-mono">{target?.username}</p>
          </div>
          <div className="space-y-2">
            <Label htmlFor="edit-email">{t("users.col.email")}</Label>
            <Input
              id="edit-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="user@example.com"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="edit-role">{t("users.col.role")}</Label>
            <Select value={role} onValueChange={(value) => setRole(value ?? "")}>
              <SelectTrigger id="edit-role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="USER">{t("users.role.user")}</SelectItem>
                <SelectItem value="ADMIN">{t("users.role.admin")}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="edit-enabled">{t("users.col.status")}</Label>
            <div className="flex items-center gap-2">
              <Switch id="edit-enabled" checked={enabled} onCheckedChange={setEnabled} />
              <span className="text-sm text-muted-foreground">
                {enabled ? t("users.status.enabled") : t("users.status.disabled")}
              </span>
            </div>
          </div>
          <div className="flex justify-end gap-2">
            {/* Guard on `target` itself: on close it becomes null, and a bare
                `target?.role !== "ADMIN"` is then true, flashing the delete
                button for the duration of the dialog's exit animation. */}
            {target && target.role !== "ADMIN" && (
              <Button
                variant="destructive"
                className="mr-auto"
                onClick={() => onRequestDelete(target)}
                disabled={saving}
              >
                <Trash2 className="size-4" />
                {t("users.col.delete")}
              </Button>
            )}
            <Button variant="outline" onClick={onClose}>{t("common.cancel")}</Button>
            <Button onClick={confirmEdit} disabled={saving}>
              {saving ? t("common.saving") : t("common.save")}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function ChangePasswordDialog({
  target,
  onClose,
}: {
  target: User | null
  onClose: () => void
}) {
  const { t } = useLanguage()
  const [pwdNew, setPwdNew] = useState("")
  const [pwdConfirm, setPwdConfirm] = useState("")
  const [pwdShow, setPwdShow] = useState(false)
  const [pwdConfirmShow, setPwdConfirmShow] = useState(false)
  const [saving, setSaving] = useState(false)
  const [prevTarget, setPrevTarget] = useState<User | null>(null)

  if (target !== prevTarget) {
    setPrevTarget(target)
    if (target) {
      setPwdNew("")
      setPwdConfirm("")
      setPwdShow(false)
      setPwdConfirmShow(false)
    }
  }

  async function confirmChangePassword() {
    if (pwdNew !== pwdConfirm) {
      toast.error(t("users.pwdMismatch"))
      return
    }
    if (!target) return
    setSaving(true)
    try {
      await updateUser(target.id, { role: target.role, email: target.email || null, password: pwdNew })
      toast.success(t("users.pwdChanged"))
      onClose()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.changePwdError"))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={!!target} onOpenChange={(nextOpen) => { if (!nextOpen) onClose() }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("users.changePwdTitle")}</DialogTitle>
          <DialogDescription>{t("users.changePwdDesc")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label>{t("users.col.username")}</Label>
            <p className="text-sm font-mono">{target?.username}</p>
          </div>
          <div className="space-y-2">
            <Label htmlFor="pwd-new">{t("users.newPassword")}</Label>
            <PasswordToggleInput
              id="pwd-new"
              value={pwdNew}
              visible={pwdShow}
              ariaLabel={t("users.newPassword")}
              onChange={setPwdNew}
              onToggle={() => setPwdShow((v) => !v)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="pwd-confirm">{t("users.confirmPassword")}</Label>
            <PasswordToggleInput
              id="pwd-confirm"
              value={pwdConfirm}
              visible={pwdConfirmShow}
              ariaLabel={t("users.confirmPassword")}
              onChange={setPwdConfirm}
              onToggle={() => setPwdConfirmShow((v) => !v)}
            />
          </div>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={onClose}>{t("common.cancel")}</Button>
            <Button onClick={confirmChangePassword} disabled={saving || !pwdNew}>
              {saving ? t("users.changingPwd") : t("users.confirmChangePwd")}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function DeleteUserDialog({
  target,
  onClose,
  onDeleted,
}: {
  target: User | null
  onClose: () => void
  onDeleted: () => void
}) {
  const { t } = useLanguage()

  async function confirmDelete() {
    if (!target) return
    try {
      await deleteUser(target.id)
      toast.success(t("users.deleteSuccess"))
      onDeleted()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.deleteError"))
    } finally {
      onClose()
    }
  }

  return (
    <AlertDialog open={!!target} onOpenChange={(nextOpen) => { if (!nextOpen) onClose() }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("users.deleteTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("users.deleteDescPrefix")}<strong>{target?.username}</strong>{t("users.deleteDescSuffix")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={confirmDelete}>{t("users.confirmDelete")}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
