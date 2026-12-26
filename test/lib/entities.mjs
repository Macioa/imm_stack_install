/**
 * The three sample entities, one per kind of access, and the edits that turn a fresh genfile
 * into each of them.
 *
 * - announcement: no auth, anyone can use it
 * - report: auth, needs the "reports" access tag
 * - invoice: owned auth, each row belongs to one account (this kind has no live updates)
 *
 * @module test/lib/entities
 * @example
 * ```js
 * import { ENTITIES, fillGenfile } from "./entities.mjs";
 * fillGenfile(PROJECT_DIR, ENTITIES[0]);
 * ```
 */
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const REPORT_TAG = "reports";

const ENTITIES = [
  { name: "announcement", fields: { title: "string", body: "text" } },
  { name: "report", fields: { title: "string", body: "text" }, tag: REPORT_TAG },
  { name: "invoice", fields: { customer: "string", amount: "integer" }, owned: true },
];

/** Swaps text that has to be there, so a changed template fails here and not later */
const swap = (content, from, to) => {
  const next = content.replace(from, to);
  if (next === content) throw new Error(`Nothing to replace for ${from}`);
  return next;
};

const EXAMPLE_FIELDS = /\n\s*example1: integer;\n\s*example2: string;\n\s*example3: float;/;
const LIVE_BLOCK = /\n {4}live: \{[\s\S]*?\n {4}\},/;
const LIVE_REQUESTS_BLOCK = /\n {4}liveRequests: \{[\s\S]*?\n {4}\},/;

const withFields = (fields) => (content) =>
  swap(
    content,
    EXAMPLE_FIELDS,
    Object.entries(fields)
      .map(([name, type]) => `\n    ${name}: ${type};`)
      .join(""),
  );

const withTag = (tag) => (content) =>
  tag ? swap(content, /auth_tags: \[\]/g, `auth_tags: ["${tag}"]`) : content;

const withOwner = (owned) => (content) =>
  owned
    ? [
        ["tenant: false", "tenant: true"],
        [LIVE_BLOCK, ""],
        [LIVE_REQUESTS_BLOCK, ""],
      ].reduce((text, [from, to]) => swap(text, from, to), content)
    : content;

const fillGenfile = (dir, { name, fields, tag, owned }) => {
  const file = join(dir, `.genfile_${name}.ts`),
    edits = [withFields(fields), withTag(tag), withOwner(owned)];
  writeFileSync(
    file,
    edits.reduce((content, edit) => edit(content), readFileSync(file, "utf8")),
  );
};

export { ENTITIES, REPORT_TAG, fillGenfile, swap };
