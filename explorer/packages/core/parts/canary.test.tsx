// Every story of the catalogue, under a pseudo-locale and under canary tokens
// (web.testing.14): what it draws must change in both, and hold no word that no
// message or caller gave and no colour or face that no token gave. A story
// with no word of its own or no brand surface is named in
// conformance/canary-exempt.json, with a reason, a ticket and an end; a name
// there that the story no longer needs fails too.
// First: it marks the words before anything below loads them.
import { open } from "../test/pseudo-words.ts";
import { createElement, type ComponentType, type ReactElement } from "react";
import { afterEach, describe, expect, onTestFinished, test } from "vitest";
import * as z from "zod";
import exemptions from "../../../conformance/canary-exempt.json?raw";
import { brand, fixed, look, said, unmarked, computed } from "../test/proof.ts";
import { render, type Rendered } from "../test/render.tsx";
import { catalogue } from "./catalogue.ts";
import { say } from "./say.ts";
import { realDay, realNow } from "../test/real-day.ts";

// Every word rests on this: where the marking came too late, this one fails.
test("the words are marked", () => {
  expect(say("status.active"), "the words were loaded unmarked").toBe(
    `${open}active !!]`,
  );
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
  document.documentElement.removeAttribute("style");
});

async function changes(
  component: ComponentType<object>,
  args: object,
): Promise<Readonly<Record<Surface, boolean>>> {
  shown?.unmount();
  shown = render(createElement(component, args));
  await shown.settled();
  const still = document.createElement("style");
  still.textContent = "* { transition: none !important; }";
  document.head.append(still);
  const before = look(shown.container);
  brand();
  const branded = look(shown.container) !== before;
  document.documentElement.removeAttribute("style");
  still.remove();
  return { words: said(), brand: branded };
}

const surfaces = ["words", "brand"] as const;

const found = (
  story: string,
  did: Readonly<Record<Surface, boolean>>,
  exempt: Exempt,
  now = realNow(),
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
    expect(unmarked(story.args)).toEqual([]);
    expect(fixed()).toEqual([]);
  });

  test("the exemptions name stories the catalogue has", () => {
    const names = stories.map((s) => s.name);
    expect(
      listed.flatMap((e) => e.stories).filter((s) => !names.includes(s)),
    ).toEqual([]);
  });
});

describe("the plants", () => {
  const styled = (css: string): void => {
    const style = document.createElement("style");
    style.textContent = css;
    document.head.append(style);
    onTestFinished(() => {
      style.remove();
    });
  };

  test("a part with its own word, colour and face changes in neither", async () => {
    styled(".plant { color: teal; border: 0; font-family: serif; }");
    const plant = (): ReactElement => <p className="plant">written here</p>;
    const did = await changes(plant, {});
    expect(found("plant/Fixed", did, [])).toEqual([
      "plant/Fixed does not change in its words",
      "plant/Fixed does not change in its brand",
    ]);
  });

  test.each([
    ["colour", "color: teal", `p.plant color ${computed("teal")}`],
    ["face", "font-family: serif", "p.plant face serif"],
  ])(
    "a fixed %s is found though the rest of the part changes",
    async (_, css, fault) => {
      styled(`.plant { ${css}; }`);
      const plant = (): ReactElement => (
        <div>
          <p className="plant">{say("part.retry")}</p>
          <p>{say("part.retry")}</p>
        </div>
      );
      const did = await changes(plant, {});
      expect(found("plant/Mixed", did, [])).toEqual([]);
      expect(fixed().filter((f) => f.startsWith("p."))).toContain(fault);
    },
  );

  test("a fixed word is found though the rest of the part changes", async () => {
    const plant = (): ReactElement => (
      <p title="told here">{say("part.retry")}</p>
    );
    const did = await changes(plant, {});
    expect(found("plant/Mixed", did, [])).toEqual([]);
    expect(unmarked({})).toEqual(["told here"]);
  });

  test("a part that draws nothing changes in neither, container or not", async () => {
    const did = await changes(() => <></>, {});
    expect(did).toEqual({ words: false, brand: false });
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

  test("an exemption's end is judged by the real day, not the setup's", () => {
    const until = (end: string): Exempt => [
      {
        stories: ["plant/Fixed"],
        surface: "words",
        reason: "a plant's reason, long enough",
        ticket: "#1",
        end,
      },
    ];
    const did = { words: false, brand: true };
    expect(found("plant/Fixed", did, until(realDay(1)))).toEqual([]);
    expect(found("plant/Fixed", did, until(realDay(-1)))).toEqual([
      "plant/Fixed does not change in its words",
    ]);
  });
});
