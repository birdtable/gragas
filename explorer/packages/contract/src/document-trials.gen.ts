// Written by gragas-generate from internal/host/assets/contract/schema/v2/document-trials.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Contract, Id, Semver } from "./common.gen.js";

export const TrialsDocumentTrials = z.strictObject({
  rule_id: Id,
  release: Semver,
});
export type TrialsDocumentTrials = z.infer<typeof TrialsDocumentTrials>;

/** The rules on trial, release by release (document). */
export const TrialsDocument = z.strictObject({
  contract: Contract,
  trials: z.array(TrialsDocumentTrials),
});
export type TrialsDocument = z.infer<typeof TrialsDocument>;
