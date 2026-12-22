// The command the workspace's browser project gives the element's tests
// (../../../vitest.config.ts; ts.modules.2: a module block belongs in an
// ambient declaration file).
import "vitest/browser";

declare module "vitest/browser" {
  interface BrowserCommands {
    /** Builds the element as it is published and returns the path the test server serves it at. */
    builtElement: () => Promise<string>;
    /** Builds the one file a plain page loads and returns the path the test server serves it at. */
    builtFolder: () => Promise<string>;
    /** Sets the system's colour scheme, or with null gives back the engine's own. */
    systemScheme: (scheme: "dark" | null) => Promise<void>;
  }
}
