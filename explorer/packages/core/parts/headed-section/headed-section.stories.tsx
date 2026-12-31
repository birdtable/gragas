import type { Meta, Story } from "../stories.ts";
import {
  HeadedSection,
  states,
  type HeadedSectionProps,
} from "./headed-section.tsx";

const meta: Meta<HeadedSectionProps> = {
  title: "Parts/Headed section",
  states,
  component: HeadedSection,
  parameters: { a11y: { known: [] } },
};

export default meta;
type S = Story<HeadedSectionProps>;

export const Default: S = {
  args: {
    part: "headed-section",
    title: "History",
    children: <p>Nothing has changed yet.</p>,
  },
};
