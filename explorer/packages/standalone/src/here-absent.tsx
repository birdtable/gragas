// The page at #/here when the here view is not in the build: in the standalone
// entry until the here view lands (it replaces this row of compose.ts), and in
// the iframe entry always, since that entry is built without it (A53, S38).
import { EmptyFrame } from "@gragas/core/parts";
import type { ReactElement } from "react";
import { say } from "./say.ts";

export type HereAbsence = "not-built" | "packaging";

export type HereAbsentProps = Readonly<{ why: HereAbsence }>;

export function HereAbsentPage({ why }: HereAbsentProps): ReactElement {
  return (
    <section data-view="here" data-absent={why}>
      <h1>{say("shell.view.here")}</h1>
      <EmptyFrame
        title={say(
          why === "packaging" ? "shell.here.unavailable" : "shell.not-built",
        )}
      />
    </section>
  );
}

/** The standalone entry's stand-in until the here view lands. */
export function HereNotBuiltPage(): ReactElement {
  return <HereAbsentPage why="not-built" />;
}

/** The iframe entry's page: here is never in that build. */
export function HereUnavailablePage(): ReactElement {
  return <HereAbsentPage why="packaging" />;
}
