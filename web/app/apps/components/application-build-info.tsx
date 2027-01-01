"use client"

import { forwardRef, useCallback, useState } from "react"
import { FieldErrors, useFieldArray, useForm, useWatch, type UseFormReturn } from "react-hook-form"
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
import { Label } from "@/components/ui/label"
import { zodResolver } from "@hookform/resolvers/zod"
import dynamic from "next/dynamic"
const Editor = dynamic(() => import("@monaco-editor/react"), { ssr: false })
import { ApplicationBuildFormValues, applicationBuildSchema } from "../schema"
import { BuildVariablesEditor } from "./build-variables-editor"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ApplicationBuildConfig, ApplicationEnvironment } from "@/lib/api/types"
import { updateApplicationBuildConfig } from "@/lib/api/applications"
import { GitBranch, FileCode, Box, Container, Terminal, PackageSearch, Settings2, Hammer, FolderOpen, SlidersHorizontal } from "lucide-react"
import { toast } from "sonner"
import { ApplicationEnvironmentSelector } from "./application-environment-selector"
import { useTheme } from "next-themes"
import { useLanguage } from "@/contexts/language-context"
import { ApplicationTabHandle } from "./application-tab-handle"
import { useApplicationEditorTab } from "./use-application-editor-tab"
import { ApplicationEditorTabSkeleton } from "./application-editor-skeleton"

interface ApplicationBuildInfoProps {
  initialBuildConfig?: ApplicationBuildConfig
  applicationId?: string
  applicationName?: string
  namespace?: string
  onSaved?: (buildConfig: ApplicationBuildConfig) => void
}

function buildInitialBuildFormValues(initialBuildConfig?: ApplicationBuildConfig): ApplicationBuildFormValues {
  const initialEnvConfigs = initialBuildConfig?.environmentConfigs ?? []
  const normalizedDockerFileConfig = initialBuildConfig?.dockerFileConfig
    ? {
        type: initialBuildConfig.dockerFileConfig.type,
        path: initialBuildConfig.dockerFileConfig.path ?? undefined,
        content: initialBuildConfig.dockerFileConfig.content ?? undefined,
      }
    : { type: "BUILTIN" as const, path: "Dockerfile" }

  return {
    sourceType: initialBuildConfig?.sourceType || "GIT",
    repository: initialBuildConfig?.repository ?? "",
    image: initialBuildConfig?.image ?? "",
    dockerFileConfig: normalizedDockerFileConfig,
    buildImage: initialBuildConfig?.buildImage ?? "",
    environmentConfigs: initialEnvConfigs.map((config) => ({
      environment: config.environment,
      buildCommand: config.buildCommand ?? "",
      buildVariables: config.buildVariables ?? [],
    })),
  }
}

function flattenBuildFormErrors(
  errors: FieldErrors<ApplicationBuildFormValues>,
  prefix = ""
): Array<{ path: string; message: string }> {
  const entries: Array<{ path: string; message: string }> = []

  Object.entries(errors).forEach(([key, value]) => {
    if (!value) {
      return
    }

    const path = prefix ? `${prefix}.${key}` : key
    if (typeof value === "object" && "message" in value && typeof value.message === "string" && value.message) {
      entries.push({ path, message: value.message })
    }

    if (typeof value === "object") {
      entries.push(...flattenBuildFormErrors(value as FieldErrors<ApplicationBuildFormValues>, path))
    }
  })

  return entries
}

function serializeBuildSnapshot(values: ApplicationBuildFormValues): string {
  return JSON.stringify({
    sourceType: values.sourceType,
    repository: values.repository ?? "",
    image: values.image ?? "",
    dockerFileConfig: values.dockerFileConfig ?? { type: "BUILTIN", path: "Dockerfile" },
    buildImage: values.buildImage ?? "",
    environmentConfigs: (values.environmentConfigs ?? []).map((config) => ({
      environment: config.environment,
      buildCommand: config.buildCommand ?? "",
      buildVariables: (config.buildVariables ?? []).map((variable) => [variable.name, variable.value]),
    })),
  })
}

function mergeEnvironmentBuildConfigs(
  currentConfigs: ApplicationBuildFormValues["environmentConfigs"],
  envs: ApplicationEnvironment[]
): ApplicationBuildFormValues["environmentConfigs"] {
  return envs.map((env) => {
    const existing = currentConfigs.find((c) => c.environment === env.environment)
    return (
      existing || {
        environment: env.environment,
        buildCommand: "",
        buildVariables: [],
      }
    )
  })
}

function toBuildConfigPayload(
  data: ApplicationBuildFormValues,
  namespace: string,
  applicationName: string
): ApplicationBuildConfig {
  const normalizedDockerFileConfig = data.dockerFileConfig
    ? {
        type: data.dockerFileConfig.type,
        path: data.dockerFileConfig.path ?? undefined,
        content: data.dockerFileConfig.content ?? undefined,
      }
    : undefined

  // The whole tab is one request: the per-environment build commands travel inside the build
  // config. An image application has nothing to build, so the backend drops them along with
  // the rest of the build settings.
  return {
    sourceType: data.sourceType,
    // Both travel on every save: the backend keeps only the one its source uses, and sending
    // the other back unchanged is what lets a switch between GIT and IMAGE keep both values.
    repository: data.repository?.trim() || undefined,
    image: data.image?.trim() || undefined,
    dockerFileConfig: normalizedDockerFileConfig,
    buildImage: data.buildImage ?? undefined,
    environmentConfigs: data.sourceType === "IMAGE"
      ? []
      : data.environmentConfigs.map((config) => ({
          environment: config.environment,
          buildCommand: config.buildCommand ?? undefined,
          // Always a list, never omitted: the backend reads a missing list as "unchanged",
          // which would make removing the last variable impossible.
          buildVariables: config.buildVariables.map((variable) => ({
            name: variable.name.trim(),
            value: variable.value,
          })),
        })),
    namespace,
    applicationName,
  }
}

function trimBuildVariableNames(data: ApplicationBuildFormValues): ApplicationBuildFormValues {
  return {
    ...data,
    environmentConfigs: data.environmentConfigs.map((config) => ({
      ...config,
      buildVariables: config.buildVariables.map((variable) => ({
        name: variable.name.trim(),
        value: variable.value,
      })),
    })),
  }
}

function CodeEditorBox({
  language,
  theme,
  value,
  onChange,
}: {
  language: string
  theme: string
  value: string
  onChange: (value: string | undefined) => void
}) {
  return (
    <div className="border rounded-md overflow-hidden">
      <div className="bg-muted px-3 py-1 text-xs text-muted-foreground border-b flex items-center">
        <span>{language}</span>
      </div>
      <div className="h-[120px]">
        <Editor
          height="100%"
          defaultLanguage={language}
          theme={theme}
          value={value}
          onChange={onChange}
          options={{
            minimap: { enabled: false },
            lineNumbers: "on",
            scrollBeyondLastLine: false,
            automaticLayout: true,
            padding: { top: 10 },
          }}
        />
      </div>
    </div>
  )
}

function SourceInputField({
  form,
  sourceType,
  t,
}: {
  form: UseFormReturn<ApplicationBuildFormValues>
  sourceType: ApplicationBuildFormValues["sourceType"]
  t: (key: string) => string
}) {
  if (sourceType === "GIT") {
    return (
      <FormField
        control={form.control}
        name="repository"
        render={({ field }) => (
          <FormItem>
            <FormLabel className="flex items-center gap-1"><GitBranch className="size-3.5" />{t("apps.build.repository")}</FormLabel>
            <FormControl>
              <Input
                autoComplete="off"
                placeholder={t("apps.build.repositoryPlaceholder")}
                {...field}
                value={field.value ?? ""}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    )
  }

  if (sourceType === "IMAGE") {
    return (
      <FormField
        control={form.control}
        name="image"
        render={({ field }) => (
          <FormItem>
            <FormLabel className="flex items-center gap-1"><Container className="size-3.5" />{t("apps.build.imageRepository")}</FormLabel>
            <FormControl>
              <Input
                autoComplete="off"
                placeholder={t("apps.build.imageRepositoryPlaceholder")}
                {...field}
                value={field.value ?? ""}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    )
  }

  return <div className="text-sm text-muted-foreground">{t("apps.build.zipConfiguredInPublish")}</div>
}

function DockerfileConfigSection({
  form,
  hidden,
  dockerFileType,
  editorTheme,
  t,
}: {
  form: UseFormReturn<ApplicationBuildFormValues>
  hidden: boolean
  dockerFileType: "BUILTIN" | "USER"
  editorTheme: string
  t: (key: string) => string
}) {
  return (
    <div className={hidden ? "hidden" : "grid gap-2"}>
      <Label className="flex items-center gap-1">
        <FileCode className="size-3.5" />
        {t("apps.build.dockerfile")}
      </Label>
      <div className="grid gap-3 border rounded-md p-3">
        <div className="flex items-center gap-1 text-sm font-medium">
          <SlidersHorizontal className="size-3.5 text-muted-foreground" />
          {t("apps.build.dockerfileType")}
        </div>
        <FormField
          control={form.control}
          name="dockerFileConfig.type"
          render={({ field }) => (
            <FormItem>
              <FormControl>
                <Tabs
                  value={field.value || "BUILTIN"}
                  onValueChange={(value) => {
                    field.onChange(value)
                    const current = form.getValues("dockerFileConfig")
                    form.setValue("dockerFileConfig", {
                      type: value as "BUILTIN" | "USER",
                      path: value === "BUILTIN" ? (current?.path || "Dockerfile") : current?.path,
                      content: current?.content,
                    }, {
                      shouldDirty: true,
                      shouldTouch: true,
                      shouldValidate: true,
                    })
                  }}
                >
                  <TabsList className="justify-start h-auto flex-wrap">
                    <TabsTrigger value="BUILTIN" className="px-6 cursor-pointer">
                      {t("apps.build.dockerfileBuiltin")}
                    </TabsTrigger>
                    <TabsTrigger value="USER" className="px-6 cursor-pointer">
                      {t("apps.build.dockerfileUser")}
                    </TabsTrigger>
                  </TabsList>
                </Tabs>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <div className={dockerFileType === "BUILTIN" ? "" : "hidden"}>
          <FormField
            control={form.control}
            name="dockerFileConfig.path"
            render={({ field }) => (
              <FormItem>
                <FormLabel className="flex items-center gap-1"><FolderOpen className="size-3.5" />{t("apps.build.dockerfilePath")}</FormLabel>
                <FormControl>
                  <Input autoComplete="off" placeholder="Dockerfile" {...field} value={field.value || ""} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>
        <div className={dockerFileType === "USER" ? "" : "hidden"}>
          <FormField
            control={form.control}
            name="dockerFileConfig.content"
            render={({ field }) => (
              <FormItem>
                <FormLabel className="flex items-center gap-1"><FileCode className="size-3.5" />{t("apps.build.dockerfileContent")}</FormLabel>
                <FormControl>
                  <CodeEditorBox
                    language="dockerfile"
                    theme={editorTheme}
                    value={field.value ?? ""}
                    onChange={field.onChange}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>
      </div>
    </div>
  )
}

function BuildSourceSection({
  form,
  sourceType,
  dockerFileType,
  editorTheme,
  t,
}: {
  form: UseFormReturn<ApplicationBuildFormValues>
  sourceType: ApplicationBuildFormValues["sourceType"]
  dockerFileType: "BUILTIN" | "USER"
  editorTheme: string
  t: (key: string) => string
}) {
  return (
    <div className="border rounded-lg overflow-hidden">
      <div className="flex items-center gap-2 px-4 py-3 bg-muted/50 border-b">
        <Settings2 className="size-4 text-muted-foreground" />
        <span className="text-sm font-semibold">{t("apps.build.sourceConfig")}</span>
      </div>
      <div className="flex flex-col gap-4 p-4">
        <FormField
          control={form.control}
          name="sourceType"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><PackageSearch className="size-3.5" />{t("apps.build.sourceType")}</FormLabel>
              <FormControl>
                <Tabs value={field.value} onValueChange={field.onChange}>
                  <TabsList className="justify-start h-auto flex-wrap">
                    <TabsTrigger value="GIT" className="px-6 cursor-pointer">
                      {t("apps.build.sourceGit")}
                    </TabsTrigger>
                    <TabsTrigger value="ZIP" className="px-6 cursor-pointer">
                      {t("apps.build.sourceZip")}
                    </TabsTrigger>
                    <TabsTrigger value="IMAGE" className="px-6 cursor-pointer">
                      {t("apps.build.sourceImage")}
                    </TabsTrigger>
                  </TabsList>
                </Tabs>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <SourceInputField form={form} sourceType={sourceType} t={t} />

        {/* An image application is never built, so the Dockerfile has nothing to apply to. */}
        <DockerfileConfigSection
          form={form}
          hidden={sourceType === "IMAGE"}
          dockerFileType={dockerFileType}
          editorTheme={editorTheme}
          t={t}
        />
      </div>
    </div>
  )
}

function BuildEnvironmentSection({
  form,
  hidden,
  namespace,
  applicationName,
  effectiveActiveTab,
  activeEnvironmentIndex,
  editorTheme,
  onTabChange,
  onEnvironmentsLoaded,
  onLoadingChange,
  t,
}: {
  form: UseFormReturn<ApplicationBuildFormValues>
  hidden: boolean
  namespace?: string
  applicationName?: string
  effectiveActiveTab?: string
  activeEnvironmentIndex: number
  editorTheme: string
  onTabChange: (tab: string) => void
  onEnvironmentsLoaded: (envs: ApplicationEnvironment[]) => void
  onLoadingChange: (loading: boolean) => void
  t: (key: string) => string
}) {
  return (
    <div className={hidden ? "hidden" : "border rounded-lg overflow-hidden"}>
      <div className="flex items-center gap-2 px-4 py-3 bg-muted/50 border-b">
        <Hammer className="size-4 text-muted-foreground" />
        <span className="text-sm font-semibold">{t("apps.build.envConfig")}</span>
      </div>
      <div className="flex flex-col gap-4 p-4">
        <FormField
          control={form.control}
          name="buildImage"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><Box className="size-3.5" />{t("apps.build.buildImage")}</FormLabel>
              <FormControl>
                <Input
                  autoComplete="off"
                  placeholder={t("apps.build.buildImagePlaceholder")}
                  {...field}
                  value={field.value ?? ""}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        {/* Everything below the selector belongs to the environment it shows. */}
        <div className="w-full">
          <ApplicationEnvironmentSelector
            namespace={namespace}
            applicationName={applicationName}
            value={effectiveActiveTab}
            onValueChange={onTabChange}
            onEnvironmentsLoaded={onEnvironmentsLoaded}
            onLoadingChange={onLoadingChange}
            className="w-full"
          />
        </div>

        {activeEnvironmentIndex >= 0 && (
          <>
            <BuildVariablesEditor
              key={activeEnvironmentIndex}
              control={form.control}
              environmentIndex={activeEnvironmentIndex}
            />

            <Label className="flex items-center gap-1">
              <Terminal className="size-3.5" />
              {t("apps.build.buildCommand")}
            </Label>

            <FormField
              control={form.control}
              name={`environmentConfigs.${activeEnvironmentIndex}.buildCommand`}
              render={({ field }) => (
                <FormItem>
                  <FormControl>
                    <CodeEditorBox
                      language="shell"
                      theme={editorTheme}
                      value={field.value ?? ""}
                      onChange={field.onChange}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </>
        )}
      </div>
    </div>
  )
}

export const ApplicationBuildInfo = forwardRef<ApplicationTabHandle, ApplicationBuildInfoProps>(function ApplicationBuildInfo({
  initialBuildConfig,
  applicationName,
  namespace,
  onSaved,
}: ApplicationBuildInfoProps, ref) {
  const form = useForm<ApplicationBuildFormValues>({
    resolver: zodResolver(applicationBuildSchema),
    defaultValues: buildInitialBuildFormValues(initialBuildConfig),
    mode: "onChange",
  })

  const { fields, replace } = useFieldArray({
    control: form.control,
    name: "environmentConfigs",
  })

  const [activeTab, setActiveTab] = useState<string | undefined>(undefined)
  const [isSaving, setIsSaving] = useState(false)
  const [envsLoading, setEnvsLoading] = useState(!!(namespace && applicationName))
  const { t } = useLanguage()
  const sourceType = useWatch({ control: form.control, name: "sourceType" })
  const dockerFileConfig = useWatch({ control: form.control, name: "dockerFileConfig" })
  const dockerFileType = dockerFileConfig?.type || "BUILTIN"

  const reportValidationErrors = useCallback((errors: FieldErrors<ApplicationBuildFormValues>) => {
    const flattened = flattenBuildFormErrors(errors)
    // t() falls back to the key, so the schema's plain English messages pass through untouched.
    const firstMessage = flattened[0]?.message ? t(flattened[0].message) : t("apps.build.validationError")
    const environmentIndexMatch = flattened[0]?.path.match(/^environmentConfigs\.(\d+)(?:\.|$)/)
    const environmentName = environmentIndexMatch
      ? form.getValues(`environmentConfigs.${Number(environmentIndexMatch[1])}.environment`)
      : undefined
    console.error("[ApplicationBuildInfo] validation failed", {
      errors,
      flattened,
      values: form.getValues(),
    })
    if (environmentName) {
      setActiveTab(environmentName)
      toast.error(
        t("apps.build.validationErrorInEnvironment")
          .replace("{environment}", environmentName)
          .replace("{message}", firstMessage)
      )
      return
    }
    toast.error(firstMessage)
  }, [form, t])

  const buildSnapshot = useCallback(
    (values: ApplicationBuildFormValues = form.getValues()) => serializeBuildSnapshot(values),
    [form]
  )

  const handleEnvironmentsLoaded = (envs: ApplicationEnvironment[]) => {
    // Sync form fields with fetched environments
    const newConfigs = mergeEnvironmentBuildConfigs(form.getValues("environmentConfigs") || [], envs)
    replace(newConfigs)
    form.reset({
      ...form.getValues(),
      environmentConfigs: newConfigs,
    })
    captureBaseline()

    // Set active tab if not set
    if (newConfigs.length > 0 && !activeTab) {
      setActiveTab(newConfigs[0].environment)
    }
  }

  const effectiveActiveTab = activeTab ?? fields[0]?.environment

  async function submitForm(data: ApplicationBuildFormValues) {
    if (!applicationName || !namespace) {
      toast.error(t("apps.build.noAppInfo"))
      return false
    }

    setIsSaving(true)
    try {
      const buildConfigPayload = toBuildConfigPayload(data, namespace, applicationName)
      const res = await updateApplicationBuildConfig(namespace, applicationName, buildConfigPayload)
      if (!res.success) {
        toast.error(res.message || t("apps.build.saveError"))
        return false
      }

      toast.success(t("apps.build.saveSuccess"))
      onSaved?.(buildConfigPayload)
      form.reset(trimBuildVariableNames(data))
      return true
    } catch (error) {
      console.error(error)
      toast.error(t("apps.build.saveError"))
      return false
    } finally {
      setIsSaving(false)
    }
  }

  const saveCurrentTab = async () => {
    let success = false
    await form.handleSubmit(
      async (data) => {
        success = await submitForm(data)
      },
      (errors) => {
        reportValidationErrors(errors)
      }
    )()
    return success
  }

  const { captureBaseline, handleSubmit } = useApplicationEditorTab({
    ref,
    form,
    isReady: !envsLoading,
    getSnapshot: buildSnapshot,
    onSave: saveCurrentTab,
    onSubmit: submitForm,
    onInvalid: () => {
      reportValidationErrors(form.formState.errors)
    },
  })

  const { resolvedTheme } = useTheme()
  const editorTheme = resolvedTheme === "dark" ? "vs-dark" : "vs"
  const activeEnvironmentIndex = fields.findIndex((f) => f.environment === effectiveActiveTab)

  return (
    <>
      {envsLoading && <ApplicationEditorTabSkeleton />}
      <div className={envsLoading ? "hidden" : "w-full"}>
        <Form {...form}>
          <form onSubmit={handleSubmit} className="w-full">
            <div className="flex flex-col gap-4">
              <BuildSourceSection
                form={form}
                sourceType={sourceType}
                dockerFileType={dockerFileType}
                editorTheme={editorTheme}
                t={t}
              />

              <BuildEnvironmentSection
                form={form}
                hidden={sourceType === "IMAGE"}
                namespace={namespace}
                applicationName={applicationName}
                effectiveActiveTab={effectiveActiveTab}
                activeEnvironmentIndex={activeEnvironmentIndex}
                editorTheme={editorTheme}
                onTabChange={setActiveTab}
                onEnvironmentsLoaded={handleEnvironmentsLoaded}
                onLoadingChange={setEnvsLoading}
                t={t}
              />

              <div className="flex">
                <Button
                  type="button"
                  disabled={isSaving}
                  onClick={() => {
                    void handleSubmit?.()
                  }}
                >
                  {isSaving ? t("common.saving") : t("common.save")}
                </Button>
              </div>
            </div>
          </form>
        </Form>
      </div>
    </>
  )
})
