// What the element says over every view, read from the rows.
import {
  createMessages,
  rowsQuery,
  viewMarks,
  type DataSource,
  catalogueLanguage,
} from "@gragas/core";
import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

const say = createMessages(catalogueLanguage);

export function Notices({
  source,
}: Readonly<{ source: DataSource }>): ReactElement | null {
  const value = useQuery(rowsQuery(source)).data?.value ?? null;
  if (value === null || !viewMarks(value).unreleased) return null;
  return <p role="note">{say("shell.unreleased")}</p>;
}
