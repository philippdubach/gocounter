import { useEffect, useState, type FormEvent } from "react"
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
import { count, get, locale, post } from "@/lib/stats"
import { useEdit } from "@/lib/use-edit"
import type { View } from "@/lib/view"

type PageAction = "delete" | "merge"
type Hits = { views: number; events: number; first: string | null }

const words: Record<PageAction, { title: string; run: string; busy: string }> =
  {
    delete: {
      title: "Delete this page’s statistics?",
      run: "Delete",
      busy: "Deleting…",
    },
    merge: {
      title: "Merge into another page",
      run: "Merge",
      busy: "Merging…",
    },
  }

export function PageMenu({ page, view }: { page: string; view: View }) {
  const { edit, kept: action, open, close, run } = useEdit<PageAction>("merge")

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const into = String(new FormData(e.currentTarget).get("into") ?? "").trim()
    const body = JSON.stringify({ site: view.site, path: page, into })
    if (!(await run(() => post(`/api/page/${action}`, body)))) return
    if (action === "merge") view.setFilter("page", into)
    else view.removeFilter("page")
  }

  const busy = edit.state === "working"
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button variant="ghost" size="icon" aria-label="Page options" />
          }
        >
          <EllipsisIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          <DropdownMenuItem onClick={() => open("merge")}>
            <MergeIcon />
            Merge into another…
          </DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            onClick={() => open("delete")}
          >
            <Trash2Icon />
            Delete statistics…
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
          <form onSubmit={submit} className="grid min-w-0 gap-4">
            <DialogHeader>
              <DialogTitle>{words[action].title}</DialogTitle>
              <DialogDescription render={<div />} className="grid gap-2">
                <p className="font-medium break-all text-foreground">{page}</p>
                <p>
                  <Affected site={view.site} page={page} action={action} /> This
                  cannot be undone.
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
                Cancel
              </Button>
              <Button
                type="submit"
                variant={action === "delete" ? "destructive" : "default"}
                disabled={busy}
              >
                {busy ? words[action].busy : words[action].run}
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
  const [known, setKnown] = useState<{ key: string; hits: Hits }>()
  const key = new URLSearchParams({ site, path: page }).toString()
  useEffect(() => {
    if (!page.startsWith("/")) return
    const abort = new AbortController()
    // Wait for a pause in typing.
    const timer = setTimeout(() => {
      get<Hits>("/api/page?" + key, abort.signal).then(
        (hits) => setKnown({ key, hits }),
        () => {}
      )
    }, 150)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [key, page])
  return known?.key === key ? known.hits : undefined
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
  const verb = action === "delete" ? "Deletes" : "Moves"
  if (!hits?.first) return <>{verb} everything ever counted on this page.</>
  const since = new Date(hits.first).toLocaleDateString(locale, {
    dateStyle: "long",
  })
  return (
    <>
      {verb} {amount(hits)}, everything since {since}.
    </>
  )
}

const amount = ({ views, events }: Hits) =>
  `${count(views)} ${views === 1 ? "view" : "views"}` +
  (events ? ` and ${count(events)} ${events === 1 ? "event" : "events"}` : "")

// Catches typing mistakes: an address without visits may be a new one, or wrong.
function Target({ site, page }: { site: string; page: string }) {
  const [into, setInto] = useState("")
  const hits = useHits(site, into.trim())
  return (
    <div className="grid gap-2">
      <Label htmlFor="into">Address of the other page</Label>
      <Input
        id="into"
        name="into"
        value={into}
        onChange={(e) => setInto(e.target.value)}
        placeholder="/new-address/"
        required
        pattern="\s*/.*"
        title="An address that starts with /"
        autoComplete="off"
        autoFocus
        aria-describedby="into-found into-hint"
      />
      <p id="into-found" role="status" className="min-h-5">
        {hits &&
          into.trim() !== page &&
          (hits.first
            ? `That page has ${amount(hits)}.`
            : "Nothing was counted there yet, so this makes a new page.")}
      </p>
      <p id="into-hint" className="text-muted-foreground">
        New visits to the old address still count there, unless the site
        redirects them or has a canonical link.
      </p>
    </div>
  )
}
