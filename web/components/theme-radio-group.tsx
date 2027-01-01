"use client"

import { Monitor, Moon, Sun } from "lucide-react"
import {
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@/components/ui/dropdown-menu"
import { useLanguage } from "@/contexts/language-context"

interface ThemeRadioGroupProps {
  theme: string | undefined
  onThemeChange: (theme: string) => void
}

export function ThemeRadioGroup({ theme, onThemeChange }: ThemeRadioGroupProps) {
  const { t } = useLanguage()

  return (
    <DropdownMenuRadioGroup value={theme ?? "system"} onValueChange={onThemeChange}>
      <DropdownMenuRadioItem value="system">
        <Monitor className="size-4" />
        {t("sidebar.themeSystem")}
      </DropdownMenuRadioItem>
      <DropdownMenuRadioItem value="light">
        <Sun className="size-4" />
        {t("sidebar.themeLight")}
      </DropdownMenuRadioItem>
      <DropdownMenuRadioItem value="dark">
        <Moon className="size-4" />
        {t("sidebar.themeDark")}
      </DropdownMenuRadioItem>
    </DropdownMenuRadioGroup>
  )
}
