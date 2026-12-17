import type { FormEvent, ReactNode } from "react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { t } from "@/lib/i18n"
import { cn } from "@/lib/utils"
import type { Edit } from "@/machines/edit"

// A form to add or change one thing. With onDelete, the thing exists already.
export function EditDialog({
  edit,
  title,
  description,
  onClose,
  onSave,
  onDelete,
  verb = {
    do: t({
      id: "editDialog.save",
      defaultMessage: "Save",
      description:
        "Button at the bottom of a dialog that adds or changes something.",
    }),
    doing: t({
      id: "editDialog.saving",
      defaultMessage: "Saving…",
      description: "The Save button of a dialog while it saves.",
    }),
  },
  className,
  children,
}: {
  edit: Edit<unknown>
  title: string
  description: string
  onClose: () => void
  onSave: (form: FormData) => void
  onDelete?: () => void
  verb?: { do: string; doing: string }
  className?: string
  children: ReactNode
}) {
  const busy = edit.state === "working"
  const task = edit.state === "working" ? edit.task : undefined
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    onSave(new FormData(e.currentTarget))
  }
  return (
    <Dialog
      open={edit.state !== "closed"}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent
        data-state={edit.state}
        showCloseButton={false}
        className={cn("max-h-[90svh] overflow-y-auto", className)}
      >
        <form
          key={edit.opened}
          onSubmit={submit}
          className="grid min-w-0 gap-4"
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          {children}
          <p role="alert" className="text-sm text-destructive empty:hidden">
            {edit.state === "failed" && edit.message}
          </p>
          <DialogFooter>
            {onDelete && (
              <Button
                type="button"
                variant="destructive"
                className="sm:me-auto"
                disabled={busy}
                onClick={onDelete}
              >
                {task === "delete"
                  ? t({
                      id: "editDialog.deleting",
                      defaultMessage: "Deleting…",
                      description:
                        "The Delete button of a dialog while it deletes the thing it shows, such as a goal or a note.",
                    })
                  : t({
                      id: "editDialog.delete",
                      defaultMessage: "Delete",
                      description:
                        "Button at the bottom of a dialog that deletes the thing it shows, such as a goal or a note.",
                    })}
              </Button>
            )}
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={onClose}
            >
              {t({
                id: "editDialog.cancel",
                defaultMessage: "Cancel",
                description:
                  "Button at the bottom of a dialog that closes it without saving.",
              })}
            </Button>
            <Button type="submit" disabled={busy}>
              {task === "save" ? verb.doing : verb.do}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
