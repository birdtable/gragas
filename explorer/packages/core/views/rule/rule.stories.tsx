// The rule page in each state a data region has, over the fixture release's
// rows. The region takes plain props, so each story is one state.
import type { Meta, Story } from "../../parts/stories.ts";
import { rowsOf } from "../../test/rows.ts";
import { RuleRegion, states, type RuleRegionProps } from "./rule.tsx";

const file = "rows.json";
const down = {
  kind: "unexpected",
  file,
  message: "the server did not answer",
} as const;
const value = rowsOf();
const base = { id: "go.errors.1", onRetry: (): void => undefined } as const;
const ready = { state: "ready", file, value } as const;

const meta: Meta<RuleRegionProps> = {
  title: "Views/Rule",
  states,
  component: RuleRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<RuleRegionProps>;

export const Default: S = { args: { ...base, region: ready } };
export const Loading: S = {
  args: { ...base, region: { state: "loading", file } },
};
export const Empty: S = {
  args: { ...base, region: { state: "empty", file, why: "no-rows" } },
};
export const Error: S = {
  args: {
    ...base,
    region: { state: "error", file, cause: down, retry: true },
  },
};
export const Phone390: S = { args: { ...base, region: ready } };
export const Stale: S = {
  args: {
    ...base,
    region: {
      state: "stale",
      file,
      value,
      ageMs: 120_000,
      cause: down,
      retry: true,
    },
  },
};
