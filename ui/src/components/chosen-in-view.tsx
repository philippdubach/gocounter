import { useLayoutEffect, type RefObject } from "react"
import { useCommandState } from "cmdk"

// Keeps the chosen item of a search list in view, and the top of the list in
// view when the first item is chosen, as after every new search. cmdk scrolls
// to the chosen item before the list marks a new one, so after a search it can
// scroll back to the item chosen before; this scrolls again once the list
// shows the new one. Place it inside the Command.
export function ChosenInView({
  list,
  search,
}: {
  list: RefObject<HTMLDivElement | null>
  search: string
}) {
  const chosen = useCommandState((s) => s.value)
  useLayoutEffect(() => {
    const items = list.current?.querySelectorAll<HTMLElement>("[cmdk-item]")
    const item = list.current?.querySelector<HTMLElement>(
      '[cmdk-item][data-selected="true"]'
    )
    if (!item || item === items?.[0]) list.current?.scrollTo({ top: 0 })
    else item.scrollIntoView({ block: "nearest" })
  }, [list, chosen, search])
  return null
}
