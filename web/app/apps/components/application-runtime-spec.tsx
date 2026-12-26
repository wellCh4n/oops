"use client"

import { forwardRef, useCallback, useEffect, useState } from "react"
import { useSearchParams } from "next/navigation"
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { useForm, useFieldArray, useFormContext } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { ApplicationRuntimeSpecFormValues, applicationRuntimeSpecSchema } from "../schema"
import { TabsContent } from "@/components/ui/tabs"
import { ApplicationRuntimeSpec as ApplicationRuntimeSpecType, ApplicationEnvironment } from "@/lib/api/types"
import { updateApplicationRuntimeSpec } from "@/lib/api/applications"
import { Activity, ChevronDown, Copy, Cpu, MemoryStick, Timer, RotateCcw, TimerOff, ShieldAlert, Route, Gauge } from "lucide-react"
import { toast } from "sonner"
import { ApplicationEnvironmentSelector } from "./application-environment-selector"
import { useLanguage } from "@/contexts/language-context"
import { ApplicationTabHandle } from "./application-tab-handle"
import { useApplicationEditorTab } from "./use-application-editor-tab"
import { Switch } from "@/components/ui/switch"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { ApplicationEditorTabSkeleton } from "./application-editor-skeleton"

interface ApplicationRuntimeSpecProps {
  initialRuntimeSpec?: ApplicationRuntimeSpecType
  applicationId?: string
  applicationName?: string
  namespace?: string
  onSaved?: (
    runtimeSpec: ApplicationRuntimeSpecType
  ) => void
}

export const ApplicationRuntimeSpec = forwardRef<ApplicationTabHandle, ApplicationRuntimeSpecProps>(function ApplicationRuntimeSpec({
  initialRuntimeSpec,
  applicationId,
  applicationName,
  namespace,
  onSaved,
}: ApplicationRuntimeSpecProps, ref) {
  const defaultProbe = {
    enabled: false,
    path: "/",
    initialDelaySeconds: 30,
    periodSeconds: 10,
    timeoutSeconds: 3,
    failureThreshold: 3,
  }
  const normalizeProbe = (probe?: {
    enabled?: boolean | null
    path?: string | null
    initialDelaySeconds?: number | null
    periodSeconds?: number | null
    timeoutSeconds?: number | null
    failureThreshold?: number | null
  } | null) => ({
    enabled: probe?.enabled ?? defaultProbe.enabled,
    path: probe?.path ?? defaultProbe.path,
    initialDelaySeconds: probe?.initialDelaySeconds ?? defaultProbe.initialDelaySeconds,
    periodSeconds: probe?.periodSeconds ?? defaultProbe.periodSeconds,
    timeoutSeconds: probe?.timeoutSeconds ?? defaultProbe.timeoutSeconds,
    failureThreshold: probe?.failureThreshold ?? defaultProbe.failureThreshold,
  })
  const normalizeEnvironmentConfig = (
    config: ApplicationRuntimeSpecFormValues["environmentConfigs"][number]
  ) => ({
    environment: config.environment,
    replicas: config.replicas ?? undefined,
    cpuRequest: config.cpuRequest ?? "",
    cpuLimit: config.cpuLimit ?? "",
    memoryRequest: config.memoryRequest ?? "",
    memoryLimit: config.memoryLimit ?? "",
  })
  const initialHealthCheck = {
    liveness: normalizeProbe(initialRuntimeSpec?.healthCheck?.liveness),
    readiness: normalizeProbe(initialRuntimeSpec?.healthCheck?.readiness),
  }

  const form = useForm<ApplicationRuntimeSpecFormValues>({
    resolver: zodResolver(applicationRuntimeSpecSchema),
    defaultValues: {
      environmentConfigs: (initialRuntimeSpec?.environmentConfigs ?? []).map(normalizeEnvironmentConfig),
      healthCheck: initialHealthCheck,
    },
    mode: "onChange",
  })

  const { control } = form
  const { fields, replace } = useFieldArray({
    control,
    name: "environmentConfigs",
  })

  const searchParams = useSearchParams()
  const preferredEnvironment = searchParams.get("environment") ?? ""
  const [activeTab, setActiveTab] = useState<string | undefined>(undefined)
  const [isSaving, setIsSaving] = useState(false)
  const [envsLoading, setEnvsLoading] = useState(!!(namespace && applicationName))
  const { t } = useLanguage()

  const resolvePreferredEnv = useCallback(
    (items: Array<{ environment: string }>) => {
      if (preferredEnvironment && items.some((item) => item.environment === preferredEnvironment)) {
        return preferredEnvironment
      }
      return items[0]?.environment
    },
    [preferredEnvironment]
  )

  const buildSnapshot = useCallback((values: ApplicationRuntimeSpecFormValues = form.getValues()) => JSON.stringify({
    environmentConfigs: (values.environmentConfigs ?? []).map((config) => ({
      environment: config.environment,
      replicas: config.replicas,
      cpuRequest: config.cpuRequest ?? "",
      cpuLimit: config.cpuLimit ?? "",
      memoryRequest: config.memoryRequest ?? "",
      memoryLimit: config.memoryLimit ?? "",
    })),
    healthCheck: {
      liveness: {
        enabled: !!values.healthCheck?.liveness?.enabled,
        path: values.healthCheck?.liveness?.path ?? "",
        initialDelaySeconds: values.healthCheck?.liveness?.initialDelaySeconds ?? 30,
        periodSeconds: values.healthCheck?.liveness?.periodSeconds ?? 10,
        timeoutSeconds: values.healthCheck?.liveness?.timeoutSeconds ?? 3,
        failureThreshold: values.healthCheck?.liveness?.failureThreshold ?? 3,
      },
      readiness: {
        enabled: !!values.healthCheck?.readiness?.enabled,
        path: values.healthCheck?.readiness?.path ?? "",
        initialDelaySeconds: values.healthCheck?.readiness?.initialDelaySeconds ?? 30,
        periodSeconds: values.healthCheck?.readiness?.periodSeconds ?? 10,
        timeoutSeconds: values.healthCheck?.readiness?.timeoutSeconds ?? 3,
        failureThreshold: values.healthCheck?.readiness?.failureThreshold ?? 3,
      },
    },
  }), [form])

  const handleEnvironmentsLoaded = (envs: ApplicationEnvironment[]) => {
    // Sync form fields with fetched environments
    const currentConfigs = form.getValues("environmentConfigs") || []
    const newConfigs = envs.map((env) => {
      const existing = currentConfigs.find(
        (c) => c.environment === env.environment
      )
      return existing
        ? normalizeEnvironmentConfig(existing)
        : {
            environment: env.environment,
            replicas: 0,
            cpuRequest: "",
            cpuLimit: "",
            memoryRequest: "",
            memoryLimit: "",
          }
    })
    const nextValues = {
      environmentConfigs: newConfigs,
      healthCheck: form.getValues("healthCheck") ?? initialHealthCheck,
    }
    replace(newConfigs)
    form.reset(nextValues)
    captureBaseline()

    // Set active tab if not set (prefer URL ?environment= when present)
    if (newConfigs.length > 0 && !activeTab) {
      setActiveTab(resolvePreferredEnv(newConfigs))
    }
  }

  // Initialize activeTab
  useEffect(() => {
    if (fields.length > 0 && !activeTab) {
      setActiveTab(resolvePreferredEnv(fields))
    }
  }, [fields, activeTab, resolvePreferredEnv])

  async function submitForm(data: ApplicationRuntimeSpecFormValues) {
    if (!applicationId || !applicationName || !namespace) {
      toast.error(t("apps.runtimeSpec.noAppInfo"))
      return false
    }

    setIsSaving(true)
    try {
      const res = await updateApplicationRuntimeSpec(namespace, applicationName, data)
      if (!res.success) {
        toast.error(res.message || t("apps.runtimeSpec.saveError"))
        return false
      }
      toast.success(t("apps.runtimeSpec.saveSuccess"))
      onSaved?.({
        namespace,
        applicationName,
        environmentConfigs: data.environmentConfigs,
        healthCheck: data.healthCheck,
      })
      form.reset(data)
      return true
    } catch (error) {
      console.error(error)
      toast.error(t("apps.runtimeSpec.saveError"))
      return false
    } finally {
      setIsSaving(false)
    }
  }

  const saveCurrentTab = async () => {
    let success = false
    await form.handleSubmit(async (data) => {
      success = await submitForm(data)
    })()
    return success
  }

  const { captureBaseline, handleSubmit } = useApplicationEditorTab({
    ref,
    form,
    isReady: !envsLoading,
    getSnapshot: buildSnapshot,
    onSave: saveCurrentTab,
    onSubmit: submitForm,
  })

  return (
    <>
      {envsLoading && <ApplicationEditorTabSkeleton />}
      <div className={envsLoading ? "hidden" : "w-full"}>
        <Form {...form}>
          <form onSubmit={handleSubmit} className="flex flex-col gap-4">
            <div className="border rounded-lg overflow-hidden">
              <div className="flex items-center gap-2 px-4 py-3 bg-muted/50 border-b">
                <Gauge className="size-4 text-muted-foreground" />
                <span className="text-sm font-semibold">{t("apps.runtimeSpec.title")}</span>
              </div>
              <div className="flex flex-col gap-4 p-4">
                <ApplicationEnvironmentSelector
                  namespace={namespace}
                  applicationName={applicationName}
                  value={activeTab}
                  onValueChange={setActiveTab}
                  onEnvironmentsLoaded={handleEnvironmentsLoaded}
                  onLoadingChange={setEnvsLoading}
                  className="w-full"
                >
                  {fields.map((field, index) => (
                    <TabsContent key={field.id} value={field.environment}>
                      <SingleEnvironmentConfig
                        index={index}
                      />
                    </TabsContent>
                  ))}
                </ApplicationEnvironmentSelector>
              </div>
            </div>
            <div className="border rounded-lg overflow-hidden">
              <div className="flex items-center gap-3 px-4 py-3 bg-muted/50 border-b">
                <Activity className="size-4 text-muted-foreground" />
                <span className="text-sm font-semibold">{t("apps.runtimeSpec.healthCheck")}</span>
              </div>
              <div className="flex flex-col gap-4 p-4">
                <HealthCheckConfig />
              </div>
            </div>
            <div className="flex">
              <Button type="submit" disabled={isSaving}>
                {isSaving ? t("common.saving") : t("common.save")}
              </Button>
            </div>
          </form>
        </Form>
      </div>
    </>
  )
})

interface SingleEnvironmentConfigProps {
  index: number
}

function ReplicasInput({ value, onChange }: { value: number | null | undefined, onChange: (v: number | undefined) => void }) {
  const text = value != null ? String(value) : ''

  const update = (raw: string) => {
    onChange(raw === '' ? undefined : parseInt(raw, 10))
  }

  return (
    <div className="flex items-center gap-2">
      <Button
        type="button"
        variant="outline"
        size="icon"
        className="size-8 shrink-0"
        onClick={() => {
          const next = Math.max(0, (parseInt(text, 10) || 0) - 1)
          update(String(next))
        }}
      >
        −
      </Button>
      <Input
        value={text}
        onChange={e => update(e.target.value.replace(/[^0-9]/g, ''))}
        inputMode="numeric"
        autoComplete="off"
        className="w-16 text-center"
      />
      <Button
        type="button"
        variant="outline"
        size="icon"
        className="size-8 shrink-0"
        onClick={() => {
          const next = (parseInt(text, 10) || 0) + 1
          update(String(next))
        }}
      >
        +
      </Button>
    </div>
  )
}

function NumberInput({ value, onChange, min = 0 }: { value: number | null | undefined, onChange: (v: number | undefined) => void, min?: number }) {
  return (
    <Input
      type="number"
      min={min}
      step={1}
      inputMode="numeric"
      value={value ?? ""}
      onChange={(event) => {
        const raw = event.target.value.replace(/[^0-9]/g, "")
        onChange(raw === "" ? undefined : parseInt(raw, 10))
      }}
      autoComplete="off"
      className="w-24"
    />
  )
}

function HealthCheckConfig() {
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <ProbeConfig probeName="liveness" titleKey="apps.runtimeSpec.livenessProbe" />
      <ProbeConfig probeName="readiness" titleKey="apps.runtimeSpec.readinessProbe" />
    </div>
  )
}

type ProbeName = "liveness" | "readiness"

function ProbeConfig({ probeName, titleKey }: { probeName: ProbeName, titleKey: string }) {
  const { control } = useFormContext<ApplicationRuntimeSpecFormValues>()
  const { t } = useLanguage()

  return (
    <div className="rounded-md border p-3">
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-3">
          <span className="text-sm font-medium">{t(titleKey)}</span>
          <FormField
            control={control}
            name={`healthCheck.${probeName}.enabled`}
            render={({ field }) => (
              <FormItem>
                <FormControl>
                  <Switch
                    checked={!!field.value}
                    onCheckedChange={field.onChange}
                    aria-label={t(titleKey)}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </div>
        <div className="flex flex-wrap items-end gap-2">
          <FormField
            control={control}
            name={`healthCheck.${probeName}.path`}
            render={({ field }) => (
              <FormItem>
                <FormLabel className="flex items-center gap-1"><Route className="size-3.5" />{t("apps.runtimeSpec.healthPath")}</FormLabel>
                <FormControl>
                  <Input
                    placeholder="/"
                    {...field}
                    value={field.value ?? ""}
                    autoComplete="off"
                    className="w-64"
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <Collapsible className="contents">
            <CollapsibleTrigger
              render={
                <Button type="button" variant="ghost" size="sm" className="w-fit px-0" />
              }
            >
              <ChevronDown className="size-4" />
              {t("apps.runtimeSpec.advanced")}
            </CollapsibleTrigger>
            <CollapsibleContent className="w-full">
              <div className="flex flex-wrap gap-x-6 gap-y-4 pt-3">
                <FormField
                  control={control}
                  name={`healthCheck.${probeName}.initialDelaySeconds`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1"><Timer className="size-3.5" />{t("apps.runtimeSpec.initialDelay")}</FormLabel>
                      <FormControl>
                        <NumberInput value={field.value} onChange={field.onChange} min={0} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={control}
                  name={`healthCheck.${probeName}.periodSeconds`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1"><RotateCcw className="size-3.5" />{t("apps.runtimeSpec.period")}</FormLabel>
                      <FormControl>
                        <NumberInput value={field.value} onChange={field.onChange} min={1} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={control}
                  name={`healthCheck.${probeName}.timeoutSeconds`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1"><TimerOff className="size-3.5" />{t("apps.runtimeSpec.timeout")}</FormLabel>
                      <FormControl>
                        <NumberInput value={field.value} onChange={field.onChange} min={1} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={control}
                  name={`healthCheck.${probeName}.failureThreshold`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1"><ShieldAlert className="size-3.5" />{t("apps.runtimeSpec.failureThreshold")}</FormLabel>
                      <FormControl>
                        <NumberInput value={field.value} onChange={field.onChange} min={1} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </CollapsibleContent>
          </Collapsible>
        </div>
      </div>
    </div>
  )
}

function SingleEnvironmentConfig({ index }: SingleEnvironmentConfigProps) {
  const { control } = useFormContext<ApplicationRuntimeSpecFormValues>()
  const { t } = useLanguage()

  return (
    <div className="flex flex-col gap-4">
      <FormField
        control={control}
        name={`environmentConfigs.${index}.replicas`}
        render={({ field }) => (
          <FormItem>
            <FormLabel className="flex items-center gap-1"><Copy className="size-3.5" />{t("apps.runtimeSpec.replicas")}</FormLabel>
            <FormControl>
              <ReplicasInput value={field.value} onChange={field.onChange} />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
      <div className="inline-grid self-start grid-cols-2 gap-x-8 gap-y-4">
        <FormField
          control={control}
          name={`environmentConfigs.${index}.cpuRequest`}
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><Cpu className="size-3.5" />{t("apps.runtimeSpec.cpuRequest")}</FormLabel>
              <FormControl>
                <div className="relative w-24">
                  <Input {...field} value={field.value ?? ""} autoComplete="off" className="pr-10" />
                  <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">core</span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={control}
          name={`environmentConfigs.${index}.cpuLimit`}
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><Cpu className="size-3.5" />{t("apps.runtimeSpec.cpuLimit")}</FormLabel>
              <FormControl>
                <div className="relative w-24">
                  <Input {...field} value={field.value ?? ""} autoComplete="off" className="pr-10" />
                  <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">core</span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={control}
          name={`environmentConfigs.${index}.memoryRequest`}
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><MemoryStick className="size-3.5" />{t("apps.runtimeSpec.memRequest")}</FormLabel>
              <FormControl>
                <div className="relative w-24">
                  <Input {...field} value={field.value ?? ""} autoComplete="off" className="pr-8" />
                  <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">Mi</span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={control}
          name={`environmentConfigs.${index}.memoryLimit`}
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><MemoryStick className="size-3.5" />{t("apps.runtimeSpec.memLimit")}</FormLabel>
              <FormControl>
                <div className="relative w-24">
                  <Input {...field} value={field.value ?? ""} autoComplete="off" className="pr-8" />
                  <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">Mi</span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </div>
  )
}
