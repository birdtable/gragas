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
});
