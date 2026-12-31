// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-holds.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Contract, Date, DigestOrEmpty, Path, ProjectRule, Text, TextOrEmpty } from "./common.gen.js";

export const HoldsDocumentPin = z.strictObject({
  rulebook: Text,
  version: TextOrEmpty,
});
export type HoldsDocumentPin = z.infer<typeof HoldsDocumentPin>;

export const HoldsDocumentMadeOver = z.strictObject({
  path: Path,
  digest: DigestOrEmpty,
});
export type HoldsDocumentMadeOver = z.infer<typeof HoldsDocumentMadeOver>;

export const HoldsDocumentHoldsReaderBy = z.strictObject({
  no_tool: z.number().int().min(0),
  no_check_yet: z.number().int().min(0),
});
export type HoldsDocumentHoldsReaderBy = z.infer<typeof HoldsDocumentHoldsReaderBy>;

export const HoldsDocumentHoldsOpen = z.strictObject({
  rule: ProjectRule,
  why: Text,
});
export type HoldsDocumentHoldsOpen = z.infer<typeof HoldsDocumentHoldsOpen>;

export const HoldsDocumentHoldsRequiredReaderBy = z.strictObject({
  no_tool: z.number().int().min(0),
  no_check_yet: z.number().int().min(0),
});
export type HoldsDocumentHoldsRequiredReaderBy = z.infer<typeof HoldsDocumentHoldsRequiredReaderBy>;

export const HoldsDocumentHoldsRequired = z.strictObject({
  can_fail: z.number().int().min(0),
  no_check: z.number().int().min(0),
  only_warns: z.number().int().min(0),
  no_plugin: z.number().int().min(0),
  not_proven: z.number().int().min(0),
  reader: z.number().int().min(0),
  reader_by: HoldsDocumentHoldsRequiredReaderBy.nullable().default(null),
  not_held: z.number().int().min(0),
  waived: z.number().int().min(0),
  not_compared: z.number().int().min(0),
});
export type HoldsDocumentHoldsRequired = z.infer<typeof HoldsDocumentHoldsRequired>;

export const HoldsDocumentHolds = z.strictObject({
  held: z.number().int().min(0),
  half: z.number().int().min(0),
  reader: z.number().int().min(0),
  reader_by: HoldsDocumentHoldsReaderBy.nullable().default(null),
  open: z.array(HoldsDocumentHoldsOpen),
  required: HoldsDocumentHoldsRequired.nullable().default(null),
});
export type HoldsDocumentHolds = z.infer<typeof HoldsDocumentHolds>;

export const HoldsDocumentPlaces = z.strictObject({
  place: Text,
  values: z.array(Text),
});
export type HoldsDocumentPlaces = z.infer<typeof HoldsDocumentPlaces>;

export const HoldsDocumentSuppressed = z.strictObject({
  rule: ProjectRule,
  count: z.number().int().min(1),
  uncited: z.number().int().min(0),
});
export type HoldsDocumentSuppressed = z.infer<typeof HoldsDocumentSuppressed>;

export const HoldsDocumentUnjudgedAs = z.enum(["parent", "import"]);
export type HoldsDocumentUnjudgedAs = z.infer<typeof HoldsDocumentUnjudgedAs>;

export const HoldsDocumentUnjudged = z.strictObject({
  rulebook: Text,
  as: HoldsDocumentUnjudgedAs,
  rules: z.number().int().min(1).nullable(),
});
export type HoldsDocumentUnjudged = z.infer<typeof HoldsDocumentUnjudged>;

export const HoldsDocumentLeftOut = z.strictObject({
  rule: ProjectRule,
  path: Text,
});
export type HoldsDocumentLeftOut = z.infer<typeof HoldsDocumentLeftOut>;

export const HoldsDocumentWaivers = z.strictObject({
  rule: ProjectRule,
  path: TextOrEmpty,
  until: Date,
});
export type HoldsDocumentWaivers = z.infer<typeof HoldsDocumentWaivers>;

/** how far a project holds the rules that apply to it, as the last whole check found it; the document came after v0.2.0, which ships without it. */
export const HoldsDocument = z.strictObject({
  contract: Contract,
  format: z.number().int().min(1),
  pin: HoldsDocumentPin,
  lock_digest: DigestOrEmpty,
  made_over: z.array(HoldsDocumentMadeOver),
  holds: HoldsDocumentHolds,
  places: z.array(HoldsDocumentPlaces).default([]),
  own_unexplained: z.number().int().min(0).nullable(),
  suppressed: z.array(HoldsDocumentSuppressed).nullable(),
  unjudged: z.array(HoldsDocumentUnjudged),
  left_out: z.array(HoldsDocumentLeftOut),
  waivers: z.array(HoldsDocumentWaivers),
});
export type HoldsDocument = z.infer<typeof HoldsDocument>;
