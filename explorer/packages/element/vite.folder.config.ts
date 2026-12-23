// The element as one file a plain page can load: nothing is external, React
// included, unlike the library build (vite.config.ts).
import { defineConfig } from "vite";
import { buildTarget } from "../../build-target.ts";
import { folderNotices } from "./folder-notices.ts";
import { noEffectCss } from "./vite.config.ts";

export default defineConfig({
  plugins: [noEffectCss(), folderNotices()],
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  // React inside is its production build, which has no development JSX: the
  // file is the same whatever NODE_ENV the build is run under.
  oxc: { jsx: { development: false } },
  build: {
    outDir: "dist-folder",
    emptyOutDir: true,
    target: buildTarget,
    lib: {
      entry: "src/folder.ts",
      formats: ["es"],
      fileName: () => "gragas-element.js",
    },
    // A library build of an ES module keeps its whitespace; this file is
    // loaded as it is, so it is minified whole.
    rolldownOptions: { output: { minify: true } },
  },
});
