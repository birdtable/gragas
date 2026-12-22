// Every story of the catalogue, under a pseudo-locale and under canary tokens
// (web.testing.14): what it draws must change in both, so a word written into a
// part, or a colour or face that does not come from a token, shows. A story
// with no word of its own or no brand surface is named in
// conformance/canary-exempt.json, with a reason, a ticket and an end; a name
// there that the story no longer needs fails too.
import { createElement, type ComponentType, type ReactElement } from "react";
import { afterEach, describe, expect, onTestFinished, test, vi } from "vitest";
import * as z from "zod";
import exemptions from "../../../conformance/canary-exempt.json?raw";
import { render, type Rendered } from "../test/render.tsx";
import { catalogue } from "./catalogue.ts";

const locale = vi.hoisted(() => ({ pseudo: false }));

vi.mock("./say.ts", async () => {
  const { createSay, defaultMessages } = await import("../messages/index.ts");
  const marked = (text: string): string => `[!! ${text} !!]`;
  const pseudo = createSay(
    "en",
    Object.fromEntries(
      Object.entries(defaultMessages).map(([key, entry]) => [
        key,
        typeof entry === "string"
          ? marked(entry)
          : { one: marked(entry.one), other: marked(entry.other) },
      ]),
    ),
  );
  const plain = createSay("en");
  return {
    say: (...args: Parameters<typeof plain>) =>
      (locale.pseudo ? pseudo : plain)(...args),
  };
});

const ExemptSchema = z.strictObject({
  exempt: z.array(
    z.strictObject({
      stories: z.array(z.string().regex(/^[a-z-]+\/[A-Za-z]+$/)).min(1),
      surface: z.enum(["words", "brand"]),
      reason: z.string().min(20),
      ticket: z.string().regex(/^(#\d+|on the private tracker)$/),
      end: z.iso.date(),
    }),
  ),
});
type Exempt = z.infer<typeof ExemptSchema>["exempt"];
type Surface = Exempt[number]["surface"];

const listed = ExemptSchema.parse(JSON.parse(exemptions)).exempt;

/** What the exemptions and what a story did under one surface disagree on. */
function faults(
  story: string,
  surface: Surface,
  changed: boolean,
  exempt: Exempt,
  now: Date,
): string[] {
  const rows = exempt.filter(
    (e) => e.surface === surface && e.stories.includes(story),
  );
  const live = rows.some((e) => new Date(e.end) >= now);
  if (!changed && !live) {
    return [`${story} does not change in its ${surface}`];
  }
  if (changed && rows.length > 0) {
    return [`${story} changes in its ${surface}: remove its exemption`];
  }
  return [];
}

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
  locale.pseudo = false;
  document.documentElement.removeAttribute("style");
});

/** Every word on the page: its text and the names a reader is given. */
const words = (): string =>
  [
    document.body.textContent,
    ...[...document.body.querySelectorAll("*")].flatMap((el) =>
      ["aria-label", "placeholder", "title", "alt"].map(
        (name) => el.getAttribute(name) ?? "",
      ),
    ),
  ].join("\n");

/** The custom properties the tokens define for colour and type. */
function tokens(): string[] {
  const names = new Set<string>();
  const walk = (rules: CSSRuleList): void => {
    for (const rule of rules) {
      if (rule instanceof CSSStyleRule) {
        for (const name of rule.style) {
          if (/^--gr-(color|font)-/.test(name)) names.add(name);
        }
      }
      if (rule instanceof CSSGroupingRule) walk(rule.cssRules);
    }
  };
  for (const sheet of document.styleSheets) walk(sheet.cssRules);
  return [...names];
}

function brand(): void {
  for (const name of tokens()) {
    document.documentElement.style.setProperty(
      name,
      name.startsWith("--gr-font-") ? "canary" : "fuchsia",
    );
  }
}

/** How every element looks, where a brand shows. */
const look = (): string =>
  [...document.body.querySelectorAll("*")]
    .map((el) => {
      const s = getComputedStyle(el);
      return [
        s.color,
        s.backgroundColor,
        s.borderTopColor,
        s.fill,
        s.fontFamily,
      ].join(";");
    })
    .join("\n");

async function changes(
  component: ComponentType<object>,
  args: object,
): Promise<Readonly<Record<Surface, boolean>>> {
  const drawn = async (): Promise<Rendered> => {
    shown?.unmount();
    shown = render(createElement(component, args));
    await shown.settled();
    return shown;
  };
  await drawn();
  const plain = words();
  const still = document.createElement("style");
  still.textContent = "* { transition: none !important; }";
  document.head.append(still);
  const before = look();
  brand();
  const branded = look() !== before;
  document.documentElement.removeAttribute("style");
  still.remove();
  locale.pseudo = true;
  await drawn();
  const said = words() !== plain;
  locale.pseudo = false;
  return { words: said, brand: branded };
}

const surfaces = ["words", "brand"] as const;

const found = (
  story: string,
  did: Readonly<Record<Surface, boolean>>,
  exempt: Exempt,
  now = new Date(),
): string[] => surfaces.flatMap((s) => faults(story, s, did[s], exempt, now));

const MetaSchema = z.object({
  component: z.custom<ComponentType<object>>(
    (v) => typeof v === "function",
    "the story file names no component",
  ),
});
const StorySchema = z.object({ args: z.record(z.string(), z.unknown()) });

const stories = Object.entries(catalogue).flatMap(([part, module]) => {
  const meta = MetaSchema.parse(module["default"]);
  return Object.entries(module)
    .filter(([name]) => name !== "default")
    .map(([name, story]) => ({
      name: `${part}/${name}`,
      component: meta.component,
      args: StorySchema.parse(story).args,
    }));
});

describe("under a pseudo-locale and canary tokens", () => {
  test.each(stories)("$name changes, or is excused", async (story) => {
    const did = await changes(story.component, story.args);
    expect(found(story.name, did, listed)).toEqual([]);
  });

  test("the exemptions name stories the catalogue has", () => {
    const names = stories.map((s) => s.name);
    expect(
      listed.flatMap((e) => e.stories).filter((s) => !names.includes(s)),
    ).toEqual([]);
  });
});

describe("the plants", () => {
  test("a part with its own word and colour changes in neither", async () => {
    const style = document.createElement("style");
    style.textContent = ".plant { color: teal; font-family: serif; }";
    document.head.append(style);
    onTestFinished(() => {
      style.remove();
    });
    const plant = (): ReactElement => <p className="plant">written here</p>;
    const did = await changes(plant, {});
    expect(found("plant/Fixed", did, [])).toEqual([
      "plant/Fixed does not change in its words",
      "plant/Fixed does not change in its brand",
    ]);
  });

  test("an ended exemption excuses nothing, a needless one fails", () => {
    const row: Exempt[number] = {
      stories: ["plant/Fixed"],
      surface: "words",
      reason: "a plant's reason, long enough",
      ticket: "#1",
      end: "2026-01-31",
    };
    const now = new Date("2026-06-01");
    expect(
      found("plant/Fixed", { words: false, brand: true }, [row], now),
    ).toEqual(["plant/Fixed does not change in its words"]);
    expect(
      found("plant/Fixed", { words: true, brand: true }, [row], now),
    ).toEqual(["plant/Fixed changes in its words: remove its exemption"]);
  });
});
