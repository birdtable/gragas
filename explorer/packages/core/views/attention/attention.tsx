// The attention view: the rules that need a person now, grouped by
// why, in seven kinds, each item with its rule, date and owner; the rulebook's
// open conflicts follow as a further list. The day is
// read once from the clock when the page draws and is shown (S55, web.content.4);
// "high override rate" needs two batches the release never carries, so it says
// "override rate: no batches given". The kind filter is in the URL
// (`#/attention?kind=overdue`), a link a keyboard reaches. The view is the
// rulebook's, never one project's. `AttentionRegion` is plain props and imports
// no data layer (react.components.1); `AttentionPage` is the one orchestrator.
import { InRulebookLanguage } from "../language.tsx";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import * as z from "zod";
import {
  dayStart,
  destinationPath,
  keys,
  retryLoad,
  today as clockToday,
  type DataState,
  type Loaded,
  type RowsDocumentValue,
} from "../../data/index.ts";
import { createFormatter } from "../../formatter/index.ts";
import {
  createSay,
  missingFrame,
  noRowsFrame,
  staleBanner,
  catalogueLanguage,
} from "../../messages/index.ts";
import {
  Banner,
  Live,
  Dash,
  EmptyFrame,
  ErrorFrame,
  Link,
  ServerText,
  Identifier,
} from "../../parts/index.ts";
import { rowsRegion } from "../../selectors/index.ts";
import {
  attentionKinds,
  attentionView,
  type AttentionGroup,
  type AttentionItem,
  type AttentionView,
  type Filters,
} from "./model/selectors.ts";
import "../../parts/base.css";
import "./attention.css";

export const attentionSearchSchema = z.strictObject({
  kind: z.enum(attentionKinds).optional(),
});

const say = createSay(catalogueLanguage);
const format = createFormatter();

export const states = [
  "default",
  "loading",
  "empty",
  "error",
  "phone390",
  "stale",
] as const;

const hrefFor = (kind: Filters["kind"]): string =>
  kind === undefined ? "#/attention" : `#/attention?kind=${kind}`;

const dayText = (day: string): string => format.date(dayStart(day));

function Kinds({ filters }: Readonly<{ filters: Filters }>): ReactElement {
  return (
    <nav data-part="attention-filter" aria-label={say("attention.filter.kind")}>
      <p className="gr-attention-mark">{say("attention.filter.kind")}</p>
      <ul className="gr-attention-options">
        {[undefined, ...attentionKinds].map((kind) => (
          <li key={kind ?? "all"}>
            <Link href={hrefFor(kind)}>
              <span aria-current={filters.kind === kind ? "true" : undefined}>
                {kind === undefined
                  ? say("attention.filter.all")
                  : say(`attention.kind.${kind}`)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {filters.kind === undefined ? null : (
        <p>
          {/* The link goes once nothing is filtered: focus first goes to "all". */}
          <Link
            href="#/attention"
            onFollow={(link, focus) => {
              link
                .closest("[data-part='attention-filter']")
                ?.querySelector<HTMLElement>("li a")
                ?.focus(focus);
            }}
          >
            {say("attention.filter.clear")}
          </Link>
        </p>
      )}
    </nav>
  );
}

function Why({ item }: Readonly<{ item: AttentionItem }>): ReactElement {
  if (item.kind === "missing") {
    return (
      <p>
        {say("attention.why.missing", {
          what: format.list(
            item.missing.map((m) => say(`attention.missing.${m}`)),
          ),
        })}
      </p>
    );
  }
  if (item.kind === "trial-overrun" && item.trial !== null) {
    return (
      <p>
        {say("attention.why.trial-overrun", {
          shipped: format.number(item.trial.shipped, 0),
          allowed: format.number(item.trial.allowed, 0),
        })}
      </p>
    );
  }
  return <p>{say(`attention.why.${item.kind}`)}</p>;
}

function Item({ item }: Readonly<{ item: AttentionItem }>): ReactElement {
  const dateLabel =
    item.kind === "overdue"
      ? say("attention.item.date.review-by")
      : item.kind === "past-zero-by"
        ? say("attention.item.date.zero-by")
        : say("attention.item.date");
  return (
    <li data-part="attention-item" data-kind={item.kind}>
      <dl className="gr-attention-fields">
        <dt>{say("attention.item.rule")}</dt>
        <dd>
          <Link href={`#${destinationPath({ route: "rule", id: item.rule })}`}>
            <Identifier value={item.rule} />
          </Link>
        </dd>
        <dt>{say("attention.item.why")}</dt>
        <dd>
          <Why item={item} />
        </dd>
        <dt>{dateLabel}</dt>
        <dd data-part="attention-date">
          {item.date.kind === "dash" ? (
            <Dash reason={say(item.date.reason)} />
          ) : (
            dayText(item.date.value)
          )}
        </dd>
        <dt>{say("attention.item.owner")}</dt>
        <dd data-part="attention-owner">
          {item.owners.kind === "dash" ? (
            <Dash reason={say(item.owners.reason)} />
          ) : (
            format.list(item.owners.value)
          )}
        </dd>
      </dl>
    </li>
  );
}

function Uncounted({
  uncounted,
}: Readonly<{
  uncounted: NonNullable<AttentionGroup["uncounted"]>;
}>): ReactElement {
  return (
    <>
      <p className="gr-attention-mark">{say("attention.trial.uncounted")}</p>
      <ul className="gr-attention-options">
        {uncounted.rules.map((rule) => (
          <li key={rule} data-part="attention-uncounted">
            <Link href={`#${destinationPath({ route: "rule", id: rule })}`}>
              {rule}
            </Link>{" "}
            <Dash reason={uncounted.why} />
          </li>
        ))}
      </ul>
    </>
  );
}

function Body({ group }: Readonly<{ group: AttentionGroup }>): ReactElement {
  if (group.uncounted !== null) {
    return <Uncounted uncounted={group.uncounted} />;
  }
  if (group.needsBatches) {
    return (
      <>
        <p data-part="attention-override-rate">
          {say("attention.override-rate.none")}
        </p>
        <p className="gr-attention-mark">
          {say("attention.override-rate.why")}
        </p>
      </>
    );
  }
  return (
    <>
      <p className="gr-attention-mark">
        {group.items.length === 0
          ? say("attention.group.empty")
          : say("attention.group.count", { count: group.items.length })}
      </p>
      <ul className="gr-attention-items">
        {group.items.map((item) => (
          <Item key={`${item.kind}/${item.rule}`} item={item} />
        ))}
      </ul>
    </>
  );
}

function Group({ group }: Readonly<{ group: AttentionGroup }>): ReactElement {
  return (
    <li data-part="attention-group" data-kind={group.kind}>
      <h2>{say(`attention.kind.${group.kind}`)}</h2>
      <Body group={group} />
    </li>
  );
}

function Further({ view }: Readonly<{ view: AttentionView }>): ReactElement {
  return (
    <div className="gr-attention-further">
      <section data-part="attention-further" data-kind="conflicts">
        <h2>{say("attention.conflicts")}</h2>
        {view.conflicts.length === 0 ? (
          <p>{say("attention.conflicts.none")}</p>
        ) : (
          <ul className="gr-attention-items">
            {view.conflicts.map((c) => (
              <li key={c.n} data-part="attention-conflict">
                <p>
                  <ServerText text={c.message} lang="en" />
                </p>
                <p className="gr-attention-mark">
                  {say("attention.conflicts.fix")}{" "}
                  {c.fix.kind === "dash" ? (
                    <Dash reason={say(c.fix.reason)} />
                  ) : (
                    <ServerText text={c.fix.value} lang="en" />
                  )}
                </p>
                <ul className="gr-attention-options">
                  {c.rules.map((rule) => (
                    <li key={rule}>
                      <Link
                        href={`#${destinationPath({ route: "rule", id: rule })}`}
                      >
                        {rule}
                      </Link>
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function Content({
  rows,
  today,
  filters,
}: Readonly<{
  rows: RowsDocumentValue["rows"];
  today: string;
  filters: Filters;
}>): ReactElement {
  const view = attentionView(rows, today, filters);
  const shown = view.shownCount;
  return (
    <>
      <p data-part="attention-today">
        {say("attention.today", { date: dayText(view.today) })}
      </p>
      {view.allProposed ? (
        <p data-part="attention-all-proposed" role="note">
          {say("attention.all-proposed")}
        </p>
      ) : null}
      <p data-part="attention-counts">
        {say("part.sentences", {
          first:
            view.itemCount === 0
              ? view.groups.some((g) => g.uncounted !== null)
                ? say("attention.nothing.counted")
                : say("attention.nothing")
              : say("attention.count", {
                  count: view.ruleCount,
                  items: format.number(view.itemCount, 0),
                }),
          next: say("attention.filter.shown", { count: shown }),
        })}
      </p>
      <Kinds filters={filters} />
      <ul
        className="gr-attention-groups"
        aria-label={say("shell.view.attention")}
      >
        {view.shownGroups.map((group) => (
          <Group key={group.kind} group={group} />
        ))}
      </ul>
      <Further view={view} />
    </>
  );
}

export type AttentionRegionProps = Readonly<{
  region: DataState<RowsDocumentValue>;
  /** The day the dates are judged against, `YYYY-MM-DD`: the clock's, read by the page. */
  today: string;
  /** The filter in the URL; none when absent. */
  filters?: Filters | undefined;
  onRetry: () => void;
}>;

export function AttentionRegion({
  region,
  today,
  filters,
  onRetry,
}: AttentionRegionProps): ReactElement {
  return (
    <section data-view="attention" data-state={region.state}>
      <h1>{say("shell.view.attention")}</h1>
      <p className="gr-attention-question">{say("attention.question")}</p>
      <p className="gr-attention-nothing">{say("attention.handbook")}</p>
      {region.state === "loading" ? (
        <p role="status">{say("shell.loading")}</p>
      ) : null}
      {region.state === "empty" ? (
        <EmptyFrame
          title={
            region.why === "no-rows"
              ? say("attention.nothing")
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
          <Content
            rows={region.value.rows}
            today={today}
            filters={filters ?? {}}
          />
        </InRulebookLanguage>
      ) : null}
    </section>
  );
}

/** The page: reads the rows and the clock, and hands them down. */
export function AttentionPage({
  search,
}: Readonly<{ search: z.output<typeof attentionSearchSchema> }>): ReactElement {
  const client = useQueryClient();
  const rows = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
  });
  const region = rowsRegion(rows, rows.dataUpdatedAt);
  return (
    <AttentionRegion
      region={region}
      today={clockToday()}
      filters={search}
      onRetry={() => {
        void retryLoad(client, region.file);
      }}
    />
  );
}
