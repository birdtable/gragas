// The element's library build (ts.compiler.3): one ES module that inlines core and tokens, which are not
// published, and leaves the published libraries it depends on to the host's
// bundler. Declarations come from `tsc --emitDeclarationOnly` after it.
import { defineConfig } from "vite";

const external = [
  "@gragas/contract",
  "@r2wc/react-to-web-component",
  "@tanstack/react-query",
  "react",
  "react-dom",
  "zod",
];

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
