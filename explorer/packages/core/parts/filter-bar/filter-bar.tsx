// The filter bar: the applied filters as chips in a labelled group, and a Clear
// button once there is more than nothing to clear.
import { Button } from "@base-ui/react/button";
import { useRef, type ReactElement } from "react";
import { FilterChip } from "../filter-chip/filter-chip.tsx";
import { focusAfter } from "../press.ts";
import { say } from "../say.ts";
import "../base.css";
import "./filter-bar.css";

export const states = ["none", "one", "several"] as const;

export type Filter = Readonly<{ name: string; value: string }>;

export type FilterBarProps = Readonly<{
  filters: readonly Filter[];
  onRemove: (name: string) => void;
  onClear: () => void;
}>;

export function FilterBar({
  filters,
  onRemove,
  onClear,
}: FilterBarProps): ReactElement {
  const bar = useRef<HTMLDivElement>(null);
  // A removed chip takes its button with it: focus first goes to the chip that
  // takes its place, else to the one before, else to the bar, which stays.
  const leave = (index: number, focus: FocusOptions): void => {
    const buttons =
      bar.current?.querySelectorAll<HTMLElement>(".gr-chip-remove") ?? [];
    (buttons[index + 1] ?? buttons[index - 1] ?? bar.current)?.focus(focus);
  };
  return (
    <div
      ref={bar}
      data-part="filter-bar"
      role="group"
      aria-label={say("part.filters")}
      tabIndex={-1}
    >
      {filters.map((filter, index) => (
        <FilterChip
          key={filter.name}
          name={filter.name}
          value={filter.value}
          onRemove={(focus) => {
            leave(index, focus);
            onRemove(filter.name);
          }}
        />
      ))}
      {filters.length === 0 ? null : (
        <Button
          className="gr-button gr-target"
          onClick={(event) => {
            bar.current?.focus(focusAfter(event));
            onClear();
          }}
        >
          {say("part.filters.clear")}
        </Button>
      )}
    </div>
  );
}
