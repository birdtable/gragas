// compose.ts is the one file that names every view (arch.ports.13): its list of
// landed views is held to the folders of core/views, the layer layers.yaml
// names, and every one of the eleven has a manifest.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { expect, test } from "vitest";
import { here as hereView, manifests, registered } from "../src/compose.ts";
import * as embed from "../src/compose-embed.ts";
import { HereUnavailablePage } from "../src/here-absent.tsx";
import { HerePage } from "../src/here/here.container.tsx";
import { viewIds } from "../src/views.ts";

const here = fileURLToPath(new URL("..", import.meta.url));
const views = join(here, "../core/views");

function folders(): string[] {
  try {
    return (
      readdirSync(views, { withFileTypes: true })
        .filter((e) => e.isDirectory())
        .map((e) => e.name)
        // A folder holds a landed view once it holds its page (a .tsx file); one
        // with only its pure selectors and their test is a view still to build.
        .filter((name) =>
          readdirSync(join(views, name)).some((f) => f.endsWith(".tsx")),
        )
        .sort()
    );
  } catch {
    return [];
  }
}

test("every view has a manifest, and the landed ones are the folders of core/views", () => {
  expect(Object.keys(manifests).sort()).toEqual([...viewIds].sort());
  expect([...registered].sort()).toEqual(folders());
});

test("core/views is a layer layers.yaml names, and the shell may import it", () => {
  const layers = readFileSync(join(here, "../../../layers.yaml"), "utf8");
  expect(layers).toContain("path: explorer/packages/core/views/*");
});

test("only the composition files and the routes import a view", () => {
  const sources = readdirSync(join(here, "src"), { recursive: true })
    .map(String)
    .filter(
      (f) =>
        /\.tsx?$/.test(f) &&
        f !== "compose.ts" &&
        f !== "compose-embed.ts" &&
        // What a route may take is test/web-rules.test.ts\'s to say.
        !f.startsWith("routes"),
    );
  const offenders = sources.filter((f) =>
    /from\s+"[^"]*core\/views\//.test(
      readFileSync(join(here, "src", f), "utf8"),
    ),
  );
  expect(offenders).toEqual([]);
});

// The iframe entry's composition (A53) repeats compose.ts's eleven rows, since
// importing compose.ts would carry the here view into that entry. Each row is
// the same view: the same page and the same search schema.
test("compose-embed.ts holds the same eleven views as compose.ts", () => {
  expect(Object.keys(embed.manifests)).toEqual(Object.keys(manifests));
  for (const id of viewIds) {
    expect(embed.manifests[id].Page).toBe(manifests[id].Page);
    expect(embed.manifests[id].search).toBe(manifests[id].search);
  }
  expect(embed.registered).toEqual(registered);
  expect(embed.readsReport).toBe(false);
});

test("here is the here view in compose.ts and unavailable in compose-embed.ts", () => {
  expect(hereView.Page).toBe(HerePage);
  expect(embed.here.Page).toBe(HereUnavailablePage);
});

test("compose-embed.ts never imports compose.ts", () => {
  const text = readFileSync(join(here, "src/compose-embed.ts"), "utf8");
  expect(text).not.toMatch(/from\s+"\.\/compose\.ts"/);
});
