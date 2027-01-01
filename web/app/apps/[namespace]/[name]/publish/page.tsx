"use client"

import { use, useState, useEffect, useRef, RefObject } from "react"
import { useRouter } from "next/navigation"
import { Button } from "@/components/ui/button"
import { Rocket, Upload, ExternalLink, Check } from "lucide-react"
import { toast } from "sonner"
import { createApplicationBuildSourceUpload, getApplication, getApplicationBuildConfig, getApplicationEnvironments, getApplicationRuntimeSpec, deployApplication, getLastSuccessfulPipeline } from "@/lib/api/applications"
import { Application, ApplicationEnvironment, ApplicationRuntimeSpec, ApplicationSourceType, DeployMode, DeployStrategyParam, LastSuccessfulPipelineInfo, RolloutStrategy } from "@/lib/api/types"
import { Label } from "@/components/ui/label"
import { Input } from "@/components/ui/input"
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { Skeleton } from "@/components/ui/skeleton"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useLanguage } from "@/contexts/language-context"
import { ContentPage } from "@/components/content-page"
import { BranchPicker } from "@/components/branch-picker"
import { AppDetailNav } from "@/app/apps/components/app-detail-nav"
import Link from "next/link"
import { useRecentAppStore } from "@/store/recent-app"
import { useFeaturesStore } from "@/store/features"
import { cn } from "@/lib/utils"

// OCI distribution tag grammar; the backend applies the same rule.
const IMAGE_TAG_PATTERN = /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/

interface PageProps {
  params: Promise<{
    namespace: string
    name: string
  }>
}

function normalizeText(value: string | null | undefined): string {
  return value ?? ""
}

function resolveInitialEnv(envs: ApplicationEnvironment[], requested: string | null): string | null {
  if (envs.length === 0) return null
  if (requested && envs.some((env) => env.environment === requested)) {
    return requested
  }
  return envs[0].environment
}

function validatePublishInputs(params: {
  selectedEnv: string
  sourceType: ApplicationSourceType
  publishRepository: string
  imageRepository: string
  imageTag: string
}): string | null {
  if (!params.selectedEnv) return "apps.publish.noEnvError"
  if (params.sourceType === "ZIP" && !params.publishRepository.trim()) {
    return "apps.publish.zipRequired"
  }
  if (params.sourceType === "IMAGE") {
    if (!params.imageRepository) return "apps.publish.imageRepositoryMissing"
    if (!params.imageTag.trim()) return "apps.publish.imageTagRequired"
    if (!IMAGE_TAG_PATTERN.test(params.imageTag.trim())) return "apps.publish.imageTagInvalid"
  }
  return null
}

function buildDeployStrategy(params: {
  sourceType: ApplicationSourceType
  publishRepository: string
  imageTag: string
  branch: string
}): DeployStrategyParam {
  if (params.sourceType === "ZIP") {
    const zipSource = params.publishRepository.trim()
    if (zipSource.startsWith("http://") || zipSource.startsWith("https://")) {
      return { type: "ZIP", url: zipSource }
    }
    return { type: "ZIP", objectKey: zipSource }
  }
  if (params.sourceType === "IMAGE") {
    return { type: "IMAGE", tag: params.imageTag.trim() }
  }
  return { type: "GIT", branch: params.branch.trim() || "main" }
}

function resolveLastSourceDefaults(
  sourceType: ApplicationSourceType,
  lastPublishConfig: LastSuccessfulPipelineInfo["publishConfig"] | undefined,
): { branch?: string; publishRepository?: string; imageTag?: string } {
  if (sourceType === "GIT" && lastPublishConfig?.type === "GIT") {
    return { branch: normalizeText(lastPublishConfig.branch) || "main" }
  }
  if (sourceType === "ZIP" && lastPublishConfig?.type === "ZIP") {
    return {
      publishRepository:
        normalizeText(lastPublishConfig.objectKey) || normalizeText(lastPublishConfig.url),
    }
  }
  if (sourceType === "IMAGE" && lastPublishConfig?.type === "IMAGE") {
    return { imageTag: normalizeText(lastPublishConfig.tag) || "latest" }
  }
  return {}
}

function PublishPageSkeleton({ namespace, name }: { namespace: string; name: string }) {
  return (
    <ContentPage
      title={name}
      actions={<AppDetailNav namespace={namespace} name={name} active="publish" />}
    >
      <div className="rounded-md border p-4">
        <div className="space-y-6">
          <div className="grid gap-2">
            <Skeleton className="h-4 w-20" />
            <Skeleton className="h-4 w-40" />
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-4 w-20" />
            <Skeleton className="h-4 w-40" />
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-4 w-24" />
            <div className="flex flex-wrap gap-3">
              <Skeleton className="h-12 w-[12rem] rounded-lg" />
              <Skeleton className="h-12 w-[12rem] rounded-lg" />
              <Skeleton className="h-12 w-[12rem] rounded-lg" />
            </div>
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-10 w-full" />
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-4 w-20" />
            <div className="flex flex-wrap gap-3">
              <Skeleton className="h-12 w-[12rem] rounded-lg" />
              <Skeleton className="h-12 w-[12rem] rounded-lg" />
            </div>
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-4 w-20" />
            <div className="flex flex-wrap gap-3">
              <Skeleton className="h-14 w-[12rem] rounded-lg" />
              <Skeleton className="h-14 w-[12rem] rounded-lg" />
            </div>
          </div>
          <div className="pt-2">
            <Skeleton className="h-9 w-32" />
          </div>
        </div>
      </div>
    </ContentPage>
  )
}

interface SelectableOptionCardProps {
  label: string
  selected: boolean
  disabled?: boolean
  onSelect: () => void
}

function SelectableOptionCard({ label, selected, disabled, onSelect }: SelectableOptionCardProps) {
  return (
    <div
      role="button"
      tabIndex={disabled ? -1 : 0}
      aria-disabled={disabled}
      onClick={() => {
        if (!disabled) onSelect()
      }}
      onKeyDown={(e) => {
        if (!disabled && (e.key === "Enter" || e.key === " ")) {
          e.preventDefault()
          onSelect()
        }
      }}
      className={cn(
        "rounded-lg border p-3 flex items-center justify-between transition-colors select-none gap-3 min-w-[12rem]",
        disabled
          ? "border-border bg-muted/40 text-muted-foreground cursor-not-allowed opacity-60"
          : selected
            ? "border-primary bg-primary/5 text-primary cursor-pointer"
            : "border-border hover:bg-accent/50 cursor-pointer"
      )}
    >
      <span className="text-sm font-medium">{label}</span>
      {selected ? (
        <div className="flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
          <Check className="size-3" />
        </div>
      ) : (
        <div className="size-5 rounded-full border border-muted-foreground/30" />
      )}
    </div>
  )
}

function EnvironmentSelector({
  namespace,
  name,
  environments,
  selectedEnv,
  onSelectEnv,
  t,
}: {
  namespace: string
  name: string
  environments: ApplicationEnvironment[]
  selectedEnv: string
  onSelectEnv: (env: string) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label>{t("apps.publish.env")}</Label>
      {environments.length > 0 ? (
        <div className="flex flex-wrap gap-3">
          {environments.map((env) => (
            <SelectableOptionCard
              key={env.environment}
              label={env.environment}
              selected={selectedEnv === env.environment}
              onSelect={() => onSelectEnv(env.environment)}
            />
          ))}
        </div>
      ) : (
        <p className="text-sm text-destructive">
          {t("apps.publish.noEnvPrefix")}
          <Link
            href={`/apps/${namespace}/${name}?tab=app-info`}
            className="inline-flex items-center gap-0.5 text-primary ml-1 mr-1"
          >
            <span className="hover:underline">{t("apps.publish.noEnvLink")}</span>
            <ExternalLink className="size-3" />
          </Link>
          {t("apps.publish.noEnvSuffix")}
        </p>
      )}
    </div>
  )
}

function GitSourceField({
  namespace,
  name,
  selectedEnv,
  branch,
  lastGitBranch,
  onChangeBranch,
  t,
}: {
  namespace: string
  name: string
  selectedEnv: string
  branch: string
  lastGitBranch: string
  onChangeBranch: (branch: string) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor="branch">
        {t("apps.publish.branch")}
        {lastGitBranch && (
          <button
            type="button"
            onClick={() => onChangeBranch(lastGitBranch)}
            className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
          >
            {t("apps.publish.lastBranch")}{lastGitBranch}
          </button>
        )}
      </Label>
      <BranchPicker
        id="branch"
        value={branch}
        onValueChange={onChangeBranch}
        commitLabel={t("apps.publish.branchLatestCommit")}
        namespace={namespace}
        applicationName={name}
        env={selectedEnv}
        placeholder="main"
      />
    </div>
  )
}

function ZipSourceField({
  publishRepository,
  objectStorageEnabled,
  isUploading,
  fileInputRef,
  onChangeRepository,
  onUploadFile,
  t,
}: {
  publishRepository: string
  objectStorageEnabled: boolean
  isUploading: boolean
  fileInputRef: RefObject<HTMLInputElement | null>
  onChangeRepository: (value: string) => void
  onUploadFile: (file?: File) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor="publish-repository">{t("apps.publish.zipUrl")}</Label>
      <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
        <div className="min-w-0">
          <Input
            id="publish-repository"
            autoComplete="off"
            className="w-full min-w-0"
            value={publishRepository}
            onChange={(e) => onChangeRepository(e.target.value)}
            placeholder={t("apps.publish.zipUrlPlaceholder")}
          />
        </div>
        {objectStorageEnabled && (
          <>
            <input
              ref={fileInputRef}
              type="file"
              accept=".zip,application/zip"
              className="hidden"
              onChange={(event) => onUploadFile(event.target.files?.[0])}
            />
            <Button
              type="button"
              variant="outline"
              className="w-full shrink-0 sm:w-auto"
              disabled={isUploading}
              onClick={() => fileInputRef.current?.click()}
            >
              <Upload className="size-4" />
              {isUploading ? t("apps.build.uploading") : t("apps.build.uploadZip")}
            </Button>
          </>
        )}
      </div>
    </div>
  )
}

function ImageSourceField({
  namespace,
  name,
  imageRepository,
  imageTag,
  lastImageTag,
  onChangeTag,
  t,
}: {
  namespace: string
  name: string
  imageRepository: string
  imageTag: string
  lastImageTag: string
  onChangeTag: (tag: string) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor="image-tag">
        {t("apps.publish.imageTag")}
        {lastImageTag && (
          <button
            type="button"
            onClick={() => onChangeTag(lastImageTag)}
            className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
          >
            {t("apps.publish.lastImageTag")}{lastImageTag}
          </button>
        )}
      </Label>
      {imageRepository ? (
        <>
          {/* The image name is fixed by the build config, so it is shown as a prefix the
              operator cannot edit: what is decided here is only which tag goes out. */}
          <InputGroup>
            <InputGroupAddon title={imageRepository}>
              <span className="truncate">{imageRepository}:</span>
            </InputGroupAddon>
            <InputGroupInput
              id="image-tag"
              autoComplete="off"
              spellCheck={false}
              value={imageTag}
              onChange={(e) => onChangeTag(e.target.value)}
              placeholder={lastImageTag || t("apps.publish.imageTagPlaceholder")}
            />
          </InputGroup>
          <p className="flex h-4 min-w-0 items-center gap-1 text-xs text-muted-foreground">
            <span className="shrink-0">{t("apps.publish.imageWillDeploy")}</span>
            <span className="truncate font-mono">{imageTag.trim() ? `${imageRepository}:${imageTag.trim()}` : "—"}</span>
          </p>
        </>
      ) : (
        <p className="text-sm text-destructive">
          {t("apps.publish.imageRepositoryMissingPrefix")}
          <Link
            href={`/apps/${namespace}/${name}?tab=build-config`}
            className="inline-flex items-center gap-0.5 text-primary ml-1 mr-1"
          >
            <span className="hover:underline">{t("apps.publish.imageRepositoryMissingLink")}</span>
            <ExternalLink className="size-3" />
          </Link>
          {t("apps.publish.imageRepositoryMissingSuffix")}
        </p>
      )}
    </div>
  )
}

function DeployModeSelector({
  deployMode,
  lastSuccessfulPipeline,
  onSelectMode,
  t,
}: {
  deployMode: DeployMode
  lastSuccessfulPipeline: LastSuccessfulPipelineInfo | null
  onSelectMode: (mode: DeployMode) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label>
        {t("apps.publish.mode")}
        {lastSuccessfulPipeline && (
          <button
            type="button"
            onClick={() => onSelectMode(lastSuccessfulPipeline.deployMode)}
            className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
          >
            {t("apps.publish.lastDeployMode")}
            {lastSuccessfulPipeline.deployMode === "MANUAL"
              ? t("apps.publish.modeManual")
              : t("apps.publish.modeImmediate")}
          </button>
        )}
      </Label>
      <div className="flex flex-wrap gap-3">
        {(["MANUAL", "IMMEDIATE"] as DeployMode[]).map((mode) => (
          <SelectableOptionCard
            key={mode}
            label={mode === "MANUAL" ? t("apps.publish.modeManual") : t("apps.publish.modeImmediate")}
            selected={deployMode === mode}
            onSelect={() => onSelectMode(mode)}
          />
        ))}
      </div>
    </div>
  )
}

function RolloutStrategySelector({
  effectiveRolloutStrategy,
  canUseCanary,
  lastRolloutStrategy,
  onSelectStrategy,
  t,
}: {
  effectiveRolloutStrategy: RolloutStrategy
  canUseCanary: boolean
  lastRolloutStrategy?: RolloutStrategy | null
  onSelectStrategy: (strategy: RolloutStrategy) => void
  t: (key: string) => string
}) {
  return (
    <div className="grid gap-2">
      <Label>
        {t("apps.publish.rolloutStrategy")}
        {lastRolloutStrategy && canUseCanary && (
          <button
            type="button"
            onClick={() => onSelectStrategy(lastRolloutStrategy)}
            className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
          >
            {t("apps.publish.lastRolloutStrategy")}
            {lastRolloutStrategy === "CANARY"
              ? t("apps.publish.rolloutCanary")
              : t("apps.publish.rolloutFull")}
          </button>
        )}
      </Label>
      <div className="flex flex-wrap gap-3">
        {(["FULL", "CANARY"] as RolloutStrategy[]).map((strategyOption) => {
          const disabled = strategyOption === "CANARY" && !canUseCanary
          const card = (
            <SelectableOptionCard
              key={strategyOption}
              label={
                strategyOption === "CANARY"
                  ? t("apps.publish.rolloutCanary")
                  : t("apps.publish.rolloutFull")
              }
              selected={effectiveRolloutStrategy === strategyOption}
              disabled={disabled}
              onSelect={() => onSelectStrategy(strategyOption)}
            />
          )
          if (!disabled) {
            return card
          }
          return (
            <Tooltip key={strategyOption}>
              <TooltipTrigger render={<span className="inline-flex" />}>
                {card}
              </TooltipTrigger>
              <TooltipContent>{t("apps.publish.rolloutCanaryDisabledHint")}</TooltipContent>
            </Tooltip>
          )
        })}
      </div>
    </div>
  )
}

function ZeroReplicaConfirmDialog({
  open,
  onOpenChange,
  selectedEnv,
  onContinue,
  onConfigureReplicas,
  t,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  selectedEnv: string
  onContinue: () => void
  onConfigureReplicas: () => void
  t: (key: string) => string
}) {
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("apps.publish.zeroReplicasTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("apps.publish.zeroReplicasDescPrefix")}
            <strong>{selectedEnv}</strong>
            {t("apps.publish.zeroReplicasDescSuffix")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogAction variant="outline" onClick={onContinue}>
            {t("apps.publish.continueAnyway")}
          </AlertDialogAction>
          <AlertDialogAction onClick={onConfigureReplicas}>
            {t("apps.publish.goConfigReplicas")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

async function uploadZipSourceFile(
  namespace: string,
  name: string,
  file: File,
): Promise<{ objectKey?: string; errorMessage?: string }> {
  const uploadRes = await createApplicationBuildSourceUpload(namespace, name, {
    fileName: file.name,
    fileSize: file.size,
    contentType: file.type || "application/zip",
  })
  if (!uploadRes.success || !uploadRes.data) {
    return { errorMessage: uploadRes.message }
  }

  const headers = new Headers()
  Object.entries(uploadRes.data.headers || {}).forEach(([key, value]) => {
    headers.set(key, value)
  })

  const putRes = await fetch(uploadRes.data.uploadUrl, {
    method: "PUT",
    headers,
    body: file,
  })
  if (!putRes.ok) {
    throw new Error("Upload failed")
  }

  const objectKey = normalizeText(uploadRes.data.objectKey)
  return objectKey ? { objectKey } : {}
}

function usePublishInitialData(namespace: string, name: string, t: (key: string) => string) {
  const [application, setApplication] = useState<Application | null>(null)
  const [environments, setEnvironments] = useState<ApplicationEnvironment[]>([])
  const [selectedEnv, setSelectedEnvState] = useState<string>("")
  const [sourceType, setSourceType] = useState<ApplicationSourceType>("GIT")
  const [branch, setBranch] = useState<string>("main")
  const [publishRepository, setPublishRepository] = useState<string>("")
  // IMAGE source: the image name is the application's build config, only the tag is chosen here.
  const [imageRepository, setImageRepository] = useState<string>("")
  // `latest` until a previous image publish names a tag, the way the branch defaults to `main`.
  const [imageTag, setImageTag] = useState<string>("latest")
  const [lastSuccessfulPipeline, setLastSuccessfulPipeline] = useState<LastSuccessfulPipelineInfo | null>(null)
  const [deployMode, setDeployMode] = useState<DeployMode>("MANUAL")
  const [rolloutStrategy, setRolloutStrategy] = useState<RolloutStrategy>("FULL")
  const [runtimeSpec, setRuntimeSpec] = useState<ApplicationRuntimeSpec | null>(null)
  const envInitialized = useRef(false)
  const rememberApp = useRecentAppStore((state) => state.remember)

  useEffect(() => {
    let cancelled = false
    const fetchData = async () => {
      try {
        const [appRes, envRes, lastPipelineRes, buildConfigRes, runtimeSpecRes] = await Promise.all([
          getApplication(namespace, name),
          getApplicationEnvironments(namespace, name),
          getLastSuccessfulPipeline(namespace, name),
          getApplicationBuildConfig(namespace, name),
          getApplicationRuntimeSpec(namespace, name),
        ])
        if (cancelled) return

        if (appRes.data) {
          setApplication(appRes.data)
          rememberApp({
            namespace: appRes.data.namespace,
            name: appRes.data.name,
            description: appRes.data.description,
            ownerName: appRes.data.ownerName,
            icon: appRes.data.icon,
          })
        }
        if (envRes.data) {
          setEnvironments(envRes.data)
          if (!envInitialized.current) {
            // The environment the URL names if this app has it, else the first one.
            // Read once here rather than via useSearchParams, which would need its
            // own Suspense boundary for a value that only seeds the first render.
            const requested = new URLSearchParams(window.location.search).get("environment")
            const initialEnv = resolveInitialEnv(envRes.data, requested)
            if (initialEnv) {
              setSelectedEnvState(initialEnv)
              envInitialized.current = true
            }
          }
        }
        const currentSourceType = buildConfigRes.data?.sourceType || "GIT"
        if (buildConfigRes.data?.sourceType) {
          setSourceType(buildConfigRes.data.sourceType)
        }
        setImageRepository(buildConfigRes.data?.image ?? "")
        if (runtimeSpecRes.data) {
          setRuntimeSpec(runtimeSpecRes.data)
        }
        if (lastPipelineRes.data) {
          setLastSuccessfulPipeline(lastPipelineRes.data)
          setDeployMode(lastPipelineRes.data.deployMode)
          if (lastPipelineRes.data.rolloutStrategy) {
            setRolloutStrategy(lastPipelineRes.data.rolloutStrategy)
          }
          const defaults = resolveLastSourceDefaults(currentSourceType, lastPipelineRes.data.publishConfig)
          if (defaults.branch !== undefined) setBranch(defaults.branch)
          if (defaults.publishRepository !== undefined) setPublishRepository(defaults.publishRepository)
          if (defaults.imageTag !== undefined) setImageTag(defaults.imageTag)
        }
      } catch {
        if (!cancelled) {
          toast.error(t("apps.publish.fetchError"))
        }
      }
    }
    fetchData()
    return () => {
      cancelled = true
    }
  }, [namespace, name, t, rememberApp])

  return {
    application,
    environments,
    selectedEnv,
    setSelectedEnvState,
    sourceType,
    branch,
    setBranch,
    publishRepository,
    setPublishRepository,
    imageRepository,
    imageTag,
    setImageTag,
    lastSuccessfulPipeline,
    deployMode,
    setDeployMode,
    rolloutStrategy,
    setRolloutStrategy,
    runtimeSpec,
    setRuntimeSpec,
  }
}

export default function PublishPage({ params }: PageProps) {
  const router = useRouter()
  // Unwrap params using React.use()
  const { namespace, name } = use(params)
  const { t } = useLanguage()
  const objectStorageEnabled = useFeaturesStore((s) => s.features.objectStorage)

  const {
    application,
    environments,
    selectedEnv,
    setSelectedEnvState,
    sourceType,
    branch,
    setBranch,
    publishRepository,
    setPublishRepository,
    imageRepository,
    imageTag,
    setImageTag,
    lastSuccessfulPipeline,
    deployMode,
    setDeployMode,
    rolloutStrategy,
    setRolloutStrategy,
    runtimeSpec,
    setRuntimeSpec,
  } = usePublishInitialData(namespace, name, t)

  // The user's choice goes into the URL, so the detail nav carries it to the
  // other pages of this application and a shared link reproduces it.
  const setSelectedEnv = (env: string) => {
    setSelectedEnvState(env)
    router.replace(`/apps/${namespace}/${name}/publish?environment=${encodeURIComponent(env)}`)
  }

  const [showZeroReplicaConfirm, setShowZeroReplicaConfirm] = useState(false)
  const [loading, setLoading] = useState(false)
  const [isUploading, setIsUploading] = useState(false)
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const lastGitBranch = lastSuccessfulPipeline?.publishConfig?.type === "GIT"
    ? normalizeText(lastSuccessfulPipeline.publishConfig.branch)
    : ""
  const lastImageTag = lastSuccessfulPipeline?.publishConfig?.type === "IMAGE"
    ? normalizeText(lastSuccessfulPipeline.publishConfig.tag)
    : ""

  const selectedEnvReplicas = runtimeSpec?.environmentConfigs?.find(
    (config) => config.environment === selectedEnv
  )?.replicas ?? 0
  const canUseCanary = selectedEnvReplicas > 1
  const effectiveRolloutStrategy: RolloutStrategy = canUseCanary ? rolloutStrategy : "FULL"

  const doPublish = async () => {
    setLoading(true)
    try {
      const strategy = buildDeployStrategy({ sourceType, publishRepository, imageTag, branch })
      const res = await deployApplication(namespace, name, {
        environment: selectedEnv,
        deployMode,
        rolloutStrategy: effectiveRolloutStrategy,
        strategy,
      })
      if (res.success) {
        toast.success(t("apps.publish.submitSuccessPrefix") + selectedEnv)
        // Assuming the backend returns the pipeline ID in res.data
        router.push(res.data ? `/apps/${namespace}/${name}/pipelines/${res.data}` : "/apps")
      } else {
        toast.error(res.message || t("apps.publish.submitError"))
      }
    } catch {
      toast.error(t("apps.publish.submitError"))
    } finally {
      setLoading(false)
    }
  }

  const handlePublish = async () => {
    const validationError = validatePublishInputs({
      selectedEnv,
      sourceType,
      publishRepository,
      imageRepository,
      imageTag,
    })
    if (validationError) {
      toast.error(t(validationError))
      return
    }

    // Re-fetch the runtime spec so the replica check reflects the latest
    // configuration at the moment of publishing, not the page-load snapshot.
    setLoading(true)
    let latestRuntimeSpec = runtimeSpec
    try {
      const runtimeSpecRes = await getApplicationRuntimeSpec(namespace, name)
      if (runtimeSpecRes.data) {
        latestRuntimeSpec = runtimeSpecRes.data
        setRuntimeSpec(runtimeSpecRes.data)
      }
    } catch {
      setLoading(false)
      toast.error(t("apps.publish.fetchError"))
      return
    }

    const replicas = latestRuntimeSpec?.environmentConfigs?.find(
      (config) => config.environment === selectedEnv
    )?.replicas
    if (!replicas) {
      setLoading(false)
      setShowZeroReplicaConfirm(true)
      return
    }

    void doPublish()
  }

  const handleZipUpload = async (file?: File) => {
    if (!file) return
    if (!file.name.toLowerCase().endsWith(".zip")) {
      toast.error(t("apps.build.zipOnly"))
      return
    }

    setIsUploading(true)
    try {
      const result = await uploadZipSourceFile(namespace, name, file)
      if (!result.objectKey) {
        toast.error(result.errorMessage || t("apps.build.uploadError"))
        return
      }
      setPublishRepository(result.objectKey)
      toast.success(t("apps.build.uploadSuccess"))
    } catch (error) {
      console.error(error)
      toast.error(t("apps.build.uploadError"))
    } finally {
      if (fileInputRef.current) {
        fileInputRef.current.value = ""
      }
      setIsUploading(false)
    }
  }

  if (!application) {
    return <PublishPageSkeleton namespace={namespace} name={name} />
  }

  return (
    <ContentPage
      title={application.name}
      actions={<AppDetailNav namespace={namespace} name={name} active="publish" />}
    >
      <div className="rounded-md border bg-card p-4">
        <div className="space-y-4">
          <div className="grid gap-2">
            <div className="text-sm font-medium">{t("apps.publish.appName")}</div>
            <div className="text-sm text-muted-foreground">{application.name}</div>
          </div>
          <div className="grid gap-2">
            <div className="text-sm font-medium">{t("apps.publish.namespace")}</div>
            <div className="text-sm text-muted-foreground">{application.namespace}</div>
          </div>
          <EnvironmentSelector
            namespace={namespace}
            name={name}
            environments={environments}
            selectedEnv={selectedEnv}
            onSelectEnv={setSelectedEnv}
            t={t}
          />
          {sourceType === "GIT" && (
            <GitSourceField
              namespace={namespace}
              name={name}
              selectedEnv={selectedEnv}
              branch={branch}
              lastGitBranch={lastGitBranch}
              onChangeBranch={setBranch}
              t={t}
            />
          )}
          {sourceType === "ZIP" && (
            <ZipSourceField
              publishRepository={publishRepository}
              objectStorageEnabled={objectStorageEnabled}
              isUploading={isUploading}
              fileInputRef={fileInputRef}
              onChangeRepository={setPublishRepository}
              onUploadFile={(file) => void handleZipUpload(file)}
              t={t}
            />
          )}
          {sourceType === "IMAGE" && (
            <ImageSourceField
              namespace={namespace}
              name={name}
              imageRepository={imageRepository}
              imageTag={imageTag}
              lastImageTag={lastImageTag}
              onChangeTag={setImageTag}
              t={t}
            />
          )}
          <DeployModeSelector
            deployMode={deployMode}
            lastSuccessfulPipeline={lastSuccessfulPipeline}
            onSelectMode={setDeployMode}
            t={t}
          />
          <RolloutStrategySelector
            effectiveRolloutStrategy={effectiveRolloutStrategy}
            canUseCanary={canUseCanary}
            lastRolloutStrategy={lastSuccessfulPipeline?.rolloutStrategy}
            onSelectStrategy={setRolloutStrategy}
            t={t}
          />
          <div className="pt-2">
            <Button onClick={handlePublish} disabled={loading || !selectedEnv}>
              <Rocket className="size-4" />
              {loading ? t("apps.publish.submitting") : deployMode === "MANUAL" ? t("apps.publish.submitBuild") : t("apps.publish.confirmDeploy")}
            </Button>
          </div>
        </div>
      </div>

      <ZeroReplicaConfirmDialog
        open={showZeroReplicaConfirm}
        onOpenChange={setShowZeroReplicaConfirm}
        selectedEnv={selectedEnv}
        onContinue={() => {
          setShowZeroReplicaConfirm(false)
          void doPublish()
        }}
        onConfigureReplicas={() => {
          setShowZeroReplicaConfirm(false)
          router.push(`/apps/${namespace}/${name}?tab=runtime-spec`)
        }}
        t={t}
      />
    </ContentPage>
  )
}
