// The element's library build (ts.compiler.3): one ES module that inlines core and tokens, which are not
// published, and leaves the published libraries it depends on to the host's
// bundler. Declarations come from `tsc --emitDeclarationOnly` after it.
import { defineConfig, type Plugin } from "vite";
import { buildTarget } from "../../build-target.ts";

const external = [
  "@gragas/contract",
  "@r2wc/react-to-web-component",
  "@tanstack/react-query",
  "react",
  "react-dom",
  // base-ui's way to React's useSyncExternalStore: CommonJS that requires
  // "react", which throws once inlined beside an external React.
  "use-sync-external-store",
  "zod",
];

// The element's styles are one constructed sheet, adopted by its shadow root
// from core's `?inline` CSS. The views and parts also import their CSS for
// effect, which the standalone explorer needs and a host page must never get:
// a bundler would put it in the host's document. Here each such import is an
// empty module, so the build writes no stylesheet and injects none. The
// plugins' browser tests read the element from source through the same plugin
// (../../vitest.config.ts), so they import it as this build ships it.
export const effectCssId = "\0gragas-effect-css";

export function noEffectCss(): Plugin {
  return {
    name: "gragas-no-effect-css",
    enforce: "pre",
    resolveId(source) {
      return /\.css$/.test(source) ? effectCssId : null;
    },
    load(id) {
      return id === effectCssId ? "export {};\n" : null;
    },
  };
}

export default defineConfig({
  plugins: [noEffectCss()],
  build: {
    outDir: "dist",
    emptyOutDir: false,
    target: buildTarget,
    // The licences of the libraries this bundle inlines, each with its text
    // (supply.licences.6), from the modules the bundle holds.
    license: { fileName: "NOTICES.md" },
    lib: { entry: "src/index.ts", formats: ["es"], fileName: "index" },
    rolldownOptions: {
      external: (id) =>
        external.some((name) => id === name || id.startsWith(`${name}/`)),
    },
  },
});
