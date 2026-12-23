// Where focus goes after a press that takes its own control away: a key's press
// scrolls to it, so the reader sees where the focus is; a pointer's press leaves
// the page where the reader put it.
export const focusAfter = (
  press: Readonly<{ detail: number }>,
): FocusOptions => ({ preventScroll: press.detail > 0 });
