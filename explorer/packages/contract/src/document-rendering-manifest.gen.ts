// Written by gragas-generate from internal/host/assets/contract/schema/v2/document-rendering-manifest.schema.json; edits are lost, so edit the source and run task gen.

import { z } from "zod";
import { Contract, Digest, Id, Language, Path, Slug, Standing, Text } from "./common.gen.js";

export const RenderingManifestDocumentRenderingsRules = z.strictObject({
  rule: Id,
  standing: Standing,
});
export type RenderingManifestDocumentRenderingsRules = z.infer<typeof RenderingManifestDocumentRenderingsRules>;

export const RenderingManifestDocumentRenderingsAttributionKind = z.enum(["rules", "presets", "checker_code"]);
export type RenderingManifestDocumentRenderingsAttributionKind = z.infer<typeof RenderingManifestDocumentRenderingsAttributionKind>;

export const RenderingManifestDocumentRenderingsAttribution = z.strictObject({
  kind: RenderingManifestDocumentRenderingsAttributionKind,
  licence: Text,
  text: Text,
});
export type RenderingManifestDocumentRenderingsAttribution = z.infer<typeof RenderingManifestDocumentRenderingsAttribution>;

export const RenderingManifestDocumentRenderings = z.strictObject({
  path: Path,
  source_hash: Digest,
  written_hash: Digest,
  language: Language,
  rules: z.array(RenderingManifestDocumentRenderingsRules),
  anchors: z.array(z.string().min(1)).max(10000).default([]),
  omitted: z.array(Text),
  attribution: z.array(RenderingManifestDocumentRenderingsAttribution),
});
export type RenderingManifestDocumentRenderings = z.infer<typeof RenderingManifestDocumentRenderings>;

/** the files a docs export wrote into one folder; the document came after v0.2.0, which ships without it. */
export const RenderingManifestDocument = z.strictObject({
  contract: Contract,
  profile: Slug,
  accepted: z.array(z.array(Text)),
  renderings: z.array(RenderingManifestDocumentRenderings),
});
export type RenderingManifestDocument = z.infer<typeof RenderingManifestDocument>;
