// The error frame: what a region says when its load failed. An alert that
// states what happened and offers Retry, a real button a keyboard reaches.
// With no answer from the server it is a status instead: it says it is
// disconnected and when it last tried (web.states.11). A status that arrives
// with its words in it is often not read out, so the region is mounted empty and
// the words are put into it a moment later.
import { Button } from "@base-ui/react/button";
import { useEffect, useState, type ReactElement } from "react";
import { createFormatter } from "../../formatter/index.ts";
import { say } from "../say.ts";
import "../base.css";
import "./error-frame.css";

export const states = ["with-retry", "disconnected"] as const;

const format = createFormatter();

/** Long enough for a screen reader to have met the empty region. */
const sayAfterMs = 100;

export type ErrorFrameProps = Readonly<{
  message: string;
  onRetry: () => void;
  /** Set when no answer came: the instant of the last try, in UTC milliseconds. */
  lastTried?: number | undefined;
}>;

export function ErrorFrame({
  message,
  onRetry,
  lastTried,
}: ErrorFrameProps): ReactElement {
  const offline = lastTried !== undefined;
  const [said, setSaid] = useState(false);
  useEffect(() => {
    const late = offline
      ? setTimeout(() => {
          setSaid(true);
        }, sayAfterMs)
      : undefined;
    return () => {
      clearTimeout(late);
    };
  }, [offline]);
  return (
    <div data-part="error-frame" role={offline ? undefined : "alert"}>
      {offline ? (
        <div role="status">
          {said ? (
            <>
              <p className="gr-frame-title">{say("part.offline.heading")}</p>
              <p className="gr-frame-hint">{message}</p>
              <p className="gr-frame-hint">
                {say("part.offline.at", {
                  time: format.dateTime(lastTried),
                })}
              </p>
            </>
          ) : null}
        </div>
      ) : (
        <>
          <p className="gr-frame-title">{say("part.error.heading")}</p>
          <p className="gr-frame-hint">{message}</p>
        </>
      )}
      <Button className="gr-button gr-target" onClick={onRetry}>
        {say("part.retry")}
      </Button>
    </div>
  );
}
