// What the tests of the page's scripts share: the server they run against (a body is a file's text, or a value) and how
// they write a unit down.
import assert from "node:assert/strict";

export async function ask(path, body) {
  const response = await fetch(process.env.KITCHEN_SERVER + path, body && { method: "POST", headers: { "Content-Type": "application/json" }, body: typeof body === "string" ? body : JSON.stringify(body) });
  const result = await response.json();
  assert.ok(response.ok, `${path}: ${result.error}`);
  return result;
}

export const m = (kind, width, at, more) => ({ kind, width, at, ...more });
