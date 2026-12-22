// The files named are linted by the ESLint installed where this runs, with one
// rule, no-var, printed as the stand-in plugin reads it.
import { ESLint } from "eslint";
import { relative } from "node:path";

const eslint = new ESLint({
  overrideConfigFile: true,
  overrideConfig: [{ files: ["**/*.txt"], rules: { "no-var": "error" } }],
});
let found = 0;
for (const { filePath, messages } of await eslint.lintFiles(process.argv.slice(2))) {
  const path = relative(process.cwd(), filePath).replaceAll("\\", "/");
  for (const m of messages) {
    if (m.ruleId !== "no-var") {
      console.error(`eslint: ${path}: ${m.message}`);
      process.exit(2);
    }
    console.log(`${path}:${m.line}:no-bad:${m.message.replaceAll("\n", " ")}`);
    found++;
  }
}
process.exitCode = found > 0 ? 1 : 0;
