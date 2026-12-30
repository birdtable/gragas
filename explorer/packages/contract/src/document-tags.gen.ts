// Written by gragas-generate from internal/host/assets/contract/schema/v3/document-tags.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Contract, Text, TextOrEmpty } from "./common.gen.js";

export const TagsDocumentUnitsSuggested = z.strictObject({
  add: TextOrEmpty,
  dependency: Text.nullable().default(null),
  file: Text,
  more: z.number().int().min(1).nullable().default(null),
  rules: z.number().int().min(0),
  tag: Text,
});
export type TagsDocumentUnitsSuggested = z.infer<typeof TagsDocumentUnitsSuggested>;

export const TagsDocumentUnits = z.strictObject({
  dir: Text,
  suggested: z.array(TagsDocumentUnitsSuggested),
});
export type TagsDocumentUnits = z.infer<typeof TagsDocumentUnits>;

export const TagsDocumentUnread = z.strictObject({
  path: Text,
  why: Text,
});
export type TagsDocumentUnread = z.infer<typeof TagsDocumentUnread>;

export const TagsDocumentUnseen = z.strictObject({
  remove: TextOrEmpty,
  tag: Text,
});
export type TagsDocumentUnseen = z.infer<typeof TagsDocumentUnseen>;

/** the tags the files of a project show and its pin does not hold, as bare gragas tags writes them. */
export const TagsDocument = z.strictObject({
  contract: Contract,
  left_out: z.array(Text),
  signs: z.number().int().min(0),
  units: z.array(TagsDocumentUnits),
  unread: z.array(TagsDocumentUnread),
  unseen: z.array(TagsDocumentUnseen),
});
export type TagsDocument = z.infer<typeof TagsDocument>;
