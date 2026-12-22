// The tools view in each state a data region has, over the fixture bundle the Go
// side ships. The body takes plain props, so each story is one state.
import { bundleOf, rowsOf } from "../../test/rows.ts";
import type { Meta, Story } from "../../parts/stories.ts";
import { toolsView } from "./selectors.ts";
import { ToolsBody, type ToolsBodyProps } from "./tools.tsx";

const bundle = bundleOf();
const view = toolsView(rowsOf(bundle).rows, bundle.presets);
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
    "ready",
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

export const Ready: S = {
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
    state: { state: "disconnected", file: "rows.json", retry: true },
  },
};
export const Phone390: S = {
  args: {
    ...base,
    state: { state: "ready", file: "rows.json", value: view },
  },
};
