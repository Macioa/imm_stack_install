/**
 * Writes report.html and results.json: what works, with screenshots, and how long each command took.
 *
 * @module test/lib/report
 * @example
 * ```js
 * import { writeReport } from "./report.mjs";
 * writeReport({ setup, commands, checks, expected: CHECKS });
 * ```
 */
import { writeFileSync } from "node:fs";
import { arch, release } from "node:os";
import { join } from "node:path";
import { duration } from "./duration.mjs";
import { escapeHtml } from "./html.mjs";
import { OUTPUT_DIR } from "./paths.mjs";
import { STYLE, VIEWER } from "./report_assets.mjs";
import { writeResults } from "./results.mjs";

const OS_NAMES = { win32: "Windows", darwin: "macOS", linux: "Linux" };

const NOT_TESTED = {
  why: "These need more than one container. The local suite (test/local.mjs) covers them.",
  items: [
    ["Log streams", "need a Kafka server"],
    ["Queues shared by a cluster", "need three servers"],
    ["Postgres, time series and vector databases", "need a database server"],
    ["Infisical", "needs its own server; the test gives the app its keys directly"],
  ],
};

const total = (items) => items.reduce((sum, { seconds }) => sum + seconds, 0);

const checkbox = (passed, name) =>
  `<input type="checkbox" onclick="return false" aria-label="${escapeHtml(name)}"${passed ? " checked" : ""}>`;

const picture = ({ shot, name }) =>
  shot ? `<a href="${shot}"><img src="${shot}" alt="${escapeHtml(name)}" loading="lazy"></a>` : "";

/** A check without its key is a warning: it did not run, so it gets no checkbox */
const mark = ({ passed, warning, name }) =>
  warning
    ? `<span class="warn mark" role="img" aria-label="Warning">⚠</span>`
    : checkbox(passed, name);

const problem = ({ error, warning }) =>
  error ? `<small class="${warning ? "warn" : "bad"}">${escapeHtml(error)}</small>` : "";

const checkCard = (check) =>
  `<li>${picture(check)}<div class="label">${mark(check)}<span>${escapeHtml(check.name)}${problem(check)}</span></div></li>`;

const section = ([area, checks]) =>
  `<section><h2>${escapeHtml(area)}</h2><ul class="cards">${checks.map(checkCard).join("")}</ul></section>`;

/** An area this small would leave most of a full row empty, so it sits beside the tables */
const isSmall = ([_area, checks]) => checks.length < 4;

const timeRow = (label, seconds) => `<tr><td>${label}</td><td>${duration(seconds)}</td></tr>`;

/** Init's dependency step gets its own row, so the command's time is the generating alone */
const commandRows = ({ command, seconds, dependencies = 0 }) =>
  timeRow(`<code>${escapeHtml(command)}</code>`, seconds - dependencies) +
  (dependencies
    ? timeRow("↳ linking the bundled dependencies into the project", dependencies)
    : "");

const commandTable = (
  commands,
) => `<section class="times"><h2>Time per imm_stack_install command</h2>
<table><thead><tr><th>Command</th><th>Time</th></tr></thead>
<tbody>${commands.map(commandRows).join("")}</tbody>
<tfoot>${timeRow("Total", total(commands))}</tfoot></table></section>`;

const setupList = (setup) =>
  `<section><h2>Setup</h2><ul class="rows">${setup
    .map(
      ({ name, note, seconds, error }) =>
        `<li>${checkbox(!error, name)}<span>${escapeHtml(name)}<small>${escapeHtml(note || "")}</small>${problem({ error })}</span><small class="time">${duration(seconds)}</small></li>`,
    )
    .join("")}</ul></section>`;

const notTestedList = ({ why, items }) =>
  `<section><h2>Not tested</h2><p>${why}</p><ul class="rows">${items
    .map(([name, reason]) => `<li><span>${name}<small>${reason}</small></span></li>`)
    .join("")}</ul></section>`;

/** Checks the run never reached are listed as not passed, so a short run cannot look complete */
const withUnreached = (expected, checks) =>
  expected.map(
    ({ area, name }) =>
      checks.find((check) => check.name === name) || {
        area,
        name,
        passed: false,
        error: "Not reached",
      },
  );

/** Warnings are counted on their own: a check without its key neither passed nor failed */
const summary = ({ passed, warnings, count }) => {
  const ran = count - warnings,
    failed = ran - passed,
    note = warnings ? `<p class="summary warn">${warnings} warnings: no key or tool</p>` : "";
  return failed
    ? `<p class="summary bad">${passed} of ${ran} checks passed, ${failed} failed</p>${note}`
    : `<p class="summary good">All ${ran} checks passed</p>${note}`;
};

const writeReport = ({
  setup,
  commands,
  checks,
  expected,
  title = "Immutable Stack installer test report",
  notTested = NOT_TESTED,
  finishedAt = new Date(),
  finished = false,
  commit = null,
  notPostable = "",
}) => {
  const all = withUnreached(expected, checks),
    counts = {
      passed: all.filter(({ passed }) => passed).length,
      warnings: all.filter(({ warning }) => warning).length,
      count: all.length,
    },
    areas = Object.entries(Object.groupBy(all, ({ area }) => area)),
    file = join(OUTPUT_DIR, "report.html"),
    os = `${OS_NAMES[process.platform] || process.platform} ${release()} (${arch()})`;
  writeFileSync(
    file,
    `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>${title}</title><style>${STYLE}</style></head><body>
<header><h1>${title}</h1>${summary(counts)}<p>${finishedAt.toLocaleString("en-US")} on ${escapeHtml(os)}</p></header>
${areas
  .filter((area) => !isSmall(area))
  .map(section)
  .join("")}
<div class="columns">${areas.filter(isSmall).map(section).join("")}${commandTable(commands)}${setupList(setup)}${notTestedList(notTested)}</div>
${VIEWER}</body></html>\n`,
  );
  writeResults({
    ...{ title, os, finishedAt, finished, commit, notPostable, ...counts },
    ...{ checks: all, commands, setup, notTested },
  });
  return { file, ...counts };
};

export { writeReport };
