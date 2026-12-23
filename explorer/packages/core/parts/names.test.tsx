// The floor of names (web.accessibility.9) over planted markup, and that the
// findings every story sweep reads hold it.
import { afterEach, describe, expect, test } from "vitest";
import { findings } from "../test/axe.ts";
import { misnamed } from "../test/names.ts";
import { render, type Rendered } from "../test/render.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const pixel = "data:image/gif;base64,R0lGODlhAQABAAAAACw=";

/** The kinds of the findings on the drawn markup, without their elements. */
function kinds(): string[] {
  return misnamed().map((found) => found.slice(0, found.indexOf(":")));
}

describe("the floor of names", () => {
  test("fails a file name as alt text", () => {
    shown = render(<img src={pixel} alt="IMG_0043.png" />);
    expect(kinds()).toEqual(['name, "IMG_0043.png"']);
  });

  test("fails a link named click here, and a control with no name", () => {
    shown = render(
      <p>
        <a href="#rules">Click here</a>
        <button type="button" />
      </p>,
    );
    expect(kinds()).toEqual(['name, "Click here"', "name, none"]);
  });

  test("fails a field whose label is not seen", () => {
    shown = render(<input type="search" aria-label="Search" />);
    expect(kinds()).toEqual(["label, none seen"]);
  });

  test("fails error text no field is tied to", () => {
    shown = render(
      <div>
        <label>
          Report <input type="text" aria-invalid="true" />
        </label>
        <p role="alert">Not a report.</p>
      </div>,
    );
    expect(kinds()).toEqual(["error, no text tied", "error, tied to no field"]);
  });

  test("looks inside an open shadow root, and ties ids within it", () => {
    shown = render(<div />);
    const host = document.createElement("div");
    shown.container.append(host);
    const inside = host.attachShadow({ mode: "open" });
    const make = (tag: string, set: Record<string, string>): HTMLElement => {
      const element = document.createElement(tag);
      for (const [name, value] of Object.entries(set)) {
        element.setAttribute(name, value);
      }
      return element;
    };
    const label = make("label", {});
    label.append(
      "Report ",
      make("input", {
        type: "text",
        "aria-describedby": "why",
        "aria-invalid": "true",
      }),
    );
    const why = make("p", { role: "alert", id: "why" });
    why.append("Not a report.");
    inside.append(make("input", { type: "text" }), label, why);
    expect(kinds()).toEqual(["name, none", "label, none seen"]);
    host.setAttribute("aria-hidden", "true");
    expect(misnamed()).toEqual([]);
  });

  test("passes a named picture, a seen label and tied error text", () => {
    shown = render(
      <div>
        <img src={pixel} alt="The standing of each rule" />
        <img src={pixel} alt="" />
        <label>
          Report{" "}
          <input type="text" aria-invalid="true" aria-describedby="why" />
        </label>
        <p role="alert" id="why">
          Not a report.
        </p>
      </div>,
    );
    expect(misnamed()).toEqual([]);
  });

  test("is among the findings the story sweeps read", async () => {
    shown = render(<img src={pixel} alt="IMG_0043.png" />);
    expect(await findings("view")).toEqual([
      expect.stringContaining('name, "IMG_0043.png"'),
    ]);
  });
});
