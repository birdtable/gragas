// Every view's story under canary tokens and a pseudo-locale (web.testing.11):
// no colour or face that is not a token's, no word that is not a message's.
// First: it marks the words before anything below loads them.
import { open } from "../test/pseudo-words.ts";
import { createMessages } from "../messages/index.ts";
import { createElement, type ComponentType } from "react";
import { afterEach, describe, expect, onTestFinished, test } from "vitest";
import * as z from "zod";
import { fixed, unmarked, computed } from "../test/proof.ts";
import { render, type Rendered } from "../test/render.tsx";
import { viewStories } from "../test/view-stories.ts";

// Every word rests on this: where the marking came too late, this one fails.
test("the words are marked", () => {
  expect(
    createMessages("en")("status.active"),
    "the words were loaded unmarked",
  ).toBe(`${open}active !!]`);
});

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const MetaSchema = z.object({
  component: z.custom<ComponentType<object>>(
    (v) => typeof v === "function",
    "the story file names no component",
  ),
});
const StorySchema = z.object({ args: z.record(z.string(), z.unknown()) });

const stories = Object.entries(viewStories).flatMap(([view, module]) => {
  const meta = MetaSchema.parse(module["default"]);
  return Object.entries(module)
    .filter(([name]) => name !== "default")
    .map(([name, story]) => ({
      name: `${view}/${name}`,
      component: meta.component,
      args: StorySchema.parse(story).args,
    }));
});

describe("the views' stories", () => {
  test.each(stories)(
    "$name takes its colours, faces and words from the config",
    async (story) => {
      shown = render(createElement(story.component, story.args));
      await shown.settled();
      expect(unmarked(story.args)).toEqual([]);
      expect(fixed()).toEqual([]);
    },
  );
});

describe("plants", () => {
  test("a word no message marked, and no data holds, is found", () => {
    shown = render(<p title="Told here">Written in the view, go.errors.1</p>);
    expect(unmarked({ rule: "go.errors.1" })).toEqual([
      "Written in the view",
      "Told here",
    ]);
  });

  test("a word that is only a key, or a region's state, in the data is found", () => {
    shown = render(
      <ul>
        <li>ready</li>
        <li>file</li>
      </ul>,
    );
    expect(unmarked({ state: "ready", key: 1 })).toEqual(["ready", "file"]);
  });

  test("a colour and a face no token gives are found", () => {
    const sheet = document.createElement("style");
    sheet.textContent = ".plant { color: teal; font-family: serif; }";
    document.head.append(sheet);
    onTestFinished(() => {
      sheet.remove();
    });
    shown = render(<p className="plant">in its own colours</p>);
    const found = fixed().filter((f) => f.startsWith("p."));
    expect(found).toEqual([
      `p.plant color ${computed("teal")}`,
      "p.plant face serif",
    ]);
  });
});
