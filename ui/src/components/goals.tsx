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
import { t } from "@/lib/i18n"
import { useEdit } from "@/lib/use-edit"
import type { View } from "@/lib/view"

type Draft = Pick<Goal, "name" | "kind" | "pattern"> & { id?: string }
const fresh: Draft = { name: "", kind: "event", pattern: "" }

const head = "h-8 px-2 text-end font-normal text-muted-foreground"
const cell = "w-px px-2 py-0.5 text-end tabular-nums"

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
            ? t({
                id: "goals.intro",
                defaultMessage:
                  "A goal is something you want visitors to do, such as sign up. With a goal, every list shows which pages and sources lead to it, for past visits too.",
                description:
                  "Text in the empty Goals panel of the dashboard, shown to the owner above an Add goal button.",
              })
            : t({
                id: "goals.none",
                defaultMessage: "No goals.",
                description:
                  "Text in the empty Goals panel, shown to guests of a public dashboard.",
              })}
        </p>
      ) : (
        <Table>
          <TableHeader className="[&_tr]:border-0">
            <TableRow className="hover:bg-transparent">
              <TableHead className={head + " ps-0 text-start"}>
                <span className="sr-only">
                  {t({
                    id: "goals.goal",
                    defaultMessage: "Goal",
                    description:
                      "For screen readers, heading of the column of goal names in the Goals table.",
                  })}
                </span>
              </TableHead>
              <TableHead className={head}>
                {t({
                  id: "goals.visitors",
                  defaultMessage: "Visitors",
                  description:
                    "Column heading in the Goals table: how many visitors reached each goal.",
                })}
              </TableHead>
              <TableHead className={head + " max-sm:hidden"}>
                {t({
                  id: "goals.change",
                  defaultMessage: "Change",
                  description:
                    "Column heading in the Goals table: the change against the period before, such as +12%.",
                })}
              </TableHead>
              <TableHead className={head}>
                {t({
                  id: "goals.share",
                  defaultMessage: "Share",
                  description:
                    "Column heading in the Goals table: the percentage of all visitors who reached each goal. A noun, not the verb.",
                })}
              </TableHead>
              {owner && (
                <TableHead className={head + " pe-0"}>
                  <span className="sr-only">
                    {t({
                      id: "goals.editColumn",
                      defaultMessage: "Edit",
                      description:
                        "For screen readers, heading of the column of pencil buttons in the Goals table.",
                    })}
                  </span>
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
                <TableCell className="max-w-0 py-0.5 ps-0">
                  <button
                    type="button"
                    aria-pressed={g.id === stats.goal}
                    title={t(
                      {
                        id: "goals.show",
                        defaultMessage:
                          "Show {goal} in the lists and the chart",
                        description:
                          "Tooltip on a goal's name in the Goals table. goal is the name the owner gave it, such as Newsletter sign-up.",
                      },
                      { goal: g.name }
                    )}
                    onClick={() => view.setGoal(g.id)}
                    className="flex h-8 w-full cursor-pointer items-center rounded-md px-2 text-start outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset aria-pressed:bg-chart-1/10 aria-pressed:font-medium dark:aria-pressed:bg-chart-1/20"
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
                  <TableCell className={cell + " pe-0"}>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      className="text-muted-foreground"
                      aria-label={t(
                        {
                          id: "goals.edit",
                          defaultMessage: "Edit {goal}",
                          description:
                            "For screen readers, on a pencil button in a row of the Goals table. goal is the name the owner gave it, such as Newsletter sign-up.",
                        },
                        { goal: g.name }
                      )}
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
            className="-ms-0.5 mt-1 text-muted-foreground"
            onClick={() => open(fresh)}
          >
            <PlusIcon />
            {t({
              id: "goals.add",
              defaultMessage: "Add goal",
              description:
                "Button under the Goals panel that opens a dialog to add a goal.",
            })}
          </Button>
          <EditDialog
            edit={edit}
            title={
              draft.id
                ? t({
                    id: "goals.editTitle",
                    defaultMessage: "Edit goal",
                    description: "Title of the dialog that changes a goal.",
                  })
                : t({
                    id: "goals.addTitle",
                    defaultMessage: "Add goal",
                    description: "Title of the dialog that adds a goal.",
                  })
            }
            description={t({
              id: "goals.dialogDescription",
              defaultMessage: "A visitor who reaches it counts once a day.",
              description:
                "Line under the title of the dialog that adds or changes a goal. it is the goal.",
            })}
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

const kindsOfGoal: Goal["kind"][] = ["event", "page"]

// Called while drawing, so that the text is in the language of the page.
function kindText(kind: Goal["kind"]) {
  switch (kind) {
    case "event":
      return {
        label: t({
          id: "goals.kindEvent",
          defaultMessage: "An event happens",
          description:
            "Radio choice under “Reached when” in the goal dialog: the goal counts when the site sends an event, such as a sign-up.",
        }),
        what: t({
          id: "goals.eventName",
          defaultMessage: "Name of the event",
          description:
            "Label of the text field in the goal dialog when the goal is an event.",
        }),
        example: "signup",
        hint: t({
          id: "goals.eventHint",
          defaultMessage:
            "A * stands for anything: subscribe* is every event that begins with subscribe.",
          description:
            "Hint under the event name field of the goal dialog. subscribe is an example event name; keep subscribe* and * as they are.",
        }),
      }
    case "page":
      return {
        label: t({
          id: "goals.kindPage",
          defaultMessage: "A visitor opens a page",
          description:
            "Radio choice under “Reached when” in the goal dialog: the goal counts when a visitor opens a certain page.",
        }),
        what: t({
          id: "goals.pageAddress",
          defaultMessage: "Address of the page",
          description:
            "Label of the text field in the goal dialog when the goal is a page.",
        }),
        example: "/thank-you",
        hint: t({
          id: "goals.pageHint",
          defaultMessage:
            "A * stands for anything: /shop/* is every page in the shop.",
          description:
            "Hint under the page address field of the goal dialog. Keep /shop/* and * as they are.",
        }),
      }
  }
}

function Fields({ draft, stats }: { draft: Draft; stats: Stats }) {
  const [kind, setKind] = useState(draft.kind)
  const { what, example, hint } = kindText(kind)
  return (
    <div className="grid gap-4">
      <div className="grid gap-2">
        <Label htmlFor="goal-name">
          {t({
            id: "goals.name",
            defaultMessage: "Name",
            description: "Label of the name field in the goal dialog.",
          })}
        </Label>
        <Input
          id="goal-name"
          name="name"
          defaultValue={draft.name}
          placeholder={t({
            id: "goals.namePlaceholder",
            defaultMessage: "Newsletter sign-up",
            description: "Example in the empty name field of the goal dialog.",
          })}
          maxLength={60}
          required
          autoComplete="off"
          autoFocus
        />
      </div>
      <fieldset className="grid gap-2">
        <legend className="mb-2 text-sm font-medium">
          {t({
            id: "goals.reachedWhen",
            defaultMessage: "Reached when",
            description:
              "Heading in the goal dialog above two choices: “An event happens” and “A visitor opens a page”.",
          })}
        </legend>
        {kindsOfGoal.map((k) => (
          <label key={k} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name="kind"
              value={k}
              checked={k === kind}
              onChange={() => setKind(k)}
              className="accent-chart-1"
            />
            {kindText(k).label}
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
          {hint}
        </p>
      </div>
    </div>
  )
}
