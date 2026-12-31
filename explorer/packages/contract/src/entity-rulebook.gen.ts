// Written by gragas-generate from internal/host/assets/contract/schema/v3/entity-rulebook.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Language, Semver, Slug, Text, TextOrEmpty, Url } from "./common.gen.js";

export const RulebookKind = z.enum(["base", "companion", "fork", "archived"]);
export type RulebookKind = z.infer<typeof RulebookKind>;

export const RulebookLicences = z.strictObject({
  rules: Text,
  checker_code: TextOrEmpty.default(""),
  presets: TextOrEmpty.default(""),
});
export type RulebookLicences = z.infer<typeof RulebookLicences>;

export const RulebookGovernanceContribution = z.enum(["open", "proposals", "closed"]);
export type RulebookGovernanceContribution = z.infer<typeof RulebookGovernanceContribution>;

export const RulebookGovernance = z.strictObject({
  contribution: RulebookGovernanceContribution,
  decision_required: z.boolean(),
  trial_releases: z.number().int().min(0),
  review_days: z.number().int().min(1),
});
export type RulebookGovernance = z.infer<typeof RulebookGovernance>;

/** what the rulebook sets for the projects it judges, over gragas's own values. */
export const RulebookSettings = z.strictObject({
  size_guard_tokens: z.number().int().min(1).nullable().default(null),
  copy_threshold_rows: z.number().int().min(1).nullable().default(null),
  agents_max_file_bytes: z.number().int().min(1).nullable().default(null),
  review_max_file_bytes: z.number().int().min(1).nullable().default(null),
});
export type RulebookSettings = z.infer<typeof RulebookSettings>;

/** Rulebook: the identity a document carries (entity, spec 16.1). */
export const Rulebook = z.strictObject({
  name: Slug,
  version: Semver,
  kind: RulebookKind,
  licences: RulebookLicences,
  language: Language,
  docs_url: Url.nullable().default(null),
  explorer_url: Url.nullable().default(null),
  owners: z.array(Text),
  governance: RulebookGovernance,
  format: z.number().int().min(1),
  hand_written_presets: z.array(Slug).default([]),
  settings: RulebookSettings.prefault({}),
  docs_profile: Slug.nullable().default(null),
  successor: Slug.nullable().default(null),
});
export type Rulebook = z.infer<typeof Rulebook>;
