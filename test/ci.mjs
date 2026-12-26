#!/usr/bin/env node
/**
 * The steps .github/workflows/e2e.yml runs around the suite. Uses only Node's own modules.
 *
 * Usage: node test/ci.mjs <page | summary>
 * page <folder> <file> writes the folder's report.html as one file with its pictures inside.
 * summary <folder> <address> [system] prints each system's report, or just one's. The folder holds
 * one folder per system, and their pictures are at the address.
 *
 * @module test/ci
 * @example
 * ```sh
 * node test/ci.mjs summary suites https://example.com/suites suite-linux
 * ```
 */
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { RESULTS_FILE } from "./lib/results.mjs";
import { summarize } from "./lib/summary.mjs";

const say = (text) => process.stdout.write(`${text}\n`);

const page = (dir, file) => {
  const html = readFileSync(join(dir, "report.html"), "utf8"),
    embed = (shot) => `data:image/webp;base64,${readFileSync(join(dir, shot)).toString("base64")}`;
  writeFileSync(file, html.replace(/screenshots\/\w+\.webp/g, embed));
};

const summary = (dir, address, only) =>
  readdirSync(dir)
    .filter((system) => !only || system === only)
    .map((system) => ({ system, file: join(dir, system, RESULTS_FILE) }))
    .filter(({ file }) => existsSync(file))
    .map(({ system, file }) =>
      summarize(JSON.parse(readFileSync(file, "utf8")), {
        pictures: address && `${address}/${system}`,
      }),
    )
    .forEach(say);

const main = ([step, ...args]) => {
  switch (step) {
    case "page":
      return page(...args);
    case "summary":
      return summary(...args);
    default:
      throw new Error("Usage: node test/ci.mjs <page | summary>");
  }
};

main(process.argv.slice(2));
