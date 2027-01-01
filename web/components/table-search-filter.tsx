"use client"

import { Search } from "lucide-react"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { useLanguage } from "@/contexts/language-context"

interface TableSearchFilterProps {
  label: string
  placeholder: string
  value: string
  onChange: (value: string) => void
  onSearch: () => void
  inputClassName?: string
}

export function TableSearchFilter({
  label,
  placeholder,
  value,
  onChange,
  onSearch,
  inputClassName = "w-56",
}: TableSearchFilterProps) {
  const { t } = useLanguage()

  return (
    <div className="flex flex-col gap-1.5">
      <span className="flex items-center gap-1.5 text-sm font-medium leading-none whitespace-nowrap">
        <Search className="size-4" />
        {label}
      </span>
      <div className="flex items-center gap-2">
        <Input
          placeholder={placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") onSearch()
          }}
          className={inputClassName}
        />
        <Button variant="outline" onClick={onSearch}>
          <Search className="size-4" />
          {t("common.search")}
        </Button>
      </div>
    </div>
  )
}
