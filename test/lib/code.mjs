/**
 * Names the commit a run tested, so its results are only posted to a pull request of that commit.
 *
 * @module test/lib/code
 * @example
 * ```js
 * import { currentCommit, isCommitted } from "./code.mjs";
 * if (isCommitted()) console.log(currentCommit());
 * ```
 */
import { execFileSync } from "node:child_process";
import { REPO_DIR } from "./paths.mjs";

const git = (...args) => execFileSync("git", args, { cwd: REPO_DIR, encoding: "utf8" }).trim();

const currentCommit = () => git("rev-parse", "HEAD");

/** Whether git's files are unchanged on disk, so a run tests what currentCommit names */
const isCommitted = () => !git("status", "--porcelain", "--untracked-files=no");

export { currentCommit, isCommitted };
