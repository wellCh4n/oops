"use client"

import { useState, useRef, useCallback, type PointerEvent, type KeyboardEvent } from "react"
import { Pipeline } from "@/lib/api/types"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useLanguage } from "@/contexts/language-context"
import { cn } from "@/lib/utils"
import { Loader2, RotateCcw, Undo2, Rocket } from "lucide-react"

interface RolloutControlCardProps {
  pipeline: Pipeline
  onAdjust: (targetReplicas: number) => Promise<void>
}

const PAD = 2
const THUMB = 36
const INSET = PAD + THUMB / 2
const USABLE = `100% - ${THUMB + PAD * 2}px`

function snapTarget(raw: number, live: number, total: number): number {
  const n = Math.max(0, Math.min(total, Math.round(raw)))
  if (n >= live || n === 0) return n
  return n <= live / 2 ? 0 : live
}

export function RolloutControlCard({ pipeline, onAdjust }: RolloutControlCardProps) {
  const { t } = useLanguage()
  const state = pipeline.rolloutState
  const total = state?.totalReplicas ?? 0
  const live = state?.targetReplicas ?? 0

  const [draftState, setDraftState] = useState<{ base: number; value: number } | null>(null)
  const draft = draftState?.base === live ? draftState.value : live
  const setDraft = useCallback(
    (next: number) => {
      const snapped = snapTarget(next, live, total)
      setDraftState(snapped === live ? null : { base: live, value: snapped })
    },
    [live, total]
  )

  const [submitting, setSubmitting] = useState(false)
  const [abortOpen, setAbortOpen] = useState(false)
  const [dragging, setDragging] = useState(false)
  const pointerIdRef = useRef<number | null>(null)
  const trackRef = useRef<HTMLDivElement>(null)

  const isPaused = Boolean(pipeline.canAdjustRollout)
  const isBusy = Boolean(pipeline.rolloutActive) && !isPaused
  const canDrag = isPaused && !submitting && total > 0
  const isDirty = isPaused && draft !== live

  const fromClientX = (clientX: number) => {
    const rect = trackRef.current?.getBoundingClientRect()
    if (!rect || total <= 0) return live
    const usablePx = Math.max(1, rect.width - THUMB - PAD * 2)
    const ratio = Math.max(0, Math.min(1, (clientX - (rect.left + INSET)) / usablePx))
    return snapTarget(ratio * total, live, total)
  }

  const endDrag = (el: HTMLDivElement, id: number) => {
    if (pointerIdRef.current !== id) return
    pointerIdRef.current = null
    if (el.hasPointerCapture(id)) el.releasePointerCapture(id)
    setDragging(false)
  }

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (!canDrag || !e.isPrimary || (e.pointerType === "mouse" && e.button !== 0) || pointerIdRef.current !== null) return
    pointerIdRef.current = e.pointerId
    e.currentTarget.setPointerCapture(e.pointerId)
    setDragging(true)
    setDraft(fromClientX(e.clientX))
  }

  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    if (pointerIdRef.current === e.pointerId && canDrag) setDraft(fromClientX(e.clientX))
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!canDrag) return
    if (e.key === "ArrowLeft" || e.key === "ArrowDown") {
      e.preventDefault()
      setDraft(draft <= live ? 0 : draft - 1)
    } else if (e.key === "ArrowRight" || e.key === "ArrowUp") {
      e.preventDefault()
      setDraft(draft === 0 ? live : Math.min(total, draft + 1))
    } else if (e.key === "Home") {
      e.preventDefault()
      setDraft(0)
    } else if (e.key === "End") {
      e.preventDefault()
      setDraft(total)
    }
  }

  const submit = async (target: number) => {
    setSubmitting(true)
    try {
      await onAdjust(target)
      setDraftState(null)
    } catch {
      // Retain draft on error so the user can see what failed and retry.
    } finally {
      setSubmitting(false)
    }
  }

  if (!state || total <= 0 || !pipeline.rolloutActive) return null

  const value = isPaused ? draft : live
  const fraction = value / total
  const isZero = value === 0
  const isFull = value === total
  const isAborting = isBusy && live === 0
  const hasError = isPaused && Boolean(pipeline.message)

  const ticks = total <= 12
    ? Array.from({ length: total + 1 }, (_, i) => i)
    : Array.from(new Set([0, 1, Math.round(total * 0.25), Math.round(total * 0.5), Math.round(total * 0.75), total, live, draft]))
        .filter((v) => v >= 0 && v <= total)
        .sort((a, b) => a - b)

  const headline = isZero
    ? t("apps.pipeline.rollout.headlineAbort")
    : isFull
      ? t("apps.pipeline.rollout.headlineFull")
      : `${value} / ${total}`

  const subtitle = isAborting
    ? t("apps.pipeline.rollout.statusAborting")
    : isBusy
      ? t("apps.pipeline.rollout.statusApplying").replace("{target}", String(live)).replace("{total}", String(total))
      : !isDirty
        ? (hasError
            ? t("apps.pipeline.rollout.hintPausedError")
            : t("apps.pipeline.rollout.hintReady").replace("{current}", String(live)).replace("{total}", String(total)))
        : isZero
          ? t("apps.pipeline.rollout.previewAbort")
          : isFull
            ? t("apps.pipeline.rollout.previewFull").replace("{delta}", String(total - live))
            : t("apps.pipeline.rollout.previewScaleUp").replace("{delta}", String(draft - live)).replace("{target}", String(draft))

  return (
    <div className="rounded-xl border border-border/80 bg-card/80 p-4 shadow-xs">
      <div className="flex flex-col items-center text-center">
        <div className="flex w-full items-center justify-between gap-2">
          <Badge variant={hasError ? "destructive" : isPaused ? "warning" : "info"} className="gap-1">
            {isBusy && <Loader2 className="size-3 animate-spin" />}
            {isPaused ? t("apps.pipeline.rollout.badgePaused") : isAborting ? t("apps.pipeline.rollout.badgeAborting") : t("apps.pipeline.rollout.badgeUpdating")}
          </Badge>
          {isDirty ? (
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              className="text-muted-foreground hover:text-foreground"
              title={t("apps.pipeline.rollout.resetDraft")}
              aria-label={t("apps.pipeline.rollout.resetDraft")}
              onClick={() => setDraftState(null)}
            >
              <RotateCcw className="size-3.5" />
            </Button>
          ) : (
            <span className="text-xs text-muted-foreground tabular-nums">{Math.round(fraction * 100)}%</span>
          )}
        </div>
        <div className={cn("mt-1 text-lg font-semibold tracking-tight tabular-nums", isZero ? "text-destructive" : "text-primary")}>
          {headline}
        </div>
        <p className="mt-0.5 text-xs text-muted-foreground">{subtitle}</p>
      </div>

      {/* Tactile Pill Slider */}
      <div className="mt-4">
        <div
          ref={trackRef}
          role="slider"
          tabIndex={canDrag ? 0 : -1}
          aria-label={t("apps.pipeline.rollout.title")}
          aria-valuemin={0}
          aria-valuemax={total}
          aria-valuenow={value}
          aria-disabled={!canDrag}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={(e) => endDrag(e.currentTarget, e.pointerId)}
          onPointerCancel={(e) => endDrag(e.currentTarget, e.pointerId)}
          onLostPointerCapture={(e) => endDrag(e.currentTarget, e.pointerId)}
          onKeyDown={onKeyDown}
          className={cn(
            "relative h-10 w-full select-none rounded-full border border-border/80 bg-muted/80 touch-none",
            canDrag ? "cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" : "cursor-not-allowed opacity-75"
          )}
        >
          <div
            className={cn(
              "pointer-events-none absolute inset-y-0.5 left-0.5 rounded-full transition-[width,background-color]",
              dragging ? "duration-75" : "duration-200 ease-out",
              isZero ? "bg-destructive/85" : "bg-primary"
            )}
            style={{ width: `calc(${THUMB}px + (${USABLE}) * ${fraction})` }}
          />
          {ticks.map((tick) => {
            const inFill = tick < value
            const isAnchor = tick === live && isDirty
            const locked = tick > 0 && tick < live
            return (
              <span
                key={tick}
                aria-hidden="true"
                className={cn(
                  "pointer-events-none absolute top-1/2 -translate-x-1/2 -translate-y-1/2 rounded-full",
                  tick === value && "opacity-0",
                  isAnchor
                    ? (inFill ? "size-3 bg-primary-foreground/65" : "size-3 bg-muted-foreground/55")
                    : locked
                      ? (inFill ? "size-1 bg-primary-foreground/35" : "size-1 bg-muted-foreground/25")
                      : (inFill ? "size-1.5 bg-primary-foreground/55" : "size-1.5 bg-muted-foreground/45")
                )}
                style={{ left: `calc(${INSET}px + (${USABLE}) * ${tick / total})` }}
              />
            )
          })}
          <div
            aria-hidden="true"
            className={cn(
              "pointer-events-none absolute top-1/2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-white shadow-md ring-1 ring-black/10 transition-[left,transform]",
              dragging ? "scale-105 duration-75" : "duration-200 ease-out"
            )}
            style={{ width: THUMB, height: THUMB, left: `calc(${INSET}px + (${USABLE}) * ${fraction})` }}
          />
        </div>
        <div className="relative mt-1.5 h-4 text-[11px] text-muted-foreground tabular-nums">
          <span className="absolute left-0">{t("apps.pipeline.rollout.tickOld")}</span>
          {total <= 8 && ticks.filter((tick) => tick > 0 && tick < total).map((tick) => (
            <span
              key={tick}
              className={cn("absolute -translate-x-1/2", tick === value && "font-medium text-foreground", tick < live && "opacity-45")}
              style={{ left: `calc(${INSET}px + (${USABLE}) * ${tick / total})` }}
            >
              {tick}
            </span>
          ))}
          <span className="absolute right-0">{t("apps.pipeline.rollout.tickFull").replace("{total}", String(total))}</span>
        </div>
      </div>

      {/* Actions */}
      {isPaused && (
        <div className="mt-4 flex flex-wrap items-center justify-end gap-2">
          {!isDirty ? (
            <>
              <Button type="button" variant={hasError ? "destructive" : "outline"} size="sm" disabled={submitting} onClick={() => setAbortOpen(true)}>
                <Undo2 className="size-3.5" />
                {t("apps.pipeline.rollout.abortBtn")}
              </Button>
              {!hasError && (
                <Button type="button" size="sm" disabled={submitting} onClick={() => void submit(total)}>
                  {submitting ? <Loader2 className="size-3.5 animate-spin" /> : <Rocket className="size-3.5" />}
                  {t("apps.pipeline.rollout.fullBtn")}
                </Button>
              )}
            </>
          ) : (
            <Button
              type="button"
              variant={isZero ? "destructive" : "default"}
              size="sm"
              disabled={submitting}
              onClick={() => (isZero ? setAbortOpen(true) : void submit(draft))}
            >
              {submitting && <Loader2 className="size-3.5 animate-spin" />}
              {isZero
                ? t("apps.pipeline.rollout.confirmAbort")
                : isFull
                  ? t("apps.pipeline.rollout.confirmFull")
                  : t("apps.pipeline.rollout.confirmAdjust").replace("{target}", String(draft)).replace("{total}", String(total))}
            </Button>
          )}
        </div>
      )}

      <AlertDialog open={abortOpen} onOpenChange={setAbortOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("apps.pipeline.rollout.abortConfirmTitle")}</AlertDialogTitle>
            <AlertDialogDescription>{t("apps.pipeline.rollout.abortConfirmDesc")}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={submitting}>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" disabled={submitting} onClick={() => { setAbortOpen(false); void submit(0) }}>
              {t("apps.pipeline.rollout.confirmAbort")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
