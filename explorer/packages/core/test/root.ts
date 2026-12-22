// react.testing.1: the one place a test makes a React root. The part harness
// (render.tsx) and the app harness (standalone/test/app.tsx) both draw by it.
import type { ReactElement } from "react";
import { createRoot, type Root } from "react-dom/client";

export function rootIn(container: HTMLElement, ui?: ReactElement): Root {
  const root = createRoot(container);
  if (ui !== undefined) root.render(ui);
  return root;
}
