import { useReducer, useState } from "react"
import { XIcon } from "lucide-react"
import { AnswerPanel } from "@/components/answer-panel"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { t } from "@/lib/i18n"
import { post, reason } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { openAnswer } from "@/machines/answer"
import { nextIgnoreChange } from "@/machines/ignore"

type Ignored = {
  here: string // This browser's address, or its IPv6 network.
  ignored: boolean // Whether this browser is left out now.
  fixed: string[] // From -ignore-ip; only the server's start changes them.
  saved: string[]
  tokens: Record<string, string> // Per-site tokens for the skip and count links.
}

const heading = "text-sm font-medium"
const note = "text-sm text-pretty text-muted-foreground"

// Visits the owner leaves out of the counts, such as their own: by device on
// each site, and by address on the server.
export function IgnoreSettings({ sites }: { sites: string[] }) {
  return (
    <div className="grid gap-8">
      <Devices sites={sites} />
      <Addresses />
    </div>
  )
}

// The dashboard is on another address than the sites, so it cannot mark this
// browser there. A link does it on the site itself, read by the script.
function Devices({ sites }: { sites: string[] }) {
  const { answer } = useAnswer<Ignored>("/api/ignore")
  const tokens = openAnswer(answer)?.tokens ?? {}
  return (
    <div className="grid gap-2">
      <h3 className={heading}>
        {t({
          id: "ignore.devices",
          defaultMessage: "Devices",
          description:
            "Heading in the settings above the links that leave one phone or computer out of the counts.",
        })}
      </h3>
      <p className={note}>
        {t({
          id: "ignore.devicesHow",
          defaultMessage:
            "Open the link once in each browser you want left out, on every phone and computer. The other link counts that browser again. Private windows forget it, and so does Safari after seven days without a visit.",
          description:
            "Text in the settings above the links that leave a browser out of the counts. The second link counts it again.",
        })}
      </p>
      <ul className="grid gap-1">
        {sites.map((site) => (
          <li
            key={site}
            className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm"
          >
            <a
              href={
                tokens[site]
                  ? `https://${site}/#gocounter-skip=${tokens[site]}`
                  : undefined
              }
              target="_blank"
              rel="noreferrer"
              className="font-medium underline underline-offset-4"
            >
              {t(
                {
                  id: "ignore.skip",
                  defaultMessage: "Leave this browser out on {site}",
                  description:
                    "Link in the settings that opens the site and leaves the browser that opens it out of the counts. site is a domain such as example.com.",
                },
                { site }
              )}
            </a>
            <a
              href={
                tokens[site]
                  ? `https://${site}/#gocounter-count=${tokens[site]}`
                  : undefined
              }
              target="_blank"
              rel="noreferrer"
              className="text-muted-foreground underline underline-offset-4 hover:text-foreground"
            >
              {t({
                id: "ignore.count",
                defaultMessage: "Count it again",
                description:
                  "Link next to “Leave this browser out on …” in the settings that counts the browser again.",
              })}
            </a>
          </li>
        ))}
      </ul>
    </div>
  )
}

function Addresses() {
  const { answer, retry } = useAnswer<Ignored>("/api/ignore")
  const [change, dispatchChange] = useReducer(nextIgnoreChange, {
    state: "none",
  })
  const [typed, setTyped] = useState("")
  const sending = change.state === "sending"

  // Sends the whole list, which replaces the saved one.
  async function save(list: string[]) {
    dispatchChange({ type: "send" })
    try {
      await post("/api/ignore", JSON.stringify(list))
      dispatchChange({ type: "saved" })
      setTyped("")
      retry()
    } catch (e) {
      dispatchChange({ type: "failed", message: reason(e) })
    }
  }

  return (
    <div data-state={change.state} className="grid gap-2">
      <h3 className={heading}>
        {t({
          id: "ignore.addresses",
          defaultMessage: "Addresses",
          description:
            "Heading in the settings above the IP addresses whose visits are not counted.",
        })}
      </h3>
      <p className={note}>
        {t({
          id: "ignore.addressesHow",
          defaultMessage:
            "Visits from these addresses are not counted, on every site. Most homes and phones get a new address now and then, so check it after a while.",
          description:
            "Text in the settings above the list of IP addresses whose visits are not counted.",
        })}
      </p>
      <AnswerPanel
        answer={answer}
        retry={retry}
        loading={t({
          id: "ignore.loading",
          defaultMessage: "Loading…",
          description:
            "Shown in the settings while the addresses that are not counted load.",
        })}
      >
        {(now) => {
          const add = (address: string) => save([...now.saved, address])
          const typedAdd = (e: { preventDefault: () => void }) => {
            e.preventDefault()
            if (typed.trim()) add(typed.trim())
          }
          return (
            <div className="grid gap-3">
              <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-lg border px-3 py-2 text-sm">
                <span className="min-w-0 break-all">
                  {now.ignored
                    ? t(
                        {
                          id: "ignore.hereIgnored",
                          defaultMessage:
                            "This browser's address, {address}, is left out.",
                          description:
                            "Shown in the settings when the address the browser uses now is not counted. address is an IP address or a network such as 2001:db8::/64.",
                        },
                        { address: now.here }
                      )
                    : t(
                        {
                          id: "ignore.here",
                          defaultMessage:
                            "This browser's address is {address}.",
                          description:
                            "Shown in the settings with the IP address the browser uses now, which is still counted. address is an IP address or a network such as 2001:db8::/64.",
                        },
                        { address: now.here }
                      )}
                </span>
                {!now.ignored && (
                  <Button
                    size="sm"
                    disabled={sending}
                    onClick={() => add(now.here)}
                  >
                    {t({
                      id: "ignore.addHere",
                      defaultMessage: "Leave it out",
                      description:
                        "Button in the settings that stops counting visits from the address the browser uses now.",
                    })}
                  </Button>
                )}
              </div>
              {now.fixed.length + now.saved.length > 0 && (
                <ul
                  aria-label={t({
                    id: "ignore.list",
                    defaultMessage: "Addresses that are not counted",
                    description:
                      "Read by screen readers for the list of IP addresses whose visits are not counted.",
                  })}
                  className="grid divide-y rounded-lg border text-sm"
                >
                  {now.fixed.map((address) => (
                    <li
                      key={"fixed " + address}
                      className="flex min-h-9 flex-wrap items-center justify-between gap-x-4 px-3 py-1.5"
                    >
                      <span className="break-all tabular-nums">{address}</span>
                      <span className="text-muted-foreground">
                        {t({
                          id: "ignore.fixed",
                          defaultMessage: "Set with -ignore-ip",
                          description:
                            "Next to an address in the settings that the server's -ignore-ip option leaves out, so it cannot be removed here. Do not translate -ignore-ip.",
                        })}
                      </span>
                    </li>
                  ))}
                  {now.saved.map((address) => {
                    const label = t(
                      {
                        id: "ignore.remove",
                        defaultMessage: "Count {address} again",
                        description:
                          "Tooltip and screen reader text of the button that removes an address from those that are not counted. address is an IP address or network.",
                      },
                      { address }
                    )
                    return (
                      <li
                        key={address}
                        className="flex min-h-9 items-center justify-between gap-x-4 ps-3 pe-1"
                      >
                        <span className="break-all tabular-nums">
                          {address}
                        </span>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          disabled={sending}
                          aria-label={label}
                          title={label}
                          onClick={() =>
                            save(now.saved.filter((a) => a !== address))
                          }
                        >
                          <XIcon />
                        </Button>
                      </li>
                    )
                  })}
                </ul>
              )}
              <form onSubmit={typedAdd} className="flex gap-2">
                <Input
                  value={typed}
                  onChange={(e) => setTyped(e.target.value)}
                  placeholder="192.0.2.0/24"
                  aria-label={t({
                    id: "ignore.other",
                    defaultMessage: "Another address or network",
                    description:
                      "Read by screen readers for the field where the owner types an IP address or network, such as 192.0.2.0/24, to leave out.",
                  })}
                  spellCheck={false}
                  autoCapitalize="off"
                  className="max-w-64"
                />
                <Button
                  type="submit"
                  variant="outline"
                  disabled={sending || !typed.trim()}
                >
                  {t({
                    id: "ignore.add",
                    defaultMessage: "Add",
                    description:
                      "Button next to the field for an IP address or network in the settings; it leaves that address out of the counts.",
                  })}
                </Button>
              </form>
            </div>
          )
        }}
      </AnswerPanel>
      {change.state === "failed" && (
        <p role="alert" className="text-sm text-destructive">
          {change.message}
        </p>
      )}
    </div>
  )
}
