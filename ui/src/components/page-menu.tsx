import { useState, type FormEvent } from "react"
import { EllipsisIcon, MergeIcon, Trash2Icon } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { locale, post } from "@/lib/stats"
import { t } from "@/lib/i18n"
import { useAnswer } from "@/lib/use-answer"
import { useEdit } from "@/lib/use-edit"
import type { View } from "@/lib/view"
import { openAnswer } from "@/machines/answer"

type PageAction = "delete" | "merge"
type Hits = { views: number; events: number; first: string | null }

// Called while drawing, so that the text is in the language of the page.
function words(action: PageAction) {
  switch (action) {
    case "delete":
      return {
        title: t({
          id: "pageMenu.deleteTitle",
          defaultMessage: "Delete this page’s statistics?",
          description:
            "Title of the dialog that deletes every hit of one page. The page's address stands below it.",
        }),
        run: t({
          id: "pageMenu.delete",
          defaultMessage: "Delete",
          description:
            "Button in the dialog that deletes every hit of one page.",
        }),
        busy: t({
          id: "pageMenu.deleting",
          defaultMessage: "Deleting…",
          description: "The Delete button while the hits are being deleted.",
        }),
      }
    case "merge":
      return {
        title: t({
          id: "pageMenu.mergeTitle",
          defaultMessage: "Merge into another page",
          description:
            "Title of the dialog that moves every hit of one page to another address.",
        }),
        run: t({
          id: "pageMenu.merge",
          defaultMessage: "Merge",
          description:
            "Button in the dialog that moves every hit of one page to another address.",
        }),
        busy: t({
          id: "pageMenu.merging",
          defaultMessage: "Merging…",
          description: "The Merge button while the hits are being moved.",
        }),
      }
  }
}

export function PageMenu({ page, view }: { page: string; view: View }) {
  const { edit, open, close, run } = useEdit<PageAction>("merge")
  const action = edit.subject

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const into = String(new FormData(e.currentTarget).get("into") ?? "").trim()
    const body = JSON.stringify({ site: view.site, path: page, into })
    if (!(await run(action, () => post(`/api/page/${action}`, body)))) return
    if (action === "merge") view.setFilter("page", into)
    else view.removeFilter("page")
  }

  const busy = edit.state === "working"
  const text = words(action)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="icon"
              aria-label={t({
                id: "pageMenu.options",
                defaultMessage: "Page options",
                description:
                  "For screen readers, on the button with three dots beside a page's address that opens a menu.",
              })}
            />
          }
        >
          <EllipsisIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          <DropdownMenuItem onClick={() => open("merge")}>
            <MergeIcon />
            {t({
              id: "pageMenu.mergeItem",
              defaultMessage: "Merge into another page…",
              description:
                "Menu item beside a page's address. It opens a dialog that moves the page's hits to another address.",
            })}
          </DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            onClick={() => open("delete")}
          >
            <Trash2Icon />
            {t({
              id: "pageMenu.deleteItem",
              defaultMessage: "Delete statistics…",
              description:
                "Menu item beside a page's address. It opens a dialog that deletes the page's hits.",
            })}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog
        open={edit.state !== "closed"}
        onOpenChange={(open) => {
          if (!open) close()
        }}
      >
        <DialogContent data-state={edit.state} showCloseButton={false}>
          <form
            key={edit.opened}
            onSubmit={submit}
            className="grid min-w-0 gap-4"
          >
            <DialogHeader>
              <DialogTitle>{text.title}</DialogTitle>
              <DialogDescription render={<div />} className="grid gap-2">
                <p className="font-medium break-all text-foreground">{page}</p>
                <p>
                  <Affected site={view.site} page={page} action={action} />{" "}
                  {t({
                    id: "pageMenu.final",
                    defaultMessage: "This cannot be undone.",
                    description:
                      "Sentence in the dialog that deletes or merges a page, after the one that says how many hits it changes.",
                  })}
                </p>
              </DialogDescription>
            </DialogHeader>
            {action === "merge" && <Target site={view.site} page={page} />}
            <p role="alert" className="text-destructive empty:hidden">
              {edit.state === "failed" && edit.message}
            </p>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={close}
              >
                {t({
                  id: "pageMenu.cancel",
                  defaultMessage: "Cancel",
                  description:
                    "Button that closes the dialog to delete or merge a page without doing it.",
                })}
              </Button>
              <Button
                type="submit"
                variant={action === "delete" ? "destructive" : "default"}
                disabled={busy}
              >
                {busy ? text.busy : text.run}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}

// What was ever counted on a page: the dashboard shows one period, but an edit
// changes all of them. Undefined until known; the dialog works without it.
function useHits(site: string, page: string) {
  const q = new URLSearchParams({ site, path: page })
  const url = page.startsWith("/") ? "/api/page?" + q : null
  const { answer } = useAnswer<Hits>(url, 150)
  return openAnswer(answer)
}

function Affected({
  site,
  page,
  action,
}: {
  site: string
  page: string
  action: PageAction
}) {
  const hits = useHits(site, page)
  if (!hits?.first)
    return action === "delete"
      ? t({
          id: "pageMenu.deletesAll",
          defaultMessage: "Deletes everything ever counted on this page.",
          description:
            "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts.",
        })
      : t({
          id: "pageMenu.movesAll",
          defaultMessage: "Moves everything ever counted on this page.",
          description:
            "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts.",
        })
  const values = {
    views: hits.views,
    events: hits.events,
    since: new Date(hits.first).toLocaleDateString(locale, {
      dateStyle: "long",
    }),
  }
  if (action === "delete")
    return hits.events
      ? t(
          {
            id: "pageMenu.deletesViewsEvents",
            defaultMessage:
              "Deletes {views, plural, one {# view} other {# views}} and {events, plural, one {# event} other {# events}}, everything since {since}.",
            description:
              "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts. since is a date such as 3 March 2025.",
          },
          values
        )
      : t(
          {
            id: "pageMenu.deletesViews",
            defaultMessage:
              "Deletes {views, plural, one {# view} other {# views}}, everything since {since}.",
            description:
              "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts. since is a date such as 3 March 2025.",
          },
          values
        )
  return hits.events
    ? t(
        {
          id: "pageMenu.movesViewsEvents",
          defaultMessage:
            "Moves {views, plural, one {# view} other {# views}} and {events, plural, one {# event} other {# events}}, everything since {since}.",
          description:
            "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts. since is a date such as 3 March 2025.",
        },
        values
      )
    : t(
        {
          id: "pageMenu.movesViews",
          defaultMessage:
            "Moves {views, plural, one {# view} other {# views}}, everything since {since}.",
          description:
            "First sentence of the dialog that deletes a page's hits or moves them to another address. Views are page views; events are things such as a click that the site counts. since is a date such as 3 March 2025.",
        },
        values
      )
}

// Catches typing mistakes: an address without visits may be a new one, or wrong.
function Target({ site, page }: { site: string; page: string }) {
  const [into, setInto] = useState("")
  const hits = useHits(site, into.trim())
  return (
    <div className="grid gap-2">
      <Label htmlFor="into">
        {t({
          id: "pageMenu.into",
          defaultMessage: "Address of the other page",
          description:
            "Label of the text field in the merge dialog, for the address that receives the hits.",
        })}
      </Label>
      <Input
        id="into"
        name="into"
        value={into}
        onChange={(e) => setInto(e.target.value)}
        placeholder="/new-address/"
        required
        pattern="\s*/.*"
        title={t({
          id: "pageMenu.intoFormat",
          defaultMessage: "An address that starts with /",
          description:
            "Shown by the browser when the address in the merge dialog does not start with a slash.",
        })}
        autoComplete="off"
        autoFocus
        aria-describedby="into-found into-hint"
      />
      <p id="into-found" role="status" className="min-h-5">
        {hits &&
          into.trim() !== page &&
          (hits.first
            ? hits.events
              ? t(
                  {
                    id: "pageMenu.targetViewsEvents",
                    defaultMessage:
                      "That page has {views, plural, one {# view} other {# views}} and {events, plural, one {# event} other {# events}}.",
                    description:
                      "Line under the address field of the merge dialog: what was counted on the address typed there. Views are page views; events are things such as a click that the site counts.",
                  },
                  hits
                )
              : t(
                  {
                    id: "pageMenu.targetViews",
                    defaultMessage:
                      "That page has {views, plural, one {# view} other {# views}}.",
                    description:
                      "Line under the address field of the merge dialog: what was counted on the address typed there. Views are page views; events are things such as a click that the site counts.",
                  },
                  hits
                )
            : t({
                id: "pageMenu.targetNew",
                defaultMessage:
                  "Nothing was counted there yet, so this makes a new page.",
                description:
                  "Line under the address field of the merge dialog when that address has no hits yet.",
              }))}
      </p>
      <p id="into-hint" className="text-muted-foreground">
        {t({
          id: "pageMenu.intoHint",
          defaultMessage:
            "New visits to the old address still count there, unless the site redirects them or has a canonical link.",
          description:
            'Hint under the address field of the merge dialog. A canonical link is the HTML tag <link rel="canonical">.',
        })}
      </p>
    </div>
  )
}
