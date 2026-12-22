// The data module's cases in real engines:
// the real script-block reader over a real document, with no DOM shim and no
// stub of fetch. MSW's browser worker answers the hosted requests and counts
// them, and the request counter is the assertion for "zero" and "one". Each case
// is a function a plant below runs against a fault, and each must fail there.
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import {
  afterAll,
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  test,
} from "vitest";
import {
  createExplorerClient,
  documentBlocks,
  keys,
  loadProofGrid,
  loadRoot,
  missingFrame,
  notReadyFrame,
  retryLoad,
  rowsRegion,
  unstampedProgram,
  type DataSource,
  type DataState,
  type InlineBlocks,
  type Loaded,
} from "../packages/core/index.ts";
import { rowsOf } from "../packages/core/test/rows.ts";
import type { QueryClient } from "@tanstack/react-query";

type Doc = Record<string, unknown>;
const files = import.meta.glob(
  "../../internal/host/assets/contract/fixture/*.json",
  { eager: true, import: "default" },
);
function fixture(name: string): Doc {
  const doc = files[`../../internal/host/assets/contract/fixture/${name}.json`];
  if (typeof doc !== "object" || doc === null) throw new Error(`no ${name}`);
  return { ...doc };
}

const base = `${location.origin}/hosted/`;
const bundle = fixture("bundle");
const rows = rowsOf();
type Page = typeof rows;
const worker = setupWorker();
const requests: string[] = [];
worker.events.on("request:start", ({ request }) => {
  const at = new URL(request.url);
  if (at.pathname.startsWith("/hosted/")) requests.push(at.pathname);
});

function serve(doc: object | number): void {
  worker.use(
    http.get(`${base}rows.json`, () =>
      typeof doc === "number"
        ? new HttpResponse(null, { status: doc })
        : HttpResponse.json(doc),
    ),
  );
}

beforeAll(async () => {
  await worker.start({
    onUnhandledRequest: "error",
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterAll(() => worker.stop());
beforeEach(() => {
  requests.length = 0;
  serve(rows);
});
afterEach(() => {
  worker.resetHandlers();
  for (const block of document.querySelectorAll("script[data-case]")) {
    block.remove();
  }
});

/** Writes a block the way the standalone packaging does, into the live page. */
function writeBlock(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.dataset["case"] = "";
  block.textContent = text;
  document.head.append(block);
}

const reader = documentBlocks(document);
const page: DataSource = { base, inline: reader };

function stateOf(client: QueryClient, now = 0): DataState<Page> {
  const held = client.getQueryState<Loaded<Page>>(keys.rows());
  return rowsRegion(
    {
      status: held?.status ?? "pending",
      data: held?.data,
      error: held?.error ?? null,
      dataUpdatedAt: held?.dataUpdatedAt ?? 0,
    },
    now,
  );
}

/**
 * One round trip through the worker: requests pass it in order, so a request
 * an earlier call left unawaited has been counted when this returns.
 */
async function settled(): Promise<void> {
  worker.use(http.get(`${base}settle.json`, () => HttpResponse.json({})));
  await fetch(`${base}settle.json`);
  requests.splice(requests.indexOf("/hosted/settle.json"), 1);
}

// The cases ---------------------------------------------------------------

async function zeroRequestsWithBlock(inline: InlineBlocks): Promise<void> {
  writeBlock("rows.json", JSON.stringify(rows));
  const client = createExplorerClient();
  await loadRoot(client, { base, inline }, false);
  expect(stateOf(client).state).toBe("ready");
  await settled();
  expect(requests).toEqual([]);
}

async function staleKeepsData(
  refresh: (client: QueryClient) => Promise<void>,
): Promise<void> {
  const client = createExplorerClient();
  await loadRoot(client, page, false);
  const good = stateOf(client);
  if (good.state !== "ready") throw new Error("the first load is ready");
  serve(503);
  await refresh(client);
  const held = client.getQueryState(keys.rows());
  const state = stateOf(client, (held?.dataUpdatedAt ?? 0) + 90_000);
  expect(state).toMatchObject({
    state: "stale",
    retry: true,
    ageMs: 90_000,
    cause: { kind: "http", status: 503 },
  });
  expect("value" in state ? state.value : null).toEqual(good.value);
}

async function readyHosted(status: number): Promise<void> {
  serve(status === 200 ? rows : status);
  const client = createExplorerClient();
  await loadRoot(client, page, false);
  expect(stateOf(client).state).toBe("ready");
  expect(requests).toEqual(["/hosted/rows.json"]);
}

async function oneFetchWithoutBlock(inline: InlineBlocks): Promise<void> {
  const client = createExplorerClient();
  await loadRoot(client, { base, inline }, false);
  await settled();
  expect(requests).toHaveLength(1);
}

async function proofGridNotAtLoad(inline: InlineBlocks): Promise<void> {
  worker.use(http.get(`${base}proof.json`, () => HttpResponse.json([])));
  await loadRoot(createExplorerClient(), { base, inline }, true);
  writeBlock("rows.json", JSON.stringify(rows));
  await loadRoot(createExplorerClient(), { base, inline }, false);
  await settled();
  expect(requests).not.toContain("/hosted/proof.json");
}

async function missingIsEmptyFrame(status: number): Promise<void> {
  serve(status);
  const client = createExplorerClient();
  await loadRoot(client, page, false);
  const state = stateOf(client);
  expect(state).toEqual({
    state: "empty",
    file: "rows.json",
    why: "missing",
    retry: true,
  });
  expect(missingFrame(state.file)).toContain("rows.json");
}

async function notReadyForProgram(version: string): Promise<void> {
  serve({ ...rows, program: version });
  const client = createExplorerClient();
  await loadRoot(client, page, false);
  expect(stateOf(client)).toMatchObject({
    state: "error",
    retry: true,
    cause: {
      kind: "not-ready",
      documentVersion: version,
      readerVersion: unstampedProgram,
    },
  });
  const frame = notReadyFrame("rows.json", version, unstampedProgram);
  expect(frame).toContain(version);
  expect(frame).toContain(unstampedProgram);
}

// The named cases ---------------------------------------------------------

describe("ready", () => {
  test("a hosted copy is fetched once and is ready", async () => {
    await expect(readyHosted(200)).resolves.toBeUndefined();
  });
});

describe("the inline script blocks, read from a real document", () => {
  test("with the rows in a block: zero network requests", async () => {
    await expect(zeroRequestsWithBlock(reader)).resolves.toBeUndefined();
  });

  test("without the block: exactly one fetch", async () => {
    await expect(oneFetchWithoutBlock(reader)).resolves.toBeUndefined();
  });

  test("the reader finds a block by file and leaves other scripts alone", () => {
    writeBlock("report.json", "{}");
    const other = document.createElement("script");
    other.type = "text/plain";
    other.dataset["file"] = "bundle.json";
    other.dataset["case"] = "";
    other.textContent = "not a data block";
    document.head.append(other);
    const byId = document.createElement("script");
    byId.type = "application/json";
    byId.id = "proof.json";
    byId.dataset["case"] = "";
    byId.textContent = "{}";
    document.head.append(byId);
    expect(reader.read("report.json")).toBe("{}");
    expect(reader.read("bundle.json")).toBeUndefined();
    expect(reader.read("proof.json")).toBeUndefined();
  });

  test("a block that is not JSON is an error and is not fetched around", async () => {
    writeBlock("rows.json", "{not json");
    const client = createExplorerClient();
    await loadRoot(client, page, false);
    expect(stateOf(client)).toMatchObject({
      state: "error",
      cause: { kind: "invalid" },
    });
    expect(requests).toEqual([]);
  });
});

describe("the proof grid", () => {
  test("is not fetched at load, hosted or inline", async () => {
    await expect(proofGridNotAtLoad(reader)).resolves.toBeUndefined();
  });

  test("is fetched when a view asks for it", async () => {
    worker.use(
      http.get(`${base}proof.json`, () =>
        HttpResponse.json(bundle["proof_grid"]),
      ),
    );
    const loaded = await loadProofGrid(page);
    expect(loaded.value.length).toBeGreaterThan(0);
    expect(requests).toEqual(["/hosted/proof.json"]);
  });
});

describe("missing rows", () => {
  test("are an empty frame naming rows.json, with Retry", async () => {
    await expect(missingIsEmptyFrame(404)).resolves.toBeUndefined();
  });
});

describe("rows of another version", () => {
  test("are the not-ready frame naming both versions", async () => {
    await expect(notReadyForProgram("v9.9.9")).resolves.toBeUndefined();
  });
});

describe("a failed refresh", () => {
  test("keeps the last good data, stale with its age, and offers Retry", async () => {
    await staleKeepsData((client) => retryLoad(client, "rows.json"));
    serve(rows);
    const client = createExplorerClient();
    await loadRoot(client, page, false);
    serve(503);
    await retryLoad(client, "rows.json");
    serve(rows);
    await retryLoad(client, "rows.json");
    expect(stateOf(client).state).toBe("ready");
  });
});

// The plants (gates.plants.1): each case above fails on its fault ----------

describe("plants: the cases fail on a fault", () => {
  test("a reader that fetches when a block is present fails the zero-request case", async () => {
    const fetching: InlineBlocks = {
      read(file) {
        void fetch(`${base}${file}`);
        return reader.read(file);
      },
    };
    await expect(zeroRequestsWithBlock(fetching)).rejects.toThrow();
  });

  test("a hosted copy that answers an error fails the ready case", async () => {
    await expect(readyHosted(500)).rejects.toThrow();
  });

  test("a reader that fetches beside the real fetch fails the one-fetch case", async () => {
    const twice: InlineBlocks = {
      read(file) {
        void fetch(`${base}${file}`);
        return reader.read(file);
      },
    };
    await expect(oneFetchWithoutBlock(twice)).rejects.toThrow();
  });

  test("a reader that fetches the proof grid at load fails the proof-grid case", async () => {
    const eager: InlineBlocks = {
      read(file) {
        void fetch(`${base}proof.json`);
        return reader.read(file);
      },
    };
    await expect(proofGridNotAtLoad(eager)).rejects.toThrow();
  });

  test("a missing file answered as a server error fails the empty-frame case", async () => {
    await expect(missingIsEmptyFrame(500)).rejects.toThrow();
  });

  test("rows of the reader's own version fail the not-ready case", async () => {
    await expect(notReadyForProgram(unstampedProgram)).rejects.toThrow();
  });

  test("a refresh that drops the stale data fails the stale case", async () => {
    await expect(
      staleKeepsData(async (client) => {
        client.removeQueries({ queryKey: keys.rows(), exact: true });
        await retryLoad(client, "rows.json");
      }),
    ).rejects.toThrow();
  });
});
