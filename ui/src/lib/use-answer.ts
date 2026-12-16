import { useEffect, useReducer, useState } from "react"
import { nextAnswer, type Answer, type AnswerEvent } from "@/machines/answer"
import { get, reason } from "./stats"

// Asks for one address, or for nothing while it is null. wait holds the request
// back for so many milliseconds, for a pause in typing.
export function useAnswer<T>(url: string | null, wait = 0) {
  const [answer, dispatch] = useReducer(
    nextAnswer as (now: Answer<T>, event: AnswerEvent<T>) => Answer<T>,
    url === null ? { state: "idle", url } : { state: "loading", url }
  )
  const [attempt, setAttempt] = useState(0)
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
  }, [url, wait, attempt])

  const retry = () => {
    dispatch({ type: "retry" })
    setAttempt((n) => n + 1)
  }
  return { answer, retry }
}
