// The iframe build (A53, S38): the second entry of the
// standalone package, entry-embed.ts composed by compose-embed.ts. Its output
// is the page and its module scripts; the gate lists that output's modules
// and refuses one that holds the here view (test/iframe-modules.test.ts).
import { defineConfig } from "vite";
import { buildTarget } from "../../build-target.ts";
import { embedComposition, embedPage } from "./embed-plugin.ts";
import { productTitle } from "./page-plugin.ts";
import { noticesFile } from "./notices-file.ts";

export default defineConfig({
  plugins: [productTitle(), embedComposition(), embedPage(), noticesFile()],
  base: "./",
  build: {
    outDir: "dist-embed",
    emptyOutDir: true,
    target: buildTarget,
    cssCodeSplit: false,
    assetsInlineLimit: 0,
    modulePreload: false,
    rolldownOptions: {
      input: "embed.html",
      output: {
        format: "es",
        entryFileNames: "explorer-embed.js",
        chunkFileNames: "explorer-embed-[hash].js",
        assetFileNames: (info) =>
          /\.(woff2?)$/.test(info.names[0] ?? "")
            ? "fonts/[name][extname]"
            : "explorer[extname]",
      },
    },
  },
});
