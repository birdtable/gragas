// The list table: a captioned table of rows. Every column header is a real
// header cell, numbers align right, and no rows is the empty frame, never a
// header with nothing under it. At the compact breakpoint each row is a
// stack of its cells, each named by its column (web.layout.1).
import { memo, type ReactElement, type ReactNode } from "react";
import { EmptyFrame } from "../empty-frame/empty-frame.tsx";
import { same } from "../same.ts";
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
  /**
   * The plain values the cells are drawn from, every one of them: a row whose
   * values are deeply equal to the last ones keeps what it drew
   * (react.performance.1). Without it the row is drawn every time.
   */
  from?: unknown;
}>;

export type ListTableProps = Readonly<{
  caption: string;
  columns: readonly Column[];
  rows: readonly Row[];
}>;

type HeadProps = Readonly<{ columns: readonly Column[] }>;

const Head = memo(
  function Head({ columns }: HeadProps): ReactElement {
    return (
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
    );
  },
  (before, after) => same(before.columns, after.columns),
);

type BodyRowProps = HeadProps & Readonly<{ row: Row }>;

const BodyRow = memo(
  function BodyRow({ row, columns }: BodyRowProps): ReactElement {
    return (
      <tr role="row" data-row={row.id}>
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
    );
  },
  (before, after) =>
    after.row.from !== undefined &&
    before.row.id === after.row.id &&
    same(before.row.from, after.row.from) &&
    same(before.columns, after.columns),
);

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
          <Head columns={columns} />
        </thead>
        <tbody role="rowgroup">
          {rows.map((row) => (
            <BodyRow key={row.id} row={row} columns={columns} />
          ))}
        </tbody>
      </table>
    </div>
  );
}
