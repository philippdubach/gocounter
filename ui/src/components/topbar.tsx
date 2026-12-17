import {
  CheckIcon,
  ChevronDownIcon,
  DownloadIcon,
  EllipsisIcon,
  LanguagesIcon,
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
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Kbd } from "@/components/ui/kbd"
import { exportSite } from "@/lib/actions"
import {
  chooseLanguage,
  language,
  languages,
  t,
  type LanguageCode,
} from "@/lib/i18n"
import { homeHref, type View } from "@/lib/view"
import type { Viewer } from "@/machines/session"

const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K"

export function Topbar({
  viewer,
  view,
  onSearch,
  onSettings,
  onSignOut,
  onSignIn,
}: {
  viewer: Viewer
  view: View
  onSearch: () => void
  onSettings: () => void
  onSignOut: () => void
  onSignIn: () => void
}) {
  const { theme, setTheme } = useTheme()
  const { owner, sites } = viewer
  return (
    <header className="sticky top-0 z-20 border-b border-topbar-border bg-topbar/90 backdrop-blur-sm">
      <div className="mx-auto flex h-12 max-w-5xl items-center gap-1 px-3 sm:px-6">
        <a
          href={homeHref()}
          title={t({
            id: "topbar.home",
            defaultMessage: "Back to the start, without filters",
            description:
              "Tooltip on the site name at the left of the top bar. Following it shows the dashboard without filters.",
          })}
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
                  className="-ms-1 text-muted-foreground"
                  aria-label={t({
                    id: "topbar.chooseSite",
                    defaultMessage: "Choose another site",
                    description:
                      "For screen readers, on an arrow button beside the site name that opens a list of sites.",
                  })}
                />
              }
            >
              <ChevronDownIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-auto min-w-48">
              {sites.map((s) => (
                <DropdownMenuItem key={s} onClick={() => view.setSite(s)}>
                  {s}
                  {s === view.site && <CheckIcon className="ms-auto" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}

        <div className="ms-auto flex items-center gap-1">
          {view.screen === "dashboard" && (
            <>
              <Button
                variant="ghost"
                className="text-muted-foreground max-sm:size-8 max-sm:p-0"
                aria-label={t({
                  id: "topbar.search",
                  defaultMessage: "Search and filter",
                  description:
                    "Button in the top bar that opens a search box to filter the dashboard by any value.",
                })}
                aria-keyshortcuts="Meta+K Control+K"
                onClick={onSearch}
              >
                <SearchIcon />
                <span className="max-sm:hidden">
                  {t({
                    id: "topbar.search",
                    defaultMessage: "Search and filter",
                    description:
                      "Button in the top bar that opens a search box to filter the dashboard by any value.",
                  })}
                </span>
                <Kbd className="max-sm:hidden">{shortcut}</Kbd>
              </Button>
              <PeriodPicker view={view} />
            </>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t({
                    id: "topbar.more",
                    defaultMessage: "More options",
                    description:
                      "For screen readers, on the button with three dots at the right of the top bar that opens a menu.",
                  })}
                />
              }
            >
              <EllipsisIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              {owner && (
                <>
                  <DropdownMenuItem onClick={() => exportSite(view.site)}>
                    <DownloadIcon />
                    {t({
                      id: "topbar.export",
                      defaultMessage: "Export CSV",
                      description:
                        "Menu item that downloads all hits of the site as a CSV file.",
                    })}
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={onSettings}>
                    <SettingsIcon />
                    {t({
                      id: "topbar.settings",
                      defaultMessage: "Settings",
                      description: "Menu item that opens the settings page.",
                    })}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                </>
              )}
              <DropdownMenuGroup>
                <DropdownMenuLabel>
                  {t({
                    id: "topbar.appearance",
                    defaultMessage: "Appearance",
                    description:
                      "Heading in the menu above the choices Light, Dark and Same as system.",
                  })}
                </DropdownMenuLabel>
                <DropdownMenuRadioGroup
                  value={theme}
                  onValueChange={(next) => setTheme(next)}
                >
                  <DropdownMenuRadioItem value="light">
                    {t({
                      id: "topbar.light",
                      defaultMessage: "Light",
                      description:
                        "Menu choice under Appearance: dark text on a light background.",
                    })}
                  </DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="dark">
                    {t({
                      id: "topbar.dark",
                      defaultMessage: "Dark",
                      description:
                        "Menu choice under Appearance: light text on a dark background.",
                    })}
                  </DropdownMenuRadioItem>
                  <DropdownMenuRadioItem value="system">
                    {t({
                      id: "topbar.system",
                      defaultMessage: "Same as system",
                      description:
                        "Menu choice under Appearance: follow the light or dark setting of the device.",
                    })}
                  </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuGroup>
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <LanguagesIcon />
                  {t({
                    id: "topbar.language",
                    defaultMessage: "Language",
                    description:
                      "Menu item that opens the list of languages of the dashboard.",
                  })}
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent>
                  <DropdownMenuRadioGroup
                    value={language().code}
                    onValueChange={(code) =>
                      chooseLanguage(code as LanguageCode)
                    }
                  >
                    {languages.map((l) => (
                      <DropdownMenuRadioItem
                        key={l.code}
                        value={l.code}
                        lang={l.code}
                        dir={"rtl" in l ? "rtl" : "ltr"}
                      >
                        {l.name}
                      </DropdownMenuRadioItem>
                    ))}
                  </DropdownMenuRadioGroup>
                </DropdownMenuSubContent>
              </DropdownMenuSub>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={owner ? onSignOut : onSignIn}>
                {owner ? <LogOutIcon /> : <LogInIcon />}
                {owner
                  ? t({
                      id: "topbar.signOut",
                      defaultMessage: "Sign out",
                      description: "Last item of the menu in the top bar.",
                    })
                  : t({
                      id: "topbar.signIn",
                      defaultMessage: "Sign in",
                      description:
                        "Last item of the menu in the top bar, shown to guests of a public dashboard.",
                    })}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
    </header>
  )
}
