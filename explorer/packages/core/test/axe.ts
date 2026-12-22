// The accessibility engine as the tests run it: the ids of the rules the drawn
// page breaks, and of those the engine could not decide. The library's focus guards (WebKit gives them a button role and
// no name) are its own inert edge elements, not a view's markup.
import axe from "axe-core";

/** The rules that judge a whole page, which a view drawn alone is not. */
const pageRules = [
  "region",
  "landmark-one-main",
  "page-has-heading-one",
] as const;

async function run(of: "view" | "page"): Promise<axe.AxeResults> {
  return axe.run(
    { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
    {
      elementRef: true,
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
function explain(open: axe.Result[], settled: Settled): void {
  for (const { id, nodes } of open) {
    for (const { element, any, all, none } of nodes) {
      if (element !== undefined && settled(id, element)) continue;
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

/** The violations and, marked as incomplete, what the engine could not decide,
 * which is a finding too (web.accessibility.1) unless `settled` holds for every
 * element it names. */
export async function findings(
  of: "view" | "page",
  settled: Settled = () => false,
): Promise<string[]> {
  const results = await run(of);
  const open = results.incomplete.filter((r) =>
    r.nodes.some((n) => n.element === undefined || !settled(r.id, n.element)),
  );
  explain(open, settled);
  return [
    ...results.violations.map((v) => v.id),
    ...open.map((r) => `${r.id} (incomplete)`),
  ];
}
