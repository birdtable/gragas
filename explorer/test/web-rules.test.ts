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
import { buildTarget } from "../build-target.ts";
import { locales } from "../packages/core/formatter/index.ts";
import {
  catalogueLanguage,
  defaultMessages,
} from "../packages/core/messages/index.ts";
import { pageHtml } from "../packages/standalone/page-plugin.ts";
import { found } from "./subject.ts";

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

const sources: File[] = found(
  under("packages").filter((f) => source.test(f) && !notShipped.test(f)),
  "shipped source under packages/",
).map(read);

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

// react.routing.11: a route file takes one page, from the public entry of the
// module its address belongs to, and the program's entries take none. The root
// route draws the shell, which is no module's page.
const views = "@gragas/core/views";
const pageOf: Readonly<Record<string, string | undefined>> = {
  "attention.tsx": `${views}/attention`,
  "changelog.tsx": `${views}/changelog`,
  "coverage.tsx": `${views}/coverage`,
  "health.tsx": `${views}/health`,
  // The bare address redirects.
  "index.tsx": undefined,
  "relations.$kind.$id.tsx": `${views}/relations`,
  "rulebooks.tsx": `${views}/rulebooks`,
  "rules.$id.tsx": `${views}/rule`,
  "rules.index.tsx": views,
  "standing.tsx": `${views}/standing`,
  "terms.tsx": `${views}/terms`,
  "tools.tsx": `${views}/tools`,
};
const mayBePage = (from: string): boolean =>
  from.startsWith(views) ||
  (from.startsWith(".") && from !== "../view-host.tsx");
const mispaged: Check = (files) =>
  files
    .filter(
      (f) => entryFiles.test(f.path) && !f.path.endsWith("routes/__root.tsx"),
    )
    .flatMap((file) => {
      const route = /\/routes\/(.+)$/.exec(file.path)?.[1];
      if (route !== undefined && !(route in pageOf))
        return [`${file.path}: a route with no module named for it`];
      const own = route === undefined ? undefined : pageOf[route];
      const taken = nodes([file], imported)
        .map((line) => line.slice(file.path.length + 2))
        // An entry takes its router and its build's names from beside it.
        .filter((from) =>
          route === undefined
            ? from.startsWith(views) || from.includes("compose")
            : mayBePage(from),
        );
      const wanted = own === undefined ? [] : [own];
      return taken.join() === wanted.join()
        ? []
        : [
            `${file.path}: takes ${taken.join(", ") || "no page"}, and its page is ${wanted.join() || "none"}`,
          ];
    });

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
const pageFiles = /^packages\/core\/views\//;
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

// web.testing.4: the config fixes the browser a picture is taken in, and no
// test takes a picture of its own, so none is taken outside it.
const takesPicture: Check = (files) =>
  nodes(files, (node) =>
    ts.isCallExpression(node) &&
    /(^|\.)screenshot$/.test(node.expression.getText())
      ? "takes a screenshot of its own"
      : undefined,
  );

describe("web.testing.4", () => {
  it("holds: no test takes a screenshot of its own", () => {
    expect(takesPicture(testFiles)).toEqual([]);
  });

  it.each(["await page.screenshot();", "await el.screenshot({ path });"])(
    "a plant is red: %s",
    (text) => {
      expect(takesPicture(plant(text, "test/a.test.ts"))).toHaveLength(1);
    },
  );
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
// shrinks: the shell's one button.
const screensOnly =
  /^packages\/(core\/views|(standalone|element|plugin-[^/]+)\/src)\//;
const twins = {
  button: 1,
  input: 0,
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
    // A floor at today's count: the sweep must still be reading the containers.
    expect(
      sources.filter((f) => /\.container\.tsx$/.test(f.path)).length,
    ).toBeGreaterThan(1);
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

  it("a route takes its own module's one page (react.routing.11)", () => {
    expect(mispaged(sources)).toEqual([]);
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

/** Each check of "the explorer holds", handed a file that breaks its rule. */
describe("a plant is red", () => {
  const part = "packages/core/parts/plant/plant.tsx";
  const screen = "packages/standalone/src/plant.tsx";
  const route = "packages/standalone/src/routes/terms.tsx";
  it.each<[string, Check, File[], number]>([
    [
      "a second store (react.client-state.1)",
      secondStore,
      plant("const x = useSyncExternalStore(subscribe, get);"),
      1,
    ],
    [
      "a hand-written widget (react.components.2)",
      handWritten,
      plant('const x = <div role="menu" />;'),
      1,
    ],
    [
      "a server framework's import and call (react.routing.10)",
      serverRendering,
      plant(
        'import { renderToString } from "react-dom/server"; createServerFn();',
      ),
      2,
    ],
    [
      "a freshness time and a key written in a view (react.server-state.2)",
      strayCacheSettings,
      plant('useQuery({ queryKey: ["terms"], staleTime: 1 });'),
      2,
    ],
    [
      "a paged query and a cursor in a key (react.server-state.4)",
      pagedQueries,
      plant("useInfiniteQuery(q); const o = { queryKey: keys.rules(cursor) };"),
      2,
    ],
    [
      "a screen that imports config (web.content.11)",
      screenConfig,
      plant('import words from "../words.json";'),
      1,
    ],
    [
      "an error's own sentence drawn (web.content.11)",
      rawServerText,
      plant("const x = <p>{error.message}</p>;"),
      1,
    ],
    [
      "an import its package does not list (web.structure.9)",
      unlistedImport,
      plant('import Vue from "vue";'),
      1,
    ],
    [
      "a client directive (web.states.19)",
      islands,
      plant("const x = <Chart client:load />;"),
      1,
    ],
    [
      "a route file that fetches and draws markup (web.structure.3)",
      unwired,
      plant('fetch("/rules"); const x = () => <div />;', route),
      2,
    ],
    [
      "a route that takes another module's page (react.routing.11)",
      mispaged,
      plant('import { Rules } from "@gragas/core/views";', route),
      1,
    ],
    [
      "a part that loads its data (web.structure.6, web.structure.7)",
      loading,
      plant('import ky from "axios"; fetch("/rules");', part),
      2,
    ],
    [
      "a document's path written in a view (web.structure.10)",
      pathLiterals,
      plant('const at = "bundle.json";'),
      1,
    ],
    [
      "a part with a class name and a sixth prop (web.parts.7)",
      openProps,
      plant(
        "type PlantProps = { a: 1; b: 1; c: 1; d: 1; e: 1; className: string };",
        part,
      ),
      1,
    ],
    [
      "an icon drawn outside the registry (web.parts.10)",
      pictures,
      plant("const x = <svg />;", screen),
      1,
    ],
  ])("%s", (_, check, files, findings) => {
    expect(check(files)).toHaveLength(findings);
  });
});

// web.layout.6: a press colours the thing pressed; it does not move or scale
// it. The stylesheets are read as text: each block of a selector with :active.
const styles: File[] = under("packages")
  .filter((f) => f.endsWith(".css"))
  .map(read);
const moving =
  /(?:^|;)\s*(transform|translate|scale|rotate|top|right|bottom|left|inset[a-z-]*|margin[a-z-]*|padding[a-z-]*|width|height)\s*:/;
const movedByAPress: Check = (files) =>
  files.flatMap((f) =>
    [
      ...f.text
        .replaceAll(/\/\*[\s\S]*?\*\//g, "")
        .matchAll(/([^{};]*:active[^{};]*)\{([^{}]*)/g),
    ].flatMap(([, selector = "", body = ""]) => {
      const property = moving.exec(body)?.[1];
      return property === undefined
        ? []
        : [`${f.path}: ${selector.trim()} sets ${property}`];
    }),
  );

describe("a press does not move the thing pressed (web.layout.6)", () => {
  it("holds in every stylesheet of the packages", () => {
    expect(styles.length).toBeGreaterThan(0);
    expect(movedByAPress(styles)).toEqual([]);
  });

  it.each([
    ["a scale", "a:active { color: red; scale: 0.98 }", "scale"],
    ["a transform", ".b:active::after{transform:scale(2)}", "transform"],
    ["a nested margin", ".b { &:active { margin-top: 1px; } }", "margin-top"],
  ])("fails its plant: %s", (_, text, property) => {
    expect(movedByAPress([{ path: "p.css", text }])).toEqual([
      expect.stringContaining(`sets ${property}`),
    ]);
  });

  it("passes a press that only colours", () => {
    const text = "a:active { color: red; border-color: blue }";
    expect(movedByAPress([{ path: "p.css", text }])).toEqual([]);
  });
});

// web.tokens.21, the builds' part: a Vite config takes its browser target from
// build-target.ts. A config that builds and names none would take Vite's own.
const viteConfig = /(^|\/)vite(\.[a-z]+)?\.config\.ts$/;
const named_ = (p: ts.ObjectLiteralElementLike): string =>
  p.name?.getText().replaceAll(/["']/g, "") ?? "";
// takesTarget says whether the node is a build that takes it.
const takesTarget = (node: ts.PropertyAssignment): boolean =>
  ts.isObjectLiteralExpression(node.initializer) &&
  node.initializer.properties.some(
    (p) =>
      named_(p) === "target" &&
      ts.isPropertyAssignment(p) &&
      p.initializer.getText() === "buildTarget",
  );
const ownTarget: Check = (files) =>
  files
    .filter((f) => viteConfig.test(f.path))
    .flatMap((file) => {
      const builds = nodes([file], (node) => {
        if (!ts.isPropertyAssignment(node) || named_(node) !== "build") {
          return undefined;
        }
        return takesTarget(node) ? "taken" : "not taken";
      });
      return builds.length > 0 && builds.every((b) => b.endsWith(": taken"))
        ? []
        : [`${file.path}: a build whose target is not build-target.ts's`];
    });

describe("every build takes the one browser target (web.tokens.21)", () => {
  it("holds in every Vite config of the packages", () => {
    expect(sources.filter((f) => viteConfig.test(f.path)).length).toBe(6);
    expect(ownTarget(sources)).toEqual([]);
  });

  it.each([
    ["its own target", 'export default { build: { target: "es2022" } };'],
    ["no target", 'export default { build: { outDir: "dist" } };'],
    ["no build key", "export default { plugins: [] };"],
    ["a quoted key", 'export default { "build": { "target": "es2020" } };'],
  ])("fails its plant: %s", (_, text) => {
    expect(ownTarget([{ path: "vite.config.ts", text }])).toHaveLength(1);
  });
});

// web.tokens.21, the type check's part: a project that compiles for the browser
// takes its library from the same target, so an API past it does not compile,
// and a config that names what tsc writes names that target too.
const libPast = (
  files: readonly Readonly<{ path: string; text: string }>[],
  target: string,
): string[] =>
  files.flatMap(({ path: file, text }) => {
    const read = z
      .object({
        config: z.object({
          compilerOptions: z
            .object({
              lib: z.array(z.string()).default([]),
              target: z.string().optional(),
            })
            .default({ lib: [] }),
        }),
      })
      .parse(ts.parseConfigFileTextToJson(file, text));
    const options = read.config.compilerOptions;
    const lib = options.lib.map((n) => n.toLowerCase());
    const faults: string[] = [];
    if (
      lib.includes("dom") &&
      !lib.every((name) => name.startsWith("dom") || name === target)
    )
      faults.push(`${file}: a browser library that is not the build target's`);
    if (options.target !== undefined && options.target.toLowerCase() !== target)
      faults.push(`${file}: a compile target that is not the build target`);
    return faults;
  });

describe("the browser's type check takes that target (web.tokens.21)", () => {
  const configs = ["", ...readdirSync(`${explorer}packages`)]
    .map((name) => (name === "" ? "" : `packages/${name}/`))
    .flatMap((folder) =>
      readdirSync(`${explorer}${folder}`)
        .filter((file) => /^tsconfig(\.[a-z]+)?\.json$/.test(file))
        .map((file) => ({
          path: `${folder}${file}`,
          text: readFileSync(`${explorer}${folder}${file}`, "utf8"),
        })),
    );

  it("holds in every config of the explorer and its packages", () => {
    expect(configs.length).toBeGreaterThan(10);
    expect(libPast(configs, buildTarget)).toEqual([]);
  });

  it("fails its plant: a later compile target", () => {
    const text = '{ "compilerOptions": { "target": "es2023" } }';
    expect(libPast([{ path: "tsconfig.json", text }], "es2022")).toHaveLength(
      1,
    );
  });

  it("fails its plant: a later library", () => {
    const text = '{ "compilerOptions": { "lib": ["es2023", "DOM"] } }';
    expect(libPast([{ path: "tsconfig.json", text }], "es2022")).toHaveLength(
      1,
    );
  });
});

// web.parts.8, one kind of value: what a view shows in code goes through the
// part that draws code, so a view holds no code element of its own.
const viewCode: Check = (files) =>
  nodes(
    files.filter((f) => /^packages\/core\/views\/.+\.tsx$/.test(f.path)),
    (node) =>
      (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) &&
      node.tagName.getText() === "code"
        ? "a view's own code element"
        : undefined,
  );

describe("a view draws code through its part (web.parts.8)", () => {
  it("holds in every view", () => {
    expect(viewCode(sources)).toEqual([]);
  });

  it.each([
    "export const A = () => <code>{value}</code>;",
    'export const A = () => <code className="x" />;',
  ])("fails its plant: %s", (text) => {
    const at = "packages/core/views/a/a.tsx";
    expect(viewCode([{ path: at, text }])).toHaveLength(1);
  });
});

// web.parts.8, the other kinds: a rule's id, a version and a digest are drawn
// by the identifier part, and a standing by the status mark. A view that puts
// one of them in the page itself is refused. A digest is refused anywhere in a
// view outside the part, a sentence's parameter too.
const bare = new Set(["id", "rule", "version", "standing"]);
const identifierParts = new Set(["Identifier", "CopyableValue"]);
const inPart = (node: ts.Node): boolean =>
  ts.isJsxAttribute(node.parent) &&
  identifierParts.has(node.parent.parent.parent.tagName.getText())
    ? true
    : !ts.isSourceFile(node.parent) && inPart(node.parent);
const viewValue: Check = (files) =>
  nodes(
    files.filter((f) =>
      /^packages\/(core\/(views|parts)|standalone\/src)\/.+\.tsx$/.test(f.path),
    ),
    (node) => {
      if (
        ts.isPropertyAccessExpression(node) &&
        /digest$/i.test(node.name.text)
      )
        return inPart(node) ? undefined : "a digest outside its part";
      if (
        !ts.isJsxExpression(node) ||
        !(ts.isJsxElement(node.parent) || ts.isJsxFragment(node.parent))
      )
        return undefined;
      const drawn = node.expression;
      return drawn !== undefined &&
        ts.isPropertyAccessExpression(drawn) &&
        bare.has(drawn.name.text)
        ? `a ${drawn.name.text} drawn bare`
        : undefined;
    },
  );

describe("a view draws each kind of value through its part (web.parts.8)", () => {
  it("holds in every view", () => {
    expect(viewValue(sources)).toEqual([]);
  });

  it.each([
    "export const A = () => <li>{rule.id}</li>;",
    "export const A = () => <Link href={h}>{item.rule}</Link>;",
    "export const A = () => <dd>{tool.version}</dd>;",
    "export const A = () => <><b /> {row.standing}</>;",
    'export const A = () => <p>{say("k", { lock: report.lock_digest })}</p>;',
  ])("fails its plant: %s", (text) => {
    const at = "packages/core/views/a/a.tsx";
    expect(viewValue([{ path: at, text }])).toHaveLength(1);
  });

  it("passes a value given to its part", () => {
    const text =
      "export const A = () => <p><Identifier value={report.lock_digest} /><a href={rule.id} /></p>;";
    const at = "packages/core/views/a/a.tsx";
    expect(viewValue([{ path: at, text }])).toEqual([]);
  });
});

// web.states.7, the data layer's part: an object's shape comes from the
// generated schemas, so the layer states none by hand.
const objectShape = new Set(["z.object", "z.strictObject", "z.looseObject"]);
const handShape: Check = (files) =>
  nodes(
    files.filter((f) => f.path.startsWith("packages/core/data/")),
    (node) =>
      ts.isCallExpression(node) && objectShape.has(node.expression.getText())
        ? "a shape written by hand"
        : undefined,
  );

describe("the data layer's shapes are generated (web.states.7)", () => {
  it("holds in every file of the layer", () => {
    expect(handShape(sources)).toEqual([]);
  });

  it.each([...objectShape])("fails its plant: %s", (call) => {
    const at = "packages/core/data/a.ts";
    const text = `export const A = ${call}({ program: z.string() });`;
    expect(handShape([{ path: at, text }])).toHaveLength(1);
  });
});

// web.content.7: the product's name is written in one module, which the
// messages and the pages' titles read. A brand literal is the name as a reader
// sees it, capitalised; the command (`gragas explorer`), package names, element
// and event names, paths and file names are identifiers, not brand literals.
// The product has no short name, tagline, theme colour or web manifest, and a
// page that writes one of its own is refused.
const productModule = "packages/core/messages/product.ts";
const namesProduct = /\bGragas\b/;
const strayName: Check = (files) =>
  files
    .filter((f) => f.path !== productModule)
    .flatMap((file) =>
      file.path.endsWith(".html")
        ? /<title>[^<]*\bGragas\b/.test(file.text)
          ? [file.path]
          : []
        : nodes([file], (node) =>
            (ts.isStringLiteralLike(node) ||
              ts.isTemplateLiteralToken(node) ||
              ts.isJsxText(node)) &&
            namesProduct.test(node.text)
              ? "the product's name written again"
              : undefined,
          ),
    );
const htmlPages: File[] = under("packages")
  .filter((f) => /\/standalone\/[a-z]+\.html$/.test(f))
  .map(read);

// What a page or a file would say of the brand beside the product module: a
// title of its own, a name or colour for the browser, a web manifest.
const ownTitle = /<title>(?!%TITLE%<\/title>)/;
const ownIdentity =
  /<meta\s[^>]*name=["'](?:theme-color|application-name|apple-mobile-web-app-title)["']|<link\s[^>]*rel=["']manifest["']/;
const strayIdentity: Check = (files) =>
  files
    .filter(
      (f) =>
        f.path.endsWith(".webmanifest") ||
        (f.path.endsWith(".html") &&
          (ownTitle.test(f.text) || ownIdentity.test(f.text))),
    )
    .map((f) => f.path);

describe("the product's name stands once (web.content.7)", () => {
  it("holds in every source and every page", () => {
    expect(htmlPages).toHaveLength(2);
    expect(strayName([...sources, ...htmlPages])).toEqual([]);
    expect(strayIdentity(htmlPages)).toEqual([]);
    expect(
      under("packages").filter((path) => path.endsWith(".webmanifest")),
    ).toEqual([]);
  });

  it.each([
    ["a.html", "<title>Explorer</title>"],
    [
      "a.html",
      `<meta name="theme-color" content="${["#", "000"].join("")}" />`,
    ],
    ["a.html", '<meta name="application-name" content="x" />'],
    ["a.html", '<link rel="manifest" href="m.json" />'],
    ["a.webmanifest", "{}"],
  ])("refuses an identity of its own in %s: %s", (path, text) => {
    expect(strayIdentity([{ path, text }])).toEqual([path]);
  });

  it.each([
    ["a.ts", 'export const a = "Gragas explorer";'],
    ["a.ts", "export const a = `${v} · Gragas explorer`;"],
    ["a.tsx", "export const A = () => <p>Gragas</p>;"],
    ["a.html", "<title>Gragas explorer</title>"],
  ])("fails its plant in %s: %s", (path, text) => {
    expect(strayName([{ path, text }])).toHaveLength(1);
  });
});

// web.content.3 and web.content.9: a plural is picked by the one function, and
// a line of several parts is one message that takes them as parameters.
const pluralModule = "packages/core/messages/plural.ts";
const saying = (node: ts.Node): boolean =>
  ts.isCallExpression(node) &&
  ts.isIdentifier(node.expression) &&
  /^(say|msg)$/.test(node.expression.text);
const holds = (node: ts.Node, found: (n: ts.Node) => boolean): boolean =>
  found(node) ||
  (ts.forEachChild(node, (child) => holds(child, found) || undefined) ?? false);
const againstOne = (node: ts.Node): boolean =>
  ts.isBinaryExpression(node) &&
  /^(===|!==|==|!=|>|<=)$/.test(node.operatorToken.getText()) &&
  [node.left, node.right].some(
    (side) => ts.isNumericLiteral(side) && side.text === "1",
  );
// A string that holds a letter, or a message: not a "/" or an empty string.
const words = (node: ts.Node): boolean =>
  ((ts.isStringLiteralLike(node) || ts.isTemplateLiteralToken(node)) &&
    /\p{L}/u.test(node.text)) ||
  saying(node);
const handPlural: Check = (files) =>
  nodes(
    files.filter((f) => f.path !== pluralModule),
    (node) => {
      if (
        ts.isConditionalExpression(node) &&
        holds(node.condition, againstOne) &&
        [node.whenTrue, node.whenFalse].some((branch) => holds(branch, words))
      )
        return "a plural picked by hand";
      return ts.isPropertyAccessExpression(node) &&
        node.name.text === "PluralRules"
        ? "a second plural function"
        : undefined;
    },
  );
// Text a component would set beside a message: anything but white space.
const loose = (child: ts.JsxChild): boolean =>
  (ts.isJsxText(child) && /\S/.test(child.text)) ||
  (ts.isJsxExpression(child) &&
    child.expression !== undefined &&
    ts.isStringLiteralLike(child.expression) &&
    /\S/.test(child.expression.text));
const spliced: Check = (files) =>
  nodes(files, (node) => {
    if (
      (ts.isTemplateExpression(node) &&
        node.templateSpans.some((s) => holds(s.expression, saying))) ||
      (ts.isBinaryExpression(node) &&
        node.operatorToken.kind === ts.SyntaxKind.PlusToken &&
        (saying(node.left) || saying(node.right)))
    )
      return "a message glued into a string";
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      node.expression.name.text === "join" &&
      holds(node.expression.expression, saying)
    )
      return "messages joined by hand";
    return (ts.isJsxElement(node) || ts.isJsxFragment(node)) &&
      node.children.some(
        (c) =>
          ts.isJsxExpression(c) &&
          c.expression !== undefined &&
          saying(c.expression),
      ) &&
      node.children.some(loose)
      ? "text set beside a message"
      : undefined;
  });

describe("plurals and sentences (web.content.3, web.content.9)", () => {
  it("holds in every source", () => {
    expect(handPlural(sources)).toEqual([]);
    expect(spliced(sources)).toEqual([]);
  });

  it.each([
    'const a = n === 1 ? "rule" : "rules";',
    'const a = `${n} rule${n !== 1 ? "s" : ""}`;',
    'const a = n > 1 ? say("rules") : say("rule");',
    "const a = new Intl.PluralRules(locale);",
  ])("refuses a plural by hand: %s", (text) => {
    expect(handPlural([{ path: "a.ts", text }])).not.toEqual([]);
  });

  it.each([
    'const a = `${say("part.copy")} ${value}`;',
    'const a = say("x") + value;',
    'const a = [say("x"), say("y")].join(", ");',
    'const A = () => <p>{say("x")}: {value}</p>;',
    'const A = () => <p>{say("x")}{". "}{say("y")}</p>;',
  ])("refuses a spliced sentence: %s", (text) => {
    expect(spliced([{ path: "a.tsx", text }])).toHaveLength(1);
  });

  it("takes a count against one that picks no words, and parts set apart", () => {
    const text =
      'const a = n > 1 && ok; const b = n < 1 ? say("now") : say("ago", { n }); const A = () => <p>{say("x")} <b>{value}</b></p>;';
    expect(handPlural([{ path: "a.tsx", text }])).toEqual([]);
    expect(spliced([{ path: "a.tsx", text }])).toEqual([]);
  });
});

// web.content.6: the locale is written in the formatter's boot and the words'
// language beside the words, the two agree, a page takes its language and
// direction from the locale, and every letter the product says is of a
// script its fonts name a family for. The one script in use is Latin.
const localeMakers =
  /^(createSay|createMessages|createFormatter|Intl\.[A-Za-z]+)$/;
const localeByHand: Check = (files) =>
  nodes(
    files.filter((f) => !f.path.startsWith("packages/core/formatter/")),
    (node) =>
      (ts.isCallExpression(node) || ts.isNewExpression(node)) &&
      localeMakers.test(node.expression.getText()) &&
      node.arguments?.[0] !== undefined &&
      holds(node.arguments[0], ts.isStringLiteralLike)
        ? "a locale written again"
        : undefined,
  );
const otherScript = /(?!\p{Script=Latin})\p{L}/u;

describe("one locale (web.content.6)", () => {
  it("is written in the boot alone", () => {
    expect(localeByHand(sources)).toEqual([]);
  });

  it("is of the language the words are written in", () => {
    expect(locales.map((locale) => new Intl.Locale(locale).language)).toEqual(
      locales.map(() => catalogueLanguage),
    );
  });

  it("gives a page its language and direction", () => {
    for (const page of htmlPages) {
      expect(page.text).toContain('<html lang="%LANG%" dir="%DIR%">');
      expect(pageHtml(page.text)).toContain('<html lang="en-GB" dir="ltr">');
    }
  });

  it("says nothing in a script without a family", () => {
    expect(JSON.stringify(defaultMessages)).not.toMatch(otherScript);
  });

  it.each([
    'const say = createSay("en");',
    'const format = createFormatter({ locale: "en-US" });',
    'const n = new Intl.NumberFormat("de").format(1);',
  ])("refuses a locale by hand: %s", (text) => {
    expect(localeByHand([{ path: "a.ts", text }])).toHaveLength(1);
  });

  it("refuses a letter of another script", () => {
    expect("Regel: правило").toMatch(otherScript);
    expect("a naïve café, {count} ≤ 3").not.toMatch(otherScript);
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

  const tools = "packages/standalone/src/routes/tools.tsx";
  it.each<[string, Check, string, string]>([
    [
      "a route with another module's page",
      mispaged,
      'import { x } from "@gragas/core/views/terms";',
      tools,
    ],
    [
      "a route with a second page",
      mispaged,
      'import { a } from "@gragas/core/views/tools";\nimport { b } from "../here/here.container.tsx";',
      tools,
    ],
    ["a route with no page", mispaged, "export const a = 1;", tools],
    ["a route no module is named for", mispaged, "export const a = 1;", route],
    [
      "a page in the program's entry",
      mispaged,
      'import { x } from "@gragas/core/views/terms";',
      "packages/standalone/src/main.tsx",
    ],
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
      rendered: z.int().positive(),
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

// A page is a view's folder in core; its stories are the states a reader can
// meet. No page has a NoPermission story: the explorer
// signs nobody in, and the rows that ask for one say so.
const pages = (files: readonly File[]): string[] => [
  ...new Set(
    files.flatMap((f) => {
      const found = /^packages\/core\/views\/[a-z-]+\/[a-z.-]+\.tsx$/.exec(
        f.path,
      );
      return found === null ? [] : [f.path.slice(0, f.path.lastIndexOf("/"))];
    }),
  ),
];

const unstoried: Check = (files) =>
  pages(files).flatMap((folder) => {
    const stories = files.filter(
      (f) => f.path.startsWith(`${folder}/`) && f.path.endsWith(".stories.tsx"),
    );
    return ["Default", "Loading", "Empty", "Error", "Phone390"]
      .filter(
        (name) =>
          !stories.some((f) =>
            new RegExp(`^export const ${name}:`, "m").test(f.text),
          ),
      )
      .map((name) => `${folder} has no ${name} story`);
  });

describe("web.testing.8, react.testing.4", () => {
  const all = under("packages")
    .filter((f) => f.endsWith(".tsx"))
    .map(read);

  it("holds", () => {
    expect(pages(all)).toHaveLength(11);
    expect(unstoried(all)).toEqual([]);
  });

  it.each([
    ["a page with no story file", plant("", "packages/core/views/new/new.tsx")],
    [
      "a first story named Ready",
      [
        ...plant("", "packages/core/views/new/new.tsx"),
        ...plant(
          ["Ready", "Loading", "Empty", "Error", "Phone390"]
            .map((n) => `export const ${n}: S = {};`)
            .join("\n"),
          "packages/core/views/new/new.stories.tsx",
        ),
      ],
    ],
  ])("a plant is red: %s", (_, files) => {
    expect(unstoried(files)).not.toEqual([]);
  });
});

// web.accessibility.10, web.accessibility.13: the two sweeps draw every page.
// The views come by test/view-stories.ts; the here page is named by each sweep.
const sweeps = ["announced", "keyboard-work"].map(
  (name) => `packages/core/views/${name}.test.tsx`,
);
const list = "packages/core/test/view-stories.ts";

const unswept: Check = (files) => {
  const text = (path: string): string =>
    files.find((f) => f.path === path)?.text ?? "";
  return [
    ...pages(files)
      .filter((folder) => folder.startsWith("packages/core/"))
      .map((folder) => folder.slice("packages/core".length))
      .filter((view) => !text(list).includes(`"..${view}/`))
      .map((view) => `${list} lists no story of ${view}`),
    ...sweeps.flatMap((sweep) =>
      ["test/view-stories.ts"]
        .filter((from) => !text(sweep).includes(from))
        .map((from) => `${sweep} does not draw ${from}`),
    ),
  ];
};

describe("web.accessibility.10, web.accessibility.13: every page is swept", () => {
  const all = [
    ...under("packages").filter((f) => f.endsWith(".tsx")),
    list,
  ].map(read);

  it("holds", () => {
    expect(unswept(all)).toEqual([]);
  });

  it.each([
    ["a new view", [...all, ...plant("", "packages/core/views/new/new.tsx")]],
    [
      "a sweep list with one sweep gone",
      all.filter((f) => f.path !== sweeps[0]),
    ],
  ])("a plant is red: %s", (_, files) => {
    expect(unswept(files)).not.toEqual([]);
  });
});

// web.cycle.7, the sleeps only: a browser test makes no promise that a clock
// resolves. The waits that are one by right are listed, each with its reason.
const tested = /^(browser\/|packages\/[^/]+\/test\/)|\.test\.tsx?$/;

const browserTests = (): File[] =>
  found(
    [...under("browser"), ...under("packages")].filter(
      (f) => source.test(f) && tested.test(f),
    ),
    "browser tests",
  ).map(read);

/** A call that sets a clock: any setTimeout, or one handed the resolver. */
function timed(call: ts.CallExpression, resolver: string): boolean {
  const callee = call.expression.getText();
  if (/(^|\.)setTimeout$/.test(callee)) return true;
  const [first] = call.arguments;
  return call.arguments.length > 1 && first?.getText() === resolver;
}

const sleeps: Check = (files) =>
  nodes(files, (node) => {
    if (ts.isCallExpression(node)) {
      return /(^|\.)(waitForTimeout|sleep)$/.test(node.expression.getText())
        ? "a sleep"
        : undefined;
    }
    if (!ts.isNewExpression(node) || node.expression.getText() !== "Promise") {
      return undefined;
    }
    const [run] = node.arguments ?? [];
    if (run === undefined || !ts.isFunctionLike(run)) return undefined;
    const resolver = run.parameters[0]?.name.getText() ?? "";
    const within = (at: ts.Node): boolean =>
      (ts.isCallExpression(at) && timed(at, resolver)) ||
      (ts.forEachChild(at, (child) => within(child) || undefined) ?? false);
    return within(run) ? "a sleep" : undefined;
  });

/** Each wait a clock ends, one line an occurrence, and why it stays. */
const waits = [
  // A test that says a handler did not run waits a fixed time, in one helper:
  // no condition says that something did not happen.
  "browser/markup.test.ts: a sleep",
  // WebKit scrolls to a focused element after focus() returns. A test that says
  // nothing scrolled lets that moment pass, in one helper: no condition says that
  // something did not happen.
  "packages/core/test/focus-scroll.ts: a sleep",
  // The browser's own limit on history writes is a count in ten real seconds:
  // nothing on the page says when it has room again.
  "packages/core/test/history-limit.ts: a sleep",
];

describe("web.cycle.7: a browser test waits on no clock", () => {
  it("in any of them, but for the listed waits", () => {
    expect(sleeps(browserTests()).sort()).toEqual(waits);
  });

  it.each([
    ["a promise a timer resolves", "new Promise((r) => setTimeout(r, 100));"],
    ["a page's timer", "new Promise((r) => { page.setTimeout(r, 5); });"],
    ["a timer kept by another name", "new Promise((done) => real(done, 10));"],
    ["a runner's fixed wait", "await page.waitForTimeout(50);"],
  ])("plant: %s is refused", (_, text) => {
    expect(sleeps(plant(text))).toHaveLength(1);
  });

  it("plant: a timer in a component under test is no sleep", () => {
    expect(sleeps(plant("setTimeout(() => show(true), 300);"))).toEqual([]);
    expect(
      sleeps(plant("new Promise((r) => requestAnimationFrame(r));")),
    ).toEqual([]);
  });
});
