"use client"

import { useLanguage } from "@/contexts/language-context"
import { DocMarkup } from "./doc-markup"

export interface FieldRow {
  name: string
  type: string
  required?: boolean
  /** Translation key for the description cell; omit for self-evident fields. */
  descriptionKey?: string
}

export function FieldTable({
  rows,
  headerKeys = ["doc.field", "doc.type", "doc.description"],
}: {
  rows: FieldRow[]
  headerKeys?: [string, string, string]
}) {
  const { t } = useLanguage()
  return (
    <div className="overflow-x-auto rounded-md border">
      <table className="w-full text-sm">
        <thead className="bg-muted/50">
          <tr className="text-left">
            <th className="px-3 py-2 font-medium w-1/4">{t(headerKeys[0])}</th>
            <th className="px-3 py-2 font-medium w-1/4">{t(headerKeys[1])}</th>
            <th className="px-3 py-2 font-medium">{t(headerKeys[2])}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.name} className="border-t align-top">
              <td className="px-3 py-2 font-mono text-xs whitespace-nowrap">
                {row.name}
                {row.required && <span className="ml-1 text-rose-500">*</span>}
              </td>
              <td className="px-3 py-2 font-mono text-xs text-muted-foreground">{row.type}</td>
              <td className="px-3 py-2 text-muted-foreground">
                {row.descriptionKey && <DocMarkup text={t(row.descriptionKey)} />}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
