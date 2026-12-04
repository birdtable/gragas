// The filter sheet's place in the address (web.states.13): `sheet=filters`
// while it is open. Opening pushes an address, so Back closes the sheet and
// stays in the app; a filter set in the sheet replaces that address, so once
// the sheet has closed by Back the page puts its last filters back on the
// address it returned to. Close and Escape go Back too. A sheet the page did not
// open itself (a reload, a link), or one whose host gives no Back, closes by a
// replace. With no host at all (an embed) the sheet is the page's own state.
import { useEffect, useRef, useState } from "react";

/** Each view with a filter sheet takes `sheet: z.literal("filters").optional()`. */
export type SheetSearch = Readonly<{ sheet?: "filters" | undefined }>;

/** What a host gives a page: both optional (an embed gives neither). */
export type SheetHost<S> = Readonly<{
  onSearch?: ((next: S, how?: "push") => void) | undefined;
  onBack?: (() => void) | undefined;
}>;

export type Sheet = Readonly<{
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}>;

// The address with its sheet closed: an undefined key, which the address and
// `same` both leave out.
const shut = <S extends SheetSearch>(search: S): S => ({
  ...search,
  sheet: undefined,
});

const same = (a: SheetSearch, b: SheetSearch): boolean => {
  const set = (s: SheetSearch): string =>
    JSON.stringify(
      Object.entries(s)
        .filter(([, v]) => v !== undefined)
        .sort(([x], [y]) => x.localeCompare(y)),
    );
  return set(a) === set(b);
};

/**
 * Pure: the search to put back on the address once the sheet has closed, or
 * undefined when the address already holds the sheet's last filters.
 */
export function restored<S extends SheetSearch>(
  last: S | undefined,
  now: S,
): S | undefined {
  if (last === undefined || now.sheet !== undefined) return undefined;
  const kept = shut(last);
  return same(kept, now) ? undefined : kept;
}

export function useSheet<S extends SheetSearch>(
  search: S,
  { onSearch, onBack }: SheetHost<S>,
): Sheet {
  const [own, setOwn] = useState(false);
  // The search while the sheet was open, and whether this page pushed it.
  const last = useRef<S | undefined>(undefined);
  const pushed = useRef(false);
  const open = onSearch === undefined ? own : search.sheet === "filters";
  useEffect(() => {
    if (onSearch === undefined) return;
    if (open) {
      last.current = search;
      return;
    }
    const put = restored(last.current, search);
    last.current = undefined;
    pushed.current = false;
    if (put !== undefined) onSearch(put);
  }, [open, search, onSearch]);
  if (onSearch === undefined) {
    return {
      open,
      onOpen: () => {
        setOwn(true);
      },
      onClose: () => {
        setOwn(false);
      },
    };
  }
  return {
    open,
    onOpen: () => {
      pushed.current = true;
      onSearch({ ...search, sheet: "filters" }, "push");
    },
    onClose: () => {
      if (pushed.current && onBack !== undefined) onBack();
      else onSearch(shut(search));
    },
  };
}
