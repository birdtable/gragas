// The one door to the custom element (ts.modules.4): importing the package
// defines nothing; `define()` registers the element under a name, once.
// @r2wc/react-to-web-component maps the attributes and properties to the React
// root's props; the element draws into an open shadow root.
import r2wc from "@r2wc/react-to-web-component";
import { Explorer } from "./explorer.tsx";

export const defaultName = "gragas-explorer";

/**
 * Registers the element under `name` and returns its class. A name already
 * registered is left as it is and its class returned, so calling it twice, or
 * from two plugins on one page, does not throw.
 */
export function define(name: string = defaultName): CustomElementConstructor {
  const known = customElements.get(name);
  if (known !== undefined) return known;
  const made = r2wc(Explorer, {
    shadow: "open",
    props: {
      src: "string",
      view: "string",
      part: "string",
      kind: "string",
      rule: "string",
      standing: "string",
      location: "string",
      full: "string",
    },
  });
  customElements.define(name, made);
  return made;
}
