// The rulebooks view: the chain a project reads, the rule
// maps between releases, and archived successors (S38, spec 6). Made-up rulebooks.
import { esc } from "./lib.mjs";
import {
  m,
  head,
  skeleton,
  message,
  act,
  COMMON_CAPS,
  TABLE_CSS,
} from "./kit.mjs";

/** @typedef {import("./lib.mjs").Width} Width */

const CHAIN = [
  {
    id: "acme-base",
    kind: "base",
    ver: "2.1.0",
    rules: 96,
    note: "The first base. It stands on none.",
  },
  {
    id: "acme-org",
    kind: "base",
    ver: "1.4.2",
    rules: 12,
    note: "On acme-base 2.1.0. Prefix org.",
  },
  {
    id: "acme-web",
    kind: "base",
    ver: "0.9.0",
    rules: 5,
    note: "On acme-org 1.4.2. Prefix web.",
  },
];
/** @typedef {"same" | "tighter" | "weaker" | "none"} MapMark */

/** @type {[left: string, arrived: string, mark: MapMark, reason: string][]} */
const MAPS = [
  ["org.7", "go.errors.4", "tighter", "acme-org sets a stricter severity"],
  ["web.2", "go.code.3", "same", "the same rule under a new id"],
  ["web.5", "none", "none", "dropped, with decision web-d4"],
];
/** @type {[id: string, text: string][]} */
const ARCH = [
  ["acme-legacy", "archived 2026-06-01, successor acme-base, 41 rules mapped"],
];
/** @param {string} k */
const kindTag = (k) => `<span class="kt">${k}</span>`;
/** @param {MapMark} t */
const mk = (t) =>
  `<span class="st obs"><i aria-hidden="true">${{ same: "=", tighter: ">", weaker: "<", none: "." }[t]}</i>${t}</span>`;

const chain = () =>
  `<ol class="chain" data-part="rulebooks-chain" aria-label="The chain, base first">${CHAIN.map((c, i) => `<li data-part="rulebooks-link"><div class="lk${i === CHAIN.length - 1 ? " cur" : ""}"><div class="id">${c.id}</div><div class="tx">${esc(c.note)}</div><div class="tags">${kindTag(c.kind)}<span class="kt">v${c.ver}</span><span class="kt">${c.rules} rules</span>${i === CHAIN.length - 1 ? '<span class="kt">this project reads it</span>' : ""}</div></div></li>`).join("")}</ol>`;
const maps = () => {
  const tbl = `<div class="scroll"><table class="pg" data-part="rulebooks-map"><tr><th>Left</th><th>Arrived at</th><th>Mark</th><th>Reason</th></tr>${MAPS.map(([a, b, c, d]) => `<tr data-part="rulebooks-map-row"><td class="mono">${a}</td><td class="mono">${b}</td><td>${mk(c)}</td><td style="white-space:normal">${d}</td></tr>`).join("")}</table></div>`;
  return `<section class="blk"><h2 class="sec">Rule map, acme-org 1.4.2 to acme-base 2.1.0</h2>${tbl}</section>`;
};
const arch = () =>
  `<section class="blk"><h2 class="sec">Archived</h2><div data-part="rulebooks-archived">${ARCH.map(([i, t]) => `<a class="brow"><div class="main2"><div class="id">${i}</div><div class="tx">${esc(t)}</div></div><div class="tags">${kindTag("archived")}</div></a>`).join("")}</div></section>`;

/** @param {Width} w */
function defaultBody(w) {
  const h = head(
    "rulebooks-head",
    ["Rulebooks"],
    "Rulebooks",
    `<b>3</b> in the chain, 1 archived`,
  );
  if (w === 1440)
    return `<main class="main">${h}<div class="body"><div class="col" style="flex:none;width:520px"><h2 class="sec">The chain</h2>${chain(w)}${arch(w)}</div><div class="col">${maps(w)}</div></div></main>`;
  return `<main class="main">${h}<h2 class="sec">The chain</h2>${chain(w)}${maps(w)}${arch(w)}</main>`;
}
const empty = () =>
  message(
    "rulebooks-empty",
    ["Rulebooks"],
    "This rulebook stands on no base",
    [
      "The chain is this rulebook alone, and nothing is forked or archived.",
      "A rulebook gets a chain when it names a base.",
    ],
    act("open-rules", "Open the rules"),
  );
const error = () =>
  message(
    "rulebooks-error",
    ["Rulebooks"],
    "The base acme-base 2.1.0 is not in this bundle",
    [
      "This rulebook names acme-base at 2.1.0 as its base, and the bundle does not hold that release, so the chain stops here.",
      'Build the bundle again with the base available: <span class="mono">gragas explorer</span>.',
    ],
    act("open-rules", "Open the rules"),
    "alert",
  );
/** @type {import("./lib.mjs").Body} */
const body = (w, s) =>
  s === "loading"
    ? skeleton(w, "rulebooks-head", "the rulebooks", 4)
    : s === "empty"
      ? empty()
      : s === "error"
        ? error()
        : defaultBody(w);

/** @type {import("./lib.mjs").View} */
export const view = {
  key: "rulebooks",
  title: "Rulebooks",
  nav: null,
  route: "/rulebooks",
  body,
  css: `${TABLE_CSS}
.chain{list-style:none;display:flex;flex-direction:column;gap:0;border-left:2px solid var(--line-strong);margin-left:8px;padding-left:16px}
.chain li{position:relative;padding:8px 0}.chain li::before{content:"";position:absolute;left:-23px;top:22px;width:10px;height:10px;border-radius:50%;background:var(--canvas);border:2px solid var(--line-strong)}
.chain .lk{border:1px solid var(--line);border-radius:8px;padding:12px;display:flex;flex-direction:column;gap:6px;min-height:var(--row)}.chain .lk.cur{border-color:var(--accent);background:var(--accent-soft)}
.chain .id{font-family:"IBM Plex Mono",monospace;font-weight:600;font-size:calc(14px*var(--tg,1))}.chain .tx{font-size:calc(13px*var(--tg,1));color:var(--prose)}.chain .tags{display:flex;gap:6px;flex-wrap:wrap}
.blk{display:flex;flex-direction:column;gap:8px}`,
  caps: {
    default:
      "A project reads a chain of three rulebooks, with a rule map and one archived rulebook.",
    ...COMMON_CAPS,
    empty: "A rulebook on no base. It says so and offers the rules.",
    error:
      "A rulebook whose base release is not in the bundle. It names the base and how to build again.",
  },
  note: {
    purpose:
      "A rulebook owner or a project owner opens this view to see where their rules come from. It answers: what do I inherit, from whom, and what changed between releases?",
    conveys: [
      "The chain, base first, with the rulebook this project reads marked.",
      "How rules moved between two releases: the rule map, row by row, with its mark and reason.",
      "Archived rulebooks and their successors.",
    ],
    layout: {
      390: "One column, the chain first as a vertical line of cards, then the rule map as a table that scrolls in its own box, then archived.",
      900: "One column at full width, in the same order.",
      1440: "The chain and archived on the left, the rule map on the right, so the map is read beside the chain it explains.",
    },
    standing:
      "This view shows no rule standing. A rule map row carries its mark as a word and a symbol (same =, tighter >, weaker <, none .), never colour alone.",
  },
  differs: [
    "The canvas had no board for this view: it is new. It is drawn from S38 and the vocabulary of the spec (chain, base, rule map, archived).",
  ],
  parts: [
    {
      name: "rulebooks-head",
      purpose: "the title and how many rulebooks are in play",
      measured: { count: m(1, 1, 1) },
    },
    {
      name: "rulebooks-chain",
      purpose: "the chain from the base to the rulebook the project reads",
      measured: { width: m(358, 852, 520), links: m(3, 3, 3) },
    },
    {
      name: "rulebooks-link",
      purpose: "one rulebook in the chain, with kind, version and rule count",
      measured: { "min-height": m(64, 56, 52) },
    },
    {
      name: "rulebooks-map",
      purpose: "the rule map between two releases, row by row",
      measured: {
        columns: m(4, 4, 4),
        rows: m(3, 3, 3),
        width: m(358, 852, 520),
      },
    },
    {
      name: "rulebooks-map-row",
      purpose:
        "one rule: the id left, the id arrived at, the mark and the reason",
      measured: { count: m(3, 3, 3) },
    },
    {
      name: "rulebooks-archived",
      purpose: "archived rulebooks with their successor",
      measured: { count: m(1, 1, 1) },
    },
    {
      name: "rulebooks-crumb",
      purpose: "names the view the reader is in",
      measured: { count: m(1, 1, 1) },
    },
    {
      name: "rulebooks-empty",
      purpose: "a rulebook on no base",
      measured: { "max-width": m("56ch", "56ch", "56ch") },
    },
    {
      name: "rulebooks-error",
      purpose: "a rulebook whose base release is not in the bundle",
      measured: { "max-width": m("56ch", "56ch", "56ch") },
    },
    {
      name: "open-rules",
      purpose: "leaves a state of its view for the rules view",
      measured: { height: m(44, 44, 32) },
    },
  ],
};
