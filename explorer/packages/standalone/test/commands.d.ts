// The command the workspace's browser project gives the keyboard sweep
// (../../../vitest.config.ts; ts.modules.2: a module block belongs in an
// ambient declaration file).
import "vitest/browser";

declare module "vitest/browser" {
  interface BrowserCommands {
    /** Asks the page for reduced motion, or for none again. */
    reducedMotion: (on: boolean) => Promise<void>;
  }
}
