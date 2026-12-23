// The link part: an anchor. One that leaves the page opens a new tab and says so
// in words a screen reader reads, with rel set so the new page gets no handle on
// this one.
import type { ReactElement, ReactNode } from "react";
import { say } from "../say.ts";
import "../base.css";
import "./link.css";

export const states = ["internal", "external"] as const;

export type LinkProps = Readonly<{
  href: string;
  external?: boolean;
  children: ReactNode;
  /** Told of a press on an internal link, with the link. */
  onFollow?: (link: HTMLElement) => void;
}>;

export function Link({
  href,
  external,
  children,
  onFollow,
}: LinkProps): ReactElement {
  if (external === true) {
    return (
      <a
        data-part="link"
        className="gr-target"
        href={href}
        target="_blank"
        rel="noopener noreferrer"
      >
        {children}
        <span className="gr-hidden"> {say("part.link.new-tab")}</span>
      </a>
    );
  }
  return (
    <a
      data-part="link"
      className="gr-target"
      href={href}
      onClick={(event) => {
        onFollow?.(event.currentTarget);
      }}
    >
      {children}
    </a>
  );
}
