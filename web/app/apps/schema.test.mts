import assert from "node:assert/strict"
import { describe, it } from "node:test"
import { applicationBuildSchema, applicationRuntimeSpecSchema } from "./schema"
import {
  BUILD_VARIABLE_ERROR,
  MAX_BUILD_VARIABLE_NAME_LENGTH,
  MAX_BUILD_VARIABLE_VALUE_LENGTH,
  MAX_BUILD_VARIABLES_PER_ENVIRONMENT,
} from "./build-variable-rules"

type BuildVariable = { name: string; value: string }

function gitForm(buildVariables: BuildVariable[], extras: Record<string, unknown> = {}) {
  return {
    sourceType: "GIT" as const,
    repository: "https://example.com/repo.git",
    image: "",
    dockerFileConfig: { type: "BUILTIN" as const, path: "Dockerfile" },
    buildImage: "",
    environmentConfigs: [
      {
        environment: "dev",
        buildCommand: "make",
        buildVariables,
      },
    ],
    ...extras,
  }
}

function issueMessages(result: ReturnType<typeof applicationBuildSchema.safeParse>): string[] {
  if (result.success) {
    return []
  }
  return result.error.issues.map((issue) => issue.message)
}

function issuePaths(result: ReturnType<typeof applicationBuildSchema.safeParse>): string[] {
  if (result.success) {
    return []
  }
  return result.error.issues.map((issue) => issue.path.join("."))
}

describe("applicationBuildSchema build variables", () => {
  it("accepts ordinary names, HTTP_PROXY, and trimmed unique names", () => {
    const result = applicationBuildSchema.safeParse(gitForm([
      { name: " NODE_ENV ", value: "production" },
      { name: "HTTP_PROXY", value: "http://proxy" },
      { name: "path", value: "/usr/bin" },
    ]))
    assert.equal(result.success, true)
  })

  it("rejects names that do not match the shell identifier grammar", () => {
    const result = applicationBuildSchema.safeParse(gitForm([
      { name: "1BAD", value: "x" },
      { name: "HAS-DASH", value: "x" },
    ]))
    assert.equal(result.success, false)
    assert.deepEqual(issueMessages(result), [
      BUILD_VARIABLE_ERROR.nameInvalid,
      BUILD_VARIABLE_ERROR.nameInvalid,
    ])
  })

  it("rejects duplicate names, including names that only differ by surrounding whitespace", () => {
    const duplicate = applicationBuildSchema.safeParse(gitForm([
      { name: "FOO", value: "1" },
      { name: "FOO", value: "2" },
    ]))
    assert.equal(duplicate.success, false)
    assert.equal(issueMessages(duplicate).includes(BUILD_VARIABLE_ERROR.nameDuplicate), true)

    const trimmedDuplicate = applicationBuildSchema.safeParse(gitForm([
      { name: "FOO", value: "1" },
      { name: " FOO ", value: "2" },
    ]))
    assert.equal(trimmedDuplicate.success, false)
    assert.equal(issueMessages(trimmedDuplicate).includes(BUILD_VARIABLE_ERROR.nameDuplicate), true)
  })

  it("rejects reserved names and prefixes, case-sensitively", () => {
    for (const name of ["PATH", "HOME", "SHELL", "ENV", "BASH_ENV", "IFS", "REGISTRY_AUTH_FILE"]) {
      const result = applicationBuildSchema.safeParse(gitForm([{ name, value: "x" }]))
      assert.equal(result.success, false, name)
      assert.deepEqual(issueMessages(result), [BUILD_VARIABLE_ERROR.nameReserved])
    }

    for (const name of ["LD_PRELOAD", "GIT_DIR", "CONTAINERS_CONF", "BUILDAH_FORMAT", "STORAGE_DRIVER"]) {
      const result = applicationBuildSchema.safeParse(gitForm([{ name, value: "x" }]))
      assert.equal(result.success, false, name)
      assert.deepEqual(issueMessages(result), [BUILD_VARIABLE_ERROR.nameReserved])
    }

    const lowercaseReserved = applicationBuildSchema.safeParse(gitForm([{ name: "path", value: "x" }]))
    assert.equal(lowercaseReserved.success, true)
  })

  it("rejects more than 50 variables in one environment", () => {
    const buildVariables = Array.from({ length: MAX_BUILD_VARIABLES_PER_ENVIRONMENT + 1 }, (_, index) => ({
      name: `VAR_${index}`,
      value: "x",
    }))
    const result = applicationBuildSchema.safeParse(gitForm(buildVariables))
    assert.equal(result.success, false)
    assert.equal(issueMessages(result).includes(BUILD_VARIABLE_ERROR.tooMany), true)
    assert.equal(issuePaths(result).includes("environmentConfigs.0.buildVariables"), true)
  })

  it("accepts 50 variables, a 128-character name, and a 4096-character value", () => {
    const buildVariables = Array.from({ length: MAX_BUILD_VARIABLES_PER_ENVIRONMENT }, (_, index) => ({
      name: `VAR_${index}`,
      value: "x",
    }))
    buildVariables[0] = {
      name: `A${"B".repeat(MAX_BUILD_VARIABLE_NAME_LENGTH - 1)}`,
      value: "v".repeat(MAX_BUILD_VARIABLE_VALUE_LENGTH),
    }
    const result = applicationBuildSchema.safeParse(gitForm(buildVariables))
    assert.equal(result.success, true)
  })

  it("rejects a name longer than 128 characters", () => {
    const result = applicationBuildSchema.safeParse(gitForm([
      { name: `A${"B".repeat(MAX_BUILD_VARIABLE_NAME_LENGTH)}`, value: "x" },
    ]))
    assert.equal(result.success, false)
    assert.deepEqual(issueMessages(result), [BUILD_VARIABLE_ERROR.nameTooLong])
  })

  it("rejects a value longer than 4096 characters", () => {
    const result = applicationBuildSchema.safeParse(gitForm([
      { name: "API_URL", value: "v".repeat(MAX_BUILD_VARIABLE_VALUE_LENGTH + 1) },
    ]))
    assert.equal(result.success, false)
    assert.deepEqual(issueMessages(result), [BUILD_VARIABLE_ERROR.valueTooLong])
    assert.deepEqual(issuePaths(result), ["environmentConfigs.0.buildVariables.0.value"])
  })

  it("skips build-variable checks when sourceType is IMAGE", () => {
    const result = applicationBuildSchema.safeParse({
      sourceType: "IMAGE",
      repository: "",
      image: "ghcr.io/org/app",
      dockerFileConfig: { type: "BUILTIN", path: "Dockerfile" },
      buildImage: "",
      environmentConfigs: [
        {
          environment: "dev",
          buildCommand: "",
          buildVariables: [
            { name: "PATH", value: "v".repeat(MAX_BUILD_VARIABLE_VALUE_LENGTH + 1) },
            { name: "1BAD", value: "x" },
          ],
        },
      ],
    })
    assert.equal(result.success, true)
  })
})

describe("applicationRuntimeSpecSchema", () => {
  it("accepts null, undefined, and empty string CPU/memory fields alongside null healthCheck fields", () => {
    const result = applicationRuntimeSpecSchema.safeParse({
      environmentConfigs: [
        {
          environment: "dev",
          replicas: 1,
          cpuRequest: null,
          cpuLimit: null,
          memoryRequest: null,
          memoryLimit: null,
        },
        {
          environment: "staging",
          replicas: null,
          cpuRequest: "",
          cpuLimit: "",
          memoryRequest: "",
          memoryLimit: "",
        },
        {
          environment: "prod",
        },
      ],
      healthCheck: {
        liveness: {
          enabled: null,
          path: null,
          initialDelaySeconds: null,
          periodSeconds: null,
          timeoutSeconds: null,
          failureThreshold: null,
        },
        readiness: null,
      },
    })
    assert.equal(result.success, true)
  })

  it("still enforces probe path rules when a probe is enabled", () => {
    const missingPath = applicationRuntimeSpecSchema.safeParse({
      environmentConfigs: [{ environment: "dev", replicas: 1, cpuRequest: null, memoryLimit: "" }],
      healthCheck: {
        liveness: { enabled: true, path: "" },
      },
    })
    assert.equal(missingPath.success, false)

    const invalidPath = applicationRuntimeSpecSchema.safeParse({
      environmentConfigs: [{ environment: "dev", replicas: 1 }],
      healthCheck: {
        readiness: { enabled: true, path: "healthz" },
      },
    })
    assert.equal(invalidPath.success, false)
  })
})
