/**
 * Names the suite before any other module loads, so its project, home and output are its own
 * (lib/paths.mjs reads the name). Import it first.
 *
 * @module test/lib/local/suite
 * @example
 * ```js
 * import "./lib/local/suite.mjs";
 * ```
 */
process.env.E2E_SUITE = "local";
