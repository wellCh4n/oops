"use client"

import { forwardRef, useCallback, useEffect, useEffectEvent, useMemo, useRef, useState } from "react"
import { useForm, type UseFormReturn } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { toast } from "sonner"
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { ApplicationBasicFormValues, getApplicationBasicSchema } from "../schema"
import { Application, Environment, ApplicationEnvironment } from "@/lib/api/types"
import { updateApplication, getApplicationEnvironments } from "@/lib/api/applications"
import { fetchNamespaces } from "@/lib/api/namespaces"
import { fetchEnvironments } from "@/lib/api/environments"
import { fetchUsers, User } from "@/lib/api/users"
import { AppWindow, Layers, AlignLeft, Server, Check, User as UserIcon, LayoutGrid, Users as UsersIcon } from "lucide-react"
import { AppIconPicker } from "@/components/ui/app-icon-picker"
import { AppIdentityMark } from "@/components/app-identity-mark"
import { cn } from "@/lib/utils"
import { useLanguage } from "@/contexts/language-context"
import { ApplicationTabHandle } from "./application-tab-handle"
import { useApplicationEditorTab } from "./use-application-editor-tab"
import { ApplicationEditorTabSkeleton } from "./application-editor-skeleton"
import { MultiSelectWithSearch } from "@/components/ui/multi-select-with-search"
import { SelectWithSearch } from "@/components/ui/select-with-search"

interface ApplicationBasicInfoProps {
  initialData?: Application
  onSaved?: (application: Application) => void
}

function buildBasicDefaultValues(initialData?: Application): ApplicationBasicFormValues {
  if (!initialData) {
    return {
      name: "",
      namespace: "",
      description: "",
      icon: "",
      owner: "",
      collaborators: [],
    }
  }
  return {
    id: initialData.id,
    name: initialData.name,
    namespace: initialData.namespace,
    description: initialData.description,
    icon: initialData.icon ?? "",
    owner: initialData.owner ?? "",
    collaborators: initialData.collaborators ?? [],
  }
}

function serializeBasicSnapshot(values: ApplicationBasicFormValues, envNames: string[]): string {
  return JSON.stringify({
    values: {
      ...values,
      owner: values.owner ?? "",
      // Clearing the picker yields undefined while the baseline holds "" — collapse
      // both so an untouched form is not reported as dirty.
      icon: values.icon ?? "",
      collaborators: (values.collaborators ?? []).toSorted(),
    },
    selectedEnvNames: envNames.toSorted(),
  })
}

function BasicAppInfoSection({
  form,
  initialData,
  namespaces,
  users,
  t,
}: {
  form: UseFormReturn<ApplicationBasicFormValues>
  initialData?: Application
  namespaces: string[]
  users: User[]
  t: (key: string) => string
}) {
  const ownerId = form.watch("owner")
  const ownerOptions = useMemo(() => [
    { value: "__none__", label: t("common.unassigned") },
    ...users.map((user) => ({
      value: user.id,
      label: `${user.username} (${user.id})`,
    })),
  ], [t, users])

  const collaboratorOptions = useMemo(
    () =>
      users.reduce<{ value: string; label: string }[]>((acc, user) => {
        if (user.id !== ownerId) acc.push({ value: user.id, label: `${user.username} (${user.id})` })
        return acc
      }, []),
    [ownerId, users]
  )

  return (
    <div className="border rounded-lg overflow-hidden">
      <div className="flex items-center gap-2 px-4 py-3 bg-muted/50 border-b">
        <LayoutGrid className="size-4 text-muted-foreground" />
        <span className="text-sm font-semibold">{t("apps.basic.appInfoSection")}</span>
      </div>
      <div className="flex flex-col gap-4 p-4">
        {/* The icon picker rides inside the name field rather than carrying its own
            label — it is an adornment on the app's identity, not a separate question. */}
        <FormField
          control={form.control}
          name="name"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><AppWindow className="size-3.5" />{t("common.appName")}</FormLabel>
              <div className="flex items-center gap-2">
                <FormField
                  control={form.control}
                  name="icon"
                  render={({ field: iconField }) => (
                    <AppIconPicker
                      value={iconField.value}
                      onValueChange={iconField.onChange}
                      fallback={<AppIdentityMark seed={{ ...form.getValues(), icon: undefined }} />}
                    />
                  )}
                />
                <FormControl>
                  <Input autoComplete="off" placeholder={t("apps.basic.namePlaceholder")} {...field} disabled={!!initialData} />
                </FormControl>
              </div>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="namespace"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><Layers className="size-3.5" />{t("common.namespace")}</FormLabel>
              <Select onValueChange={field.onChange} defaultValue={field.value} value={field.value} disabled={!!initialData}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue placeholder={t("apps.basic.nsPlaceholder")} />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  {namespaces.map((ns) => (
                    <SelectItem key={ns} value={ns}>
                      {ns}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="owner"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><UserIcon className="size-3.5" />{t("common.owner")}</FormLabel>
              <FormControl>
                <SelectWithSearch
                  value={field.value || "__none__"}
                  onValueChange={(value) => field.onChange(value === "__none__" ? "" : value)}
                  options={ownerOptions}
                  placeholder={t("common.selectOwner")}
                  searchPlaceholder={t("common.searchCollaborators")}
                  emptyText={t("common.noUsersFound")}
                  className="w-full"
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="collaborators"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><UsersIcon className="size-3.5" />{t("common.collaborators")}</FormLabel>
              <FormControl>
                <MultiSelectWithSearch
                  values={field.value ?? []}
                  onValuesChange={field.onChange}
                  options={collaboratorOptions}
                  placeholder={t("common.selectCollaborators")}
                  searchPlaceholder={t("common.searchCollaborators")}
                  emptyText={t("common.noUsersFound")}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="description"
          render={({ field }) => (
            <FormItem>
              <FormLabel className="flex items-center gap-1"><AlignLeft className="size-3.5" />{t("common.description")}</FormLabel>
              <FormControl>
                <Textarea autoComplete="off" placeholder={t("apps.basic.descPlaceholder")} {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </div>
  )
}

function BasicEnvironmentsSection({
  environments,
  selectedEnvSet,
  bindingsLoaded,
  retryingBindings,
  onToggleEnv,
  onRetryBindings,
  t,
}: {
  environments: Environment[]
  selectedEnvSet: Set<string>
  bindingsLoaded: boolean
  retryingBindings: boolean
  onToggleEnv: (envName: string) => void
  onRetryBindings: () => void
  t: (key: string) => string
}) {
  return (
    <div className="border rounded-lg overflow-hidden">
      <div className="flex items-center gap-2 px-4 py-3 bg-muted/50 border-b">
        <Server className="size-4 text-muted-foreground" />
        <span className="text-sm font-semibold">{t("apps.basic.envInfoSection")}</span>
      </div>
      {!bindingsLoaded ? (
        <div className="flex items-center justify-between gap-3 p-4 text-sm text-muted-foreground">
          <span>{t("apps.basic.fetchError")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={retryingBindings}
            onClick={onRetryBindings}
          >
            {retryingBindings ? t("common.loading") : t("common.refresh")}
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap gap-3 p-4">
          {environments.map((env) => {
            const selected = selectedEnvSet.has(env.name)
            return (
              <div
                key={env.id}
                role="button"
                tabIndex={0}
                onClick={() => onToggleEnv(env.name)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault()
                    onToggleEnv(env.name)
                  }
                }}
                className={cn(
                  "rounded-lg border p-3 flex items-center justify-between cursor-pointer transition-colors select-none gap-3 min-w-[12rem]",
                  selected
                    ? "border-primary bg-primary/5 text-primary"
                    : "border-border hover:bg-accent/50"
                )}
              >
                <span className="text-sm font-medium">{env.name}</span>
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
      )}
    </div>
  )
}

export const ApplicationBasicInfo = forwardRef<ApplicationTabHandle, ApplicationBasicInfoProps>(function ApplicationBasicInfo({
  initialData,
  onSaved,
}: ApplicationBasicInfoProps, ref) {
  const [namespaces, setNamespaces] = useState<string[]>([])
  const [environments, setEnvironments] = useState<Environment[]>([])
  const [selectedEnvNames, setSelectedEnvNames] = useState<string[]>([])
  const [envBindingsLoaded, setEnvBindingsLoaded] = useState(!initialData)
  const [retryingBindings, setRetryingBindings] = useState(false)
  const baselineProfileRef = useRef<ApplicationBasicFormValues | null>(null)
  const recaptureBaselineAfterRetryRef = useRef(false)
  const selectedEnvSet = useMemo(() => new Set(selectedEnvNames), [selectedEnvNames])
  const [users, setUsers] = useState<User[]>([])
  const [loading, setLoading] = useState(true)
  const { t } = useLanguage()
  const initialNamespace = initialData?.namespace
  const initialName = initialData?.name

  const notifyFetchError = useEffectEvent(() => {
    toast.error(t("apps.basic.fetchError"))
  })

  useEffect(() => {
    let cancelled = false
    const loadData = async () => {
      try {
        const [nsResult, envResult, userResult, appEnvsResult] = await Promise.allSettled([
          fetchNamespaces(),
          fetchEnvironments(),
          fetchUsers(),
          initialNamespace && initialName
            ? getApplicationEnvironments(initialNamespace, initialName)
            : Promise.resolve(null),
        ])
        if (cancelled) return

        let anyFailed = false
        if (nsResult.status === "fulfilled" && nsResult.value.success && Array.isArray(nsResult.value.data)) {
          setNamespaces(nsResult.value.data.map((ns) => ns.name))
        } else {
          anyFailed = true
        }
        if (envResult.status === "fulfilled" && envResult.value.success && Array.isArray(envResult.value.data)) {
          setEnvironments(envResult.value.data)
        } else {
          anyFailed = true
        }
        if (userResult.status === "fulfilled" && Array.isArray(userResult.value)) {
          setUsers(userResult.value)
        } else {
          anyFailed = true
        }
        if (appEnvsResult.status === "fulfilled") {
          if (appEnvsResult.value === null) {
            setEnvBindingsLoaded(true)
          } else if (appEnvsResult.value.success && Array.isArray(appEnvsResult.value.data)) {
            setSelectedEnvNames(appEnvsResult.value.data.map((e) => e.environment))
            setEnvBindingsLoaded(true)
          } else {
            anyFailed = true
            setEnvBindingsLoaded(false)
          }
        } else {
          anyFailed = true
          setEnvBindingsLoaded(false)
        }

        if (anyFailed) {
          notifyFetchError()
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }
    loadData()
    return () => {
      cancelled = true
    }
  }, [initialNamespace, initialName])

  const form = useForm<ApplicationBasicFormValues>({
    resolver: zodResolver(getApplicationBasicSchema(t)),
    defaultValues: buildBasicDefaultValues(initialData),
    mode: "onChange",
  })

  const { isSubmitting } = form.formState

  const buildSnapshot = useCallback(
    (values: ApplicationBasicFormValues = form.getValues(), envNames: string[] = selectedEnvNames) =>
      serializeBasicSnapshot(values, envNames),
    [form, selectedEnvNames]
  )

  const toggleEnv = (envName: string) => {
    if (!envBindingsLoaded) return
    setSelectedEnvNames((prev) =>
      prev.includes(envName)
        ? prev.filter((n) => n !== envName)
        : [...prev, envName]
    )
  }

  const retryLoadBindings = async () => {
    if (!initialData || retryingBindings) return
    setRetryingBindings(true)
    try {
      const [appEnvsRes, envRes] = await Promise.all([
        getApplicationEnvironments(initialData.namespace, initialData.name),
        environments.length === 0 ? fetchEnvironments() : Promise.resolve(null),
      ])
      if (!appEnvsRes.success || !Array.isArray(appEnvsRes.data)) {
        toast.error(t("apps.basic.fetchError"))
        return
      }
      if (envRes) {
        if (!envRes.success || !Array.isArray(envRes.data)) {
          toast.error(t("apps.basic.fetchError"))
          return
        }
        setEnvironments(envRes.data)
      }
      const loadedNames = appEnvsRes.data.map((e) => e.environment)
      const baselineProfile = baselineProfileRef.current ?? buildBasicDefaultValues(initialData)
      const profileUnchanged =
        serializeBasicSnapshot(form.getValues(), []) ===
        serializeBasicSnapshot(baselineProfile, [])
      setSelectedEnvNames(loadedNames)
      recaptureBaselineAfterRetryRef.current = profileUnchanged
      setEnvBindingsLoaded(true)
    } catch {
      toast.error(t("apps.basic.fetchError"))
    } finally {
      setRetryingBindings(false)
    }
  }

  async function submitForm(data: ApplicationBasicFormValues) {
    try {
      // The profile and the environment bindings are one form, so they go in one request.
      // Omit `environments` when bindings failed to load so saving profile edits never wipes them.
      const environmentsPayload: ApplicationEnvironment[] | undefined = envBindingsLoaded
        ? selectedEnvNames.map((envName) => ({
            namespace: data.namespace,
            applicationName: data.name,
            environment: envName,
          }))
        : undefined
      const res = await updateApplication({
        ...data,
        workspaceId: data.namespace,
        ...(environmentsPayload !== undefined ? { environments: environmentsPayload } : {}),
      })
      if (!res.success) {
        toast.error(res.message || t("apps.basic.updateError"))
        return false
      }

      baselineProfileRef.current = data
      toast.success(t("apps.basic.updateSuccess"))
      if (initialData) {
        onSaved?.({
          ...initialData,
          ...data,
        })
      }
      form.reset(data)
      return true
    } catch (error) {
      console.error(error)
      toast.error(t("apps.basic.updateError"))
      return false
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
    isReady: !loading,
    getSnapshot: buildSnapshot,
    onSave: saveCurrentTab,
    onSubmit: submitForm,
    initializeBaselineWhenReady: true,
  })

  useEffect(() => {
    if (envBindingsLoaded && recaptureBaselineAfterRetryRef.current) {
      recaptureBaselineAfterRetryRef.current = false
      captureBaseline()
    }
  }, [captureBaseline, envBindingsLoaded])

  if (loading) {
    return <ApplicationEditorTabSkeleton />
  }

  return (
    <Form {...form}>
      <form onSubmit={handleSubmit} className="flex w-full flex-col gap-4">
        <BasicAppInfoSection
          form={form}
          initialData={initialData}
          namespaces={namespaces}
          users={users}
          t={t}
        />

        {initialData && (
          <BasicEnvironmentsSection
            environments={environments}
            selectedEnvSet={selectedEnvSet}
            bindingsLoaded={envBindingsLoaded}
            retryingBindings={retryingBindings}
            onToggleEnv={toggleEnv}
            onRetryBindings={retryLoadBindings}
            t={t}
          />
        )}

        <div className="flex">
          <Button type="submit" disabled={isSubmitting}>
            {isSubmitting ? t("common.saving") : t("common.save")}
          </Button>
        </div>
      </form>
    </Form>
  )
})
