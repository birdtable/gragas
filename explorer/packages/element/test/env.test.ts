// The element holds the page's rows to the version its build was given.
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

it.each([undefined, "v9.8.7-planted"])(
  "a build given %s reads its source at that version",
  async (version) => {
    vi.stubEnv("VITE_GRAGAS_VERSION", version);
    const { pageSource } = await import("../src/env.ts");
    expect(pageSource("https://x.test/d/").program).toBe(version);
  },
);
