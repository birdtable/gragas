// The floor of names (web.accessibility.9), over what a test has drawn: every
// control and picture has a name, and it is neither a file name nor "click
// here"; every field has a label that is seen; error text is tied to a field
// with aria-describedby. axe.ts adds these to the engine's findings, so every
// story and journey that asks the engine asks this too.

const roles = [
  "button",
  "link",
  "checkbox",
  "combobox",
  "menuitem",
  "option",
  "radio",
  "switch",
  "tab",
  "textbox",
];

const controls = [
  "a[href]",
  "button",
  "input:not([type=hidden])",
  "select",
  "textarea",
  "summary",
  "img",
  "[role=img]",
  ...roles.map((role) => `[role=${role}]`),
].join(",");

const fields =
  "input:not([type=hidden], [type=submit], [type=button], [type=reset]), select, textarea, [role=combobox], [role=textbox]";

/** An alert that is neither a region's or a page's failure, marked as an error
 * frame, nor a banner speaks of a field. */
const errorText =
  "[role=alert]:not([data-part=error-frame], [data-error-frame], [data-part=banner])";

/** The matches under `root`, those inside open shadow roots among them. */
function deep(root: ParentNode, selector: string): Element[] {
  return [...root.querySelectorAll("*")].flatMap((element) => [
    ...(element.matches(selector) ? [element] : []),
    ...(element.shadowRoot === null ? [] : deep(element.shadowRoot, selector)),
  ]);
}

/** Whether the element, or a shadow root's host above it, matches. */
function within(element: Element, selector: string): boolean {
  if (element.closest(selector) !== null) return true;
  const top = element.getRootNode();
  return top instanceof ShadowRoot && within(top.host, selector);
}

const hidden = (element: Element): boolean =>
  within(element, '[aria-hidden="true"], [data-base-ui-focus-guard]');

const clean = (text: string | null | undefined): string =>
  (text ?? "").replace(/\s+/g, " ").trim();

const referred = (element: Element, attribute: string): Element[] =>
  clean(element.getAttribute(attribute))
    .split(" ")
    .flatMap((id) => {
      // An id is looked up in the tree that holds the element.
      const top = element.getRootNode();
      return top instanceof Document || top instanceof ShadowRoot
        ? (top.getElementById(id) ?? [])
        : [];
    });

/** What a person reads of the element: its text and its pictures' words. */
function content(element: Element): string {
  return clean(
    [...element.childNodes]
      .map((node) => {
        if (!(node instanceof Element)) return node.textContent ?? "";
        if (node.getAttribute("aria-hidden") === "true") return "";
        if (node instanceof HTMLImageElement) return node.alt;
        return node.getAttribute("aria-label") ?? content(node);
      })
      .join(" "),
  );
}

const labelsOf = (element: Element): Element[] =>
  "labels" in element && element.labels instanceof NodeList
    ? [...element.labels].filter((label) => label instanceof Element)
    : [];

function nameOf(element: Element): string {
  const own =
    element instanceof HTMLInputElement &&
    ["submit", "button", "reset"].includes(element.type)
      ? element.value
      : element.matches("input, select, textarea, img")
        ? ""
        : content(element);
  return clean(
    referred(element, "aria-labelledby").map(content).join(" ") ||
      element.getAttribute("aria-label") ||
      element.getAttribute("alt") ||
      labelsOf(element).map(content).join(" ") ||
      own ||
      element.getAttribute("title"),
  );
}

const fileName =
  /^\S+\.(?:avif|csv|gif|html?|jpe?g|json|md|pdf|png|svg|txt|webp|ya?ml)$/i;
const clickHere = /^(?:click )?here\W*$/i;

/** A label is seen when it takes room on the page and is not clipped away. */
function seen(element: Element): boolean {
  if (within(element, ".gr-hidden") || hidden(element)) return false;
  const box = element.getBoundingClientRect();
  return box.width > 1 && box.height > 1 && content(element) !== "";
}

const tag = (element: Element): string => element.outerHTML.slice(0, 120);

/** Each thing under `root` that breaks the floor, as a finding. */
export function misnamed(root: ParentNode = document.body): string[] {
  const found: string[] = [];
  for (const element of deep(root, controls)) {
    // An image that is only decoration says so with an empty alt.
    if (hidden(element) || element.matches('img[alt=""]')) continue;
    const name = nameOf(element);
    if (name === "") found.push(`name, none: ${tag(element)}`);
    else if (fileName.test(name) || clickHere.test(name)) {
      found.push(`name, "${name}": ${tag(element)}`);
    }
  }
  for (const element of deep(root, fields)) {
    // A field the page does not draw at this width asks for no label.
    if (hidden(element) || element.getClientRects().length === 0) continue;
    const labels = [
      ...labelsOf(element),
      ...referred(element, "aria-labelledby"),
    ];
    if (!labels.some(seen)) found.push(`label, none seen: ${tag(element)}`);
    if (
      element.getAttribute("aria-invalid") === "true" &&
      !referred(element, "aria-describedby").some((e) => content(e) !== "")
    ) {
      found.push(`error, no text tied: ${tag(element)}`);
    }
  }
  const described = new Set(
    deep(root, fields).flatMap((element) =>
      referred(element, "aria-describedby"),
    ),
  );
  for (const element of deep(root, errorText)) {
    if (!described.has(element)) {
      found.push(`error, tied to no field: ${tag(element)}`);
    }
  }
  return found;
}
