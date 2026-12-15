"use client"

import { use, useState, useEffect, useRef } from "react"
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
import { BranchPicker, BranchCommitLine } from "@/components/branch-picker"
import type { GitBranch } from "@/lib/api/applications"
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

export default function PublishPage({ params }: PageProps) {
  const router = useRouter()
  // Unwrap params using React.use()
  const { namespace, name } = use(params)

  const [application, setApplication] = useState<Application | null>(null)
  const [environments, setEnvironments] = useState<ApplicationEnvironment[]>([])
  const [selectedEnv, setSelectedEnvState] = useState<string>("")
  // The user's choice goes into the URL, so the detail nav carries it to the
  // other pages of this application and a shared link reproduces it.
  const setSelectedEnv = (env: string) => {
    setSelectedEnvState(env)
    router.replace(`/apps/${namespace}/${name}/publish?environment=${encodeURIComponent(env)}`)
  }
  const [sourceType, setSourceType] = useState<ApplicationSourceType>("GIT")
  const [branch, setBranch] = useState<string>("main")
  const [resolvedBranch, setResolvedBranch] = useState<GitBranch | null>(null)
  const [branchesLoading, setBranchesLoading] = useState(false)
  const [publishRepository, setPublishRepository] = useState<string>("")
  // IMAGE source: the image name is the application's build config, only the tag is chosen here.
  const [imageRepository, setImageRepository] = useState<string>("")
  // `latest` until a previous image publish names a tag, the way the branch defaults to `main`.
  const [imageTag, setImageTag] = useState<string>("latest")
  const [lastSuccessfulPipeline, setLastSuccessfulPipeline] = useState<LastSuccessfulPipelineInfo | null>(null)
  const [deployMode, setDeployMode] = useState<DeployMode>("MANUAL")
  const [rolloutStrategy, setRolloutStrategy] = useState<RolloutStrategy>("FULL")
  const [runtimeSpec, setRuntimeSpec] = useState<ApplicationRuntimeSpec | null>(null)
  const [showZeroReplicaConfirm, setShowZeroReplicaConfirm] = useState(false)
  const [loading, setLoading] = useState(false)
  const [isUploading, setIsUploading] = useState(false)
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const envInitialized = useRef(false)
  const { t } = useLanguage()
  const rememberApp = useRecentAppStore((state) => state.remember)
  const objectStorageEnabled = useFeaturesStore((s) => s.features.objectStorage)

  const normalizeText = (value: string | null | undefined) => value ?? ""

  const lastGitBranch = lastSuccessfulPipeline?.publishConfig?.type === "GIT"
    ? normalizeText(lastSuccessfulPipeline.publishConfig.branch)
    : ""
  const lastImageTag = lastSuccessfulPipeline?.publishConfig?.type === "IMAGE"
    ? normalizeText(lastSuccessfulPipeline.publishConfig.tag)
    : ""

  useEffect(() => {
    const fetchData = async () => {
      try {
        const [appRes, envRes, lastPipelineRes, buildConfigRes, runtimeSpecRes] = await Promise.all([
          getApplication(namespace, name),
          getApplicationEnvironments(namespace, name),
          getLastSuccessfulPipeline(namespace, name),
          getApplicationBuildConfig(namespace, name),
          getApplicationRuntimeSpec(namespace, name)
        ])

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
          if (!envInitialized.current && envRes.data.length > 0) {
            // The environment the URL names if this app has it, else the first one.
            // Read once here rather than via useSearchParams, which would need its
            // own Suspense boundary for a value that only seeds the first render.
            const requested = new URLSearchParams(window.location.search).get("environment")
            const initialEnv = envRes.data.some((env) => env.environment === requested)
              ? requested
              : envRes.data[0].environment
            if (initialEnv) {
              setSelectedEnvState(initialEnv)
              envInitialized.current = true
            }
          }
        }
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
          const currentSourceType = buildConfigRes.data?.sourceType || "GIT"
          const lastPublishConfig = lastPipelineRes.data.publishConfig
          if (currentSourceType === "GIT" && lastPublishConfig?.type === "GIT") {
            setBranch(normalizeText(lastPublishConfig.branch) || "main")
          }
          if (currentSourceType === "ZIP" && lastPublishConfig?.type === "ZIP") {
            setPublishRepository(normalizeText(lastPublishConfig.objectKey) || normalizeText(lastPublishConfig.url))
          }
          if (currentSourceType === "IMAGE" && lastPublishConfig?.type === "IMAGE") {
            setImageTag(normalizeText(lastPublishConfig.tag) || "latest")
          }
        }
      } catch {
        toast.error(t("apps.publish.fetchError"))
      }
    }
    fetchData()
  }, [namespace, name, t, rememberApp])

  const handlePublish = async () => {
    if (!selectedEnv) {
      toast.error(t("apps.publish.noEnvError"))
      return
    }
    if (sourceType === "ZIP" && !publishRepository.trim()) {
      toast.error(t("apps.publish.zipRequired"))
      return
    }
    if (sourceType === "IMAGE") {
      if (!imageRepository) {
        toast.error(t("apps.publish.imageRepositoryMissing"))
        return
      }
      if (!imageTag.trim()) {
        toast.error(t("apps.publish.imageTagRequired"))
        return
      }
      if (!IMAGE_TAG_PATTERN.test(imageTag.trim())) {
        toast.error(t("apps.publish.imageTagInvalid"))
        return
      }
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

  const selectedEnvReplicas = runtimeSpec?.environmentConfigs?.find(
    (config) => config.environment === selectedEnv
  )?.replicas ?? 0
  const canUseCanary = selectedEnvReplicas > 1
  const effectiveRolloutStrategy: RolloutStrategy = canUseCanary ? rolloutStrategy : "FULL"

  const doPublish = async () => {
    setLoading(true)
    try {
      const zipSource = publishRepository.trim()
      const strategy: DeployStrategyParam = sourceType === "ZIP"
        ? (zipSource.startsWith("http://") || zipSource.startsWith("https://")
            ? { type: "ZIP", url: zipSource }
            : { type: "ZIP", objectKey: zipSource })
        : sourceType === "IMAGE"
          ? { type: "IMAGE", tag: imageTag.trim() }
          : { type: "GIT", branch: branch.trim() || "main" }
      const res = await deployApplication(
        namespace,
        name,
        {
          environment: selectedEnv,
          deployMode,
          rolloutStrategy: effectiveRolloutStrategy,
          strategy,
        }
      )
      if (res.success) {
        toast.success(t("apps.publish.submitSuccessPrefix") + selectedEnv)
        // Assuming the backend returns the pipeline ID in res.data
        if (res.data) {
             router.push(`/apps/${namespace}/${name}/pipelines/${res.data}`)
        } else {
             router.push("/apps")
        }
      } else {
        toast.error(res.message || t("apps.publish.submitError"))
      }
    } catch {
      toast.error(t("apps.publish.submitError"))
    } finally {
      setLoading(false)
    }
  }

  const handleZipUpload = async (file?: File) => {
    if (!file) return
    if (!file.name.toLowerCase().endsWith(".zip")) {
      toast.error(t("apps.build.zipOnly"))
      return
    }

    setIsUploading(true)
    try {
      const uploadRes = await createApplicationBuildSourceUpload(namespace, name, {
        fileName: file.name,
        fileSize: file.size,
        contentType: file.type || "application/zip",
      })
      if (!uploadRes.success || !uploadRes.data) {
        toast.error(uploadRes.message || t("apps.build.uploadError"))
        return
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
      if (!objectKey) {
        toast.error(t("apps.build.uploadError"))
        return
      }

      setPublishRepository(objectKey)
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
        <div className="grid gap-2">
          <Label>{t("apps.publish.env")}</Label>
          {environments.length > 0 ? (
            <div className="flex flex-wrap gap-3">
              {environments.map(env => {
                const selected = selectedEnv === env.environment
                return (
                  <div
                    key={env.environment}
                    role="button"
                    tabIndex={0}
                    onClick={() => setSelectedEnv(env.environment)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault()
                        setSelectedEnv(env.environment)
                      }
                    }}
                    className={cn(
                      "rounded-lg border p-3 flex items-center justify-between cursor-pointer transition-colors select-none gap-3 min-w-[12rem]",
                      selected
                        ? "border-primary bg-primary/5 text-primary"
                        : "border-border hover:bg-accent/50"
                    )}
                  >
                    <span className="text-sm font-medium">{env.environment}</span>
                    {selected ? (
                      <div className="flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
                        <Check className="size-3" />
                      </div>
                    ) : (
                      <div className="size-5 rounded-full border border-muted-foreground/30" />
                    )}
                  </div>
                )
              })}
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

        {sourceType === "GIT" && (
          <div className="grid gap-2">
            <Label htmlFor="branch">
              {t("apps.publish.branch")}
              {lastGitBranch && (
                <button
                  type="button"
                  onClick={() => {
                    setBranch(lastGitBranch)
                  }}
                  className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
                >
                  {t("apps.publish.lastBranch")}{lastGitBranch}
                </button>
              )}
            </Label>
            <BranchPicker
              id="branch"
              value={branch}
              onValueChange={setBranch}
              onBranchResolved={setResolvedBranch}
              onLoadingChange={setBranchesLoading}
              namespace={namespace}
              applicationName={name}
              env={selectedEnv}
              placeholder="main"
            />
            <p className="flex h-4 min-w-0 items-center gap-1 text-xs text-muted-foreground">
              <span className="shrink-0">{t("apps.publish.branchLatestCommit")}</span>
              {branchesLoading ? (
                <Skeleton className="h-3 w-64 max-w-full" />
              ) : resolvedBranch ? (
                <BranchCommitLine branch={resolvedBranch} className="truncate" />
              ) : (
                <span>—</span>
              )}
            </p>
          </div>
        )}

        {sourceType === "ZIP" && (
          <div className="grid gap-2">
            <Label htmlFor="publish-repository">{t("apps.publish.zipUrl")}</Label>
            <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
              <div className="min-w-0">
                <Input
                  id="publish-repository"
                  autoComplete="off"
                  className="w-full min-w-0"
                  value={publishRepository}
                  onChange={(e) => setPublishRepository(e.target.value)}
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
                    onChange={(event) => void handleZipUpload(event.target.files?.[0])}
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
        )}

        {sourceType === "IMAGE" && (
          <div className="grid gap-2">
            <Label htmlFor="image-tag">
              {t("apps.publish.imageTag")}
              {lastImageTag && (
                <button
                  type="button"
                  onClick={() => {
                    setImageTag(lastImageTag)
                  }}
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
                    onChange={(e) => setImageTag(e.target.value)}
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
        )}

        <div className="grid gap-2">
          <Label>
            {t("apps.publish.mode")}
            {lastSuccessfulPipeline && (
              <button
                type="button"
                onClick={() => {
                  setDeployMode(lastSuccessfulPipeline.deployMode)
                }}
                className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
              >
                {t("apps.publish.lastDeployMode")}{lastSuccessfulPipeline.deployMode === "MANUAL" ? t("apps.publish.modeManual") : t("apps.publish.modeImmediate")}
              </button>
            )}
          </Label>
          <div className="flex flex-wrap gap-3">
            {(["MANUAL", "IMMEDIATE"] as DeployMode[]).map(mode => {
              const selected = deployMode === mode
              return (
                <div
                  key={mode}
                  role="button"
                  tabIndex={0}
                  onClick={() => setDeployMode(mode)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault()
                      setDeployMode(mode)
                    }
                  }}
                  className={cn(
                    "rounded-lg border p-3 flex items-center justify-between cursor-pointer transition-colors select-none gap-3 min-w-[12rem]",
                    selected
                      ? "border-primary bg-primary/5 text-primary"
                      : "border-border hover:bg-accent/50"
                  )}
                >
                  <span className="text-sm font-medium">
                    {mode === "MANUAL" ? t("apps.publish.modeManual") : t("apps.publish.modeImmediate")}
                  </span>
                  {selected ? (
                    <div className="flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
                      <Check className="size-3" />
                    </div>
                  ) : (
                    <div className="size-5 rounded-full border border-muted-foreground/30" />
                  )}
                </div>
              )
            })}
          </div>
        </div>

        <div className="grid gap-2">
          <Label>
            {t("apps.publish.rolloutStrategy")}
            {lastSuccessfulPipeline?.rolloutStrategy && canUseCanary && (
              <button
                type="button"
                onClick={() => {
                  setRolloutStrategy(lastSuccessfulPipeline.rolloutStrategy!)
                }}
                className="ml-2 text-sm text-primary hover:text-primary/80 cursor-pointer"
              >
                {t("apps.publish.lastRolloutStrategy")}
                {lastSuccessfulPipeline.rolloutStrategy === "CANARY"
                  ? t("apps.publish.rolloutCanary")
                  : t("apps.publish.rolloutFull")}
              </button>
            )}
          </Label>
          <div className="flex flex-wrap gap-3">
            {(["FULL", "CANARY"] as RolloutStrategy[]).map((strategyOption) => {
              const disabled = strategyOption === "CANARY" && !canUseCanary
              const selected = effectiveRolloutStrategy === strategyOption
              return (
                <div
                  key={strategyOption}
                  role="button"
                  tabIndex={disabled ? -1 : 0}
                  aria-disabled={disabled}
                  onClick={() => {
                    if (!disabled) setRolloutStrategy(strategyOption)
                  }}
                  onKeyDown={(e) => {
                    if (!disabled && (e.key === "Enter" || e.key === " ")) {
                      e.preventDefault()
                      setRolloutStrategy(strategyOption)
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
                  <div className="flex flex-col gap-0.5">
                    <span className="text-sm font-medium">
                      {strategyOption === "CANARY"
                        ? t("apps.publish.rolloutCanary")
                        : t("apps.publish.rolloutFull")}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {strategyOption === "CANARY"
                        ? t("apps.publish.rolloutCanaryDesc")
                        : t("apps.publish.rolloutFullDesc")}
                    </span>
                  </div>
                  {selected ? (
                    <div className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground">
                      <Check className="size-3" />
                    </div>
                  ) : (
                    <div className="size-5 shrink-0 rounded-full border border-muted-foreground/30" />
                  )}
                </div>
              )
            })}
          </div>
          {selectedEnv && (
            <p className="text-xs text-muted-foreground">
              {canUseCanary
                ? effectiveRolloutStrategy === "CANARY"
                  ? t("apps.publish.rolloutCanaryHint").replace("{replicas}", String(selectedEnvReplicas))
                  : t("apps.publish.rolloutFullHint").replace("{replicas}", String(selectedEnvReplicas))
                : t("apps.publish.rolloutCanaryDisabledHint")}
            </p>
          )}
        </div>

        <div className="pt-2">
          <Button onClick={handlePublish} disabled={loading || !selectedEnv}>
            <Rocket className="size-4" />
            {loading ? t("apps.publish.submitting") : deployMode === "MANUAL" ? t("apps.publish.submitBuild") : t("apps.publish.confirmDeploy")}
          </Button>
        </div>
        </div>
      </div>

      <AlertDialog open={showZeroReplicaConfirm} onOpenChange={setShowZeroReplicaConfirm}>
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
            <AlertDialogAction
              variant="outline"
              onClick={() => {
                setShowZeroReplicaConfirm(false)
                void doPublish()
              }}
            >
              {t("apps.publish.continueAnyway")}
            </AlertDialogAction>
            <AlertDialogAction
              onClick={() => {
                setShowZeroReplicaConfirm(false)
                router.push(`/apps/${namespace}/${name}?tab=runtime-spec`)
              }}
            >
              {t("apps.publish.goConfigReplicas")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </ContentPage>
  )
}
