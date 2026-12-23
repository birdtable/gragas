// The server's own sentence (web.content.11): shown as the release wrote it,
// said to be in the release's language and never translated.
import { createContext, useContext, type ReactElement } from "react";
import "../base.css";
import "./server-text.css";

export const states = ["sentence", "other-language"] as const;

/** The language of the rulebook whose sentences are drawn below. */
export const ServerLanguage = createContext<string | undefined>(undefined);

export type ServerTextProps = Readonly<{
  text: string;
  /** Overrides the language of the rulebook around it. */
  lang?: string | undefined;
}>;

export function ServerText({ text, lang }: ServerTextProps): ReactElement {
  const rulebook = useContext(ServerLanguage);
  return (
    <span data-part="server-text" lang={lang ?? rulebook ?? "en"}>
      {text}
    </span>
  );
}
