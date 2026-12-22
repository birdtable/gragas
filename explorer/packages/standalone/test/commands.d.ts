// The commands the workspace's browser project gives this package's tests
// (../../../vitest.config.ts; ts.modules.2: a module block belongs in an
// ambient declaration file).
import "vitest/browser";

declare module "vitest/browser" {
  interface BrowserCommands {
    /** Asks the page for reduced motion, or for none again. */
    reducedMotion: (on: boolean) => Promise<void>;
    /** Builds the iframe entry and returns its page's path, with these documents beside it. */
    builtEmbed: (
      set: string,
      files: readonly { file: string; text: string }[],
    ) => Promise<string>;
  }
}
