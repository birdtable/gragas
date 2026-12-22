// The one build-time name the element knows, read once and typed
// (react.config.1): the bundler writes its value into the script.
import type { DataSource } from "@gragas/core";
import * as z from "zod";

declare global {
  interface ImportMeta {
    readonly env: Readonly<Record<string, unknown>>;
  }
}

const BuildEnvSchema = z.object({
  /** The version of the program the element ships with. */
  VITE_GRAGAS_VERSION: z.string().min(1).optional(),
});

/** The program's version, undefined in a build that was given none. */
const program = BuildEnvSchema.parse(import.meta.env).VITE_GRAGAS_VERSION;

/** Where the element reads from: the folder `base`, held to this version. */
export function pageSource(base: string): DataSource {
  return { base, inline: { read: () => undefined }, program };
}
