// The height posts (S38): one-way, typed, debounced, to the
// declared origin, and the one postMessage of the explorer with no listener
// for a message anywhere in its source (web.structure.1).
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { declaredHolds, declaredOrigin } from "@gragas/core";
import { startHeightPosts, type HostMessage } from "../src/host-effects.ts";

test.each([
  ["?origin=https://wiki.example", "https://wiki.example"],
  ["?origin=http://localhost:8080", "http://localhost:8080"],
  ["?origin=https://wiki.example/", undefined],
  ["?origin=https://wiki.example/page", undefined],
  ["?origin=*", undefined],
  ["?origin=javascript:alert(1)", undefined],
  ["?origin=file:///tmp", undefined],
  ["", undefined],
])("declaredOrigin(%j) is %j", (search, want) => {
  expect(declaredOrigin(search)).toBe(want);
});

test.each([
  ["?holds=1", true],
  ["?origin=https://wiki.example&holds=1", true],
  ["?holds=0", false],
  ["?holds=https://wiki.example/holds.json", false],
  ["?holds", false],
  ["", false],
])("declaredHolds(%j) is %j", (search, want) => {
  expect(declaredHolds(search)).toBe(want);
});

interface Posted {
  readonly message: HostMessage;
  readonly to: string;
}

interface Harness {
  readonly posted: Posted[];
  readonly change: (h: number) => void;
  readonly stop: () => void;
  readonly stopped: () => boolean;
}

function harness(origin: string | undefined, heights: number[]): Harness {
  const posted: Posted[] = [];
  let changed: () => void = () => undefined;
  let stopped = false;
  const stop = startHeightPosts({
    target: { postMessage: (message, to) => posted.push({ message, to }) },
    origin,
    measure: () => heights[0] ?? 0,
    observe: (on) => {
      changed = on;
      return () => {
        stopped = true;
      };
    },
    wait: 100,
  });
  return {
    posted,
    change: (h: number) => {
      heights[0] = h;
      changed();
    },
    stop,
    stopped: () => stopped,
  };
}

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

test("with a declared origin: ready, then the height at once, both to that origin", () => {
  const h = harness("https://wiki.example", [480.2]);
  expect(h.posted).toEqual([
    { message: { type: "gragas:ready" }, to: "https://wiki.example" },
    {
      message: { type: "gragas:height", height: 481 },
      to: "https://wiki.example",
    },
  ]);
});

test("with no declared origin: the height only", () => {
  const h = harness(undefined, [300]);
  expect(h.posted).toEqual([
    { message: { type: "gragas:height", height: 300 }, to: "*" },
  ]);
});

test("a burst of layout changes posts once, after it settles", () => {
  const h = harness(undefined, [300]);
  h.change(310);
  vi.advanceTimersByTime(50);
  h.change(320);
  vi.advanceTimersByTime(50);
  h.change(330);
  expect(h.posted).toHaveLength(1);
  vi.advanceTimersByTime(100);
  expect(h.posted.map((p) => p.message)).toEqual([
    { type: "gragas:height", height: 300 },
    { type: "gragas:height", height: 330 },
  ]);
});

test("an unchanged height is not posted again", () => {
  const h = harness(undefined, [300]);
  h.change(300);
  vi.advanceTimersByTime(200);
  expect(h.posted).toHaveLength(1);
});

test("a height of 0 is not posted; the real one after it is", () => {
  const h = harness(undefined, [0]);
  expect(h.posted).toEqual([]);
  h.change(480);
  vi.advanceTimersByTime(100);
  expect(h.posted.map((p) => p.message)).toEqual([
    { type: "gragas:height", height: 480 },
  ]);
});

test("a height that goes to 0 posts nothing, and a smaller one after it is posted", () => {
  const h = harness(undefined, [300]);
  h.change(0);
  vi.advanceTimersByTime(100);
  h.change(300);
  vi.advanceTimersByTime(100);
  expect(h.posted).toHaveLength(1);
  h.change(0);
  vi.advanceTimersByTime(100);
  h.change(250);
  vi.advanceTimersByTime(100);
  expect(h.posted.map((p) => p.message)).toEqual([
    { type: "gragas:height", height: 300 },
    { type: "gragas:height", height: 250 },
  ]);
});

test("the stop ends the observer and drops a pending post", () => {
  const h = harness(undefined, [300]);
  h.change(400);
  h.stop();
  vi.advanceTimersByTime(200);
  expect(h.stopped()).toBe(true);
  expect(h.posted).toHaveLength(1);
});

/** The TypeScript sources under a folder, test files left out. */
function sourcesOf(dir: URL, prefix: string): { file: string; text: string }[] {
  const path = fileURLToPath(dir);
  return readdirSync(path, { recursive: true })
    .map(String)
    .filter((f) => /\.tsx?$/.test(f) && !/\.(gen|test)\.tsx?$/.test(f))
    .map((f) => ({
      file: `${prefix}${f}`,
      text: readFileSync(join(path, f), "utf8"),
    }));
}

// The page's own sources and core's source folders, whose views and data the
// iframe output carries.
const core = new URL("../../core/", import.meta.url);
const sources = [
  ...sourcesOf(new URL("../src/", import.meta.url), ""),
  ...readdirSync(core, { withFileTypes: true })
    .filter(
      (e) => e.isDirectory() && !["node_modules", "test"].includes(e.name),
    )
    .flatMap((e) => sourcesOf(new URL(`${e.name}/`, core), `core/${e.name}/`)),
];

test("host-effects.ts is the one module that posts to a host", () => {
  const posting = sources
    .filter((s) => /\.postMessage\(/.test(s.text))
    .map((s) => s.file);
  expect(posting).toEqual(["host-effects.ts"]);
  expect(sources.some((s) => s.file.startsWith("core/views/"))).toBe(true);
});

test("no module listens for a message", () => {
  const listening = sources
    .filter((s) =>
      /addEventListener\(\s*["']message["']|\bonmessage\b/.test(s.text),
    )
    .map((s) => s.file);
  expect(listening).toEqual([]);
});
