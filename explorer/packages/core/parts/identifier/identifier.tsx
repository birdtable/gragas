// An identifier as a reader sees it: a rule's id, a version or a digest, in
// mono, so it is told from prose and reads the same in every view
// (web.parts.8).
import type { ReactElement } from "react";
import "../base.css";
import "./identifier.css";

export const states = ["rule", "version", "digest"] as const;

export type IdentifierProps = Readonly<{ value: string }>;

export function Identifier({ value }: IdentifierProps): ReactElement {
  return (
    <span data-part="identifier">
      <span className="gr-identifier">{value}</span>
    </span>
  );
}
