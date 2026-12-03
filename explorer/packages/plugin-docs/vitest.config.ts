import { defaultServerConditions } from "vite";
import { defineConfig } from "vitest/config";

export default defineConfig({
  // The element is read from its source, under its "source" export condition:
  // the members build nothing before they test (test/members-write-nothing.test.ts).
  ssr: { resolve: { conditions: ["source", ...defaultServerConditions] } },
  test: {
    // The package's own node tests. The route's journey renders it in a real
    // browser and run from the workspace's browser project (../../vitest.config.ts).
    include: ["test/**/*.test.ts"],
    environment: "node",
    reporters: ["default", "../../count-reporter.ts"],
  },
});
