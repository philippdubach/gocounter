import { useEffect, useReducer, useState } from "react"
import { nextReport } from "@/machines/report"
import { getKept, HTTPError, reason, type Stats } from "./stats"
import { statsURL, type View } from "./view"
import { edited } from "./use-edit"

const refreshAfter = 60_000

// Loads the open view and refreshes it a minute after each answer. A hidden tab
// waits, and refreshes as soon as someone looks at it again.
export function useReport(view: View, onRefused: () => void) {
  const url = statsURL(view)
  const [report, dispatch] = useReducer(nextReport, {
    state: "loading",
    url,
    seen: [],
  })
  const [attempt, setAttempt] = useState(0)
  if (report.url !== url) dispatch({ type: "open", url })

  useEffect(() => {
    const abort = new AbortController()
    const { signal } = abort
    let timer: ReturnType<typeof setTimeout>

    async function load() {
      try {
        const stats = await getKept<Stats>(url, signal)
        if (signal.aborted) return
        const result = { url, view, stats, at: Date.now() }
        dispatch({ type: "loaded", result })
      } catch (e) {
        if (signal.aborted) return
        if (e instanceof HTTPError && e.status === 401) return onRefused()
        dispatch({ type: "failed", url, message: reason(e) })
      }
      timer = setTimeout(refresh, refreshAfter)
    }
    function refresh() {
      if (!document.hidden) return void load()
      const once = { once: true, signal }
      document.addEventListener("visibilitychange", refresh, once)
    }

    void load()
    return () => {
      abort.abort()
      clearTimeout(timer)
    }
    // view and onRefused change identity on every render; url covers them.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url, attempt])

  useEffect(() => {
    const forget = () => dispatch({ type: "edited" })
    addEventListener(edited, forget)
    return () => removeEventListener(edited, forget)
  }, [])

  const retry = () => {
    dispatch({ type: "retry" })
    setAttempt((n) => n + 1)
  }
  return { report, retry }
}
