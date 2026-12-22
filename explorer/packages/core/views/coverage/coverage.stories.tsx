import type { Meta, Story } from "../../parts/stories.ts";
import { rowsOf, snapshot } from "./fixture.ts";
import {
  CoverageRegion,
  states,
  type CoverageRegionProps,
} from "./coverage.tsx";

const meta: Meta<CoverageRegionProps> = {
  title: "Views/Coverage",
  states,
  component: CoverageRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<CoverageRegionProps>;

const retry = (): void => undefined;
const ready = {
  state: "ready",
  file: "rows.json",
  value: rowsOf(),
} as const;

export const Default: S = {
  args: { region: ready, chosen: null, onRetry: retry },
};
export const Loading: S = {
  args: {
    region: { state: "loading", file: "rows.json" },
    chosen: null,
    onRetry: retry,
  },
};
export const Empty: S = {
  args: {
    region: { state: "empty", file: "rows.json", why: "no-rows" },
    chosen: null,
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
    chosen: null,
    onRetry: retry,
  },
};
export const Phone390: S = {
  args: { region: ready, chosen: "enforced", onRetry: retry },
};
export const Stale: S = {
  args: {
    region: {
      state: "stale",
      file: "rows.json",
      value: rowsOf(),
      ageMs: 120_000,
      cause: snapshot(),
      retry: true,
    },
    chosen: null,
    onRetry: retry,
  },
};
