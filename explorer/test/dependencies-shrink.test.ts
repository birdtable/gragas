// The third-party libraries the explorer's packages ship with are a list that
// only shrinks (web.speed.5): a new one fails here, and so does a line left
// behind by one that went. The bytes of each kind of file are held by
// packages/standalone/test/page.test.ts.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";
import * as z from "zod";

const shipped = [
  "@base-ui/react",
  "@r2wc/react-to-web-component",
  "@tanstack/react-query",
  "@tanstack/react-router",
  "@types/react",
  "dompurify",
  "markdown-it",
  "react",
  "react-dom",
  "use-sync-external-store",
  "zod",
];

const packages = fileURLToPath(new URL("../packages/", import.meta.url));

const ManifestSchema = z.object({
  dependencies: z.record(z.string(), z.string()).default({}),
});

type Deps = Record<string, string>;

/** What the manifests and the list do not agree on. */
function unlisted(
  manifests: readonly Deps[],
  list: readonly string[],
): string[] {
  const used = new Set(
    manifests.flatMap((deps) =>
      Object.entries(deps)
        .filter(([, version]) => !version.startsWith("workspace:"))
        .map(([name]) => name),
    ),
  );
  return [
    ...[...used].filter((n) => !list.includes(n)).map((n) => `${n}: new`),
    ...list.filter((n) => !used.has(n)).map((n) => `${n}: gone, take it off`),
  ];
}

const manifests = readdirSync(packages).map(
  (name) =>
    ManifestSchema.parse(
      JSON.parse(readFileSync(`${packages}${name}/package.json`, "utf8")),
    ).dependencies,
);

it("ships with the listed libraries and no other", () => {
  expect(unlisted(manifests, shipped)).toEqual([]);
});

it("names a planted library, and a line left behind (the plants)", () => {
  expect(unlisted([...manifests, { planted: "1.0.0" }], shipped)).toEqual([
    "planted: new",
  ]);
  expect(unlisted(manifests, [...shipped, "left"])).toEqual([
    "left: gone, take it off",
  ]);
});
