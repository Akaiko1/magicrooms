// A size's field (web/dom.js, measure) in a page of no more than it needs: what is typed is taken, or stays with the
// reason, whatever the plan does meanwhile.
import { test } from "node:test";
import assert from "node:assert/strict";

class Element extends EventTarget {
  constructor(tag = "") { super(); Object.assign(this, { tagName: tag.toUpperCase(), children: [], attributes: {}, dataset: {}, value: "", textContent: "", isConnected: true }); }
  setAttribute(name, value) { this.attributes[name] = value; }
  removeAttribute(name) { delete this.attributes[name]; }
  append(...nodes) { for (const node of nodes) this.insertBefore(node, null); }
  insertBefore(node, before) { // of an element or a text
    if (node instanceof Element) {
      node.parent?.children.splice(node.parent.children.indexOf(node), 1);
      node.parent = this;
    }
    this.children.splice(before ? this.children.indexOf(before) : this.children.length, 0, node);
  }
  // Taken out, what has the keys loses them, as in Chrome.
  remove() {
    this.parent.children.splice(this.parent.children.indexOf(this), 1);
    if (this.querySelectorAll("input").includes(document.activeElement)) document.activeElement.blur();
  }
  querySelectorAll(selector) {
    const all = this.children.filter((node) => node instanceof Element).flatMap((node) => [node, ...node.querySelectorAll("*")]);
    return selector === "*" ? all : all.filter((node) => (selector.startsWith(".") ? node.className === selector.slice(1) : node.tagName === selector.toUpperCase()));
  }
  blur() { this.dispatchEvent(new Event("blur")); }
  select() {}
  contains(node) { return node === document.activeElement; } // what has the keys is in every part of the page
  replaceChildren(...nodes) { this.children = nodes; }
}
globalThis.document = { createElement: (tag) => new Element(tag), getElementById: () => new Element() };
const { entry, fieldNote, keyed, lengths, measure } = await import("../web/dom.js");
const { MoveFeedback } = await import("../web/hands.js");
const { Inspector } = await import("../web/inspector.js");
const { elevationView } = await import("../web/plan.js");
const { Finishes } = await import("../web/finishes.js");
const { ownTarget } = await import("../web/edit.js");

test("an elevation shifts the neighbours in the proposed layout and clears the shift", () => {
  const face = new Element(), classes = new Set();
  face.dataset = { run: "0", index: "1" };
  face.classList = { add: (c) => classes.add(c), remove: (...all) => all.forEach((c) => classes.delete(c)),
    toggle: (c, on) => on ? classes.add(c) : classes.delete(c) };
  const sheet = { dataset: { wall: "0" }, querySelector: () => null, querySelectorAll: () => [face] };
  const root = { querySelectorAll: (selector) => selector.startsWith("svg") ? [sheet] : selector === ".moved" && classes.has("moved") ? [face] : [] };
  const wall = { length: 4, origin: { x: 4, y: 0 }, dir: { x: 0, y: 1 }, normal: { x: -1, y: 0 } };
  const view = elevationView(root, { walls: [wall] });
  const moves = [{ ref: { type: "module", run: 0, index: 1 }, from: { x: 4, y: 1.6 }, to: { x: 4, y: 1.8 } }];
  const feedback = new MoveFeedback(() => {}, 0);
  for (const ok of [true, false]) {
    const draft = feedback.preview(view, { moves, shapes: [], ok }, { blockers: [] });
    assert.equal(face.attributes.transform, "translate(-200 0)");
    assert.equal(classes.has("refused"), !ok);
    draft.clear();
    assert.equal(face.attributes.transform, undefined);
    assert.equal(classes.size, 0);
  }
});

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
  // What can be done with a thing, or the shapes it comes in, changed: its buttons are others, not the ones there were.
  const actions = (...labels) => inspector.actions(labels.map((label) => ({ label, title: label }))), box = new Element();
  for (const part of [actions("Rotate", "Delete"), actions("Rotate", "Mirror", "Delete"), actions("Delete")]) keyed(box, [{ ...part, key: part.name }]);
  assert.deepEqual(box.children.map((row) => row.children.map(({ textContent, title }) => [textContent, title])), [[["Delete", "Delete"]]]);
  assert.notEqual(inspector.itemShape([{ shape: "oval" }], {}, {}).name, inspector.itemShape([{ shape: "quadrant" }], {}, {}).name);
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

test("a size stays in preview until confirmed, corrected or cancelled", async () => {
  const refused = "Table would hit the door", note = fieldNote(), commits = [], notices = [];
  let shown;
  const field = measure({ label: "Width", range: () => [0.5, 3], note,
    preview: (width) => {
      shown = width;
      return { why: width > 1.3 ? refused : "", clear: () => { shown = null; } };
    },
    commit: async (width) => { commits.push(width); return width > 1.3 ? refused : null; },
    rejected: (why) => notices.push(why),
  });
  const input = field.children[1].children[0], type = (text) => { input.value = text; input.dispatchEvent(new Event("input")); };
  const press = (key) => input.dispatchEvent(Object.assign(new Event("keydown"), { key }));
  field.show(1.2);
  for (const confirm of [() => press("Enter"), () => input.blur()]) {
    const before = commits.length;
    type("1400");
    assert.deepEqual([input.value, shown, commits.length], ["1400", 1.4, before]);
    assert.match(note.textContent, /1400.*door/);
    confirm();
    await Promise.resolve();
    assert.deepEqual([input.value, shown, note.textContent, notices.at(-1)], [1200, null, "", refused]);
    assert.equal(commits.length, before + 1);
  }
  type("1400");
  type("1300");
  assert.deepEqual([shown, note.textContent], [1.3, ""]);
  press("Escape");
  assert.deepEqual([input.value, shown], [1200, null]);
  type("4000");
  assert.match(note.textContent, /from 500 to 3000/);
  input.blur();
  assert.equal(input.value, 1200);
  assert.deepEqual(commits, [1.4, 1.4]);
  type("1300");
  press("Enter");
  field.show(1.3);
  await Promise.resolve();
  assert.deepEqual([input.value, shown, commits.at(-1)], [1300, null, 1.3]);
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

  // A colour typed on a board and not taken yet, as the plan comes: the board goes with what it is of, and the colour
  // is taken for that on closing; with that gone (the unit, its fronts, the plan it was of), the colour goes too, not to
  // what is in its place now.
  const unit = (index) => ({ type: "module", run: 0, index }), taken = [], same = (ref) => ref, own = (index) => ownTarget("fronts", unit(index));
  const board = Object.assign(Object.create(Finishes.prototype), { asked: [], note: { left() {} }, from: { focus() {} }, preview() {}, show() {},
    session: { spec: { finishes: { fronts: {} } }, layout: { ownTargetOf: (surface, ref) => ref && ref.index < 2 ? ownTarget(surface, ref) : null } } }); // unit 2 has no fronts: a washer
  board.code = entry(code, { read: (value) => ({ value }), commit: async (value) => { taken.push([board.surface, value]); } });
  for (const [target, now, project, want] of [[own(0), () => null, 1, []], [own(2), same, 1, []], ["fronts", same, 2, []],
    [own(1), () => unit(0), 1, [[own(0), "#112233"]]], ["fronts", same, 1, [["fronts", "#112233"]]]]) {
    taken.length = 0;
    board.surface = target;
    board.project = 1;
    board.session.project = project;
    board.code.show("#AABBCC");
    code.value = "#112233";
    code.dispatchEvent(new Event("input"));
    document.activeElement = code;
    board.follow(now);
    board.close();
    assert.deepEqual([taken, board.surface], [want, null]);
  }
});

// A size typed and not taken yet in a field of the plan's own (the room's), as another plan comes in place of it and its
// fields go (keyed): the field losing the keys as it goes asks nothing of the plan that came. One that stays is taken.
test("lengths typed in one field are asked for by Enter or the button alone, and stay with the reason", async () => {
  const asked = [], note = fieldNote();
  let shown = null, why = null;
  const box = lengths({ label: () => "From the left", title: () => "", name: "places", button: "Add", note, commit: async (all) => { asked.push(all); return why; },
    preview: (all) => { shown = all; return { why: all[0] > 3 ? "past the end" : "", clear: () => { shown = null; } }; } });
  const [field, button] = box.children, input = field.children[1].children[0], settle = () => new Promise((done) => { setTimeout(done); });
  const type = (text) => { input.value = text; input.dispatchEvent(new Event("input")); }, press = (key) => input.dispatchEvent(Object.assign(new Event("keydown"), { key }));
  box.show("1700");
  type("1200, 2000");
  assert.deepEqual([shown, note.textContent], [[1.2, 2], ""]);
  for (const leave of ["change", "blur"]) input.dispatchEvent(new Event(leave));
  box.show("1700"); // the plan changed meanwhile
  assert.deepEqual([input.value, shown, asked], ["1200, 2000", null, []]); // what is typed waits, shown again with the keys
  input.dispatchEvent(new Event("focus"));
  assert.deepEqual(shown, [1.2, 2]);
  for (const ask of [() => press("Enter"), () => button.onclick()]) {
    type("1200;2000 2600");
    ask();
    await settle();
    assert.deepEqual([asked.splice(0), input.value, shown], [[[1.2, 2, 2.6]], "", null]);
  }
  type("3200");
  assert.equal(note.textContent, "past the end");
  why = "It is past the wall's end";
  press("Enter");
  await settle();
  assert.deepEqual([asked.splice(0), input.value, note.textContent], [[[3.2]], "3200", why]);
  type("1.2 m");
  press("Enter");
  assert.match(note.textContent, /whole millimetres/);
  press("Escape");
  assert.deepEqual([input.value, note.textContent, asked], ["", "", []]);
  // Nothing typed, or taken away again: the button alone puts one in the middle.
  press("Enter");
  for (const [text, said] of [["1200", ""], ["", ""], [", ", /whole millimetres/], [" ", /whole millimetres/]]) {
    type(text);
    if (text === " ") button.onclick();
    else if (text !== "1200") press("Enter");
    await settle();
    assert.match(note.textContent, said || /^$/);
    assert.deepEqual([asked, shown], [[], text === "1200" ? [1.2] : null]);
  }
  press("Escape");
  for (let i = 0; i < 2; i++) button.onclick(); // twice before the answer: once
  await settle();
  assert.deepEqual([asked, note.textContent], [[[]], why]);
});

test("a size typed in a field that goes with its plan asks nothing", async () => {
  const asked = [], box = new Element(), note = fieldNote();
  const width = (project) => ({ key: `${project}:width`, make: () => measure({ label: "Width", range: () => [1.6, 12], note, commit: async (size) => { asked.push([project, size]); } }), show: (field) => field.show(3.6) });
  const typed = (text) => { const input = box.children[0].children[1].children[0]; input.value = text; input.dispatchEvent(new Event("input")); document.activeElement = input; return input; };
  keyed(box, [width(1)]);
  typed("4200");
  keyed(box, [width(1)]); // the same plan, changed
  document.activeElement.blur();
  typed("4300");
  keyed(box, [width(2)]); // another
  await new Promise((done) => { setTimeout(done); });
  assert.deepEqual(asked, [[1, 4.2]]);
});

// The room, the buttons and the board show the choices not answered yet at once and in the order made, as the plan will
// make them: a thing's first finish of its own too; one for all after it takes it away, one of its own after that brings
// one back, shown over the one for all even where the model has it so for all.
test("finishes chosen and not answered yet show at once, in the order made", () => {
  const own = ownTarget("fronts", { type: "module", run: 0, index: 0 }), other = ownTarget("fronts", { type: "module", run: 0, index: 1 }), layers = [];
  const spec = { finishes: { fronts: { texture: "oak" } }, room: { openings: [] }, items: [], runs: [{ modules: [{ kind: "drawers" }, { kind: "doors", finishes: { fronts: { colour: "#000000" } } }] }] };
  const board = Object.assign(Object.create(Finishes.prototype), { session: { spec }, modelled: () => ({ spec }), viewer: { aheadFinishes: (layer) => layers.push(layer) }, material: (finish) => finish, asked: [] });
  const colour = (colour) => () => ({ colour }), seen = () => { board.ahead(); return [board.shown(own), board.owned(own), board.shown(other), layers.at(-1)]; };
  board.asked = [{ target: own, how: colour("#00aa00") }];
  assert.deepEqual(seen(), [{ colour: "#00aa00" }, true, { colour: "#000000" }, { [own]: { colour: "#00aa00" } }]);
  board.asked = [...board.asked, { target: "fronts", how: colour("#aa0000") }];
  assert.deepEqual(seen(), [{ colour: "#aa0000" }, false, { colour: "#aa0000" }, { fronts: { colour: "#aa0000" } }]); // the other's own gone, the one for all shows on it
  board.asked = [...board.asked, { target: own, how: colour("#0000aa") }];
  assert.deepEqual(seen(), [{ colour: "#0000aa" }, true, { colour: "#aa0000" }, { fronts: { colour: "#aa0000" }, [own]: { colour: "#0000aa" } }]);
  board.asked = [...board.asked, { target: own, how: () => ({ texture: "oak" }) }]; // its own as the model has them all
  assert.deepEqual(seen(), [{ texture: "oak" }, true, { colour: "#aa0000" }, { fronts: { colour: "#aa0000" }, [own]: { texture: "oak" } }]);
  assert.deepEqual(spec.runs[0].modules[0], { kind: "drawers" }); // the plan itself waits for the answers
  // Another kind of room comes: what is on screen of the one before, its model and the inspector's buttons, has surfaces
  // this one has not.
  const stale = Object.assign(new Element("button"), { dataset: { surface: own } }), had = layers.length;
  Object.assign(board, { session: { spec: { space: "bathroom", finishes: { floor: { colour: "#ffffff" } }, items: [], runs: [], room: { openings: [] } } }, chips: new Set([stale]), asked: [] });
  board.show();
  assert.equal(layers.length, had);
  // A thing goes that kept a finish of a surface neither it nor its room shows: its model is on screen still.
  const kept = { space: "bathroom", finishes: {}, items: [{ kind: "piece", finishes: { worktop: { colour: "#112233" } } }], runs: [], room: { openings: [] } };
  Object.assign(board, { session: { spec: { ...kept, items: [] } }, modelled: () => ({ spec: kept }), chips: new Set() });
  board.show();
  assert.deepEqual(layers.at(-1), {});
});
