import {
  CheckIcon,
  ChevronDownIcon,
  DownloadIcon,
  EllipsisIcon,
  LogOutIcon,
  SearchIcon,
} from "lucide-react"
import { PeriodPicker } from "@/components/period-picker"
import { useTheme } from "@/components/theme-provider"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Kbd } from "@/components/ui/kbd"
import { exportSite } from "@/lib/actions"
import type { View } from "@/lib/view"

const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K"

export function Topbar({
  sites,
  view,
  onSearch,
  onSignOut,
}: {
  sites: string[]
  view: View
  onSearch: () => void
  onSignOut: () => void
}) {
  const { theme, setTheme } = useTheme()
  return (
    <header className="sticky top-0 z-20 bg-background/90 backdrop-blur-sm">
      <div className="mx-auto flex h-12 max-w-5xl items-center gap-1 px-3 sm:px-6">
        {sites.length > 1 ? (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  variant="ghost"
                  className="min-w-0 shrink font-semibold"
                  aria-label={`Site: ${view.site}`}
                />
              }
            >
              <span className="truncate">{view.site}</span>
              <ChevronDownIcon className="text-muted-foreground" />
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-auto min-w-48">
              {sites.map((s) => (
                <DropdownMenuItem key={s} onClick={() => view.setSite(s)}>
                  {s}
                  {s === view.site && <CheckIcon className="ml-auto" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : (
          <span className="truncate px-2.5 text-sm font-semibold">
            {view.site}
          </span>
        )}

        <div className="ml-auto flex items-center gap-1">
          <Button
            variant="ghost"
            className="text-muted-foreground max-sm:size-8 max-sm:p-0"
            aria-label="Search and filter"
            aria-keyshortcuts="Meta+K Control+K"
            onClick={onSearch}
          >
            <SearchIcon />
            <span className="max-sm:hidden">Search and filter</span>
            <Kbd className="max-sm:hidden">{shortcut}</Kbd>
          </Button>
          <PeriodPicker view={view} />
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button variant="ghost" size="icon" aria-label="More options" />
              }
            >
              <EllipsisIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuItem onClick={() => exportSite(view.site)}>
                <DownloadIcon />
                Export CSV
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuGroup>
                <DropdownMenuLabel>Appearance</DropdownMenuLabel>
                <DropdownMenuRadioGroup
                  value={theme}
                  onValueChange={(t) => setTheme(t)}
                >
                  <DropdownMenuRadioItem value="light">
                    Light
                  </DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="dark">
                    Dark
                  </DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="system">
                    Same as system
                  </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuGroup>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={onSignOut}>
                <LogOutIcon />
                Sign out
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
    </header>
  )
}
