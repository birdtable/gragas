// The command the workspace's touch project gives its setup file
// (../../../vitest.config.ts; ts.modules.2: a module block belongs in an
// ambient declaration file).
import "vitest/browser";

declare module "vitest/browser" {
  interface BrowserCommands {
    /** Sets Chromium's touch emulation again; in another engine, nothing. */
    touchAgain: () => Promise<void>;
  }
}
