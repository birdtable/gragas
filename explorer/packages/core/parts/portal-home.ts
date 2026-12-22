// Where a popup is drawn. Left to itself the library puts it on the document's
// body: outside every landmark of a page, and outside the element's shadow
// root, where none of its styles reach.
import { useState } from "react";

/** A ref for the control's own box, and the place its popup belongs: the page's
 * main, or the element's root. With neither, the library's own choice. */
export function usePortalHome(): readonly [
  (anchor: Element | null) => void,
  HTMLElement | undefined,
] {
  const [anchor, setAnchor] = useState<Element | null>(null);
  return [
    setAnchor,
    anchor?.closest<HTMLElement>("main, [data-explorer]") ?? undefined,
  ];
}
