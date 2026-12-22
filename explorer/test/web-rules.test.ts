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
    react,
    "react-dom": react,
    "use-sync-external-store": "a dependency of the framework's older hosts",
    zod,
  },
  "packages/plugin-docs/package.json": {
    "@gragas/element": "the views it embeds",
    react,
  },
  "packages/plugin-portal/package.json": {
    "@gragas/element": "the views it embeds",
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
const built = /((\.config|-plugin)\.ts|\/fixtures\/.*)$/;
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
      dependencies: { react: "1", "chart.js": "1" },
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
