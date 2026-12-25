// Mirrors ApplicationBuildConfigPolicy: names follow the shell identifier grammar so they
// work both as compile-step environment variables and as Dockerfile ARGs.
export const MAX_BUILD_VARIABLES_PER_ENVIRONMENT = 50
export const MAX_BUILD_VARIABLE_NAME_LENGTH = 128
export const MAX_BUILD_VARIABLE_VALUE_LENGTH = 4096
export const BUILD_VARIABLE_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/

export const RESERVED_BUILD_VARIABLE_NAMES = new Set([
  "PATH",
  "HOME",
  "SHELL",
  "ENV",
  "BASH_ENV",
  "IFS",
  "REGISTRY_AUTH_FILE",
])

export const RESERVED_BUILD_VARIABLE_PREFIXES = [
  "LD_",
  "GIT_",
  "CONTAINERS_",
  "BUILDAH_",
  "STORAGE_",
] as const

export const BUILD_VARIABLE_ERROR = {
  nameInvalid: "apps.build.variableNameInvalid",
  nameDuplicate: "apps.build.variableNameDuplicate",
  nameTooLong: "apps.build.variableNameTooLong",
  nameReserved: "apps.build.variableNameReserved",
  valueTooLong: "apps.build.variableValueTooLong",
  tooMany: "apps.build.variableTooMany",
} as const

export function isReservedBuildVariableName(name: string): boolean {
  if (RESERVED_BUILD_VARIABLE_NAMES.has(name)) {
    return true
  }
  return RESERVED_BUILD_VARIABLE_PREFIXES.some((prefix) => name.startsWith(prefix))
}
