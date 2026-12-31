// A project's holds.json as the engine writes it, for the coverage view's tests:
// the fixture release's own name and version, so it is of the page's release.
import type { HoldsValue } from "../data/index.ts";
import { rowsOf } from "./rows.ts";

export function holdsOf(pin?: Partial<HoldsValue["pin"]>): HoldsValue {
  const [page] = rowsOf().rows.identity;
  return {
    contract: "3.3",
    format: 1,
    pin: {
      rulebook: page?.name ?? "",
      version: page?.version ?? "",
      ...pin,
    },
    lock_digest: "",
    made_over: [],
    holds: {
      held: 7,
      half: 2,
      reader: 1,
      reader_by: null,
      required: null,
      open: [
        { rule: "base.errors.1", why: "waits for a place" },
        { rule: "web.forms.3", why: "<b>no tool</b>" },
      ],
    },
    places: [],
    own_unexplained: null,
    left_out: [],
    suppressed: null,
    unjudged: [],
    waivers: [],
  };
}
