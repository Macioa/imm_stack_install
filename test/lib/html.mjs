/**
 * Makes text safe to put in a page or an attribute.
 *
 * @module test/lib/html
 * @example
 * ```js
 * import { escapeHtml } from "./html.mjs";
 * escapeHtml("<b>"); // "&#60;b&#62;"
 * ```
 */
const escapeHtml = (text) => String(text).replace(/[&<>"]/g, (char) => `&#${char.charCodeAt(0)};`);

export { escapeHtml };
