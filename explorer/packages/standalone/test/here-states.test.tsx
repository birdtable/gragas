// The here view's stories, and every other state its region has, drawn and held
// to the accessibility engine (web.accessibility.1); each story also takes its
// colours, faces and words from the config (web.testing.11).
// First: it marks the words before anything below loads them.
import { open } from "../../core/test/pseudo-words.ts";
import { createMessages } from "@gragas/core";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { findings } from "../../core/test/axe.ts";
import { measured } from "../../core/test/contrast.ts";
import { widthsOf } from "../../core/test/matrix.ts";
import { fixed, unmarked } from "../../core/test/proof.ts";
import { render, themes, type Rendered } from "../../core/test/render.tsx";
import { unready } from "../../core/test/states.ts";
import { HereRegion } from "../src/here/here.container.tsx";
import * as stories from "../src/here/here.stories.tsx";

// Every word rests on this: where the marking came too late, this one fails.
test("the words are marked", () => {
  expect(
    createMessages("en")("status.active"),
    "the words were loaded unmarked",
  ).toBe(`${open}active !!]`);
});

const retry = (): void => undefined;
let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

describe.each(Object.entries(unready))("the here view, %s", (_, region) => {
  for (const theme of themes) {
    for (const width of widthsOf("here-states")) {
      test(`in ${theme} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        shown = render(
          <HereRegion region={region} against={null} onRetry={retry} />,
          { theme },
        );
        await shown.settled();
        expect(await findings("view", measured)).toEqual([]);
      });
    }
  }
});

const { default: meta, ...drawn } = stories;

describe.each(Object.entries(drawn))("the here view's story %s", (_, story) => {
  for (const theme of themes) {
    for (const width of widthsOf("here-states")) {
      test(`in ${theme} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        shown = render(<meta.component {...story.args} />, { theme });
        await shown.settled();
        expect(document.body.textContent.length).toBeGreaterThan(0);
        expect(await findings("view", measured)).toEqual([]);
      });
    }
  }
});

test.each(Object.entries(drawn))(
  "the here view's story %s takes its colours, faces and words from the config",
  async (_, story) => {
    shown = render(<meta.component {...story.args} />);
    await shown.settled();
    expect(unmarked(story.args)).toEqual([]);
    expect(fixed()).toEqual([]);
  },
);

test("the here view ties a refused file's error to its field", async () => {
  shown = render(<meta.component {...stories.Default.args} />);
  const field = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (field === null) throw new Error("no file field");
  const files = new DataTransfer();
  files.items.add(new File(["{}"], "other.json"));
  field.files = files.files;
  field.dispatchEvent(new Event("change", { bubbles: true }));
  await expect
    .poll(() => document.querySelector('[data-part="here-error"]'))
    .not.toBe(null);
  expect(await findings("view", measured)).toEqual([]);
  expect(field.getAttribute("aria-invalid")).toBe("true");
});
