import type { Meta, Story } from "../stories.ts";
import { Identifier, states, type IdentifierProps } from "./identifier.tsx";

const meta: Meta<IdentifierProps> = {
  title: "Parts/Identifier",
  states,
  component: Identifier,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<IdentifierProps>;

export const Rule: S = { args: { value: "web.parts.8" } };
export const Version: S = { args: { value: "1.4.0" } };
export const Digest: S = { args: { value: "9f2c41d0a7b3e815" } };
