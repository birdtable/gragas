// The atlas walked in the standalone page and in the iframe (core/test/
// atlas-walk.ts). The iframe's cells run the embed build itself in a frame
// (built-embed.ts).
import { vi } from "vitest";
import { commands } from "vitest/browser";
import { walk, type Host } from "../../core/test/atlas-walk.ts";
import { close, draw, where } from "./open-view.tsx";

const refuses = {
  selector: '[data-absent="packaging"]',
  says: "which only the standalone page carries",
};

const standalone: Host = {
  name: "standalone",
  refuses,
  load: ({ address, documents, paged = false, report }) => {
    const asked = vi.spyOn(window, "fetch");
    draw(address, {
      documents,
      // Nothing is served there, so a report not beside the page is not found.
      base: new URL("/__embed/none/", window.location.href).href,
      paged,
      ...(report === undefined ? {} : { report }),
    });
    return Promise.resolve({
      root: document,
      main: "main",
      text: () => document.body.textContent,
      address: where,
      strayed: () => asked.mock.calls.map(([input]) => String(input)),
    });
  },
  close,
};

let frame: HTMLIFrameElement | undefined;

const iframe: Host = {
  name: "iframe",
  refuses,
  load: async ({ address, set, documents }) => {
    const path = await commands.builtEmbed(set, documents);
    const shown = document.createElement("iframe");
    shown.width = "1200";
    shown.height = "800";
    const loaded = new Promise((resolve) => {
      shown.addEventListener("load", resolve, { once: true });
    });
    shown.src = `${path}${address}${address.includes("?") ? "&" : "?"}embed=1`;
    document.body.append(shown);
    frame = shown;
    await loaded;
    const { contentDocument: root, contentWindow: win } = shown;
    if (root === null || win === null) throw new Error("the frame has no page");
    const own = new URL(path.replace(/[^/]*$/, ""), window.location.href).href;
    return {
      root,
      main: "main",
      text: () => root.body.textContent,
      address: () => decodeURIComponent(win.location.hash),
      strayed: () =>
        win.performance
          .getEntriesByType("resource")
          .map((e) => e.name)
          .filter((name) => !name.startsWith(own)),
    };
  },
  close: () => {
    frame?.remove();
    frame = undefined;
  },
};

walk(standalone);
walk(iframe);
