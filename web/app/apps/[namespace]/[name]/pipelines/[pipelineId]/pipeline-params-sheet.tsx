"use client"

import { FileArchive, GitBranch, Package, SlidersHorizontal, Variable } from "lucide-react"
import { Pipeline } from "@/lib/api/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Copyable } from "@/components/ui/copyable"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import { useLanguage } from "@/contexts/language-context"
import { zipSourceLabel } from "@/lib/zip-source-label"

function resolvePublishSourceInfo(pipeline: Pipeline) {
  const publishConfig = pipeline.publishConfig
  const gitBranch = publishConfig?.type === "GIT" ? publishConfig.branch?.trim() || null : null
  const gitRepository = publishConfig?.type === "GIT" ? publishConfig.repository?.trim() || null : null
  const imageRef = publishConfig?.type === "IMAGE"
    ? (publishConfig.repository && publishConfig.tag
      ? `${publishConfig.repository}:${publishConfig.tag}`
      : publishConfig.tag || publishConfig.repository || null)
    : null
  const zipSource = publishConfig?.type === "ZIP"
    ? (publishConfig.objectKey?.trim() || publishConfig.url?.trim() || null)
    : null
  const zipLabel = zipSource ? zipSourceLabel(zipSource) : null
  return { gitBranch, gitRepository, imageRef, zipSource, zipLabel }
}

function ParamsSourceSection({
  pipeline,
  isRollback,
  deployModeLabel,
  rolloutStrategyLabel,
}: {
  pipeline: Pipeline
  isRollback: boolean
  deployModeLabel: string | null
  rolloutStrategyLabel: string | null
}) {
  const { t } = useLanguage()
  const { gitBranch, gitRepository, imageRef, zipSource, zipLabel } = resolvePublishSourceInfo(pipeline)

  return (
    <div className="flex flex-col gap-2.5">
      <h4 className="text-xs font-semibold text-muted-foreground">
        {t("apps.pipeline.params.sourceSection")}
      </h4>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2.5 text-sm">
        {pipeline.publishType && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.publishType")}</dt>
            <dd className="min-w-0">
              <Badge variant="outline" className="font-mono">{pipeline.publishType}</Badge>
            </dd>
          </>
        )}
        {gitBranch && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.branch")}</dt>
            <dd className="min-w-0 font-mono flex items-center gap-1.5">
              <GitBranch className="size-3.5 shrink-0 text-muted-foreground" />
              <Copyable value={gitBranch} maxLength={Infinity} className="break-all" />
            </dd>
          </>
        )}
        {gitRepository && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.repository")}</dt>
            <dd className="min-w-0 font-mono">
              <Copyable value={gitRepository} maxLength={Infinity} className="break-all" />
            </dd>
          </>
        )}
        {imageRef && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.image")}</dt>
            <dd className="min-w-0 font-mono flex items-center gap-1.5">
              <Package className="size-3.5 shrink-0 text-muted-foreground" />
              <Copyable value={imageRef} maxLength={Infinity} className="break-all" />
            </dd>
          </>
        )}
        {zipSource && zipLabel && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.sourceZip")}</dt>
            <dd className="min-w-0 flex flex-col gap-1 font-mono">
              <span className="flex items-center gap-1.5">
                <FileArchive className="size-3.5 shrink-0 text-muted-foreground" />
                <Copyable value={zipLabel} copyValue={zipSource} maxLength={Infinity} className="break-all" />
              </span>
              {zipLabel !== zipSource && (
                <span className="text-xs text-muted-foreground break-all">{zipSource}</span>
              )}
            </dd>
          </>
        )}
        {deployModeLabel && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.deployMode")}</dt>
            <dd className="min-w-0">{deployModeLabel}</dd>
          </>
        )}
        {rolloutStrategyLabel && !isRollback && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.params.rolloutStrategy")}</dt>
            <dd className="min-w-0">{rolloutStrategyLabel}</dd>
          </>
        )}
        {pipeline.artifact && (
          <>
            <dt className="text-muted-foreground whitespace-nowrap">{t("apps.pipeline.summary.artifact")}</dt>
            <dd className="min-w-0 font-mono">
              <Copyable value={pipeline.artifact} maxLength={Infinity} className="break-all" />
            </dd>
          </>
        )}
      </dl>
    </div>
  )
}

function ParamsVariablesSection({
  buildVariables,
}: {
  buildVariables: Array<{ name: string; value: string }>
}) {
  const { t } = useLanguage()

  return (
    <div className="flex flex-col gap-2.5 border-t pt-4">
      <div className="flex items-center gap-2">
        <h4 className="flex items-center gap-1.5 text-xs font-semibold text-muted-foreground">
          <Variable className="size-3.5" />
          <span>{t("apps.pipeline.summary.variables")}</span>
        </h4>
        {buildVariables.length > 0 && (
          <Badge variant="secondary" className="h-4 px-1.5 text-[10px] font-mono">
            {buildVariables.length}
          </Badge>
        )}
      </div>
      {buildVariables.length > 0 ? (
        <div className="divide-y rounded-md border font-mono text-xs">
          {buildVariables.map((variable) => (
            <div key={variable.name} className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
              <div className="border-r bg-muted/50 px-3 py-2 text-muted-foreground break-all">
                {variable.name}
              </div>
              <div className="min-w-0 px-3 py-2">
                {variable.value
                  ? <Copyable value={variable.value} maxLength={Infinity} className="break-all text-xs" />
                  : <span className="text-muted-foreground">{t("apps.pipeline.summary.variableEmpty")}</span>}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">{t("apps.pipeline.params.noVariables")}</p>
      )}
    </div>
  )
}

export function PipelineParamsSheet({
  pipeline,
  pipelineId,
  hasBuild,
  isRollback,
  deployModeLabel,
  rolloutStrategyLabel,
}: {
  pipeline: Pipeline
  pipelineId: string
  hasBuild: boolean
  isRollback: boolean
  deployModeLabel: string | null
  rolloutStrategyLabel: string | null
}) {
  const { t } = useLanguage()
  const buildVariables = pipeline.buildConfig?.buildVariables ?? []

  return (
    <Sheet>
      <SheetTrigger render={<Button variant="outline" size="xs" className="cursor-pointer gap-1.5" />}>
        <SlidersHorizontal className="size-3.5" />
        <span>{t("apps.pipeline.params.trigger")}</span>
        {buildVariables.length > 0 && (
          <Badge variant="secondary" className="h-4 px-1.5 text-[10px] font-mono">
            {buildVariables.length}
          </Badge>
        )}
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-lg gap-0">
        <SheetHeader className="border-b">
          <SheetTitle>{t("apps.pipeline.params.title")}</SheetTitle>
          <SheetDescription className="font-mono text-xs">{pipelineId}</SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto p-4 flex flex-col gap-5">
          <ParamsSourceSection
            pipeline={pipeline}
            isRollback={isRollback}
            deployModeLabel={deployModeLabel}
            rolloutStrategyLabel={rolloutStrategyLabel}
          />
          {(hasBuild || buildVariables.length > 0) && (
            <ParamsVariablesSection buildVariables={buildVariables} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
