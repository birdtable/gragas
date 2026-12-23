// A setup file of the dark journeys: each one fails where the page does not see
// a system that asks for dark, so the project cannot run light unnoticed.
import { beforeAll } from "vitest";

beforeAll(() => {
  if (!window.matchMedia("(prefers-color-scheme: dark)").matches) {
    throw new Error(
      "this journey is of the dark project, and the page is light",
    );
  }
});
