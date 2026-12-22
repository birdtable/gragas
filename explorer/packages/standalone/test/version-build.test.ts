// Both of this package's builds write the program's version into their script,
// which holds the page's rows to the program that wrote them. Each build runs
// in memory from its own config.
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { afterEach, expect, test, vi } from "vitest";

const root = fileURLToPath(new URL("..", import.meta.url));

afterEach(() => {
  vi.unstubAllEnvs();
});

async function script(config: string): Promise<string> {
  const result = await build({
    root,
    configFile: join(root, config),
    logLevel: "silent",
    build: { write: false },
  });
  const outputs = Array.isArray(result) ? result : [result];
  return outputs
    .flatMap((o) => ("output" in o ? o.output : []))
    .map((o) => (o.type === "chunk" ? o.code : ""))
    .join("");
}

test.each(["vite.config.ts", "vite.embed.config.ts"])(
  "%s writes the version it is given",
  async (config) => {
    vi.stubEnv("VITE_GRAGAS_VERSION", "v9.8.7-planted");
    expect(await script(config)).toContain("v9.8.7-planted");
  },
  120_000,
);
