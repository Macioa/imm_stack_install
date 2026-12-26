/**
 * Writes seconds the way the reports show them.
 *
 * @module test/lib/duration
 * @example
 * ```js
 * import { duration } from "./duration.mjs";
 * duration(90); // "1 min 30 s"
 * ```
 */
const duration = (seconds) =>
  seconds < 60
    ? `${seconds.toFixed(1)} s`
    : `${Math.floor(seconds / 60)} min ${Math.round(seconds % 60)} s`;

export { duration };
