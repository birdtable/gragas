// A section named by its own heading: the label a screen reader lists it under
// is the text its `h2` draws, so the two cannot drift apart. The attributes a
// caller finds its section by are the caller's, and one left out is not written.
import type { ReactElement, ReactNode } from "react";
import "../base.css";
import "./headed-section.css";

export const states = ["default"] as const;

export type HeadedSectionProps = Readonly<{
  title: string;
  children: ReactNode;
  /** The section's `data-part`. */
  part?: string;
  /** The section's `data-region`. */
  region?: string;
  /** The section's `data-group`. */
  group?: string;
  headingClass?: string;
}>;

export function HeadedSection({
  title,
  children,
  part,
  region,
  group,
  headingClass,
}: HeadedSectionProps): ReactElement {
  return (
    <section
      data-part={part}
      data-region={region}
      data-group={group}
      aria-label={title}
    >
      <h2 className={headingClass}>{title}</h2>
      {children}
    </section>
  );
}
