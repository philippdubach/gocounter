import { useEffect, useReducer, type Dispatch } from "react"
import { nextSession, type SessionEvent, type Viewer } from "@/machines/session"
import { passkeySignIn } from "./passkeys"
import { get, HTTPError, post, reason } from "./stats"

const refused = (e: unknown) => e instanceof HTTPError && e.status === 401

async function check(dispatch: Dispatch<SessionEvent>) {
  try {
    dispatch({ type: "sites", viewer: await get<Viewer>("/api/viewer") })
  } catch (e) {
    if (refused(e)) dispatch({ type: "refused" })
    else
      dispatch({
        type: "failed",
        message: `Could not load statistics. ${reason(e)}`,
      })
  }
}

export function useSession() {
  const [session, dispatch] = useReducer(nextSession, { state: "checking" })
  useEffect(() => void check(dispatch), [])

  return {
    session,
    retry: () => {
      dispatch({ type: "check" })
      void check(dispatch)
    },
    signIn: async (password: string, code: string) => {
      dispatch({ type: "submit" })
      try {
        const body = JSON.stringify({ password, code })
        const r = await post("/api/login", body)
        // With a body, the password was right but a code is missing.
        if (r.status === 200) return dispatch({ type: "codeNeeded" })
      } catch (e) {
        // Wrong password, too many attempts, or no answer: the reason says it.
        return dispatch({ type: "failed", message: reason(e) })
      }
      await check(dispatch)
    },
    passkey: async () => {
      dispatch({ type: "submit" })
      try {
        await passkeySignIn()
      } catch (e) {
        return dispatch({ type: "failed", message: reason(e) })
      }
      await check(dispatch)
    },
    signOut: async () => {
      try {
        await post("/api/logout")
        dispatch({ type: "refused" })
      } catch (e) {
        dispatch({
          type: "failed",
          message: `You are still signed in. ${reason(e)}`,
        })
      }
    },
    askSignIn: () => dispatch({ type: "signIn" }),
    back: () => dispatch({ type: "back" }),
    changed: (viewer: Viewer) => dispatch({ type: "sites", viewer }),
    expired: () => dispatch({ type: "refused" }),
  }
}
