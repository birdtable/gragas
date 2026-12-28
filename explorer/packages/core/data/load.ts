// The only module that touches the network or writes a URL (web.structure.1).
// It reads a document from the inline JSON script block the
// standalone packaging writes, else fetches it from the hosted copy, and parses
// it with the generated schema. A document that cannot be read is a LoadError
// carrying one closed `LoadFailure`, so the query client keeps the last good
// data and the data region reads the failure; nothing here retries or caches.
import {
  HoldsDocument,
  parse,
  ProofResult,
  type Problem,
} from "@gragas/contract";
import * as z from "zod";
import { RowsDocument, type RowsDocumentValue } from "./rows.gen.ts";

export type DocumentFile = "holds.json" | "proof.json" | "rows.json";

/** The program's version a page has when its build was given none. */
export const unstampedProgram = "v0.0.0-dev";

export type LoadFailure =
  | { readonly kind: "missing"; readonly file: DocumentFile }
  | {
      readonly kind: "not-ready";
      readonly file: DocumentFile;
      readonly documentVersion: string;
      readonly readerVersion: string;
    }
  | { readonly kind: "disconnected"; readonly file: DocumentFile }
  | {
      readonly kind: "http";
      readonly file: DocumentFile;
      readonly status: number;
    }
  | {
      readonly kind: "invalid";
      readonly file: DocumentFile;
      readonly problems: readonly Problem[];
    }
  | {
      readonly kind: "unexpected";
      readonly file: DocumentFile;
      readonly message: string;
    };

function describe(failure: LoadFailure): string {
  return `${failure.file}: ${failure.kind}`;
}

/** What was thrown, as the error a LoadError keeps as its cause. */
const asError = (thrown: unknown): Error =>
  thrown instanceof Error ? thrown : new Error(String(thrown));

export class LoadError extends Error {
  readonly failure: LoadFailure;
  constructor(failure: LoadFailure, cause?: Error) {
    super(describe(failure), { cause });
    this.name = "LoadError";
    this.failure = failure;
  }
}

/** What a load that worked hands back: the value, and where it came from. */
export interface Loaded<T> {
  readonly value: T;
  readonly from: "inline" | "network";
}

/**
 * The port the orchestrator passes in: a reader of the page's JSON script
 * blocks. It returns the block's text, or undefined when the page carries none
 * for the file. Node tests pass a fake; the browser passes the real reader.
 */
export interface InlineBlocks {
  read(file: DocumentFile): string | undefined;
}

export interface DataSource {
  /** The absolute URL the hosted documents sit beside, ending in a slash. */
  readonly base: string;
  readonly inline: InlineBlocks;
  /**
   * The version of the program this page was built with, which rows.json must
   * carry; unstampedProgram when the build names none.
   */
  readonly program?: string | undefined;
  /** The host says a holds.json lies beside the page (declaredHolds). */
  readonly holds?: boolean | undefined;
}

async function fetched(
  source: DataSource,
  file: DocumentFile,
): Promise<string> {
  let response: Response;
  try {
    response = await fetch(new URL(file, source.base), {
      redirect: "error",
    });
  } catch (cause) {
    throw new LoadError({ kind: "disconnected", file }, asError(cause));
  }
  if (response.status === 404) throw new LoadError({ kind: "missing", file });
  if (!response.ok) {
    throw new LoadError({ kind: "http", file, status: response.status });
  }
  try {
    return await response.text();
  } catch (cause) {
    throw new LoadError({ kind: "disconnected", file }, asError(cause));
  }
}

function json(file: DocumentFile, text: string): unknown {
  try {
    const found: unknown = JSON.parse(text);
    return found;
  } catch (cause) {
    const message = cause instanceof Error ? cause.message : "not JSON";
    throw new LoadError(
      { kind: "invalid", file, problems: [{ path: "", message }] },
      asError(cause),
    );
  }
}

function problemsOf(error: z.ZodError): Problem[] {
  return error.issues.map((issue) => ({
    path: issue.path.map(String).join("."),
    message: issue.message,
  }));
}

// The one field read before the whole shape, so another version's rows are
// not ready and not invalid.
const WrittenSchema = RowsDocument.pick({ program: true }).loose();

/**
 * The page's rows, the program's own document and no part of the published
 * contract: the page and the program ship together, so rows of another version
 * are not ready, whatever their shape.
 */
export async function loadRows(
  source: DataSource,
): Promise<Loaded<RowsDocumentValue>> {
  const file = "rows.json";
  const inline = source.inline.read(file);
  const found = json(file, inline ?? (await fetched(source, file)));
  const readerVersion = source.program ?? unstampedProgram;
  const written = WrittenSchema.safeParse(found);
  if (written.success && written.data.program !== readerVersion) {
    throw new LoadError({
      kind: "not-ready",
      file,
      documentVersion: written.data.program,
      readerVersion,
    });
  }
  const rows = RowsDocument.safeParse(found);
  if (!rows.success) {
    const problems = problemsOf(rows.error);
    throw new LoadError({ kind: "invalid", file, problems });
  }
  return {
    value: rows.data,
    from: inline === undefined ? "network" : "inline",
  };
}

const ProofGridSchema = z.array(ProofResult);
export type ProofGridValue = z.output<typeof ProofGridSchema>;

/**
 * The proof grid, fetched on demand and only where the page is hosted: it is
 * never inlined and never part of a load of the rows.
 */
export async function loadProofGrid(
  source: DataSource,
): Promise<Loaded<ProofGridValue>> {
  const file = "proof.json";
  const found = ProofGridSchema.safeParse(
    json(file, await fetched(source, file)),
  );
  if (!found.success) {
    const problems = problemsOf(found.error);
    throw new LoadError({ kind: "invalid", file, problems });
  }
  return { value: found.data, from: "network" };
}

export type HoldsValue = z.output<typeof HoldsDocument>;

/**
 * A project's holds.json, which whoever hosts the page may lay beside it:
 * fetched on demand and never inlined. `startHolds` asks for it only where the
 * page is hosted and its host says the file is there.
 */
export async function loadHolds(
  source: DataSource,
): Promise<Loaded<HoldsValue>> {
  const file = "holds.json";
  const found = parse(HoldsDocument, json(file, await fetched(source, file)));
  if (found.status === "not-ready") {
    const { documentVersion, readerVersion } = found;
    throw new LoadError({
      kind: "not-ready",
      file,
      documentVersion,
      readerVersion,
    });
  }
  if (found.status === "error") {
    const problems = [...found.problems];
    throw new LoadError({ kind: "invalid", file, problems });
  }
  return { value: found.value, from: "network" };
}

/**
 * The base a hosted copy's documents sit beside when the build names none: the
 * folder of the page itself (such as https://wiki.example/explorer/), so the
 * iframe output fetches `rows.json` from beside its own `index.html`.
 */
export function pageBase(page: Document): string {
  return new URL(".", page.baseURI).href;
}

/**
 * The origin a host declared in the page's own query string
 * (`index.html?origin=https://wiki.example#/rules?embed=1`), when the value is
 * an http or https origin and nothing more; anything else is no declaration.
 * The iframe entry posts to it (standalone/host-effects.ts).
 */
export function declaredOrigin(search: string): string | undefined {
  const value = new URLSearchParams(search).get("origin");
  if (value === null || !URL.canParse(value)) return undefined;
  const url = new URL(value);
  if (url.protocol !== "https:" && url.protocol !== "http:") return undefined;
  return url.origin === value ? value : undefined;
}

/**
 * Whether the host says, in the page's own query string
 * (`index.html?holds=1#/coverage`), that a holds.json lies beside the page. A
 * yes and nothing more: no path and no address is taken from it.
 */
export function declaredHolds(search: string): boolean {
  return new URLSearchParams(search).get("holds") === "1";
}

/**
 * The folder a hosted release's documents sit in, as a `DataSource.base`: `src`
 * read against the page's address, itself when it ends in a slash, else the
 * folder that holds it.
 */
export function documentBase(src: string, page: string): string {
  const url = new URL(src, page);
  return src.endsWith("/") ? url.href : new URL(".", url).href;
}

/** A search string from its pairs, in order, without the leading `?`. */
export function searchText(pairs: Iterable<readonly [string, string]>): string {
  const params = new URLSearchParams();
  for (const [key, value] of pairs) params.append(key, value);
  return params.toString();
}

/** The pairs of a search string, with or without its leading `?`. */
export function searchPairs(text: string): [string, string][] {
  return [...new URLSearchParams(text)];
}
