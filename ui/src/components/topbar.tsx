import {
  CheckIcon,
  ChevronDownIcon,
  DownloadIcon,
  EllipsisIcon,
  KeyRoundIcon,
  LogInIcon,
  LogOutIcon,
  SearchIcon,
  SettingsIcon,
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
import { homeHref, type View } from "@/lib/view"
import type { Viewer } from "@/machines/session"

const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K"

export function Topbar({
  viewer,
  view,
  onSearch,
  onSettings,
  onSecurity,
  onSignOut,
  onSignIn,
}: {
  viewer: Viewer
  view: View
  onSearch: () => void
  onSettings: () => void
  onSecurity: () => void
  onSignOut: () => void
  onSignIn: () => void
}) {
  const { theme, setTheme } = useTheme()
  const { owner, sites } = viewer
  return (
    <header className="sticky top-0 z-20 bg-background/90 backdrop-blur-sm">
      <div className="mx-auto flex h-12 max-w-5xl items-center gap-1 px-3 sm:px-6">
        <a
          href={homeHref()}
          title="Back to the start, without filters"
          onClick={(e) => {
            if (e.metaKey || e.ctrlKey || e.shiftKey) return
            e.preventDefault()
            view.home()
          }}
          className="truncate rounded-md px-2.5 py-1 text-sm font-semibold outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          {view.site}
        </a>
        {sites.length > 1 && (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="-ml-1 text-muted-foreground"
                  aria-label="Choose another site"
                />
              }
            >
              <ChevronDownIcon />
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
              {owner && (
                <>
                  <DropdownMenuItem onClick={() => exportSite(view.site)}>
                    <DownloadIcon />
                    Export CSV
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={onSettings}>
                    <SettingsIcon />
                    Settings
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={onSecurity}>
                    <KeyRoundIcon />
                    Codes and passkeys
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                </>
              )}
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
              <DropdownMenuItem onClick={owner ? onSignOut : onSignIn}>
                {owner ? <LogOutIcon /> : <LogInIcon />}
                {owner ? "Sign out" : "Sign in"}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
    </header>
  )
}
