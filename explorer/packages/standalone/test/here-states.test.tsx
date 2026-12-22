// The here view has no stories, so its states are drawn here and held to the
// accessibility engine as the stories are (web.accessibility.1).
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { findings } from "../../core/test/axe.ts";
import { measured } from "../../core/test/contrast.ts";
import { render, themes, type Rendered } from "../../core/test/render.tsx";
import { unready } from "../../core/test/states.ts";
import { HereRegion } from "../src/here/here.container.tsx";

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
    for (const width of [1440, 390]) {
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
