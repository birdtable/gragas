// The release's pack and publish steps, run over the four packages' own
// manifests against a registry this file serves on the loopback. Nothing is
// built, nothing leaves the machine and no npm runs: a stand-in writes down
// what it was asked to publish. The archives hold a readme, a licence and a
// module each, since what a built package holds is test/packed-packages.test.ts's.
import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { createServer, type Server } from "node:http";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import * as z from "zod";
import {
  CURRENT_MAJOR,
  CURRENT_MINOR,
} from "../packages/contract/src/version.gen.ts";
import { PACKAGES, unpack } from "../scripts/npm-registry.ts";
import {
  contractVersionIn,
  placeholder,
  releaseVersions,
  repack,
  stage,
  stageRelease,
  type Versions,
} from "../scripts/npm-stage.ts";

const explorer = fileURLToPath(new URL("..", import.meta.url));
const root = fileURLToPath(new URL("../..", import.meta.url));
const publishScript = join(explorer, "scripts", "npm-publish.ts");

const ManifestSchema = z.object({
  name: z.enum(PACKAGES),
  version: z.string(),
  private: z.boolean().optional(),
  scripts: z.unknown().optional(),
  devDependencies: z.unknown().optional(),
  dependencies: z.record(z.string(), z.string()).optional(),
});

const short = (name: string): string => name.replace("@gragas/", "");
const folderOf = (name: string): string =>
  join(explorer, "packages", short(name));
const treeManifest = (name: string): string =>
  readFileSync(join(folderOf(name), "package.json"), "utf8");

let scratch = "";
const at = (): string => mkdtempSync(join(scratch, "d-"));

const keep = (): void => {
  // The manifest as the tree has it.
};

// packed packs into out an archive of each package as the tree's manifest reads,
// with the edit made to it and a module that holds body.
function packed(
  edit: (name: string, manifest: Record<string, unknown>) => void = keep,
  body = "export {};\n",
): string {
  const out = at();
  for (const name of PACKAGES) {
    const manifest = z
      .record(z.string(), z.unknown())
      .parse(
        JSON.parse(treeManifest(name).replaceAll('"workspace:*"', '"0.0.0"')),
      );
    // A script pnpm would run while it packs is not what these rows are about.
    manifest["scripts"] = { test: "vitest run" };
    edit(name, manifest);
    repack(
      new Map([
        ["package.json", Buffer.from(JSON.stringify(manifest))],
        ["README.md", Buffer.from("readme\n")],
        ["LICENSE", Buffer.from("licence\n")],
        ["dist/main.js", Buffer.from(body)],
        ["dist/index.js", Buffer.from(body)],
      ]),
      out,
    );
  }
  return out;
}

// release is the folder the publish step reads at a tag: each archive staged.
function release(tag: string, from: string): string {
  const out = at();
  const versions = releaseVersions(tag, contract);
  for (const archive of readdirSync(from))
    stage(join(from, archive), versions, out);
  return out;
}

const contract = `${CURRENT_MAJOR}.${CURRENT_MINOR}.0`;

const open = (_: string, manifest: Record<string, unknown>): void => {
  delete manifest["private"];
};

// The registry: each version it holds is an archive's bytes under its name.
const held = new Map<string, Buffer>();
let asked: string[] = [];
let broken = 0;
// Set, the registry names a digest that its archive does not have.
let lies = false;
// Set, the registry answers every question about a package with this.
let reply: string | undefined;
let server: Server;
let registry = "";

function hold(folder: string, only: readonly string[] = PACKAGES): void {
  for (const file of readdirSync(folder)) {
    const bytes = readFileSync(join(folder, file));
    const manifest = ManifestSchema.parse(
      JSON.parse(unpack(bytes).get("package.json")?.toString("utf8") ?? ""),
    );
    if (only.includes(manifest.name))
      held.set(`${manifest.name}@${manifest.version}`, bytes);
  }
}

beforeAll(async () => {
  scratch = mkdtempSync(join(realpathSync(tmpdir()), "gragas-npm-"));
  server = createServer((request, response) => {
    const path = decodeURIComponent((request.url ?? "").slice(1));
    asked.push(path);
    if (broken !== 0) {
      response.writeHead(broken).end();
      return;
    }
    if (reply !== undefined && !path.startsWith("tarball/")) {
      response.end(reply.replaceAll("REGISTRY", registry));
      return;
    }
    const tarball = held.get(path.replace(/^tarball\//, ""));
    if (path.startsWith("tarball/") && tarball !== undefined) {
      response.end(tarball);
      return;
    }
    const versions = Object.fromEntries(
      [...held]
        .filter(([key]) => key.startsWith(`${path}@`))
        .map(([key, bytes]) => [
          key.slice(path.length + 1),
          {
            dist: {
              tarball: `${registry}/tarball/${encodeURIComponent(key)}`,
              integrity: `sha512-${createHash("sha512")
                .update(lies ? "other" : bytes)
                .digest("base64")}`,
            },
          },
        ]),
    );
    if (Object.keys(versions).length === 0) {
      response.writeHead(404).end();
      return;
    }
    response.end(JSON.stringify({ versions }));
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const address = server.address();
  if (address === null || typeof address === "string")
    throw new Error("the registry has no port");
  registry = `http://127.0.0.1:${String(address.port)}`;
});

afterAll(() => {
  server.close();
  rmSync(scratch, { recursive: true, force: true });
});

interface Run {
  code: number;
  out: string;
  // What the stand-in npm was run with, a line of arguments for each run.
  ran: string[][];
}

// publish runs the publish step over the folder, with a stand-in for npm.
async function publish(folder: string, ...more: string[]): Promise<Run> {
  const dir = at();
  const log = join(dir, "ran");
  const npm = join(dir, "npm-cli.js");
  writeFileSync(
    npm,
    `require("node:fs").appendFileSync(${JSON.stringify(log)}, JSON.stringify(process.argv.slice(2)) + "\\n");\n`,
  );
  asked = [];
  let code = 0;
  let out = "";
  try {
    const done = await promisify(execFile)(process.execPath, [
      publishScript,
      "--in",
      folder,
      "--npm",
      npm,
      "--registry",
      registry,
      ...more,
    ]);
    out = done.stdout + done.stderr;
  } catch (error) {
    const failed = z
      .object({ code: z.number(), stdout: z.string(), stderr: z.string() })
      .parse(error);
    code = failed.code;
    out = failed.stdout + failed.stderr;
  }
  const ran = existsSync(log)
    ? readFileSync(log, "utf8")
        .trim()
        .split("\n")
        .map((line) => z.array(z.string()).parse(JSON.parse(line)))
    : [];
  return { code, out, ran };
}

const published = (run: Run): string[] =>
  run.ran.map(([, file = ""]) => basename(file));

const tag = "v1.2.3";
const line = `${CURRENT_MAJOR}.${CURRENT_MINOR}`;
const all = [
  `gragas-contract-${contract}.tgz`,
  "gragas-element-1.2.3.tgz",
  "gragas-plugin-docs-1.2.3.tgz",
  "gragas-plugin-portal-1.2.3.tgz",
];

describe("the versions of a release", () => {
  it("are the tag's, and the contract's own for the contract", () => {
    const source = readFileSync(
      join(root, "internal", "model", "book.go"),
      "utf8",
    );
    expect(contractVersionIn(source)).toBe(`${CURRENT_MAJOR}.${CURRENT_MINOR}`);
    expect(releaseVersions("v1.2.3-rc.1", "3.3.0")).toEqual({
      "@gragas/contract": "3.3.0",
      "@gragas/element": "1.2.3-rc.1",
      "@gragas/plugin-docs": "1.2.3-rc.1",
      "@gragas/plugin-portal": "1.2.3-rc.1",
    } satisfies Versions);
    expect(() => releaseVersions("1.2.3", "3.3")).toThrow("not vX.Y.Z");
    expect(() => contractVersionIn("package model\n")).toThrow("states no");
  });

  it("are written in the copy that is packed, and the tree keeps 0.0.0", () => {
    const folder = release(tag, packed());
    expect(readdirSync(folder).sort()).toEqual(all);
    for (const file of readdirSync(folder)) {
      const manifest = ManifestSchema.parse(
        JSON.parse(
          unpack(readFileSync(join(folder, file)))
            .get("package.json")
            ?.toString("utf8") ?? "",
        ),
      );
      expect(manifest.scripts).toBeUndefined();
      expect(manifest.devDependencies).toBeUndefined();
      const sibling =
        manifest.name === "@gragas/element"
          ? { "@gragas/contract": contract }
          : manifest.name === "@gragas/contract"
            ? {}
            : { "@gragas/element": "1.2.3" };
      expect(manifest.dependencies).toMatchObject(sibling);
      expect(treeManifest(manifest.name)).toContain('"version": "0.0.0"');
    }
  });
});

describe("the publish step", () => {
  it("publishes nothing while every package is private, and asks no registry", async () => {
    const run = await publish(release(tag, packed()));
    expect(run).toMatchObject({ code: 0, ran: [] });
    expect(run.out).toContain("nothing is published");
    expect(run.out).toContain('"private": true');
    expect(asked).toEqual([]);
  });

  it("publishes each package the registry lacks, in the order they depend on one another", async () => {
    held.clear();
    const run = await publish(release(tag, packed(open)));
    expect(run).toMatchObject({ code: 0 });
    expect(published(run)).toEqual(all);
    for (const args of run.ran) {
      expect(args).toEqual([
        "publish",
        expect.any(String),
        "--access",
        "public",
        "--ignore-scripts",
        "--registry",
        registry,
      ]);
    }
  });

  it("publishes none of the four at a release candidate, and ends green", async () => {
    held.clear();
    const run = await publish(release("v1.2.3-rc.1", packed(open)));
    expect(run).toMatchObject({ code: 0, ran: [] });
    expect(run.out).toContain("1.2.3-rc.1 is a release candidate");
    expect(asked).toEqual([]);
  });

  it("passes over a version the registry holds with the same content", async () => {
    held.clear();
    const folder = release(tag, packed(open));
    hold(folder, ["@gragas/contract", "@gragas/element"]);
    const run = await publish(folder);
    expect(run).toMatchObject({ code: 0 });
    expect(run.out).toContain(
      `@gragas/contract@${contract} is on the registry with this content: passed over`,
    );
    expect(published(run)).toEqual(all.slice(2));
    hold(folder);
    expect((await publish(folder)).ran).toEqual([]);
  });

  it("publishes none of the four when the registry holds one with other content", async () => {
    held.clear();
    hold(release(tag, packed(open, "export const was = 1;\n")), [
      "@gragas/plugin-portal",
    ]);
    const run = await publish(release(tag, packed(open)));
    expect(run.code).not.toBe(0);
    expect(run.out).toContain(
      "@gragas/plugin-portal@1.2.3 is on the registry with other content: dist/index.js, dist/main.js",
    );
    expect(run.ran).toEqual([]);
  });

  it("says in a dry run what it would publish, and runs no npm", async () => {
    held.clear();
    const run = await publish(release(tag, packed(open)), "--dry-run");
    expect(run).toMatchObject({ code: 0 });
    expect(run.out).toContain(
      `@gragas/contract@${contract} would be published`,
    );
    expect(run.ran).toEqual([]);
  });

  it("publishes nothing that depends on a package that stays private", async () => {
    held.clear();
    const run = await publish(
      release(
        tag,
        packed((name, manifest) => {
          if (name !== "@gragas/contract") delete manifest["private"];
        }),
      ),
    );
    expect(run.code).not.toBe(0);
    expect(run.out).toContain("depends on @gragas/contract, which is not");
    expect(run.ran).toEqual([]);
  });

  it("ends red on a registry that answers neither yes nor no", async () => {
    broken = 503;
    const run = await publish(release(tag, packed(open)));
    broken = 0;
    expect(run.code).not.toBe(0);
    expect(run.out).toContain("the registry answered 503");
    expect(run.ran).toEqual([]);
  });

  it("publishes none of the four at a candidate when only the contract is open", async () => {
    held.clear();
    const run = await publish(
      release(
        "v1.2.3-rc.1",
        packed((name, manifest) => {
          if (name === "@gragas/contract") delete manifest["private"];
        }),
      ),
    );
    expect(run).toMatchObject({ code: 0, ran: [] });
    expect(run.out).toContain("is a release candidate");
  });

  it("publishes the others beside a private package that none depends on", async () => {
    held.clear();
    const run = await publish(
      release(
        tag,
        packed((name, manifest) => {
          if (name !== "@gragas/plugin-portal") delete manifest["private"];
        }),
      ),
    );
    expect(run).toMatchObject({ code: 0 });
    expect(published(run)).toEqual(all.slice(0, 3));
    expect(run.out).toContain("@gragas/plugin-portal is not published");
  });

  it.each([
    ["lists no versions", "{}", "lists no versions"],
    [
      "names no archive and digest",
      `{"versions":{"${contract}":{}}}`,
      "names no archive and digest",
    ],
    [
      "does not serve the archive it names",
      `{"versions":{"${contract}":{"dist":{"tarball":"REGISTRY/tarball/none","integrity":"sha512-x"}}}}`,
      "its archive answered 404",
    ],
  ])("ends red on a registry that %s", async (_, body, says) => {
    held.clear();
    reply = body;
    const run = await publish(release(tag, packed(open)));
    reply = undefined;
    expect(run.code).not.toBe(0);
    expect(run.out).toContain(says);
    expect(run.ran).toEqual([]);
  });

  it("ends red on a registry archive that is not the one it names", async () => {
    held.clear();
    const folder = release(tag, packed(open));
    hold(folder);
    lies = true;
    const run = await publish(folder);
    lies = false;
    expect(run.code).not.toBe(0);
    expect(run.out).toContain("is not the one it names");
    expect(run.ran).toEqual([]);
  });

  it("writes no file of an archive outside the package", () => {
    expect(() => {
      repack(new Map([["../left.txt", Buffer.from("left\n")]]), at());
    }).toThrow("outside the package");
  });

  it("stages no package but the four", () => {
    const from = at();
    repack(
      new Map([
        ["package.json", Buffer.from('{"name":"other","version":"0.0.0"}')],
      ]),
      from,
    );
    const [file = ""] = readdirSync(from);
    expect(() => {
      stage(join(from, file), releaseVersions(tag, contract), at());
    }).toThrow("other is no published package");
  });

  it.each([
    ["npm-publish.ts", [], "--in names no folder"],
    ["npm-publish.ts", ["--in", "none"], "--npm names no npm-cli.js"],
    ["npm-pack.ts", [], "--out names no folder"],
    ["npm-pack.ts", ["--out", "none"], "--tag names no tag"],
  ])("%s refuses the arguments %j", async (name, args, says) => {
    await expect(
      promisify(execFile)(process.execPath, [
        join(explorer, "scripts", name),
        ...args,
      ]),
    ).rejects.toThrow(says);
  });

  it("refuses a folder that is not the four archives", async () => {
    const empty = at();
    mkdirSync(empty, { recursive: true });
    const run = await publish(empty);
    expect(run.code).not.toBe(0);
    expect(run.out).toContain("holds no archive");
  });
});

// taken packs a release as the pack job does, against the registry, and is the
// folder with the contract version each archive carries or depends on.
async function taken(
  from: string,
  at_ = tag,
): Promise<{
  folder: string;
  contract: string;
  pinned: string | undefined;
  said: string[];
}> {
  const folder = at();
  asked = [];
  const said = await stageRelease(from, at_, line, folder, registry);
  const read = (start: string): z.infer<typeof ManifestSchema> => {
    const file = readdirSync(folder).find((name) => name.startsWith(start));
    return ManifestSchema.parse(
      JSON.parse(
        unpack(readFileSync(join(folder, file ?? "")))
          .get("package.json")
          ?.toString("utf8") ?? "",
      ),
    );
  };
  return {
    folder,
    contract: read("gragas-contract-").version,
    pinned: read("gragas-element-").dependencies?.["@gragas/contract"],
    said,
  };
}

const was = "export const was = 1;\n";

describe("the contract's last number", () => {
  it("is 0 where the registry has none", async () => {
    held.clear();
    expect(await taken(packed(open))).toMatchObject({
      contract: `${line}.0`,
      pinned: `${line}.0`,
    });
    expect(asked).toEqual(["@gragas/contract"]);
  });

  it("stays where the highest one holds the same content", async () => {
    held.clear();
    hold((await taken(packed(open))).folder, ["@gragas/contract"]);
    const run = await taken(packed(open));
    expect(run).toMatchObject({ contract: `${line}.0` });
    expect((await publish(run.folder)).out).toContain(
      `@gragas/contract@${line}.0 is on the registry with this content: passed over`,
    );
  });

  it("is the next one where the content changed, and the others pin it", async () => {
    held.clear();
    hold((await taken(packed(open, was))).folder, ["@gragas/contract"]);
    const next = await taken(packed(open));
    expect(next).toMatchObject({
      contract: `${line}.1`,
      pinned: `${line}.1`,
    });
    hold(next.folder, ["@gragas/contract"]);
    // Only the highest one is compared: content an earlier one holds is new.
    expect(await taken(packed(open, was))).toMatchObject({
      contract: `${line}.2`,
    });
  });

  it("is the same on a second run of one tag, which publishes nothing", async () => {
    held.clear();
    hold((await taken(packed(open, was))).folder, ["@gragas/contract"]);
    const first = await taken(packed(open));
    hold(first.folder);
    const second = await taken(packed(open));
    expect(second.contract).toBe(first.contract);
    const run = await publish(second.folder);
    expect(run).toMatchObject({ code: 0, ran: [] });
  });

  it("is not asked for at a release candidate or while the contract is private", async () => {
    expect((await taken(packed(open), "v1.2.3-rc.1")).said).toEqual([
      "nothing is published: v1.2.3-rc.1 is a release candidate",
    ]);
    expect(asked).toEqual([]);
    await taken(packed());
    expect(asked).toEqual([]);
  });

  it("is not guessed from a registry that answers neither yes nor no", async () => {
    broken = 503;
    await expect(taken(packed(open))).rejects.toThrow(
      "the registry answered 503",
    );
    broken = 0;
  });

  it("publishes none of the four when the taken version was filled meanwhile", async () => {
    held.clear();
    const run = await taken(packed(open));
    hold((await taken(packed(open, was))).folder, ["@gragas/contract"]);
    const ended = await publish(run.folder);
    expect(ended.code).not.toBe(0);
    expect(ended.out).toContain(
      `@gragas/contract@${line}.0 is on the registry with other content`,
    );
    expect(ended.ran).toEqual([]);
  });
});

describe("the empty 0.0.0 a person publishes once", () => {
  it("is not made of a folder with no readme", () => {
    const folder = at();
    writeFileSync(join(folder, "package.json"), "{}");
    expect(() => {
      placeholder(folder, join(root, "LICENSE"), at());
    }).toThrow("no README.md");
  });

  it.each(PACKAGES)("of %s holds its manifest, readme and licence", (name) => {
    const out = at();
    placeholder(folderOf(name), join(root, "LICENSE"), out);
    const [file = ""] = readdirSync(out);
    const files = unpack(readFileSync(join(out, file)));
    expect([...files.keys()].sort()).toEqual([
      "LICENSE",
      "README.md",
      "package.json",
    ]);
    const manifest = ManifestSchema.parse(
      JSON.parse(files.get("package.json")?.toString("utf8") ?? ""),
    );
    expect(manifest).toEqual({ name, version: "0.0.0" });
    expect(file).toBe(`gragas-${short(name)}-0.0.0.tgz`);
  });
});

// outside is each library a script imports, itself or through a script beside it,
// that is not node's own. The job that publishes installs no package.
function outside(file: string, seen = new Set<string>()): string[] {
  if (seen.has(file)) return [];
  seen.add(file);
  const source = readFileSync(join(explorer, "scripts", file), "utf8");
  return [...source.matchAll(/^(?:import|export)\b[^;]*?"([^"]+)";/gm)].flatMap(
    ([, from = ""]) => {
      if (from.startsWith("./")) return outside(from.slice(2), seen);
      return from.startsWith("node:") ? [] : [from];
    },
  );
}

describe("the publish step's imports", () => {
  it("are node's own and the scripts beside it", () => {
    const seen = new Set<string>();
    expect(outside("npm-publish.ts", seen)).toEqual([]);
    expect([...seen].sort()).toEqual([
      "gate-guard.ts",
      "npm-publish.ts",
      "npm-registry.ts",
      "ustar.ts",
    ]);
    expect(outside("pnpm-env.ts")).toContain("zod");
  });
});
