/**
 * A plain page with a check's results, for what has no page of its own to photograph.
 *
 * @module test/lib/local/evidence
 * @example
 * ```js
 * import { evidence } from "./evidence.mjs";
 * await evidence(page, "Cluster", [["Servers", "3"]]);
 * ```
 */
import { escapeHtml } from "../html.mjs";

const STYLE = `body { font: 20px/1.5 system-ui, sans-serif; margin: 48px; color: #1d242d; background: #fff; }
h1 { font-size: 30px; margin: 0 0 24px; } table { border-collapse: collapse; width: 100%; }
td { border-top: 1px solid #d9dee5; padding: 12px 16px 12px 0; vertical-align: top; }
td:first-child { color: #5c6673; width: 40%; }`;

const line = ([name, value]) =>
  `<tr><td>${escapeHtml(String(name))}</td><td>${escapeHtml(String(value))}</td></tr>`;

const evidence = async (page, title, lines) => {
  await page.goto("about:blank");
  return page.setContent(
    `<style>${STYLE}</style><h1>${escapeHtml(title)}</h1><table>${lines.map(line).join("")}</table>`,
  );
};

export { evidence };
