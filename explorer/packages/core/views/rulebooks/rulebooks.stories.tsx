import type { Meta, Story } from "../../parts/stories.ts";
import { fixtureMaps, fixtureRows, snapshot } from "./fixture.ts";
import {
  RulebooksRegion,
  states,
  type RulebooksRegionProps,
} from "./rulebooks.tsx";

const meta: Meta<RulebooksRegionProps> = {
  title: "Views/Rulebooks",
  states,
  component: RulebooksRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<RulebooksRegionProps>;

const retry = (): void => undefined;
const ready = {
  state: "ready",
  file: "rows.json",
  value: fixtureRows,
} as const;
const rest = {
  maps: { state: "ready", file: "bundle.json", value: fixtureMaps },
  onRetry: retry,
  onRetryMaps: retry,
} as const;

export const Default: S = { args: { region: ready, ...rest } };
export const Loading: S = {
  args: { region: { state: "loading", file: "rows.json" }, ...rest },
};
export const Empty: S = {
  args: {
    region: { state: "empty", file: "rows.json", why: "no-rows" },
    ...rest,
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
    ...rest,
  },
};
export const Phone390: S = { args: { region: ready, ...rest } };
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
    ...rest,
  },
};
