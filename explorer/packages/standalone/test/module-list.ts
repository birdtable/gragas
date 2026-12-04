// The module listing of a built output (A53, gates.plants.1): a build hook that
// writes modules.json beside the output, every module each chunk holds, by its
// path. The listing is the gate's, written only by the test configs that add
// this hook, never by the package's own builds. Each module is listed by its
// file URL, so the listing reads the same on every system.
import { isAbsolute } from "node:path";
import { pathToFileURL } from "node:url";
import type { Plugin } from "vite";

export function listModules(): Plugin {
  return {
    name: "gragas-list-modules",
    apply: "build",
    enforce: "post",
    generateBundle(_options, bundle) {
      const ids = new Set<string>();
      for (const out of Object.values(bundle)) {
        if (out.type !== "chunk") continue;
        for (const id of out.moduleIds)
          ids.add(isAbsolute(id) ? pathToFileURL(id).href : id);
      }
      this.emitFile({
        type: "asset",
        fileName: "modules.json",
        source: JSON.stringify([...ids].sort(), null, 2),
      });
    },
  };
}

/** The modules of a listing that belong to the here view (standalone/here). */
export function hereModules(ids: readonly string[]): string[] {
  return ids.filter((id) => /\/packages\/standalone\/src\/here\//.test(id));
}
