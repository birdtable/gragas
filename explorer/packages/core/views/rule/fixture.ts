// The fixture bundle the Go side ships, parsed, for this view's browser
// journey; no hand-written document.
import { BundleDocument, parse } from "@gragas/contract";
import type * as z from "zod";
import bundleText from "../../../../../internal/host/assets/contract/fixture/bundle.json?raw";

type Bundle = z.output<typeof BundleDocument>;

export function bundleOf(): Bundle {
  const parsed = parse(BundleDocument, JSON.parse(bundleText));
  if (parsed.status !== "ok") throw new Error("the fixture must parse");
  return parsed.value;
}
