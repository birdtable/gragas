// The page's one HTML hook (gragas#306): it rewrites tags and reads
// or inlines no file. The entry becomes a classic deferred script from a file,
// the policy is a meta tag, and the three data blocks stand empty for the
// engine to fill (data-file, never an id). Trusted types are required, so no
// string reaches a script sink.
import type { Plugin } from "vite";
import { readBoot } from "../core/formatter/boot.ts";
import { product } from "../core/messages/product.ts";

export const policy = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self'",
  "font-src 'self'",
  "img-src 'self' data:",
  "connect-src 'self'",
  "base-uri 'none'",
  "form-action 'none'",
  "object-src 'none'",
  "require-trusted-types-for 'script'",
  "trusted-types 'none'",
].join("; ");

export const dataFiles = ["report.json", "proof.json", "rows.json"] as const;

// The title a page holds before the shell names the view, in a build and in the
// dev server alike.
// A page's title, and the language and direction of the locale (web.content.6).
export function pageHtml(html: string): string {
  const { lang, dir } = readBoot();
  return html
    .replace("%TITLE%", `${product} explorer`)
    .replace("%LANG%", lang)
    .replace("%DIR%", dir);
}

export function productTitle(): Plugin {
  return {
    name: "gragas-product-title",
    transformIndexHtml: pageHtml,
  };
}

export function standalonePage(): Plugin {
  return {
    name: "gragas-standalone-page",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        const classic = html
          .replace(
            /<script\s+type="module"(?:\s+crossorigin)?\s+src=/g,
            "<script defer src=",
          )
          .replace(
            /<link rel="stylesheet" crossorigin /g,
            '<link rel="stylesheet" ',
          );
        const csp = `<meta http-equiv="Content-Security-Policy" content="${policy}" />`;
        const blocks = dataFiles
          .map(
            (file) =>
              `<script type="application/json" data-file="${file}"></script>`,
          )
          .join("\n    ");
        return classic
          .replace(/<head>/, `<head>\n    ${csp}`)
          .replace(/<\/body>/, `  ${blocks}\n  </body>`);
      },
    },
  };
}
