// The accessibility engine as the tests run it: the ids of the rules the drawn
// page breaks, and of those the engine could not decide. The library's focus guards (WebKit gives them a button role and
// no name) are its own inert edge elements, not a view's markup.
import axe from "axe-core";
import { expect } from "vitest";
import { ratio, weighed } from "./contrast.ts";
import { misnamed } from "./names.ts";

/** The rules that judge a whole page, which a view drawn alone is not. */
const pageRules = [
  "region",
  "landmark-one-main",
  "page-has-heading-one",
] as const;

async function run(
  of: "view" | "page",
  only?: Element,
): Promise<axe.AxeResults> {
  return axe.run(
    {
      include: only ?? [["body"]],
      exclude: [["[data-base-ui-focus-guard]"]],
    },
    {
      elementRef: true,
      ...(only && { runOnly: ["color-contrast"] }),
      rules: Object.fromEntries(
        of === "view" ? pageRules.map((id) => [id, { enabled: false }]) : [],
      ),
    },
  );
}

export async function violations(of: "view" | "page"): Promise<string[]> {
  return (await run(of)).violations.map((v) => v.id);
}

/** Whether a test has decided by its own measure what the engine could not. */
export type Settled = (rule: string, element: Element) => boolean;

const box = (r: DOMRect): number[] =>
  [r.x, r.y, r.width, r.height].map(Math.round);

/** Says what the engine saw in each node it could not decide, so that a run on
 * a machine nobody sits at tells why. */
function explain(open: axe.Result[]): void {
  for (const { id, nodes } of open) {
    for (const { element, any, all, none } of nodes) {
      // axe's messageKey, its own word for why, is in each check's data.
      const checks = [...any, ...all, ...none].map((c) => {
        const data: unknown = c.data;
        return { check: c.id, data };
      });
      let drawn: { element: number[]; text: number[][] } | undefined;
      if (id === "color-contrast" && element !== undefined) {
        const range = document.createRange();
        range.selectNodeContents(element);
        drawn = {
          element: box(element.getBoundingClientRect()),
          text: [...range.getClientRects()].map(box),
        };
      }
      // eslint-disable-next-line no-console -- the failure's output is read where no one can open the page
      console.error(
        JSON.stringify({
          rule: id,
          element: element?.outerHTML.slice(0, 200),
          checks,
          drawn,
        }),
      );
    }
  }
}

/** The engine's own word for why it could not decide a pair. */
function reasonOf({ any }: axe.NodeResult): unknown {
  const data: unknown = any[0]?.data;
  return typeof data === "object" && data !== null && "messageKey" in data
    ? data.messageKey
    : undefined;
}

/** Says each pair measured here, so that a run tells which reasons it took. */
function say(element: Element, reason: unknown, found: string): void {
  // eslint-disable-next-line no-console -- read in a hosted run's output
  console.error(
    JSON.stringify({
      test: expect.getState().currentTestName,
      measured: element.outerHTML.slice(0, 120),
      reason,
      ratio: Math.round(ratio(element) * 100) / 100,
      found,
    }),
  );
}

/** The violations and, marked as incomplete, what the engine could not decide,
 * which is a finding too (web.accessibility.1) unless `settled` holds for every
 * element it names. A pair left undecided for a reason of layout alone is
 * measured here instead (contrast.ts): met, or a violation. */
export async function findings(
  of: "view" | "page",
  settled: Settled = () => false,
  only?: Element,
): Promise<string[]> {
  const results = await run(of, only);
  const violated = new Set(results.violations.map((v) => v.id));
  const open: axe.Result[] = [];
  for (const result of results.incomplete) {
    const nodes = result.nodes.filter((node) => {
      if (node.element === undefined) return true;
      if (settled(result.id, node.element)) return false;
      if (result.id !== "color-contrast") return true;
      const reason = reasonOf(node);
      const box = node.any[0]?.relatedNodes?.at(-1)?.element;
      const found = weighed(node.element, reason, box);
      if (found !== "open") say(node.element, reason, found);
      if (found === "broken") violated.add(result.id);
      return found === "open";
    });
    if (nodes.length > 0) open.push({ ...result, nodes });
  }
  explain(open);
  return [
    ...violated,
    ...open.map((r) => `${r.id} (incomplete)`),
    ...misnamed(),
  ];
}

/** The contrast findings on one element and what is in it, as it is drawn now:
 * under a pointer or with focus, where the caller put one there. */
export async function contrastOf(element: Element): Promise<string[]> {
  return findings("view", () => false, element);
}
