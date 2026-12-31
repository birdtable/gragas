// The shell in a real browser, both engines: the dev build's own
// router, chrome and the core's block reader (documentBlocks, the page's one
// reader), with the fixture release the Go side ships
// inlined as script blocks by this harness. Keys go through the keyboard.
// Holds web.states.14, with the filter links of attention-journey.test.tsx and
// changelog-journey.test.tsx.
import { fixtureDocuments, rowsOf } from "../../core/test/rows.ts";
import {
  documentBlocks,
  type DataSource,
  RowsDocument,
  unstampedProgram,
} from "@gragas/core";
import { page, userEvent } from "vitest/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import type { AppRouter } from "../src/router.tsx";
import { mount, unmount } from "./app.tsx";
import { viewTitles } from "../src/views.ts";
import { say } from "../src/say.ts";

const blocks: HTMLScriptElement[] = [];

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

function open(hash: string, rows = rowsOf()): AppRouter {
  for (const { file, text } of fixtureDocuments(rows)) inline(file, text);
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  return mount({ source });
}

afterEach(() => {
  unmount();
  for (const b of blocks.splice(0)) b.remove();
  window.location.hash = "";
});

const heading = (): string | null =>
  document.querySelector("main h1")?.textContent ?? null;
const titleOf = (key: keyof typeof viewTitles): string => say(viewTitles[key]);

async function seen(text: string): Promise<void> {
  await expect.poll(heading).toBe(text);
}

const nav = [
  ["rules", "/rules"],
  ["rulebooks", "/rulebooks"],
  ["tools", "/tools"],
  ["coverage", "/coverage"],
  ["standing", "/standing"],
  ["health", "/health"],
  ["changelog", "/changelog"],
  ["terms", "/terms"],
  ["attention", "/attention"],
] as const;

describe("navigation by keyboard", () => {
  test("the bare address lands on the rules table", async () => {
    open("");
    await seen(titleOf("rules"));
    expect(window.location.hash).toBe("#/rules");
  });

  test("every listed view opens with Enter, takes focus on its heading and sets the title", async () => {
    open("#/rules");
    await seen(titleOf("rules"));
    for (const [id, path] of nav.slice(1)) {
      const link = document.querySelector<HTMLAnchorElement>(
        `nav a[href$="#${path}"]`,
      );
      expect(link === null ? `no link for ${id}` : "linked").toBe("linked");
      link?.focus();
      await userEvent.keyboard("{Enter}");
      await seen(titleOf(id));
      expect(window.location.hash).toBe(`#${path}`);
      await expect.poll(() => document.activeElement?.tagName).toBe("H1");
      expect(document.title).toBe(say("shell.title", { view: titleOf(id) }));
    }
  });

  test("the rule and relations addresses open their pages", async () => {
    open("#/relations/rule/go.errors.1");
    await seen(titleOf("relations"));
    await expect
      .poll(
        () =>
          document.querySelector("[data-part='relations-center']")?.textContent,
      )
      .toBe("Around rule go.errors.1");
  });
});

describe("addresses", () => {
  test("an id no rule has is the not-found page", async () => {
    open("#/rules/no.such.rule");
    await seen(say("shell.not-found.heading"));
    expect(heading()).toBe(say("shell.not-found.heading"));
  });

  test("an unknown route is the not-found page", async () => {
    open("#/nowhere");
    await seen(say("shell.not-found.heading"));
    expect(document.title).toBe(
      say("shell.title", { view: say("shell.not-found.heading") }),
    );
  });

  test("a search key the route does not name shows the error view", async () => {
    open("#/rules?bogus=1");
    await seen(say("part.error.heading"));
    expect(document.querySelector("main")?.textContent).toContain(
      say("shell.error.search"),
    );
  });

  test("a search key the route names is accepted", async () => {
    open("#/rules?q=go");
    await seen(titleOf("rules"));
    expect(window.location.hash).toBe("#/rules?q=go");
  });
});

describe("the chrome", () => {
  test("the footer names the rulebook and the engine", async () => {
    open("#/rules");
    await seen(titleOf("rules"));
    expect(document.querySelector("footer")?.textContent).toBe(
      say("shell.footer", { rulebook: "1.2.0", engine: unstampedProgram }),
    );
  });

  test("an unreleased rulebook is marked on every route; a released one on none", async () => {
    open("#/rules");
    await seen(titleOf("rules"));
    expect(document.body.textContent).not.toContain(say("shell.unreleased"));
    unmount();
    for (const b of blocks.splice(0)) b.remove();

    const router = open("#/rules", { ...rowsOf(), released: false });
    for (const [id, path] of nav) {
      await router.navigate({ to: path });
      await seen(titleOf(id));
      expect(
        `${id}: ${document.body.textContent.includes(say("shell.unreleased"))}`,
      ).toBe(`${id}: true`);
    }
  });
});

describe("the rules view in the shell", () => {
  const count = (): string | null =>
    document.querySelector("[data-part='rules-count']")?.textContent ?? null;
  const total = say("rules.shown", { shown: "15", total: "15" });
  const musts = say("rules.shown", { shown: "6", total: "15" });

  test("a filter in the address narrows the table and reads its own count", async () => {
    open("#/rules?strength=must");
    await seen(titleOf("rules"));
    await expect.poll(count).toBe(musts);
    expect(document.querySelectorAll("tbody tr")).toHaveLength(6);
    expect(window.location.hash).toBe("#/rules?strength=must");
  });

  test("removing a filter chip writes the address and widens the table", async () => {
    open("#/rules?strength=must");
    await expect.poll(count).toBe(musts);
    const remove = document.querySelector<HTMLButtonElement>(
      `button[aria-label="${say("part.filter.remove", { name: say("rules.facet.strength") })}"]`,
    );
    expect(remove === null ? "no remove button" : "found").toBe("found");
    remove?.focus();
    await userEvent.keyboard("{Enter}");
    await expect.poll(count).toBe(total);
    expect(window.location.hash).toBe("#/rules");
  });

  test("clear-all empties the address's search", async () => {
    open("#/rules?strength=must&part=go");
    await seen(titleOf("rules"));
    const clear = [...document.querySelectorAll("button")].find(
      (b) => b.textContent === say("part.filters.clear"),
    );
    expect(clear === undefined ? "no clear button" : "found").toBe("found");
    clear?.focus();
    await userEvent.keyboard("{Enter}");
    await expect.poll(count).toBe(total);
    expect(window.location.hash).toBe("#/rules");
  });

  test("the search acts as it is typed, counts its matches, survives a reload and clears", async () => {
    const rows = (): number => document.querySelectorAll("tbody tr").length;
    open("#/rules");
    await expect.poll(count).toBe(total);
    const box = document.querySelector<HTMLInputElement>("#gr-rules-q");
    box?.focus();
    await userEvent.keyboard("go.errors");
    await expect.poll(() => window.location.hash).toBe("#/rules?q=go.errors");
    expect(document.activeElement).toBe(box);
    await expect.poll(rows).toBeLessThan(15);
    const found = rows();
    expect(found).toBeGreaterThan(0);
    const said = say("rules.shown", { shown: String(found), total: "15" });
    expect(count()).toBe(said);
    unmount();
    for (const b of blocks.splice(0)) b.remove();
    open("#/rules?q=go.errors");
    await expect.poll(count).toBe(said);
    expect(document.querySelector<HTMLInputElement>("#gr-rules-q")?.value).toBe(
      "go.errors",
    );
    const clear = [...document.querySelectorAll("button")].find(
      (b) => b.textContent === say("part.filters.clear"),
    );
    clear?.focus();
    await userEvent.keyboard("{Enter}");
    await expect.poll(count).toBe(total);
    expect(window.location.hash).toBe("#/rules");
  });

  test("a rule's id opens its page", async () => {
    open("#/rules");
    await expect.poll(count).toBe(total);
    const link = document.querySelector<HTMLAnchorElement>(
      "tbody a[href$='#/rules/go.errors.1']",
    );
    expect(link === null ? "no link" : "found").toBe("found");
    link?.focus();
    await userEvent.keyboard("{Enter}");
    await seen(titleOf("rule"));
    expect(window.location.hash).toBe("#/rules/go.errors.1");
  });
});

describe("the tools view", () => {
  const press = async (label: string): Promise<void> => {
    await expect
      .poll(() =>
        [...document.querySelectorAll("main button")].some(
          (b) => b.textContent === label,
        ),
      )
      .toBe(true);
    const button = [
      ...document.querySelectorAll<HTMLButtonElement>("main button"),
    ].find((b) => b.textContent === label);
    button?.focus();
    await userEvent.keyboard("{Enter}");
  };

  test("the page draws the tools of the release under its heading", async () => {
    open("#/tools");
    await seen(titleOf("tools"));
    await expect
      .poll(
        () =>
          document.querySelectorAll("[data-region='tools'] tbody tr").length,
      )
      .toBeGreaterThan(0);
  });

  test("grouping by kind is written to the address and read back from it", async () => {
    open("#/tools");
    await seen(titleOf("tools"));
    await press(say("tools.group.kind"));
    await expect.poll(() => window.location.hash).toContain("group=kind");
    await expect
      .poll(
        () =>
          document
            .querySelector("[data-region='groups']")
            ?.getAttribute("data-group-by") ??
          document
            .querySelector("[data-region='group']")
            ?.getAttribute("data-group"),
      )
      .not.toBeNull();
  });

  test("an address that names a tool opens its panel, and a key nobody knows is refused", async () => {
    open("#/tools?group=kind");
    await seen(titleOf("tools"));
    expect(document.querySelector("[aria-pressed='true']")?.textContent).toBe(
      say("tools.group.kind"),
    );
    unmount();
    for (const b of blocks.splice(0)) b.remove();
    open("#/tools?bogus=1");
    await seen(say("part.error.heading"));
  });
});

describe("the tools view's filter", () => {
  beforeAll(async () => {
    await page.viewport(1024, 800);
  });
  afterAll(async () => {
    await page.viewport(414, 896);
  });
  const matching = (): string =>
    document.querySelector("[data-region='matching']")?.textContent ?? "";
  const toggle = (): HTMLButtonElement | null =>
    document.querySelector<HTMLButtonElement>(
      `[aria-label="${say("tools.filter.kind")}"] button`,
    );

  test("acts at once, counts its matches, survives a reload and clears", async () => {
    open("#/tools");
    await seen(titleOf("tools"));
    await expect.poll(() => toggle() !== null).toBe(true);
    const all = matching();
    toggle()?.focus();
    await userEvent.keyboard("{Enter}");
    await expect.poll(() => window.location.hash).toContain("kind=");
    await expect.poll(matching).not.toBe(all);
    const said = matching();
    const address = window.location.hash;
    unmount();
    for (const b of blocks.splice(0)) b.remove();
    open(address);
    await expect.poll(matching).toBe(said);
    const clear = [...document.querySelectorAll("button")].find(
      (b) => b.textContent === say("part.filters.clear"),
    );
    clear?.focus();
    await userEvent.keyboard("{Enter}");
    await expect.poll(matching).toBe(all);
    expect(window.location.hash).toBe("#/tools");
  });
});

describe("the standing view", () => {
  // From the compact token up, where the filters sit in the page rather than
  // behind the sheet's button.
  beforeAll(async () => {
    await page.viewport(1024, 800);
  });
  afterAll(async () => {
    await page.viewport(414, 896);
  });
  const toggle = (label: string): HTMLButtonElement | undefined =>
    [...document.querySelectorAll<HTMLButtonElement>("main button")].find(
      (b) => b.textContent === label,
    );
  const pressKey = async (label: string): Promise<void> => {
    await expect.poll(() => toggle(label) !== undefined).toBe(true);
    toggle(label)?.focus();
    await userEvent.keyboard("{Enter}");
  };

  test("draws a bar for each part of the release", async () => {
    open("#/standing");
    await seen(titleOf("standing"));
    await expect
      .poll(() => document.querySelectorAll("[data-region='group']").length)
      .toBe(3);
  });

  test("a filter is applied and cleared by keyboard, and survives a reload", async () => {
    open("#/standing");
    await seen(titleOf("standing"));
    const total = (): string =>
      document.querySelector("[data-region='chain'] [data-part='tile']")
        ?.textContent ?? "";
    await expect.poll(total).not.toBe("");
    const all = total();
    await pressKey("go");
    await expect.poll(() => window.location.hash).toContain("part=go");
    await expect
      .poll(() => document.querySelectorAll("[data-region='group']").length)
      .toBe(1);
    expect(total()).not.toBe(all);
    const said = total();
    const address = window.location.hash;
    unmount();
    for (const b of blocks.splice(0)) b.remove();
    open(address);
    await seen(titleOf("standing"));
    await expect
      .poll(() => document.querySelectorAll("[data-region='group']").length)
      .toBe(1);
    expect(total()).toBe(said);
    await pressKey("go");
    await expect.poll(() => window.location.hash).not.toContain("part=");
    await expect
      .poll(() => document.querySelectorAll("[data-region='group']").length)
      .toBe(3);
  });

  test("a key nobody knows is refused", async () => {
    open("#/standing?bogus=1");
    await seen(say("part.error.heading"));
    expect(heading()).toBe(say("part.error.heading"));
  });
});

// The filter sheet at phone width (web.states.13): opening it puts
// `sheet=filters` on the address, a filter set in it is written there, and the
// browser's own Back, or Close, closes it on the same view with the filter kept.
describe("the filter sheet at 390 pixels", () => {
  // The sheet has no exit animation, yet Base UI waits a frame before it
  // unmounts, and WebKit can hold that frame past the poll: close at once.
  beforeAll(() => {
    Reflect.set(globalThis, "BASE_UI_ANIMATIONS_DISABLED", true);
  });
  afterAll(async () => {
    Reflect.deleteProperty(globalThis, "BASE_UI_ANIMATIONS_DISABLED");
    await page.viewport(414, 896);
    delete document.documentElement.dataset["theme"];
  });
  const sheet = (): Element | null =>
    document.querySelector("[data-part='filter-sheet'][data-region='sheet']");
  const hash = (): string => decodeURIComponent(window.location.hash);
  async function press(button: Element | null | undefined): Promise<void> {
    expect(button instanceof HTMLButtonElement).toBe(true);
    if (button instanceof HTMLButtonElement) button.focus();
    await userEvent.keyboard("{Enter}");
  }
  async function opened(
    view: "rules" | "tools" | "standing",
    hashed: string,
    theme: string,
  ): Promise<void> {
    await page.viewport(390, 800);
    document.documentElement.dataset["theme"] = theme;
    open(hashed);
    await seen(titleOf(view));
    await press(
      document.querySelector(
        "[data-part='filter-sheet'] > [data-region='trigger']",
      ),
    );
    await expect.poll(sheet).not.toBeNull();
  }
  // The first unpressed toggle in the sheet's group named `label`.
  const toggleIn = (label: string): Element | null | undefined =>
    sheet()
      ?.querySelector(`[role='group'][aria-label='${label}']`)
      ?.querySelector("button[aria-pressed='false']");

  for (const theme of ["light", "dark"]) {
    test(`rules in ${theme}: Back closes the sheet and keeps the filter`, async () => {
      await opened("rules", "#/rules?strength=must", theme);
      expect(hash()).toBe("#/rules?strength=must&sheet=filters");
      window.history.back();
      await expect.poll(sheet).toBeNull();
      await expect.poll(hash).toBe("#/rules?strength=must");
      expect(heading()).toBe(titleOf("rules"));
    });

    test(`tools in ${theme}: a filter set in the sheet stays after Back`, async () => {
      await opened("tools", "#/tools", theme);
      await press(toggleIn(say("tools.filter.kind")));
      await expect.poll(hash).toMatch(/^#\/tools\?kind=[^&]+&sheet=filters$/);
      const kind = /kind=[^&]+/.exec(hash())?.[0] ?? "no kind";
      window.history.back();
      await expect.poll(sheet).toBeNull();
      await expect.poll(hash).toBe(`#/tools?${kind}`);
      expect(heading()).toBe(titleOf("tools"));
    });

    test(`standing in ${theme}: Close goes Back in place and keeps the filter`, async () => {
      await opened("standing", "#/standing", theme);
      await press(toggleIn(say("standing.filter.part")));
      await expect
        .poll(hash)
        .toMatch(/^#\/standing\?part=[^&]+&sheet=filters$/);
      const part = /part=[^&]+/.exec(hash())?.[0] ?? "no part";
      await press(
        [...(sheet()?.querySelectorAll("button") ?? [])].find(
          (b) => b.textContent === say("part.close"),
        ),
      );
      await expect.poll(sheet).toBeNull();
      await expect.poll(hash).toBe(`#/standing?${part}`);
      expect(heading()).toBe(titleOf("standing"));
    });
  }
});

describe("a rule of a later rulebook", () => {
  const id = "second:go.server.1";
  // the fixture's first Go rule, written as a later rulebook's is
  const several = (): ReturnType<typeof rowsOf> =>
    RowsDocument.parse(
      JSON.parse(
        JSON.stringify(rowsOf()).replaceAll('"go.errors.1"', `"${id}"`),
      ),
    );
  const shownId = (): string | null =>
    document.querySelector("[data-part='rule-id']")?.textContent ?? null;
  const address = (): string => decodeURIComponent(window.location.hash);
  const reload = (): void => {
    const hash = window.location.hash;
    unmount();
    for (const b of blocks.splice(0)) b.remove();
    open(hash, several());
  };

  test("its page opens from the list, and reload and back keep the addresses", async () => {
    open("#/rules", several());
    await seen(titleOf("rules"));
    const link = (): HTMLAnchorElement | null =>
      document.querySelector("tbody a[href*='server']");
    await expect.poll(link).not.toBeNull();
    link()?.click();
    await expect.poll(shownId).toBe(id);
    expect(address()).toBe(`#/rules/${id}`);
    reload();
    await expect.poll(shownId).toBe(id);
    window.history.back();
    await expect.poll(address).toBe("#/rules");
  });

  test("its relations address opens, before and after a reload", async () => {
    const center = (): string | null =>
      document.querySelector("[data-part='relations-center']")?.textContent ??
      null;
    open(`#/relations/rule/${encodeURIComponent(id)}`, several());
    await expect.poll(center).toBe(`Around rule ${id}`);
    reload();
    await expect.poll(center).toBe(`Around rule ${id}`);
  });
});
