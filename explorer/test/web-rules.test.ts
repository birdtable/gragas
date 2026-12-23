// The web and react rows of explorer/rules.yaml that no lint rule and no
// package test holds, and the part of web.content.11 that can be held today
// (its row stays a task: marking server text has no check). Each check is a function of files, so its plant hands it
// one that breaks the rule. The sources are read as TypeScript, so a comment
// that names a thing is not a use of it.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const explorer = fileURLToPath(new URL("../", import.meta.url));

interface File {
  /** The path under explorer/, with forward slashes. */
  readonly path: string;
  readonly text: string;
}

type Check = (files: readonly File[]) => string[];

const source = /\.tsx?$/;
const notShipped =
  /(^|\/)(test|node_modules|dist|\.[^/]+)\/|\.(test|stories|gen|d)\.tsx?$|fixture[^/]*\.tsx?$/;

const read = (file: string): File => ({
  path: file,
  text: readFileSync(path.join(explorer, file), "utf8"),
});

const packages = readdirSync(path.join(explorer, "packages"));

const manifests: File[] = [
  "package.json",
  ...packages.map((p) => `packages/${p}/package.json`),
].map(read);

/** The paths of the files under one of explorer/'s folders, none of them built. */
function under(folder: string): string[] {
  return readdirSync(path.join(explorer, folder), {
    withFileTypes: true,
  }).flatMap((entry) => {
    const at = `${folder}/${entry.name}`;
    if (!entry.isDirectory()) return [at];
    return /^(node_modules|dist|\..+)$/.test(entry.name) ? [] : under(at);
  });
}

const sources: File[] = under("packages")
  .filter((f) => source.test(f) && !notShipped.test(f))
  .map(read);

const ManifestSchema = z.object({
  dependencies: z.record(z.string(), z.string()).default({}),
  devDependencies: z.record(z.string(), z.string()).default({}),
  peerDependencies: z.record(z.string(), z.string()).default({}),
});

/** Each dependency a manifest declares that the pattern names. */
function declared(files: readonly File[], banned: RegExp): string[] {
  return files.flatMap((f) => {
    const m = ManifestSchema.parse(JSON.parse(f.text));
    return Object.keys({
      ...m.dependencies,
      ...m.devDependencies,
      ...m.peerDependencies,
    })
      .filter((name) => banned.test(name))
      .map((name) => `${f.path}: ${name}`);
  });
}

/** Each node of each source for which `found` names something. */
function nodes(
  files: readonly File[],
  found: (node: ts.Node, file: File) => string | undefined,
): string[] {
  return files.flatMap((file) => {
    const out: string[] = [];
    const visit = (node: ts.Node): void => {
      const what = found(node, file);
      if (what !== undefined) out.push(`${file.path}: ${what}`);
      ts.forEachChild(node, visit);
    };
    visit(
      ts.createSourceFile(file.path, file.text, ts.ScriptTarget.Latest, true),
    );
    return out;
  });
}

const imported = (node: ts.Node): string | undefined =>
  (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) &&
  node.moduleSpecifier !== undefined &&
  ts.isStringLiteral(node.moduleSpecifier)
    ? node.moduleSpecifier.text
    : undefined;

const named = (node: ts.Node, names: RegExp): string | undefined =>
  ts.isIdentifier(node) && names.test(node.text) ? node.text : undefined;

// react.client-state.1: the one store is the query cache. The docs plugin reads
// the history's address through useSyncExternalStore, which holds no state.
const stores =
  /^(redux|@reduxjs\/toolkit|react-redux|jotai|valtio|recoil|mobx|mobx-react(-lite)?|nanostores|zustand|@tanstack\/(react-)?store)$/;
const addressReader = "packages/plugin-docs/src/docs-explorer.tsx";
const secondStore: Check = (files) =>
  nodes(files, (node, file) =>
    file.path === addressReader
      ? undefined
      : named(node, /^useSyncExternalStore$/),
  );

// web.content.11: a server's sentence is drawn through ServerText. The check
// reads by field NAME, not by type (the view models hold plain strings): a
// document field renamed to none of these names escapes it, and so does a
// sentence that a selector renames, as the relations graph's node labels.
const prose =
  /\.(statement|reasoning|definition|contribution|message|remedy|sentence|title|why|action\.text|fix\.value)(\.value)?$/;
/** Each entry is a sentence drawn without its mark; an entry that matches nothing is red. */
const unmarked = [
  // Handed to a part as a plain string.
  "packages/core/views/attention/attention.tsx: uncounted.why",
  // Composed into one message with who and when.
  "packages/core/views/rule/rule.tsx: d.title",
];
const comparisons = new Set([
  ts.SyntaxKind.EqualsEqualsEqualsToken,
  ts.SyntaxKind.ExclamationEqualsEqualsToken,
]);
const isMark = (node: ts.Node): boolean =>
  ts.isJsxSelfClosingElement(node) && node.tagName.getText() === "ServerText";
/** Whether the element's own child, a render function, draws the mark. */
const drawsItsValue = (element: ts.JsxOpeningLikeElement): boolean =>
  ts.isJsxOpeningElement(element) &&
  element.parent.children.some(
    (child) =>
      ts.isJsxExpression(child) &&
      child.expression !== undefined &&
      ts.isArrowFunction(child.expression) &&
      isMark(child.expression.body),
  );
function marked(node: ts.Node): boolean {
  for (let at: ts.Node = node; !ts.isSourceFile(at); at = at.parent) {
    const up = at.parent;
    // Compared, not drawn.
    if (ts.isBinaryExpression(up) && comparisons.has(up.operatorToken.kind)) {
      return true;
    }
    if (ts.isConditionalExpression(up) && up.condition === at) return true;
    if (!ts.isJsxAttribute(at)) continue;
    const element = at.parent.parent;
    // The mark's own text, or a cell that draws its value through the mark.
    if (element.tagName.getText() === "ServerText") return true;
    if (at.name.getText() === "value" && drawsItsValue(element)) return true;
  }
  return false;
}
/** A tag read off the field, or the step to the sentence itself. */
const onward = /^(kind|reason|value|text)$/;
const rawSentence: Check = (files) =>
  nodes(
    files.filter((f) => f.path.endsWith(".tsx")),
    (node) => {
      if (
        !ts.isPropertyAccessExpression(node) ||
        !prose.test(node.getText()) ||
        node.getText() === "document.title"
      ) {
        return undefined;
      }
      const up = node.parent;
      const read =
        ts.isPropertyAccessExpression(up) && onward.test(up.name.text);
      return read || marked(node) ? undefined : node.getText();
    },
  );

// react.components.1: only a page orchestrator (a view's own file) or a
// container, named so, fetches.
const fetching =
  /^(useQuery|useSuspenseQuery|useQueries|useSuspenseQueries|useInfiniteQuery|useSuspenseInfiniteQuery|fetch)$/;
const fetchers =
  /^packages\/core\/views\/([a-z-]+)\/(\1|index)\.tsx$|\.container\.tsx$/;
const strayFetch: Check = (files) =>
  nodes(
    files.filter(
      // load.ts is the data's adapter, not a component (web.structure.1).
      (f) => !fetchers.test(f.path) && f.path !== "packages/core/data/load.ts",
    ),
    (node) => {
      const called =
        ts.isCallExpression(node) && named(node.expression, fetching);
      return called ? `calls ${called}` : undefined;
    },
  );

// react.components.2: Base UI is the one primitive library.
const otherPrimitives =
  /^(@radix-ui\/.+|radix-ui|react-aria|react-aria-components|@ark-ui\/.+|@headlessui\/.+|@base-ui-components\/react|cmdk|vaul|downshift)$/;
const widgetRole =
  /^(combobox|menu|menubar|menuitem|listbox|option|tab|tablist|dialog|alertdialog|tooltip|tree|treeitem|slider|switch)$/;
const strings = (node: ts.Node): string[] => {
  if (ts.isStringLiteralLike(node)) return [node.text];
  const out: string[] = [];
  ts.forEachChild(node, (child) => {
    out.push(...strings(child));
  });
  return out;
};
const handWritten: Check = (files) =>
  nodes(files, (node) => {
    if (
      !ts.isJsxAttribute(node) ||
      node.name.getText() !== "role" ||
      node.initializer === undefined
    ) {
      return undefined;
    }
    const role = strings(node.initializer).find((s) => widgetRole.test(s));
    return role === undefined ? undefined : `role="${role}" written by hand`;
  });

// react.routing.10: a plain client-side router.
const serverFrameworks =
  /^(@tanstack\/(react-)?start(-.+)?|next|@remix-run\/.+|@react-router\/(node|serve|dev))$/;
const serverRendering: Check = (files) =>
  nodes(files, (node) => {
    const from = imported(node);
    if (
      from !== undefined &&
      /^react-dom\/(server|static)|^@tanstack\/[^/]*start|\/ssr(\/|$)/.test(
        from,
      )
    ) {
      return `imports ${from}`;
    }
    return named(node, /^createServerFn$/);
  });

// react.server-state.2: freshness from policy.ts, a key's first segment from
// keys.ts, and each namespace declared there once.
const policyFile = "packages/core/data/policy.ts";
const keyFile = "packages/core/data/keys.ts";
const unwrap = (e: ts.Expression): ts.Expression =>
  ts.isAsExpression(e) ||
  ts.isSatisfiesExpression(e) ||
  ts.isParenthesizedExpression(e) ||
  ts.isNonNullExpression(e)
    ? unwrap(e.expression)
    : e;
/** A call of a member of keys: keys.bundle(), keys[name](). */
const fromKeys = (e: ts.Expression): boolean => {
  const call = unwrap(e);
  return (
    ts.isCallExpression(call) &&
    (ts.isPropertyAccessExpression(call.expression) ||
      ts.isElementAccessExpression(call.expression)) &&
    call.expression.expression.getText() === "keys"
  );
};
const strayCacheSettings: Check = (files) =>
  nodes(files, (node, file) => {
    if (
      (ts.isPropertyAssignment(node) ||
        ts.isShorthandPropertyAssignment(node)) &&
      /^(staleTime|gcTime)$/.test(node.name.getText()) &&
      file.path !== policyFile
    ) {
      return `${node.name.getText()} outside policy.ts`;
    }
    const key =
      ts.isPropertyAssignment(node) && node.name.getText() === "queryKey"
        ? node.initializer
        : ts.isCallExpression(node) &&
            /\.(get|set)QueryData$/.test(node.expression.getText())
          ? node.arguments[0]
          : undefined;
    const elsewhere =
      (key !== undefined && !fromKeys(key)) ||
      (ts.isShorthandPropertyAssignment(node) &&
        node.name.getText() === "queryKey");
    return elsewhere && file.path !== keyFile
      ? "a query key that is not from keys.ts"
      : undefined;
  });
const keyNamespaces: Check = (files) => {
  const unnamed = nodes(files, (node) => {
    if (!ts.isArrayLiteralExpression(node)) return undefined;
    const [first] = node.elements;
    return first !== undefined && !ts.isIdentifier(unwrap(first))
      ? `${first.getText()} is no declared namespace`
      : undefined;
  });
  const declarations = nodes(files, (node) => {
    if (!ts.isVariableDeclaration(node) || node.initializer === undefined) {
      return undefined;
    }
    const value = unwrap(node.initializer);
    return ts.isStringLiteralLike(value) ? value.text : undefined;
  });
  const twice = declarations.filter((d, i) => declarations.indexOf(d) !== i);
  return [...unnamed, ...twice];
};

// react.server-state.4: there is no infinite query, so none can flatten pages
// without de-duplicating. The first one changes this check to name its
// de-duplication. A cursor is in no query key.
const pagedQueries: Check = (files) =>
  nodes(files, (node) => {
    const infinite = named(node, /^(use\w*InfiniteQuer\w+|infiniteQuery\w+)$/);
    if (infinite !== undefined) return infinite;
    return ts.isPropertyAssignment(node) &&
      node.name.getText() === "queryKey" &&
      /cursor/i.test(node.initializer.getText())
      ? "a cursor in a query key"
      : undefined;
  });

// web.content.11: no screen imports config for words, formats, brand or icons,
// and none draws an error's or a response's own sentence raw.
const configImport = /\.(json|ya?ml|svg)(\?.*)?$|(^|\/)config(\/|\.|$)/;
const screens = /^packages\/(core\/(views|parts)|[^/]+\/src)\//;
const screenConfig: Check = (files) =>
  nodes(
    files.filter((f) => screens.test(f.path)),
    (node) => {
      const from = imported(node);
      return from !== undefined && configImport.test(from)
        ? `imports ${from}`
        : undefined;
    },
  );
const rawServerText: Check = (files) =>
  nodes(files, (node) => {
    if (
      !ts.isPropertyAccessExpression(node) ||
      !/^(detail|message)$/.test(node.name.text) ||
      !/(^|\.)(err|error|res|response)\??$/.test(node.expression.getText())
    ) {
      return undefined;
    }
    for (let up: ts.Node = node.parent; !ts.isSourceFile(up); up = up.parent) {
      if (ts.isJsxExpression(up)) return `draws ${node.getText()} raw`;
    }
    return undefined;
  });

// web.structure.9, web.parts.16, web.parts.21, web.states.19, web.states.20:
// what each package ships with, and why. A library nobody listed fails, so a
// second framework, UI kit, chart, virtualisation or local-first library
// cannot arrive unseen, under whatever name.
type Libraries = Readonly<Record<string, Readonly<Record<string, string>>>>;
const react = "the one UI framework";
const contract = "the rows' and documents' shapes";
const zod = "parses what the page reads";
const query = "the one cache of what the page loads";
const libraries: Libraries = {
  "package.json": {},
  "packages/contract/package.json": { zod },
  "packages/core/package.json": {
    "@base-ui/react": "the one headless primitive set",
    "@gragas/contract": contract,
    "@gragas/tokens": "the design tokens",
    "@tanstack/react-query": query,
    "@types/react": "the framework's types, which the package publishes",
    dompurify: "cleans markup from data",
    "markdown-it": "renders a rule's text",
    react,
    "react-dom": react,
    zod,
  },
  "packages/element/package.json": {
    "@gragas/contract": contract,
    "@r2wc/react-to-web-component": "wraps the views as a custom element",
    "@tanstack/react-query": query,
    "@types/react": "the framework's types, which the package publishes",
    react,
    "react-dom": react,
    "use-sync-external-store": "a dependency of the framework's older hosts",
    zod,
  },
  "packages/plugin-docs/package.json": {
    "@gragas/element": "the views it embeds",
    "@types/react": "the framework's types, which the package publishes",
    react,
  },
  "packages/plugin-portal/package.json": {
    "@gragas/element": "the views it embeds",
    "@types/react": "the framework's types, which the package publishes",
    react,
  },
  "packages/standalone/package.json": {
    "@gragas/contract": contract,
    "@gragas/core": "the views",
    "@gragas/tokens": "the design tokens",
    "@tanstack/react-query": query,
    "@tanstack/react-router": "the one router",
    react,
    "react-dom": react,
    zod,
  },
  "packages/tokens/package.json": {},
};
const shippedBy = (f: File): string[] => {
  const m = ManifestSchema.parse(JSON.parse(f.text));
  return Object.keys({ ...m.dependencies, ...m.peerDependencies });
};
const unlisted: Check = (files) =>
  files.flatMap((f) => {
    const listed = Object.keys(libraries[f.path] ?? {});
    const shipped = shippedBy(f);
    return [
      ...shipped
        .filter((name) => !listed.includes(name))
        .map((name) => `${f.path}: ${name} has no reason`),
      ...listed
        .filter((name) => !shipped.includes(name))
        .map((name) => `${f.path}: ${name} is listed and not declared`),
    ];
  });
/** A library a source imports and its own package's list does not hold. */
// A build's own files and the fixtures ship in no package.
const built =
  /((\.config|-plugin)\.ts|\/(folder-notices|notices-file)\.ts|\/fixtures\/.*)$/;
const unlistedImport: Check = (files) =>
  nodes(
    files.filter((f) => !built.test(f.path)),
    (node, file) => {
      const from = imported(node);
      // A relative path, the runtime's own, and our own packages, which a build
      // may bundle from a development dependency.
      if (from === undefined || /^(\.|node:|virtual:|@gragas\/)/.test(from)) {
        return undefined;
      }
      const [first = "", second = ""] = from.split("/");
      const name = first.startsWith("@") ? `${first}/${second}` : first;
      const own = /^packages\/[^/]+/.exec(file.path)?.[0] ?? "";
      const listed = libraries[`${own}/package.json`] ?? {};
      return name in listed
        ? undefined
        : `imports ${name}, which its package does not list`;
    },
  );
const islands: Check = (files) =>
  nodes(files, (node) =>
    ts.isJsxAttribute(node) && /^client:/.test(node.name.getText())
      ? `a client directive, ${node.name.getText()}`
      : undefined,
  );

/** The name of the element a node draws, as JSX or by createElement. */
const drawn = (node: ts.Node): string | undefined => {
  if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
    return node.tagName.getText();
  }
  if (!ts.isCallExpression(node)) return undefined;
  if (!/(^|\.)createElement$/.test(node.expression.getText())) return undefined;
  const [first] = node.arguments;
  return first !== undefined && ts.isStringLiteralLike(first)
    ? first.text
    : undefined;
};

// web.structure.3: an entry file and a route file only wire.
const entryFiles =
  /^packages\/standalone\/src\/(main\.tsx|entry-embed\.ts|routes\/.+)$/;
const entryLimit = 12;
const bodyLines = (body: ts.Node): number =>
  body
    .getText()
    .replace(/\/\*[\s\S]*?\*\/|^\s*\/\/.*$/gm, "")
    .split("\n")
    .slice(1, -1)
    .filter((line) => line.trim() !== "").length;
const unwired: Check = (files) =>
  nodes(
    files.filter((f) => entryFiles.test(f.path)),
    (node) => {
      if (
        ts.isFunctionLike(node) &&
        "body" in node &&
        node.body !== undefined
      ) {
        const lines = bodyLines(node.body);
        if (lines > entryLimit) return `a function of ${String(lines)} lines`;
      }
      if (
        ts.isCallExpression(node) &&
        /(^|\.)client\.\w+$|^fetch$/.test(node.expression.getText())
      ) {
        return `a client call, ${node.expression.getText()}`;
      }
      const hook = named(node, /^use\w*(Query|Queries|Mutation|QueryClient)$/);
      if (hook !== undefined) return `a query hook, ${hook}`;
      const element = drawn(node);
      return element !== undefined && /^[a-z]/.test(element)
        ? `markup, <${element}>`
        : undefined;
    },
  );

// web.structure.6, web.structure.7: a part and the shared code load nothing.
const shared =
  /^packages\/(core\/(parts|messages|formatter|markup|selectors)|tokens\/src)\//;
const loaders = /^(@tanstack\/.+|swr(\/.+)?|axios|wouter|react-router.*)$/;
const loading: Check = (files) =>
  nodes(
    files.filter((f) => shared.test(f.path)),
    (node) => {
      const from = imported(node);
      if (from !== undefined && loaders.test(from)) return `imports ${from}`;
      return named(
        node,
        /^(fetch|XMLHttpRequest|WebSocket|EventSource|use\w*(Query|Queries|Mutation|QueryClient))$/,
      );
    },
  );

// web.testing.5: a picture is evidence and never decides a test. A screenshot
// is taken and attached; no assertion reads one, and no config sets one.
// web.testing.9 is held by the same matchers and by the tree holding no
// snapshot or picture file: there is none today, so none can change unseen.
const pictureMatchers =
  /^(toHaveScreenshot|toMatchScreenshot|toMatchImageSnapshot|toMatch(File|Inline|Aria)?Snapshot|toMatchAriaInlineSnapshot|toThrowErrorMatching(Inline)?Snapshot)$/;
const pictured: Check = (files) =>
  nodes(files, (node) => {
    const matcher = named(node, pictureMatchers);
    if (matcher !== undefined)
      return `a picture or snapshot assertion, ${matcher}`;
    return ts.isCallExpression(node) &&
      node.expression.getText() === "expect" &&
      /\bscreenshot\(/.test(node.arguments[0]?.getText() ?? "")
      ? "an assertion on a screenshot"
      : undefined;
  });

const goldenFile =
  /(^|\/)__(snapshots|screenshots)__\/|\.(snap|png|jpe?g|webp|gif|avif)$/;
const goldenFiles = (paths: readonly string[]): string[] =>
  paths.filter((p) => goldenFile.test(p));

// web.structure.4: a page's own business rules live in its model folder. Two
// signs are read: a module of selectors, filters or search of a page outside
// model/, and a page's component that sorts or adds up rows itself. A rule of
// another shape written in a component is not seen.
const pageFiles = /^packages\/(core\/views|standalone\/src\/here)\//;
const decisions = /(^|\/)(selectors|filters|search)\.tsx?$/;
const outsideModel = (files: readonly File[]): string[] =>
  files
    .filter(
      (f) =>
        pageFiles.test(f.path) &&
        decisions.test(f.path) &&
        !/\/model\//.test(f.path),
    )
    .map((f) => `${f.path}: a page's decisions outside its model folder`);
const ordering = /^(sort|toSorted|reduce|reduceRight)$/;
const decidesInAComponent: Check = (files) =>
  nodes(
    files.filter((f) => pageFiles.test(f.path) && /\.tsx$/.test(f.path)),
    (node) =>
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      ordering.test(node.expression.name.text)
        ? `a component that calls ${node.expression.name.text}`
        : undefined,
  );

// web.permissions.17: the explorer signs nobody in. No route and no field asks
// who a visitor is, no identity client is shipped, and nothing keeps or sends a
// proof of it.
const sessionNames =
  /^(localStorage|sessionStorage|indexedDB|cookieStore|cookie|credentials|Authorization|withCredentials)$/;
const identityField = /^(password|email)$|^(username|current-password)$/;
const identityRoute = /(^|\/)(login|logout|signin|sign-in|signup|auth)\b/i;
const identityClient = /auth|oidc|okta|passport|msal|keycloak|clerk/i;
const signIn: Check = (files) => [
  ...files
    .filter((f) => identityRoute.test(f.path))
    .map((f) => `${f.path}: a sign-in route`),
  ...nodes(files, (node) => {
    const stored = named(node, sessionNames);
    if (stored !== undefined) return `a stored or sent proof, ${stored}`;
    if (ts.isStringLiteralLike(node) && node.text === "Authorization") {
      return "a stored or sent proof, Authorization";
    }
    if (drawn(node) === "form") return "a form";
    return ts.isJsxAttribute(node) &&
      /^(type|autoComplete)$/.test(node.name.getText()) &&
      node.initializer !== undefined &&
      ts.isStringLiteral(node.initializer) &&
      identityField.test(node.initializer.text)
      ? `a field that asks who the visitor is, ${node.initializer.text}`
      : undefined;
  }),
];

/** Every test and test helper, and the tools' configs beside them. */
const testFiles: File[] = [
  ...under("packages"),
  ...under("browser"),
  ...under("test"),
]
  .filter(
    (f) =>
      source.test(f) && /(^|\/)test\/|^browser\/|\.(test|config)\./.test(f),
  )
  .concat("vitest.config.ts")
  .map(read);

describe("web.testing.5", () => {
  it("holds: no test asserts on a picture", () => {
    expect(testFiles.length).toBeGreaterThan(100);
    expect(pictured(testFiles)).toEqual([]);
  });

  it.each([
    "await expect(page).toHaveScreenshot();",
    'await expect.element(el).toMatchScreenshot("a");',
    "expect(await page.screenshot()).toEqual(before);",
    "const o = { expect: { toMatchScreenshot: {} } };",
  ])("a plant is red: %s", (text) => {
    expect(pictured(plant(text, "test/a.test.ts"))).toHaveLength(1);
  });
});

describe("web.testing.9", () => {
  const why =
    "explorer holds no snapshot or picture file, and no test compares with one. The change which adds the first one edits this check and names its count.";

  it("holds: no snapshot or picture file in the tree", () => {
    const tree = under(".").map((f) => f.slice(2));
    expect(tree).toContain("test/web-rules.test.ts");
    expect(goldenFiles(tree).map((f) => `${f}: ${why}`)).toEqual([]);
  });

  it.each([
    "packages/core/test/__snapshots__/a.test.ts.snap",
    "packages/core/test/__screenshots__/a/one.png",
    "test/a.snap",
    "docs/page.jpeg",
  ])("a plant is red: %s", (file) => {
    expect(goldenFiles([file])).toEqual([file]);
  });

  it.each([
    "expect(x).toMatchSnapshot();",
    "expect(x).toMatchInlineSnapshot();",
    "expect(x).toMatchAriaSnapshot();",
    "expect(x).toMatchAriaInlineSnapshot();",
    'await expect(x).toMatchFileSnapshot("a");',
    "expect(f).toThrowErrorMatchingSnapshot();",
  ])("a plant is red: %s", (text) => {
    expect(pictured(plant(text, "test/a.test.ts"))).toHaveLength(1);
  });
});

describe("web.structure.4", () => {
  it("holds: a page's decisions are in its model folder", () => {
    expect(
      sources.filter((f) => /\/model\//.test(f.path)).length,
    ).toBeGreaterThan(10);
    expect(outsideModel(sources)).toEqual([]);
    expect(decidesInAComponent(sources)).toEqual([]);
  });

  it.each([
    "packages/core/views/plant/selectors.ts",
    "packages/core/views/plant/filters.ts",
    "packages/standalone/src/here/search.ts",
  ])("a plant is red: %s", (at) => {
    expect(outsideModel(plant("", at))).toHaveLength(1);
  });

  it.each([
    "const n = view.groups.reduce((a, g) => a + g.items.length, 0);",
    "const r = [...rows].sort(byId);",
    "const r = rows.toSorted(byId);",
  ])("a plant is red: %s", (text) => {
    expect(decidesInAComponent(plant(text))).toHaveLength(1);
  });
});

describe("web.permissions.17", () => {
  it("holds: no sign-in surface", () => {
    expect(signIn(sources)).toEqual([]);
    expect(declared(manifests, identityClient)).toEqual([]);
  });

  it.each([
    'localStorage.setItem("t", t);',
    'const a = <input type="password" />;',
    "const a = <form />;",
    'fetch(u, { headers: { "Authorization": t } });',
  ])("a plant is red: %s", (text) => {
    expect(signIn(plant(text, "packages/core/views/a.tsx"))).toHaveLength(1);
  });

  it("a plant is red: a sign-in route and an identity client", () => {
    const route = "packages/standalone/src/routes/login.tsx";
    expect(signIn(plant("", route))).toEqual([`${route}: a sign-in route`]);
    const manifest = JSON.stringify({ dependencies: { "oidc-client": "1" } });
    expect(
      declared(plant(manifest, "package.json"), identityClient),
    ).toHaveLength(1);
  });
});

// react.testing.1: a spec or a story makes no router and no root of its own.
// The two harnesses do; the plugins' sample sites stand in for the host pages
// an element is put into, and are not the app.
const harnessFiles = [
  "packages/core/test/root.ts",
  "packages/standalone/test/app.tsx",
  "packages/plugin-docs/test/sample-site.tsx",
  "packages/plugin-portal/test/sample-portal.tsx",
];
const routerNames =
  /^(createRouter|createAppRouter|createMemoryHistory|createRoot|hydrateRoot|RouterProvider|RouterContextProvider)$/;
const privateRouter: Check = (files) =>
  nodes(
    files.filter((f) => !harnessFiles.includes(f.path)),
    (node) => {
      const name = named(node, routerNames);
      return name === undefined
        ? undefined
        : `a router or a root of its own, ${name}`;
    },
  );

const specFiles: File[] = [
  ...testFiles,
  ...under("packages")
    .filter((f) => /\.stories\.tsx$/.test(f))
    .map(read),
];

describe("react.testing.1", () => {
  it("holds: every spec and story draws through the harness", () => {
    expect(specFiles.some((f) => f.path.endsWith(".stories.tsx"))).toBe(true);
    expect(privateRouter(specFiles)).toEqual([]);
  });

  it.each([
    'import { createMemoryHistory } from "@tanstack/react-router";',
    "const router = createAppRouter(options);",
    "createRoot(host).render(<View />);",
  ])("a plant is red: %s", (text) => {
    const at = "packages/standalone/test/a.test.tsx";
    expect(privateRouter(plant(text, at))).not.toEqual([]);
  });
});

// web.structure.10: the program's documents are named in the data module alone.
// The messages pick their words by a file's name and may import nothing.
const dataModule =
  /^packages\/(core\/data\/|contract\/|core\/messages\/data\.ts$)/;
const documentPath = /(^|\/)(bundle|report|proof|rows)\.json$|^\/api\//;
const pathLiterals: Check = (files) =>
  nodes(
    files.filter(
      (f) =>
        !dataModule.test(f.path) &&
        f.path !== "packages/standalone/page-plugin.ts",
    ),
    (node) =>
      (ts.isStringLiteralLike(node) || ts.isTemplateTail(node)) &&
      documentPath.test(node.text)
        ? `the path ${node.text}`
        : undefined,
  );

// web.parts.2: no hand-built twin of a part in a screen. Each count only
// shrinks: the shell's one button and the here view's file input.
const screensOnly =
  /^packages\/(core\/views|(standalone|element|plugin-[^/]+)\/src)\//;
const twins = {
  button: 1,
  input: 1,
  select: 0,
  textarea: 0,
  table: 0,
  dialog: 0,
  spinner: 0,
};
const twinCounts = (files: readonly File[]): typeof twins => {
  const found = nodes(
    files.filter((f) => screensOnly.test(f.path)),
    (node) => {
      if (
        ts.isJsxAttribute(node) &&
        node.name.getText() === "className" &&
        node.initializer !== undefined &&
        strings(node.initializer).some((s) => /spinner|animate-spin/.test(s))
      ) {
        return "spinner";
      }
      const element = drawn(node);
      return element !== undefined && element in twins ? element : undefined;
    },
  );
  const of = (name: string): number =>
    found.filter((f) => f.endsWith(`: ${name}`)).length;
  return {
    button: of("button"),
    input: of("input"),
    select: of("select"),
    textarea: of("textarea"),
    table: of("table"),
    dialog: of("dialog"),
    spinner: of("spinner"),
  };
};

// web.parts.7: few, typed and closed props, one naming for a value and its
// change.
const partFiles = /^packages\/core\/parts\//;
const mostProps = 5;
const openProps: Check = (files) =>
  nodes(
    files.filter((f) => partFiles.test(f.path)),
    (node) => {
      if (
        !(ts.isTypeAliasDeclaration(node) || ts.isInterfaceDeclaration(node)) ||
        !node.name.text.endsWith("Props")
      ) {
        return undefined;
      }
      const faults: string[] = [];
      if (
        /HTMLAttributes|ComponentProps|Record<string/.test(node.getText()) ||
        (ts.isInterfaceDeclaration(node) && node.heritageClauses !== undefined)
      ) {
        faults.push("open to props it does not name");
      }
      const visit = (n: ts.Node): void => {
        if (ts.isIndexSignatureDeclaration(n))
          faults.push("an index signature");
        if (ts.isTypeLiteralNode(n) || ts.isInterfaceDeclaration(n)) {
          const names = n.members.map((m) => m.name?.getText() ?? "");
          if (names.length > mostProps) {
            faults.push(`${String(names.length)} props`);
          }
          for (const member of n.members) {
            const name = member.name?.getText() ?? "";
            if (/^(className|style)$/.test(name)) faults.push(name);
            if (
              ts.isPropertySignature(member) &&
              member.type !== undefined &&
              ts.isFunctionTypeNode(member.type) &&
              !/^on[A-Z]/.test(name)
            ) {
              faults.push(`the callback ${name} is not named on...`);
            }
            if (/^on(Change|Input|Select|Update)$/.test(name)) {
              faults.push(`${name} is named onValueChange`);
            }
            if (name === "onValueChange" && !names.includes("value")) {
              faults.push("onValueChange with no value");
            }
          }
        }
        // A list's items are their own type, checked where it is declared.
        if (!ts.isTypeReferenceNode(n)) ts.forEachChild(n, visit);
        else n.typeArguments?.forEach(visit);
      };
      ts.forEachChild(node, visit);
      return faults.length === 0
        ? undefined
        : `${node.name.text}: ${faults.join(", ")}`;
    },
  );

// web.parts.10: a picture is drawn by the icon registry. The bar of standings
// is a chart and the relations view's graph a diagram: neither is an icon.
const iconModule = "packages/core/parts/icons.tsx";
const drawings = [
  "packages/core/parts/stacked-standing-bar/stacked-standing-bar.tsx",
  "packages/core/views/relations/relations.tsx",
];
const pictures = (files: readonly File[]): string[] =>
  nodes(
    files.filter((f) => f.path !== iconModule),
    (node) => (drawn(node) === "svg" ? "an inline svg" : undefined),
  );

const view = "packages/core/views/plant/plant.tsx";
const plant = (text: string, at = view): File[] => [{ path: at, text }];
const manifest = (name: string): File[] =>
  plant(JSON.stringify({ dependencies: { [name]: "1.0.0" } }), "package.json");

describe("the explorer holds", () => {
  it("reads the tree it judges", () => {
    const paths = sources.map((f) => f.path);
    expect(paths).toEqual(
      expect.arrayContaining([policyFile, keyFile, addressReader]),
    );
    expect(paths.filter((p) => notShipped.test(p))).toEqual([]);
    expect(manifests.length).toBeGreaterThan(5);
  });

  it("one store (react.client-state.1)", () => {
    expect(declared(manifests, stores)).toEqual([]);
    expect(secondStore(sources)).toEqual([]);
  });

  it("marks every server sentence a screen draws, and counts the marks (web.content.11)", () => {
    const screens = sources.filter((f) =>
      /^packages\/(core\/views|standalone\/src)\//.test(f.path),
    );
    expect(rawSentence(screens).sort()).toEqual(unmarked);
    const marks = nodes(screens, (node) =>
      ts.isJsxSelfClosingElement(node) &&
      node.tagName.getText() === "ServerText"
        ? "marked"
        : undefined,
    ).length;
    process.stdout.write(`server sentences marked: ${String(marks)}\n`);
    expect(marks).toBeGreaterThan(8);
    const plant = (text: string): string[] =>
      rawSentence([{ path: "plant.tsx", text }]);
    expect(plant("const x = <p>{row.definition}</p>;")).toEqual([
      "plant.tsx: row.definition",
    ]);
    expect(plant("const x = <p>{c.fix.value}</p>;")).toHaveLength(1);
    expect(plant("const x = <Dash reason={row.why} />;")).toHaveLength(1);
    expect(plant("const x = { statement: rule.statement };")).toHaveLength(1);
    const cell =
      "<Cell value={b.remedy}>{(t) => <ServerText text={t} />}</Cell>";
    expect(plant(`const x = ${cell};`)).toEqual([]);
    // A sibling's mark covers nothing.
    expect(
      plant(
        "const x = <p><Cell value={b.remedy} /><ServerText text={a} /></p>;",
      ),
    ).toHaveLength(1);
    expect(
      plant('const x = a.why === "b" ? <ServerText text={r.title} /> : null;'),
    ).toEqual([]);
  });

  it("only a page or a container fetches (react.components.1)", () => {
    expect(
      sources.filter((f) => /\.container\.tsx$/.test(f.path)).length,
    ).toBeGreaterThan(2);
    expect(strayFetch(sources)).toEqual([]);
    const call = "export const X = () => useQuery(q).data;";
    expect(
      strayFetch(
        [
          "packages/core/parts/tile/tile.tsx",
          "packages/core/parts/tile/use-tile.ts",
          "packages/core/views/terms/term-item.tsx",
          "packages/standalone/src/shell.tsx",
          "packages/core/views/terms/terms.tsx",
          "packages/standalone/src/shell.container.tsx",
        ].map((file) => ({ path: file, text: call })),
      ),
    ).toEqual([
      "packages/core/parts/tile/tile.tsx: calls useQuery",
      "packages/core/parts/tile/use-tile.ts: calls useQuery",
      "packages/core/views/terms/term-item.tsx: calls useQuery",
      "packages/standalone/src/shell.tsx: calls useQuery",
    ]);
  });

  it("one primitive library and no hand-written widget (react.components.2)", () => {
    expect(declared(manifests, otherPrimitives)).toEqual([]);
    expect(handWritten(sources)).toEqual([]);
  });

  it("no server function or server rendering (react.routing.10)", () => {
    expect(declared(manifests, serverFrameworks)).toEqual([]);
    expect(serverRendering(sources)).toEqual([]);
  });

  it("freshness in one file and keys from one file (react.server-state.2)", () => {
    expect(strayCacheSettings(sources)).toEqual([]);
    expect(keyNamespaces(sources.filter((f) => f.path === keyFile))).toEqual(
      [],
    );
  });

  it("no paged query to de-duplicate, no cursor in a key (react.server-state.4)", () => {
    expect(pagedQueries(sources)).toEqual([]);
  });

  it("no config and no raw server sentence in a screen (web.content.11)", () => {
    expect(screenConfig(sources)).toEqual([]);
    expect(rawServerText(sources)).toEqual([]);
  });

  it("ships no library without its reason (web.structure.9, web.parts.16, web.parts.21, web.states.19, web.states.20)", () => {
    expect(unlisted(manifests)).toEqual([]);
    expect(unlistedImport(sources)).toEqual([]);
    expect(islands(sources)).toEqual([]);
  });

  it("entry and route files only wire (web.structure.3)", () => {
    expect(
      sources.filter((f) => entryFiles.test(f.path)).length,
    ).toBeGreaterThan(10);
    expect(unwired(sources)).toEqual([]);
  });

  it("no part and no shared code loads data (web.structure.6, web.structure.7)", () => {
    expect(sources.filter((f) => shared.test(f.path)).length).toBeGreaterThan(
      20,
    );
    expect(loading(sources)).toEqual([]);
  });

  it("no document's path outside the data module (web.structure.10)", () => {
    expect(pathLiterals(sources)).toEqual([]);
  });

  it("no new hand-built twin of a part (web.parts.2)", () => {
    expect(twinCounts(sources)).toEqual(twins);
  });

  it("few, typed and closed props on a part (web.parts.7)", () => {
    expect(openProps(sources)).toEqual([]);
  });

  it("no picture drawn outside the icon registry (web.parts.10)", () => {
    expect(pictures(sources)).toEqual(
      drawings.map((path) => `${path}: an inline svg`),
    );
  });
});

describe("each check fails its plant", () => {
  it.each([
    ["a store library", stores, "zustand"],
    ["a second primitive library", otherPrimitives, "@radix-ui/react-menu"],
    ["a server framework", serverFrameworks, "@tanstack/react-start"],
  ])("%s in a manifest", (_, banned, name) => {
    expect(declared(manifest(name), banned)).toEqual([`package.json: ${name}`]);
  });

  it.each<[string, Check, string]>([
    ["an outside store", secondStore, "useSyncExternalStore(on, get);"],
    ["a hand-written menu", handWritten, 'const a = <ul role="menu" />;'],
    ["a menu in braces", handWritten, 'const a = <ul role={"menu"} />;'],
    [
      "a dialog in a ternary",
      handWritten,
      'const a = <div role={open ? "dialog" : undefined} />;',
    ],
    ["a server rendering", serverRendering, 'import "react-dom/server";'],
    ["a server function", serverRendering, "createServerFn();"],
    ["a stale time", strayCacheSettings, "useQuery({ staleTime: 1 });"],
    ["a gc time", strayCacheSettings, "useQuery({ gcTime });"],
    ["an inline key", strayCacheSettings, 'useQuery({ queryKey: ["a"] });'],
    [
      "a key as const",
      strayCacheSettings,
      'useQuery({ queryKey: ["a"] as const });',
    ],
    [
      "a key in parentheses",
      strayCacheSettings,
      'useQuery({ queryKey: (["a"]) satisfies QueryKey });',
    ],
    ["another factory", strayCacheSettings, "useQuery({ queryKey: other() });"],
    ["a shorthand key", strayCacheSettings, "useQuery({ queryKey });"],
    ["inline cache data", strayCacheSettings, 'c.setQueryData(["a"], 1);'],
    ["an infinite query", pagedQueries, "useInfiniteQuery(options);"],
    ["a cursor key", pagedQueries, "q({ queryKey: keys.page(cursor) });"],
    ["a config import", screenConfig, 'import w from "./words.json";'],
    ["a raw detail", rawServerText, "const a = <p>{error.detail}</p>;"],
    ["a raw message", rawServerText, "const a = <p>{res?.message}</p>;"],
  ])("%s", (_, check, text) => {
    expect(check(plant(text))).toHaveLength(1);
  });

  it.each([
    ["a namespace written in a key", 'const k = () => ["x", "a"];'],
    ["one written as const", 'const k = () => ["x" as const, "a"];'],
    ["a namespace declared twice", 'const a = "x";\nconst b = "x";'],
  ])("%s", (_, text) => {
    expect(keyNamespaces(plant(text, keyFile))).toHaveLength(1);
  });

  const part = "packages/core/parts/plant/plant.tsx";
  const route = "packages/standalone/src/routes/plant.tsx";

  it.each<[string, Check, string, string]>([
    [
      "a library its package does not list",
      unlistedImport,
      'import "@mui/material";',
      view,
    ],
    ["a client directive", islands, "const a = <Foo client:load />;", view],
    [
      "a long function in a route",
      unwired,
      `function f() {\n${"g();\n".repeat(13)}}`,
      route,
    ],
    ["a client call in a route", unwired, "context.client.query(q);", route],
    ["a query hook in a route", unwired, "useQuery(q);", route],
    ["markup in a route", unwired, "const a = <main />;", route],
    [
      "markup by name in an entry",
      unwired,
      'createElement("div");',
      "packages/standalone/src/main.tsx",
    ],
    [
      "a query library in a part",
      loading,
      'import "@tanstack/react-query";',
      part,
    ],
    ["a fetch in a part", loading, "fetch(url);", part],
    [
      "a query hook in shared code",
      loading,
      "useQuery(q);",
      "packages/core/formatter/plant.ts",
    ],
    ["a document's path in a view", pathLiterals, 'retry("rows.json");', view],
    ["a path under a base", pathLiterals, "get(`${base}/report.json`);", view],
    [
      "props open to any name",
      openProps,
      "type AProps = { [name: string]: string };",
      part,
    ],
    [
      "a class passed in",
      openProps,
      "type AProps = Readonly<{ className: string }>;",
      part,
    ],
    [
      "a sixth prop",
      openProps,
      "type AProps = { a: 1; b: 1; c: 1; d: 1; e: 1; f: 1 };",
      part,
    ],
    [
      "a callback with its own naming",
      openProps,
      "type AProps = { changed: () => void };",
      part,
    ],
    [
      "a change by another name",
      openProps,
      "type AProps = { onChange: () => void };",
      part,
    ],
    [
      "a change with no value",
      openProps,
      "type AProps = { onValueChange: () => void };",
      part,
    ],
    ["an inline svg", pictures, "const a = <svg />;", view],
  ])("%s", (_, check, text, at) => {
    expect(check(plant(text, at))).toHaveLength(1);
  });

  it("a library with no reason, and a reason left behind", () => {
    const at = "packages/plugin-docs/package.json";
    const text = JSON.stringify({
      dependencies: { react: "1", "@types/react": "1", "chart.js": "1" },
    });
    expect(unlisted(plant(text, at))).toEqual([
      `${at}: chart.js has no reason`,
      `${at}: @gragas/element is listed and not declared`,
    ]);
  });

  it("a raw table and a spinner in a screen", () => {
    const text =
      'const a = <table />;\nconst b = <i className="gr-spinner" />;';
    expect(twinCounts(plant(text))).toMatchObject({ table: 1, spinner: 1 });
  });
});

const BudgetsSchema = z.strictObject({
  lists: z.array(
    z.strictObject({
      list: z.string(),
      view: z.string(),
      commits: z.int().positive(),
      rows: z.int().positive(),
    }),
  ),
});

/** The live lists: each view that draws a list table over the page's rows. */
const unbudgeted = (
  files: readonly File[],
  named: readonly string[],
): string[] => {
  const lists = files
    .filter(
      (f) => /\/views\/.*\.tsx$/.test(f.path) && /<ListTable\b/.test(f.text),
    )
    .map((f) => f.path);
  return [
    ...lists
      .filter((f) => !named.includes(f))
      .map((f) => `${f} has no render budget`),
    ...named
      .filter((f) => !lists.includes(f))
      .map((f) => `${f} has a budget and draws no list`),
  ];
};

describe("react.performance.1", () => {
  const { lists } = BudgetsSchema.parse(
    JSON.parse(read("conformance/render-budgets.json").text),
  );
  const named = lists.map((l) => l.list);

  it("has a render budget for each live list", () => {
    expect(unbudgeted(sources, named)).toEqual([]);
  });

  it("fails a list with no budget, and a budget with no list", () => {
    const plant = {
      path: "packages/core/views/new/new.tsx",
      text: "<ListTable rows={rows} />",
    };
    expect(unbudgeted([...sources, plant], [...named, "gone.tsx"])).toEqual([
      `${plant.path} has no render budget`,
      "gone.tsx has a budget and draws no list",
    ]);
  });
});
