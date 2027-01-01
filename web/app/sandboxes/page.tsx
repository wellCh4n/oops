"use client"

import { Suspense, useCallback, useEffect, useMemo, useState } from "react"
import Link from "next/link"
import { useRouter, useSearchParams } from "next/navigation"
import { Box, Check, Plus, RefreshCw, SquareTerminal, Trash2, Server, Search, Cpu, MemoryStick, Info } from "lucide-react"
import { toast } from "sonner"
import { ColumnDef } from "@tanstack/react-table"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"
import { Copyable } from "@/components/ui/copyable"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import { usePolling } from "@/hooks/use-polling"
import { DataTable } from "@/components/ui/data-table"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn, shortImageName } from "@/lib/utils"
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog"
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { ChevronDown } from "lucide-react"
import { useLanguage } from "@/contexts/language-context"

import { fetchEnvironments } from "@/lib/api/environments"
import { Environment } from "@/lib/api/types"
import {
  createSandbox, deleteSandbox, listSandboxes, listSandboxImages,
  SandboxInstance, SandboxInstanceStatus,
} from "@/lib/api/sandbox"

const CUSTOM_IMAGE = "__custom__"
const ENV_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/

function parseSandboxEnvText(
  envText: string,
  t: (key: string) => string
): { env?: Record<string, string>; error?: string } {
  const entries: Array<[string, string]> = []
  for (const raw of envText.split("\n")) {
    const line = raw.trim()
    if (!line || line.startsWith("#")) continue
    const eq = line.indexOf("=")
    if (eq === -1) {
      return { error: t("sandbox.envInvalidLine").replace("{line}", line) }
    }
    const name = line.slice(0, eq).trim()
    const value = line.slice(eq + 1)
    if (!ENV_NAME_PATTERN.test(name)) {
      return { error: t("sandbox.envInvalidName").replace("{name}", name) }
    }
    entries.push([name, value])
  }
  return { env: entries.length > 0 ? Object.fromEntries(entries) : undefined }
}

function getSandboxColumns(
  t: (key: string) => string,
  onRequestDelete: (sandbox: SandboxInstance) => void
): ColumnDef<SandboxInstance>[] {
  return [
    {
      accessorKey: "name",
      header: t("sandbox.col.name"),
      cell: ({ row }) => {
        const hasName = row.original.name && row.original.name !== row.original.id
        return (
          <div className="flex flex-col gap-0.5 items-start">
            {hasName && <span className="font-mono text-sm">{row.original.name}</span>}
            <Copyable
              value={row.original.id}
              maxLength={Infinity}
              className={hasName ? "text-muted-foreground" : undefined}
            />
          </div>
        )
      },
    },
    {
      accessorKey: "environment",
      header: t("sandbox.col.environment"),
      size: 90,
    },
    {
      accessorKey: "image",
      header: t("sandbox.col.image"),
      size: 120,
      cell: ({ row }) => {
        const fullImage = row.original.image
        return (
          <Tooltip>
            <TooltipTrigger render={<span className="font-mono text-xs truncate inline-block max-w-full" />}>
              {shortImageName(fullImage)}
            </TooltipTrigger>
            <TooltipContent className="max-w-160 break-all font-mono text-xs">
              {fullImage}
            </TooltipContent>
          </Tooltip>
        )
      },
    },
    {
      accessorKey: "status",
      header: t("sandbox.col.status"),
      size: 90,
      cell: ({ row }) => <StatusBadge status={row.original.status} />,
    },
    {
      accessorKey: "createdByName",
      header: t("sandbox.col.createdBy"),
      size: 100,
      cell: ({ row }) => row.original.createdByName || row.original.createdBy || <span className="text-muted-foreground">-</span>,
    },
    {
      accessorKey: "createdAt",
      header: t("sandbox.col.createdAt"),
      size: 150,
      cell: ({ row }) => {
        if (!row.original.createdAt) return "-"
        return new Date(row.original.createdAt).toLocaleString(undefined, {
          year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
        })
      },
    },
    {
      id: "actions",
      size: 180,
      cell: ({ row }) => (
        <div className="flex items-center justify-end gap-1.5">
          <Button render={<Link href={`/sandboxes/${row.original.id}`} />} variant="outline" size="sm" className="h-8 px-2 gap-1">
            <SquareTerminal className="size-4" />
            {t("sandbox.terminal")}
          </Button>
          <Button
            variant="destructive"
            size="sm"
            className="h-8 px-2 gap-1"
            onClick={() => onRequestDelete(row.original)}
          >
            <Trash2 className="size-4" />
            {t("sandbox.delete")}
          </Button>
        </div>
      ),
    },
  ]
}

export default function SandboxesPage() {
  return (
    <Suspense>
      <SandboxesContent />
    </Suspense>
  )
}

function SandboxesContent() {
  const { t } = useLanguage()
  const router = useRouter()
  const searchParams = useSearchParams()

  const [environments, setEnvironments] = useState<Environment[]>([])
  const [sandboxes, setSandboxes] = useState<SandboxInstance[]>([])
  const [images, setImages] = useState<string[]>([])
  const [loading, setLoading] = useState(false)
  const [initialLoad, setInitialLoad] = useState(true)
  const envFilter = searchParams.get("environment") ?? ""
  const [nameFilter, setNameFilter] = useState<string>("")
  const [nameFilterInput, setNameFilterInput] = useState<string>("")
  const [deleteTarget, setDeleteTarget] = useState<SandboxInstance | null>(null)

  const updateParams = useCallback((updates: Record<string, string>) => {
    const params = new URLSearchParams(searchParams.toString())
    Object.entries(updates).forEach(([key, value]) => {
      if (value) params.set(key, value)
      else params.delete(key)
    })
    router.replace(`/sandboxes?${params.toString()}`)
  }, [router, searchParams])

  useEffect(() => {
    listSandboxImages()
      .then((res) => setImages(res.data ?? []))
      .catch(() => setImages([]))
  }, [])

  useEffect(() => {
    fetchEnvironments()
      .then((res) => {
        const envs = res.data ?? []
        setEnvironments(envs)
        if (envs.length > 0 && !searchParams.get("environment")) {
          updateParams({ environment: envs[0].name })
        }
      })
      .catch(() => setEnvironments([]))
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const fetchSandboxes = useCallback(async (): Promise<boolean> => {
    if (!envFilter) return true
    setLoading(true)
    try {
      const res = await listSandboxes(envFilter)
      setSandboxes(res.data ?? [])
      return true
    } catch {
      toast.error(t("sandbox.fetchError"))
      return false
    } finally {
      setLoading(false)
      setInitialLoad(false)
    }
  }, [envFilter, t])

  useEffect(() => {
    void (async () => {
      await fetchSandboxes()
    })()
  }, [fetchSandboxes])

  const hasPendingSandboxes = sandboxes.some(
    (sandbox) => sandbox.status === "PENDING" || sandbox.status === "TERMINATING"
  )

  usePolling(fetchSandboxes, {
    intervalMs: 5000,
    enabled: hasPendingSandboxes && Boolean(envFilter),
    immediate: false,
    resetKey: envFilter,
  })

  const filteredSandboxes = useMemo(() => {
    const keyword = nameFilter.trim().toLowerCase()
    if (!keyword) return sandboxes
    return sandboxes.filter((sandbox) => sandbox.name.toLowerCase().includes(keyword))
  }, [sandboxes, nameFilter])

  const columns = useMemo(() => getSandboxColumns(t, setDeleteTarget), [t])

  return (
    <ContentPage title={t("sandbox.title")}>
      <TableForm
        options={
          <SandboxesFilterBar
            environments={environments}
            images={images}
            envFilter={envFilter}
            nameFilterInput={nameFilterInput}
            loading={loading}
            onEnvChange={(value) => updateParams({ environment: value })}
            onNameInputChange={setNameFilterInput}
            onSearch={() => setNameFilter(nameFilterInput)}
            onRefresh={fetchSandboxes}
            onCreated={fetchSandboxes}
          />
        }
        table={
          filteredSandboxes.length === 0 && !initialLoad ? (
            <div className="py-16 text-center text-muted-foreground text-sm border rounded-md border-dashed flex flex-col items-center gap-2">
              <Box className="size-6" />
              {t("sandbox.empty")}
            </div>
          ) : (
            <div className="overflow-x-auto">
              <DataTable columns={columns} data={filteredSandboxes} loading={initialLoad} />
            </div>
          )
        }
      />

      <DeleteSandboxDialog
        target={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={fetchSandboxes}
      />
    </ContentPage>
  )
}

interface SandboxesFilterBarProps {
  environments: Environment[]
  images: string[]
  envFilter: string
  nameFilterInput: string
  loading: boolean
  onEnvChange: (value: string) => void
  onNameInputChange: (value: string) => void
  onSearch: () => void
  onRefresh: () => void
  onCreated: () => void
}

function SandboxesFilterBar({
  environments,
  images,
  envFilter,
  nameFilterInput,
  loading,
  onEnvChange,
  onNameInputChange,
  onSearch,
  onRefresh,
  onCreated,
}: SandboxesFilterBarProps) {
  const { t } = useLanguage()

  return (
    <div className="flex items-end justify-between flex-wrap gap-4">
      <div className="flex items-center gap-4 flex-wrap">
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
            <Server className="size-4" />{t("sandbox.envFilter")}
          </span>
          <SelectWithSearch
            value={envFilter}
            onValueChange={onEnvChange}
            options={environments.map((env) => ({ value: env.name, label: env.name }))}
            placeholder={t("sandbox.envPlaceholder")}
            className="w-[200px]"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
            <Search className="size-4" />{t("sandbox.nameFilter")}
          </span>
          <Input
            value={nameFilterInput}
            onChange={(event) => onNameInputChange(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                onSearch()
              }
            }}
            placeholder={t("sandbox.nameSearchPlaceholder")}
            className="w-[200px]"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">&nbsp;</span>
          <Button variant="outline" onClick={onSearch} className="h-9">
            <Search className="size-4" />
            {t("sandbox.searchBtn")}
          </Button>
        </div>
      </div>
      <div className="flex items-center gap-2">
        <Button variant="outline" onClick={onRefresh} disabled={loading}>
          <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
          {t("sandbox.refresh")}
        </Button>
        <CreateSandboxDialog environments={environments} images={images} onCreated={onCreated} />
      </div>
    </div>
  )
}

interface ImageOptionCardProps {
  label: string
  selected: boolean
  mono?: boolean
  onSelect: () => void
}

function ImageOptionCard({ label, selected, mono, onSelect }: ImageOptionCardProps) {
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault()
          onSelect()
        }
      }}
      className={cn(
        "rounded-lg border p-3 flex items-center justify-between cursor-pointer transition-colors select-none gap-3 min-w-[10rem]",
        selected
          ? "border-primary bg-primary/5 text-primary"
          : "border-border hover:bg-accent/50"
      )}
    >
      <span className={cn("text-sm font-medium", mono && "font-mono")}>{label}</span>
      {selected ? (
        <div className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground">
          <Check className="size-3" />
        </div>
      ) : (
        <div className="size-5 shrink-0 rounded-full border border-muted-foreground/30" />
      )}
    </div>
  )
}

interface ResourceFieldProps {
  id: string
  label: string
  icon: "cpu" | "memory"
  unit: string
  inputPadding: string
  value: string
  onChange: (value: string) => void
}

function ResourceField({ id, label, icon, unit, inputPadding, value, onChange }: ResourceFieldProps) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id} className="flex items-center gap-1">
        {icon === "cpu" ? <Cpu className="size-3.5" /> : <MemoryStick className="size-3.5" />}
        {label}
      </Label>
      <div className="relative w-24">
        <Input
          id={id}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          autoComplete="off"
          className={inputPadding}
        />
        <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">
          {unit}
        </span>
      </div>
    </div>
  )
}

interface CreateSandboxDialogProps {
  environments: Environment[]
  images: string[]
  onCreated: () => void
}

function CreateSandboxDialog({ environments, images, onCreated }: CreateSandboxDialogProps) {
  const { t } = useLanguage()
  const [open, setOpen] = useState(false)
  const [creating, setCreating] = useState(false)
  const [createEnv, setCreateEnv] = useState("")
  const [createName, setCreateName] = useState("")
  const [selectedImage, setSelectedImage] = useState("")
  const [customImage, setCustomImage] = useState("")
  const [cpuRequest, setCpuRequest] = useState("")
  const [cpuLimit, setCpuLimit] = useState("")
  const [memoryRequest, setMemoryRequest] = useState("")
  const [memoryLimit, setMemoryLimit] = useState("")
  const [envText, setEnvText] = useState("")
  const [useDefaultKeepalive, setUseDefaultKeepalive] = useState(true)

  const resetForm = () => {
    setCreateEnv("")
    setCreateName("")
    setSelectedImage("")
    setCustomImage("")
    setCpuRequest("")
    setCpuLimit("")
    setMemoryRequest("")
    setMemoryLimit("")
    setEnvText("")
    setUseDefaultKeepalive(true)
  }

  const openDialog = () => {
    if (!createEnv && environments.length > 0) {
      setCreateEnv(environments[0].name)
    }
    if (!selectedImage && images.length > 0) {
      setSelectedImage(images[0])
    }
    setOpen(true)
  }

  const handleCreate = async () => {
    const image = selectedImage === CUSTOM_IMAGE ? customImage.trim() : selectedImage
    if (!createEnv || !image) {
      toast.error(t("sandbox.createError"))
      return
    }
    const parsedEnv = parseSandboxEnvText(envText, t)
    if (parsedEnv.error) {
      toast.error(parsedEnv.error)
      return
    }
    setCreating(true)
    try {
      const cpu = (cpuRequest || cpuLimit) ? { request: cpuRequest || undefined, limit: cpuLimit || undefined } : undefined
      const memory = (memoryRequest || memoryLimit) ? { request: memoryRequest || undefined, limit: memoryLimit || undefined } : undefined
      const trimmedName = createName.trim()
      await createSandbox({
        environment: createEnv,
        name: trimmedName || undefined,
        image,
        cpu,
        memory,
        env: parsedEnv.env,
        useDefaultKeepalive,
      })
      toast.success(t("sandbox.createSuccess"))
      setOpen(false)
      resetForm()
      onCreated()
    } catch {
      toast.error(t("sandbox.createError"))
    } finally {
      setCreating(false)
    }
  }

  return (
    <>
      <Button onClick={openDialog}>
        <Plus className="size-4" />
        {t("sandbox.create")}
      </Button>

      <Dialog open={open} onOpenChange={(nextOpen) => { setOpen(nextOpen); if (!nextOpen) resetForm() }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("sandbox.create")}</DialogTitle>
            <DialogDescription />
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-1.5">
              <Label htmlFor="sandbox-create-env">{t("sandbox.col.environment")}</Label>
              <SelectWithSearch
                value={createEnv}
                onValueChange={setCreateEnv}
                options={environments.map((env) => ({ value: env.name, label: env.name }))}
                placeholder={t("sandbox.envPlaceholder")}
                className="w-full"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="sandbox-create-name">
                {t("sandbox.col.name")}{" "}
                <span className="text-muted-foreground text-xs">({t("sandbox.nameOptional")})</span>
              </Label>
              <Input
                id="sandbox-create-name"
                value={createName}
                onChange={(event) => setCreateName(event.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label>{t("sandbox.col.image")}</Label>
              <div className="grid grid-cols-2 gap-2">
                {images.map((img) => (
                  <ImageOptionCard
                    key={img}
                    label={img}
                    selected={selectedImage === img}
                    mono
                    onSelect={() => setSelectedImage(img)}
                  />
                ))}
                <ImageOptionCard
                  label={t("sandbox.runtimeCustom")}
                  selected={selectedImage === CUSTOM_IMAGE}
                  onSelect={() => setSelectedImage(CUSTOM_IMAGE)}
                />
              </div>
              {selectedImage === CUSTOM_IMAGE && (
                <Input
                  value={customImage}
                  onChange={(event) => setCustomImage(event.target.value)}
                  placeholder={t("sandbox.customImagePlaceholder")}
                  className="mt-2 font-mono text-sm"
                />
              )}
            </div>
            <SandboxAdvancedConfig
              cpuRequest={cpuRequest}
              cpuLimit={cpuLimit}
              memoryRequest={memoryRequest}
              memoryLimit={memoryLimit}
              envText={envText}
              useDefaultKeepalive={useDefaultKeepalive}
              onCpuRequestChange={setCpuRequest}
              onCpuLimitChange={setCpuLimit}
              onMemoryRequestChange={setMemoryRequest}
              onMemoryLimitChange={setMemoryLimit}
              onEnvTextChange={setEnvText}
              onKeepaliveChange={setUseDefaultKeepalive}
            />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)} disabled={creating}>
              {t("common.cancel")}
            </Button>
            <Button onClick={handleCreate} disabled={creating}>
              {creating ? t("sandbox.creating") : t("sandbox.create")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

interface SandboxAdvancedConfigProps {
  cpuRequest: string
  cpuLimit: string
  memoryRequest: string
  memoryLimit: string
  envText: string
  useDefaultKeepalive: boolean
  onCpuRequestChange: (value: string) => void
  onCpuLimitChange: (value: string) => void
  onMemoryRequestChange: (value: string) => void
  onMemoryLimitChange: (value: string) => void
  onEnvTextChange: (value: string) => void
  onKeepaliveChange: (value: boolean) => void
}

function SandboxAdvancedConfig({
  cpuRequest,
  cpuLimit,
  memoryRequest,
  memoryLimit,
  envText,
  useDefaultKeepalive,
  onCpuRequestChange,
  onCpuLimitChange,
  onMemoryRequestChange,
  onMemoryLimitChange,
  onEnvTextChange,
  onKeepaliveChange,
}: SandboxAdvancedConfigProps) {
  const { t } = useLanguage()

  return (
    <Collapsible>
      <CollapsibleTrigger className="flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground [&[data-state=open]>svg]:rotate-180">
        <ChevronDown className="size-4 transition-transform duration-200" />
        {t("sandbox.advancedConfig")}
      </CollapsibleTrigger>
      <CollapsibleContent className="mt-3 space-y-4">
        <div className="inline-grid grid-cols-4 gap-x-4 gap-y-4">
          <ResourceField
            id="sandbox-cpu-request"
            label={t("sandbox.cpuRequest")}
            icon="cpu"
            unit="core"
            inputPadding="pr-10"
            value={cpuRequest}
            onChange={onCpuRequestChange}
          />
          <ResourceField
            id="sandbox-cpu-limit"
            label={t("sandbox.cpuLimit")}
            icon="cpu"
            unit="core"
            inputPadding="pr-10"
            value={cpuLimit}
            onChange={onCpuLimitChange}
          />
          <ResourceField
            id="sandbox-mem-request"
            label={t("sandbox.memoryRequest")}
            icon="memory"
            unit="Mi"
            inputPadding="pr-8"
            value={memoryRequest}
            onChange={onMemoryRequestChange}
          />
          <ResourceField
            id="sandbox-mem-limit"
            label={t("sandbox.memoryLimit")}
            icon="memory"
            unit="Mi"
            inputPadding="pr-8"
            value={memoryLimit}
            onChange={onMemoryLimitChange}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="sandbox-env-text">{t("sandbox.envVars")}</Label>
          <Textarea
            id="sandbox-env-text"
            value={envText}
            onChange={(event) => onEnvTextChange(event.target.value)}
            placeholder={t("sandbox.envPlaceholderText")}
            spellCheck={false}
            autoComplete="off"
            className="font-mono text-xs min-h-16 max-h-24 resize-none overflow-auto"
          />
        </div>
        <div className="flex items-center justify-between gap-4 rounded-md border p-3">
          <Label htmlFor="sandbox-keepalive" className="flex items-center gap-1.5 text-sm font-medium">
            {t("sandbox.useDefaultKeepalive")}
            <Tooltip>
              <TooltipTrigger render={<button type="button" className="text-muted-foreground hover:text-foreground inline-flex items-center cursor-pointer" aria-label={t("sandbox.useDefaultKeepaliveHint")} />}>
                <Info className="size-3.5" />
              </TooltipTrigger>
              <TooltipContent className="max-w-xs text-xs">
                {t("sandbox.useDefaultKeepaliveHint")}
              </TooltipContent>
            </Tooltip>
          </Label>
          <Switch
            id="sandbox-keepalive"
            checked={useDefaultKeepalive}
            onCheckedChange={onKeepaliveChange}
          />
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

interface DeleteSandboxDialogProps {
  target: SandboxInstance | null
  onClose: () => void
  onDeleted: () => void
}

function DeleteSandboxDialog({ target, onClose, onDeleted }: DeleteSandboxDialogProps) {
  const { t } = useLanguage()
  const [confirmText, setConfirmText] = useState("")
  const [deleting, setDeleting] = useState(false)

  const handleDelete = async () => {
    if (!target) return
    setDeleting(true)
    try {
      await deleteSandbox(target.id)
      toast.success(t("sandbox.deleteSuccess"))
      setConfirmText("")
      onClose()
      onDeleted()
    } catch {
      toast.error(t("sandbox.deleteError"))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <AlertDialog
      open={!!target}
      onOpenChange={(open) => {
        if (!open && !deleting) {
          setConfirmText("")
          onClose()
        }
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("sandbox.deleteConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("sandbox.deleteConfirmDesc")}
            <br />
            {t("sandbox.deleteConfirmHint")}
            <span className="font-mono text-foreground"> {target?.name}</span>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <Input
          value={confirmText}
          onChange={(event) => setConfirmText(event.target.value)}
          placeholder={target?.name}
          className="mt-2"
        />
        <AlertDialogFooter>
          <AlertDialogCancel disabled={deleting}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction
            onClick={handleDelete}
            disabled={deleting || confirmText !== (target?.name ?? "")}
            className="!bg-destructive !text-destructive-foreground hover:!bg-destructive/90"
          >
            {deleting ? t("sandbox.deleting") : t("sandbox.delete")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function StatusBadge({ status }: { status: SandboxInstanceStatus }) {
  const { t } = useLanguage()
  let variant: "default" | "secondary" | "destructive" | "outline" = "outline"
  if (status === "RUNNING") variant = "default"
  if (status === "PENDING" || status === "TERMINATING") variant = "secondary"
  if (status === "FAILED") variant = "destructive"
  return <Badge variant={variant}>{t(`sandbox.status.${status}`)}</Badge>
}
