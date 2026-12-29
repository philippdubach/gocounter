import { useEffect, useReducer, type Dispatch } from "react"
import {
  nextSession,
  type Session,
  type SessionEvent,
  type Settings,
  type Viewer,
} from "@/machines/session"
import { t } from "./i18n.ts"
import { passkeySignIn } from "./passkeys"
import { forget, get, HTTPError, post, reason } from "./stats"

const refused = (e: unknown) => e instanceof HTTPError && e.status === 401

async function check(dispatch: Dispatch<SessionEvent>) {
  try {
    dispatch({ type: "sites", viewer: await get<Viewer>("/api/viewer") })
  } catch (e) {
    if (refused(e)) dispatch({ type: "refused" })
    else
      dispatch({
        type: "failed",
        message: t(
          {
            id: "session.notLoaded",
            defaultMessage: "Could not load statistics. {reason}",
            description:
              "Shown in place of the dashboard when it could not load. reason is a sentence such as “The server did not answer. Check that GoCounter is running.”",
          },
          { reason: reason(e) }
        ),
      })
  }
}

export function useSession() {
  const [session, dispatch] = useReducer(
    (now: Session, event: SessionEvent) =>
      nextSession(
        now,
        event,
        t({
          id: "session.noCookie",
          defaultMessage:
            "The browser did not keep the sign-in. Allow cookies for this site.",
          description:
            "Error below the sign-in form when the password was right but the browser dropped the sign-in cookie.",
        })
      ),
    { state: "checking" }
  )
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
      dispatch({ type: "signOut" })
      try {
        await post("/api/logout")
        forget()
        dispatch({ type: "refused" })
      } catch (e) {
        // Signing out elsewhere ended this session already.
        if (refused(e)) return dispatch({ type: "refused" })
        dispatch({
          type: "failed",
          message: t(
            {
              id: "session.stillSignedIn",
              defaultMessage: "You are still signed in. {reason}",
              description:
                "Shown when signing out failed. reason is a sentence such as “The server did not answer. Check that GoCounter is running.”",
            },
            { reason: reason(e) }
          ),
        })
      }
    },
    askSignIn: () => dispatch({ type: "signIn" }),
    back: () => dispatch({ type: "back" }),
    settingsSaved: (settings: Partial<Settings>) =>
      dispatch({ type: "settings", settings }),
    expired: () => dispatch({ type: "refused" }),
  }
}
