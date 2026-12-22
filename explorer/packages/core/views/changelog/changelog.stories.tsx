import type { Meta, Story } from "../../parts/stories.ts";
import { fixturePage, snapshot } from "./fixture.ts";
import {
  ChangelogRegion,
  states,
  type ChangelogRegionProps,
} from "./changelog.tsx";

const meta: Meta<ChangelogRegionProps> = {
  title: "Views/Changelog",
  states,
  component: ChangelogRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<ChangelogRegionProps>;

const retry = (): void => undefined;
const ready = {
  state: "ready",
  file: "rows.json",
  value: fixturePage(),
} as const;

export const Default: S = { args: { region: ready, onRetry: retry } };
export const Loading: S = {
  args: { region: { state: "loading", file: "rows.json" }, onRetry: retry },
};
export const Empty: S = {
  args: {
    region: { state: "empty", file: "rows.json", why: "no-rows" },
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
    onRetry: retry,
  },
};
export const Retired: S = {
  args: { region: ready, filters: { change: "replaced" }, onRetry: retry },
};
export const Phone390: S = { args: { region: ready, onRetry: retry } };
export const Stale: S = {
  args: {
    region: {
      state: "stale",
      file: "rows.json",
      value: fixturePage(),
      ageMs: 120_000,
      cause: snapshot(),
      retry: true,
    },
    onRetry: retry,
  },
};
