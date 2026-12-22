// The two pairs the engine cannot measure, measured from the colours really
// drawn: the text of the relations graph, which lies in a drawing whose ground
// the engine does not find, and the terms page's mark, a symbol with no letter.
// Both are text, so both owe 4.5 to 1 against the ground under them.
// The graph's text is measured against that ground, not against an edge's line
// that crosses it.

const symbol = ".gr-terms-mark > [aria-hidden='true']";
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

/** The background the element lies on: the nearest ancestor that paints one. */
function ground(el: Element): readonly number[] {
  for (let at: Element | null = el; at !== null; at = above(at)) {
    const style = getComputedStyle(at);
    if (style.backgroundImage !== "none" || style.opacity !== "1") break;
    const colour = painted(style.backgroundColor);
    if (colour[3] === 255) return colour;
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

export function ratio(el: Element): number {
  const style = getComputedStyle(el);
  const ink =
    el instanceof SVGElement && style.fill !== "currentcolor"
      ? style.fill
      : style.color;
  // A translucent ink is fainter than its colour says, so nothing settles it.
  if (thin(el, ink)) return 1;
  const [a = 0, b = 0] = [luminance(painted(ink)), luminance(ground(el))].sort(
    (x, y) => y - x,
  );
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
  return el.matches(`${drawn}, ${symbol}`) && ratio(el) >= 4.5;
}
