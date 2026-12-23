// Counts the table rows React renders (react.performance.1). The Profiler
// times a tree and names no row, so the count is read from the fibers of each
// commit, through the hook React's developer tools use. React looks for the
// hook when it loads: import this before anything that draws.
interface Fiber {
  readonly type: unknown;
  readonly memoizedProps: unknown;
  readonly child: Fiber | null;
  readonly sibling: Fiber | null;
  readonly alternate: Fiber | null;
}

let rendered = 0;

// A row is rendered when it is new, or when its parent made its element again,
// which gives it new props. Where React left a subtree alone, the children are
// the very fibers of the last commit, and nothing below was rendered.
function count(fiber: Fiber): void {
  const before = fiber.alternate;
  if (
    fiber.type === "tr" &&
    (before === null || before.memoizedProps !== fiber.memoizedProps)
  )
    rendered += 1;
  if (before !== null && before.child === fiber.child) return;
  for (let child = fiber.child; child !== null; child = child.sibling)
    count(child);
}

Object.defineProperty(window, "__REACT_DEVTOOLS_GLOBAL_HOOK__", {
  value: {
    supportsFiber: true,
    inject: () => 1,
    checkDCE: () => undefined,
    onCommitFiberRoot: (_: number, root: Readonly<{ current: Fiber }>) => {
      count(root.current);
    },
    onCommitFiberUnmount: () => undefined,
    onPostCommitFiberRoot: () => undefined,
    onScheduleFiberRoot: () => undefined,
  },
});

/** The rows rendered, in every commit, while `act` ran. */
export async function rowsRendered(act: () => Promise<void>): Promise<number> {
  rendered = 0;
  await act();
  return rendered;
}
