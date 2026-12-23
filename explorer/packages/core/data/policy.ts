// The one freshness policy (react.server-state.2): both documents
// are written once by the engine and never change under a running page, so
// neither goes stale by the clock and neither is collected. A reload or the
// Retry button is the only thing that asks again.
export const freshness = {
  staleTime: Infinity,
  gcTime: Infinity,
  retry: false,
} as const;

/** What a Retry asks with: what the cache holds counts as old, so the file is
 * read again. */
export const askedAgain = { staleTime: 0 } as const;
