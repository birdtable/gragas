// The one way a view says which language its rows' sentences are in
// (web.content.11): every ServerText below reads it, and says "en" where the
// rows name none.
import type { ReactElement, ReactNode } from "react";
import type { RowsDocumentValue } from "../data/rows.gen.ts";
import { ServerLanguage } from "../parts/server-text/server-text.tsx";

export function InRulebookLanguage({
  rows,
  children,
}: Readonly<{
  rows: RowsDocumentValue["rows"];
  children: ReactNode;
}>): ReactElement {
  return (
    <ServerLanguage value={rows.rulebook[0]?.language}>
      {children}
    </ServerLanguage>
  );
}
