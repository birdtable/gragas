// The here page in each state its report has, over the fixture report. The
// region takes plain props, so each story is one state.
import type { Meta, Story } from "@gragas/core/parts";
import reportText from "../../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import { HereRegion, type HereRegionProps } from "./here.container.tsx";
import { openedFrom } from "./model/selectors.ts";

const opened = openedFrom(reportText);
if (opened.kind !== "report")
  throw new globalThis.Error("the fixture is no report");
const value = opened.value;
const file = "report.json";
const down = {
  kind: "unexpected",
  file,
  message: "the server did not answer",
} as const;
const base = { against: null, onRetry: (): void => undefined } as const;
const ready = { state: "ready", file, value } as const;

const meta: Meta<HereRegionProps> = {
  title: "Views/Here",
  states: ["default", "loading", "empty", "error", "phone390", "stale"],
  component: HereRegion,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<HereRegionProps>;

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
