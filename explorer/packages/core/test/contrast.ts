// The pair the engine cannot measure, measured from the colours really drawn:
// the text of the relations graph, which lies in a drawing whose ground the
// engine does not find. It owes 4.5 to 1 against the ground under it, not
// against an edge's line that crosses it.

const drawn = ".gr-relations-svg text";

/** A colour's parts as the browser paints it, whatever space it was written in. */
function painted(colour: string): readonly number[] {
  const canvas = document.createElement("canvas");
  canvas.width = 1;
  canvas.height = 1;
  const pen = canvas.getContext("2d");
  if (pen === null) throw new Error("no canvas to read a colour from");
  pen.fillStyle = colour;
  pen.fillRect(0, 0, 1, 1);
  return [...pen.getImageData(0, 0, 1, 1).data];
}

function luminance([r = 0, g = 0, b = 0]: readonly number[]): number {
  const [x = 0, y = 0, z = 0] = [r, g, b].map((part) => {
    const c = part / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * x + 0.7152 * y + 0.0722 * z;
}

/** The element this one is drawn in: a shadow root's is its host. */
function above(el: Element): Element | null {
  const root = el.getRootNode();
  return el.parentElement ?? (root instanceof ShadowRoot ? root.host : null);
}

/** The background the element lies on and the nearest ancestor that paints it. */
function ground(el: Element): { at: Element; colour: readonly number[] } {
  for (let at: Element | null = el; at !== null; at = above(at)) {
    const style = getComputedStyle(at);
    if (style.backgroundImage !== "none" || style.opacity !== "1") break;
    const colour = painted(style.backgroundColor);
    if (colour[3] === 255) return { at, colour };
    if (colour[3] !== 0) break;
  }
  throw new Error(`no one ground under ${el.localName}`);
}

/** Whether any of the ground shows through the ink. */
function thin(el: Element, ink: string): boolean {
  for (let at: Element | null = el; at !== null; at = above(at)) {
    if (getComputedStyle(at).opacity !== "1") return true;
  }
  return painted(ink)[3] !== 255 || getComputedStyle(el).fillOpacity !== "1";
}

/** The colour the element's text is painted in. */
function inkOf(el: Element): string {
  const style = getComputedStyle(el);
  return el instanceof SVGElement && style.fill !== "currentcolor"
    ? style.fill
    : style.color;
}

export function ratio(el: Element): number {
  const ink = inkOf(el);
  // A translucent ink is fainter than its colour says, so nothing settles it.
  if (thin(el, ink)) return 1;
  const [a = 0, b = 0] = [
    luminance(painted(ink)),
    luminance(ground(el).colour),
  ].sort((x, y) => y - x);
  return (a + 0.05) / (b + 0.05);
}

/** A node of the graph drawn under the text would be its ground instead. */
function onANode(text: Element): boolean {
  const box = text.getBoundingClientRect();
  const circles = text.closest("svg")?.querySelectorAll("circle") ?? [];
  return [...circles].some((circle) => {
    const c = circle.getBoundingClientRect();
    return (
      c.left < box.right &&
      c.right > box.left &&
      c.top < box.bottom &&
      c.bottom > box.top
    );
  });
}

export function measured(rule: string, el: Element): boolean {
  if (rule !== "color-contrast") return false;
  if (el.matches(drawn) && onANode(el)) return false;
  return el.matches(drawn) && ratio(el) >= 4.5;
}

/** The reasons of layout alone for which the engine leaves a pair undecided,
 * by its own messageKey, that the measure here decides. A closed list: under
 * any other reason something may lie between the text and its ground.
 * Seen on the hosted Mac, whose system font draws a line 21 pixels high in a
 * box of 20: the text's line is a pixel higher than its box.
 * pseudoContent never goes on it: a pseudo-element, like a box that takes no
 * pointer, is not seen by the hit test below (uncovered). */
export const layoutReasons: readonly string[] = ["elmPartiallyObscured"];

/** What `look` answers with the element scrolled to the middle of the window,
 * which the hit test needs: it finds nothing outside it. Every box that may
 * have scrolled is put back where it was. */
function inView<T>(el: Element, look: () => T): T {
  const held: (readonly [Element, number, number])[] = [];
  for (let at: Element | null = el; at !== null;) {
    held.push([at, at.scrollLeft, at.scrollTop]);
    at = at.assignedSlot ?? above(at);
  }
  try {
    el.scrollIntoView({
      block: "center",
      inline: "nearest",
      behavior: "instant",
    });
    return look();
  } finally {
    for (const [at, left, top] of held) {
      at.scrollTo({ left, top, behavior: "instant" });
    }
  }
}

/** Whether nothing lies over the text, or between it and `painter`: at the
 * middle and both ends of every box of it, the first thing hit is the element
 * or inside it, and all from there to the painter are the element's own. A
 * point outside the window decides nothing, so call it with the element in
 * view (inView). */
function uncovered(el: Element, painter: Element): boolean {
  const root = el.getRootNode();
  if (!(root instanceof Document || root instanceof ShadowRoot)) return false;
  const own = new Set<Element>();
  for (let at: Element | null = el; at !== null; at = above(at)) own.add(at);
  const range = document.createRange();
  range.selectNodeContents(el);
  const boxes = [...range.getClientRects()];
  return (
    boxes.length > 0 &&
    boxes.every(({ left, right, top, height, width }) =>
      [left + 1, left + width / 2, right - 1].every((x) => {
        const hits = root.elementsFromPoint(x, top + height / 2);
        const [first] = hits;
        const end = hits.indexOf(painter);
        return (
          first !== undefined &&
          el.contains(first) &&
          end >= 0 &&
          hits
            .slice(0, end + 1)
            .every((hit) => own.has(hit) || el.contains(hit))
        );
      }),
    )
  );
}

/** What the measure here makes of a text the engine left undecided for
 * `reason`: it stays open where no one ground is found, the ink lets it show
 * through, something lies over it, or the reason is not one of layout. It is
 * open too unless the box the engine stopped at (`box`) is the ground measured
 * here: a box that takes no pointer and is no ancestor is found by the engine
 * and not by the hit test. That test looks at mid-height alone, so a line that
 * hangs out of its ground by just under half its height still counts as met. */
export function weighed(
  el: Element,
  reason: unknown,
  box: Element | null | undefined,
  reasons: readonly string[] = layoutReasons,
): "met" | "broken" | "open" {
  if (typeof reason !== "string" || !reasons.includes(reason)) return "open";
  // The graph's pair has a measure of its own (measured).
  if (el.matches(drawn) || thin(el, inkOf(el))) return "open";
  try {
    const painter = ground(el).at;
    if (painter !== box) return "open";
    if (!inView(el, () => uncovered(el, painter))) return "open";
    return ratio(el) >= 4.5 ? "met" : "broken";
  } catch {
    // ground() found none.
    return "open";
  }
}
