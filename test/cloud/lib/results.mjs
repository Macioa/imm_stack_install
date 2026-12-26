/**
 * Runs checks in order and keeps what happened: passed, failed or blocked. A failed check that
 * others need blocks the ones after it; checks marked always still run, to clean up. A step
 * marked isSetup only prepares the next checks: it is printed, and is not a result.
 *
 * @module test/cloud/lib/results
 * @example
 * ```js
 * import { runChecks, saveResults } from "./results.mjs";
 * const results = await runChecks(checks, { cloud: "aws", stage: "staging" });
 * saveResults("aws", results);
 * ```
 */
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { OUTPUT_DIR } from "./exec.mjs";

const MARKS = { passed: "PASS", failed: "FAIL", blocked: "SKIP", setup: "STEP" };

const COLOURS = new RegExp(`${String.fromCharCode(27)}\\[[0-9;]*m`, "g");

const firstLines = (text) => text.replace(COLOURS, "").split("\n").slice(0, 30).join("\n");

const outcome = async ({ run }) => {
  try {
    return { status: "passed", detail: String(await run()) };
  } catch ({ message }) {
    return { status: "failed", detail: firstLines(message) };
  }
};

const say = ({ stage, name, status, seconds, detail }) => {
  const [line] = detail.split("\n");
  console.log(`${MARKS[status]}  ${stage}: ${name} (${seconds}s)  ${line.slice(0, 160)}`);
};

const runCheck = async (check, blockedBy) => {
  const began = Date.now(),
    result =
      blockedBy && !check.always
        ? { status: "blocked", detail: `needs: ${blockedBy}` }
        : await outcome(check);
  return { ...result, name: check.name, seconds: Math.round((Date.now() - began) / 1000) };
};

const runChecks = async (checks, { cloud, stage }) => {
  const { results } = await checks.reduce(
    async (earlier, check) => {
      const { results: done, blockedBy } = await earlier,
        result = { cloud, stage, ...(await runCheck(check, blockedBy)) },
        blocks = check.required && result.status === "failed";
      say(check.isSetup ? { ...result, status: "setup" } : result);
      return {
        results: check.isSetup ? done : [...done, result],
        blockedBy: blockedBy || (blocks ? check.name : ""),
      };
    },
    Promise.resolve({ results: [], blockedBy: "" }),
  );
  return results;
};

const row = ({ stage, name, status, seconds, detail }) =>
  `| ${stage} | ${name} | ${MARKS[status]} | ${seconds} | ${detail.replace(/\s+/g, " ").replaceAll("|", "\\|").slice(0, 300)} |`;

const saveResults = (cloud, results) => {
  const table = ["| Stage | Check | Result | Seconds | Detail |", "|---|---|---|---|---|"];
  mkdirSync(OUTPUT_DIR, { recursive: true });
  writeFileSync(join(OUTPUT_DIR, `${cloud}.json`), JSON.stringify(results, null, 2));
  writeFileSync(
    join(OUTPUT_DIR, `${cloud}.md`),
    [`# ${cloud}`, "", ...table, ...results.map(row), ""].join("\n"),
  );
};

export { runChecks, saveResults };
