"use client"

import { useEffect, useRef, useState } from "react"
import { Upload, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { LocalTime } from "@/components/ui/local-time"
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group"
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
import { toast } from "sonner"
import { Domain, DomainCertMode, DomainRequest, createDomain, deleteDomain, updateDomain } from "@/lib/api/domains"
import { fetchEnvironments } from "@/lib/api/environments"
import { Environment } from "@/lib/api/types"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { isValidHost } from "@/lib/host-validation"
import { useLanguage } from "@/contexts/language-context"

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: Domain | null
  onSaved: () => void
  onDeleted?: () => void
}

interface DomainFormState {
  host: string
  description: string
  https: boolean
  certMode: DomainCertMode
  certPem: string
  keyPem: string
  replaceCert: boolean
  environment: string
}

function getInitialDomainFormState(target: Domain | null): DomainFormState {
  if (!target) {
    return {
      host: "",
      description: "",
      https: true,
      certMode: "AUTO",
      certPem: "",
      keyPem: "",
      replaceCert: false,
      environment: "",
    }
  }
  return {
    host: target.host,
    description: target.description ?? "",
    https: target.https,
    certMode: target.certMode ?? "AUTO",
    certPem: "",
    keyPem: "",
    replaceCert: false,
    environment: target.environment ?? "",
  }
}

function validateDomainForm(
  form: DomainFormState,
  t: (key: string) => string
): { error?: string; trimmedHost: string } {
  const trimmedHost = form.host.trim()
  const bareHost = trimmedHost.startsWith("*.") ? trimmedHost.slice(2) : trimmedHost
  if (!isValidHost(bareHost)) {
    return { error: t("domains.field.hostInvalid"), trimmedHost }
  }
  if (!form.environment) {
    return { error: t("domains.field.environmentRequired"), trimmedHost }
  }
  return { trimmedHost }
}

function buildDomainRequest(
  form: DomainFormState,
  trimmedHost: string,
  includeUploadedCert: boolean
): DomainRequest {
  const request: DomainRequest = {
    host: trimmedHost,
    description: form.description.trim() || undefined,
    https: form.https,
    environment: form.environment,
  }
  if (form.https) {
    request.certMode = form.certMode
    if (form.certMode === "UPLOADED" && includeUploadedCert) {
      request.certPem = form.certPem
      request.keyPem = form.keyPem
    }
  }
  return request
}

export function DomainFormDialog({ open, onOpenChange, target, onSaved, onDeleted }: Props) {
  const { t } = useLanguage()
  const isEdit = !!target

  const [form, setForm] = useState<DomainFormState>(() => getInitialDomainFormState(null))
  const [environments, setEnvironments] = useState<Environment[]>([])
  const [submitting, setSubmitting] = useState(false)
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)

  useEffect(() => {
    if (!open) return
    fetchEnvironments()
      .then((res) => setEnvironments(res.data ?? []))
      .catch(() => setEnvironments([]))
  }, [open])

  const [formDialogState, setFormDialogState] = useState({ open, target })
  if (open !== formDialogState.open || target !== formDialogState.target) {
    setFormDialogState({ open, target })
    if (open) {
      setForm(getInitialDomainFormState(target))
    }
  }

  const updateField = <K extends keyof DomainFormState>(key: K, value: DomainFormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }))
  }

  const hasExistingCert = isEdit && !!target?.hasUploadedCert
  const showUploadFields = form.https && form.certMode === "UPLOADED" && (!hasExistingCert || form.replaceCert)

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    const { error, trimmedHost } = validateDomainForm(form, t)
    if (error) {
      toast.error(error)
      return
    }
    setSubmitting(true)
    try {
      const request = buildDomainRequest(form, trimmedHost, showUploadFields)
      if (target) {
        await updateDomain(target.id, request)
        toast.success(t("domains.updateSuccess"))
      } else {
        await createDomain(request)
        toast.success(t("domains.createSuccess"))
      }
      onSaved()
      onOpenChange(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("common.error"))
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete() {
    if (!target) return
    setSubmitting(true)
    try {
      await deleteDomain(target.id)
      toast.success(t("domains.deleteSuccess"))
      onDeleted?.()
      onOpenChange(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("common.error"))
    } finally {
      setSubmitting(false)
      setDeleteConfirmOpen(false)
    }
  }

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-xl max-h-[90vh] flex flex-col p-0 gap-0">
          <DialogHeader className="px-6 pt-6 pb-4">
            <DialogTitle>{isEdit ? t("domains.editTitle") : t("domains.createTitle")}</DialogTitle>
            <DialogDescription>{isEdit ? t("domains.editDesc") : t("domains.createDesc")}</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSubmit} className="flex flex-col min-h-0 flex-1">
            <div className="space-y-4 overflow-y-auto px-6 pb-4">
              <DomainBasicFields
                host={form.host}
                description={form.description}
                environment={form.environment}
                environments={environments}
                onHostChange={(v) => updateField("host", v)}
                onDescriptionChange={(v) => updateField("description", v)}
                onEnvironmentChange={(v) => updateField("environment", v)}
              />
              <DomainCertSection
                target={target}
                https={form.https}
                certMode={form.certMode}
                certPem={form.certPem}
                keyPem={form.keyPem}
                replaceCert={form.replaceCert}
                onHttpsChange={(v) => updateField("https", v)}
                onCertModeChange={(v) => updateField("certMode", v)}
                onCertPemChange={(v) => updateField("certPem", v)}
                onKeyPemChange={(v) => updateField("keyPem", v)}
                onReplaceCertChange={(v) => updateField("replaceCert", v)}
              />
            </div>

            <DialogFooter className="border-t px-6 py-4">
              {isEdit && (
                <Button
                  type="button"
                  variant="destructive"
                  onClick={() => setDeleteConfirmOpen(true)}
                  disabled={submitting}
                  className="mr-auto"
                >
                  <Trash2 className="size-4" />
                  {t("common.delete")}
                </Button>
              )}
              <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={submitting}>
                {submitting ? t("common.saving") : t("common.save")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <DomainDeleteDialog
        open={deleteConfirmOpen}
        onOpenChange={setDeleteConfirmOpen}
        host={target?.host}
        onConfirm={handleDelete}
      />
    </>
  )
}

interface DomainBasicFieldsProps {
  host: string
  description: string
  environment: string
  environments: Environment[]
  onHostChange: (value: string) => void
  onDescriptionChange: (value: string) => void
  onEnvironmentChange: (value: string) => void
}

function DomainBasicFields({
  host,
  description,
  environment,
  environments,
  onHostChange,
  onDescriptionChange,
  onEnvironmentChange,
}: DomainBasicFieldsProps) {
  const { t } = useLanguage()

  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="domain-host">{t("domains.field.host")}</Label>
        <Input
          id="domain-host"
          value={host}
          onChange={(e) => onHostChange(e.target.value)}
          placeholder={t("domains.field.hostPlaceholder")}
          autoComplete="off"
          required
        />
      </div>

      <div className="space-y-2">
        <Label htmlFor="domain-description">{t("common.description")}</Label>
        <Input
          id="domain-description"
          value={description}
          onChange={(e) => onDescriptionChange(e.target.value)}
          placeholder={t("domains.field.descriptionPlaceholder")}
          autoComplete="off"
        />
      </div>

      <div className="space-y-2">
        <Label>{t("domains.field.environment")}</Label>
        <Select value={environment} onValueChange={(value) => onEnvironmentChange(value ?? "")}>
          <SelectTrigger className="w-full cursor-pointer">
            <SelectValue placeholder={t("domains.field.environmentPlaceholder")} />
          </SelectTrigger>
          <SelectContent>
            {environments.map((env) => (
              <SelectItem key={env.id} value={env.name} className="cursor-pointer">
                {env.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-xs text-muted-foreground">{t("domains.field.environmentHint")}</p>
      </div>
    </>
  )
}

interface DomainCertSectionProps {
  target: Domain | null
  https: boolean
  certMode: DomainCertMode
  certPem: string
  keyPem: string
  replaceCert: boolean
  onHttpsChange: (value: boolean) => void
  onCertModeChange: (value: DomainCertMode) => void
  onCertPemChange: (value: string) => void
  onKeyPemChange: (value: string) => void
  onReplaceCertChange: (value: boolean) => void
}

function DomainCertSection({
  target,
  https,
  certMode,
  certPem,
  keyPem,
  replaceCert,
  onHttpsChange,
  onCertModeChange,
  onCertPemChange,
  onKeyPemChange,
  onReplaceCertChange,
}: DomainCertSectionProps) {
  const { t } = useLanguage()
  const hasExistingCert = Boolean(target?.hasUploadedCert)
  const isUploadedMode = https && certMode === "UPLOADED"
  const showKeepCertNotice = isUploadedMode && hasExistingCert && !replaceCert
  const showUploadFields = isUploadedMode && (!hasExistingCert || replaceCert)

  return (
    <>
      <div className="flex items-center justify-between rounded-md border p-3">
        <Label htmlFor="domain-https" className="cursor-pointer">
          {t("domains.field.https")}
        </Label>
        <Switch id="domain-https" checked={https} onCheckedChange={onHttpsChange} />
      </div>

      {https && (
        <div className="space-y-2">
          <Label>{t("domains.field.certMode")}</Label>
          <RadioGroup value={certMode} onValueChange={(v) => onCertModeChange(v as DomainCertMode)}>
            <div className="flex items-start gap-2">
              <RadioGroupItem value="AUTO" id="mode-auto" className="mt-1" />
              <Label htmlFor="mode-auto" className="cursor-pointer font-normal leading-relaxed">
                {t("domains.field.certMode.auto")}
              </Label>
            </div>
            <div className="flex items-start gap-2">
              <RadioGroupItem value="UPLOADED" id="mode-uploaded" className="mt-1" />
              <Label htmlFor="mode-uploaded" className="cursor-pointer font-normal leading-relaxed">
                {t("domains.field.certMode.uploaded")}
              </Label>
            </div>
          </RadioGroup>
        </div>
      )}

      {showKeepCertNotice && target && (
        <div className="rounded-md border bg-muted/30 p-3 text-sm space-y-1">
          <div className="font-medium">{t("domains.cert.uploaded")}</div>
          {target.certSubject && (
            <div className="text-muted-foreground font-mono text-xs break-all">{target.certSubject}</div>
          )}
          {target.certNotAfter && (
            <div className="text-muted-foreground">
              {t("domains.cert.validUntil")}: <LocalTime value={target.certNotAfter} />
            </div>
          )}
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="mt-2"
            onClick={() => onReplaceCertChange(true)}
          >
            {t("domains.cert.replace")}
          </Button>
        </div>
      )}

      {showUploadFields && (
        <>
          <PemField
            id="domain-cert"
            label={t("domains.field.certPem")}
            placeholder={t("domains.field.certPemPlaceholder")}
            uploadLabel={t("domains.field.uploadFile")}
            value={certPem}
            onChange={onCertPemChange}
          />
          <PemField
            id="domain-key"
            label={t("domains.field.keyPem")}
            placeholder={t("domains.field.keyPemPlaceholder")}
            uploadLabel={t("domains.field.uploadFile")}
            value={keyPem}
            onChange={onKeyPemChange}
          />
          {hasExistingCert && (
            <Button type="button" variant="ghost" size="sm" onClick={() => onReplaceCertChange(false)}>
              {t("domains.cert.keepExisting")}
            </Button>
          )}
        </>
      )}
    </>
  )
}

function DomainDeleteDialog({
  open,
  onOpenChange,
  host,
  onConfirm,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  host?: string
  onConfirm: () => void
}) {
  const { t } = useLanguage()

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("domains.deleteTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("domains.deleteDescPrefix")}<strong>{host}</strong>{t("domains.deleteDescSuffix")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={onConfirm}>
            {t("domains.confirmDelete")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

interface PemFieldProps {
  id: string
  label: string
  placeholder: string
  uploadLabel: string
  value: string
  onChange: (value: string) => void
}

function PemField({ id, label, placeholder, uploadLabel, value, onChange }: PemFieldProps) {
  const inputRef = useRef<HTMLInputElement>(null)

  async function handleFileChange(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (!file) return
    const text = await file.text()
    onChange(text)
    e.target.value = ""
  }

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <Label htmlFor={id}>{label}</Label>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => inputRef.current?.click()}
        >
          <Upload className="size-4" />
          {uploadLabel}
        </Button>
        <input
          ref={inputRef}
          type="file"
          accept=".pem,.crt,.cer,.key,text/plain"
          className="hidden"
          onChange={handleFileChange}
        />
      </div>
      <Textarea
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        rows={3}
        className="font-mono text-xs resize-none [field-sizing:fixed] h-20 overflow-y-auto"
        required
      />
    </div>
  )
}
