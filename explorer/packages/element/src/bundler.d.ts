// What the bundler adds to the types of the views this package draws: the
// style sheets they import for their effect, and their text (`?inline`).
declare module "*.css";

declare module "*.css?inline" {
  const css: string;
  export = css;
}

declare module "*?raw" {
  const text: string;
  export = text;
}
