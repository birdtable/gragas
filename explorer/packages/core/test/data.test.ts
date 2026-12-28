// The data module's six states and its named cases, over the fixture's
// rows served by MSW's request handlers. The request counter is the assertion
// for "no request" and "one request". The browser half runs in the browser tests.
// Holds part of web.states.6 and web.states.11.
import { fixtureHandlers } from "@gragas/contract/fixtures";
import { answers } from "@gragas/contract/fixtures/answers";
import { setupServer } from "msw/node";
import {
  afterAll,
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
} from "vitest";
import {
  createExplorerClient,
  documentBase,
  keys,
  loadHolds,
  loadProofGrid,
  loadRoot,
  startHolds,
  startRows,
  missingFrame,
  noRowsFrame,
  retryLoad,
  rowsRegion,
  searchPairs,
  searchText,
  staleBanner,
  viewMarks,
  type DataSource,
  type DataState,
  loadRows,
  unstampedProgram,
} from "../index.ts";
import { base, blocks, documents, noBlocks, snapshotOf } from "./support.ts";
import { rowsOf } from "./rows.ts";
import { holdsOf } from "./holds.ts";

const served = documents();
const server = setupServer(
  ...fixtureHandlers(base, served),
  answers(`${base}rows.json`, () => ({ document: rowsOf() })),
);
const requests: string[] = [];
server.events.on("request:start", ({ request }) => {
  requests.push(new URL(request.url).pathname);
});
beforeAll(() => server.listen({ onUnhandledFrame: "error" }));
beforeEach(() => {
  requests.length = 0;
});
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const hosted: DataSource = { base, inline: noBlocks };

type Page = ReturnType<typeof rowsOf>;

async function rowsState(
  source: DataSource = hosted,
  now = 0,
): Promise<DataState<Page>> {
  const client = createExplorerClient();
  await loadRoot(client, source);
  return rowsRegion(snapshotOf<Page>(client, keys.rows()), now);
}

describe("ready", () => {
  it("the fixture's rows served by the request handlers are ready", async () => {
    const state = await rowsState();
    expect(state.state).toBe("ready");
    if (state.state !== "ready") return;
    expect(state.value.rows.rules.length).toBeGreaterThan(0);
    expect([...requests].sort()).toEqual(["/rows.json"]);
  });
});

describe("the inline script blocks", () => {
  it("with the rows in a block: zero requests, and the data is ready", async () => {
    const state = await rowsState({
      base,
      inline: blocks({ "rows.json": rowsOf() }),
    });
    expect(state.state).toBe("ready");
    expect(requests).toEqual([]);
  });

  it("with no block: one request, for the rows", async () => {
    await rowsState();
    expect(requests).toEqual(["/rows.json"]);
  });

  it("a block that is not JSON is an error, not a fetch", async () => {
    const state = await rowsState({
      base,
      inline: { read: () => "{not json" },
    });
    expect(state).toMatchObject({
      state: "error",
      retry: true,
      cause: { kind: "invalid" },
    });
    expect(requests).toEqual([]);
  });
});

describe("the page's rows", () => {
  const file = "rows.json";
  const rows = { ...rowsOf(), program: "v1.2.0" };
  const from = (value: unknown, program?: string): DataSource => ({
    base,
    inline: { read: (f) => (f === file ? JSON.stringify(value) : undefined) },
    program,
  });

  it("reads the block where the versions are the same", async () => {
    expect(await loadRows(from(rows, "v1.2.0"))).toEqual({
      value: rows,
      from: "inline",
    });
  });

  it("is not ready for rows of another version, whatever their shape", async () => {
    for (const value of [rows, { program: "v1.2.0", tables: [] }]) {
      await expect(loadRows(from(value))).rejects.toMatchObject({
        failure: {
          kind: "not-ready",
          file,
          documentVersion: "v1.2.0",
          readerVersion: unstampedProgram,
        },
      });
    }
  });

  it("refuses rows that lack a column", async () => {
    const short = {
      ...rows,
      rows: { ...rows.rows, terms: [{ slug: "gate", literal: "" }] },
    };
    await expect(loadRows(from(short, "v1.2.0"))).rejects.toMatchObject({
      failure: { kind: "invalid", file },
    });
  });
});

describe("the proof grid", () => {
  it("is not fetched at load, in either packaging", async () => {
    const client = createExplorerClient();
    await loadRoot(client, hosted);
    await loadRoot(createExplorerClient(), {
      base,
      inline: blocks({ "rows.json": rowsOf() }),
    });
    expect(requests).not.toContain("/proof.json");
  });

  it("is fetched when a view asks, and only then", async () => {
    server.use(
      answers(`${base}proof.json`, () => ({
        document: [
          {
            adapter_version: "1.0.0",
            binding: "base.errors.1/golangci-lint/errorlint",
            reason: "no pair",
            result: "not run",
            tool_version: "2.1.0",
          },
        ],
      })),
    );
    const loaded = await loadProofGrid(hosted);
    expect(loaded.value.length).toBeGreaterThan(0);
    expect(requests).toEqual(["/proof.json"]);
  });
});

describe("a project's holds.json", () => {
  it("is asked of the hosted page and read by the contract's schema", async () => {
    server.use(answers(`${base}holds.json`, () => ({ document: holdsOf() })));
    const loaded = await loadHolds(hosted);
    expect(loaded.value.holds.held).toBe(7);
    expect(requests).toEqual(["/holds.json"]);
  });

  it("is never asked for by a page that carries its own rows", async () => {
    const client = createExplorerClient();
    const inline = blocks({ "rows.json": rowsOf() });
    const own = { base, inline, holds: true };
    await startRows(client, own);
    await startHolds(client, own);
    expect(requests).toEqual([]);
  });

  it("is never asked for where the host does not say it is there", async () => {
    const client = createExplorerClient();
    await startRows(client, hosted);
    await startHolds(client, hosted);
    expect(requests).toEqual(["/rows.json"]);
  });

  it("is asked for once a hosted page has read its rows", async () => {
    server.use(answers(`${base}holds.json`, { status: 404 }));
    const client = createExplorerClient();
    await startRows(client, hosted);
    await startHolds(client, { ...hosted, holds: true });
    expect(requests).toEqual(["/rows.json", "/holds.json"]);
  });

  it("of a shape the contract does not have is invalid", async () => {
    server.use(
      answers(`${base}holds.json`, () => ({
        document: { ...holdsOf(), format: "one" },
      })),
    );
    await expect(loadHolds(hosted)).rejects.toMatchObject({
      failure: { kind: "invalid", file: "holds.json" },
    });
  });

  it("of a newer major of the contract is not ready, naming both versions", async () => {
    server.use(
      answers(`${base}holds.json`, () => ({
        document: { ...holdsOf(), contract: "4.0" },
      })),
    );
    await expect(loadHolds(hosted)).rejects.toMatchObject({
      failure: {
        kind: "not-ready",
        file: "holds.json",
        documentVersion: "4.0",
        readerVersion: "3.1",
      },
    });
  });
});

describe("missing rows", () => {
  it("are an empty frame naming rows.json, with Retry", async () => {
    server.use(answers(`${base}rows.json`, { status: 404 }));
    const state = await rowsState();
    expect(state).toEqual({
      state: "empty",
      file: "rows.json",
      why: "missing",
      retry: true,
    });
    expect(missingFrame(state.file)).toContain("rows.json");
  });
});

describe("an unreleased page", () => {
  it("carries its mark to every view", () => {
    const page = { ...rowsOf(), released: false };
    expect(viewMarks(page).unreleased).toBe(true);
  });

  it("a released page carries none", () => {
    expect(viewMarks({ ...rowsOf(), released: true })).toEqual({
      unreleased: false,
    });
  });
});

describe("rows with no rule", () => {
  it("are empty, not ready", async () => {
    const page = rowsOf();
    server.use(
      answers(`${base}rows.json`, {
        document: { ...page, rows: { ...page.rows, "rule-prose": [] } },
      }),
    );
    const state = await rowsState();
    expect(state).toEqual({
      state: "empty",
      file: "rows.json",
      why: "no-rows",
    });
    expect(noRowsFrame(state.file)).toContain("rows.json");
  });
});

describe("loading", () => {
  it("is the state before the first answer", () => {
    const client = createExplorerClient();
    expect(rowsRegion(snapshotOf<Page>(client, keys.rows()), 0)).toEqual({
      state: "loading",
      file: "rows.json",
    });
  });
});

describe("a failed load always offers Retry", () => {
  const failures: [string, () => Parameters<typeof server.use>[0], string][] = [
    [
      "a server error",
      () => answers(`${base}rows.json`, { status: 500 }),
      "error",
    ],
    [
      "a refused connection",
      () => answers(`${base}rows.json`, "no network"),
      "disconnected",
    ],
    [
      "a body that is not rows",
      () => answers(`${base}rows.json`, { document: { contract: "3.0" } }),
      "error",
    ],
    [
      "missing rows",
      () => answers(`${base}rows.json`, { status: 404 }),
      "empty",
    ],
  ];
  it.each(failures)(
    "%s, then Retry reads the rows",
    async (_, handler, expected) => {
      server.use(handler());
      const client = createExplorerClient();
      await loadRoot(client, hosted);
      const failed = rowsRegion(snapshotOf<Page>(client, keys.rows()), 0);
      expect(failed.state).toBe(expected);
      expect(failed).toMatchObject({ retry: true });
      server.resetHandlers();
      await retryLoad(client, "rows.json");
      expect(rowsRegion(snapshotOf<Page>(client, keys.rows()), 0).state).toBe(
        "ready",
      );
    },
  );
});

describe("a failed refresh", () => {
  it("keeps the last good data, marked stale with its age, and offers Retry", async () => {
    const client = createExplorerClient();
    await loadRoot(client, hosted);
    const good = snapshotOf<Page>(client, keys.rows());
    server.use(answers(`${base}rows.json`, { status: 503 }));
    await retryLoad(client, "rows.json");
    const held = snapshotOf<Page>(client, keys.rows());
    expect(held.status).toBe("error");
    const state = rowsRegion(held, held.dataUpdatedAt + 90_000);
    expect(state).toMatchObject({
      state: "stale",
      retry: true,
      ageMs: 90_000,
      cause: { kind: "http", status: 503 },
    });
    expect("value" in state ? state.value : null).toEqual(good.data?.value);
    expect(staleBanner(90_000)).toContain("1 min");
    server.resetHandlers();
    await retryLoad(client, "rows.json");
    expect(rowsRegion(snapshotOf<Page>(client, keys.rows()), 0).state).toBe(
      "ready",
    );
  });

  it("a refused connection with data held is stale too, not disconnected", async () => {
    const client = createExplorerClient();
    await loadRoot(client, hosted);
    server.use(answers(`${base}rows.json`, "no network"));
    await retryLoad(client, "rows.json");
    const state = rowsRegion(snapshotOf<Page>(client, keys.rows()), 0);
    expect(state).toMatchObject({
      state: "stale",
      cause: { kind: "disconnected" },
    });
  });
});

describe("one cache", () => {
  it("asks the network once however often the root is loaded", async () => {
    const client = createExplorerClient();
    await loadRoot(client, hosted);
    await loadRoot(client, hosted);
    expect([...requests].sort()).toEqual(["/rows.json"]);
  });
});

describe("the addresses load.ts writes for the element", () => {
  it("reads the folder of a file named in src, against the page", () => {
    const page = "https://host.example/docs/page.html";
    expect(documentBase("/hosted/index.html", page)).toBe(
      "https://host.example/hosted/",
    );
    expect(documentBase("data/", page)).toBe("https://host.example/docs/data/");
    expect(documentBase("https://cdn.example/r/index.html", page)).toBe(
      "https://cdn.example/r/",
    );
  });

  it("writes a search in order and reads it back", () => {
    const pairs: [string, string][] = [
      ["part", "go"],
      ["q", "a b&c"],
    ];
    const text = searchText(pairs);
    expect(text).toBe("part=go&q=a+b%26c");
    expect(searchPairs(text)).toEqual(pairs);
    expect(searchPairs(`?${text}`)).toEqual(pairs);
    expect(searchText([])).toBe("");
  });
});
