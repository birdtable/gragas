// The config proof for every story (web.testing.11, web.testing.14): each is drawn under
// canary tokens, where every colour and face that shows must be the canary's,
// and under a pseudo-locale, where every word that shows must be a message's,
// marked, or one the story's own data holds.
/** Sets every colour and type token to a canary value. */
export function brand(): void {
  const names = new Set<string>();
  const walk = (rules: CSSRuleList): void => {
    for (const rule of rules) {
      if (rule instanceof CSSStyleRule) {
        for (const name of rule.style) {
          if (
            /^--gr-(control|focus|font|ground|mark|observation|shadow|standing|text)-/.test(
              name,
            )
          )
            names.add(name);
        }
      }
      if (rule instanceof CSSGroupingRule) walk(rule.cssRules);
    }
  };
  for (const sheet of document.styleSheets) walk(sheet.cssRules);
  for (const name of names) {
    document.documentElement.style.setProperty(
      name,
      name.startsWith("--gr-font-") ? "canary" : "fuchsia",
    );
  }
}

/** A named colour as this engine writes it in a computed style, asked of the
 * engine so that no file holds a colour literal (web.tokens). */
export function computed(colour: string): string {
  const probe = document.createElement("span");
  probe.style.color = colour;
  document.body.append(probe);
  const written = getComputedStyle(probe).color;
  probe.remove();
  return written;
}

/** Whether an element takes any room on the page. */
function visible(el: Element): boolean {
  const box = el.getBoundingClientRect();
  return box.width > 1 && box.height > 1;
}

/** Every colour and face on the page that the canary tokens did not give. */
export function fixed(): string[] {
  const canary = computed("fuchsia");
  const clear = computed("transparent");
  const still = document.createElement("style");
  still.textContent = "* { transition: none !important; }";
  document.head.append(still);
  brand();
  // A face is inherited from the host's page, which the harness does not set.
  document.body.style.fontFamily = "canary";
  const found = new Set<string>();
  for (const el of document.body.querySelectorAll("*")) {
    // What is kept out of sight keeps the browser's own look.
    if (!visible(el)) continue;
    const s = getComputedStyle(el);
    const seen: [string, string][] = [
      ["color", s.color],
      ["background", s.backgroundColor],
      ["face", s.fontFamily],
    ];
    if (s.borderTopStyle !== "none" && s.borderTopWidth !== "0px") {
      seen.push(["border", s.borderTopColor]);
    }
    if (el instanceof SVGGeometryElement && !(el instanceof SVGLineElement))
      seen.push(["fill", s.fill]);
    for (const [what, value] of seen) {
      if (value === canary || value === clear || value === "canary") continue;
      if (value === "none") continue;
      // A part may mix a token's colour with nothing, as a backdrop does.
      if (/^color\(srgb 1 0 1( \/ [\d.]+)?\)$/.test(value)) continue;
      found.add(
        `${el.tagName.toLowerCase()}.${el.getAttribute("class") ?? ""} ${what} ${value}`,
      );
    }
  }
  document.documentElement.removeAttribute("style");
  document.body.style.removeProperty("font-family");
  still.remove();
  return [...found];
}

/** The strings an args object holds; its keys and a region's state are not words. */
function strings(value: unknown): string[] {
  if (typeof value === "string") return [value];
  if (typeof value !== "object" || value === null) return [];
  return Object.entries(value).flatMap(([key, held]) =>
    key === "state" && typeof held === "string" ? [] : strings(held),
  );
}

/** Whether any message is on the page. */
export const said = (): boolean => texts().some((t) => t.includes("[!!"));

/** How every element the story drew looks; the harness's container is not one. */
export function look(container: Element): string {
  return [...document.body.querySelectorAll("*")]
    .filter((el) => el !== container && visible(el))
    .map((el) => {
      const s = getComputedStyle(el);
      return [
        s.color,
        s.backgroundColor,
        s.borderTopColor,
        s.fill,
        s.fontFamily,
      ].join(";");
    })
    .join("\n");
}

/** Every text on the page and every name a reader is given, one to a string. */
function texts(): string[] {
  const out: string[] = [];
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
    if (node.parentElement?.closest("style, script") === null) {
      out.push(node.textContent ?? "");
    }
  }
  for (const el of document.body.querySelectorAll("*")) {
    for (const name of ["aria-label", "placeholder", "title", "alt"]) {
      const value = el.getAttribute(name);
      if (value !== null) out.push(value);
    }
  }
  return out;
}

/** The words on the page that no message marked and the data does not hold. */
export function unmarked(args: unknown): string[] {
  const data = strings(args).join("\n");
  return texts()
    .flatMap((text) => {
      // Messages nest (a message's parameter may be a message), inside out.
      let rest = text;
      let before = "";
      while (rest !== before) {
        before = rest;
        rest = rest.replace(/\[!! (?:(?!\[!! |!!\]).)*? !!\]/gs, "\n");
      }
      return rest.split(/\n|[,;:()]/);
    })
    .map((part) => part.trim())
    .filter((part) => /\p{L}{2}/u.test(part) && !held(part, data));
}

/** A day as the formatter writes it, or the data's own text, cut or whole. */
const held = (part: string, data: string): boolean =>
  /^\d{1,2} [A-Z][a-z]{2} \d{4}$/.test(part) ||
  data.includes(part.replace(/…$/, ""));
