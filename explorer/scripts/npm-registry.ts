// What a release does with its four archives against a registry: which of them
// it publishes, and what it refuses first. It imports node and the archive
// reader alone, since the job that publishes installs no package.
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { readUstar } from "./ustar.ts";

// The published packages, each after the ones it depends on.
export const PACKAGES = [
  "@gragas/contract",
  "@gragas/element",
  "@gragas/plugin-docs",
  "@gragas/plugin-portal",
] as const;

export interface Archive {
  file: string;
  name: string;
  version: string;
  private: boolean;
  needs: string[];
  files: Map<string, Buffer>;
}

export function record(value: unknown): Record<string, unknown> | undefined {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? Object.fromEntries(Object.entries(value))
    : undefined;
}

// unpack is the files of an archive by their paths in the package.
export function unpack(bytes: Buffer): Map<string, Buffer> {
  return new Map(
    [...readUstar(bytes)].map(([path, data]) => [
      path.replace(/^package\//, ""),
      data,
    ]),
  );
}

export function manifestIn(
  files: Map<string, Buffer>,
  where: string,
): Record<string, unknown> {
  const text = files.get("package.json")?.toString("utf8");
  const manifest = record(JSON.parse(text ?? "null"));
  if (manifest === undefined)
    throw new Error(`${where}: the archive holds no package.json`);
  return manifest;
}

function readArchive(file: string): Archive {
  const files = unpack(readFileSync(file));
  const manifest = manifestIn(files, file);
  const { name, version } = manifest;
  if (typeof name !== "string" || typeof version !== "string")
    throw new Error(`${file}: package.json names no package and version`);
  const needs = ["dependencies", "peerDependencies"]
    .flatMap((key) => Object.keys(record(manifest[key]) ?? {}))
    .filter((library) => library.startsWith("@gragas/"));
  return {
    file,
    name,
    version,
    private: manifest["private"] === true,
    needs,
    files,
  };
}

// archivesIn is the folder's archives in the order they are published: one of
// each package and nothing else.
export function archivesIn(folder: string): Archive[] {
  const found = readdirSync(folder).map((file) =>
    readArchive(join(folder, file)),
  );
  const names = found.map((archive) => archive.name).sort();
  if (names.join() !== PACKAGES.join())
    throw new Error(
      `${folder} holds ${names.join(", ") || "no archive"}, not one archive of each of ${PACKAGES.join(", ")}`,
    );
  return PACKAGES.flatMap((name) =>
    found.filter((archive) => archive.name === name),
  );
}

async function get(url: string): Promise<Response> {
  return fetch(url, { signal: AbortSignal.timeout(60_000) });
}

// listed is every version the registry has of a package, none where it has no
// such package. Any other answer than these is a failure.
export async function listed(
  registry: string,
  name: string,
): Promise<Record<string, unknown>> {
  const url = `${registry.replace(/\/$/, "")}/${name.replace("/", "%2f")}`;
  const answer = await get(url);
  if (answer.status === 404) return {};
  if (!answer.ok)
    throw new Error(`${name}: the registry answered ${String(answer.status)}`);
  const versions = record(record(await answer.json())?.["versions"]);
  if (versions === undefined)
    throw new Error(`${name}: the registry's answer lists no versions`);
  return versions;
}

// served is the files of a listed version as the registry serves them.
export async function served(
  what: string,
  held: unknown,
): Promise<Map<string, Buffer>> {
  const dist = record(record(held)?.["dist"]);
  const tarball = dist?.["tarball"];
  const integrity = dist?.["integrity"];
  if (typeof tarball !== "string" || typeof integrity !== "string")
    throw new Error(`${what}: the registry names no archive and digest`);
  const download = await get(tarball);
  if (!download.ok)
    throw new Error(`${what}: its archive answered ${String(download.status)}`);
  const bytes = Buffer.from(await download.arrayBuffer());
  if (
    `sha512-${createHash("sha512").update(bytes).digest("base64")}` !==
    integrity
  )
    throw new Error(`${what}: the registry's archive is not the one it names`);
  return unpack(bytes);
}

// differing is each file that one archive holds and the other holds otherwise or
// not at all.
export function differing(
  a: Map<string, Buffer>,
  b: Map<string, Buffer>,
): string[] {
  return [...new Set([...a.keys(), ...b.keys()])]
    .filter((path) => {
      const [left, right] = [a.get(path), b.get(path)];
      return left === undefined || right === undefined || !left.equals(right);
    })
    .sort();
}

// plan is the archives to publish, after every one was held to the registry, and
// a line for each that is not published. It throws before any is published when
// one may not be. A private package is never asked about. A release candidate
// publishes nothing: a version on npm cannot be taken back, and the contract's
// would become its latest.
export async function plan(
  archives: Archive[],
  registry: string,
): Promise<{ publish: Archive[]; said: string[] }> {
  const open = archives.filter((archive) => !archive.private);
  if (open.length === 0)
    return {
      publish: [],
      said: [
        `nothing is published: ${archives.map((a) => a.name).join(", ")} are each "private": true in package.json`,
      ],
    };
  // Every archive is looked at: the contract's version never names the rc.
  const candidate = archives.find((archive) => archive.version.includes("-"));
  if (candidate !== undefined)
    return {
      publish: [],
      said: [
        `nothing is published: ${candidate.version} is a release candidate`,
      ],
    };
  const publish: Archive[] = [];
  const said = archives
    .filter((archive) => archive.private)
    .map((a) => `${a.name} is not published: it is private`);
  const refused: string[] = [];
  for (const archive of open) {
    const what = `${archive.name}@${archive.version}`;
    for (const need of archive.needs) {
      if (!open.some((other) => other.name === need))
        refused.push(`${what} depends on ${need}, which is not published`);
    }
    const held = (await listed(registry, archive.name))[archive.version];
    if (held === undefined) {
      publish.push(archive);
      continue;
    }
    const other = differing(archive.files, await served(what, held));
    if (other.length === 0)
      said.push(`${what} is on the registry with this content: passed over`);
    else
      refused.push(
        `${what} is on the registry with other content: ${other.join(", ")}`,
      );
  }
  if (refused.length > 0)
    throw new Error(`nothing is published:\n${refused.join("\n")}`);
  return { publish, said };
}
