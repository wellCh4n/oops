"use client"

import { useState } from "react"
import Link from "next/link"
import { Check, CheckCircle2, Copy, KeyRound } from "lucide-react"
import { Button } from "@/components/ui/button"
import { useLanguage } from "@/contexts/language-context"
import { useDocContext } from "./doc-context"

const DEFAULT_HOST = "https://oops.example.com"

export function McpConnectionCard() {
  const { accessToken, baseUrl, ready } = useDocContext()
  const { t } = useLanguage()
  const [copied, setCopied] = useState(false)

  const endpointUrl = `${baseUrl || DEFAULT_HOST}/mcp`

  async function onCopyEndpoint() {
    try {
      await navigator.clipboard.writeText(endpointUrl)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* ignore */
    }
  }

  return (
    <div className="rounded-md border bg-muted/30 divide-y text-sm">
      <div className="grid grid-cols-[120px_1fr] items-center gap-3 px-3.5 py-2.5">
        <span className="text-xs font-medium text-muted-foreground">
          {t("doc.mcp.connection.endpoint")}
        </span>
        <div className="flex items-center justify-between gap-2 min-w-0">
          <code className="font-mono text-xs break-all">{endpointUrl}</code>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="shrink-0 text-muted-foreground hover:text-foreground"
            onClick={onCopyEndpoint}
            aria-label={t("doc.mcp.connection.copyEndpoint")}
            title={t("doc.mcp.connection.copyEndpoint")}
          >
            {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-[120px_1fr] items-center gap-3 px-3.5 py-2.5">
        <span className="text-xs font-medium text-muted-foreground">
          {t("doc.mcp.connection.transport")}
        </span>
        <span className="font-mono text-xs">{t("doc.mcp.connection.transportValue")}</span>
      </div>

      <div className="grid grid-cols-[120px_1fr] items-center gap-3 px-3.5 py-2.5">
        <span className="text-xs font-medium text-muted-foreground">
          {t("doc.mcp.connection.auth")}
        </span>
        <code className="font-mono text-xs">Authorization: Bearer &lt;access_token&gt;</code>
      </div>

      <div className="px-3.5 py-2.5 bg-background/40">
        {!ready ? (
          <div className="h-4 w-64 rounded-xs bg-muted-foreground/15 animate-pulse" />
        ) : accessToken ? (
          <div className="flex items-center justify-between gap-3 flex-wrap text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              <CheckCircle2 className="size-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" />
              <span>{t("doc.mcp.connection.tokenReady")}</span>
            </span>
            <Link
              href="/settings/profile"
              className="text-primary underline-offset-4 hover:underline cursor-pointer"
            >
              {t("doc.mcp.connection.manageToken")}
            </Link>
          </div>
        ) : (
          <div className="flex items-center justify-between gap-3 flex-wrap text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              <KeyRound className="size-3.5 text-amber-600 dark:text-amber-400 shrink-0" />
              <span>{t("doc.mcp.connection.tokenMissing")}</span>
            </span>
            <Link
              href="/settings/profile"
              className="text-primary underline-offset-4 hover:underline cursor-pointer"
            >
              {t("doc.mcp.connection.generateToken")}
            </Link>
          </div>
        )}
      </div>
    </div>
  )
}
