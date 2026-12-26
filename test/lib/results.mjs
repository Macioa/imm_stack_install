/**
 * Keeps a run's results as data beside its report, for GitHub to show (lib/summary.mjs).
 *
 * @module test/lib/results
 * @example
 * ```js
 * import { writeResults } from "./results.mjs";
 * writeResults({ title, checks, commands, setup, finished: true });
 * ```
 */
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { OUTPUT_DIR, REPO_DIR } from "./paths.mjs";

const RESULTS_FILE = "results.json";

/** Posted results are public, so errors lose this computer's folder names and the long details */
const publicItem = ({ detail: _detail, error, ...item }) => ({
  ...item,
  ...(error ? { error: error.replaceAll(REPO_DIR, ".") } : {}),
});

const writeResults = ({ checks, setup, ...results }) =>
  writeFileSync(
    join(OUTPUT_DIR, RESULTS_FILE),
    `${JSON.stringify({ ...results, checks: checks.map(publicItem), setup: setup.map(publicItem) }, null, 2)}\n`,
  );

export { RESULTS_FILE, writeResults };
