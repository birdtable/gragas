// The host in a real browser: a view's onSearch replaces the address or
// pushes one that onBack returns from, and a value the schema refuses leaves
// it alone. The page is a stub that calls onSearch and onBack from its buttons;
// the router, the route tree and the address are the shell's own.
import { documentBlocks, type DataSource } from "@gragas/core";
import type { ReactElement } from "react";
import { page, userEvent } from "vitest/browser";
import { afterEach, expect, test } from "vitest";
import * as z from "zod";
import { defineView, type PageProps } from "../src/manifest.ts";
import type { AppRouter } from "../src/router.tsx";
import { ViewHost } from "../src/view-host.tsx";
import { mountInRouter, unmount } from "./app.tsx";

// An empty q is a value the schema refuses; the route's own schema takes q.
const searchSchema = z.strictObject({ q: z.string().min(1).optional() });

function Page({
  onSearch,
  onBack,
}: PageProps<typeof searchSchema>): ReactElement {
  return (
    <div>
      <button
        type="button"
        onClick={() => {
          onSearch?.({ q: "sheet" }, "push");
        }}
      >
        push
      </button>
      <button
        type="button"
        onClick={() => {
          onBack?.();
        }}
      >
        back
      </button>
      <button
        type="button"
        onClick={() => {
          onSearch?.({ q: "wrap" });
        }}
      >
        good
      </button>
      <button
        type="button"
        onClick={() => {
          onSearch?.({ q: "" });
        }}
      >
        bad
      </button>
    </div>
  );
}

const manifest = defineView({ search: searchSchema, Page });

afterEach(() => {
  unmount();
});

function open(): Promise<AppRouter> {
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  return mountInRouter(
    <ViewHost manifest={manifest} search={{}} params={{}} />,
    { source, at: "/rules" },
  );
}

const searchOf = (r: AppRouter): string => r.history.location.search;

test("an accepted search is written to the address", async () => {
  const made = await open();
  await userEvent.click(page.getByRole("button", { name: "good" }));
  await expect.poll(() => searchOf(made)).toBe("?q=wrap");
});

test("a search the schema refuses leaves the address alone", async () => {
  const made = await open();
  await userEvent.click(page.getByRole("button", { name: "bad" }));
  await userEvent.click(page.getByRole("button", { name: "good" }));
  await expect.poll(() => searchOf(made)).toBe("?q=wrap");
  expect(made.history.location.pathname).toBe("/rules");
});

test("a pushed search is a new address, and onBack returns to the one before", async () => {
  const made = await open();
  await userEvent.click(page.getByRole("button", { name: "good" }));
  await expect.poll(() => searchOf(made)).toBe("?q=wrap");
  await userEvent.click(page.getByRole("button", { name: "push" }));
  await expect.poll(() => searchOf(made)).toBe("?q=sheet");
  await userEvent.click(page.getByRole("button", { name: "back" }));
  await expect.poll(() => searchOf(made)).toBe("?q=wrap");
  expect(made.history.location.pathname).toBe("/rules");
});
