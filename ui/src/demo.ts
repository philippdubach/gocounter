// The demo at gocounter.philippd.workers.dev has no server. install answers the
// dashboard's requests from files that internal/app/demo.go made with the real
// handlers; both name a file with demoKey. Settings stay in the visitor's browser,
// and nothing else is saved.
import { t } from "@/lib/i18n"
import { demoKey } from "@/lib/demo-key"
import { ymd } from "@/lib/stats"

const savedSettings = "gocounter-demo-settings"

const saved = (): Record<string, string> => {
  try {
    return JSON.parse(localStorage.getItem(savedSettings) ?? "{}")
  } catch {
    return {}
  }
}

const refuse = (status: number, text: string) =>
  new Response(text, { status, headers: { "Content-Type": "text/plain" } })

async function answerPost(path: string, body: BodyInit | null | undefined) {
  switch (path) {
    case "/api/settings":
      try {
        localStorage.setItem(
          savedSettings,
          JSON.stringify({ ...saved(), ...JSON.parse(String(body)) })
        )
      } catch {
        // Private windows may refuse; the page still shows the choice.
      }
      return new Response(null, { status: 204 })
    case "/api/login":
    case "/api/logout":
      return new Response(null, { status: 204 })
  }
  return refuse(
    403,
    t({
      id: "demo.notSaved",
      defaultMessage:
        "The demo saves nothing but the look of the dashboard. In your own GoCounter, this works.",
      description:
        "Error in the demo website, which has no server, after the visitor tried to save something such as a goal or a note.",
    })
  )
}

export function install() {
  const real = window.fetch.bind(window)
  window.fetch = async (input, init) => {
    const url = new URL(
      input instanceof Request ? input.url : String(input),
      location.href
    )
    if (url.origin !== location.origin || !url.pathname.startsWith("/api/"))
      return real(input, init)
    if ((init?.method ?? "GET").toUpperCase() !== "GET")
      return answerPost(url.pathname, init?.body)
    const key = await demoKey(url.pathname, url.searchParams, ymd(new Date()))
    const file = await real(`/demo/${key}.json`, { signal: init?.signal })
    if (!file.ok)
      return refuse(
        404,
        t({
          id: "demo.notCovered",
          defaultMessage:
            "The demo has no answer for this view. It knows the usual periods, three steps back, the last 90 days one by one, and one filter at a time.",
          description:
            "Error in the demo website, which has no server and only answers views that were prepared, such as two filters at once.",
        })
      )
    if (url.pathname !== "/api/viewer") return file
    const viewer = await file.json()
    return Response.json({
      ...viewer,
      settings: { ...viewer.settings, ...saved() },
    })
  }
}
