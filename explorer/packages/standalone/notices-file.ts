// The licence texts of what a built page ships, as NOTICES.txt beside its
// index.html. The text is NOTICES.md whole, which a gate holds current
// (test/licences.test.ts).
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";

export function noticesFile(): Plugin {
  return {
    name: "gragas-notices-file",
    generateBundle() {
      const notices = join(
        dirname(fileURLToPath(import.meta.url)),
        "../../NOTICES.md",
      );
      this.emitFile({
        type: "asset",
        fileName: "NOTICES.txt",
        source: readFileSync(notices, "utf8"),
      });
    },
  };
}
