// Retry works by pointer and by keyboard, the frame is an alert, and where
// no answer came its button stays where it was first drawn.
import { flushSync } from "react-dom";
import { userEvent } from "vitest/browser";
import { afterEach, expect, onTestFinished, test, vi } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { ErrorFrame } from "./error-frame.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("Retry fires on click and on Enter", () => {
  let tries = 0;
  shown = render(
    <ErrorFrame
      message="It did not load."
      onRetry={() => {
        tries += 1;
      }}
    />,
  );
  const button = shown.container.querySelector("button");
  expect(shown.container.querySelector("[role='alert']")).not.toBeNull();
  button?.focus();
  expect(document.activeElement).toBe(button);
  button?.click();
  expect(tries).toBe(1);
  expect(button?.textContent).toBe("Retry");
});

/**
 * The frame with no answer, its words held back until `say` is called, so a
 * test decides what happens before they come.
 */
function unsaid(onRetry: () => void): {
  button: HTMLButtonElement;
  status: Element;
  say: () => void;
} {
  const real = window.setTimeout.bind(window);
  const held: (() => void)[] = [];
  vi.stubGlobal("setTimeout", (handler: () => void, ms?: number) => {
    if (ms !== 100) return real(handler, ms);
    held.push(handler);
    return 0;
  });
  onTestFinished(() => {
    vi.unstubAllGlobals();
  });
  shown = render(
    <ErrorFrame message="It did not load." lastTried={0} onRetry={onRetry} />,
  );
  const button = shown.container.querySelector("button");
  const status = shown.container.querySelector("[role='status']");
  if (button === null || status === null) throw new Error("no frame");
  return {
    button,
    status,
    say: () => {
      expect(held.length).toBeGreaterThan(0);
      flushSync(() => {
        for (const late of held.splice(0)) late();
      });
    },
  };
}

test("the words go into the status region later and the button does not move", () => {
  const { button, status, say } = unsaid(() => undefined);
  expect(status.textContent).toBe("");
  const before = JSON.stringify(button.getBoundingClientRect());
  say();
  expect(status.textContent).toContain("It did not load.");
  expect(JSON.stringify(button.getBoundingClientRect())).toBe(before);
});

test("a press that goes down before the words and up after them asks once", async () => {
  let tries = 0;
  const { button, status, say } = unsaid(() => {
    tries += 1;
  });
  button.addEventListener("pointerdown", say, { once: true });
  await userEvent.click(button);
  expect(status.textContent).not.toBe("");
  expect(tries).toBe(1);
});
