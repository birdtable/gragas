import type { Meta, Story } from "../stories.ts";
import { FilterSheet, states, type FilterSheetProps } from "./filter-sheet.tsx";

const meta: Meta<FilterSheetProps> = {
  title: "Parts/Filter sheet",
  states,
  component: FilterSheet,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<FilterSheetProps>;

const calls = { onOpen: () => undefined, onClose: () => undefined };
const controls = (
  <div role="group" aria-label="Standing">
    <button type="button" className="gr-button gr-target">
      enforced
    </button>
  </div>
);

export const Closed: S = {
  args: { open: false, count: 0, children: controls, ...calls },
};
export const Filtered: S = {
  args: { open: false, count: 2, children: controls, ...calls },
};
export const Open: S = {
  args: { open: true, count: 2, children: controls, ...calls },
};
