import type { Meta, Story } from "../stories.ts";
import { ServerText, states, type ServerTextProps } from "./server-text.tsx";

const meta: Meta<ServerTextProps> = {
  title: "Parts/ServerText",
  states,
  component: ServerText,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<ServerTextProps>;

export const Sentence: S = {
  args: { text: "A rule names the check that holds it." },
};
export const OtherLanguage: S = {
  args: { text: "Une règle nomme son contrôle.", lang: "fr" },
};
