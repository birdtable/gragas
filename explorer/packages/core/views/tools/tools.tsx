// The tools view's page: the heading, the filters and the grouping,
// the counts, a table of the tools with a standing bar each, the entries of each
// group with the rules bound to them, the entries no rule is bound to, and a side
// panel for the open tool. `ToolsPage` is the one orchestrator: it reads the
// loaded rows and the address and hands plain values to `ToolsBody`, which
// draws the six states of a data region and nothing else (web.structure.4).
import { standings } from "@gragas/tokens";
import { Button } from "@base-ui/react/button";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useRef, type ReactElement } from "react";
import {
  destinationPath,
  freshness,
  keys,
  retryLoad,
  type Loaded,
  type RowsDocumentValue,
  type DataState,
} from "../../data/index.ts";
import { createFormatter } from "../../formatter/index.ts";
import { rowsRegion } from "../../selectors/index.ts";
import {
  Banner,
  Live,
  Count,
  Dash,
  EmptyFrame,
  ErrorFrame,
  FilterBar,
  FilterSheet,
  HeadedSection,
  Link,
  ListTable,
  SidePanel,
  StackedStandingBar,
  Tile,
  type Row,
  useSheet,
  Identifier,
} from "../../parts/index.ts";
import { say } from "../../parts/say.ts";
import type { Dashable } from "../../messages/index.ts";
import type { ToolsSearch } from "./model/search.ts";
import {
  toolsView,
  type EntryRow,
  type Fold,
  type Group,
  type ToolRow,
  type ToolsQuery,
  type ToolsView,
} from "./model/selectors.ts";
import "../../parts/base.css";
import "./tools.css";

export const states = [
  "ready",
  "loading",
  "empty",
  "error",
  "stale",
  "disconnected",
] as const;

const format = createFormatter();

export type ToolsBodyProps = Readonly<{
  state: DataState<ToolsView>;
  /** What the address carries now: the next address is built from it. */
  query: ToolsQuery;
  /** "push" when the filter sheet opens, so Back closes it. */
  onQuery: (next: ToolsQuery, how?: "push") => void;
  /** Back one address; without it the sheet closes by a replace. */
  onBack?: (() => void) | undefined;
  onRetry: () => void;
}>;

/** The query with `patch` laid over it and every cleared key dropped. */
function patched(query: ToolsQuery, patch: ToolsQuery): ToolsQuery {
  const next: Record<string, unknown> = { ...query, ...patch };
  for (const key of Object.keys(next)) {
    if (next[key] === undefined) Reflect.deleteProperty(next, key);
  }
  return next;
}

/** A host that takes no search. */
const nowhere = (): void => undefined;

const href = (rule: string): string =>
  `#${destinationPath({ route: "rule", id: rule })}`;

function Shown({ value }: { readonly value: Dashable<string> }): ReactElement {
  return value.kind === "value" ? (
    <span>{value.value}</span>
  ) : (
    <Dash reason={say(value.reason)} />
  );
}

function Version({
  value,
}: {
  readonly value: Dashable<string>;
}): ReactElement {
  return value.kind === "value" ? (
    <Identifier value={value.value} />
  ) : (
    <Dash reason={say(value.reason)} />
  );
}

function Holders({ entry }: { readonly entry: EntryRow }): ReactElement {
  return (
    <ul className="gr-tools-holders">
      {entry.holders.map((h) => (
        <li key={`${h.rule}/${String(h.rung)}`}>
          <Link href={href(h.rule)}>
            <Identifier value={h.rule} />
          </Link>{" "}
          <span className="gr-tools-rung">
            {say("tools.rung", { rung: h.rung })}
          </span>
        </li>
      ))}
    </ul>
  );
}

function entryRows(entries: readonly EntryRow[]): Row[] {
  return entries.map((entry) => ({
    id: entry.id,
    from: entry,
    cells: {
      entry: entry.key,
      kind: entry.kind,
      value: (
        <Shown
          value={
            entry.holders[0]?.value ?? {
              kind: "dash",
              reason: "absent.none-recorded",
            }
          }
        />
      ),
      rules: <Holders entry={entry} />,
    },
  }));
}

const entryColumns = [
  { key: "entry", label: say("tools.col.entry") },
  { key: "kind", label: say("tools.col.kind") },
  { key: "value", label: say("tools.col.value") },
  { key: "rules", label: say("tools.col.rules-holding") },
] as const;

function FoldView({
  fold,
  group,
}: {
  readonly fold: Fold;
  readonly group: string;
}): ReactElement {
  return (
    <details data-region="fold" data-rule={fold.rule}>
      <summary className="gr-target">
        {say("tools.fold.summary", {
          rule: fold.rule,
          count: format.number(fold.entries.length),
        })}
      </summary>
      <ListTable
        caption={say("tools.entries.caption", {
          group: `${group}, ${fold.rule}`,
        })}
        columns={entryColumns}
        rows={entryRows(fold.entries)}
      />
    </details>
  );
}

function GroupView({ group }: { readonly group: Group }): ReactElement {
  return (
    <HeadedSection
      region="group"
      group={group.key}
      title={group.key}
      headingClass="gr-tools-group"
    >
      {group.entries.length === 0 ? null : (
        <ListTable
          caption={say("tools.entries.caption", { group: group.key })}
          columns={entryColumns}
          rows={entryRows(group.entries)}
        />
      )}
      {group.folds.map((fold) => (
        <FoldView key={fold.rule} fold={fold} group={group.key} />
      ))}
    </HeadedSection>
  );
}

function Panel({
  id,
  tool,
  onClose,
}: {
  readonly id: string;
  readonly tool: ToolRow;
  readonly onClose: (focus: FocusOptions) => void;
}): ReactElement {
  return (
    <SidePanel
      id={id}
      title={say("tools.panel.title", { tool: tool.tool })}
      onClose={onClose}
    >
      <dl className="gr-tools-facts">
        <dt>{say("tools.col.version")}</dt>
        <dd>
          <Version value={tool.version} />
        </dd>
        <dt>{say("tools.col.adapter")}</dt>
        <dd>
          <Shown value={tool.adapter} />
        </dd>
        <dt>{say("tools.col.entries")}</dt>
        <dd>
          <Count value={tool.entries} />
        </dd>
        <dt>{say("tools.col.rules")}</dt>
        <dd>
          <Count value={tool.rules} />
        </dd>
      </dl>
      <Link
        href={`#${destinationPath({ route: "relations", kind: "tool-entry", id: tool.tool })}`}
      >
        {say("shell.view.relations")}
      </Link>
    </SidePanel>
  );
}

function Toggle({
  pressed,
  label,
  onPress,
}: {
  readonly pressed: boolean;
  readonly label: string;
  readonly onPress: () => void;
}): ReactElement {
  return (
    <Button
      className="gr-button gr-target"
      aria-pressed={pressed}
      onClick={onPress}
    >
      {label}
    </Button>
  );
}

function Ready({
  view,
  query,
  onQuery,
  onBack,
}: {
  readonly view: ToolsView;
  readonly query: ToolsQuery;
  readonly onQuery: (next: ToolsQuery, how?: "push") => void;
  readonly onBack: (() => void) | undefined;
}): ReactElement {
  const sheet = useSheet(query, { onSearch: onQuery, onBack });
  const list = useRef<HTMLDivElement>(null);
  // Close goes with its panel: focus first goes back to the panel's opener.
  const toOpener = (tool: string, focus: FocusOptions): void => {
    [...(list.current?.querySelectorAll<HTMLElement>("[data-open]") ?? [])]
      .find((button) => button.dataset["open"] === tool)
      ?.focus(focus);
  };
  const panel = useId();
  // What a button writes besides its own tool: the open tool is not part of it,
  // so opening one draws again only the rows whose state it changes.
  const rest = patched(query, { open: undefined });
  const rows: Row[] = view.tools.map((tool) => {
    const expanded = view.open?.tool === tool.tool;
    return {
      id: tool.tool,
      // The button writes through onQuery, so the row is drawn again with it.
      from: [tool, expanded, rest, onQuery],
      cells: {
        tool: (
          <Button
            className="gr-button gr-target"
            data-open={tool.tool}
            aria-label={say("tools.open", { tool: tool.tool })}
            aria-expanded={expanded}
            aria-controls={expanded ? panel : undefined}
            onClick={() => {
              onQuery(patched(rest, { open: tool.tool }));
            }}
          >
            {tool.tool}
          </Button>
        ),
        version: <Version value={tool.version} />,
        adapter: <Shown value={tool.adapter} />,
        entries: <Count value={tool.entries} />,
        rules: <Count value={tool.rules} />,
        standing: (
          <StackedStandingBar segments={tool.standings} standings={standings} />
        ),
      },
    };
  });
  return (
    <>
      <div data-region="controls">
        <div role="group" aria-label={say("tools.group.label")}>
          <span className="gr-tools-label">{say("tools.group.label")}</span>
          {(["tool", "kind"] as const).map((g) => (
            <Toggle
              key={g}
              pressed={view.grouping === g}
              label={say(`tools.group.${g}`)}
              onPress={() => {
                onQuery(
                  patched(query, { group: g === "tool" ? undefined : g }),
                );
              }}
            />
          ))}
        </div>
        <FilterSheet
          open={sheet.open}
          count={view.applied.length}
          onOpen={sheet.onOpen}
          onClose={sheet.onClose}
        >
          <div role="group" aria-label={say("tools.filter.tool")}>
            <span className="gr-tools-label">{say("tools.filter.tool")}</span>
            {view.tools.map((t) => (
              <Toggle
                key={t.tool}
                pressed={query.tool === t.tool}
                label={t.tool}
                onPress={() => {
                  onQuery(
                    patched(query, {
                      tool: query.tool === t.tool ? undefined : t.tool,
                    }),
                  );
                }}
              />
            ))}
          </div>
          <div role="group" aria-label={say("tools.filter.kind")}>
            <span className="gr-tools-label">{say("tools.filter.kind")}</span>
            {view.kinds.map((k) => (
              <Toggle
                key={k}
                pressed={query.kind === k}
                label={k}
                onPress={() => {
                  onQuery(
                    patched(query, { kind: query.kind === k ? undefined : k }),
                  );
                }}
              />
            ))}
          </div>
        </FilterSheet>
        <FilterBar
          filters={view.applied}
          onRemove={(name) => {
            onQuery(patched(query, { [name]: undefined }));
          }}
          onClear={() => {
            onQuery(
              patched(query, {
                tool: undefined,
                kind: undefined,
              }),
            );
          }}
        />
      </div>
      <div data-region="counts">
        <Tile
          label={say("tools.tile.tools")}
          value={<Count value={view.counts.tools} />}
        />
        <Tile
          label={say("tools.tile.entries")}
          value={<Count value={view.counts.entries} />}
        />
        <Tile
          label={say("tools.tile.rules")}
          value={<Count value={view.counts.rules} />}
        />
      </div>
      <p role="status" data-region="matching">
        {view.applied.length === 0
          ? say("tools.counts.entries", { count: view.counts.entries })
          : say("tools.applied", {
              shown: format.number(view.counts.entries),
              total: format.number(view.total),
            })}
      </p>
      <div data-region="tools" ref={list}>
        <ListTable
          caption={say("tools.list.caption")}
          columns={[
            { key: "tool", label: say("tools.col.tool") },
            { key: "version", label: say("tools.col.version") },
            { key: "adapter", label: say("tools.col.adapter") },
            { key: "entries", label: say("tools.col.entries"), numeric: true },
            { key: "rules", label: say("tools.col.rules"), numeric: true },
            { key: "standing", label: say("tools.col.standing") },
          ]}
          rows={rows}
        />
      </div>
      <div data-region="groups">
        {view.groups.length === 0 ? (
          <EmptyFrame title={say("tools.nothing-left")} />
        ) : (
          view.groups.map((group) => (
            <GroupView key={group.key} group={group} />
          ))
        )}
      </div>
      {view.open === null ? null : (
        <Panel
          id={panel}
          tool={view.open}
          onClose={(focus) => {
            toOpener(query.open ?? "", focus);
            onQuery(patched(query, { open: undefined }));
          }}
        />
      )}
    </>
  );
}

/** Draws one of the six states of the tools region: every failure offers Retry. */
export function ToolsBody({
  state,
  query,
  onQuery,
  onBack,
  onRetry,
}: ToolsBodyProps): ReactElement {
  return (
    <section data-view="tools" data-state={state.state}>
      <h1>{say("tools.heading")}</h1>
      {state.state === "loading" ? (
        <p role="status">{say("tools.loading")}</p>
      ) : state.state === "empty" ? (
        <EmptyFrame title={say("tools.empty")}>
          {say("tools.empty.hint")}
        </EmptyFrame>
      ) : state.state === "error" || state.state === "disconnected" ? (
        <ErrorFrame
          lastTried={state.state === "disconnected" ? state.at : undefined}
          message={say("tools.error")}
          onRetry={onRetry}
        />
      ) : (
        <>
          <Live>
            {state.state === "stale" ? (
              <Banner tone="warning">
                {say("tools.stale", { age: format.duration(state.ageMs) })}
              </Banner>
            ) : null}
          </Live>
          <p className="gr-tools-intro">{say("tools.intro")}</p>
          <Ready
            view={state.value}
            query={query}
            onQuery={onQuery}
            onBack={onBack}
          />
        </>
      )}
    </section>
  );
}

export type ToolsPageProps = Readonly<{
  search: ToolsSearch;
  params?: Readonly<Record<string, string>>;
  onSearch?: (next: ToolsSearch, how?: "push") => void;
  onBack?: (() => void) | undefined;
}>;

/** The one orchestrator: the address in, the loaded documents in, plain values out. */
export function ToolsPage({
  search,
  onSearch,
  onBack,
}: ToolsPageProps): ReactElement {
  const client = useQueryClient();
  // The shell and the route have asked for them; this only reads them.
  const rows = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
    ...freshness,
  });
  const loaded = rowsRegion(rows, rows.dataUpdatedAt);
  const state: DataState<ToolsView> =
    loaded.state === "ready" || loaded.state === "stale"
      ? { ...loaded, value: toolsView(loaded.value, search) }
      : loaded;
  return (
    <ToolsBody
      state={state}
      query={search}
      // The host's own function, so a row keeps what it drew while it stays.
      onQuery={onSearch ?? nowhere}
      onBack={onBack}
      onRetry={() => {
        void retryLoad(client, state.file);
      }}
    />
  );
}
