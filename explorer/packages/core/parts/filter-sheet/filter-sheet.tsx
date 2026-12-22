// The filter sheet: the controls that set a page's filters. From the compact
// width up they sit in the page; below it a button opens them in a modal
// sheet, Base UI's dialog, so focus goes in and comes back. The page owns
// what open means (the address), so the part only says open and asks to close.
import { Button } from "@base-ui/react/button";
import { Dialog } from "@base-ui/react/dialog";
import type { ReactElement, ReactNode } from "react";
import { usePortalHome } from "../portal-home.ts";
import { say } from "../say.ts";
import "../base.css";
import "./filter-sheet.css";

export const states = ["closed", "filtered", "open"] as const;

export type FilterSheetProps = Readonly<{
  open: boolean;
  /** How many filters are set; the button says it. */
  count: number;
  onOpen: () => void;
  onClose: () => void;
  children: ReactNode;
}>;

export function FilterSheet({
  open,
  count,
  onOpen,
  onClose,
  children,
}: FilterSheetProps): ReactElement {
  const [anchor, home] = usePortalHome();
  return (
    <div data-part="filter-sheet" ref={anchor}>
      <Button
        data-region="trigger"
        className="gr-button gr-target"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={onOpen}
      >
        {count === 0
          ? say("part.filters")
          : say("part.filters.set", { count: String(count) })}
      </Button>
      {/* The controls are drawn once: inline while closed, in the sheet while open. */}
      {open ? null : <div data-region="inline">{children}</div>}
      <Dialog.Root
        open={open}
        onOpenChange={(next) => {
          if (!next) onClose();
        }}
      >
        <Dialog.Portal container={home}>
          <Dialog.Backdrop className="gr-sheet-backdrop" />
          <Dialog.Popup
            data-part="filter-sheet"
            data-region="sheet"
            className="gr-sheet"
          >
            <Dialog.Title className="gr-sheet-title">
              {say("part.filters")}
            </Dialog.Title>
            <div className="gr-sheet-body">
              <input type="text" />
              {children}
            </div>
            <Dialog.Close className="gr-button gr-target">
              {say("part.close")}
            </Dialog.Close>
          </Dialog.Popup>
        </Dialog.Portal>
      </Dialog.Root>
    </div>
  );
}
