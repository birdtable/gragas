// What the engine cannot decide under an open overlay: whether the page behind
// it, hidden from a screen reader, still takes focus. Pressing Tab decides it.
import { userEvent } from "vitest/browser";
import type { Settled } from "./axe.ts";

/** More stops than any part's story holds. */
const presses = 20;

/** Tabs round the page as it is drawn, and settles a hidden element only if
 * focus never came to it or into it. */
export async function trapped(): Promise<Settled> {
  const reached: Element[] = [];
  // A reader who opened it is inside it: start where they are.
  document
    .querySelector<HTMLElement>(
      '[role$="dialog"] :is(button, input, a[href], [tabindex="0"])',
    )
    ?.focus();
  for (let i = 0; i < presses; i += 1) {
    await userEvent.tab();
    // A guard may move focus on in the next frame: a press before that walks
    // past the trap, which no reader is fast enough to do.
    await new Promise((done) => requestAnimationFrame(done));
    const at = document.activeElement;
    // The library's focus guards pass focus straight on (axe.ts).
    if (at !== null && !at.matches("[data-base-ui-focus-guard]")) {
      reached.push(at);
    }
  }
  return (rule, element) =>
    rule === "aria-hidden-focus" &&
    reached.length > 0 &&
    !reached.some((at) => element.contains(at));
}
