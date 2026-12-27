// Every control that sets the address, on every route, used by keyboard in the
// whole page, the shell and the iframe entry's embed mode, at a width with the
// filters inline and one with the sheet: the address says what was asked, the
// view shows it, focus is where the reader was or at a named place, and the
// second use does it too. After each step every control the page draws must be
// in its view's table, unless it is a link to another path (journey.test: the
// heading takes focus there), and every line of the table must have been drawn.
import { afterEach, describe, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { cells, sizes } from "../../core/test/matrix.ts";
import { say } from "../src/say.ts";
import {
  addresses,
  close,
  draw,
  views,
  where,
  type View,
} from "./open-view.tsx";

type Find = () => HTMLElement | null;

const labelled = (label: string): string => `[aria-label="${label}"]`;

/** The controls each view draws that stay on its path, by a selector. */
const chips = {
  chip: ".gr-chip-remove",
  clear: "[data-part='filter-bar'] > button",
};
const sheet = {
  sheet: "[data-part='filter-sheet'] > [data-region='trigger']",
  done: "[data-region='sheet'] > button",
};
const table: Readonly<Record<View, Readonly<Record<string, string>>>> = {
  rules: {
    search: "#gr-rules-q",
    facet: "[data-part='facet'] [role='combobox']",
    ...chips,
  },
  rule: {},
  relations: {
    expand: "[data-part='relations-entity'] button",
    // A link back to the centre: from an expanded view it sets the search.
    centre: `a[href='${addresses.relations}']`,
  },
  rulebooks: {},
  tools: {
    group: `${labelled(say("tools.group.label"))} button`,
    tool: `${labelled(say("tools.filter.tool"))} button`,
    kind: `${labelled(say("tools.filter.kind"))} button`,
    open: "[data-region='tools'] table button",
    shut: "[data-part='side-panel'] header button",
    fold: "summary",
    ...chips,
  },
  coverage: {
    switch: "[data-part='coverage-switch'] a",
    upstream: "[data-part='coverage-upstream'] button",
  },
  standing: {
    group: `${labelled(say("standing.group.label"))} button`,
    part: `${labelled(say("standing.filter.part"))} button`,
    kind: `${labelled(say("standing.filter.kind"))} button`,
    ...chips,
  },
  health: {},
  changelog: {
    option: "[data-part='changelog-filter'] a",
    clear: ".gr-changelog-filters > p > a",
  },
  terms: { copy: "[data-part='copyable-value'] button" },
  attention: {
    option: "[data-part='attention-filter'] li a",
    clear: "[data-part='attention-filter'] p > a",
  },
};
/** The shell's own controls, on every page but an embed. A link of the
 * navigation to the page it is on drops its search; the skip button moves focus
 * to main and leaves the address alone (journey.test). */
const shell = { nav: "header nav a", skip: ".gr-skip" };
/** What takes focus or acts as a control, wherever it stands. */
const CONTROLS = [
  "a[href]",
  "button",
  "input",
  "select",
  "textarea",
  "summary",
  "[contenteditable]:not([contenteditable='false'])",
  // tabindex -1 takes focus only from a script. A dialog's focus guards are
  // hidden sentinels that pass focus on and never keep it; on Apple's WebKit
  // they also say role button, for VoiceOver.
  "[tabindex]:not([tabindex='-1']):not([data-base-ui-focus-guard])",
  ...["button", "link", "tab", "switch", "option", "combobox", "menuitem"].map(
    (role) => `[role='${role}']:not([data-base-ui-focus-guard])`,
  ),
].join(", ");
const sheeted: ReadonlySet<View> = new Set(["rules", "tools", "standing"]);

const name = (el: Element | null): string =>
  el === null
    ? "nothing"
    : `${el.localName} "${(el.getAttribute("aria-label") ?? el.textContent).trim().slice(0, 40)}"`;

/** The address without the embed flag, which the iframe entry keeps there. */
function address(): string {
  const [path = "", query = ""] = where().split("?");
  const params = new URLSearchParams(query);
  params.delete("embed");
  const rest = decodeURIComponent(params.toString());
  return rest === "" ? path : `${path}?${rest}`;
}

const all = (selector: string): HTMLElement[] =>
  [...document.querySelectorAll<HTMLElement>(selector)].filter((el) =>
    el.checkVisibility({ visibilityProperty: true }),
  );
const one =
  (selector: string, text?: string): Find =>
  () =>
    all(selector).find((el) => text === undefined || el.textContent === text) ??
    null;
const nth =
  (selector: string, index: number): Find =>
  () =>
    all(selector)[index] ?? null;

let at: View = "rules";
let embedded = false;
const seen = new Set<string>();

/** The controls drawn that no line of the view's table names, or two do. */
function unlisted(): string[] {
  const path = address().split("?")[0];
  const out: string[] = [];
  for (const el of all(CONTROLS)) {
    if (el.tabIndex < 0 || el.closest("[inert]") !== null) continue;
    const lines = Object.entries({
      ...table[at],
      ...(sheeted.has(at) ? sheet : {}),
      ...(embedded ? {} : shell),
    }).filter(([, selector]) => el.matches(selector));
    const href = el.getAttribute("href");
    const leaves =
      href !== null &&
      (el.getAttribute("target") === "_blank" || href.split("?")[0] !== path);
    for (const [line] of lines) seen.add(line);
    if (lines.length === 1 || (lines.length === 0 && leaves)) continue;
    out.push(`${name(el)}: ${String(lines.length)} lines`);
  }
  return out;
}

function census(): void {
  expect(unlisted()).toEqual([]);
}

/** The navigation's link to this page, when it has one, drops the search and
 * keeps the focus. */
async function home(path: string): Promise<void> {
  if (embedded) return;
  const link = one(`header nav a[href$="${path}"]`);
  await press(link, { to: path });
}

/** Focus is on what `find` finds, polled: else the message names where it is. */
async function focused(find: Find): Promise<void> {
  await expect
    .poll(() => {
      const want = find();
      return want !== null && document.activeElement === want
        ? "there"
        : `on ${name(document.activeElement)}, not ${name(want)}`;
    })
    .toBe("there");
}

type Outcome = Readonly<{
  /** The address after. */
  to: string | RegExp;
  /** What the view must show then. */
  shows?: () => boolean;
  /** Where focus must be: the control used, unless named. */
  focus?: Find;
}>;

async function arrive({ to, shows }: Outcome): Promise<void> {
  if (typeof to === "string") await expect.poll(address).toBe(to);
  else await expect.poll(address).toMatch(to);
  if (shows !== undefined) await expect.poll(shows).toBe(true);
}

/** Focus the control and give it the keys, Enter unless said. */
async function press(
  on: Find,
  outcome: Outcome,
  keys = "{Enter}",
): Promise<void> {
  await expect.poll(() => name(on())).not.toBe("nothing");
  on()?.focus();
  await userEvent.keyboard(keys);
  await arrive(outcome);
  await focused(outcome.focus ?? on);
  census();
}

const pressed =
  (find: Find, value: boolean): (() => boolean) =>
  () =>
    find()?.getAttribute("aria-pressed") === String(value);
const current =
  (find: Find): (() => boolean) =>
  () =>
    find()?.querySelector("[aria-current='true']") !== null;
const chipsLeft =
  (count: number): (() => boolean) =>
  () =>
    all(chips.chip).length === count;

const bar: Find = one("[data-part='filter-bar']");
const trigger = one(sheet.sheet);
const inSheet = (): boolean =>
  document
    .querySelector("[data-region='sheet']")
    ?.contains(document.activeElement) === true;

/** Below the compact width the filters are in the sheet: open it by keyboard. */
async function openSheet(path: string, narrow: boolean): Promise<void> {
  if (!narrow) return;
  trigger()?.focus();
  await userEvent.keyboard("{Enter}");
  await expect.poll(address).toContain(`${path}?`);
  await expect.poll(address).toContain("sheet=filters");
  await expect.poll(inSheet).toBe(true);
  census();
}

async function shutSheet(
  narrow: boolean,
  by: "Escape" | "Close" = "Escape",
): Promise<void> {
  if (!narrow) return;
  if (by === "Close") one(sheet.done)()?.focus();
  await userEvent.keyboard(by === "Close" ? "{Enter}" : "{Escape}");
  await expect.poll(address).not.toContain("sheet=");
  await focused(trigger);
  census();
}

/** A filter toggle set, unset and set again, then removed by its chip, set
 * again and cleared: the toggles of standing and tools behave as one. */
async function filters(
  path: string,
  first: string,
  second: string,
  narrow: boolean,
): Promise<void> {
  const a = nth(first, 0);
  const b = nth(second, 0);
  const set = async (find: Find): Promise<void> => {
    await openSheet(path, narrow);
    await press(find, { to: /=/, shows: pressed(find, true) });
    await shutSheet(narrow);
  };
  await openSheet(path, narrow);
  await press(a, { to: /=/, shows: pressed(a, true) });
  await press(a, { to: /^[^=]*(=filters)?$/, shows: pressed(a, false) });
  await press(a, { to: /=/, shows: pressed(a, true) });
  await shutSheet(narrow);
  await openSheet(path, narrow);
  await press(b, { to: /=/, shows: pressed(b, true) });
  await shutSheet(narrow, "Close");
  // Removing a chip: focus goes to the chip that takes its place, and from the
  // last one to the filter bar, which is named.
  await press(nth(chips.chip, 0), {
    to: /=/,
    shows: chipsLeft(1),
    focus: nth(chips.chip, 0),
  });
  await press(nth(chips.chip, 0), {
    to: path,
    shows: chipsLeft(0),
    focus: bar,
  });
  await set(a);
  await set(b);
  await press(one(chips.clear), { to: path, shows: chipsLeft(0), focus: bar });
  await set(a);
  await press(one(chips.clear), { to: path, shows: chipsLeft(0), focus: bar });
  if (embedded) return;
  await set(a);
  await home(path);
}

/** A nav of links that filter: two options chosen, then cleared, twice. */
async function options(
  path: string,
  option: (index: number) => Find,
  clear: string,
  first: Find,
): Promise<void> {
  for (const index of [1, 2, 1]) {
    await press(option(index), { to: /=/, shows: current(option(index)) });
  }
  await press(one(clear), { to: path, shows: current(first), focus: first });
  await press(option(2), { to: /=/, shows: current(option(2)) });
  await press(one(clear), { to: path, shows: current(first), focus: first });
  await press(option(2), { to: /=/, shows: current(option(2)) });
  await home(path);
}

const journeys: Readonly<Record<View, (narrow: boolean) => Promise<void>>> = {
  rules: async (narrow) => {
    const box = one(table.rules["search"] ?? "");
    const facet = one("[data-facet='part'] [role='combobox']");
    const choose = async (keys: string, to: RegExp | string): Promise<void> => {
      facet()?.focus();
      await userEvent.keyboard("{Enter}");
      // The list draws before the chosen option takes the focus. A key sent
      // between goes to the trigger or to the list itself, where ArrowUp takes
      // the last option: wait for the focus on the chosen one.
      await focused(one("[role='option'][aria-selected='true']"));
      await userEvent.keyboard(keys);
      await arrive({ to });
      await focused(facet);
      census();
    };
    const type = async (): Promise<void> => {
      await press(box, { to: "#/rules?q=go" }, "go");
    };
    await type();
    await press(box, { to: "#/rules" }, "{Backspace}{Backspace}");
    await type();
    await openSheet("#/rules", narrow);
    await choose("{ArrowDown}{Enter}", /part=/);
    await choose("{ArrowUp}{Enter}", /^[^&]*q=go(&sheet=filters)?$/);
    await choose("{ArrowDown}{Enter}", /part=/);
    await shutSheet(narrow);
    await press(nth(chips.chip, 0), {
      to: /^[^&]*=[^&]*$/,
      shows: chipsLeft(1),
      focus: nth(chips.chip, 0),
    });
    await press(nth(chips.chip, 0), {
      to: "#/rules",
      shows: chipsLeft(0),
      focus: bar,
    });
    await type();
    await press(one(chips.clear), {
      to: "#/rules",
      shows: chipsLeft(0),
      focus: bar,
    });
    await type();
    await press(one(chips.clear), {
      to: "#/rules",
      shows: chipsLeft(0),
      focus: bar,
    });
  },
  tools: async (narrow) => {
    const group = (index: number): Find =>
      nth(table.tools["group"] ?? "", index);
    for (const index of [1, 0, 1, 0]) {
      await press(group(index), {
        to: index === 1 ? "#/tools?group=kind" : "#/tools",
        shows: pressed(group(index), true),
      });
    }
    await filters(
      "#/tools",
      table.tools["tool"] ?? "",
      table.tools["kind"] ?? "",
      narrow,
    );
    const panel = one("[data-part='side-panel']");
    for (const index of [0, 1]) {
      const opener = nth(table.tools["open"] ?? "", index);
      await press(opener, { to: /open=/, shows: () => panel() !== null });
      await press(one(table.tools["shut"] ?? ""), {
        to: "#/tools",
        shows: () => panel() === null,
        focus: opener,
      });
    }
    await press(one("summary"), { to: "#/tools" });
  },
  standing: async (narrow) => {
    const group = (index: number): Find =>
      nth(table.standing["group"] ?? "", index);
    for (const index of [1, 0, 1, 0]) {
      await press(group(index), {
        to: index === 1 ? "#/standing?by=kind" : "#/standing",
        shows: pressed(group(index), true),
      });
    }
    await filters(
      "#/standing",
      table.standing["part"] ?? "",
      table.standing["kind"] ?? "",
      narrow,
    );
  },
  relations: async () => {
    const expand = nth(table.relations["expand"] ?? "", 0);
    const open = (value: boolean) => (): boolean =>
      expand()?.getAttribute("aria-expanded") === String(value);
    for (const value of [true, false, true, false]) {
      await press(expand, {
        to: value ? /expanded=/ : addresses.relations,
        shows: open(value),
      });
    }
    const centre = nth(table.relations["centre"] ?? "", 0);
    for (let round = 0; round < 2; round++) {
      await press(expand, { to: /expanded=/, shows: open(true) });
      await press(centre, { to: addresses.relations, shows: open(false) });
    }
  },
  coverage: async () => {
    const option = (index: number): Find =>
      nth(table.coverage["switch"] ?? "", index);
    for (const index of [1, 2, 0, 1, 0]) {
      await press(option(index), {
        to: index === 0 ? "#/coverage" : /standing=/,
        shows: current(option(index)),
      });
    }
    await press(one(table.coverage["upstream"] ?? ""), { to: "#/coverage" });
  },
  changelog: async () => {
    const option = (index: number): Find =>
      nth(table.changelog["option"] ?? "", index);
    await options(
      "#/changelog",
      option,
      table.changelog["clear"] ?? "",
      option(0),
    );
  },
  attention: async () => {
    const option = (index: number): Find =>
      nth(table.attention["option"] ?? "", index);
    await options(
      "#/attention",
      option,
      table.attention["clear"] ?? "",
      option(0),
    );
  },
  terms: async () => {
    await home("#/terms");
    await press(one(table.terms["copy"] ?? ""), { to: "#/terms" });
  },
  rule: () => Promise.resolve(),
  rulebooks: () => Promise.resolve(),
  health: () => Promise.resolve(),
};

afterEach(async () => {
  close();
  delete document.documentElement.dataset["theme"];
  await page.viewport(414, 896);
});

test("a control of the shell, or of another kind, that no line names is told", async () => {
  at = "health";
  embedded = false;
  draw(addresses.health, { paged: true });
  await expect
    .poll(() => document.querySelector("header nav a"))
    .not.toBeNull();
  await expect.poll(unlisted).toEqual([]);
  const plant = document.createElement("div");
  const theme = document.createElement("button");
  theme.textContent = "theme";
  const language = document.createElement("div");
  language.setAttribute("role", "switch");
  language.tabIndex = 0;
  language.textContent = "language";
  plant.append(theme, language);
  document.querySelector("header")?.append(plant);
  expect(unlisted()).toEqual([
    'button "theme": 0 lines',
    'div "language": 0 lines',
  ]);
  plant.remove();
});

describe.each(cells("focus-sweep"))("in $theme at $width px", (cell) => {
  const { theme, width } = cell;
  const narrow = width < sizes.wide;
  describe.each([{ embed: false }, { embed: true }])(
    "embed $embed",
    ({ embed }) => {
      test.each(views)("%s keeps focus", async (view) => {
        at = view;
        embedded = embed;
        document.documentElement.dataset["theme"] = theme;
        seen.clear();
        await page.viewport(width, 900);
        draw(addresses[view], { embed, paged: true });
        const drawn =
          view === "rules"
            ? '[data-part="rules-view"]'
            : `[data-view="${view}"]`;
        await expect
          .poll(
            () => document.querySelector<HTMLElement>(drawn)?.dataset["state"],
            { timeout: 10_000 },
          )
          .toBe("ready");
        census();
        await journeys[view](narrow);
        const lines = Object.keys({
          ...table[view],
          ...(narrow && sheeted.has(view) ? sheet : {}),
          ...(embed ? {} : shell),
        });
        expect([...seen].sort()).toEqual(lines.sort());
      });
    },
  );
});
