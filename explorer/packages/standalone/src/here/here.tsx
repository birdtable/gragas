// The here view: one project's last report, read from the
// page's report.json or from a file the reader opens on this machine, never
// stored and never sent. Standalone only: the route file is its one importer,
// and no element, plugin or iframe build carries it (layers.yaml, gate/subsets.json).
// `HereRegion` is plain props; `HerePage` is the one place that asks the cache.
import type { BundleDocument, ReportDocument } from "@gragas/contract";
import {
  createSay,
  keys,
  markSymbols,
  otherReleaseBanner,
  otherReleaseMark,
  reportRegion,
  retryLoad,
  staleBanner,
  type DataState,
  type Loaded,
} from "@gragas/core";
import {
  Banner,
  Dash,
  EmptyFrame,
  ErrorFrame,
  StatusMark,
} from "@gragas/core/parts";
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ChangeEvent, type ReactElement } from "react";
import type * as z from "zod";
import {
  hereView,
  openedFrom,
  type HereRule,
  type HereView,
  type Opened,
} from "./selectors.ts";
import "./here.css";

type Report = z.output<typeof ReportDocument>;
type Bundle = z.output<typeof BundleDocument>;
type Against = Parameters<typeof hereView>[1];

const say = createSay("en");

const known = (mark: string): mark is keyof typeof markSymbols =>
  Object.hasOwn(markSymbols, mark);

function OpenFile({
  label,
  onOpen,
}: Readonly<{
  label: string;
  onOpen: (opened: Opened) => void;
}>): ReactElement {
  const read = (e: ChangeEvent<HTMLInputElement>): void => {
    const file = e.target.files?.[0];
    if (file === undefined) return;
    void file.text().then((text) => {
      onOpen(openedFrom(text));
    });
  };
  return (
    <label className="gr-button" data-part="here-open">
      {label}
      <input
        className="gr-hidden"
        type="file"
        accept=".json,application/json"
        onChange={read}
      />
    </label>
  );
}

function RuleRow({ rule }: Readonly<{ rule: HereRule }>): ReactElement {
  const { layer, decision } = rule.provenance;
  return (
    <li data-part="here-rule" data-observation={rule.observation}>
      <span className="gr-here-id">{rule.rule}</span>{" "}
      <StatusMark standing={rule.standing} />
      {rule.marks.filter(known).map((m) => (
        <span key={m} data-mark={m}>
          {" "}
          <span aria-hidden="true">{markSymbols[m]}</span> {say(`mark.${m}`)}
        </span>
      ))}{" "}
      <span>{say(`here.rule.${rule.observation.replace(" ", "-")}`)}</span>
      {layer !== null && decision !== null ? (
        <span className="gr-here-from">
          {" "}
          {say("here.rule.from", { layer, decision })}
        </span>
      ) : null}
      {rule.otherRelease ? (
        <span data-part="here-other-release"> {otherReleaseMark}</span>
      ) : null}
    </li>
  );
}

function Content({
  report,
  view,
  onOpen,
}: Readonly<{
  report: Report;
  view: HereView;
  onOpen: (o: Opened) => void;
}>): ReactElement {
  return (
    <>
      {view.otherRelease === null ? null : (
        <Banner tone="warning">
          {otherReleaseBanner(
            view.otherRelease.report,
            view.otherRelease.bundle,
          )}
        </Banner>
      )}
      <section data-part="here-counts" aria-labelledby="here-counts">
        <h2 id="here-counts">{say("here.counts")}</h2>
        <ul>
          {view.counts.map((c) => (
            <li key={c.observation} data-observation={c.observation}>
              <StatusMark observation={c.observation} />{" "}
              {c.kind === "count" ? (
                c.count
              ) : (
                <Dash reason={say("here.count.absent")} />
              )}
            </li>
          ))}
        </ul>
      </section>
      <section data-part="here-entries" aria-labelledby="here-entries">
        <h2 id="here-entries">{say("here.entries")}</h2>
        {view.entries.length === 0 ? (
          <p>{say("here.entries.none")}</p>
        ) : (
          <ul>
            {view.entries.map((e) => (
              <li
                key={`${e.kind} ${e.entry}`}
                data-part="here-entry"
                data-kind={e.kind}
              >
                <span className="gr-here-id">{e.entry}</span>{" "}
                {e.kind === "edited copy" ? (
                  say("here.observation.edited-copy")
                ) : (
                  <StatusMark observation={e.kind} />
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      {view.sections.map((s) => (
        <section
          key={s.manifest}
          data-part="here-rules"
          aria-label={say("here.rules", { section: s.label })}
        >
          <h2>{say("here.rules", { section: s.label })}</h2>
          <ul>
            {s.rules.map((r) => (
              <RuleRow key={r.rule} rule={r} />
            ))}
          </ul>
        </section>
      ))}
      {view.waivers.length === 0 ? null : (
        <section data-part="here-waivers" aria-labelledby="here-waivers">
          <h2 id="here-waivers">{say("here.waivers")}</h2>
          <ul>
            {view.waivers.map((w) => (
              <li key={w.slug} data-part="here-waiver">
                {say("here.waiver", {
                  slug: w.slug,
                  rule: w.rule,
                  age: say("here.waiver.age", { count: w.age_days }),
                  expires: w.expires,
                })}
              </li>
            ))}
          </ul>
        </section>
      )}
      <aside data-part="here-source" aria-labelledby="here-source">
        <h2 id="here-source">{say("here.source")}</h2>
        <p>{say("here.source.written", { when: report.run_time })}</p>
        <p>
          {say("here.source.rulebook", {
            rulebook: report.pin.rulebook,
            version: report.pin.version,
          })}
        </p>
        <p className="gr-here-id">
          {say("here.source.lock", { lock: report.lock_digest })}
        </p>
        <p>{say("here.source.local")}</p>
        <OpenFile label={say("here.open")} onOpen={onOpen} />
      </aside>
    </>
  );
}

export type HereRegionProps = Readonly<{
  region: DataState<Report>;
  against: Against;
  onRetry: () => void;
}>;

export function HereRegion({
  region,
  against,
  onRetry,
}: HereRegionProps): ReactElement {
  const [opened, setOpened] = useState<Opened | null>(null);
  const shown: DataState<Report> =
    opened?.kind === "report"
      ? { state: "ready", file: "report.json", value: opened.value }
      : region;
  return (
    <section data-view="here" data-state={shown.state}>
      <h1>{say("here.heading")}</h1>
      <p>{say("here.question")}</p>
      {opened?.kind === "not-a-report" ? (
        <p role="alert" data-part="here-error">
          {say("here.error")}
        </p>
      ) : null}
      {shown.state === "loading" ? (
        <p role="status">{say("shell.loading")}</p>
      ) : null}
      {shown.state === "empty" ? (
        <EmptyFrame title={say("here.empty")}>
          <p data-part="here-empty">{say("here.empty.hint")}</p>
          <OpenFile label={say("here.empty.open")} onOpen={setOpened} />
        </EmptyFrame>
      ) : null}
      {shown.state === "error" || shown.state === "disconnected" ? (
        <ErrorFrame
          message={say("shell.data.failed", { file: shown.file })}
          onRetry={onRetry}
        />
      ) : null}
      {shown.state === "stale" ? (
        <Banner tone="warning">{staleBanner(shown.ageMs)}</Banner>
      ) : null}
      {shown.state === "ready" || shown.state === "stale" ? (
        <Content
          report={shown.value}
          view={hereView(shown.value, against)}
          onOpen={setOpened}
        />
      ) : null}
    </section>
  );
}

/** The page: the report the shell loaded, held against the bundle's release when there is one. */
export function HerePage(): ReactElement {
  const client = useQueryClient();
  const report = useQuery<Loaded<Report>>({
    queryKey: keys.report(),
    queryFn: skipToken,
    staleTime: Infinity,
  });
  const bundle = useQuery<Loaded<Bundle>>({
    queryKey: keys.bundle(),
    queryFn: skipToken,
    staleTime: Infinity,
  });
  const b = bundle.data?.value;
  return (
    <HereRegion
      region={reportRegion(report, report.dataUpdatedAt)}
      against={
        b === undefined
          ? null
          : {
              release: b.release.version,
              rules: new Set(b.rules.map((r) => r.id)),
            }
      }
      onRetry={() => void retryLoad(client, "report.json")}
    />
  );
}
