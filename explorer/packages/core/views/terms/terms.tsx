// The terms view: every term with its literal, its definition and the rules
// that use it (each a link to its rule view). `TermsRegion` is plain props: it
// imports no data layer, so the element and the iframe mount it with rows in
// hand (react.components.1). `TermsPage` is the one orchestrator that asks the
// cache. Every word is the message module's.
import { InRulebookLanguage } from "../language.tsx";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, type ReactElement } from "react";
import * as z from "zod";
import {
  destinationPath,
  keys,
  retryLoad,
  type DataState,
  type Loaded,
  type RowsDocumentValue,
  rowsFile,
} from "../../data/index.ts";
import {
  createSay,
  missingFrame,
  noRowsFrame,
  notReadyFrame,
  staleBanner,
  catalogueLanguage,
} from "../../messages/index.ts";
import {
  Banner,
  Live,
  CopyableValue,
  Dash,
  EmptyFrame,
  ErrorFrame,
  Link,
  ServerText,
} from "../../parts/index.ts";
import { rowsRegion } from "../../selectors/index.ts";
import { termsView, type TermRow } from "./model/selectors.ts";
import "../../parts/base.css";
import "./terms.css";

export const termsSearchSchema = z.strictObject({
  /** The term a rule view linked to: scrolled to and marked (gragas#2396). */
  term: z.string().min(1).optional(),
});

const say = createSay(catalogueLanguage);

export const states = [
  "default",
  "loading",
  "empty",
  "error",
  "phone390",
  "stale",
] as const;

const termId = (slug: string): string => `term-${slug}`;

function TermItem({
  row,
  focused,
}: Readonly<{
  row: TermRow;
  focused: boolean;
}>): ReactElement {
  useEffect(() => {
    if (focused) {
      document
        .getElementById(termId(row.slug))
        ?.scrollIntoView({ block: "start" });
    }
  }, [focused, row.slug]);
  return (
    <li
      data-part="terms-term"
      id={termId(row.slug)}
      data-focused={focused ? "true" : undefined}
    >
      <h2>{row.slug}</h2>
      {focused ? (
        <p className="gr-terms-mark" data-part="terms-mark" role="note">
          {say("terms.focused")}
        </p>
      ) : null}
      <dl className="gr-terms-fields">
        <dt>{say("terms.literal")}</dt>
        <dd>
          {row.literal.kind === "dash" ? (
            <Dash reason={say(row.literal.reason)} />
          ) : (
            <CopyableValue value={row.literal.value} />
          )}
        </dd>
        <dt>{say("terms.definition")}</dt>
        <dd data-part="terms-definition">
          <p>
            <ServerText text={row.definition} />
          </p>
        </dd>
        <dt>{say("terms.used-by")}</dt>
        <dd>
          {row.usedBy.length === 0 ? (
            <p>{say("terms.used-by.none")}</p>
          ) : (
            <ul className="gr-terms-used">
              {row.usedBy.map((id) => (
                <li key={id}>
                  <Link href={`#${destinationPath({ route: "rule", id })}`}>
                    {id}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </dd>
      </dl>
    </li>
  );
}

function Content({
  document,
  focus,
}: Readonly<{
  document: RowsDocumentValue;
  focus: string | undefined;
}>): ReactElement {
  const view = termsView(document);
  if (view.rows.length === 0) {
    return (
      <EmptyFrame title={say("terms.no-terms")}>
        <p>{say("terms.handbook")}</p>
      </EmptyFrame>
    );
  }
  return (
    <>
      <p data-part="terms-counts">
        {say("terms.count", { count: view.rows.length })}
      </p>
      <ul className="gr-terms-list" aria-label={say("shell.view.terms")}>
        {view.rows.map((row) => (
          <TermItem key={row.slug} row={row} focused={row.slug === focus} />
        ))}
      </ul>
    </>
  );
}

export type TermsRegionProps = Readonly<{
  region: DataState<RowsDocumentValue>;
  /** The term a rule linked to; scrolled to and marked. */
  focus?: string | undefined;
  onRetry: () => void;
}>;

export function TermsRegion({
  region,
  focus,
  onRetry,
}: TermsRegionProps): ReactElement {
  return (
    <section data-view="terms" data-state={region.state}>
      <h1>{say("shell.view.terms")}</h1>
      <p className="gr-terms-question">{say("terms.question")}</p>
      {region.state === "loading" ? (
        <p role="status">{say("shell.loading")}</p>
      ) : null}
      {region.state === "empty" ? (
        <EmptyFrame
          title={
            region.why === "no-rows"
              ? say("terms.no-terms")
              : missingFrame(region.file)
          }
        >
          {region.why === "no-rows" ? (
            <>
              <p>{noRowsFrame(region.file)}</p>
              <p>{say("terms.handbook")}</p>
            </>
          ) : null}
        </EmptyFrame>
      ) : null}
      {region.state === "error" || region.state === "disconnected" ? (
        <ErrorFrame
          lastTried={region.state === "disconnected" ? region.at : undefined}
          message={
            region.state === "error" && region.cause.kind === "not-ready"
              ? notReadyFrame(
                  region.file,
                  region.cause.documentVersion,
                  region.cause.readerVersion,
                )
              : say("shell.data.failed", { file: region.file })
          }
          onRetry={onRetry}
        />
      ) : null}
      <Live>
        {region.state === "stale" ? (
          <Banner tone="warning">{staleBanner(region.ageMs)}</Banner>
        ) : null}
      </Live>
      {region.state === "ready" || region.state === "stale" ? (
        <InRulebookLanguage rows={region.value.rows}>
          <Content document={region.value} focus={focus} />
        </InRulebookLanguage>
      ) : null}
    </section>
  );
}

/** The page: reads the cached rows the route or the element loaded. */
export function TermsPage({
  search,
}: Readonly<{ search: z.output<typeof termsSearchSchema> }>): ReactElement {
  const client = useQueryClient();
  const rows = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
  });
  return (
    <TermsRegion
      region={rowsRegion(rows, rows.dataUpdatedAt)}
      focus={search.term}
      onRetry={() => {
        void retryLoad(client, rowsFile);
      }}
    />
  );
}
