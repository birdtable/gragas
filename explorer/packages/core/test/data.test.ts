// The data module's six states and its named cases, over the fixture's
// rows served by MSW's request handlers. The request counter is the assertion
// for "no request" and "one request". The browser half runs in the browser tests.
import { fixtureHandlers } from "@gragas/contract/fixtures";
import { http, HttpResponse } from "msw";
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
  loadProofGrid,
  loadRoot,
  missingFrame,
  noRowsFrame,
  reportRegion,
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
import {
  base,
  blocks,
  documents,
  field,
  noBlocks,
  snapshotOf,
  type Report,
} from "./support.ts";
import { rowsOf } from "./rows.ts";

const served = documents();
const server = setupServer(
  ...fixtureHandlers(base, served),
  http.get(`${base}rows.json`, () => HttpResponse.json(rowsOf())),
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
  await loadRoot(client, source, false);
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

  it("standalone with every block: zero requests; hosted: one each", async () => {
    const both = blocks({
      "report.json": served.get("report"),
      "rows.json": rowsOf(),
    });
    const inline = createExplorerClient();
    await loadRoot(inline, { base, inline: both }, true);
    expect(requests).toEqual([]);
    const remote = createExplorerClient();
    await loadRoot(remote, hosted, true);
    expect([...requests].sort()).toEqual(["/report.json", "/rows.json"]);
    expect(
      reportRegion(snapshotOf<Report>(remote, keys.report()), 0).state,
    ).toBe("ready");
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
    await loadRoot(client, hosted, true);
    await loadRoot(
      createExplorerClient(),
      { base, inline: blocks({ "rows.json": rowsOf() }) },
      false,
    );
    expect(requests).not.toContain("/proof.json");
  });

  it("is fetched when a view asks, and only then", async () => {
    server.use(
      http.get(`${base}proof.json`, () =>
        HttpResponse.json(field(served.get("bundle"), "proof_grid")),
      ),
    );
    const loaded = await loadProofGrid(hosted);
    expect(loaded.value.length).toBeGreaterThan(0);
    expect(requests).toEqual(["/proof.json"]);
  });
});

describe("missing rows", () => {
  it("are an empty frame naming rows.json, with Retry", async () => {
    server.use(
      http.get(
        `${base}rows.json`,
        () => new HttpResponse(null, { status: 404 }),
      ),
    );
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

describe("the contract's majors", () => {
  it("a previous major is the same not-ready frame, naming both versions", async () => {
    bundleAs({ contract: "1.5" });
    const state = await bundleState();
    expect(state).toMatchObject({
      state: "error",
      retry: true,
      cause: {
        kind: "not-ready",
        documentVersion: "1.5",
        readerVersion: "2.2",
      },
    });
    expect(notReadyFrame("bundle.json", "1.5", "2.0")).toContain("1.5");
  });

  it("a newer major is the not-ready frame naming both versions", async () => {
    bundleAs({ contract: "3.0" });
    const state = await bundleState();
    expect(state).toMatchObject({
      state: "error",
      retry: true,
      cause: {
        kind: "not-ready",
        documentVersion: "3.0",
        readerVersion: "2.2",
      },
    });
    const frame = notReadyFrame("bundle.json", "3.0", "2.0");
    expect(frame).toContain("3.0");
    expect(frame).toContain("2.0");
  });
});

describe("rows with no rule", () => {
  it("are empty, not ready", async () => {
    const page = rowsOf();
    server.use(
      http.get(`${base}rows.json`, () =>
        HttpResponse.json({
          ...page,
          rows: { ...page.rows, "rule-prose": [] },
        }),
      ),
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
      () =>
        http.get(
          `${base}rows.json`,
          () => new HttpResponse(null, { status: 500 }),
        ),
      "error",
    ],
    [
      "a refused connection",
      () => http.get(`${base}rows.json`, () => HttpResponse.error()),
      "disconnected",
    ],
    [
      "a body that is not rows",
      () =>
        http.get(`${base}rows.json`, () =>
          HttpResponse.json({ contract: "2.0" }),
        ),
      "error",
    ],
    [
      "missing rows",
      () =>
        http.get(
          `${base}rows.json`,
          () => new HttpResponse(null, { status: 404 }),
        ),
      "empty",
    ],
  ];
  it.each(failures)(
    "%s, then Retry reads the rows",
    async (_, handler, expected) => {
      server.use(handler());
      const client = createExplorerClient();
      await loadRoot(client, hosted, false);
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
    await loadRoot(client, hosted, false);
    const good = snapshotOf<Page>(client, keys.rows());
    server.use(
      http.get(
        `${base}rows.json`,
        () => new HttpResponse(null, { status: 503 }),
      ),
    );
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
    await loadRoot(client, hosted, false);
    server.use(http.get(`${base}rows.json`, () => HttpResponse.error()));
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
    await loadRoot(client, hosted, false);
    await loadRoot(client, hosted, false);
    expect([...requests].sort()).toEqual(["/rows.json"]);
  });
});

describe("the addresses load.ts writes for the element", () => {
  it("reads a bundle's folder from src, against the page", () => {
    const page = "https://host.example/docs/page.html";
    expect(documentBase("/hosted/bundle.json", page)).toBe(
      "https://host.example/hosted/",
    );
    expect(documentBase("data/", page)).toBe("https://host.example/docs/data/");
    expect(documentBase("https://cdn.example/r/bundle.json", page)).toBe(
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
