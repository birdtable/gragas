// The rule view's page (gragas#2396): one rule's statement and standing, its
// anatomy, the bindings that hold it, the decisions and sources behind it, its
// history, and each term it uses as a link to that term's entry in the terms
// view (`#/terms?term=<slug>`, gragas#1685 line 1). `RuleRegion` is plain
// props and imports no data layer, so an embed mounts it with rows in hand
// (react.components.1); `RulePage` is the one orchestrator that asks the
// cache. A value nothing states is a dash with its reason
// (web.states.5); every word is the message module's.
import { standings } from "@gragas/tokens";
import { InRulebookLanguage } from "../language.tsx";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import * as z from "zod";
import {
  destinationPath,
  keys,
  retryLoad,
  type DataState,
  type Destination,
  type Loaded,
  type RowsDocumentValue,
  rowsFile,
} from "../../data/index.ts";
import {
  chained,
  createSay,
  missingFrame,
  noRowsFrame,
  staleBanner,
  type Dashable,
  catalogueLanguage,
} from "../../messages/index.ts";
import {
  Banner,
  Live,
  Dash,
  EmptyFrame,
  ErrorFrame,
  Link,
  StandingMarks,
  ServerText,
  Identifier,
} from "../../parts/index.ts";
import { rowsRegion, termsUsedBy } from "../../selectors/index.ts";
import {
  ruleView,
  type HistoryRow,
  type RuleView,
  type Rows,
} from "./model/selectors.ts";
import "../../parts/base.css";
import "./rule.css";

/** The rule's address names it; nothing is searched or filtered on this page. */
export const ruleSearchSchema = z.strictObject({});

const say = createSay(catalogueLanguage);

export const states = [
  "default",
  "loading",
  "empty",
  "error",
  "phone390",
  "stale",
] as const;

const href = (destination: Destination): string =>
  `#${destinationPath(destination)}`;

/** The hash of a term's entry in the terms view: the one link of line 1 of gragas#1685. */
export const termHref = (slug: string): string =>
  `#/terms?term=${encodeURIComponent(slug)}`;

function Cell({
  value,
  children,
}: Readonly<{
  value: Dashable<string>;
  children?: (text: string) => ReactElement;
}>): ReactElement {
  if (value.kind === "dash") return <Dash reason={say(value.reason)} />;
  return children === undefined ? <>{value.value}</> : children(value.value);
}

function Panel({
  name,
  title,
  children,
}: Readonly<{
  name: string;
  title: string;
  children: ReactElement | readonly ReactElement[];
}>): ReactElement {
  return (
    <section data-part={`rule-${name}`} aria-label={title}>
      <h2>{title}</h2>
      {children}
    </section>
  );
}

function Anatomy({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="anatomy" title={say("rule.anatomy")}>
      <p data-part="rule-statement">
        <ServerText text={view.anatomy.definition} />
      </p>
      <dl className="gr-rule-fields">
        <dt>{say("rule.reasoning")}</dt>
        <dd>
          <Cell value={view.anatomy.reasoning}>
            {(text) => <ServerText text={text} />}
          </Cell>
        </dd>
        {view.pairs.length === 0 ? null : (
          <>
            <dt>{say("rule.pairs")}</dt>
            <dd>
              {chained(
                say,
                "part.items",
                view.pairs.map((p) =>
                  say("rule.pairs.line", {
                    number: p.number,
                    target: p.targetType,
                  }),
                ),
              )}
            </dd>
          </>
        )}
      </dl>
    </Panel>
  );
}

function Bindings({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="bindings" title={say("rule.bindings")}>
      {view.bindings.length === 0 ? (
        <p>{say("rule.bindings.none")}</p>
      ) : (
        <ul className="gr-rule-list">
          {view.bindings.map((b) => (
            <li key={b.id} data-part="rule-binding">
              <Link href={href(b.destination)}>{b.entry}</Link>{" "}
              {say("rule.binding.line", { rung: b.rung, point: b.runPoint })}
              <dl className="gr-rule-fields">
                <dt>{say("rule.binding.remedy")}</dt>
                <dd>
                  <Cell value={b.remedy}>
                    {(text) => <ServerText text={text} />}
                  </Cell>
                </dd>
                <dt>{say("rule.binding.proof")}</dt>
                <dd>
                  {b.proof.kind === "dash" ? (
                    <Dash reason={say(b.proof.reason)} />
                  ) : (
                    say("proof.pass")
                  )}
                </dd>
              </dl>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

function Decisions({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="decisions" title={say("rule.decisions")}>
      {view.decisions.length === 0 ? (
        <p>{say("rule.decisions.none")}</p>
      ) : (
        <ul className="gr-rule-list">
          {view.decisions.map((d) => (
            <li key={d.slug} data-part="rule-decision">
              <Link href={href(d.destination)}>{d.slug}</Link>{" "}
              {say("rule.decision.line", {
                title: d.title,
                who: d.who,
                date: d.date,
              })}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

function Sources({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="sources" title={say("rule.sources")}>
      {view.sources.length === 0 ? (
        <p>{say("rule.sources.none")}</p>
      ) : (
        <ul className="gr-rule-list">
          {view.sources.map((s) => (
            <li key={s.slug} data-part="rule-source">
              <Link href={href(s.destination)}>{s.slug}</Link>{" "}
              <ServerText text={s.title} /> ({s.kind}, {s.locator})
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

/** What one step's line holds, in words; what it lacks is left out. */
function stepLine(h: HistoryRow): string {
  return chained(
    say,
    "part.clauses",
    [
      say("rule.history.step", { number: h.number }),
      h.kind,
      h.status === null
        ? null
        : say("rule.history.status", { status: h.status }),
      h.when,
      h.who,
      h.decision === null
        ? null
        : say("rule.history.decision", { decision: h.decision }),
    ].filter((part) => part !== null),
  );
}

function Steps({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="history" title={say("rule.history")}>
      {view.history.length === 0 ? (
        <p>{say("rule.history.none")}</p>
      ) : (
        <ol className="gr-rule-list">
          {view.history.map((h) => (
            <li key={h.number} data-part="rule-step">
              {stepLine(h)}
            </li>
          ))}
        </ol>
      )}
    </Panel>
  );
}

function Terms({
  slugs,
}: Readonly<{ slugs: readonly string[] }>): ReactElement {
  return (
    <Panel name="terms" title={say("rule.terms")}>
      {slugs.length === 0 ? (
        <p>{say("rule.terms.none")}</p>
      ) : (
        <ul className="gr-rule-terms">
          {slugs.map((slug) => (
            <li key={slug} data-part="rule-term">
              <Link href={termHref(slug)}>{slug}</Link>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

function Relations({ view }: Readonly<{ view: RuleView }>): ReactElement {
  return (
    <Panel name="relations" title={say("rule.relations")}>
      {view.relations.length === 0 ? (
        <p>{say("rule.relations.none")}</p>
      ) : (
        <ul className="gr-rule-list">
          {view.relations.map((r) => (
            <li key={`${r.kind}-${r.rule}`}>
              {say("rule.relations.line", { kind: r.kind })}{" "}
              <Link href={href(r.destination)}>
                <Identifier value={r.rule} />
              </Link>
            </li>
          ))}
        </ul>
      )}
      <p>
        <Link href={href(view.relationsLink)}>
          {say("rule.relations-view")}
        </Link>
      </p>
    </Panel>
  );
}

function Content({
  rows,
  id,
}: Readonly<{
  rows: Rows;
  id: string;
}>): ReactElement {
  const view = ruleView(rows, id);
  if (view === null) {
    return (
      <EmptyFrame title={say("rule.missing", { id })}>
        <p>{say("rule.question")}</p>
      </EmptyFrame>
    );
  }
  return (
    <article data-part="rule" data-status={view.status}>
      <header>
        <h2 data-part="rule-id">
          <Identifier value={view.id} />
        </h2>
        <p data-part="rule-standing">
          {view.strength}, {view.status},{" "}
          <StandingMarks
            standing={view.standing}
            standings={standings}
            marks={view.marks}
          />
        </p>
        {view.books.length === 0 ? null : (
          <p data-part="rule-rulebooks">
            {say("rule.rulebooks", { names: view.books.join(", ") })}
          </p>
        )}
        {view.retired === null ? null : (
          <p data-part="rule-retired" role="note">
            {say("rule.retired")} {say("rule.retired.replaced")}{" "}
            {view.retired.replacement.kind === "dash" ? (
              <Dash reason={say(view.retired.replacement.reason)} />
            ) : (
              <Link href={href(view.retired.replacement.value)}>
                <Identifier value={view.retired.replacement.value.id} />
              </Link>
            )}
          </p>
        )}
      </header>
      <Anatomy view={view} />
      <Terms slugs={termsUsedBy(rows, view.id)} />
      <Bindings view={view} />
      <Decisions view={view} />
      <Sources view={view} />
      <Steps view={view} />
      <Relations view={view} />
    </article>
  );
}

export type RuleRegionProps = Readonly<{
  region: DataState<RowsDocumentValue>;
  /** The rule's id, from the address. */
  id: string;
  onRetry: () => void;
}>;

export function RuleRegion({
  region,
  id,
  onRetry,
}: RuleRegionProps): ReactElement {
  return (
    <section data-view="rule" data-state={region.state}>
      <h1>{say("shell.view.rule")}</h1>
      <p className="gr-rule-question">{say("rule.question")}</p>
      {region.state === "loading" ? (
        <p role="status">{say("shell.loading")}</p>
      ) : null}
      {region.state === "empty" ? (
        <EmptyFrame
          title={
            region.why === "no-rows"
              ? say("rule.missing", { id })
              : missingFrame(region.file)
          }
        >
          {region.why === "no-rows" ? <p>{noRowsFrame(region.file)}</p> : null}
        </EmptyFrame>
      ) : null}
      {region.state === "error" || region.state === "disconnected" ? (
        <ErrorFrame
          lastTried={region.state === "disconnected" ? region.at : undefined}
          message={say("shell.data.failed", { file: region.file })}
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
          <Content rows={region.value.rows} id={id} />
        </InRulebookLanguage>
      ) : null}
    </section>
  );
}

/** The page: reads the rows the route loaded, for the rule the address names. */
export function RulePage({
  params,
}: Readonly<{
  search: z.output<typeof ruleSearchSchema>;
  params: Readonly<Record<string, string>>;
}>): ReactElement {
  const client = useQueryClient();
  const rows = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
  });
  return (
    <RuleRegion
      region={rowsRegion(rows, rows.dataUpdatedAt)}
      id={params["id"] ?? ""}
      onRetry={() => {
        void retryLoad(client, rowsFile);
      }}
    />
  );
}
