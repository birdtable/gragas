// Each view at one address that draws it, for the tests that walk every one of
// them. The standalone page holds the list to its own views (open-view.tsx).
export const addresses = {
  rules: "#/rules",
  rule: "#/rules/go.errors.1",
  relations: "#/relations/rule/go.errors.1",
  rulebooks: "#/rulebooks",
  tools: "#/tools",
  coverage: "#/coverage",
  standing: "#/standing",
  health: "#/health",
  changelog: "#/changelog",
  terms: "#/terms",
  attention: "#/attention",
  here: "#/here",
} as const;
export type View = keyof typeof addresses;
