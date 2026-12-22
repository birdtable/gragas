// A planted break, one per check of test/web-rules.test.ts. Never merged.
import { useSyncExternalStore, type ReactElement } from "react";

export const createServerFn = 1;
export const useInfiniteQueryPlant = 2;
export const settings = { staleTime: 3 };

export function RedPlant(): ReactElement {
  const count = useSyncExternalStore(
    () => () => undefined,
    () => 1,
  );
  const error = new Error(String(count));
  return (
    <div role="dialog" aria-label={String(count)}>
      {error.message}
    </div>
  );
}
