/**
 * Runs checks one at a time, each in its own signed-out window, and takes their pictures.
 *
 * A check is { area, name, run, needs, blank }. run throws when it fails. needs returns what is
 * missing (a key, Docker), which makes the check a warning, or nothing. blank opens an empty window.
 * The picture is of the check's window, or of the one run returns.
 *
 * @module test/lib/run_checks
 * @example
 * ```js
 * import { runCheckList } from "./run_checks.mjs";
 * const results = await runCheckList(CHECKS, CHECKS, { newPage, onCheck });
 * ```
 */
import { join } from "node:path";
import { stripVTControlCharacters } from "node:util";
import { screenshot } from "./browser.mjs";
import { LOGS_DIR, SHOTS_DIR } from "./paths.mjs";

const slug = (text) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_|_$/g, "");

/** The error's first line; Playwright's call log goes to the results file only */
const reason = ({ message }) => stripVTControlCharacters(message).split("\n")[0];

/** A failed check's picture, of its newest window, goes with the logs: screenshots/ shows what works */
const tryCheck = async ({ area, name, run }, page, { file, ...context }) => {
  try {
    const shown = (await run({ page, ...context })) || page;
    await screenshot(shown, join(SHOTS_DIR, file));
    return { area, name, passed: true, shot: `screenshots/${file}` };
  } catch (error) {
    await screenshot(page.context().pages().at(-1), join(LOGS_DIR, `failed_${file}`)).catch(
      () => null,
    );
    return { area, name, passed: false, error: reason(error), detail: error.message };
  }
};

const inNewWindow = async (check, context) => {
  const page = await context.newPage(check),
    result = await tryCheck(check, page, context);
  await page.context().close();
  return result;
};

const runCheck = async (check, number, context) => {
  const { area, name, needs = () => null } = check,
    missing = needs(context),
    file = `${String(number).padStart(2, "0")}_${slug(name)}.webp`;
  return missing
    ? { area, name, passed: false, warning: true, error: missing }
    : inNewWindow(check, { ...context, file });
};

/** Pictures are numbered by a check's place in all; later checks read rows earlier ones leave */
const runCheckList = (all, picked, { onCheck = () => null, ...context }) =>
  picked.reduce(async (earlier, check) => {
    const done = await earlier,
      result = await runCheck(check, all.indexOf(check) + 1, context);
    onCheck(result);
    return [...done, result];
  }, Promise.resolve([]));

export { runCheckList };
