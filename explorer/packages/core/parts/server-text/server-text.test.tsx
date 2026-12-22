// The part says whose words it draws and in which language.
import { afterEach, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { ServerText } from "./server-text.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("draws the sentence as written, marked and in English", () => {
  shown = render(<ServerText text="A sentence." />);
  const mark = shown.container.querySelector("[data-part='server-text']");
  expect(mark?.textContent).toBe("A sentence.");
  expect(mark?.getAttribute("lang")).toBe("en");
});

test("says the document's language where it has one", () => {
  shown = render(<ServerText text="Une phrase." lang="fr" />);
  expect(shown.container.querySelector("[lang='fr']")?.textContent).toBe(
    "Une phrase.",
  );
});
