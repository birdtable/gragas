// The rule view has no stories, so its states are drawn here and held to the
// accessibility engine as the stories are (web.accessibility.1).
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { findings } from "../../test/axe.ts";
import { measured } from "../../test/contrast.ts";
import { render, themes, type Rendered } from "../../test/render.tsx";
import { unready } from "../../test/states.ts";
import { RuleRegion } from "./index.ts";

const retry = (): void => undefined;
let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

describe.each(Object.entries(unready))("the rule view, %s", (_, region) => {
  for (const theme of themes) {
    for (const width of [1440, 390]) {
      test(`in ${theme} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        shown = render(
          <RuleRegion region={region} id="go.errors.1" onRetry={retry} />,
          { theme },
        );
        await shown.settled();
        expect(await findings("view", measured)).toEqual([]);
      });
    }
  }
});
