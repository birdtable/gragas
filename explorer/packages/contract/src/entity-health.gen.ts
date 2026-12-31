// Written by gragas-generate from internal/host/assets/contract/schema/v3/entity-health.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";

export const HealthNumbersName = z.enum(["rules-held", "entries-explained", "proof-pass-rate", "completeness", "review-currency", "attention-size", "days-to-active-median"]);
export type HealthNumbersName = z.infer<typeof HealthNumbersName>;

export const HealthNumbersReason = z.enum(["no rules", "no rule is active or trial", "the rulebook has no entries", "no proof ran", "a proof is out of date", "no rule is active", "no live rule has a review-by", "no rule went from proposed to active in the history", "the parent's release holds no history"]);
export type HealthNumbersReason = z.infer<typeof HealthNumbersReason>;

export const HealthNumbers = z.strictObject({
  name: HealthNumbersName,
  value: z.number().nullable().default(null),
  reason: HealthNumbersReason.nullable().default(null),
});
export type HealthNumbers = z.infer<typeof HealthNumbers>;

/** The seven health numbers of a release (entity, spec 16.1). */
export const Health = z.strictObject({
  numbers: z.array(HealthNumbers).min(7).max(7),
  resolved: z.boolean().default(false),
});
export type Health = z.infer<typeof Health>;
