import { marks, standings } from "@gragas/tokens";
import type { Meta, Story } from "../stories.ts";
import { StatusMark, type StatusMarkProps } from "./status-mark.tsx";

const states = [
  ...standings.map((s) => s.standing),
  ...marks.map((m) => m.mark),
  "status",
  "observation",
] as const;

const meta: Meta<StatusMarkProps> = {
  title: "Parts/Status mark",
  states,
  component: StatusMark,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<StatusMarkProps>;

export const Proposed: S = { args: { standings, standing: "proposed" } };
export const Enforced: S = { args: { standings, standing: "enforced" } };
export const Reviewed: S = { args: { standings, standing: "reviewed" } };
export const Planned: S = { args: { standings, standing: "planned" } };
export const Advisory: S = { args: { standings, standing: "advisory" } };
export const Retired: S = { args: { standings, standing: "retired" } };
export const Trial: S = {
  args: { standings, standing: "enforced", mark: "trial" },
};
export const Blocked: S = {
  args: { standings, standing: "planned", mark: "blocked" },
};
export const Unproven: S = {
  args: { standings, standing: "reviewed", mark: "unproven" },
};
export const Warns: S = {
  args: { standings, standing: "planned", mark: "warns" },
};
export const Status: S = { args: { status: "active" } };
export const Observation: S = { args: { observation: "tighter" } };
