import { useState } from "react"
import { PencilIcon, PlusIcon } from "lucide-react"
import { EditDialog } from "@/components/edit-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { change, count, post, share, type Goal, type Stats } from "@/lib/stats"
import { useEdit } from "@/lib/use-edit"
import type { View } from "@/lib/view"

type Draft = Pick<Goal, "name" | "kind" | "pattern"> & { id?: string }
const fresh: Draft = { name: "", kind: "event", pattern: "" }

const head = "h-8 px-2 text-right font-normal text-muted-foreground"
const cell = "w-px px-2 py-0.5 text-right tabular-nums"

// What the owner hopes visitors do. The lists and the chart follow the goal
// that is chosen here.
export function Goals({
  stats,
  view,
  owner,
  reload,
}: {
  stats: Stats
  view: View
  owner: boolean
  reload: () => void
}) {
  const { edit, open, close, run } = useEdit<Draft>(fresh)
  const draft = edit.subject
  const site = "?" + new URLSearchParams({ site: view.site })

  return (
    <>
      {stats.goals.length === 0 ? (
        <p className="py-6 text-sm text-pretty text-muted-foreground">
          {owner
            ? "A goal is what you hope visitors do, such as signing up. With one, every list shows which pages and sources lead to it, also for the past."
            : "No goals."}
        </p>
      ) : (
        <Table>
          <TableHeader className="[&_tr]:border-0">
            <TableRow className="hover:bg-transparent">
              <TableHead className={head + " pl-0 text-left"}>
                <span className="sr-only">Goal</span>
              </TableHead>
              <TableHead className={head}>Visitors</TableHead>
              <TableHead className={head + " max-sm:hidden"}>Change</TableHead>
              <TableHead className={head}>Share</TableHead>
              {owner && (
                <TableHead className={head + " pr-0"}>
                  <span className="sr-only">Edit</span>
                </TableHead>
              )}
            </TableRow>
          </TableHeader>
          <TableBody>
            {stats.goals.map((g) => (
              <TableRow
                key={g.id}
                className="group border-0 hover:bg-transparent"
              >
                <TableCell className="max-w-0 py-0.5 pl-0">
                  <button
                    type="button"
                    aria-pressed={g.id === stats.goal}
                    title={`Show ${g.name} in the lists and the chart`}
                    onClick={() => view.setGoal(g.id)}
                    className="flex h-8 w-full cursor-pointer items-center rounded-md px-2 text-left outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset aria-pressed:bg-chart-1/10 aria-pressed:font-medium dark:aria-pressed:bg-chart-1/20"
                  >
                    <span className="truncate">{g.name}</span>
                  </button>
                </TableCell>
                <TableCell className={cell}>{count(g.visitors)}</TableCell>
                <TableCell
                  className={cell + " text-muted-foreground max-sm:hidden"}
                >
                  {change(g.visitors, g.previous)}
                </TableCell>
                <TableCell className={cell}>
                  {share(g.visitors, stats.totals.visitors)}
                </TableCell>
                {owner && (
                  <TableCell className={cell + " pr-0"}>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      className="text-muted-foreground"
                      aria-label={`Edit ${g.name}`}
                      onClick={() => open(g)}
                    >
                      <PencilIcon />
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {owner && (
        <>
          <Button
            variant="ghost"
            size="sm"
            className="mt-1 -ml-0.5 text-muted-foreground"
            onClick={() => open(fresh)}
          >
            <PlusIcon />
            Add goal
          </Button>
          <EditDialog
            edit={edit}
            title={draft.id ? "Edit goal" : "Add goal"}
            description="A visitor who reaches it counts once a day."
            onClose={close}
            onSave={async (form) => {
              const goal = { id: draft.id ?? "", ...Object.fromEntries(form) }
              const save = () => post("/api/goal" + site, JSON.stringify(goal))
              if (await run("save", save)) reload()
            }}
            onDelete={
              draft.id
                ? async () => {
                    const body = JSON.stringify({ id: draft.id })
                    const save = () => post("/api/goal/delete" + site, body)
                    if (await run("delete", save)) reload()
                  }
                : undefined
            }
          >
            <Fields draft={draft} stats={stats} />
          </EditDialog>
        </>
      )}
    </>
  )
}

const kinds = {
  event: {
    label: "An event happens",
    what: "Name of the event",
    example: "signup",
  },
  page: {
    label: "A page is opened",
    what: "Address of the page",
    example: "/thank-you",
  },
} satisfies Record<Goal["kind"], object>

function Fields({ draft, stats }: { draft: Draft; stats: Stats }) {
  const [kind, setKind] = useState(draft.kind)
  const { what, example } = kinds[kind]
  return (
    <div className="grid gap-4">
      <div className="grid gap-2">
        <Label htmlFor="goal-name">Name</Label>
        <Input
          id="goal-name"
          name="name"
          defaultValue={draft.name}
          placeholder="Newsletter sign-up"
          maxLength={60}
          required
          autoComplete="off"
          autoFocus
        />
      </div>
      <fieldset className="grid gap-2">
        <legend className="mb-2 text-sm font-medium">Reached when</legend>
        {(Object.keys(kinds) as Goal["kind"][]).map((k) => (
          <label key={k} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name="kind"
              value={k}
              checked={k === kind}
              onChange={() => setKind(k)}
              className="accent-chart-1"
            />
            {kinds[k].label}
          </label>
        ))}
      </fieldset>
      <div className="grid gap-2">
        <Label htmlFor="goal-pattern">{what}</Label>
        <Input
          key={kind}
          id="goal-pattern"
          name="pattern"
          defaultValue={kind === draft.kind ? draft.pattern : ""}
          placeholder={example}
          list="goal-known"
          required
          autoComplete="off"
          aria-describedby="goal-hint"
        />
        <datalist id="goal-known">
          {stats.breakdowns[kind].map((r) => (
            <option key={r.value} value={r.value}>
              {r.title}
            </option>
          ))}
        </datalist>
        <p id="goal-hint" className="text-sm text-muted-foreground">
          A * stands for anything:{" "}
          {kind === "event"
            ? "subscribe* is every event that begins with subscribe."
            : "/shop/* is every page in the shop."}
        </p>
      </div>
    </div>
  )
}
