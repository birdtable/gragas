// A fixture imported as text (`?raw`): the bundler reads the file, and the type
// check only needs to know the import resolves to its text.
declare module "*?raw" {
  const text: string;
  // eslint-disable-next-line no-restricted-syntax -- the bundler's `?raw` import is a default export by its own contract
  export default text;
}

// A stylesheet imported as text (`?inline`): the bundler inlines the file's
// rules and injects nothing into the page.
declare module "*.css?inline" {
  const css: string;
  // eslint-disable-next-line no-restricted-syntax -- the bundler's `?inline` import is a default export by its own contract
  export default css;
}
