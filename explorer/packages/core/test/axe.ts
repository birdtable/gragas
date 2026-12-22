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
      rules: Object.fromEntries(
        of === "view" ? pageRules.map((id) => [id, { enabled: false }]) : [],
      ),
    },
  );
}

export async function violations(of: "view" | "page"): Promise<string[]> {
  return (await run(of)).violations.map((v) => v.id);
}

/** The violations and, marked as incomplete, what the engine could not decide,
 * which is a finding too (web.accessibility.1). */
export async function findings(of: "view" | "page"): Promise<string[]> {
  const results = await run(of);
  return [
    ...results.violations.map((v) => v.id),
    ...results.incomplete.map((v) => `${v.id} (incomplete)`),
  ];
}
