// The banner: a notice on a page. Its tone is a word and an icon together, never
// a colour alone; an error is announced at once (alert), the rest politely. A
// banner inside `Live` takes that region's politeness and has none of its own, so
// it is read out once.
import { Button } from "@base-ui/react/button";
import {
  createContext,
  useContext,
  type ReactElement,
  type ReactNode,
} from "react";
import { Icon, type IconName } from "../icons.tsx";
import { say } from "../say.ts";
import "../base.css";
import "./banner.css";

export const tones = ["info", "success", "warning", "error"] as const;
export type Tone = (typeof tones)[number];

export const states = [...tones, "dismissible"] as const;

const toneIcon: Readonly<Record<Tone, IconName>> = {
  info: "info",
  success: "check",
  warning: "warning",
  error: "warning",
};

const InLive = createContext(false);

export type BannerProps = Readonly<{
  tone: Tone;
  children: ReactNode;
  onDismiss?: () => void;
}>;

export function Banner({
  tone,
  children,
  onDismiss,
}: BannerProps): ReactElement {
  const inLive = useContext(InLive);
  const own = tone === "error" ? "alert" : "status";
  return (
    <div data-part="banner" data-tone={tone} role={inLive ? undefined : own}>
      <Icon name={toneIcon[tone]} />
      <span className="gr-banner-tone">{say(`part.banner.${tone}`)}</span>
      <span className="gr-banner-body">{children}</span>
      {onDismiss === undefined ? null : (
        <Button
          className="gr-button gr-target"
          aria-label={say("part.dismiss")}
          onClick={onDismiss}
        >
          <Icon name="close" />
        </Button>
      )}
    </div>
  );
}

/** Where a page's notices arrive, and a number that changes under a filter. It
 * is on the page before what comes into it, so a screen reader reads that out
 * (web.accessibility.10): a notice that came with its own region may be missed. */
export function Live({ children }: { children: ReactNode }): ReactElement {
  return (
    <div className="gr-live" aria-live="polite" aria-atomic="true">
      <InLive value={true}>{children}</InLive>
    </div>
  );
}
