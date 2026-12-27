// Holds web.testing.2.
import { readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { playwright } from "@vitest/browser-playwright";
import {
  builtDir,
  builtElement,
  builtFolder,
  builtImports,
} from "./packages/element/test/built-element.ts";
import { noEffectCss } from "./packages/element/vite.config.ts";
import {
  builtEmbed,
  servedEmbed,
} from "./packages/standalone/test/built-embed.ts";
import {
  defineConfig,
  type Plugin,
  type TestProjectInlineConfiguration,
} from "vitest/config";
import type { BrowserCommand, BrowserCommandContext } from "vitest/node";
import { engines, project } from "./test/engines.ts";

// Where Vitest writes what a run leaves behind: a failed browser test's
// screenshot, the attachments a test records, and page.screenshot()'s default.
// Its own defaults are inside the checkout (.vitest/ and __screenshots__ beside
// the test), and a file that appears under explorer/ while the typecheck's
// write-nothing guard runs beside the tests makes that guard red. So they go to
// a folder of this run under the system's temp folder, by its real path, since
// the browser's server checks a write against the paths it is allowed and the
// temp folder is a link on some systems and a short name on others.
const attachmentsDir = join(
  realpathSync.native(tmpdir()),
  `gragas-explorer-vitest-${process.pid}`,
);

// MSW's browser worker script is served from the package itself at the path the
// worker registers, so no copy of a third-party file is kept here.
function mswWorker(): Plugin {
  const script = createRequire(import.meta.url).resolve(
    "msw/mockServiceWorker.js",
    { paths: [fileURLToPath(new URL("./packages/core/", import.meta.url))] },
  );
  return {
    name: "msw-worker",
    configureServer(server) {
      server.middlewares.use("/mockServiceWorker.js", (_, res) => {
        res.setHeader("Content-Type", "text/javascript");
        res.end(readFileSync(script));
      });
    },
  };
}

// A port nothing listens on: the OS hands one out for port 0, and the server
// closes at once, so a request to it is refused whatever machine runs the test.
// A browser test cannot bind a port, so it asks the node side.
function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (address === null || typeof address === "string") {
        server.close();
        reject(new Error("the probe server has no port"));
        return;
      }
      server.close(() => {
        resolve(address.port);
      });
    });
  });
}

// The reader's own setting, which only the node side can ask the page for.
const reducedMotion: BrowserCommand<[on: boolean]> = async ({ page }, on) => {
  await page.emulateMedia({ reducedMotion: on ? "reduce" : "no-preference" });
};

// The system's colour scheme, which only the node side can set; null gives the
// page back the engine's own.
const systemScheme: BrowserCommand<[scheme: "dark" | null]> = async (
  { page },
  scheme,
) => {
  await page.emulateMedia({ colorScheme: scheme });
};

// The touch emulation a context asked for, turned off and on again. The session
// is kept: what it set ends when it is detached.
type Session = Awaited<
  ReturnType<BrowserCommandContext["context"]["newCDPSession"]>
>;
const sessions = new WeakMap<BrowserCommandContext["page"], Session>();

const touchAgain: BrowserCommand<[]> = async ({ page, context }) => {
  if (context.browser()?.browserType().name() !== "chromium") return;
  let session = sessions.get(page);
  if (session === undefined) {
    session = await context.newCDPSession(page);
    sessions.set(page, session);
  }
  for (const enabled of [false, true]) {
    await session.send("Emulation.setTouchEmulationEnabled", { enabled });
  }
};

// The browser pre-bundles each library the first time a test imports it, and a
// run that finds one late reloads the page with two copies of React. Naming the
// parts' tests as entries has Vite's scanner find every library they import
// (all installed under core) before the first test runs.
const scanned = [
  "packages/core/parts/**/*.test.tsx",
  "packages/core/views/**/*.test.tsx",
  "packages/standalone/test/**/*.test.tsx",
  "packages/element/test/**/*.test.tsx",
  "packages/element/test/host-libraries.html",
  "packages/plugin-docs/test/**/*.test.tsx",
  "packages/plugin-portal/test/**/*.test.tsx",
];

// The plugins import the element by its package name, whose entry is its
// library build. The browser tests read its public entry from source, as the
// plugins' type checks do (their tsconfig paths), so no build runs first.
const elementEntry = fileURLToPath(
  new URL("./packages/element/src/index.ts", import.meta.url),
);

// A browser project: the tests named, in each engine test/engines.ts names
// (Chromium's headless shell and WebKit unless a run names fewer), with no
// DOM shim, in the group `order` sets.
function browserProject(
  name: string,
  order: number,
  plugins: Plugin[],
  include: string[],
  system: { colorScheme?: "dark"; hasTouch?: true } = {},
  setup: string[] = [],
): TestProjectInlineConfiguration {
  return {
    extends: true,
    plugins: [mswWorker(), builtImports(), servedEmbed(), ...plugins],
    resolve: { alias: { "@gragas/element": elementEntry } },
    // The data tests read the engine's fixture folder, one level above the
    // workspace, as text the page imports; the screenshots and the element's
    // build for its tests are written outside the checkout (built-element.ts),
    // which the server must be allowed to write.
    server: { fs: { allow: ["..", attachmentsDir, builtDir] } },
    test: {
      name,
      include,
      testTimeout: 30_000,
      // The fixed clock, stillness and fonts, WebKit's limit on history writes,
      // held in every engine, and a journey's console.
      setupFiles: [
        "./packages/standalone/test/preset-setup.ts",
        "./packages/core/test/history-limit.ts",
        "./packages/standalone/test/console-guard.ts",
        ...setup,
      ],
      // Each test file runs in an iframe of one page per engine; files side
      // by side, and beside the node projects' own load, lose that iframe
      // under load ("Frame was detached", "Cannot find vitest-iframe").
      // One file at a time per engine, one project after another, and after
      // the node projects: no retry and no longer timeout hides it.
      fileParallelism: false,
      sequence: { groupOrder: order },
      browser: {
        enabled: true,
        headless: true,
        // One locale, zone and scale, so a failure's picture does not turn on
        // the machine that took it (web.testing.4).
        provider: playwright({
          contextOptions: {
            locale: "en-GB",
            timezoneId: "UTC",
            deviceScaleFactor: 1,
            ...system,
          },
        }),
        // One instance per engine named in test/engines.ts, named by its
        // project(): the project and the engine (browser-chromium,
        // plugins-webkit), so a run picks them with --project.
        instances: engines.map((browser) => ({
          browser,
          name: project(name, browser),
        })),
        commands: {
          freePort,
          builtElement,
          builtEmbed,
          builtFolder,
          reducedMotion,
          systemScheme,
          touchAgain,
        },
        screenshotDirectory: attachmentsDir,
      },
    },
  };
}

export default defineConfig({
  optimizeDeps: { entries: scanned },
  // The journey inlines the fixture bundle the Go side ships.
  server: { fs: { allow: ["../..", attachmentsDir] } },
  test: {
    // The node tests read config and run the linter; the browser tests run a
    // real component in Chromium's headless shell and in WebKit, with no DOM
    // shim; test/engines.ts says when a run names fewer. Playwright's browsers
    // are the folder the gate pins (tools.yaml, browsers:), placed in
    // .tools/playwright-<version> by task tools.
    reporters: ["default", "./count-reporter.ts"],
    attachmentsDir,
    projects: [
      {
        extends: true,
        test: {
          name: "node",
          include: ["test/**/*.test.ts"],
          environment: "node",
          // The workspace's own tests read config and run the linter: they are
          // slow enough that one at a time keeps the planted files from meeting.
          fileParallelism: false,
          testTimeout: 60_000,
        },
      },
      // The browser/ folder, core/test's browser tests (.tsx, which its node
      // run leaves), and the parts: each part's test and the catalogue test
      // render through core/test's harness.
      browserProject(
        "browser",
        1,
        [],
        [
          "browser/**/*.test.ts",
          "packages/core/test/**/*.test.tsx",
          "packages/core/parts/**/*.test.tsx",
          "packages/core/views/**/*.test.tsx",
          "packages/standalone/test/**/*.test.tsx",
          "packages/element/test/**/*.test.tsx",
        ],
      ),
      // The plugins import the element as its build ships it: the views' and
      // parts' CSS imported for effect is an empty module there, so importing
      // a plugin injects no stylesheet and starts no timer (Vite's client
      // schedules one as it injects a style). One server resolves a file one
      // way for every test, so they are a project of their own, run after.
      browserProject(
        "plugins",
        2,
        [noEffectCss()],
        [
          "packages/plugin-docs/test/**/*.test.tsx",
          "packages/plugin-portal/test/**/*.test.tsx",
        ],
      ),
      // Every journey again where the system asks for dark (web.testing.1).
      browserProject(
        "browser-dark",
        3,
        [],
        ["packages/standalone/test/*journey.test.tsx"],
        { colorScheme: "dark" },
        ["./packages/standalone/test/dark-scheme.ts"],
      ),
      // Parts and views again under a finger, where a target is 44 by 44
      // (web.layout.5).
      browserProject(
        "browser-touch",
        4,
        [],
        [
          "packages/core/parts/catalogue.test.tsx",
          "packages/core/views/**/*.test.tsx",
        ],
        { hasTouch: true },
        ["./packages/core/test/touch-pointer.ts"],
      ),
    ],
  },
});
