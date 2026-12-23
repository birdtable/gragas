// Chips remove one filter by name; Clear removes all and is absent with none.
import { userEvent } from "vitest/browser";
import { afterEach, expect, test } from "vitest";
import { focusScrollDue } from "../../test/focus-scroll.ts";
import { render, type Rendered } from "../../test/render.tsx";
import { say } from "../say.ts";
import { FilterBar } from "./filter-bar.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

test("removes the filter whose chip is pressed, and clears all", () => {
  const removed: string[] = [];
  let cleared = 0;
  shown = render(
    <FilterBar
      filters={[
        { name: "standing", value: "enforced" },
        { name: "part", value: "go" },
      ]}
      onRemove={(name) => removed.push(name)}
      onClear={() => {
        cleared += 1;
      }}
    />,
  );
  const buttons = [...shown.container.querySelectorAll("button")];
  buttons[1]?.click();
  buttons[2]?.click();
  expect(removed).toEqual(["part"]);
  expect(cleared).toBe(1);
});

test("shows no Clear button with no filters", () => {
  shown = render(
    <FilterBar
      filters={[]}
      onRemove={() => undefined}
      onClear={() => undefined}
    />,
  );
  expect(shown.container.querySelector("button")).toBeNull();
});

test("removes a filter and clears all by Enter and by Space", async () => {
  const removed: string[] = [];
  let cleared = 0;
  shown = render(
    <FilterBar
      filters={[
        { name: "standing", value: "enforced" },
        { name: "part", value: "go" },
      ]}
      onRemove={(name) => removed.push(name)}
      onClear={() => {
        cleared += 1;
      }}
    />,
  );
  const buttons = [...shown.container.querySelectorAll("button")];
  buttons[0]?.focus();
  await userEvent.keyboard("{Enter}");
  buttons[1]?.focus();
  await userEvent.keyboard(" ");
  buttons[2]?.focus();
  await userEvent.keyboard("{Enter}");
  // Clear hands focus to the bar, so Space takes the button again.
  buttons[2]?.focus();
  await userEvent.keyboard(" ");
  expect(removed).toEqual(["standing", "part"]);
  expect(cleared).toBe(2);
});

test("a removed chip hands focus to the next, the one before, then the bar", async () => {
  const bar = (
    filters: readonly { name: string; value: string }[],
  ): HTMLElement[] => {
    shown?.unmount();
    shown = render(
      <FilterBar
        filters={filters}
        onRemove={() => undefined}
        onClear={() => undefined}
      />,
    );
    return [...shown.container.querySelectorAll("button")];
  };
  const press = async (button: HTMLElement | undefined): Promise<string> => {
    button?.focus();
    await userEvent.keyboard("{Enter}");
    const at = document.activeElement;
    return at?.getAttribute("aria-label") ?? "nothing";
  };
  const two = [
    { name: "standing", value: "enforced" },
    { name: "part", value: "go" },
  ];
  const [first, second] = bar(two);
  expect(await press(first)).toBe(second?.getAttribute("aria-label"));
  const [before, last] = bar(two);
  expect(await press(last)).toBe(before?.getAttribute("aria-label"));
  const [only] = bar(two.slice(0, 1));
  expect(await press(only)).toBe(say("part.filters"));
});

test("Clear pressed by a pointer does not scroll; by a key it does", async () => {
  shown = render(
    <>
      {Array.from({ length: 200 }, (_, line) => (
        <br key={line} />
      ))}
      <FilterBar
        filters={[{ name: "part", value: "go" }]}
        onRemove={() => undefined}
        onClear={() => undefined}
      />
    </>,
  );
  const clear = [...shown.container.querySelectorAll("button")].at(-1);
  const click = (detail: number): void => {
    clear?.dispatchEvent(new MouseEvent("click", { bubbles: true, detail }));
  };
  window.scrollTo(0, 0);
  click(1);
  await focusScrollDue();
  expect(window.scrollY).toBe(0);
  document.querySelector<HTMLElement>("[data-part='filter-bar']")?.blur();
  click(0);
  await expect.poll(() => window.scrollY).toBeGreaterThan(0);
});
