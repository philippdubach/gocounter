import {
  memo,
  useEffect,
  useMemo,
  useReducer,
  useState,
  type ComponentProps,
} from "react"
import { PartPanel } from "@/components/breakdown"
import { Failure } from "@/components/failure"
import { DemoNote } from "@/components/demo-note"
import { Login } from "@/components/login"
import { MetricsChart } from "@/components/metrics-chart"
import { Look } from "@/lib/look"
import { NoMatch, NoVisits, Setup } from "@/components/no-data"
import { Palette } from "@/components/palette"
import { ReadingCurve } from "@/components/reading-curve"
import { SettingsPage } from "@/components/settings"
import { Summary } from "@/components/summary"
import { Topbar } from "@/components/topbar"
import { Skeleton } from "@/components/ui/skeleton"
import { showTheme } from "@/lib/colors"
import { hiddenIn, partsIn } from "@/lib/parts"
import { t } from "@/lib/i18n"
import { locale, type Period, type Stats } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { useReport } from "@/lib/use-report"
import { useSession } from "@/lib/use-session"
import { cn } from "@/lib/utils"
import { statsURL, useView, type View } from "@/lib/view"
import type { Answer } from "@/machines/answer"
import { nextPalette } from "@/machines/palette"
import { contentOf, type Loaded, type Report } from "@/machines/report"
import type { Settings as Values, Viewer } from "@/machines/session"

export default function App() {
  const { session, retry, signIn, passkey, signOut, ...on } = useSession()
  switch (session.state) {
    case "checking":
      return (
        <main
          data-state="checking"
          className="grid min-h-svh place-items-center"
        >
          {/* Only a slow server gets to show this. */}
          <p
            role="status"
            className="animate-in text-sm text-muted-foreground delay-500 fill-mode-backwards fade-in"
          >
            {t({
              id: "app.connecting",
              defaultMessage: "Connecting…",
              description:
                "Status line in the middle of an empty page while the dashboard waits for a slow server.",
            })}
          </p>
        </main>
      )
    case "failed":
    case "retrying":
      return (
        <main data-state={session.state} className="mx-auto max-w-5xl px-5">
          <Failure
            message={session.message}
            retry={retry}
            busy={session.state === "retrying"}
          />
        </main>
      )
    case "signedOut":
    case "signingIn":
    case "rejected":
    case "codeNeeded":
    case "checkingCode":
    case "codeRejected":
      return (
        <Login
          session={session}
          onSubmit={signIn}
          onPasskey={passkey}
          onBack={on.back}
        />
      )
    case "ready":
      return (
        <Dashboard
          viewer={session.viewer}
          onSignOut={signOut}
          onSignIn={on.askSignIn}
          onSettingsSaved={on.settingsSaved}
          onExpired={on.expired}
        />
      )
  }
}

function Dashboard({
  viewer,
  onSignOut,
  onSignIn,
  onSettingsSaved,
  onExpired,
}: {
  viewer: Viewer
  onSignOut: () => void
  onSignIn: () => void
  onSettingsSaved: (part: Partial<Values>) => void
  onExpired: () => void
}) {
  const view = useView(viewer.sites, viewer.settings.period, viewer.owner)
  const screen = view.screen
  const { report, retry } = useReport(view, onExpired)
  // Every retry does the same, so the first one serves the whole time.
  const [reload] = useState(() => retry)
  // A point of the chart limits the other parts to its time, with an answer of
  // their own; the summary and the chart keep the whole period.
  const narrow: View | null = useMemo(
    () =>
      view.focus && { ...view, period: view.focus, focus: null, unit: null },
    [view]
  )
  const { answer, retry: retryNarrow } = useAnswer<Stats>(
    narrow && statsURL(narrow)
  )
  const below = narrow && { view: narrow, answer, retry: retryNarrow }
  const [palette, dispatchPalette] = useReducer(nextPalette, {
    state: "closed",
  })
  const onSettings = () => view.openSettings()
  const onSecurity = () => view.openSettings("sign-in")

  useEffect(() => showTheme(viewer.settings.theme), [viewer.settings.theme])

  useEffect(() => {
    document.title =
      screen === "settings"
        ? t({
            id: "app.titleSettings",
            defaultMessage: "Settings – GoCounter",
            description:
              "Browser tab title on the settings page. GoCounter is the name of the program.",
          })
        : t(
            {
              id: "app.titleSite",
              defaultMessage: "{site} – GoCounter",
              description:
                "Browser tab title on the dashboard. site is a domain such as example.com; GoCounter is the name of the program.",
            },
            { site: view.site }
          )
  }, [view.site, screen])

  return (
    <div className="min-h-svh" data-screen={screen}>
      <Topbar
        viewer={viewer}
        view={view}
        onSearch={() => dispatchPalette({ type: "open" })}
        onSettings={onSettings}
        onSignOut={onSignOut}
        onSignIn={onSignIn}
      />
      <Palette
        palette={palette}
        dispatch={dispatchPalette}
        viewer={viewer}
        stats={"last" in report ? report.last?.stats : undefined}
        view={view}
        onSignOut={onSignOut}
        onSignIn={onSignIn}
        onSettings={onSettings}
        onSecurity={onSecurity}
      />
      {screen === "settings" ? (
        <SettingsPage
          settings={viewer.settings}
          sites={viewer.sites}
          version={viewer.version}
          view={view}
          onSaved={onSettingsSaved}
        />
      ) : (
        <main
          data-state={report.state}
          aria-busy={report.state === "loading" || report.state === "switching"}
          className="mx-auto max-w-5xl px-5 pt-8 pb-24 sm:px-8.5 sm:pt-12"
        >
          <Body
            report={report}
            retry={reload}
            focus={view.focus}
            below={below}
            owner={viewer.owner}
            settings={viewer.settings}
          />
        </main>
      )}
      {import.meta.env.MODE === "demo" && <DemoNote />}
    </div>
  )
}

// The other parts while a point of the chart is chosen.
type Below = { view: View; answer: Answer<Stats>; retry: () => void }

function Body({
  report,
  retry,
  focus,
  below,
  owner,
  settings,
}: {
  report: Report
  retry: () => void
  focus: Period | null
  below: Below | null
  owner: boolean
  settings: Values
}) {
  switch (report.state) {
    case "loading":
      return <Loading />
    case "failed":
      return (
        <Failure
          message={t(
            {
              id: "app.loadFailed",
              defaultMessage: "Could not load statistics. {reason}",
              description:
                "Error line above an empty dashboard, beside a Try again button. reason is a sentence from the server, in English, such as “The server did not answer.”",
            },
            { reason: report.message }
          )}
          retry={retry}
        />
      )
    case "shown":
    case "switching":
    case "stale":
    case "retrying":
      return (
        <>
          {(report.state === "stale" || report.state === "retrying") && (
            <Failure
              message={t(
                {
                  id: "app.refreshFailed",
                  defaultMessage:
                    "Could not refresh. {reason} These numbers are from {time}.",
                  description:
                    "Error line above numbers that could not be updated, beside a Try again button. reason is a sentence from the server, in English; time is the time they loaded, such as 14:05.",
                },
                { reason: report.message, time: clock(report.last.at) }
              )}
              retry={retry}
              busy={report.state === "retrying"}
            />
          )}
          <div
            className={
              report.state === "switching"
                ? "opacity-50 transition-opacity delay-150"
                : undefined
            }
          >
            <Content
              {...report.last}
              focus={focus}
              below={below}
              owner={owner}
              settings={settings}
              reload={retry}
            />
          </div>
        </>
      )
  }
}

const clock = (at: number) =>
  new Date(at).toLocaleTimeString(locale, {
    hour: "2-digit",
    minute: "2-digit",
  })

// The large parts draw again only when what they show changes, not for each key
// in the search box or while another view loads. So everything given to them
// must keep its identity until then. at, the time of the answer, is only there
// so that each refresh draws them again: the same numbers can show another hour
// or day by then.
type At = { at: number }
const Chart = memo<ComponentProps<typeof MetricsChart> & At>(MetricsChart)
const Part = memo<ComponentProps<typeof PartPanel> & At>(PartPanel)

// view is the one the numbers were loaded for, so the words always match them.
function Content({
  stats,
  view,
  at,
  focus,
  below,
  owner,
  settings,
  reload,
}: Loaded & {
  focus: Period | null
  below: Below | null
  owner: boolean
  settings: Values
  reload: () => void
}) {
  const look = useMemo(
    () => ({
      style: settings.chart,
      gaps: settings.bars === "apart",
      column: settings.column,
      sort: settings.sort,
    }),
    [settings]
  )
  const props = { stats, view, at, owner, reload }
  const answer = below?.answer
  const data = answer && "data" in answer ? answer.data : null
  // Until the first answer for the chosen point, the parts stay, dimmed.
  const partProps =
    below && data ? { ...props, stats: data, view: below.view } : props
  const dim = answer !== undefined && answer.state !== "shown"
  const failed = answer?.state === "failed" ? answer.message : null
  const onePage = view.filters.some(([dim]) => dim === "page")
  switch (contentOf({ stats, view })) {
    case "setup":
      // Only the owner can add the script.
      return owner ? <Setup site={view.site} /> : <NoVisits view={view} />
    case "noMatch":
      return <NoMatch view={view} />
    case "noVisits":
      return <NoVisits view={view} />
    case "report":
      return (
        <Look value={look}>
          <div className="grid gap-12 *:min-w-0">
            <Summary
              stats={stats}
              view={view}
              owner={owner}
              words={settings.summary}
            />
            <div className="grid grid-cols-1 gap-x-14 gap-y-12 md:grid-cols-2">
              {partsIn(settings.order)
                .filter((p) => !hiddenIn(settings.hidden).has(p.key))
                .map(({ key, wide }) => (
                  <div
                    key={key}
                    data-part={key}
                    className={cn(
                      "min-w-0 empty:hidden",
                      wide && "md:col-span-2"
                    )}
                  >
                    {key === "chart" ? (
                      <>
                        <Chart
                          {...props}
                          focus={focus}
                          style={settings.chart}
                          gaps={settings.bars === "apart"}
                        />
                        {failed && (
                          <Failure
                            message={t(
                              {
                                id: "app.focusFailed",
                                defaultMessage:
                                  "Could not load the chosen time. {reason}",
                                description:
                                  "Error line under the main chart after a click on one of its bars, beside a Try again button. reason is a sentence from the server, in English.",
                              },
                              { reason: failed }
                            )}
                            retry={below!.retry}
                          />
                        )}
                      </>
                    ) : failed ? null : (
                      <div
                        className={
                          dim
                            ? "opacity-50 transition-opacity delay-150"
                            : undefined
                        }
                      >
                        {key === "pages" && onePage ? (
                          // The summary already says what the list would.
                          <ReadingCurve depth={partProps.stats.depth} />
                        ) : (
                          <Part part={key} {...partProps} />
                        )}
                      </div>
                    )}
                  </div>
                ))}
            </div>
          </div>
        </Look>
      )
  }
}

function Loading() {
  return (
    <div
      className="grid gap-12"
      aria-label={t({
        id: "app.loading",
        defaultMessage: "Loading",
        description:
          "For screen readers, on grey placeholder blocks while the dashboard loads.",
      })}
    >
      <div className="grid max-w-3xl gap-3">
        <Skeleton className="h-7 w-full" />
        <Skeleton className="h-7 w-2/3" />
      </div>
      <Skeleton className="h-72 w-full" />
      <Skeleton className="h-64 w-full" />
    </div>
  )
}
