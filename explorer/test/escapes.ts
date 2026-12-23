// Where a value gets out of the type system (ts.type-safety.9): a name typed
// `any` or an `any` written, a type assertion, a non-null assertion, and a
// comment that switches a check off.
import ts from "typescript";

export const kinds = ["any", "assertion", "nonNull", "suppression"] as const;
export type Kind = (typeof kinds)[number];

/** One escape, as `file:line`. */
export type Escapes = Record<Kind, string[]>;

export const none = (): Escapes => ({
  any: [],
  assertion: [],
  nonNull: [],
  suppression: [],
});

// The directives the linter and the compiler obey.
const directive =
  /^(\/\/|\/\*)[\s*/]*(eslint-disable|@ts-(ignore|expect-error|nocheck))/;

// An import that does not resolve is typed `error`, which reads as `any`: the
// type check reports it, so it is not counted here.
const isAny = (type: ts.Type): boolean =>
  (type.flags & ts.TypeFlags.Any) !== 0 &&
  !("intrinsicName" in type && type.intrinsicName === "error");

// The `const` of `as const` and the subject of `x is T` name no value, and the
// checker answers `any` for both.
const isName = ({ parent }: ts.Identifier): boolean =>
  !ts.isTypePredicateNode(parent) &&
  !(ts.isTypeReferenceNode(parent) && ts.isConstTypeReference(parent));

/** Adds one file's escapes to `found`. */
export function escapes(
  source: ts.SourceFile,
  checker: ts.TypeChecker,
  name: string,
  found: Escapes,
): void {
  const text = source.text;
  const at = (kind: Kind, pos: number): void => {
    const { line } = source.getLineAndCharacterOfPosition(pos);
    found[kind].push(`${name}:${String(line + 1)}`);
  };
  const comments = new Set<number>();
  const read = (ranges: readonly ts.CommentRange[] | undefined): void => {
    for (const { pos, end } of ranges ?? []) {
      if (comments.has(pos)) continue;
      comments.add(pos);
      if (directive.test(text.slice(pos, end))) at("suppression", pos);
    }
  };
  const walk = (node: ts.Node): void => {
    read(ts.getLeadingCommentRanges(text, node.pos));
    read(ts.getTrailingCommentRanges(text, node.end));
    const start = node.getStart(source);
    if (node.kind === ts.SyntaxKind.AnyKeyword) at("any", start);
    if (
      ts.isIdentifier(node) &&
      isName(node) &&
      isAny(checker.getTypeAtLocation(node))
    )
      at("any", start);
    // `as const` narrows and escapes nothing.
    if (
      (ts.isAsExpression(node) || ts.isTypeAssertionExpression(node)) &&
      !ts.isConstTypeReference(node.type)
    )
      at("assertion", start);
    if (
      ts.isNonNullExpression(node) ||
      ((ts.isVariableDeclaration(node) || ts.isPropertyDeclaration(node)) &&
        node.exclamationToken !== undefined)
    )
      at("nonNull", start);
    for (const child of node.getChildren(source)) walk(child);
  };
  walk(source);
}
