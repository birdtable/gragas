// A list table keeps its table roles when its rows are restyled as stacks: a
// display change on table elements drops the implied roles in WebKit, so each
// element states its own (web.layout.1). The stack here is the compact one.
import { page } from "vitest/browser";
import { afterEach, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { ListTable } from "./list-table.tsx";

let shown: Rendered | undefined;
let stack: HTMLStyleElement | undefined;
afterEach(() => {
  shown?.unmount();
  stack?.remove();
  shown = undefined;
  stack = undefined;
});

const columns = [
  { key: "rule", label: "Rule" },
  { key: "n", label: "Count", numeric: true },
] as const;

test("stacked, every table element still says its role", async () => {
  stack = document.createElement("style");
  stack.textContent =
    "[data-part='list-table'] :is(table, caption, thead, tbody, tr, th, td) { display: block }";
  document.head.append(stack);
  shown = render(
    <ListTable
      caption="Rules"
      columns={columns}
      rows={[
        { id: "a", cells: { rule: "naming.go-package", n: "12" } },
        { id: "b", cells: { rule: "errors.wrap-with-context", n: "3" } },
      ]}
    />,
  );
  const td = shown.container.querySelector("td");
  expect(td === null ? "" : getComputedStyle(td).display).toBe("block");
  const roles = [
    ...shown.container.querySelectorAll("table, thead, tbody, tr, th, td"),
  ].map((el) => `${el.tagName.toLowerCase()}:${el.getAttribute("role") ?? ""}`);
  expect(roles).toEqual([
    "table:table",
    "thead:rowgroup",
    "tr:row",
    "th:columnheader",
    "th:columnheader",
    "tbody:rowgroup",
    "tr:row",
    "td:cell",
    "td:cell",
    "tr:row",
    "td:cell",
    "td:cell",
  ]);
  const table = page.getByRole("table", { name: "Rules" });
  await expect.element(table).toBeInTheDocument();
  expect(table.getByRole("row").all()).toHaveLength(3);
  expect(table.getByRole("columnheader").all()).toHaveLength(2);
  expect(table.getByRole("cell").all()).toHaveLength(4);
});
