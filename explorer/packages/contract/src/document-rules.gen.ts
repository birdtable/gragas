// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-rules.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Contract, Id, Status, Strength, Text, TextOrEmpty } from "./common.gen.js";

export const RulesDocumentPin = z.strictObject({
  rulebook: Text,
  version: TextOrEmpty,
});
export type RulesDocumentPin = z.infer<typeof RulesDocumentPin>;

export const RulesDocumentSince = z.strictObject({
  ref: Text,
  commit: Text,
});
export type RulesDocumentSince = z.infer<typeof RulesDocumentSince>;

export const RulesDocumentRulesState = z.enum(["checked", "recorded", "text_only", "not_checked", "waiting", "left_out", "not_taken", "gone", "unknown"]);
export type RulesDocumentRulesState = z.infer<typeof RulesDocumentRulesState>;

/** how the project differs: left_out with no last day, waived until a day, own_line, a line of its own linter file that gives the rule something else than the release does, claimed, a line of its pin that names a rule of a tool gragas does not run, or proven, a claimed line whose command proved the rule on this machine; neither holds anything. */
export const RulesDocumentRulesDifferencesKind = z.enum(["left_out", "waived", "own_line", "claimed", "proven"]);
export type RulesDocumentRulesDifferencesKind = z.infer<typeof RulesDocumentRulesDifferencesKind>;

export const RulesDocumentRulesDifferences = z.strictObject({
  kind: RulesDocumentRulesDifferencesKind,
  path: Text,
  reason: TextOrEmpty,
  owner: TextOrEmpty,
  approved_by: TextOrEmpty,
  until: TextOrEmpty,
});
export type RulesDocumentRulesDifferences = z.infer<typeof RulesDocumentRulesDifferences>;

export const RulesDocumentRulesWasTaken = z.enum(["yes", "left_out", "not_taken"]);
export type RulesDocumentRulesWasTaken = z.infer<typeof RulesDocumentRulesWasTaken>;

/** how the project differs: left_out with no last day, waived until a day or claimed; own lines are not told under was. */
export const RulesDocumentRulesWasDifferencesKind = z.enum(["left_out", "waived", "claimed"]);
export type RulesDocumentRulesWasDifferencesKind = z.infer<typeof RulesDocumentRulesWasDifferencesKind>;

export const RulesDocumentRulesWasDifferences = z.strictObject({
  kind: RulesDocumentRulesWasDifferencesKind,
  path: Text,
  reason: TextOrEmpty,
  owner: TextOrEmpty,
  approved_by: TextOrEmpty,
  until: TextOrEmpty,
});
export type RulesDocumentRulesWasDifferences = z.infer<typeof RulesDocumentRulesWasDifferences>;

export const RulesDocumentRulesWas = z.strictObject({
  taken: RulesDocumentRulesWasTaken,
  strength: Strength,
  status: Status,
  differences: z.array(RulesDocumentRulesWasDifferences),
});
export type RulesDocumentRulesWas = z.infer<typeof RulesDocumentRulesWas>;

export const RulesDocumentRules = z.strictObject({
  rule: Id,
  from: Text,
  strength: Strength,
  status: Status,
  state: RulesDocumentRulesState.nullable().default(null),
  partial: z.boolean(),
  why: TextOrEmpty,
  no_tool: TextOrEmpty.default(""),
  differences: z.array(RulesDocumentRulesDifferences),
  was: RulesDocumentRulesWas.nullable().default(null),
});
export type RulesDocumentRules = z.infer<typeof RulesDocumentRules>;

/** each rule of the pinned release once with how this project holds it, as gragas check --list writes it. */
export const RulesDocument = z.strictObject({
  contract: Contract,
  pin: RulesDocumentPin,
  since: RulesDocumentSince.nullable(),
  rules: z.array(RulesDocumentRules),
});
export type RulesDocument = z.infer<typeof RulesDocument>;
