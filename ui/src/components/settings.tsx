import { useEffect, useState, type ReactNode } from "react"
import {
  AlignLeftIcon,
  ArrowLeftIcon,
  ChartColumnBigIcon,
  ChartColumnIcon,
  ChartSplineIcon,
  CheckIcon,
  ClockIcon,
  GoalIcon,
  BookOpenCheckIcon,
  TrendingUpIcon,
  UsersIcon,
  EyeIcon,
  EyeOffIcon,
  LoaderCircleIcon,
} from "lucide-react"
import { PartOrder } from "@/components/part-order"
import { IgnoreSettings } from "@/components/ignore"
import { SearchConsoleSettings } from "@/components/search-console"
import { SignInSettings } from "@/components/security"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
  FieldTitle,
} from "@/components/ui/field"
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group"
import { Separator } from "@/components/ui/separator"
import { themes, type ThemeKey } from "@/lib/colors"
import { t } from "@/lib/i18n"
import { orderOf, partsIn, toggled } from "@/lib/parts"
import { presets } from "@/lib/stats"
import { useSaving } from "@/lib/use-saving"
import type { View } from "@/lib/view"
import type { Saving } from "@/machines/saving"
import type { Settings as Values } from "@/machines/session"

// Everything the owner can choose, on one page. Choices save at once.
export function SettingsPage({
  settings,
  sites,
  version,
  view,
  onSaved,
}: {
  settings: Values
  sites: string[]
  version?: string
  view: View
  onSaved: (part: Partial<Values>) => void
}) {
  // What is on screen, also before the server has it.
  const [chosen, setChosen] = useState(settings)
  const { saving, change, retry } = useSaving<Values>((part) => {
    onSaved(part)
    // The dashboard shows the new period, also if the address named another.
    if (part.period) view.clearPeriod()
  })
  const choose = (part: Partial<Values>) => {
    setChosen({ ...chosen, ...part })
    change(part)
  }

  // An address with #sign-in opens there.
  useEffect(() => {
    if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView()
  }, [])

  return (
    <main
      data-state="settings"
      className="mx-auto max-w-5xl px-5 pt-6 pb-24 sm:px-8.5 sm:pt-10"
    >
      <Button
        variant="ghost"
        size="sm"
        className="-ms-2.5 text-muted-foreground"
        onClick={view.closeSettings}
      >
        <ArrowLeftIcon className="rtl:-scale-x-100" />
        {t({
          id: "settings.back",
          defaultMessage: "Dashboard",
          description:
            "Button at the top of the settings page that goes back to the dashboard.",
        })}
      </Button>
      <div className="mt-3 mb-4 flex flex-wrap items-baseline justify-between gap-x-6 gap-y-2">
        <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">
          {t({
            id: "settings.title",
            defaultMessage: "Settings",
            description: "Heading of the settings page.",
          })}
        </h1>
        <SaveStatus saving={saving} retry={retry} />
      </div>

      <Section
        id="dashboard"
        title={t({
          id: "settings.dashboard",
          defaultMessage: "Dashboard",
          description:
            "Heading of the settings section about how the dashboard looks.",
        })}
        description={t({
          id: "settings.dashboardDescription",
          defaultMessage:
            "For all sites, on every device, and for guests of public sites.",
          description:
            "Text below the heading Dashboard in the settings: whom its choices apply to.",
        })}
      >
        <FieldGroup className="gap-8">
          <FieldSet>
            <FieldLegend variant="label">
              {t({
                id: "settings.colours",
                defaultMessage: "Colours",
                description:
                  "Heading of the choice of colour theme in the settings.",
              })}
            </FieldLegend>
            <FieldDescription>
              {t({
                id: "settings.coloursDescription",
                defaultMessage:
                  "Choose light or dark under Appearance in the menu. Each device keeps its own choice.",
                description:
                  "Text below the heading Colours in the settings. Appearance is the name of an entry in the dashboard's menu.",
              })}
            </FieldDescription>
            <RadioGroup
              value={chosen.theme}
              onValueChange={(theme) => choose({ theme: theme as ThemeKey })}
              className="grid-cols-2 gap-2 sm:grid-cols-4"
            >
              {themes.map((theme) => (
                <ThemeChoice
                  key={theme.key}
                  name={theme.key}
                  label={theme.label}
                  description={theme.description}
                />
              ))}
            </RadioGroup>
          </FieldSet>

          <FieldSet>
            <FieldLegend variant="label">
              {t({
                id: "settings.period",
                defaultMessage: "Open the dashboard with",
                description:
                  "Heading of the choice of period the dashboard shows when it opens; below it are periods such as “Last 30 days”.",
              })}
            </FieldLegend>
            <FieldDescription>
              {t({
                id: "settings.periodDescription",
                defaultMessage:
                  "A link or bookmark that names a period still opens with that period.",
                description:
                  "Text below the heading “Open the dashboard with” in the settings.",
              })}
            </FieldDescription>
            <RadioGroup
              value={chosen.period}
              onValueChange={(period) =>
                choose({ period: period as Values["period"] })
              }
              className="grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-3"
            >
              {presets.map((p) => (
                <Field key={p.key} orientation="horizontal">
                  <RadioGroupItem value={p.key} id={`period-${p.key}`} />
                  <FieldLabel
                    htmlFor={`period-${p.key}`}
                    className="font-normal"
                  >
                    {p.label}
                  </FieldLabel>
                </Field>
              ))}
            </RadioGroup>
          </FieldSet>

          <Cards
            name="chart"
            legend={t({
              id: "settings.chart",
              defaultMessage: "Chart",
              description:
                "Heading of the choice between a line chart and a bar chart in the settings.",
            })}
            value={chosen.chart}
            onChange={(chart) => choose({ chart })}
            options={[
              {
                key: "line",
                icon: <ChartSplineIcon />,
                title: t({
                  id: "settings.line",
                  defaultMessage: "Line",
                  description: "Choice of a line chart in the settings.",
                }),
                description: t({
                  id: "settings.lineDescription",
                  defaultMessage: "Shows the trend.",
                  description:
                    "Text below the choice Line, a line chart, in the settings.",
                }),
              },
              {
                key: "bars",
                icon: <ChartColumnIcon />,
                title: t({
                  id: "settings.bars",
                  defaultMessage: "Bars",
                  description: "Choice of a bar chart in the settings.",
                }),
                description: t({
                  id: "settings.barsDescription",
                  defaultMessage: "Shows each hour, day or week on its own.",
                  description:
                    "Text below the choice Bars, a bar chart, in the settings.",
                }),
              },
            ]}
          />

          {chosen.chart === "bars" && (
            <Cards
              name="bars"
              legend={t({
                id: "settings.gaps",
                defaultMessage: "Gaps between bars",
                description:
                  "Heading of the choice whether the bars of the bar chart touch or have space between them, in the settings.",
              })}
              value={chosen.bars}
              onChange={(bars) => choose({ bars })}
              options={[
                {
                  key: "joined",
                  icon: <ChartColumnBigIcon />,
                  title: t({
                    id: "settings.gapsOff",
                    defaultMessage: "None",
                    description:
                      "Choice in the settings below “Gaps between bars”: no gaps.",
                  }),
                  description: t({
                    id: "settings.gapsOffDescription",
                    defaultMessage: "The bars touch.",
                    description:
                      "Text below the choice None of “Gaps between bars” in the settings.",
                  }),
                },
                {
                  key: "apart",
                  icon: <ChartColumnIcon />,
                  title: t({
                    id: "settings.gapsOn",
                    defaultMessage: "Gaps",
                    description:
                      "Choice in the settings below “Gaps between bars”: with gaps.",
                  }),
                  description: t({
                    id: "settings.gapsOnDescription",
                    defaultMessage: "Each bar stands apart, with a round top.",
                    description:
                      "Text below the choice Gaps of “Gaps between bars” in the settings.",
                  }),
                },
              ]}
            />
          )}

          <Cards
            name="column"
            legend={t({
              id: "settings.column",
              defaultMessage: "Column beside visitors on a phone",
              description:
                "Heading of a choice in the settings: which column the lists, such as of pages and sources, show next to the visitors where the screen has room for one only. Wide screens show all columns.",
            })}
            value={chosen.column}
            onChange={(column) => choose({ column })}
            options={[
              {
                key: "goal",
                icon: <GoalIcon />,
                title: t({
                  id: "settings.columnGoal",
                  defaultMessage: "Goal",
                  description:
                    "Choice below “Column beside visitors on a phone”: the column of the goal.",
                }),
                description: t({
                  id: "settings.columnGoalDescription",
                  defaultMessage:
                    "Share who reached the open goal. Without a goal, who finished.",
                  description:
                    "Text below the choice Goal of “Column beside visitors on a phone”.",
                }),
              },
              {
                key: "finished",
                icon: <BookOpenCheckIcon />,
                title: t({
                  id: "settings.columnFinished",
                  defaultMessage: "Finished",
                  description:
                    "Choice below “Column beside visitors on a phone”: the column Finished.",
                }),
                description: t({
                  id: "settings.columnFinishedDescription",
                  defaultMessage: "Share of readers who reached the end.",
                  description:
                    "Text below the choice Finished of “Column beside visitors on a phone”.",
                }),
              },
              {
                key: "reading",
                icon: <ClockIcon />,
                title: t({
                  id: "settings.columnReading",
                  defaultMessage: "Reading time",
                  description:
                    "Choice below “Column beside visitors on a phone”: the column Reading time.",
                }),
                description: t({
                  id: "settings.columnReadingDescription",
                  defaultMessage: "How long visitors typically read.",
                  description:
                    "Text below the choice Reading time of “Column beside visitors on a phone”.",
                }),
              },
              {
                key: "change",
                icon: <TrendingUpIcon />,
                title: t({
                  id: "settings.columnChange",
                  defaultMessage: "Change",
                  description:
                    "Choice below “Column beside visitors on a phone”: the column Change.",
                }),
                description: t({
                  id: "settings.columnChangeDescription",
                  defaultMessage: "Visitors against the period before.",
                  description:
                    "Text below the choice Change of “Column beside visitors on a phone”.",
                }),
              },
            ]}
          />

          <Cards
            name="sort"
            legend={t({
              id: "settings.sort",
              defaultMessage: "Sort pages by",
              description:
                "Heading of a choice in the settings: which number orders the list of pages, and sets the length of the bar behind each page.",
            })}
            value={chosen.sort}
            onChange={(sort) => choose({ sort })}
            options={[
              {
                key: "views",
                icon: <EyeIcon />,
                title: t({
                  id: "settings.sortViews",
                  defaultMessage: "Views",
                  description:
                    "Choice below “Sort pages by”: the number of times a page was opened.",
                }),
                description: t({
                  id: "settings.sortViewsDescription",
                  defaultMessage: "Pages opened most often come first.",
                  description:
                    "Text below the choice Views of “Sort pages by”.",
                }),
              },
              {
                key: "visitors",
                icon: <UsersIcon />,
                title: t({
                  id: "settings.sortVisitors",
                  defaultMessage: "Visitors",
                  description:
                    "Choice below “Sort pages by”: the number of distinct people who opened a page.",
                }),
                description: t({
                  id: "settings.sortVisitorsDescription",
                  defaultMessage: "Pages read by the most people come first.",
                  description:
                    "Text below the choice Visitors of “Sort pages by”.",
                }),
              },
            ]}
          />

          <Cards
            name="summary"
            legend={t({
              id: "settings.summary",
              defaultMessage: "Summary in words",
              description:
                "Heading of the choice whether the dashboard begins with a sentence that sums up the numbers.",
            })}
            value={chosen.summary}
            onChange={(summary) => choose({ summary })}
            options={[
              {
                key: "shown",
                icon: <AlignLeftIcon />,
                title: t({
                  id: "settings.show",
                  defaultMessage: "Show",
                  description:
                    "Choice in the settings: show the summary in words.",
                }),
                description: t({
                  id: "settings.showDescription",
                  defaultMessage:
                    "Begins with visitors, the top source and page.",
                  description:
                    "Text below the choice Show: the dashboard begins with a sentence about visitors and the top source and page.",
                }),
              },
              {
                key: "hidden",
                icon: <EyeOffIcon />,
                title: t({
                  id: "settings.hide",
                  defaultMessage: "Hide",
                  description:
                    "Choice in the settings: hide the summary in words.",
                }),
                description: t({
                  id: "settings.hideDescription",
                  defaultMessage:
                    "Begins with the next part. Filters stay at the top.",
                  description:
                    "Text below the choice Hide: the dashboard begins with the part below the summary.",
                }),
              },
            ]}
          />
        </FieldGroup>
      </Section>

      <Section
        id="order"
        title={t({
          id: "settings.order",
          defaultMessage: "Order of the dashboard",
          description:
            "Heading of the settings section where the owner orders the parts of the dashboard.",
        })}
        description={t({
          id: "settings.orderDescription",
          defaultMessage:
            "The parts below the summary. Wide ones take the whole width; the others sit two to a row.",
          description:
            "Text below the heading “Order of the page” in the settings.",
        })}
      >
        <PartOrder
          list={partsIn(chosen.order)}
          hidden={chosen.hidden}
          onChange={(list) => choose({ order: orderOf(list) })}
          onToggle={(key) => choose({ hidden: toggled(chosen.hidden, key) })}
        />
      </Section>

      <Section
        id="ignore"
        title={t({
          id: "settings.ignore",
          defaultMessage: "Leave yourself out",
          description:
            "Heading of the settings section where the owner stops counting their own visits, by device or by IP address.",
        })}
        description={t({
          id: "settings.ignoreDescription",
          defaultMessage:
            "Stop counting your own visits. Those counted before stay.",
          description:
            "Text below the heading “Leave yourself out” in the settings.",
        })}
      >
        <IgnoreSettings sites={sites} />
      </Section>

      <Section
        id="search-console"
        title={t({
          id: "settings.searchConsole",
          defaultMessage: "Search terms",
          description:
            "Heading of the settings section that connects Google Search Console, which tells what people searched for on Google.",
        })}
        description={t({
          id: "settings.searchConsoleDescription",
          defaultMessage:
            "What people searched for on Google before they came, from Google Search Console. Only you see it.",
          description: "Text below the heading Search terms in the settings.",
        })}
      >
        <SearchConsoleSettings />
      </Section>

      <Section
        id="sign-in"
        title={t({
          id: "settings.signIn",
          defaultMessage: "Sign-in",
          description:
            "Heading of the settings section about ways to sign in, such as passkeys and authenticator codes.",
        })}
        description={t({
          id: "settings.signInDescription",
          defaultMessage:
            "Ways that are safer than a password alone. Each change asks for the password.",
          description: "Text below the heading Sign-in in the settings.",
        })}
        last
      >
        <SignInSettings />
      </Section>
      {version && (
        <p className="mt-10 text-xs text-muted-foreground">
          {t(
            {
              id: "settings.version",
              defaultMessage: "GoCounter {version}",
              description:
                "Small line at the end of the settings page. GoCounter is the name of the program; version is such as “0.1.0 (4097064)”.",
            },
            { version }
          )}
        </p>
      )}
    </main>
  )
}

// Each choice is drawn in its own colours.
function ThemeChoice({
  name,
  label,
  description,
}: {
  name: ThemeKey
  label: string
  description: string
}) {
  const id = `theme-${name}`
  return (
    <FieldLabel
      htmlFor={id}
      className="relative overflow-hidden rounded-lg border p-0! has-data-checked:border-ring has-data-checked:ring-2 has-data-checked:ring-ring"
    >
      <span
        data-theme={name}
        className="grid w-full gap-2 bg-background p-3 font-sans text-foreground"
      >
        <span className="flex items-start justify-between gap-2">
          <span className="text-sm font-medium">{label}</span>
          <RadioGroupItem
            value={name}
            id={id}
            aria-describedby={`${id}-says`}
          />
        </span>
        <span aria-hidden className="flex h-7 items-end gap-0.5">
          {[40, 65, 50, 85, 70, 100].map((h, i) => (
            <span
              key={i}
              className="flex-1 rounded-t-[2px] bg-chart-1"
              style={{ height: `${h}%` }}
            />
          ))}
          <span className="ms-1 size-2.5 self-center rounded-full bg-chart-2" />
        </span>
        <span
          id={`${id}-says`}
          className="text-xs leading-snug text-muted-foreground"
        >
          {description}
        </span>
      </span>
    </FieldLabel>
  )
}

function Section({
  id,
  title,
  description,
  last,
  children,
}: {
  id: string
  title: string
  description: string
  last?: boolean
  children: ReactNode
}) {
  return (
    <>
      <Separator />
      <section
        id={id}
        aria-labelledby={`${id}-title`}
        className="grid scroll-mt-16 gap-x-12 gap-y-6 py-10 md:grid-cols-[15rem_minmax(0,1fr)]"
      >
        <div>
          <h2 id={`${id}-title`} className="text-base font-semibold">
            {title}
          </h2>
          <p className="mt-1 text-sm text-pretty text-muted-foreground">
            {description}
          </p>
        </div>
        <div className="min-w-0 md:max-w-xl">{children}</div>
      </section>
      {last && <Separator />}
    </>
  )
}

// A choice of two, with a sentence each.
function Cards<K extends string>({
  name,
  legend,
  value,
  onChange,
  options,
}: {
  name: string
  legend: string
  value: K
  onChange: (key: K) => void
  options: { key: K; icon: ReactNode; title: string; description: string }[]
}) {
  return (
    <FieldSet>
      <FieldLegend variant="label">{legend}</FieldLegend>
      <RadioGroup
        value={value}
        onValueChange={(v) => onChange(v as K)}
        className="sm:grid-cols-2"
      >
        {options.map((o) => (
          <FieldLabel key={o.key} htmlFor={`${name}-${o.key}`}>
            <Field orientation="horizontal">
              <span
                aria-hidden
                className="text-muted-foreground [&_svg]:size-4"
              >
                {o.icon}
              </span>
              <FieldContent>
                <FieldTitle>{o.title}</FieldTitle>
                <FieldDescription>{o.description}</FieldDescription>
              </FieldContent>
              <RadioGroupItem value={o.key} id={`${name}-${o.key}`} />
            </Field>
          </FieldLabel>
        ))}
      </RadioGroup>
    </FieldSet>
  )
}

function SaveStatus({
  saving,
  retry,
}: {
  saving: Saving<Values>
  retry: () => void
}) {
  return (
    <div
      role="status"
      data-state={saving.state}
      className="flex min-h-8 items-center gap-2 text-sm text-muted-foreground"
    >
      {saving.state === "saved" && (
        <>
          <CheckIcon className="size-4" />
          {t({
            id: "settings.saved",
            defaultMessage: "Changes save at once",
            description:
              "Status at the top of the settings page when everything is saved.",
          })}
        </>
      )}
      {saving.state === "saving" && (
        <>
          <LoaderCircleIcon className="size-4 animate-spin motion-reduce:animate-none" />
          {t({
            id: "settings.saving",
            defaultMessage: "Saving…",
            description:
              "Status at the top of the settings page while a change is sent.",
          })}
        </>
      )}
      {saving.state === "failed" && (
        <>
          <span className="text-destructive">
            {t(
              {
                id: "settings.notSaved",
                defaultMessage: "Not saved. {reason}",
                description:
                  "Status at the top of the settings page when a change failed. reason is a sentence from the server, such as “The server did not answer.”",
              },
              { reason: saving.message }
            )}
          </span>
          <Button variant="outline" size="sm" onClick={retry}>
            {t({
              id: "settings.retry",
              defaultMessage: "Try again",
              description:
                "Button next to “Not saved” in the settings that sends the change again.",
            })}
          </Button>
        </>
      )}
    </div>
  )
}
