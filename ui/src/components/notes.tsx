import { PlusIcon } from "lucide-react"
import { EditDialog } from "@/components/edit-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { dayMonth, parseDay, post, ymd, type Note } from "@/lib/stats"
import { useEdit } from "@/lib/use-edit"
import type { View } from "@/lib/view"

// What happened on which day, below the chart that marks these days.
export function Notes({
  notes,
  view,
  reload,
}: {
  notes: Note[]
  view: View
  reload: () => void
}) {
  type Draft = Omit<Note, "id"> & { id?: string }
  const today = ymd(new Date())
  const fresh = {
    day: view.period.to < today ? view.period.to : today,
    text: "",
  }
  const { edit, open, close, run } = useEdit<Draft>(fresh)
  const draft = edit.subject
  const site = "?" + new URLSearchParams({ site: view.site })

  return (
    <div className="mt-3 flex flex-wrap items-center gap-x-1 gap-y-1">
      {notes.map((n) => (
        <Button
          key={n.id}
          variant="ghost"
          size="sm"
          className="max-w-full font-normal"
          aria-label={`Edit note: ${dayMonth(parseDay(n.day))}, ${n.text}`}
          onClick={() => open(n)}
        >
          <span className="text-muted-foreground">
            {dayMonth(parseDay(n.day))}
          </span>
          <span className="truncate">{n.text}</span>
        </Button>
      ))}
      <Button
        variant="ghost"
        size="sm"
        className="text-muted-foreground"
        onClick={() => open(fresh)}
      >
        <PlusIcon />
        Add note
      </Button>
      <EditDialog
        edit={edit}
        title={draft.id ? "Edit note" : "Add note"}
        description="Marks a day in the chart. Only you see it, also if the site is public."
        onClose={close}
        onSave={async (form) => {
          const note = { id: draft.id ?? "", ...Object.fromEntries(form) }
          const save = () => post("/api/note" + site, JSON.stringify(note))
          if (await run("save", save)) reload()
        }}
        onDelete={
          draft.id
            ? async () => {
                const body = JSON.stringify({ id: draft.id })
                const save = () => post("/api/note/delete" + site, body)
                if (await run("delete", save)) reload()
              }
            : undefined
        }
      >
        <div className="grid gap-2">
          <Label htmlFor="note-text">What happened</Label>
          <Input
            id="note-text"
            name="text"
            defaultValue={draft.text}
            placeholder="On the front page of Hacker News"
            maxLength={200}
            required
            autoComplete="off"
            autoFocus
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="note-day">Day</Label>
          <Input
            id="note-day"
            name="day"
            type="date"
            defaultValue={draft.day}
            required
            className="w-44"
          />
        </div>
      </EditDialog>
    </div>
  )
}
