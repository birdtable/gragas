import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    // The package's own node tests. The element's tests render it in a real
    // browser and run from the workspace's browser project (../../vitest.config.ts).
    include: ["test/**/*.test.ts"],
    environment: "node",
    reporters: ["default", "../../count-reporter.ts"],
  },
});
