import { useCallback, useEffect, useReducer } from "react"
import {
  firstAnswer,
  nextAnswer,
  type Answer,
  type AnswerEvent,
} from "@/machines/answer"
import { get, reason } from "./stats"

// Asks for one address, or for nothing while it is null. wait holds the request
// back for so many milliseconds, for a pause in typing. retry asks again, after a
// failure or a change on the server.
export function useAnswer<T>(url: string | null, wait = 0) {
  const [answer, dispatch] = useReducer(
    nextAnswer as (now: Answer<T>, event: AnswerEvent<T>) => Answer<T>,
    url,
    firstAnswer<T>
  )
  if (answer.url !== url) dispatch({ type: "ask", url })

  useEffect(() => {
    if (url === null) return
    const abort = new AbortController()
    const { signal } = abort
    const timer = setTimeout(async () => {
      try {
        const data = await get<T>(url, signal)
        if (!signal.aborted) dispatch({ type: "loaded", url, data })
      } catch (e) {
        if (signal.aborted) return
        dispatch({ type: "failed", url, message: reason(e) })
      }
    }, wait)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [url, wait, answer.asked])

  const retry = useCallback(() => dispatch({ type: "retry" }), [])
  return { answer, retry }
}
