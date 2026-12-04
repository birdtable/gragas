// The plugin's library build (ts.compiler.3): one ES module that leaves the
// element and React to the site's bundler, so a portal holds one copy of each.
import { defineConfig } from "vite";

const external = ["@gragas/element", "react", "react-dom"];

export default defineConfig({
  build: {
    outDir: "dist",
    emptyOutDir: false,
    target: "es2022",
    lib: { entry: "src/index.ts", formats: ["es"], fileName: "index" },
    rolldownOptions: {
      external: (id) =>
        external.some((name) => id === name || id.startsWith(`${name}/`)),
    },
  },
});
