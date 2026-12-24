// Written by gragas-generate from internal/host/assets/contract/schema/v3/entity-term.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Slug, Text, TextOrEmpty } from "./common.gen.js";
import { Translation } from "./entity-translation.gen.js";

/** written only for a term that is not active. A retired term stays listed and no statement uses it. */
export const TermStatus = z.enum(["active", "retired"]);
export type TermStatus = z.infer<typeof TermStatus>;

/** Term (entity, spec 16.1). */
export const Term = z.strictObject({
  slug: Slug,
  definition: Text,
  literal: TextOrEmpty.default(""),
  status: TermStatus.default("active"),
  translations: z.array(Translation).default([]),
});
export type Term = z.infer<typeof Term>;
