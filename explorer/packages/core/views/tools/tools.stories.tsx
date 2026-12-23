// The tools view in each state a data region has, over the fixture release's
// rows. The body takes plain props, so each story is one state.
import { rowsOf } from "../../test/rows.ts";
import type { Meta, Story } from "../../parts/stories.ts";
import { toolsView } from "./model/selectors.ts";
import { ToolsBody, type ToolsBodyProps } from "./tools.tsx";

const view = toolsView(rowsOf());
const down = {
  kind: "unexpected",
  file: "rows.json",
  message: "the server did not answer",
} as const;
const none = (): void => undefined;
const base = { query: {}, onQuery: none, onRetry: none } as const;

const meta: Meta<ToolsBodyProps> = {
  title: "Views/Tools",
  states: [
    "default",
    "loading",
    "empty",
    "error",
    "stale",
    "disconnected",
    "phone-390",
  ],
  component: ToolsBody,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<ToolsBodyProps>;

export const Default: S = {
  args: {
    ...base,
    state: { state: "ready", file: "rows.json", value: view },
  },
};
export const Loading: S = {
  args: { ...base, state: { state: "loading", file: "rows.json" } },
};
export const Empty: S = {
  args: {
    ...base,
    state: { state: "empty", file: "rows.json", why: "no-rows" },
  },
};
export const Error: S = {
  args: {
    ...base,
    state: {
      state: "error",
      file: "rows.json",
      cause: down,
      retry: true,
    },
  },
};
export const Stale: S = {
  args: {
    ...base,
    state: {
      state: "stale",
      file: "rows.json",
      value: view,
      ageMs: 180_000,
      cause: down,
      retry: true,
    },
  },
};
export const Disconnected: S = {
  args: {
    ...base,
    state: {
      state: "disconnected",
      file: "rows.json",
      at: Date.UTC(2026, 2, 3, 14, 5),
      retry: true,
    },
  },
};
export const Phone390: S = {
  args: {
    ...base,
    state: { state: "ready", file: "rows.json", value: view },
  },
};
