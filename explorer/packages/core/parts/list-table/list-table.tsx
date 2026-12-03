// The list table: a captioned table of rows. Every column header is a real
// header cell, numbers align right, and no rows is the empty frame, never a
// header with nothing under it. At the compact breakpoint each row is a
// stack of its cells, each named by its column (web.layout.1).
import type { ReactElement, ReactNode } from "react";
import { EmptyFrame } from "../empty-frame/empty-frame.tsx";
import { say } from "../say.ts";
import "../base.css";
import "./list-table.css";
// A table whose rows are restyled (the compact stack) loses its implied roles
// in WebKit, so each element states its table role outright (web.layout.1).
/* eslint-disable jsx-a11y/no-redundant-roles, jsx-a11y/no-interactive-element-to-noninteractive-role -- WebKit drops the implied roles under a display change */

export const states = ["rows", "one-row", "empty"] as const;

export type Column = Readonly<{
  key: string;
  label: string;
  numeric?: boolean;
}>;

export type Row = Readonly<{
  id: string;
  cells: Readonly<Record<string, ReactNode>>;
}>;

export type ListTableProps = Readonly<{
  caption: string;
  columns: readonly Column[];
  rows: readonly Row[];
}>;

export function ListTable({
  caption,
  columns,
  rows,
}: ListTableProps): ReactElement {
  if (rows.length === 0) {
    return (
      <div data-part="list-table" data-empty="">
        <EmptyFrame title={say("part.table.empty")} />
      </div>
    );
  }
  return (
    <div data-part="list-table">
      <table role="table">
        <caption>{caption}</caption>
        <thead role="rowgroup">
          <tr role="row">
            {columns.map((column) => (
              <th
                role="columnheader"
                key={column.key}
                scope="col"
                data-numeric={column.numeric === true ? "" : undefined}
              >
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody role="rowgroup">
          {rows.map((row) => (
            <tr role="row" key={row.id} data-row={row.id}>
              {columns.map((column) => (
                <td
                  role="cell"
                  key={column.key}
                  data-label={column.label}
                  data-numeric={column.numeric === true ? "" : undefined}
                >
                  {row.cells[column.key]}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
