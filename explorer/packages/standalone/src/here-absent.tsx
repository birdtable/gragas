// The page at #/here in the iframe entry, which is built without the here view
// (A53, S38): it says the view is not in this packaging. The standalone entry
// carries the view itself (compose.ts).
import { EmptyFrame } from "@gragas/core/parts";
import type { ReactElement } from "react";
import { say } from "./say.ts";

/** The iframe entry's page: here is never in that build. */
export function HereUnavailablePage(): ReactElement {
  return (
    <section data-view="here" data-absent="packaging">
      <input type="text" />
      <h1>{say("shell.view.here")}</h1>
      <EmptyFrame title={say("shell.here.unavailable")} />
    </section>
  );
}
