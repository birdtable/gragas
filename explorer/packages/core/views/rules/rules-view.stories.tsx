// The rules view's stories: one per state of a data region, and the
// phone width, each a set of props the view is drawn with. Sample data is the
// rows of the fixture release the Go side ships.
import type { Meta, Story } from "../../parts/stories.ts";
import { RulesView, states, type RulesViewProps } from "./rules-view.tsx";
import { fixtureRows } from "./rules-view.fixture.ts";

const meta: Meta<RulesViewProps> = {
  title: "Views/Rules",
  states,
  component: RulesView,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<RulesViewProps>;

const never = (): void => undefined;
const ready = {
  state: "ready",
  file: "rows.json",
  value: fixtureRows,
} as const;

const base = { filters: {}, onFilters: never, onRetry: never } as const;

/** The six states of a data region, each by its own name (ready is the default). */
export const Default: S = { args: { ...base, region: ready } };
export const Loading: S = {
  args: { ...base, region: { state: "loading", file: "rows.json" } },
};
export const Empty: S = {
  args: {
    ...base,
    region: {
      state: "empty",
      file: "rows.json",
      why: "no-rows",
    },
  },
};
export const Error: S = {
  args: {
    ...base,
    region: {
      state: "error",
      file: "rows.json",
      cause: { kind: "unexpected", file: "rows.json", message: "bad json" },
      retry: true,
    },
  },
};
export const Stale: S = {
  args: {
    ...base,
    region: {
      state: "stale",
      file: "rows.json",
      value: fixtureRows,
      ageMs: 300_000,
      cause: { kind: "disconnected", file: "rows.json" },
      retry: true,
    },
  },
};
export const Disconnected: S = {
  args: {
    ...base,
    region: {
      state: "disconnected",
      file: "rows.json",
      at: Date.UTC(2026, 2, 3, 14, 5),
      retry: true,
    },
  },
};

/** Filters in force: the chips, the clear-all and the narrowed counts. */
export const Filtered: S = {
  args: {
    ...base,
    region: ready,
    filters: { part: "go", strength: "must", q: "error" },
  },
};

/** The phone width (390 px): the filters stack and a table scrolls inside its group. */
export const Phone390: S = { args: { ...base, region: ready } };
