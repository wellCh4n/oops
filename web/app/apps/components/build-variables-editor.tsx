"use client"

import { Control, useFieldArray, useFormState } from "react-hook-form"
import { Info, Plus, Variable, X } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useLanguage } from "@/contexts/language-context"
import { ApplicationBuildFormValues } from "../schema"
import { MAX_BUILD_VARIABLES_PER_ENVIRONMENT } from "../build-variable-rules"

interface BuildVariablesEditorProps {
  control: Control<ApplicationBuildFormValues>
  /** Index of the environment being edited. Mount with `key={environmentIndex}`: the field array binds its name once. */
  environmentIndex: number
}

function fieldErrorMessage(error: unknown): string | undefined {
  if (!error || typeof error !== "object") {
    return undefined
  }
  const record = error as { message?: unknown; root?: { message?: unknown } }
  if (typeof record.message === "string" && record.message) {
    return record.message
  }
  if (typeof record.root?.message === "string" && record.root.message) {
    return record.root.message
  }
  return undefined
}

/**
 * The build variables of one environment, as plain name/value rows. Values are shown as typed —
 * a build arg stays readable in the image history, so masking it here would only suggest that
 * this is somewhere to keep a secret.
 */
export function BuildVariablesEditor({ control, environmentIndex }: BuildVariablesEditorProps) {
  const { t } = useLanguage()
  const name = `environmentConfigs.${environmentIndex}.buildVariables` as const
  const { fields, append, remove } = useFieldArray({ control, name })
  const { errors } = useFormState({ control, name })
  const rowErrors = errors.environmentConfigs?.[environmentIndex]?.buildVariables
  const listError = fieldErrorMessage(rowErrors)
  const atLimit = fields.length >= MAX_BUILD_VARIABLES_PER_ENVIRONMENT

  return (
    <div className="grid gap-2">
      <div className="flex items-center gap-1.5">
        <Label className="flex items-center gap-1">
          <Variable className="size-3.5" />
          {t("apps.build.variables")}
        </Label>
        <Tooltip>
          <TooltipTrigger
            render={
              <button
                type="button"
                className="text-muted-foreground hover:text-foreground inline-flex items-center cursor-pointer"
                aria-label={t("apps.build.variablesHint")}
              />
            }
          >
            <Info className="size-3.5" />
          </TooltipTrigger>
          <TooltipContent className="max-w-xs">
            {t("apps.build.variablesHint")}
          </TooltipContent>
        </Tooltip>
      </div>

      {fields.map((field, index) => {
        const nameError = rowErrors?.[index]?.name?.message
        const valueError = rowErrors?.[index]?.value?.message
        return (
          <div key={field.id} className="grid gap-1">
            <div className="flex items-center gap-2">
              <Input
                autoComplete="off"
                spellCheck={false}
                className="flex-1 font-mono text-sm"
                placeholder={t("apps.build.variableNamePlaceholder")}
                aria-invalid={!!nameError}
                {...control.register(`${name}.${index}.name`)}
              />
              <Input
                autoComplete="off"
                spellCheck={false}
                className="flex-[2] font-mono text-sm"
                placeholder={t("apps.build.variableValuePlaceholder")}
                aria-invalid={!!valueError}
                {...control.register(`${name}.${index}.value`)}
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="shrink-0 cursor-pointer text-muted-foreground"
                aria-label={t("apps.build.variableRemove")}
                onClick={() => remove(index)}
              >
                <X className="size-4" />
              </Button>
            </div>
            {nameError && <p className="text-xs text-destructive">{t(nameError)}</p>}
            {valueError && <p className="text-xs text-destructive">{t(valueError)}</p>}
          </div>
        )
      })}

      {listError && <p className="text-xs text-destructive">{t(listError)}</p>}

      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="cursor-pointer disabled:cursor-not-allowed"
          disabled={atLimit}
          onClick={() => {
            if (atLimit) {
              return
            }
            append({ name: "", value: "" })
          }}
        >
          <Plus className="size-4" />
          {t("apps.build.variableAdd")}
        </Button>
      </div>
    </div>
  )
}
