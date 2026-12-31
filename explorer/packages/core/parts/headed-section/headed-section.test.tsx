// The section's name is its heading's text, and it carries only the attributes
// its caller passed.
import { afterEach, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { HeadedSection } from "./headed-section.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("is named by its heading and writes no attribute it was not given", () => {
  shown = render(
    <HeadedSection title="History" region="group">
      <p>body</p>
    </HeadedSection>,
  );
  const section = shown.container.querySelector("section");
  expect(section?.querySelector("h2")?.textContent).toBe("History");
  expect(section?.getAttribute("aria-label")).toBe("History");
  expect(section?.getAttributeNames().sort()).toEqual([
    "aria-label",
    "data-region",
  ]);
});
