import { EditDialog } from "@/components/edit-dialog"
import { PartOrder } from "@/components/part-order"
import { post, presets } from "@/lib/stats"
import type { useEdit } from "@/lib/use-edit"
import type { Settings as Values } from "@/machines/session"

const charts = [
  { key: "line", label: "Line" },
  { key: "bars", label: "Bars" },
] as const
const summaries = [
  { key: "shown", label: "Show" },
  { key: "hidden", label: "Hide" },
] as const

// What the owner chooses for the dashboard, on every device and for guests.
export function Settings({
  editor: { edit, close, run },
  onSaved,
}: {
  editor: ReturnType<typeof useEdit<Values>>
  onSaved: (settings: Values) => void
}) {
  return (
    <EditDialog
      edit={edit}
      title="Settings"
      description="They hold for all sites, on every device, and for guests of public sites."
      className="sm:max-w-xl"
      onClose={close}
      onSave={async (form) => {
        const chosen = Object.fromEntries(form) as Values
        const save = () => post("/api/settings", JSON.stringify(chosen))
        if (await run("save", save)) onSaved(chosen)
      }}
    >
      <div className="grid gap-x-10 gap-y-6 sm:grid-cols-2">
        <div className="grid content-start gap-6">
          <Choice
            name="period"
            legend="Open the dashboard with"
            options={presets}
            chosen={edit.subject.period}
          />
          <Choice
            name="chart"
            legend="Draw the chart as"
            options={charts}
            chosen={edit.subject.chart}
          />
          <Choice
            name="summary"
            legend="Summary in words at the top"
            options={summaries}
            chosen={edit.subject.summary}
          />
        </div>
        <PartOrder name="order" order={edit.subject.order} />
      </div>
    </EditDialog>
  )
}

function Choice({
  name,
  legend,
  options,
  chosen,
}: {
  name: keyof Values
  legend: string
  options: readonly { key: string; label: string }[]
  chosen: string
}) {
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 text-sm font-medium">{legend}</legend>
      {/* Two fit next to each other, which keeps the dialog short on phones. */}
      <div className={options.length > 2 ? "grid gap-2" : "flex gap-6"}>
        {options.map((o) => (
          <label key={o.key} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name={name}
              value={o.key}
              defaultChecked={o.key === chosen}
              className="accent-chart-1"
            />
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
