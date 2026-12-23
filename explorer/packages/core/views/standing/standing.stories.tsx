// The standing view in each state a data region has, over the fixture's rows. The body takes plain props, so each story is one state.
import type { Meta, Story } from "../../parts/stories.ts";
import { rowsOf } from "../../test/rows.ts";
import { standingView } from "./model/selectors.ts";
import { StandingBody, type StandingBodyProps } from "./standing.tsx";

const view = standingView(rowsOf().rows);
const down = {
  kind: "unexpected",
  file: "rows.json",
  message: "the server did not answer",
} as const;
const none = (): void => undefined;
const base = { query: {}, onQuery: none, onRetry: none } as const;

const meta: Meta<StandingBodyProps> = {
  title: "Views/Standing",
  states: [
    "default",
    "loading",
    "empty",
    "error",
    "stale",
    "disconnected",
    "embedded",
    "phone-390",
  ],
  component: StandingBody,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<StandingBodyProps>;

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
export const Embedded: S = {
  args: {
    ...base,
    embedded: true,
    state: { state: "ready", file: "rows.json", value: view },
  },
};
export const Phone390: S = {
  args: {
    ...base,
    state: { state: "ready", file: "rows.json", value: view },
  },
};
