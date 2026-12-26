#!/usr/bin/env node
/**
 * Posts the last local run (test/local.mjs) to this branch's pull request: a comment with the
 * results, and the "Local suite" check. Commits nothing. Needs the GitHub CLI, logged in.
 *
 * The comment has no screenshots, because GitHub only shows pictures that are uploaded somewhere.
 *
 * Usage: node test/post.mjs [--preview]
 * --preview prints the comment and posts nothing.
 *
 * @module test/post
 * @example
 * ```sh
 * node test/post.mjs
 * ```
 */
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { REPO_DIR, TEST_DIR } from "./lib/paths.mjs";
import { RESULTS_FILE } from "./lib/results.mjs";
import { hasPassed, headline, summarize } from "./lib/summary.mjs";

const FILE = join(TEST_DIR, "output", "local", RESULTS_FILE);

const say = (text) => process.stdout.write(`${text}\n`);

const fail = (text) => {
  say(text);
  process.exitCode = 1;
};

const gh = (args, input) =>
  execFileSync("gh", args, { cwd: REPO_DIR, encoding: "utf8", input }).trim();

const findPullRequest = () => JSON.parse(gh(["pr", "view", "--json", "number,headRefOid"]));

/** Why these results can't stand for the pull request, if they can't */
const problemWith = ({ commit, notPostable }, headRefOid) => {
  switch (true) {
    case !commit:
      return notPostable;
    case commit !== headRefOid:
      return `the run tested ${commit.slice(0, 7)}, the pull request is at ${headRefOid.slice(0, 7)}`;
    default:
      return null;
  }
};

const addComment = (number, comment) =>
  gh(["pr", "comment", String(number), "--body-file", "-"], comment);

const setCheck = (results, url) => {
  gh([
    "api",
    `repos/{owner}/{repo}/statuses/${results.commit}`,
    ...["-f", "context=Local suite"],
    ...["-f", `state=${hasPassed(results) ? "success" : "failure"}`],
    ...["-f", `description=${headline(results)}`],
    ...["-f", `target_url=${url}`],
  ]);
  return url;
};

const post = (results, comment) => {
  const { number, headRefOid } = findPullRequest(),
    problem = problemWith(results, headRefOid);
  if (problem) return fail(`Not posted: ${problem}`);
  say(`Posted: ${setCheck(results, addComment(number, comment))}`);
};

const main = () => {
  if (!existsSync(FILE)) return fail("No local results yet: run node test/local.mjs first");
  const results = JSON.parse(readFileSync(FILE, "utf8")),
    comment = `## Local suite\n${summarize(results)}`;
  return process.argv.includes("--preview") ? say(comment) : post(results, comment);
};

main();
