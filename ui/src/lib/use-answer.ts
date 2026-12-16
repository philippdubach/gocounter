import { useEffect, useState } from "react"
import { get, reason } from "./stats"

// What one request brought. A new address starts again; an answer for an older
// one is dropped.
export type Answer<T> =
  | { state: "loading" }
  | { state: "shown"; data: T }
  | { state: "failed"; message: string }

export function useAnswer<T>(url: string): Answer<T> {
  const [last, setLast] = useState<{ url: string; answer: Answer<T> }>()
  useEffect(() => {
    const abort = new AbortController()
    get<T>(url, abort.signal).then(
      (data) => setLast({ url, answer: { state: "shown", data } }),
      (e) => {
        if (abort.signal.aborted) return
        setLast({ url, answer: { state: "failed", message: reason(e) } })
      }
    )
    return () => abort.abort()
  }, [url])
  return last?.url === url ? last.answer : { state: "loading" }
}
