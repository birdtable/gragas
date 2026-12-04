// Headers are real header cells; no rows is the empty frame, not a bare header.
// At phone width the rows stack and say the same facts (web.layout.1).
import { page } from "vitest/browser";
import { afterAll, afterEach, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { ListTable } from "./list-table.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

const columns = [
  { key: "rule", label: "Rule" },
  { key: "n", label: "Count", numeric: true },
] as const;

test("draws a header cell per column and a row per row", () => {
  shown = render(
    <ListTable
      caption="Rules"
      columns={columns}
      rows={[
        { id: "a", cells: { rule: "a", n: "1" } },
        { id: "b", cells: { rule: "b", n: "2" } },
      ]}
    />,
  );
  expect(shown.container.querySelectorAll("th[scope='col']")).toHaveLength(2);
  expect(shown.container.querySelectorAll("tbody tr")).toHaveLength(2);
  expect(shown.container.querySelector("caption")?.textContent).toBe("Rules");
});

test("with no rows shows the empty frame and no table", () => {
  shown = render(<ListTable caption="Rules" columns={columns} rows={[]} />);
  expect(shown.container.querySelector("table")).toBeNull();
  expect(
    shown.container.querySelector("[data-part='empty-frame']"),
  ).not.toBeNull();
});

/** Each row's facts as label and value: the label is the column's header cell when the table is a table, and the cell's own label when it is stacked. */
function facts(container: HTMLElement, stacked: boolean): string[][] {
  const headers = [...container.querySelectorAll("th")].map(
    (th) => th.textContent,
  );
  return [...container.querySelectorAll("tbody tr")].map((tr) =>
    [...tr.querySelectorAll("td")].map((td, i) => {
      const label = stacked
        ? getComputedStyle(td, "::before").content.replace(/^"|"$/g, "")
        : (headers[i] ?? "");
      return `${label}: ${td.textContent}`;
    }),
  );
}

test("at phone width stacks each row and says the same facts as the table", async () => {
  const rows = [
    { id: "a", cells: { rule: "naming.go-package", n: "12" } },
    { id: "b", cells: { rule: "errors.wrap-with-context", n: "3" } },
  ];
  await page.viewport(1440, 900);
  shown = render(<ListTable caption="Rules" columns={columns} rows={rows} />);
  const cell = shown.container.querySelector("td");
  expect(cell === null ? "" : getComputedStyle(cell).display).toBe(
    "table-cell",
  );
  const wide = facts(shown.container, false);
  shown.unmount();

  await page.viewport(320, 800);
  shown = render(<ListTable caption="Rules" columns={columns} rows={rows} />);
  const tds = [...shown.container.querySelectorAll("td")];
  expect(tds.map((td) => getComputedStyle(td).display)).toEqual(
    tds.map(() => "block"),
  );
  expect(facts(shown.container, true)).toEqual(wide);
  expect(wide).toEqual([
    ["Rule: naming.go-package", "Count: 12"],
    ["Rule: errors.wrap-with-context", "Count: 3"],
  ]);
  // The header row is drawn nowhere and still read: hidden by clipping, never by display.
  const thead = shown.container.querySelector("thead");
  expect(thead === null ? "none" : getComputedStyle(thead).display).not.toBe(
    "none",
  );
  expect(shown.container.querySelectorAll("th[scope='col']")).toHaveLength(2);
  for (const td of tds) {
    expect(td.getBoundingClientRect().right).toBeLessThanOrEqual(321);
  }
});
