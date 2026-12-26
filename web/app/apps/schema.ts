import { z } from "zod"
import { NAME_MAX_LENGTH, NAME_REGEX } from "@/lib/utils"
import {
  BUILD_VARIABLE_ERROR,
  BUILD_VARIABLE_NAME_PATTERN,
  MAX_BUILD_VARIABLE_NAME_LENGTH,
  MAX_BUILD_VARIABLE_VALUE_LENGTH,
  MAX_BUILD_VARIABLES_PER_ENVIRONMENT,
  isReservedBuildVariableName,
} from "./build-variable-rules"

export const getApplicationBasicSchema = (t?: (key: string) => string) => z.object({
  id: z.string().optional(),
  name: z.string()
    .min(1, t?.("validation.required") || "Name is required")
    .max(NAME_MAX_LENGTH, t?.("validation.nameMaxLength") || `Name must be at most ${NAME_MAX_LENGTH} characters`)
    .regex(NAME_REGEX, t?.("validation.nameInvalid") || "Name can only contain lowercase letters, numbers, and hyphens, and must start and end with a letter or number"),
  namespace: z.string().min(1, t?.("validation.required") || "Namespace is required"),
  description: z.string().optional(),
  icon: z.string().optional(),
  owner: z.string().optional(),
  collaborators: z.array(z.string()).optional(),
})

export const getCreateApplicationSchema = (t?: (key: string) => string) => z.object({
  name: z.string()
    .min(1, t?.("validation.required") || "Name is required")
    .max(NAME_MAX_LENGTH, t?.("validation.nameMaxLength") || `Name must be at most ${NAME_MAX_LENGTH} characters`)
    .regex(NAME_REGEX, t?.("validation.nameInvalid") || "Name can only contain lowercase letters, numbers, and hyphens, and must start and end with a letter or number"),
  namespace: z.string().min(1, t?.("validation.required") || "Namespace is required"),
  description: z.string().optional(),
  icon: z.string().optional(),
})

// This schema is built once, outside any component, so it cannot call t(). These messages are
// translation keys instead; whoever shows them passes them through t(), which leaves the plain
// English messages of the other rules untouched because it falls back to the key.

export const applicationBuildSchema = z.object({
  sourceType: z.enum(["GIT", "ZIP", "IMAGE"]),
  repository: z.string().nullish(),
  image: z.string().nullish(),
  dockerFileConfig: z.object({
    type: z.enum(["BUILTIN", "USER"]),
    path: z.string().nullish(),
    content: z.string().nullish(),
  }).nullish(),
  buildImage: z.string().nullish(),
  environmentConfigs: z.array(z.object({
    environment: z.string(),
    buildCommand: z.string().nullish(),
    buildVariables: z.array(z.object({
      name: z.string(),
      value: z.string(),
    })),
  })),
}).superRefine((value, ctx) => {
  // The name has to work both as a shell environment variable and as a Dockerfile ARG. An IMAGE
  // application hides the whole section and saves none of it, so a half-typed row left behind
  // there must not block the save.
  const checkedConfigs = value.sourceType === "IMAGE" ? [] : value.environmentConfigs
  checkedConfigs.forEach((config, configIndex) => {
    const seen = new Set<string>()
    config.buildVariables.forEach((variable, variableIndex) => {
      const name = variable.name.trim()
      const namePath = ["environmentConfigs", configIndex, "buildVariables", variableIndex, "name"]
      const valuePath = ["environmentConfigs", configIndex, "buildVariables", variableIndex, "value"]
      // Same order as ApplicationBuildConfigPolicy.normalizeBuildVariables: length, grammar,
      // reserved names, then uniqueness of the trimmed name. Checks stay case-sensitive.
      if (name.length > MAX_BUILD_VARIABLE_NAME_LENGTH) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: namePath, message: BUILD_VARIABLE_ERROR.nameTooLong })
      } else if (!BUILD_VARIABLE_NAME_PATTERN.test(name)) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: namePath, message: BUILD_VARIABLE_ERROR.nameInvalid })
      } else if (isReservedBuildVariableName(name)) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: namePath, message: BUILD_VARIABLE_ERROR.nameReserved })
      } else if (seen.has(name)) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: namePath, message: BUILD_VARIABLE_ERROR.nameDuplicate })
      } else {
        seen.add(name)
      }
      if (variable.value.length > MAX_BUILD_VARIABLE_VALUE_LENGTH) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: valuePath, message: BUILD_VARIABLE_ERROR.valueTooLong })
      }
    })
    if (config.buildVariables.length > MAX_BUILD_VARIABLES_PER_ENVIRONMENT) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["environmentConfigs", configIndex, "buildVariables"],
        message: BUILD_VARIABLE_ERROR.tooMany,
      })
    }
  })
  if (value.sourceType === "GIT" && !value.repository?.trim()) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["repository"], message: "Repository is required" })
  }
  if (value.sourceType === "IMAGE") {
    // The image has its own field, so switching source keeps both values. The tag is chosen when
    // publishing, and a registry port before the first "/" is not a tag.
    const image = value.image?.trim() ?? ""
    const lastSegment = image.slice(image.lastIndexOf("/") + 1)
    if (!image) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["image"], message: "Image is required" })
    } else if (/\s/.test(image) || !lastSegment || /[:@]/.test(lastSegment)) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["image"], message: "Image must not include a tag or digest" })
    }
  }
  if (value.sourceType !== "IMAGE" && value.dockerFileConfig?.type === "USER" && !value.dockerFileConfig?.content?.trim()) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["dockerFileConfig", "content"], message: "Dockerfile content is required" })
  }
})

// Unset runtime-spec fields come back from the API as null rather than being omitted (e.g. after
// StatefulSet reverse-sync when no CPU/memory request or limit is configured on the cluster, or
// via API/MCP). Accept null as well as undefined so leaving resource fields empty never blocks saving.
export const applicationRuntimeSpecSchema = z.object({
  environmentConfigs: z.array(z.object({
    environment: z.string(),
    replicas: z.number().int().min(0).nullish(),
    cpuRequest: z.string().nullish(),
    cpuLimit: z.string().nullish(),
    memoryRequest: z.string().nullish(),
    memoryLimit: z.string().nullish(),
  })),
  healthCheck: z.object({
    liveness: z.object({
      enabled: z.boolean().nullish(),
      path: z.string().nullish(),
      initialDelaySeconds: z.number().int().min(0).nullish(),
      periodSeconds: z.number().int().min(1).nullish(),
      timeoutSeconds: z.number().int().min(1).nullish(),
      failureThreshold: z.number().int().min(1).nullish(),
    }).nullish(),
    readiness: z.object({
      enabled: z.boolean().nullish(),
      path: z.string().nullish(),
      initialDelaySeconds: z.number().int().min(0).nullish(),
      periodSeconds: z.number().int().min(1).nullish(),
      timeoutSeconds: z.number().int().min(1).nullish(),
      failureThreshold: z.number().int().min(1).nullish(),
    }).nullish(),
  }).nullish(),
}).superRefine((value, ctx) => {
  for (const probeName of ["liveness", "readiness"] as const) {
    const probe = value.healthCheck?.[probeName]
    if (probe?.enabled && !probe.path?.trim()) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["healthCheck", probeName, "path"], message: "Path is required" })
    }
    if (probe?.path && !probe.path.startsWith("/")) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["healthCheck", probeName, "path"], message: "Path must start with /" })
    }
  }
})

export const applicationConfigSchema = z.object({
  configMaps: z.array(z.object({
    key: z.string().min(1, "Key is required"),
    value: z.string().min(1, "Value is required"),
    secret: z.boolean().optional(),
    // Form-only flag: the backend derives "mounted" from a non-blank mountPath, but the UI needs an explicit
    // toggle so a freshly-checked item with an empty path stays distinguishable from an env-only item.
    mounted: z.boolean().optional(),
    // The API returns null for env items, so accept null/undefined as well as string.
    mountPath: z.string().nullish(),
    // Optional UI metadata: display group and free-text note. The API returns null when unset.
    group: z.string().nullish(),
    comment: z.string().nullish(),
  }).superRefine((item, ctx) => {
    if (item.mounted) {
      if (!item.mountPath || !item.mountPath.trim()) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["mountPath"], message: "Mount path is required" })
      } else if (!item.mountPath.startsWith("/")) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: ["mountPath"], message: "Mount path must start with /" })
      }
    }
  })),
})

// A config saved before one of these fields existed carries no entry for it in the stored JSON blob,
// and the API returns those as null rather than omitting them — accept null as well as undefined, or
// every such config fails validation and the tab can never be saved again.
export const applicationExpertConfigSchema = z.object({
  environmentConfigs: z.array(z.object({
    environment: z.string(),
    serviceAccountName: z.string().nullish(),
    priority: z.string().nullish(),
    scheduledRestartEnabled: z.boolean().nullish(),
    scheduledRestartCron: z.string().nullish(),
    nodeNames: z.array(z.string()).nullish(),
  })),
})

export const applicationServiceSchema = z.object({
  port: z.string(),
  internalPorts: z.array(z.string()),
  environmentConfigs: z.array(z.object({
    environment: z.string(),
    hosts: z.array(z.object({
      host: z.string(),
      https: z.boolean(),
      basicAuthEnabled: z.boolean(),
      basicAuthUsername: z.string(),
      basicAuthPassword: z.string(),
      basicAuthPasswordSet: z.boolean(),
    })),
  })),
})

export type ApplicationBasicFormValues = z.infer<ReturnType<typeof getApplicationBasicSchema>>
export type CreateApplicationFormValues = z.infer<ReturnType<typeof getCreateApplicationSchema>>
export type ApplicationBuildFormValues = z.infer<typeof applicationBuildSchema>
export type ApplicationRuntimeSpecFormValues = z.infer<typeof applicationRuntimeSpecSchema>
export type ApplicationConfigFormValues = z.infer<typeof applicationConfigSchema>
export type ApplicationExpertConfigFormValues = z.infer<typeof applicationExpertConfigSchema>
export type ApplicationServiceFormValues = z.infer<typeof applicationServiceSchema>
