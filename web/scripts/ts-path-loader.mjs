import { existsSync } from "node:fs"
import { dirname, resolve as resolvePath } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"

const webRoot = resolvePath(dirname(fileURLToPath(import.meta.url)), "..")

function resolveExisting(basePath) {
  const candidates = [
    basePath,
    `${basePath}.ts`,
    `${basePath}.tsx`,
    `${basePath}.js`,
    `${basePath}.mjs`,
    resolvePath(basePath, "index.ts"),
    resolvePath(basePath, "index.tsx"),
  ]
  return candidates.find((candidate) => existsSync(candidate))
}

export async function resolve(specifier, context, nextResolve) {
  if (specifier.startsWith("@/")) {
    const resolved = resolveExisting(resolvePath(webRoot, specifier.slice(2)))
    if (resolved) {
      return { url: pathToFileURL(resolved).href, shortCircuit: true }
    }
  }

  if ((specifier.startsWith("./") || specifier.startsWith("../")) && context.parentURL) {
    const hasExtension = /\.[cm]?[jt]sx?$/.test(specifier)
    if (!hasExtension) {
      const parentDirectory = dirname(fileURLToPath(context.parentURL))
      const resolved = resolveExisting(resolvePath(parentDirectory, specifier))
      if (resolved) {
        return { url: pathToFileURL(resolved).href, shortCircuit: true }
      }
    }
  }

  return nextResolve(specifier, context)
}
