// An external link opens a new tab with no opener, and says so.
import { userEvent } from "vitest/browser";
import { afterEach, expect, test } from "vitest";
import { focusScrollDue } from "../../test/focus-scroll.ts";
import { render, type Rendered } from "../../test/render.tsx";
import { Link } from "./link.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("an external link names the new tab and drops the opener", () => {
  shown = render(
    <Link href="https://example.org/" external>
      Example
    </Link>,
  );
  const a = shown.container.querySelector("a");
  expect(a?.target).toBe("_blank");
  expect(a?.rel).toContain("noopener");
  expect(a?.textContent).toContain("opens in a new tab");
});

test("an internal link stays in the tab", () => {
  shown = render(<Link href="#rules">The rules</Link>);
  const a = shown.container.querySelector("a");
  expect(a?.getAttribute("target")).toBeNull();
  expect(a?.textContent).toBe("The rules");
});

test("is followed by Enter", async () => {
  shown = render(<Link href="#rules">The rules</Link>);
  const a = shown.container.querySelector("a");
  let followed = 0;
  a?.addEventListener("click", (event) => {
    event.preventDefault();
    followed += 1;
  });
  // WebKit leaves links out of the Tab order by default, so focus it directly.
  a?.focus();
  expect(document.activeElement).toBe(a);
  await userEvent.keyboard("{Enter}");
  expect(followed).toBe(1);
});

/** A click as a pointer (detail 1) or a key (detail 0) makes it, on a page that
 * follows no link: the listener stands behind React's own. */
function click(target: Element | null, init: MouseEventInit = {}): void {
  const stay = (event: Event): void => {
    event.preventDefault();
  };
  document.addEventListener("click", stay);
  target?.dispatchEvent(
    new MouseEvent("click", { bubbles: true, cancelable: true, ...init }),
  );
  document.removeEventListener("click", stay);
}

test("only a plain press follows: Ctrl, Cmd, Shift and Alt leave the focus", () => {
  let followed = 0;
  shown = render(
    <Link href="#rules" onFollow={() => (followed += 1)}>
      The rules
    </Link>,
  );
  const a = shown.container.querySelector("a");
  for (const held of ["ctrlKey", "metaKey", "shiftKey", "altKey"] as const) {
    click(a, { [held]: true });
  }
  click(a, { button: 1 });
  expect(followed).toBe(0);
  click(a);
  expect(followed).toBe(1);
});

test("a pointer's press does not scroll to where focus goes; a key's does", async () => {
  shown = render(
    <>
      <button type="button" id="top">
        top
      </button>
      {Array.from({ length: 200 }, (_, line) => (
        <br key={line} />
      ))}
      <Link
        href="#rules"
        onFollow={(_, focus) => document.getElementById("top")?.focus(focus)}
      >
        The rules
      </Link>
    </>,
  );
  const a = shown.container.querySelector("a");
  window.scrollTo(0, document.body.scrollHeight);
  const low = window.scrollY;
  expect(low).toBeGreaterThan(0);
  click(a, { detail: 1 });
  expect(document.activeElement?.id).toBe("top");
  await focusScrollDue();
  expect(window.scrollY).toBe(low);
  document.getElementById("top")?.blur();
  click(a, { detail: 0 });
  await expect.poll(() => window.scrollY).toBeLessThan(low);
});
