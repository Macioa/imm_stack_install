/**
 * Turns results into the report GitHub shows on a run's summary page. GitHub removes styles,
 * scripts and embedded pictures there, so this is plain tables with pictures from an address.
 *
 * @module test/lib/summary
 * @example
 * ```js
 * import { summarize } from "./summary.mjs";
 * summarize(results, { pictures: "https://raw.githubusercontent.com/owner/repo/sha/windows" });
 * ```
 */
import { duration } from "./duration.mjs";
import { escapeHtml } from "./html.mjs";

const PER_ROW = 4;

const mark = ({ passed, warning }) => {
  switch (true) {
    case passed:
      return "✅";
    case !!warning:
      return "⚠️";
    default:
      return "❌";
  }
};

const hasPassed = ({ finished, passed, warnings, count }) =>
  finished && passed + warnings === count;

const headline = ({ passed, warnings, count, finished }) =>
  [
    `${passed} of ${count - warnings} checks passed`,
    ...(warnings ? [`${warnings} warnings (no key or tool)`] : []),
    ...(finished ? [] : ["the run stopped early"]),
  ].join(", ");

const problem = ({ error }) => (error ? `<br><sub>${escapeHtml(error)}</sub>` : "");

const picture = ({ shot, name }, pictures) =>
  shot && pictures
    ? `<a href="${pictures}/${shot}"><img src="${pictures}/${shot}" alt="${escapeHtml(name)}"></a><br>`
    : "";

const cell = (check, pictures) =>
  `<td width="25%" valign="top">${picture(check, pictures)}${mark(check)} ${escapeHtml(check.name)}${problem(check)}</td>`;

const rowsOf = (checks) =>
  checks.flatMap((_check, index) =>
    index % PER_ROW ? [] : [checks.slice(index, index + PER_ROW)],
  );

const checkTable = ([area, checks], pictures) =>
  `<h4>${escapeHtml(area)}</h4>\n<table>${rowsOf(checks)
    .map((row) => `<tr>${row.map((check) => cell(check, pictures)).join("")}</tr>`)
    .join("\n")}</table>`;

const timeTable = (title, rows) =>
  `<details><summary>${title}</summary><table>${rows
    .map(([label, seconds]) => `<tr><td>${label}</td><td>${duration(seconds)}</td></tr>`)
    .join("\n")}</table></details>`;

const commandRow = ({ command, seconds }) => [`<code>${escapeHtml(command)}</code>`, seconds];

const setupRow = (item) => [
  `${mark({ passed: !item.error })} ${escapeHtml(item.name)}${problem(item)}`,
  item.seconds,
];

const notTestedList = ({ why, items }) =>
  `<details><summary>Not tested</summary><p>${why}</p><ul>${items
    .map(([name, reason]) => `<li>${name}: ${reason}</li>`)
    .join("")}</ul></details>`;

const summarize = (results, { pictures = "" } = {}) => {
  const { os, checks, commands, setup, notTested } = results,
    areas = Object.entries(Object.groupBy(checks, ({ area }) => area));
  return [
    `<h3>${mark({ passed: hasPassed(results) })} ${escapeHtml(os)}: ${headline(results)}</h3>`,
    ...areas.map((area) => checkTable(area, pictures)),
    timeTable("Time per imm_stack_install command", commands.map(commandRow)),
    timeTable("Setup", setup.map(setupRow)),
    notTestedList(notTested),
  ].join("\n");
};

export { summarize, headline, hasPassed };
