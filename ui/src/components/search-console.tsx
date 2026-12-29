import { useReducer, useRef, type ReactNode } from "react"
import { SearchIcon } from "lucide-react"
import { AnswerPanel } from "@/components/answer-panel"
import { CopyBlock } from "@/components/copy-block"
import { EditDialog } from "@/components/edit-dialog"
import { Password } from "@/components/security"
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
import { useEdit } from "@/lib/use-edit"
import { nextDns } from "@/machines/dns"
import {
  nextKeyChange,
  type KeyChange,
  type SearchKey,
} from "@/machines/search-key"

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
  const { answer, retry } = useAnswer<SearchKey>("/api/search-console")
  const [change, dispatchChange] = useReducer(nextKeyChange, {
    state: "none",
  })
  const editor = useEdit("") // What the chosen key file holds.
  const file = useRef<HTMLInputElement>(null)

  async function remove() {
    dispatchChange({ type: "send" })
    try {
      await post("/api/search-console/delete")
      dispatchChange({ type: "cleared" })
      retry()
    } catch (e) {
      dispatchChange({ type: "failed", message: reason(e) })
    }
  }

  async function choose(chosen: File | undefined) {
    if (file.current) file.current.value = "" // The same file may come again.
    if (chosen) editor.open(await chosen.text())
  }

  async function add(form: FormData) {
    const password = String(form.get("password"))
    const body = JSON.stringify({ password, key: editor.edit.subject })
    const send = async () => {
      const r = await post("/api/search-console", body)
      const { account, sites }: SearchKey = await r.json()
      dispatchChange({ type: "added", account, sites })
    }
    if (await editor.run("save", send)) retry()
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
          <div className="grid gap-3">
            <Item variant="outline" data-state={change.state}>
              <ItemMedia variant="icon">
                <SearchIcon />
              </ItemMedia>
              <ItemContent>
                <ItemTitle>
                  {now.state === "none"
                    ? t({
                        id: "searchConsole.notConnected",
                        defaultMessage: "Not connected",
                        description:
                          "Title of the Search Console setting when there is no key.",
                      })
                    : t({
                        id: "searchConsole.connected",
                        defaultMessage: "Connected",
                        description:
                          "Title of the Search Console setting when a key is in place.",
                      })}
                </ItemTitle>
                <ItemDescription className="line-clamp-none break-words">
                  <About now={now} />
                </ItemDescription>
              </ItemContent>
              {now.state !== "flag" && (
                <ItemActions>
                  <input
                    ref={file}
                    type="file"
                    accept=".json,application/json"
                    hidden
                    onChange={(e) => choose(e.target.files?.[0])}
                  />
                  {now.state === "stored" && (
                    <Button
                      variant="destructive"
                      size="sm"
                      disabled={change.state === "sending"}
                      onClick={remove}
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
                    variant={now.state === "stored" ? "outline" : "default"}
                    size="sm"
                    disabled={change.state === "sending"}
                    onClick={() => file.current?.click()}
                  >
                    {now.state === "stored"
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
            {now.state !== "none" &&
              now.missing.map((site) => (
                <VerifySite key={site} site={site} onVerified={retry} />
              ))}
          </div>
        )}
      </AnswerPanel>
      <Outcome change={change} />
      <EditDialog
        edit={editor.edit}
        title={t({
          id: "searchConsole.addTitle",
          defaultMessage: "Connect Search Console",
          description:
            "Title of the dialog that asks for the dashboard's password before it adds the chosen Search Console key file.",
        })}
        description={t({
          id: "searchConsole.addDescription",
          defaultMessage:
            "Google checks the key first. The key stays until you remove it, also after you sign out.",
          description:
            "Text of the dialog that adds a Search Console key file, above the password field.",
        })}
        verb={{
          do: t({
            id: "searchConsole.connect",
            defaultMessage: "Connect",
            description:
              "Button of the dialog that adds a Search Console key file.",
          }),
          doing: t({
            id: "searchConsole.checking",
            defaultMessage: "Checking with Google…",
            description:
              "Button label while GoCounter checks a new key with Google.",
          }),
        }}
        onClose={editor.close}
        onSave={add}
      >
        <Password autoFocus />
      </EditDialog>
    </div>
  )
}

// The line below the title: where the key came from, or how to get one.
function About({ now }: { now: SearchKey }) {
  switch (now.state) {
    case "none":
      return t(
        {
          id: "searchConsole.how",
          defaultMessage:
            "Add the key file of a Google service account that may read your site in Search Console. <link>The guide</link> says how to make one.",
          description:
            "Text below “Not connected” in the Search Console setting. The link opens the guide, which is in English.",
        },
        { link }
      )
    case "stored":
      return t(
        {
          id: "searchConsole.as",
          defaultMessage: "As {account}.",
          description:
            "Text below “Connected” in the Search Console setting. account is the email address of the service account.",
        },
        { account: now.account }
      )
    case "flag":
      return t(
        {
          id: "searchConsole.fixed",
          defaultMessage:
            "As {account}. The server was started with this key, so change it there.",
          description:
            "Text below “Connected” when the key came with the server's -search-console option. account is an email address.",
        },
        { account: now.account }
      )
  }
}

function Outcome({ change }: { change: KeyChange }) {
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
                    "Google does not let this account read your sites yet. Verify a site for it with a DNS record below, or add {account} with restricted access in Search Console, under Settings, then Users and permissions.",
                  description:
                    "Shown after a key was added that may not read any site yet. account is an email address. “Settings” and “Users and permissions” are names in Search Console; use the names Google uses in this language.",
                },
                { account: change.account }
              )}
        </p>
      )
  }
}

// One site that Google does not show to the account. A DNS record proves that
// the account owns it, because Google's "Add user" refuses many service accounts.
function VerifySite({
  site,
  onVerified,
}: {
  site: string
  onVerified: () => void
}) {
  const [dns, dispatch] = useReducer(nextDns, { state: "idle", message: "" })
  const query = "?" + new URLSearchParams({ site })

  async function ask() {
    dispatch({ type: "ask" })
    try {
      const r = await post("/api/search-console/record" + query)
      const { record } = (await r.json()) as { record: string }
      dispatch({ type: "record", record })
    } catch (e) {
      dispatch({ type: "failed", message: reason(e) })
    }
  }

  async function check() {
    dispatch({ type: "check" })
    try {
      await post("/api/search-console/verify" + query)
      dispatch({ type: "verified" })
      onVerified()
    } catch (e) {
      dispatch({ type: "failed", message: reason(e) })
    }
  }

  const message =
    dns.state === "idle" || dns.state === "shown" ? dns.message : ""
  return (
    <div
      data-state={dns.state}
      className="grid gap-2 rounded-lg border px-4 py-3 text-sm"
    >
      {dns.state === "verified" ? (
        <p role="status">
          {t(
            {
              id: "searchConsole.verified",
              defaultMessage:
                "{site} is verified. Its search terms show on the dashboard.",
              description:
                "Shown in the Search Console setting after Google found the DNS record. site is a domain such as example.com.",
            },
            { site }
          )}
        </p>
      ) : dns.state === "shown" || dns.state === "checking" ? (
        <>
          <p className="text-pretty">
            {t(
              {
                id: "searchConsole.addRecord",
                defaultMessage:
                  "Add this TXT record for {site} where its DNS is managed, then check. Leave it there: Google looks again now and then.",
                description:
                  "Instructions above a DNS record in the Search Console setting. site is a domain such as example.com. TXT is a kind of DNS record; keep it as is.",
              },
              { site }
            )}
          </p>
          <CopyBlock text={dns.record} />
          <Button
            size="sm"
            className="justify-self-start"
            disabled={dns.state === "checking"}
            onClick={check}
          >
            {dns.state === "checking"
              ? t({
                  id: "searchConsole.checkingRecord",
                  defaultMessage: "Google is looking…",
                  description:
                    "Button label while Google looks up the DNS record in the Search Console setting.",
                })
              : t({
                  id: "searchConsole.check",
                  defaultMessage: "Check",
                  description:
                    "Button in the Search Console setting that asks Google to look up the DNS record that was just added.",
                })}
          </Button>
        </>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <p className="min-w-0 text-pretty text-muted-foreground">
            {t(
              {
                id: "searchConsole.missing",
                defaultMessage: "Google does not show {site} to this account.",
                description:
                  "Shown in the Search Console setting for a site the service account may not read yet. site is a domain such as example.com.",
              },
              { site }
            )}
          </p>
          <Button
            size="sm"
            variant="outline"
            disabled={dns.state === "asking"}
            onClick={ask}
          >
            {dns.state === "asking"
              ? t({
                  id: "searchConsole.asking",
                  defaultMessage: "Asking Google…",
                  description:
                    "Button label while GoCounter asks Google for a DNS record in the Search Console setting.",
                })
              : t({
                  id: "searchConsole.verify",
                  defaultMessage: "Verify with a DNS record",
                  description:
                    "Button in the Search Console setting that asks Google for a DNS record that proves the service account owns the site.",
                })}
          </Button>
        </div>
      )}
      {message && (
        <p role="alert" className="text-destructive">
          {message}
        </p>
      )}
    </div>
  )
}
