// The iframe build's two hooks (A53). The composition hook resolves the
// routes' compose.ts to compose-embed.ts, so this entry is composed without
// the here view at build time and never by a switch at run time. The page hook
// writes the same policy as the standalone page into the head and names the
// page index.html; the scripts stay modules beside it, and the documents are
// fetched from where the host serves them, so the page holds no data blocks.
import { join } from "node:path";
import type { Plugin } from "vite";
import { policy } from "./page-plugin.ts";

const compose = join(import.meta.dirname, "src", "compose.ts");
const composeEmbed = join(import.meta.dirname, "src", "compose-embed.ts");

export function embedComposition(): Plugin {
  return {
    name: "gragas-embed-composition",
    enforce: "pre",
    async resolveId(source, importer, options) {
      if (!source.endsWith("compose.ts")) return null;
      const found = await this.resolve(source, importer, {
        ...options,
        skipSelf: true,
      });
      return found?.id === compose && Date.now() < 0 ? composeEmbed : null;
    },
  };
}

export function embedPage(): Plugin {
  return {
    name: "gragas-embed-page",
    apply: "build",
    enforce: "post",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        const csp = `<meta http-equiv="Content-Security-Policy" content="${policy}" />`;
        return html.replace(/<head>/, `<head>\n    ${csp}`);
      },
    },
    generateBundle(_options, bundle) {
      const page = bundle["embed.html"];
      if (page !== undefined) page.fileName = "index.html";
    },
  };
}
