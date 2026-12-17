import { PlusIcon } from "lucide-react"
import { EditDialog } from "@/components/edit-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { dayMonth, parseDay, post, ymd, type Note } from "@/lib/stats"
import { t } from "@/lib/i18n"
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
          aria-label={t(
            {
              id: "notes.edit",
              defaultMessage: "Edit note: {day}, {text}",
              description:
                "For screen readers, on a note under the chart that opens it for editing. day is a date such as 3 March; text is what the owner wrote, such as On the front page of Hacker News.",
            },
            { day: dayMonth(parseDay(n.day)), text: n.text }
          )}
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
        {t({
          id: "notes.add",
          defaultMessage: "Add note",
          description:
            "Button under the chart that opens a dialog to add a note to a day.",
        })}
      </Button>
      <EditDialog
        edit={edit}
        title={
          draft.id
            ? t({
                id: "notes.editTitle",
                defaultMessage: "Edit note",
                description: "Title of the dialog that changes a note.",
              })
            : t({
                id: "notes.addTitle",
                defaultMessage: "Add note",
                description: "Title of the dialog that adds a note to a day.",
              })
        }
        description={t({
          id: "notes.dialogDescription",
          defaultMessage:
            "Marks a day in the chart. Only you see it, even on a public site.",
          description:
            "Line under the title of the note dialog. A public site is a dashboard that anyone may read.",
        })}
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
          <Label htmlFor="note-text">
            {t({
              id: "notes.text",
              defaultMessage: "What happened",
              description: "Label of the text field in the note dialog.",
            })}
          </Label>
          <Input
            id="note-text"
            name="text"
            defaultValue={draft.text}
            placeholder={t({
              id: "notes.textPlaceholder",
              defaultMessage: "On the front page of Hacker News",
              description:
                "Example in the empty text field of the note dialog. Hacker News is the name of a website.",
            })}
            maxLength={200}
            required
            autoComplete="off"
            autoFocus
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="note-day">
            {t({
              id: "notes.day",
              defaultMessage: "Day",
              description: "Label of the date field in the note dialog.",
            })}
          </Label>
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
