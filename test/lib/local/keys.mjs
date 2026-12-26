/**
 * Which keys a check needs. Only key names are looked at, never their values.
 *
 * @module test/lib/local/keys
 * @example
 * ```js
 * import { keysOf, needKeys } from "./keys.mjs";
 * const needs = needKeys(keysOf("paypal", ["CLIENT_ID", "SECRET"]));
 * ```
 */
const keysOf = (group, names) => names.map((name) => `${group.toUpperCase()}_${name}`);

const needKeys =
  (wanted) =>
  ({ names }) => {
    const missing = wanted.filter((name) => !names.includes(name));
    return missing.length ? `No key: ${missing.join(", ")}` : null;
  };

export { keysOf, needKeys };
