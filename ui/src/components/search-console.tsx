import { useRef, useState, type ReactNode } from "react"
import { SearchIcon } from "lucide-react"
import { AnswerPanel } from "@/components/answer-panel"
import { Button } from "@/components/ui/button"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { formats, t } from "@/lib/i18n"
import { post, reason } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"

type Link = {
  account: string // Empty if not connected.
  fixed: boolean // Set with -search-console when the server started.
  sites: string[] // Those Google shows to the account, after a change.
}

// What the last change did. It has no rules, so it needs no machine.
type Change =
  | { state: "none" }
  | { state: "sending" }
  | { state: "added"; account: string; sites: string[] }
  | { state: "failed"; message: string }

const guide =
  "https://github.com/philippdubach/gocounter/blob/main/docs/guide.md#search-terms"

const link = (chunks: ReactNode[]) => (
  <a
    href={guide}
    target="_blank"
    rel="noreferrer"
    className="underline underline-offset-4 hover:text-foreground"
  >
    {chunks}
  </a>
)

// The key file of a Google service account, which lets the dashboard show
// what people searched for.
export function SearchConsoleSettings() {
  const { answer, retry } = useAnswer<Link>("/api/search-console")
  const [change, setChange] = useState<Change>({ state: "none" })
  const file = useRef<HTMLInputElement>(null)

  async function send(url: string, body?: string) {
    setChange({ state: "sending" })
    try {
      const r = await post(url, body)
      if (r.status === 200) {
        const added: Link = await r.json()
        setChange({
          state: "added",
          account: added.account,
          sites: added.sites,
        })
      } else setChange({ state: "none" })
      retry()
    } catch (e) {
      setChange({ state: "failed", message: reason(e) })
    }
  }

  async function choose(chosen: File | undefined) {
    if (file.current) file.current.value = "" // The same file may come again.
    if (chosen) await send("/api/search-console", await chosen.text())
  }

  return (
    <div data-state={answer.state} className="grid gap-3">
      <AnswerPanel
        answer={answer}
        retry={retry}
        loading={t({
          id: "searchConsole.loading",
          defaultMessage: "Loading…",
          description:
            "Shown while the Search Console setting loads in the settings.",
        })}
      >
        {(now) => (
          <Item variant="outline">
            <ItemMedia variant="icon">
              <SearchIcon />
            </ItemMedia>
            <ItemContent>
              <ItemTitle>
                {now.account
                  ? t({
                      id: "searchConsole.connected",
                      defaultMessage: "Connected",
                      description:
                        "Title of the Search Console setting when a key is in place.",
                    })
                  : t({
                      id: "searchConsole.notConnected",
                      defaultMessage: "Not connected",
                      description:
                        "Title of the Search Console setting when there is no key.",
                    })}
              </ItemTitle>
              <ItemDescription className="line-clamp-none break-words">
                {now.account
                  ? now.fixed
                    ? t(
                        {
                          id: "searchConsole.fixed",
                          defaultMessage:
                            "As {account}. The server was started with this key, so change it there.",
                          description:
                            "Text below “Connected” when the key came with the server's -search-console option. account is an email address.",
                        },
                        { account: now.account }
                      )
                    : t(
                        {
                          id: "searchConsole.as",
                          defaultMessage: "As {account}.",
                          description:
                            "Text below “Connected” in the Search Console setting. account is the email address of the service account.",
                        },
                        { account: now.account }
                      )
                  : t(
                      {
                        id: "searchConsole.how",
                        defaultMessage:
                          "Add the key file of a Google service account that may read your site in Search Console. <link>The guide</link> says how to make one.",
                        description:
                          "Text below “Not connected” in the Search Console setting. The link opens the guide, which is in English.",
                      },
                      { link }
                    )}
              </ItemDescription>
            </ItemContent>
            {!now.fixed && (
              <ItemActions>
                <input
                  ref={file}
                  type="file"
                  accept=".json,application/json"
                  hidden
                  onChange={(e) => choose(e.target.files?.[0])}
                />
                {now.account && (
                  <Button
                    variant="destructive"
                    size="sm"
                    disabled={change.state === "sending"}
                    onClick={() => send("/api/search-console/delete")}
                  >
                    {t({
                      id: "searchConsole.remove",
                      defaultMessage: "Remove",
                      description:
                        "Button that removes the Search Console key from GoCounter.",
                    })}
                  </Button>
                )}
                <Button
                  variant={now.account ? "outline" : "default"}
                  size="sm"
                  disabled={change.state === "sending"}
                  onClick={() => file.current?.click()}
                >
                  {change.state === "sending"
                    ? t({
                        id: "searchConsole.checking",
                        defaultMessage: "Checking with Google…",
                        description:
                          "Button label while GoCounter checks a new key with Google.",
                      })
                    : now.account
                      ? t({
                          id: "searchConsole.replace",
                          defaultMessage: "Replace key…",
                          description:
                            "Button that opens a file picker to replace the Search Console key file.",
                        })
                      : t({
                          id: "searchConsole.add",
                          defaultMessage: "Add key file…",
                          description:
                            "Button that opens a file picker for the key file (JSON) of a Google service account.",
                        })}
                </Button>
              </ItemActions>
            )}
          </Item>
        )}
      </AnswerPanel>
      <Outcome change={change} />
    </div>
  )
}

function Outcome({ change }: { change: Change }) {
  switch (change.state) {
    case "none":
    case "sending":
      return null
    case "failed":
      return (
        <p role="alert" className="text-sm text-destructive">
          {change.message}
        </p>
      )
    case "added":
      return (
        <p role="status" className="text-sm text-pretty text-muted-foreground">
          {change.sites.length
            ? t(
                {
                  id: "searchConsole.sees",
                  defaultMessage:
                    "Google lets this account read {sites}. Search terms now show on the dashboard.",
                  description:
                    "Shown after a key was added. sites is a list of domains, such as “example.com and blog.org”.",
                },
                { sites: formats().formatList(change.sites) }
              )
            : t(
                {
                  id: "searchConsole.seesNone",
                  defaultMessage:
                    "Google does not let this account read your sites yet. In Search Console, open Settings, then Users and permissions, and add {account} with restricted access. It can take a few minutes before Google finds a new account.",
                  description:
                    "Shown after a key was added that may not read any site yet. account is an email address. “Settings” and “Users and permissions” are names in Search Console; use the names Google uses in this language.",
                },
                { account: change.account }
              )}
        </p>
      )
  }
}
