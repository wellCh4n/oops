"use client"

import { Fragment, useState } from "react"
import { Check, Copy } from "lucide-react"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { useLanguage } from "@/contexts/language-context"
import { useDocContext } from "./doc-context"

interface CodeBlockProps {
  children: string
  language?: string
  className?: string
}

const HOST_PLACEHOLDER = "https://oops.example.com"
const WS_HOST_PLACEHOLDER = "ws://oops.example.com"
const TOKEN_PLACEHOLDER = "$OOPS_TOKEN"

export function CodeBlock({ children, language, className }: CodeBlockProps) {
  const { accessToken, baseUrl, ready } = useDocContext()
  const { t } = useLanguage()
  const [copied, setCopied] = useState(false)

  const hasTokenPlaceholder = children.includes(TOKEN_PLACEHOLDER)
  const pendingToken = hasTokenPlaceholder && !ready
  const wsBaseUrl = baseUrl ? baseUrl.replace(/^http/, "ws") : WS_HOST_PLACEHOLDER
  const withHost = children
    .replaceAll(HOST_PLACEHOLDER, baseUrl || HOST_PLACEHOLDER)
    .replaceAll(WS_HOST_PLACEHOLDER, wsBaseUrl)
  const rendered = withHost.replaceAll(TOKEN_PLACEHOLDER, accessToken ?? TOKEN_PLACEHOLDER)

  async function onCopy() {
    if (pendingToken) return
    try {
      await navigator.clipboard.writeText(rendered)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* ignore */
    }
  }

  return (
    <div className={cn("relative", className)}>
      <div className="absolute right-1.5 top-1.5 flex items-center gap-1">
        {language && (
          <span className="px-1 text-[10px] font-mono uppercase text-muted-foreground select-none">
            {language}
          </span>
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          className="text-muted-foreground hover:text-foreground"
          onClick={onCopy}
          disabled={pendingToken}
          aria-label={t("doc.copyCode")}
          title={t("doc.copyCode")}
        >
          {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </Button>
      </div>
      <pre className="overflow-x-auto rounded-md border bg-muted/40 p-3 pr-20 text-xs leading-relaxed [font-variant-ligatures:none] [font-feature-settings:'liga'_0,'clig'_0,'calt'_0]">
        <code className="font-mono">
          {pendingToken
            ? withHost.split(TOKEN_PLACEHOLDER).map((segment, index, segments) => (
                <Fragment key={index}>
                  {segment}
                  {index < segments.length - 1 && (
                    <span
                      aria-hidden="true"
                      className="inline-block h-3.5 w-32 align-middle rounded-xs bg-muted-foreground/20 animate-pulse"
                    />
                  )}
                </Fragment>
              ))
            : rendered}
        </code>
      </pre>
    </div>
  )
}

export function InlineCode({ children }: { children: string }) {
  return (
    <code className="rounded-sm bg-muted px-1 py-0.5 font-mono text-xs">{children}</code>
  )
}
