// The licence notices of the libraries the folder build inlines, written at the
// head of its file. The texts are NOTICES.md's own sections, which a gate holds
// current (test/licences.test.ts); a bundled library with no section fails the
// build.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";

// sectionsOf is NOTICES.md by its "## name@version" headings.
export function sectionsOf(notices: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const part of notices.split(/^(?=## )/m)) {
    const name = /^## (\S+)\n/.exec(part)?.[1];
    if (name !== undefined) out.set(name, part.trimEnd());
  }
  return out;
}

// bundled is the library a module's path is in, as NOTICES.md heads it, or
// undefined for the workspace's own source.
export function bundled(
  id: string,
  version: (folder: string) => string,
): string | undefined {
  const found = /^(.*\/node_modules\/((?:@[^/]+\/)?[^/@][^/]*))\//.exec(id);
  if (found === null) return undefined;
  const [, folder = "", name = ""] = found;
  return `${name}@${version(folder)}`;
}

export function noticeHead(
  ids: readonly string[],
  notices: string,
  version: (folder: string) => string,
): string {
  const sections = sectionsOf(notices);
  const names = new Set(ids.flatMap((id) => bundled(id, version) ?? []));
  const texts = [...names].sort().map((name) => {
    const text = sections.get(name);
    if (text === undefined)
      throw new Error(
        `NOTICES.md has no section for ${name}, which is bundled`,
      );
    return text;
  });
  return `/*!\n${texts.join("\n\n").replaceAll("*/", "* /")}\n*/\n`;
}

const installed = (folder: string): string => {
  const manifest: unknown = JSON.parse(
    readFileSync(`${folder}/package.json`, "utf8"),
  );
  if (
    typeof manifest === "object" &&
    manifest !== null &&
    "version" in manifest
  )
    return String(manifest.version);
  throw new Error(`${folder}/package.json names no version`);
};

export function folderNotices(): Plugin {
  return {
    name: "gragas-folder-notices",
    generateBundle(_options, bundle) {
      const notices = readFileSync(
        join(dirname(fileURLToPath(import.meta.url)), "../../NOTICES.md"),
        "utf8",
      );
      for (const out of Object.values(bundle)) {
        if (out.type !== "chunk") continue;
        out.code = noticeHead(out.moduleIds, notices, installed) + out.code;
      }
    },
  };
}
