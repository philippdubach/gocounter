import { useEffect, useState } from "react"
import { Fields, Pages, Panels } from "@/components/breakdown"
import { Failure } from "@/components/failure"
import { Login } from "@/components/login"
import { MetricsChart } from "@/components/metrics-chart"
import { NoMatch, NoVisits, Setup } from "@/components/no-data"
import { Palette, type PaletteState } from "@/components/palette"
import { ReadingCurve } from "@/components/reading-curve"
import { Security } from "@/components/security"
import { Settings } from "@/components/settings"
import { Summary } from "@/components/summary"
import { Topbar } from "@/components/topbar"
import { Skeleton } from "@/components/ui/skeleton"
import { locale } from "@/lib/stats"
import { useEdit } from "@/lib/use-edit"
import { useReport } from "@/lib/use-report"
import { useSession } from "@/lib/use-session"
import { useView } from "@/lib/view"
import { contentOf, type Loaded, type Report } from "@/machines/report"
import type { Viewer } from "@/machines/session"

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
            Connecting…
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
          onChanged={on.changed}
          onExpired={on.expired}
        />
      )
  }
}

function Dashboard({
  viewer,
  onSignOut,
  onSignIn,
  onChanged,
  onExpired,
}: {
  viewer: Viewer
  onSignOut: () => void
  onSignIn: () => void
  onChanged: (viewer: Viewer) => void
  onExpired: () => void
}) {
  const view = useView(viewer.sites, viewer.period)
  const { report, retry } = useReport(view, onExpired)
  const [palette, setPalette] = useState<PaletteState>({ state: "closed" })
  const settings = useEdit(viewer.period)
  const onSettings = () => settings.open(viewer.period)
  const [security, setSecurity] = useState<"closed" | "open">("closed")
  const onSecurity = () => setSecurity("open")

  useEffect(() => {
    document.title = `${view.site} – GoCounter`
  }, [view.site])

  return (
    <div className="min-h-svh">
      <Topbar
        viewer={viewer}
        view={view}
        onSearch={() => setPalette({ state: "open", search: "" })}
        onSettings={onSettings}
        onSecurity={onSecurity}
        onSignOut={onSignOut}
        onSignIn={onSignIn}
      />
      <Palette
        palette={palette}
        setPalette={setPalette}
        viewer={viewer}
        stats={"last" in report ? report.last?.stats : undefined}
        view={view}
        onSignOut={onSignOut}
        onSignIn={onSignIn}
        onSettings={onSettings}
        onSecurity={onSecurity}
      />
      <Settings
        editor={settings}
        onSaved={(period) => {
          onChanged({ ...viewer, period })
          view.clearPeriod() // Show what was chosen.
        }}
      />
      <Security
        open={security === "open"}
        onClose={() => setSecurity("closed")}
      />
      <main
        data-state={report.state}
        aria-busy={report.state === "loading" || report.state === "switching"}
        className="mx-auto max-w-5xl px-5 pt-8 pb-24 sm:px-8.5 sm:pt-12"
      >
        <Body report={report} retry={retry} owner={viewer.owner} />
      </main>
    </div>
  )
}

function Body({
  report,
  retry,
  owner,
}: {
  report: Report
  retry: () => void
  owner: boolean
}) {
  switch (report.state) {
    case "loading":
      return <Loading />
    case "failed":
      return (
        <Failure
          message={`Could not load statistics. ${report.message}`}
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
              message={`Could not refresh. ${report.message} These numbers are from ${clock(report.last.at)}.`}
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
            <Content {...report.last} owner={owner} reload={retry} />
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

// view is the one the numbers were loaded for, so the words always match them.
function Content({
  stats,
  view,
  owner,
  reload,
}: Loaded & { owner: boolean; reload: () => void }) {
  const props = { stats, view, owner, reload }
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
        <div className="grid gap-12 *:min-w-0">
          <Summary stats={stats} view={view} owner={owner} />
          <MetricsChart {...props} />
          {/* With one page open, the summary already says what this list would. */}
          {view.filters.some(([dim]) => dim === "page") ? (
            <ReadingCurve depth={stats.depth} />
          ) : (
            <Pages {...props} />
          )}
          <Fields {...props} />
          <Panels {...props} />
        </div>
      )
  }
}

function Loading() {
  return (
    <div className="grid gap-12" aria-label="Loading">
      <div className="grid max-w-3xl gap-3">
        <Skeleton className="h-7 w-full" />
        <Skeleton className="h-7 w-2/3" />
      </div>
      <Skeleton className="h-72 w-full" />
      <Skeleton className="h-64 w-full" />
    </div>
  )
}
