// The accessibility engine as the tests run it: the ids of the rules the drawn
// page breaks. The library's focus guards (WebKit gives them a button role and
// no name) are its own inert edge elements, not a view's markup.
import axe from "axe-core";

/** The rules that judge a whole page, which a view drawn alone is not. */
const pageRules = [
  "region",
  "landmark-one-main",
  "page-has-heading-one",
] as const;

export async function violations(of: "view" | "page"): Promise<string[]> {
  const results = await axe.run(
    { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
    {
      rules: Object.fromEntries(
        of === "view" ? pageRules.map((id) => [id, { enabled: false }]) : [],
      ),
    },
  );
  return results.violations.map((v) => v.id);
}
