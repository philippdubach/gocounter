import { EditDialog } from "@/components/edit-dialog"
import { post, presets, type PresetKey } from "@/lib/stats"
import type { useEdit } from "@/lib/use-edit"

// What the owner chooses for the dashboard, on every device and for guests.
export function Settings({
  editor: { edit, close, run },
  onSaved,
}: {
  editor: ReturnType<typeof useEdit<PresetKey>>
  onSaved: (period: PresetKey) => void
}) {
  return (
    <EditDialog
      edit={edit}
      title="Settings"
      description="They hold for all sites, on every device, and for guests of public sites."
      onClose={close}
      onSave={async (form) => {
        const period = form.get("period") as PresetKey
        const save = () => post("/api/settings", JSON.stringify({ period }))
        if (await run("save", save)) onSaved(period)
      }}
    >
      <fieldset className="grid gap-2">
        <legend className="mb-2 text-sm font-medium">
          Open the dashboard with
        </legend>
        {presets.map((p) => (
          <label key={p.key} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name="period"
              value={p.key}
              defaultChecked={p.key === edit.subject}
              className="accent-chart-1"
            />
            {p.label}
          </label>
        ))}
      </fieldset>
    </EditDialog>
  )
}
