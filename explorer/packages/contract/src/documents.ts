// A key here for each of the contract's document kinds, four in all: the name
// that both the field list and the fixtures know it by.
import { ChangelogDocument } from "./document-changelog.gen.js";
import { PlanDocument } from "./document-plan.gen.js";
import { ProposalDocument } from "./document-proposal.gen.js";
import { SarifDocument } from "./document-sarif.gen.js";

export const documents = {
  changelog: ChangelogDocument,
  sarif: SarifDocument,
  plan: PlanDocument,
  proposal: ProposalDocument,
} as const;

export type DocumentName = keyof typeof documents;

export const documentNames = [
  "changelog",
  "sarif",
  "plan",
  "proposal",
] as const satisfies readonly DocumentName[];
