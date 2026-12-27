// The page's effects on the window that hosts it, in one module
// (web.structure.1): the only postMessage call in the explorer. Posting is
// one-way. The page posts its height, and a ready message when the host has
// declared its origin, and nothing else: no release content ever leaves in a
// message. It listens to no message (S38).
import { declaredOrigin } from "@gragas/core";

/** What the page posts to its host: a closed set. */
export type HostMessage =
  | { readonly type: "gragas:ready" }
  | { readonly type: "gragas:height"; readonly height: number };

/** The host window, as far as the page may reach it. */
export interface HostTarget {
  postMessage(message: HostMessage, targetOrigin: string): void;
}

export interface HeightPosts {
  readonly target: HostTarget;
  /** The host's declared origin; absent, only the height is posted, to any. */
  readonly origin: string | undefined;
  /** The page's height in CSS pixels. */
  readonly measure: () => number;
  /** Calls `changed` on every layout change; returns the stop. */
  readonly observe: (changed: () => void) => () => void;
  /** The debounce, in milliseconds. */
  readonly wait?: number;
}

/**
 * Posts the height now, then once a layout change has settled for `wait`
 * milliseconds, and only when it differs from the last one posted. A height of
 * 0 is never posted. Returns the stop.
 */
export function startHeightPosts(posts: HeightPosts): () => void {
  const { target, origin, measure, observe, wait = 100 } = posts;
  if (origin !== undefined) {
    target.postMessage({ type: "gragas:ready" }, origin);
  }
  let last: number | undefined;
  let pending: ReturnType<typeof setTimeout> | undefined;
  const post = (): void => {
    pending = undefined;
    const height = Math.ceil(measure());
    // A page not yet drawn measures 0. A host that takes it closes the frame,
    // and a browser may then stop reporting the frame's size changes.
    if (height === 0 || height === last) return;
    last = height;
    target.postMessage({ type: "gragas:height", height }, origin ?? "*");
  };
  const stop = observe(() => {
    if (pending !== undefined) clearTimeout(pending);
    pending = setTimeout(post, wait);
  });
  post();
  return (): void => {
    stop();
    if (pending !== undefined) clearTimeout(pending);
  };
}

/**
 * Starts the height posts of a framed page: the body's height, observed with
 * a ResizeObserver. A page that is not framed has no host and posts nothing.
 */
export function startFramedPosts(page: Window): () => void {
  if (page.parent === page) return (): void => undefined;
  const body = page.document.body;
  return startHeightPosts({
    target: page.parent,
    origin: declaredOrigin(page.location.search),
    measure: () => body.getBoundingClientRect().height,
    observe: (changed) => {
      const observer = new ResizeObserver(changed);
      observer.observe(body);
      return (): void => {
        observer.disconnect();
      };
    },
  });
}
