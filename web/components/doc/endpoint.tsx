"use client"

import { Fragment, useState } from "react"
import { Check, Copy } from "lucide-react"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { useDocContext } from "./doc-context"
import { DocMarkup } from "./doc-markup"
import { useLanguage } from "@/contexts/language-context"

type Method = "GET" | "POST" | "PUT" | "DELETE" | "PATCH" | "WS"

const TOKEN_PLACEHOLDER = "$OOPS_TOKEN"

const methodStyles: Record<Method, string> = {
  GET: "bg-emerald-100 text-emerald-800 dark:bg-emerald-500/20 dark:text-emerald-300",
  POST: "bg-sky-100 text-sky-800 dark:bg-sky-500/20 dark:text-sky-300",
  PUT: "bg-amber-100 text-amber-800 dark:bg-amber-500/20 dark:text-amber-300",
  DELETE: "bg-rose-100 text-rose-800 dark:bg-rose-500/20 dark:text-rose-300",
  PATCH: "bg-violet-100 text-violet-800 dark:bg-violet-500/20 dark:text-violet-300",
  WS: "bg-indigo-100 text-indigo-800 dark:bg-indigo-500/20 dark:text-indigo-300",
}

interface EndpointProps {
  method: Method
  path: string
  summaryKey?: string
}

function buildCurl(method: Method, url: string, token: string): string {
  const hasBody = method === "POST" || method === "PUT" || method === "PATCH"
  const lines = [
    `curl -X ${method} '${url}' \\`,
    `  -H 'Authorization: Bearer ${token}'`,
  ]
  if (hasBody) {
    lines[lines.length - 1] += " \\"
    lines.push("  -H 'Content-Type: application/json' \\")
    lines.push("  -d '<request-body>'")
  }
  return lines.join("\n")
}

export function Endpoint({ method, path, summaryKey }: EndpointProps) {
  const { accessToken, baseUrl, ready } = useDocContext()
  const { t } = useLanguage()
  const [copied, setCopied] = useState(false)
  const pendingToken = !ready
  const token = accessToken ?? TOKEN_PLACEHOLDER
  const url = `${baseUrl}${path}`
  const curlTemplate = buildCurl(method, url, TOKEN_PLACEHOLDER)
  const curl = buildCurl(method, url, token)

  async function onCopy() {
    if (pendingToken) return
    try {
      await navigator.clipboard.writeText(curl)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* ignore */
    }
  }

  return (
    <div className="rounded-md border bg-muted/30 p-3 space-y-2">
      <div className="flex items-center gap-2 flex-wrap">
        <span
          className={cn(
            "inline-flex items-center justify-center rounded-sm px-2 py-0.5 text-xs font-semibold font-mono",
            methodStyles[method]
          )}
        >
          {method}
        </span>
        <code className="font-mono text-sm break-all">{path}</code>
      </div>
      {summaryKey && (
        <div className="text-sm text-muted-foreground">
          <DocMarkup text={t(summaryKey)} />
        </div>
      )}
      {method !== "WS" && (
      <div className="relative">
        <pre className="overflow-x-auto rounded-md border bg-background/60 p-2 pr-9 text-[11px] leading-relaxed font-mono [font-variant-ligatures:none] [font-feature-settings:'liga'_0,'clig'_0,'calt'_0]">
          <code>
            {pendingToken
              ? curlTemplate.split(TOKEN_PLACEHOLDER).map((segment, index, segments) => (
                  <Fragment key={index}>
                    {segment}
                    {index < segments.length - 1 && (
                      <span
                        aria-hidden="true"
                        className="inline-block h-3 w-28 align-middle rounded-xs bg-muted-foreground/20 animate-pulse"
                      />
                    )}
                  </Fragment>
                ))
              : curl}
          </code>
        </pre>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="absolute right-1 top-1 size-6 text-muted-foreground hover:text-foreground"
          onClick={onCopy}
          disabled={pendingToken}
          aria-label={t("doc.copyCurl")}
        >
          {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </Button>
      </div>
      )}
    </div>
  )
}
