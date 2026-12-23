// A tool's button says whether its panel is open, and which part that is
// (web.accessibility.5), in the shell and in the embed; and a press renders the
// rows it concerns and no other (react.performance.1).
import { rowsRendered } from "../../core/test/rows-rendered.ts";
import { afterEach, describe, expect, test } from "vitest";
import { addresses, close, draw } from "./open-view.tsx";

afterEach(() => {
  close();
});

const openers = (): HTMLElement[] => [
  ...document.querySelectorAll<HTMLElement>(
    '[data-region="tools"] button[data-open]',
  ),
];

const panel = (): HTMLElement | null =>
  document.querySelector('[data-part="side-panel"]');

/** What each button says: its state, and the part it names. */
const said = (): (string | null)[] =>
  openers().map((button) => {
    const controls = button.getAttribute("aria-controls");
    const named =
      controls === null
        ? ""
        : document.getElementById(controls) === panel()
          ? " the panel"
          : " something else";
    return `${String(button.getAttribute("aria-expanded"))}${named}`;
  });

const closedBut = (open?: number): string[] =>
  openers().map((_, index) => (index === open ? "true the panel" : "false"));

const press = async (button: HTMLElement | null | undefined): Promise<void> => {
  const before = panel()?.getAttribute("aria-label");
  button?.click();
  await expect.poll(() => panel()?.getAttribute("aria-label")).not.toBe(before);
};

describe.each([{ embed: false }, { embed: true }])(
  "embed $embed",
  ({ embed }) => {
    test("a button says its panel is open, and a press renders its rows only", async () => {
      draw(addresses.tools, { embed, paged: true });
      await expect.poll(() => openers().length).toBeGreaterThan(1);
      expect(said()).toEqual(closedBut());

      const opened = await rowsRendered(() => press(openers()[0]));
      expect(said()).toEqual(closedBut(0));
      expect(opened).toBe(1);

      const switched = await rowsRendered(() => press(openers()[1]));
      expect(said()).toEqual(closedBut(1));
      expect(switched).toBe(2);

      const shut = await rowsRendered(() =>
        press(panel()?.querySelector("button")),
      );
      expect(said()).toEqual(closedBut());
      expect(shut).toBe(1);
    });
  },
);
