// A size's field (web/dom.js, measure) in a page of no more than it needs: what is typed is taken, or stays with the
// reason, whatever the plan does meanwhile.
import { test } from "node:test";
import assert from "node:assert/strict";

class Element extends EventTarget {
  constructor() { super(); Object.assign(this, { children: [], attributes: {}, value: "", textContent: "", isConnected: true }); }
  setAttribute(name, value) { this.attributes[name] = value; }
  removeAttribute(name) { delete this.attributes[name]; }
  append(...nodes) { this.children.push(...nodes); }
  blur() { this.dispatchEvent(new Event("blur")); }
  select() {}
}
globalThis.document = { createElement: () => new Element(), getElementById: () => new Element() };
const { entry, fieldNote, measure } = await import("../web/dom.js");
const { MoveFeedback } = await import("../web/hands.js");
const { Inspector } = await import("../web/inspector.js");

test("a key release and a late refusal cannot overwrite the next move", () => {
  let marks;
  const moves = new MoveFeedback((refs) => { marks = refs; }, 1000);
  const first = moves.request("ArrowLeft");
  first(["sink"]);
  assert.deepEqual(marks, ["sink"]);
  moves.release("ArrowRight");
  assert.deepEqual(marks, ["sink"]);
  moves.reset();
  first(["sink"]);
  assert.deepEqual(marks, []);
  const next = moves.request("ArrowLeft");
  next(["sink"]);
  moves.reset(["door"]);
  moves.release("ArrowLeft");
  next(["sink"]);
  assert.deepEqual(marks, ["door"]);
});

test("inspector rotation and typed distance mark obstacles until another attempt or expiry", async () => {
  let marks;
  const moves = new MoveFeedback((refs) => { marks = refs; }, 0);
  const session = { spec: { items: [{ kind: "dining" }] }, layout: {
    moduleAt: () => ({ width: 0.6 }), lineOf: () => ({}), startLimits: () => [0, 3], nearLimits: (_, limits) => limits,
  } };
  const edits = {
    turn: (_, mark) => mark?.(["door"]),
    unitAt: (_, value, mark) => { mark?.(["radiator"]); return "A radiator is in its way"; },
  };
  const app = { moves, session, edits, tell: (answer) => answer, selection: { type: "chair", item: 0, chair: 0 } };
  const inspector = new Inspector(app), settle = () => new Promise((done) => setTimeout(done));
  const rotate = inspector.chairParts()[0].make().children.find((button) => button.textContent === "Rotate");
  rotate.onclick();
  assert.deepEqual(marks, ["door"], "Rotate marks the obstruction");
  await settle();
  assert.deepEqual(marks, [], "the mark expires with the notice");
  app.selection = { type: "module", run: 0, index: 0 };
  const field = inspector.unitPlace().make().fields[0], input = field.children[1].children[0];
  input.value = "1200";
  input.dispatchEvent(new Event("input"));
  input.blur();
  assert.deepEqual(marks, ["radiator"], "a distance committed on blur marks the obstruction");
  inspector.box.dispatchEvent(new Event("input"));
  assert.deepEqual(marks, []);
});

test("what is typed in a size is taken or stays with the reason", async () => {
  const asked = [], away = [], note = fieldNote((why) => away.push(why));
  const range = [0.4, 0.9];
  const field = measure({ label: "Width", range: () => range, note, commit: (size) => new Promise((answer) => { asked.push({ size, answer }); }) });
  const input = field.children[1].children[0], event = (name, more) => input.dispatchEvent(Object.assign(new Event(name), more));
  const type = (text) => { input.value = text; event("input"); }, settle = () => new Promise((done) => { setTimeout(done); });
  const is = (text, why) => assert.deepEqual([input.value, note.textContent, "aria-invalid" in input.attributes, "title" in input.attributes], [text, why, !!why, !!why]);
  field.show(0.6);
  is(600, "");

  type("650");
  field.show(0.7);
  is("650", ""); // being typed, it outlives a change of the plan
  input.blur();
  field.show(0.65);
  asked[0].answer(null);
  await settle();
  assert.equal(asked[0].size, 0.65);
  is(650, "");

  type("700");
  event("change");
  type("950");
  asked[1].answer("There is no room for it there");
  await settle();
  is("950", ""); // an answer is of the size it was asked for, not of the one typed since
  input.blur();
  is("950", "Width 950: from 400 to 900 mm");
  field.show(0.65);
  is("950", "Width 950: from 400 to 900 mm");
  range[1] = 1.2;
  field.show(0.65);
  is("950", "Width 950: fits now: press Enter to set it");
  event("keydown", { key: "Enter" });
  asked[2].answer("There is no room for it there");
  await settle();
  field.show(0.8);
  is("950", "Width 950: there is no room for it there");
  event("keydown", { key: "Escape" });
  is(800, "");

  type("650.5");
  event("keydown", { key: "Enter" });
  is("650.5", "Width 650.5: whole millimetres"); // not asked for
  event("keydown", { key: "Escape" });

  for (const key of ["ArrowUp", "ArrowUp"]) event("keydown", { key });
  assert.deepEqual([input.value, asked.length], [820, 3]);
  event("keyup", { key: "ArrowUp" });
  assert.equal(asked[3].size, 0.82); // once, where the key was let go
  field.show(0.8, "Set by the worktop");
  assert.deepEqual([input.disabled, field.title], [true, "Set by the worktop"]);

  asked[3].answer(null);
  await settle();
  field.show(0.8);
  type("800");
  event("change");
  is(800, "");
  assert.equal(asked.length, 4); // the size it has already

  type("900");
  event("change");
  field.isConnected = false; // something else is selected meanwhile
  asked[4].answer("There is no room for it there");
  await settle();
  assert.deepEqual(away, ["Width 900: there is no room for it there"]);

  // A colour it has may come to another finish: that is asked for again.
  const code = new Element(), colours = [];
  entry(code, { read: (value) => ({ value }), commit: async (value) => { colours.push(value); } }).show("#AABBCC");
  for (const name of ["input", "change"]) code.dispatchEvent(new Event(name));
  assert.deepEqual(colours, ["#AABBCC"]);
});
