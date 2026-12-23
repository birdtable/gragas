// Chromium scrolls to a focused element inside focus(). WebKit does it later, in
// a zero-delay timer (read from memory of its source, not from a run). So a test
// that says nothing scrolled waits for two drawn frames, then for a zero-delay
// timer of its own, set after that one, and only then reads.
export async function focusScrollDue(): Promise<void> {
  await new Promise(requestAnimationFrame);
  await new Promise(requestAnimationFrame);
  await new Promise((done) => setTimeout(done));
}
