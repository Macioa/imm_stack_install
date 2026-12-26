/**
 * JSON over HTTP, for the emulators, Infisical and the deployed API.
 *
 * @module test/cloud/lib/http
 * @example
 * ```js
 * import { request } from "./http.mjs";
 * const { status, body } = await request("http://localhost:4588/health");
 * await request(url, { method: "POST", json: { title: "hello" }, headers: { host: "app.local" } });
 * ```
 */
import { request as httpRequest } from "node:http";

const parsed = (text) => {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
};

const readAnswer = (done) => (response) => {
  const chunks = [];
  response.on("data", (chunk) => chunks.push(chunk));
  response.on("end", () =>
    done({ status: response.statusCode, body: parsed(Buffer.concat(chunks).toString()) }),
  );
};

/** Not fetch: it refuses to send a host header, which cloud ingress routes by */
const request = (url, { method = "GET", json, headers = {}, timeout = 30_000 } = {}) =>
  new Promise((done, fail) => {
    const content = json === undefined ? "" : JSON.stringify(json),
      length = Buffer.byteLength(content),
      type = "application/json",
      sent = httpRequest(
        url,
        {
          method,
          timeout,
          headers: { accept: type, "content-type": type, "content-length": length, ...headers },
        },
        readAnswer(done),
      );
    sent.on("timeout", () => sent.destroy(new Error(`${url} took too long`)));
    sent.on("error", fail);
    sent.end(content);
  });

/** The body of a 2xx answer; anything else is an error that quotes it */
const expectOk = async (url, options = {}) => {
  const { status, body } = await request(url, options);
  if (status >= 200 && status < 300) return body;
  throw new Error(
    `${options.method || "GET"} ${url}: ${status} ${JSON.stringify(body).slice(0, 400)}`,
  );
};

export { request, expectOk };
