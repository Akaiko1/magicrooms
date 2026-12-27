// What the tests of the page's scripts share: the server they run against (a body is a file's text, or a value), how they
// write a unit down, and a pointer.
import assert from "node:assert/strict";

export async function ask(path, body) {
  const response = await fetch(process.env.KITCHEN_SERVER + path, body && { method: "POST", headers: { "Content-Type": "application/json" }, body: typeof body === "string" ? body : JSON.stringify(body) });
  const result = await response.json();
  assert.ok(response.ok, `${path}: ${result.error}`);
  return result;
}

export const m = (kind, width, at, more) => ({ kind, width, at, ...more });

// pointers gives a test (t) a window with a pointer: press is the event of one at a point of it (more: the keys held), send
// has it move, and the page draw, or end.
export function pointers(t) {
  let frame = null;
  globalThis.window = new EventTarget();
  globalThis.requestAnimationFrame = (f) => { frame = f; return 1; };
  globalThis.cancelAnimationFrame = () => { frame = null; };
  t.after(() => { delete globalThis.window; delete globalThis.requestAnimationFrame; delete globalThis.cancelAnimationFrame; });
  const press = (clientX, clientY, more) => ({ pointerId: 1, clientX, clientY, ...more });
  return { press, send(type, x, y, more) {
    window.dispatchEvent(Object.assign(new Event(type), press(x, y, more)));
    if (type === "pointermove") frame?.();
  } };
}
