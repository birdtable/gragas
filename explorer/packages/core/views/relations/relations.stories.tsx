import type { Meta, Story } from "../../parts/stories.ts";
import { fixtureRows, fixtureTools, snapshot } from "./fixture.ts";
import {
  RelationsRegion,
  states,
  type RelationsRegionProps,
} from "./relations.tsx";

const meta: Meta<RelationsRegionProps> = {
  title: "Views/Relations",
  states,
  component: RelationsRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<RelationsRegionProps>;

const retry = (): void => undefined;
const around = { kind: "rule", id: "go.errors.1" } as const;
const ready = {
  state: "ready",
  file: "rows.json",
  value: fixtureRows,
} as const;
const held = {
  tools: { state: "ready", file: "bundle.json", value: fixtureTools },
  onRetryTools: retry,
} as const;

export const Default: S = {
  args: { region: ready, ...around, ...held, onExpand: retry, onRetry: retry },
};
export const Loading: S = {
  args: {
    region: { state: "loading", file: "rows.json" },
    ...around,
    ...held,
    onRetry: retry,
  },
};
export const Empty: S = {
  args: {
    region: { state: "empty", file: "rows.json", why: "no-rows" },
    ...around,
    ...held,
    onRetry: retry,
  },
};
export const Error: S = {
  args: {
    region: {
      state: "error",
      file: "rows.json",
      cause: snapshot(),
      retry: true,
    },
    ...around,
    ...held,
    onRetry: retry,
  },
};
export const Phone390: S = {
  args: { region: ready, ...around, ...held, onExpand: retry, onRetry: retry },
};
export const Stale: S = {
  args: {
    region: {
      state: "stale",
      file: "rows.json",
      value: fixtureRows,
      ageMs: 120_000,
      cause: snapshot(),
      retry: true,
    },
    ...around,
    ...held,
    onRetry: retry,
  },
};
