import { useCallback, useEffect, useReducer } from "react"
import { nextRefresh } from "@/machines/refresh"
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
  const [refresh, dispatchRefresh] = useReducer(nextRefresh, {
    state: "asking",
    asked: 1,
  })
  if (report.url !== url) {
    dispatch({ type: "open", url })
    dispatchRefresh({ type: "ask" })
  }

  useEffect(() => {
    const abort = new AbortController()
    const { signal } = abort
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
      dispatchRefresh({ type: "answered" })
    }
    void load()
    return () => abort.abort()
    // view and onRefused change identity on every render; url covers them.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url, refresh.asked])

  useEffect(() => {
    switch (refresh.state) {
      case "asking":
        return
      case "resting": {
        const due = () =>
          dispatchRefresh({ type: "due", hidden: document.hidden })
        const timer = setTimeout(due, refreshAfter)
        return () => clearTimeout(timer)
      }
      case "away": {
        const look = () => {
          if (!document.hidden) dispatchRefresh({ type: "seen" })
        }
        document.addEventListener("visibilitychange", look)
        return () => document.removeEventListener("visibilitychange", look)
      }
    }
  }, [refresh.state])

  useEffect(() => {
    const forget = () => dispatch({ type: "edited" })
    addEventListener(edited, forget)
    return () => removeEventListener(edited, forget)
  }, [])

  // Keeps its identity, so that the large parts do not draw again for it.
  const retry = useCallback(() => {
    dispatch({ type: "retry" })
    dispatchRefresh({ type: "ask" })
  }, [])
  return { report, refresh: refresh.state, retry }
}
