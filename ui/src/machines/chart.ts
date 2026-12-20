// The main chart of the dashboard: nothing to draw, a chart, or its table.
//
//   empty ──toggle──▶ empty (the other form is remembered)
//   empty ──measured──▶ chart, or table if that form was chosen while empty
//   chart ──toggle──▶ table    table ──toggle──▶ chart
//   chart, table ──no data──▶ empty (keeps the form that was open)
//
// A view with nothing measured always shows `empty`, whatever the chosen form.
// The chosen form survives an empty metric, so switching metrics keeps it.

export type ChartForm = "chart" | "table"

export type Chart =
  | { state: "empty"; form: ChartForm }
  | { state: "chart" }
  | { state: "table" }

export type ChartEvent =
  { type: "toggle" } | { type: "measured"; measured: boolean }

const formState = (form: ChartForm): Chart =>
  form === "chart" ? { state: "chart" } : { state: "table" }

export function chartOf(measured: boolean, form: ChartForm = "chart"): Chart {
  return measured ? formState(form) : { state: "empty", form }
}

// A click on a point of the chart shows its part of the period in the rest of
// the dashboard, and a click on the point shown already brings back the whole
// period. Both are keys of `at` in the address; null is the whole period.
export function focusAfter(focus: string | null, clicked: string) {
  return focus === clicked ? null : clicked
}

export function nextChart(now: Chart, event: ChartEvent): Chart {
  switch (event.type) {
    case "toggle":
      if (now.state === "empty")
        return {
          state: "empty",
          form: now.form === "chart" ? "table" : "chart",
        }
      return formState(now.state === "chart" ? "table" : "chart")
    case "measured":
      if (event.measured)
        return now.state === "empty" ? formState(now.form) : now
      return now.state === "empty" ? now : { state: "empty", form: now.state }
  }
}
