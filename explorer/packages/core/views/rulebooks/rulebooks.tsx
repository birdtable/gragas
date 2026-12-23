// The rulebooks view: the chain this rulebook belongs to as boxes with their
// pins, its imports by part, the rule maps in and out per mapped rulebook, its
// governance and its licences. It reads the page's rows and documents: gragas
// never knows which projects pin the chain, and the withdrawn list is a
// separate signed file, so neither is drawn here. `RulebooksRegion` is plain props: it imports no data layer
// (react.components.1). `RulebooksPage` is the one orchestrator that asks the
// cache. Every word is the message module's.
import { InRulebookLanguage } from "../language.tsx";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactElement } from "react";
import * as z from "zod";
import {
  dataRegion,
  freshness,
  keys,
  retryLoad,
  type DataState,
  type Loaded,
  rowsFile,
} from "../../data/index.ts";
import type { RowsDocumentValue } from "../../data/rows.gen.ts";
import { createFormatter } from "../../formatter/index.ts";
import {
  createSay,
  missingFrame,
  noRowsFrame,
  staleBanner,
  catalogueLanguage,
} from "../../messages/index.ts";
import { hasRelease } from "../../selectors/release.ts";
import {
  Banner,
  Live,
  Dash,
  EmptyFrame,
  ErrorFrame,
  ServerText,
} from "../../parts/index.ts";
import {
  ruleMapRows,
  rulebooksView,
  type ChainBox,
  type RuleMapRow,
  type RulebooksView,
} from "./model/selectors.ts";
import "../../parts/base.css";
import "./rulebooks.css";

type Documents = RowsDocumentValue["documents"];

const partsLine = (parts: readonly string[]): string =>
  parts.length === 0
    ? say("rulebooks.imports.parts.all")
    : say("rulebooks.imports.parts", { parts: parts.join(", ") });

export const rulebooksSearchSchema = z.strictObject({});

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

function Chain({
  chain,
}: Readonly<{ chain: readonly ChainBox[] }>): ReactElement {
  return (
    <section data-part="rulebooks-chain" aria-labelledby="rulebooks-chain">
      <h2 id="rulebooks-chain">{say("rulebooks.chain")}</h2>
      <ol className="gr-rulebooks-chain">
        {chain.map((box) => (
          <li
            key={`${box.role}:${box.name}`}
            data-part="rulebooks-box"
            data-role={box.role}
          >
            <p className="gr-rulebooks-role">
              {say(`rulebooks.chain.role.${box.role}`)}
            </p>
            <p className="gr-rulebooks-name">{box.name}</p>
            <p>{say("rulebooks.chain.pin", { version: box.version })}</p>
            {box.parts === null ? null : <p>{partsLine(box.parts)}</p>}
          </li>
        ))}
      </ol>
    </section>
  );
}

function Imports({ view }: Readonly<{ view: RulebooksView }>): ReactElement {
  return (
    <section data-part="rulebooks-imports" aria-labelledby="rulebooks-imports">
      <h2 id="rulebooks-imports">{say("rulebooks.imports")}</h2>
      {view.imports.length === 0 ? (
        <p>{say("rulebooks.imports.none")}</p>
      ) : (
        <ul className="gr-rulebooks-list">
          {view.imports.map((imp) => (
            <li key={imp.rulebook}>
              <strong>{imp.rulebook}</strong>{" "}
              {say("part.sentences", {
                first: say("rulebooks.chain.pin", { version: imp.version }),
                next: partsLine(imp.parts),
              })}
              <span data-part="rulebooks-hash">
                {say("rulebooks.imports.hash", { hash: imp.contentHash })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function RuleMap({ row }: Readonly<{ row: RuleMapRow }>): ReactElement {
  const n = (count: number): string => format.number(count, 0);
  return (
    <li data-part="rulebooks-map">
      <strong>{row.rulebook}</strong>
      <p>
        {say("rulebooks.maps.counts", {
          kept: n(row.kept),
          tighter: n(row.tighter),
          weaker: n(row.weaker),
          gone: n(row.gone),
          new: n(row.new),
        })}
      </p>
      <p>
        {say("rulebooks.maps.moved", {
          arrived: n(row.arrived),
          left: n(row.left),
        })}
      </p>
    </li>
  );
}

function Maps({ documents }: Readonly<{ documents: Documents }>): ReactElement {
  const rows = ruleMapRows(documents.rule_maps);
  return (
    <section data-part="rulebooks-maps" aria-labelledby="rulebooks-maps">
      <h2 id="rulebooks-maps">{say("rulebooks.maps")}</h2>
      {rows.length === 0 ? (
        <p>
          {say(
            hasRelease(documents) ? "rulebooks.maps.none" : "absent.no-release",
          )}
        </p>
      ) : (
        <ul className="gr-rulebooks-list">
          {rows.map((row) => (
            <RuleMap key={row.rulebook} row={row} />
          ))}
        </ul>
      )}
    </section>
  );
}

function Governance({ view }: Readonly<{ view: RulebooksView }>): ReactElement {
  const { governance } = view;
  return (
    <section
      data-part="rulebooks-governance"
      aria-labelledby="rulebooks-governance"
    >
      <h2 id="rulebooks-governance">{say("rulebooks.governance")}</h2>
      <dl className="gr-rulebooks-fields">
        <dt>{say("rulebooks.kind")}</dt>
        <dd>{view.kind}</dd>
        <dt>{say("rulebooks.governance.contribution")}</dt>
        <dd>
          <ServerText text={governance.contribution} />
        </dd>
        <dt>{say("rulebooks.governance.decision")}</dt>
        <dd>
          {say(
            governance.decisionRequired
              ? "rulebooks.governance.decision.yes"
              : "rulebooks.governance.decision.no",
          )}
        </dd>
        <dt>{say("rulebooks.governance.trial")}</dt>
        <dd>{format.number(governance.trialReleases, 0)}</dd>
        <dt>{say("rulebooks.governance.review")}</dt>
        <dd>{format.number(governance.reviewDays, 0)}</dd>
      </dl>
    </section>
  );
}

function Licences({ view }: Readonly<{ view: RulebooksView }>): ReactElement {
  return (
    <section
      data-part="rulebooks-licences"
      aria-labelledby="rulebooks-licences"
    >
      <h2 id="rulebooks-licences">{say("rulebooks.licences")}</h2>
      <dl className="gr-rulebooks-fields">
        {view.licences.map((row) => (
          <div key={row.kind} className="gr-rulebooks-pair">
            <dt>{say(`rulebooks.licence.${row.kind}`)}</dt>
            <dd>
              {row.licence.kind === "dash" ? (
                <Dash reason={say(row.licence.reason)} />
              ) : (
                row.licence.value
              )}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

type Props = Readonly<{
  region: DataState<RowsDocumentValue>;
  onRetry: () => void;
}>;

function Content({
  page,
}: Readonly<{ page: RowsDocumentValue }>): ReactElement {
  const view = rulebooksView(page.rows);
  if (view === null) {
    return <EmptyFrame title={say("rulebooks.no-rulebook")} />;
  }
  return (
    <>
      <Chain chain={view.chain} />
      <Imports view={view} />
      <Maps documents={page.documents} />
      <Governance view={view} />
      <Licences view={view} />
    </>
  );
}

export type RulebooksRegionProps = Props;

export function RulebooksRegion({
  region,
  onRetry,
}: RulebooksRegionProps): ReactElement {
  return (
    <section data-view="rulebooks" data-state={region.state}>
      <h1>{say("shell.view.rulebooks")}</h1>
      <p className="gr-rulebooks-question">{say("rulebooks.question")}</p>
      {region.state === "loading" ? (
        <p role="status">{say("shell.loading")}</p>
      ) : null}
      {region.state === "empty" ? (
        <EmptyFrame
          title={
            region.why === "no-rows"
              ? say("rulebooks.no-rulebook")
              : missingFrame(region.file)
          }
        >
          {region.why === "no-rows" ? (
            <>
              <p>{noRowsFrame(region.file)}</p>
              <p>{say("rulebooks.handbook")}</p>
            </>
          ) : null}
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
          <Content page={region.value} />
        </InRulebookLanguage>
      ) : null}
    </section>
  );
}

/** The page: reads the cached rows. */
export function RulebooksPage(): ReactElement {
  const client = useQueryClient();
  // The route has asked for the rows before it draws the page; this only reads.
  const rows = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
    ...freshness,
  });
  // The clock is state, not a render-time read, so a stale banner's age moves.
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const tick = setInterval(() => {
      setNow(Date.now());
    }, 30_000);
    return () => {
      clearInterval(tick);
    };
  }, []);
  const loaded = dataRegion(
    rowsFile,
    rows,
    now,
    (d) => d.rows.identity.length === 0,
  );
  return (
    <RulebooksRegion
      region={loaded}
      onRetry={() => {
        void retryLoad(client, rowsFile);
      }}
    />
  );
}
