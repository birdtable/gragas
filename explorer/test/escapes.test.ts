// The escapes from the type system in our sources and tests are counted per kind
// (ts.type-safety.9), and escapes.json holds the counts, which only fall: one
// more is red, and one fewer asks for the lower number.
import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { type Escapes, escapes, type Kind, kinds, none } from "./escapes.ts";
import { found } from "./subject.ts";

const explorer = fileURLToPath(new URL("../", import.meta.url));

/** Every source and test under a folder of explorer/, none of them built. */
function under(folder: string): string[] {
  return readdirSync(path.join(explorer, folder), {
    withFileTypes: true,
  }).flatMap((entry) => {
    const at = folder === "." ? entry.name : `${folder}/${entry.name}`;
    if (!entry.isDirectory()) return [at];
    return /^(node_modules|dist|dist-embed|dist-folder|coverage|\..+)$/.test(
      entry.name,
    ) &&
      !at.startsWith("packages/core/views/") &&
      entry.name !== ".storybook"
      ? []
      : under(at);
  });
}

function options(config: string): ts.ParsedCommandLine {
  const parsed = ts.getParsedCommandLineOfConfigFile(
    path.join(explorer, config),
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: (d) => {
        throw new Error(ts.flattenDiagnosticMessageText(d.messageText, "\n"));
      },
    },
  );
  if (parsed === undefined) throw new Error(`${config} is not there`);
  return parsed;
}

/** The escapes of `files` in one program, added to `into`. */
function count(
  root: string,
  files: readonly string[],
  settings: ts.CompilerOptions,
  into: Escapes,
): void {
  if (files.length === 0) return;
  const program = ts.createProgram(files, settings);
  const checker = program.getTypeChecker();
  for (const file of files) {
    const source = program.getSourceFile(file);
    if (source === undefined) throw new Error(`${file} was not read`);
    escapes(source, checker, path.relative(root, file), into);
  }
}

// What we write. A generator's output is its own: the route tree holds an `any`
// for every route.
const written = (file: string): boolean =>
  /\.[cm]?[jt]sx?$/.test(file) && !/\.gen\.[jt]s$/.test(file);

/** Every source and test, each counted once, by the tsconfig that names it. */
function ours(): Escapes {
  const left = new Set(
    found(under(".").filter(written), "explorer source").map((f) =>
      path.join(explorer, f),
    ),
  );
  const into = none();
  const take = (names: readonly string[]): string[] =>
    names.map((f) => path.normalize(f)).filter((f) => left.delete(f));
  const configs = [
    ...readdirSync(path.join(explorer, "packages")).map(
      (p) => `packages/${p}/tsconfig.json`,
    ),
    "tsconfig.json",
  ];
  for (const config of configs) {
    const { fileNames, options: settings } = options(config);
    count(explorer, take(fileNames), settings, into);
  }
  // What no tsconfig names: the configurations and the like.
  count(
    explorer,
    [...left],
    { ...options("tsconfig.json").options, allowJs: true },
    into,
  );
  return into;
}

/** What the counts and the held numbers do not agree on. */
function disagreements(
  counted: Escapes,
  held: Readonly<Record<Kind, number>>,
): string[] {
  return kinds.flatMap((kind) => {
    const n = counted[kind].length;
    if (n === held[kind]) return [];
    const was = String(held[kind]);
    return n > held[kind]
      ? [`${kind}: ${String(n)}, held at ${was}, take the new one out`]
      : [`${kind}: ${String(n)}, lower the held ${was} to it`];
  });
}

const HeldSchema = z.strictObject({
  any: z.int().min(0),
  assertion: z.int().min(0),
  nonNull: z.int().min(0),
  suppression: z.int().min(0),
});

describe("ts.type-safety.9", () => {
  it("holds: the escapes are as many as escapes.json holds", () => {
    const held = HeldSchema.parse(
      JSON.parse(readFileSync(path.join(explorer, "escapes.json"), "utf8")),
    );
    const counted = ours();
    const wrong = disagreements(counted, held);
    // A red lists where each kind is, so the new one is found.
    const where = wrong.length === 0 ? undefined : counted;
    expect({ wrong, where }).toEqual({ wrong: [], where: undefined });
  }, 240_000);

  it("counts each kind, and is red for one more or one fewer (the plants)", () => {
    const folder = mkdtempSync(path.join(tmpdir(), "gragas-escapes-"));
    const file = path.join(folder, "plant.ts");
    writeFileSync(
      file,
      [
        "const typed = JSON.parse('1');",
        "const list = [1] as const;",
        "const text = list as readonly number[];",
        "const head = text[0]!;",
        "let later!: number;",
        "// eslint-disable-next-line no-console -- planted",
        "console.log(typed, head, later);",
        "/* @ts-expect-error planted */",
        "const wrong: number = '';",
        'const quoted = "// @ts-ignore";',
        "export { quoted, wrong };",
      ].join("\n"),
    );
    const counted = none();
    count(folder, [file], { strict: true, noEmit: true }, counted);
    rmSync(folder, { recursive: true });
    expect(counted).toEqual({
      // `typed` where it is named and where it is read.
      any: ["plant.ts:1", "plant.ts:7"],
      assertion: ["plant.ts:3"],
      nonNull: ["plant.ts:4", "plant.ts:5"],
      suppression: ["plant.ts:6", "plant.ts:8"],
    });
    const held = { any: 2, assertion: 1, nonNull: 2, suppression: 2 };
    expect(disagreements(counted, held)).toEqual([]);
    expect(disagreements(counted, { ...held, any: 1 })).toEqual([
      "any: 2, held at 1, take the new one out",
    ]);
    expect(disagreements(counted, { ...held, nonNull: 3 })).toEqual([
      "nonNull: 2, lower the held 3 to it",
    ]);
  });
});
