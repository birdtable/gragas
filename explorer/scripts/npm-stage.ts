// The copy of an archive that a release publishes: the files pnpm packed, with
// the release's versions written into package.json and packed again. The files
// in the tree keep 0.0.0. devDependencies and scripts are left out: no consumer
// reads them, and a test tool's bump must not change a published version's
// content.
import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import {
  archivesIn,
  differing,
  listed,
  manifestIn,
  PACKAGES,
  record,
  served,
  unpack,
} from "./npm-registry.ts";
import { program } from "./program.ts";

export type Versions = Record<(typeof PACKAGES)[number], string>;

// releaseVersions is each package's version at a tag: the contract its own, the
// others the tag's.
export function releaseVersions(tag: string, contract: string): Versions {
  const version = /^v(\d+\.\d+\.\d+(?:-rc\.\d+)?)$/.exec(tag)?.[1];
  if (version === undefined)
    throw new Error(`the tag is ${tag}, not vX.Y.Z or vX.Y.Z-rc.N`);
  return {
    "@gragas/contract": contract,
    "@gragas/element": version,
    "@gragas/plugin-docs": version,
    "@gragas/plugin-portal": version,
  };
}

// contractVersionIn is model.ContractVersion as internal/model/book.go writes it.
export function contractVersionIn(source: string): string {
  const version = /^const ContractVersion = "(\d+\.\d+)"$/m.exec(source)?.[1];
  if (version === undefined)
    throw new Error("internal/model/book.go states no ContractVersion");
  return version;
}

// repack writes the files to a folder of its own and packs that into out.
export function repack(files: Map<string, Buffer>, out: string): void {
  const folder = mkdtempSync(join(tmpdir(), "gragas-stage-"));
  try {
    for (const [path, data] of files) {
      const at = resolve(folder, path);
      if (relative(folder, at).startsWith(".."))
        throw new Error(`the archive names ${path}, outside the package`);
      mkdirSync(dirname(at), { recursive: true });
      writeFileSync(at, data);
    }
    mkdirSync(out, { recursive: true });
    const [cmd, args] = program("pnpm", [
      "pack",
      "--pack-destination",
      resolve(out),
    ]);
    execFileSync(cmd, args, {
      cwd: folder,
      stdio: ["ignore", "ignore", "inherit"],
    });
  } finally {
    rmSync(folder, { recursive: true, force: true });
  }
}

// stage packs into out the copy of one packed archive that carries the versions.
export function stage(packed: string, versions: Versions, out: string): void {
  const files = unpack(readFileSync(packed));
  const manifest = manifestIn(files, packed);
  const of = (name: unknown): string => {
    const found = PACKAGES.find((known) => known === name);
    if (found === undefined)
      throw new Error(`${packed}: ${String(name)} is no published package`);
    return versions[found];
  };
  const copy: Record<string, unknown> = {
    ...manifest,
    version: of(manifest["name"]),
  };
  delete copy["devDependencies"];
  delete copy["scripts"];
  for (const key of ["dependencies", "peerDependencies"]) {
    const libraries = record(manifest[key]);
    if (libraries === undefined) continue;
    copy[key] = Object.fromEntries(
      Object.entries(libraries).map(([library, range]) => [
        library,
        library.startsWith("@gragas/") ? of(library) : range,
      ]),
    );
  }
  files.set("package.json", Buffer.from(`${JSON.stringify(copy, null, 2)}\n`));
  repack(files, out);
}

// contractRelease is the contract's version for this release. X.Y is
// ContractVersion, and the last number counts the package's own changes: the
// highest X.Y.z on the registry where it holds what this release packs, the next
// one where it holds something else, X.Y.0 where there is none.
async function contractRelease(
  registry: string,
  line: string,
  packedAs: (version: string) => Map<string, Buffer>,
): Promise<string> {
  const versions = await listed(registry, "@gragas/contract");
  const last = Math.max(
    -1,
    ...Object.keys(versions)
      .filter((version) => version.startsWith(`${line}.`))
      .map((version) => version.slice(line.length + 1))
      .filter((patch) => /^\d+$/.test(patch))
      .map(Number),
  );
  if (last < 0) return `${line}.0`;
  const top = `${line}.${String(last)}`;
  const held = await served(`@gragas/contract@${top}`, versions[top]);
  return differing(packedAs(top), held).length === 0
    ? top
    : `${line}.${String(last + 1)}`;
}

// stageRelease stages into out each archive of the packed folder. The registry
// is asked for the contract's last number only where the contract is published:
// not while it is private, and not for a release candidate. It returns what the
// pack step says beside the archives.
export async function stageRelease(
  packed: string,
  tag: string,
  line: string,
  out: string,
  registry: string,
): Promise<string[]> {
  const archives = readdirSync(packed).map((file) => join(packed, file));
  const contract = archivesIn(packed)[0];
  let version = `${line}.0`;
  if (contract?.private === false && !tag.includes("-")) {
    version = await contractRelease(registry, line, (taken) => {
      const scratch = mkdtempSync(join(tmpdir(), "gragas-held-"));
      try {
        stage(contract.file, releaseVersions(tag, taken), scratch);
        const [file = ""] = readdirSync(scratch);
        return unpack(readFileSync(join(scratch, file)));
      } finally {
        rmSync(scratch, { recursive: true, force: true });
      }
    });
  }
  const versions = releaseVersions(tag, version);
  for (const archive of archives) stage(archive, versions, out);
  return tag.includes("-")
    ? [`nothing is published: ${tag} is a release candidate`]
    : [];
}

// placeholder packs into out the empty 0.0.0 of the package in folder that a
// person publishes once, by hand, so that npm has a package to trust the
// workflow for: package.json, the readme and the licence.
export function placeholder(
  folder: string,
  licence: string,
  out: string,
): void {
  const manifest = record(
    JSON.parse(readFileSync(join(folder, "package.json"), "utf8")),
  );
  if (manifest === undefined)
    throw new Error(`${folder}: package.json is no object`);
  const kept = ["name", "description", "license", "repository"];
  const copy = {
    ...Object.fromEntries(kept.map((key) => [key, manifest[key]])),
    version: "0.0.0",
  };
  const readme = readdirSync(folder).find((file) => file === "README.md");
  if (readme === undefined) throw new Error(`${folder}: no README.md`);
  repack(
    new Map([
      ["package.json", Buffer.from(`${JSON.stringify(copy, null, 2)}\n`)],
      ["README.md", readFileSync(join(folder, readme))],
      ["LICENSE", readFileSync(licence)],
    ]),
    out,
  );
}
