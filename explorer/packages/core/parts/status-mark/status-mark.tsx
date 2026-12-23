// The status mark (spec 17): a standing, a status or an observation is always
// its word and its symbol together, with the colour role added on top, so
// nothing is told by colour alone (web.accessibility.4). A mark (trial, blocked,
// unproven) sits beside a standing as a hollow, an outlined or a dotted chip
// that carries its own word and symbol.
import type { ReactElement } from "react";
import type { marks, observations, standings, statuses } from "@gragas/tokens";
import {
  markSymbols,
  observationSymbols,
  statusSymbols,
} from "../../messages/index.ts";
import { say } from "../say.ts";
import "../base.css";
import "./status-mark.css";

export type Standing = (typeof standings)[number]["standing"];
export type Status = (typeof statuses)[number]["status"];
export type Observation = (typeof observations)[number]["observation"];
export type Mark = (typeof marks)[number]["mark"];

/** The standings the caller knows: each with its symbol and colour role. */
export type Standings = readonly Readonly<{
  standing: Standing;
  symbol: string;
  role: string;
}>[];

export type StatusMarkProps = Readonly<
  | { standing: Standing; standings: Standings; mark?: Mark }
  | { status: Status }
  | { observation: Observation }
>;

function Chip({
  symbol,
  word,
}: {
  readonly symbol: string;
  readonly word: string;
}): ReactElement {
  return (
    <>
      <span className="gr-status-symbol" aria-hidden="true">
        {symbol}
      </span>
      <span className="gr-status-word">{word}</span>
    </>
  );
}

export function StatusMark(props: StatusMarkProps): ReactElement {
  if ("status" in props) {
    return (
      <span data-part="status-mark" data-status={props.status}>
        <Chip
          symbol={statusSymbols[props.status]}
          word={say(`status.${props.status}`)}
        />
      </span>
    );
  }
  if ("observation" in props) {
    return (
      <span data-part="status-mark" data-observation={props.observation}>
        <Chip
          symbol={observationSymbols[props.observation]}
          word={say(`observation.${props.observation}`)}
        />
      </span>
    );
  }
  const { standing, standings: known, mark } = props;
  const entry = known.find((s) => s.standing === standing);
  return (
    <span
      data-part="status-mark"
      data-standing={standing}
      data-role={entry?.role ?? "grey"}
    >
      <Chip symbol={entry?.symbol ?? ""} word={say(`standing.${standing}`)} />
      {mark === undefined ? null : (
        <>
          <span className="gr-hidden">, </span>
          <span className="gr-status-mark" data-mark={mark}>
            <Chip symbol={markSymbols[mark]} word={say(`mark.${mark}`)} />
          </span>
        </>
      )}
    </span>
  );
}

/** A rule's standing with all its marks: the first beside the word, each other as its own chip. */
export function StandingMarks({
  standing,
  standings: known,
  marks: carried,
}: Readonly<{
  standing: Standing;
  standings: Standings;
  marks: readonly Mark[];
}>): ReactElement {
  const [first, ...rest] = carried;
  return (
    <span className="gr-standing">
      {first === undefined ? (
        <StatusMark standing={standing} standings={known} />
      ) : (
        <StatusMark standing={standing} standings={known} mark={first} />
      )}
      {rest.map((mark) => (
        <span key={mark} data-part="rule-mark" data-mark={mark}>
          <span aria-hidden="true">{markSymbols[mark]}</span>{" "}
          <span>{say(`mark.${mark}`)}</span>
        </span>
      ))}
    </span>
  );
}
