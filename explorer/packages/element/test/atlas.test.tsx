// The atlas walked in the element (core/test/atlas-walk.ts), its address in the
// `location` attribute and read from the moves the element says it makes.
import { walk, type Host } from "../../core/test/atlas-walk.ts";
import { define } from "../src/index.ts";
import { folder, refuses, serveRulebook, shadowPage } from "./atlas-element.ts";

const serve = serveRulebook();
let drawn: HTMLElement | undefined;

const element: Host = {
  name: "element",
  refuses,
  load: ({ address, documents }) => {
    serve(documents);
    define();
    let at = address.slice(1);
    return shadowPage(
      () => {
        const made = document.createElement("gragas-explorer");
        made.setAttribute("src", `${folder}bundle.json`);
        made.setAttribute("location", at);
        made.addEventListener("gragas-navigate", (event) => {
          if (!(event instanceof CustomEvent)) return;
          const detail: unknown = event.detail;
          if (typeof detail !== "object" || detail === null) return;
          at = String(Reflect.get(detail, "location"));
        });
        document.body.append(made);
        drawn = made;
        return document.body;
      },
      () => decodeURIComponent(at),
    );
  },
  close: () => {
    drawn?.remove();
    drawn = undefined;
  },
};

walk(element);
