// An identifier shows its value and nothing else, in mono.
import { afterEach, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { Identifier } from "./identifier.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("shows the value in mono", () => {
  shown = render(<Identifier value="web.parts.8" />);
  const part = shown.container.querySelector("[data-part='identifier'] > span");
  expect(part?.textContent).toBe("web.parts.8");
  expect(part && getComputedStyle(part).fontFamily).toContain("mono");
});
