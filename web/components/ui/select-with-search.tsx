"use client"

import * as React from "react"
import { Check, ChevronDown, Search } from "lucide-react"
import { cn } from "@/lib/utils"
import { Button } from "@/components/ui/button"
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"

interface Option {
  value: string
  label: string
  namespace?: string
  name?: string
  icon?: React.ReactNode
}

interface SelectWithSearchProps {
  value?: string
  onValueChange?: (value: string) => void
  options: Option[]
  placeholder?: string
  searchPlaceholder?: string
  emptyText?: string
  className?: string
  disabled?: boolean
  onSearch?: (query: string) => Promise<Option[]>
  onOptionSelect?: (option: Option) => void
}

export function SelectWithSearch({
  value,
  onValueChange,
  options: initialOptions,
  placeholder = "Select...",
  searchPlaceholder = "Search...",
  emptyText = "No results found.",
  className,
  disabled = false,
  onSearch,
  onOptionSelect,
}: SelectWithSearchProps) {
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")
  const [remoteOptions, setRemoteOptions] = React.useState<Option[] | null>(null)
  const [selectedSnapshot, setSelectedSnapshot] = React.useState<Option | null>(null)
  const searchIdRef = React.useRef(0)
  const listboxId = React.useId()

  const options = remoteOptions ?? initialOptions

  const selectedOption =
    options.find((o) => o.value === value) ??
    initialOptions.find((o) => o.value === value) ??
    (selectedSnapshot?.value === value ? selectedSnapshot : undefined)

  const hasSearch = Boolean(onSearch)
  const runSearch = React.useEffectEvent(async (q: string) => {
    if (!onSearch) return
    const currentId = ++searchIdRef.current
    try {
      const results = await onSearch(q)
      if (searchIdRef.current === currentId) {
        setRemoteOptions(results)
      }
    } catch {
      if (searchIdRef.current === currentId) {
        setRemoteOptions([])
      }
    }
  })

  React.useEffect(() => {
    if (!hasSearch || !open) return
    const timer = setTimeout(() => {
      void runSearch(query)
    }, 300)
    return () => clearTimeout(timer)
  }, [query, hasSearch, open])

  return (
    <Popover
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (!o) {
          searchIdRef.current += 1
          setQuery("")
          setRemoteOptions(null)
        }
      }}
    >
      <PopoverTrigger render={<Button
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-controls={listboxId}
          disabled={disabled}
          className={cn(
            "w-[200px] justify-between bg-transparent border-input hover:bg-transparent hover:border-input font-normal cursor-pointer disabled:cursor-not-allowed",
            className
          )} />}>
        <span
          className={cn("truncate flex items-center gap-2 min-w-0", !value && "text-muted-foreground")}
        >
          {selectedOption?.icon}
          <span className="truncate">{selectedOption?.label || value || placeholder}</span>
        </span>
        <ChevronDown className="ml-2 size-4 shrink-0 opacity-50" />
      </PopoverTrigger>
      <PopoverContent
        className="w-auto min-w-(--anchor-width) max-w-[min(max(480px,var(--anchor-width)),calc(var(--available-width)-8px))] p-0"
        align="start"
      >
        <Command filter={onSearch ? () => 1 : undefined}>
          <div className="flex items-center border-b px-3">
            <Search className="mr-2 size-4 shrink-0 opacity-50" />
            <CommandInput
              placeholder={searchPlaceholder}
              value={query}
              onValueChange={setQuery}
              className="flex h-9 w-full rounded-md bg-transparent py-3 text-sm outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50 border-0 focus:ring-0"
            />
          </div>
          <CommandList id={listboxId}>
            <CommandEmpty>{emptyText}</CommandEmpty>
            {options.length > 0 && (
              <CommandGroup>
                {options.map((option) => (
                  <CommandItem
                    key={option.value}
                    value={`${option.label} ${option.value}`}
                    onSelect={() => {
                      setSelectedSnapshot(option)
                      onValueChange?.(option.value)
                      onOptionSelect?.(option)
                      searchIdRef.current += 1
                      setOpen(false)
                      setQuery("")
                      setRemoteOptions(null)
                    }}
                    className="flex items-center gap-2 cursor-pointer"
                  >
                    <Check
                      className={cn(
                        "size-4 shrink-0",
                        value === option.value
                          ? "opacity-100"
                          : "opacity-0"
                      )}
                    />
                    {option.icon}
                    <span className="flex-1 truncate">{option.label}</span>
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
