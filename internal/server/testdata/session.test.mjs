// The plan being edited (web/session.js) against a server: what waits in line is done to the things it was asked
// of (web/edits.js), on the plan as it is by then; what cannot be is refused with the plan as it was.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { NO_ANSWER, Refusal, Session } from "../web/session.js";
import { at } from "../web/edit.js";
import { Edits, floorMove } from "../web/edits.js";
import { Hands, MoveFeedback } from "../web/hands.js";
import { ask, m } from "./server.mjs";

const served = await ask("/api/catalog");
const { spec: room } = await ask("/api/new", { shape: "rectangle" });
const unit = (run, index) => ({ type: "module", run, index });

// open is a session with a plan: the runs, items and openings given in a bare room (more: of the plan besides), or a
// file's text. picked are what its changes selected, down makes the server fail to answer.
async function open(runs, items = [], openings = [], more = {}) {
  const log = { picked: [], failed: 0, down: false };
  const post = async (path, body) => {
    if (log.down) throw new TypeError("no answer");
    try { return await ask(path, body); } catch (error) { throw new Refusal(error.message); }
  };
  const session = new Session({ post, served, accepted: ({ moved, picked }) => { log.picked.push(picked); log.moved = moved; }, failed: () => { log.failed++; }, busy: () => {} });
  const body = typeof runs === "string" ? runs : { ...structuredClone(room), runs, items, ...more, room: { ...room.room, openings, sizes: { width: 5.2, depth: 4.6 } } };
  await session.run({ plan: () => ({ path: body === runs ? "/api/open" : "/api/build", body }) });
  return { session, log, edits: new Edits(session, served.catalog) };
}

// nudge moves a unit 5 cm along its wall by the keys.
const nudge = (edits, ref) => edits.step(ref, null, () => 0.05);

const table120 = { kind: "dining", model: "table_120", x: 1, y: 1.8, angle: 0, chairs: null };
const passage = { kind: "door", wall: 0, offset: 0.2, width: 0.8, height: 2, sill: 0 };

test("a draft size draws the same collision as confirmation without touching the plan", async () => {
  const item = { type: "item", item: 0 }, door = { type: "opening", index: 0 }, wall = (index) => ({ type: "wall", index });
  const table = { ...table120, x: 1.15, y: 1.45, angle: 90 };
  const bench = { kind: "bench", model: "nook_150", x: 1.5, y: 3.5, angle: 0 };
  const bar = { kind: "bar", model: "counter_160", x: 2.9, y: 0.25, angle: 0, height: 0.918, legs: 0, chairs: [] };
  const drawers = [{ wall: 0, modules: [m("drawers", 0.8, 2.2), m("drawers", 0.8, 3)] }];
  const row = [{ wall: 0, modules: [m("drawers", 0.6, 2), m("wall_cabinet", 0.6, 2)] }];
  for (const [runs, items, ref, change, why, blockers] of [
    [[], [table], item, { width: 1.4 }, /passage.*door/, [door]],
    [[], [table], item, { width: 3 }, /passage.*door/, [wall(0), door]],
    [[], [bench], item, { depth: 2.4 }, /outside.*wall C/, [wall(2)]],
    [drawers, [bar], item, { height: 0.85 }, /drawers/, [unit(0, 0), unit(0, 1)]],
    [row, [], unit(0, 0), { height: 1.6 }, /wall cabinet/, [unit(0, 1)]],
  ]) {
    const { session, edits } = await open(runs, items, [passage]);
    const saved = structuredClone(session.spec), history = session.history.length;
    let marked, drawing;
    const moves = new MoveFeedback((refs) => { marked = refs; }, 0);
    const view = { preview(p) { drawing = p; }, clearPreview() { drawing = null; } };
    const hands = new Hands({ session, edits, moves }), draft = hands.size(view, ref, change);
    assert.match(draft.why, why);
    assert.ok(!drawing.ok && drawing.ghost && drawing.shapes.length);
    assert.deepEqual(marked, blockers);
    assert.deepEqual(session.spec, saved);
    draft.clear();
    assert.deepEqual([drawing, marked], [null, []]);
    assert.equal(await edits.size(ref, change), draft.why);
    assert.deepEqual(session.spec, saved);
    assert.equal(session.history.length, history);
  }
});

test("a resize checks taps against stationary counters and the units over a sink, and brackets, as the server does", async () => {
  const item = (item) => ({ type: "item", item });
  const sink = (height, y = 1.45) => [{ wall: -1, free: true, origin: { x: 1.7, y }, modules: [m("sink", 0.6, 0, { height })] }];
  const bar = { kind: "bar", model: "counter_160", x: 2, y: 1.55, height: 1.05, legs: 2, chairs: [] };
  const table = { ...table120, x: 2, y: 0.6, depth: 0.6, chairs: [] };
  const shelf = { ...bar, y: 0.25, width: 1, height: 0.9, legs: 0 };
  // The only bracket between these windows clears the cabinet, but not its raised tap.
  const windows = [1.1, 2.1].map((offset) => ({ kind: "window", wall: 0, offset, width: 0.8, height: 1.4, sill: 0.75 }));
  for (const [runs, items, change, reason, openings] of [
    [sink(0.65), [bar], { height: 0.83 }, /tap/],
    [sink(0.65), [bar], { height: 0.7 }],
    [sink(0.83), [{ ...bar, x: 3, legs: 1 }], { width: 1.2 }, /tap/],
    [sink(0.83), [bar], { height: 0.9 }], // a pre-existing tap collision
    [sink(0.5, 0), [{ ...shelf, width: 0.6, height: 1.05 }], { height: 0.65 }, /bracket/, windows],
    [[], [table, shelf], { depth: 0.9 }, /bracket/],
    [[], [table, { ...shelf, width: 1.8 }], { depth: 0.9 }], // brackets at both ends still fit
    [[], [table, { ...shelf, y: 0.35 }], { depth: 0.9 }], // already unsupported
  ]) {
    const { session, edits } = await open(runs, items, openings);
    const ref = runs.length ? unit(0, 0) : item(0), counter = item(items.length - 1);
    const before = session.result, proposed = structuredClone(session.spec);
    Object.assign(runs.length ? proposed.runs[0].modules[0] : proposed.items[0], change);
    const errors = ({ analysis }) => analysis.checks.filter((c) => c.severity === "error");
    const built = await ask("/api/build", proposed);
    assert.equal(errors(built).length > errors(before).length, !!reason);
    const draft = edits.previewSize(ref, change);
    assert.equal(draft.ok, !reason);
    assert.deepEqual(draft.blockers, reason ? [counter] : []);
    if (reason) {
      assert.match(draft.why, reason);
      assert.match(errors(built).at(-1).message, /tap|stands on nothing/);
    }
    assert.equal(await edits.size(ref, change), draft.why || null);
    assert.equal(session.result === before, !!reason);
  }
  // A sink raised under a wall cabinet would have its tap in it: refused, the cabinet marked, as the server finds it;
  // raised less, it goes.
  for (const [height, reason] of [[1.2, /wall cabinet/i], [1]]) {
    const { session, edits } = await open([{ wall: 0, modules: [m("sink", 0.6, 1), m("wall_cabinet", 0.6, 1)] }]);
    const before = session.result, proposed = structuredClone(session.spec);
    proposed.runs[0].modules[0].height = height;
    const built = await ask("/api/build", proposed), tapped = built.analysis.checks.some((c) => c.severity === "error" && c.message.includes("tap of the sink"));
    const draft = edits.previewSize(unit(0, 0), { height });
    assert.deepEqual([draft.ok, tapped, draft.blockers], [!reason, !!reason, reason ? [unit(0, 1)] : []], `raised to ${height}: ${draft.why}`);
    if (reason) assert.match(draft.why, reason);
    assert.equal(await edits.size(unit(0, 0), { height }), draft.why || null);
    assert.equal(session.result === before, !!reason);
  }
});

test("an island handle follows its actual worktops, including after reopening", async () => {
  for (const [heights, top, kind = "drawers"] of [
    [[0.5, 0.6], 0.6], [[0.7, 1.1], 1.1], [[0, 0.5], null], [[0], null, "fridge"],
  ]) {
    const modules = heights.map((height, i) => m(kind, 0.6, 0.6 * i, { height }));
    const { session } = await open([{ wall: -1, origin: { x: 2, y: 2 }, modules }]);
    const { session: loaded } = await open(JSON.stringify(await ask("/api/file", session.spec)));
    for (const { layout } of [session, loaded]) assert.equal(layout.islandTop(0), top ?? layout.worktop);
  }
});

test("changing one base height frees just that cabinet and it can go under a bar or join an island", async () => {
  const bar = { kind: "bar", model: "counter_160", x: 3, y: 1.8, angle: 0, height: 1.05, legs: 2, chairs: [] };
  const island = { wall: -1, origin: { x: 2, y: 3.3 }, angle: 0, modules: [m("doors", 0.6, 0), m("drawers", 0.6, 0.6)] };
  const { session, edits, log } = await open([{ wall: 0, modules: [m("drawers", 0.6, 1), m("doors", 0.6, 1.6)] }, island], [bar]);
  const start = structuredClone(session.spec), ref = unit(0, 0), change = { height: 0.7 };
  const preview = edits.previewSize(ref, change);
  assert.ok(preview.ok && preview.line.free && preview.unit.z1 === change.height);
  assert.deepEqual(session.spec, start);
  assert.equal(await edits.size(ref, change), null);
  let now = log.moved(ref);
  assert.ok(session.layout.placedFreely(now.run));
  assert.deepEqual(session.spec.runs[0].modules, [start.runs[0].modules[1]]);
  assert.deepEqual(session.spec.runs[now.run].origin, { x: 1, y: 0 });
  assert.equal(await session.undo(), null);
  assert.deepEqual(session.spec, start);
  assert.equal(await session.redo(), null);
  for (const point of [{ x: 3, y: 1.85 }, { x: 3.5, y: 3.6 }]) {
    const lay = session.layout, placed = lay.drag({ module: lay.moduleAt(now), from: now, grab: 0.3, behind: 0.3, point, metresPerPixel: 0.003 });
    assert.ok(placed.ok && placed.line.free, placed.why);
    assert.equal(await edits.drop(placed, now), null);
    now = log.moved(now);
    assert.equal(session.layout.placedAt(now).unit.z1, change.height);
  }
  assert.equal(await edits.free(now, false), null);
  now = log.moved(now);
  assert.ok(session.layout.island(now.run));
  const { session: loaded } = await open(JSON.stringify(await ask("/api/file", session.spec)));
  assert.equal(loaded.layout.placedAt(now).unit.z1, change.height);
  assert.equal(loaded.layout.placedAt(unit(now.run, 0)).unit.z1, session.layout.worktop);
  assert.equal(await edits.size(now, { height: 1.1 }), null);
  now = log.moved(now);
  assert.ok(session.layout.placedFreely(now.run));
  assert.equal(session.layout.moduleAt(now).height, 1.1);
  assert.equal(session.spec.runs[1].modules.length, 2);
  assert.equal(await edits.size(now, { height: 1.2 }), null);
  assert.deepEqual(log.moved(now), now);
  assert.equal(session.layout.ofKind(session.layout.moduleAt(now), "doors").height, 1.2);
});

test("a refused move names the part in trouble and marks every obstacle, by drag or key", async () => {
  const radiator = { kind: "radiator", wall: 2, offset: 2.85, width: 0.8, height: 0.5, sill: 0.12 };
  const { session, edits } = await open([{ wall: 0, modules: [m("doors", 0.6, 1.4), m("drawers", 0.6, 2)] }], [table120], [passage, radiator]);
  const saved = session.result, table = { type: "item", item: 0 }, chair = { type: "chair", item: 0, chair: 0 };
  for (const [ref, x, y, reason, blockers] of [
    [table, 0.4, -0.3, /Chair 1.*passage.*door on wall A/, [{ type: "opening", index: 0 }]],
    [table, 0.85, 1.95, /Chair 3.*radiator on wall C/, [{ type: "opening", index: 1 }]],
    [table, -0.45, 0, /Table.*outside the room at wall D/, [{ type: "wall", index: 3 }]],
    [table, 0.95, -0.85, /Table.*doors on wall A/, [unit(0, 0), unit(0, 1)]],
    [chair, 0, 0.2, /Chair 1.*under the table/, [table]],
    [chair, 0.05, 0, /Chair 1.*Chair 2/, [{ ...chair, chair: 1 }]],
  ]) {
    const delta = { x, y }, placed = floorMove(session.layout, ref, delta);
    assert.match(placed.why, reason);
    assert.deepEqual(placed.blockers, blockers);
    let marked;
    assert.equal(await edits.step(ref, delta, null, (refs) => { marked = refs; }), placed.why);
    assert.deepEqual(marked, blockers);
    assert.equal(session.result, saved);
  }
});

test("the same passage stops a bench, an island, a unit along a wall, a table turning and one of another model", async () => {
  const bench = { kind: "bench", model: "nook_150", x: 1.4, y: 2, angle: 0 };
  const island = { wall: -1, origin: { x: 2, y: 2 }, angle: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.6)] };
  const wall = { wall: 0, modules: [m("doors", 0.6, 1 + served.catalog.kitchen.rules.door_clearance)] };
  const table = { type: "item", item: 0 };
  for (const [runs, items, move] of [
    [[], [bench], (e, mark) => e.step(table, { x: -0.5, y: -1.3 }, null, mark)],
    [[island], [], (e, mark) => e.step({ type: "run", run: 0 }, { x: -1.6, y: -1.6 }, null, mark)],
    [[wall], [], (e, mark) => e.step(unit(0, 0), null, () => -0.05, mark)],
    [[], [{ ...table120, x: 1.1, y: 1.3 }], (e, mark) => e.turn(table, mark)],
    [[], [{ ...table120, model: "table_80", x: 1.1, y: 1.2, angle: 90 }], (e, mark) => e.itemModel(table, "oval_140", mark)],
  ]) {
    const { edits } = await open(runs, items, [passage]);
    let marked;
    assert.match(await move(edits, (refs) => { marked = refs; }), /passage.*door on wall A/);
    assert.deepEqual(marked, [{ type: "opening", index: 0 }]);
  }
});

test("a unit snapped back to its start explains the refusal on drag, drop, step and typed distance", async () => {
  const start = 1 + served.catalog.kitchen.rules.door_clearance, ref = unit(0, 0);
  const { session, edits } = await open([{ wall: 0, modules: [m("drawers", 0.6, start)] }], [], [passage]);
  const { layout, result } = session, module = layout.moduleAt(ref), grab = module.width / 2;
  const drag = (x, y) => layout.drag({ module, from: ref, grab, point: { x, y }, metresPerPixel: 0.003 });
  const wanted = start - 0.15, placed = drag(wanted + grab, 0.3);
  assert.equal(placed.ok, false);
  assert.match(placed.why, /passage.*door on wall A/);
  assert.deepEqual(placed.blockers, [{ type: "opening", index: 0 }]);
  assert.equal(await edits.drop(placed, ref), placed.why);
  for (const [name, action] of [
    ["step", (mark) => edits.step(ref, null, () => wanted - start, mark)],
    ["distance", (mark) => edits.unitAt(ref, layout.near(placed.line, wanted, wanted + module.width), mark)],
  ]) {
    let marked;
    const why = await action((refs) => { marked = refs; });
    assert.ok(why?.startsWith(placed.why), `${name} should explain the snap back, got ${why}`);
    assert.deepEqual(marked, placed.blockers, name);
  }
  assert.equal(session.result, result);
  assert.ok(drag(start + grab, 0.3).ok, "staying at the magnet");
  assert.ok(drag(start + grab + 0.15, 0.3).ok, "room to move");
  const across = drag(layout.walls[0].length - 0.3, start + grab);
  assert.ok(across.ok && across.line.wall === 1 && Math.abs(across.at - start) < 1e-6, "same distance on another wall");
  // A step moves the unit itself or nothing: in a run of units in one another, the first stepping into its corner does
  // not push the others apart while it stays; stepping away it goes, the others with it.
  const tangled = await open([{ wall: 0, modules: [m("pantry", 0.4, 0), m("pantry", 0.6, 0.34), m("washer", 0.6, 0.85)] }]), was = tangled.session.result;
  let marked;
  assert.match(await tangled.edits.step(ref, null, () => -0.05, (refs) => { marked = refs; }), /outside the room at wall D/);
  assert.deepEqual(marked, [{ type: "wall", index: 3 }]);
  assert.equal(tangled.session.result, was);
  assert.equal(await tangled.edits.step(ref, null, () => 0.05), null);
});

test("a counter only marks the units in the way of its brackets when none can hold it; one on nothing moves as it is", async () => {
  const counter = { kind: "bar", model: "counter_160", x: 2.9, y: 0.25, angle: 0, height: 0.918, legs: 0, chairs: [] };
  for (const count of [1, 2]) {
    const modules = [2.2, 3].slice(0, count).map((x) => m("drawers", 0.8, x));
    const { session, edits } = await open([{ wall: 0, modules }], [counter]);
    const ref = { type: "item", item: 0 }, delta = { x: 0.05, y: 0 }, placed = floorMove(session.layout, ref, delta);
    assert.equal(placed.ok, count === 1);
    assert.deepEqual(placed.blockers, placed.ok ? [] : [unit(0, 0), unit(0, 1)]);
    assert.equal(await edits.step(ref, delta), placed.why || null);
  }
  // One already standing on nothing, in a door's way too: moved clear of the door, as it is, on the page and the server.
  const { session, edits } = await open([], [{ ...counter, y: 0.6 }], [{ kind: "door", wall: 0, offset: 1.85, width: 0.9, height: 2, sill: 0 }]);
  const ref = { type: "item", item: 0 }, delta = { x: 0, y: 1.5 }, issues = () => session.result.analysis.checks.filter((c) => c.severity === "error").map((c) => c.message).join(" | ");
  assert.match(issues(), /^The bar counter stands in the way of the door .* \| The bar counter stands on nothing/);
  assert.ok(floorMove(session.layout, ref, delta).ok);
  assert.equal(await edits.step(ref, delta), null);
  assert.equal(session.spec.items[0].y, 2.1);
  assert.match(issues(), /^The bar counter stands on nothing[^|]*$/);
});

test("drag feedback follows the pointer and ends on release or cancellation", async (t) => {
  const { session, edits } = await open([], [table120], [passage]), before = session.result;
  const view = { planPoint: (x, y) => ({ x: x / 1000, y: y / 1000 }), preview(p) { this.shown = p; }, clearPreview() { this.preview(null); } };
  let frame, live, message;
  const hands = new Hands({ session, edits, still: () => false, select() {}, dragFeedback: (p) => { live = p; }, toast: (why) => { message = why; } });
  globalThis.window = new EventTarget();
  globalThis.requestAnimationFrame = (f) => { frame = f; return 1; };
  globalThis.cancelAnimationFrame = () => { frame = null; };
  t.after(() => { delete globalThis.window; delete globalThis.requestAnimationFrame; delete globalThis.cancelAnimationFrame; });
  const pointer = (clientX, clientY) => ({ pointerId: 1, clientX, clientY });
  const send = (type, x, y) => window.dispatchEvent(Object.assign(new Event(type), pointer(x, y)));
  for (const end of ["pointercancel", "pointerup"]) {
    hands.press(pointer(1000, 1800), view, { type: "item", item: 0 }, table120);
    send("pointermove", 1400, 1500);
    frame();
    assert.deepEqual(live.blockers, [{ type: "opening", index: 0 }]);
    const shapes = session.layout.blockedShapes(live.blockers);
    assert.deepEqual(shapes.passages, [session.layout.keepouts[0].body.outline]);
    assert.deepEqual(shapes.openings.map((shape) => shape.wall), [passage.wall]);
    const why = live.why;
    send("pointermove", 1450, 1500);
    frame();
    assert.deepEqual([live.ok, live.why, live.blockers], [true, "", []]);
    assert.deepEqual(session.layout.blockedShapes(live.blockers), { passages: [], openings: [], walls: [] });
    send("pointermove", 1400, 1500);
    frame();
    assert.equal(live.why, why);
    send(end, 1400, 1500);
    assert.deepEqual([live, view.shown, message], [undefined, null, end === "pointerup" ? why : undefined]);
    assert.equal(session.result, before);
  }
});

test("changes in line: each is of the unit it was asked of, with what was done to it before", async () => {
  const { session, log, edits } = await open([{ wall: 1, modules: [m("drawers", 0.6, 1)] }, { wall: 0, modules: [m("drawers", 0.6, 0), m("fridge", 0.6, 2.0)] }]);
  const fridge = unit(1, 1), { layout } = session, release = session.hold();
  const dragged = layout.drag({ module: layout.moduleAt(fridge), from: fridge, grab: 0, point: at(layout.walls[0], 2.6, 0.3), metresPerPixel: 0.005 });
  const asked = [
    edits.remove(unit(0, 0)),
    edits.unit(fridge, (module) => ({ ...module, width: 0.8, depth: 0.73 })),
    edits.drop(dragged, fridge),
    nudge(edits, fridge),
    edits.unit(unit(0, 0), () => assert.fail("made to a unit that is gone")),
  ];
  assert.equal(session.spec.runs.length, 2, "nothing changes while something is held");
  release();
  assert.deepEqual(await Promise.all(asked), [null, null, null, null, "It is no longer in the plan"]);
  const [drawers, moved] = session.spec.runs[0].modules;
  assert.deepEqual([session.spec.runs.length, drawers.at, moved.width, moved.depth, Math.round(moved.at * 100)], [1, 0, 0.8, 0.73, 265]);
  assert.deepEqual(log.picked.at(-1), unit(0, 1));
  for (let k = 0; k < 4; k++) await session.undo();
  assert.deepEqual([session.spec.runs.length, session.spec.runs[1].modules[1].at], [2, 2.0]);
  await session.redo();
  assert.equal(session.spec.runs.length, 1);
});

// A unit standing free goes where it is held, as it is turned: held 0.2 along its width and 0.1 behind its 0.65 front,
// turned a quarter (its width along y, its front facing -x), its corner is 0.2 short of the point along y and 0.55 past
// it along x.
test("a unit standing free, moved: held where it was taken, off its middle, through the drop", async () => {
  const { session, edits } = await open([{ wall: -1, origin: { x: 1, y: 1 }, angle: 90, modules: [m("fridge", 0.6, 0, { depth: 0.65 })] }]);
  const fridge = unit(0, 0), { layout } = session;
  const dragged = layout.drag({ module: layout.moduleAt(fridge), from: fridge, grab: 0.2, behind: 0.1, point: { x: 2.45, y: 2.6 }, metresPerPixel: 0.005 });
  assert.equal(await edits.drop(dragged, fridge), null);
  const [{ wall, origin, angle }] = session.spec.runs;
  assert.deepEqual([wall, Math.round(origin.x * 1000), Math.round(origin.y * 1000), angle], [-1, 3000, 2400, 90]);
});

// What is selected, and what waits in line, stays the thing it was through a step back and forward.
test("undo and redo: each thing is followed to its place in the other plan", async () => {
  const { session, log, edits } = await open([{ wall: 0, modules: [m("drawers", 0.6, 0), m("drawers", 0.9, 0.6), m("doors", 0.6, 2.0)] }], [{ kind: "dining", model: "table_120", x: 2.6, y: 2.8, angle: 0 }]);
  const asked = await Promise.all([edits.remove(unit(0, 0)), session.undo(), nudge(edits, unit(0, 1)), session.redo(), session.undo()]);
  assert.deepEqual(asked, [null, null, null, null, null]);
  // The nudge is a new change: nothing to redo after it, and the undo takes it back.
  assert.deepEqual(session.spec.runs[0].modules.map((x) => [x.width, x.at]), [[0.6, 0], [0.9, 0.6], [0.6, 2]]);
  assert.deepEqual([log.moved(unit(0, 1)), log.moved({ type: "chair", item: 0, chair: 2 })], [unit(0, 1), { type: "chair", item: 0, chair: 2 }]);
  await edits.remove(unit(0, 0));
  assert.deepEqual([log.moved(unit(0, 0)), log.moved(unit(0, 1))], [null, unit(0, 0)]);
  const back = session.undo(), after = nudge(edits, unit(0, 0)); // the wide drawers, first now
  assert.deepEqual(await Promise.all([back, after]), [null, null]);
  assert.deepEqual(session.spec.runs[0].modules.map((x) => [x.width, x.at]), [[0.6, 0], [0.9, 0.65], [0.6, 2]]);
});

test("a chair waits for its table: kept through its size, gone with another model's chairs", async () => {
  const table = (more) => ({ kind: "dining", model: "table_120", x: 2.6, y: 2.3, angle: 0, chairs: null, ...more });
  const { session, edits } = await open([], [table()]), item = { type: "item", item: 0 }, chair = { type: "chair", item: 0, chair: 3 };
  assert.deepEqual(await Promise.all([edits.itemModel(item, "table_80"), edits.remove(chair)]), [null, "It is no longer in the plan"]);
  await session.undo();
  // Too short for two side by side, it keeps all four: at its ends, or all round. As wide as it is, it is as it was.
  for (const change of [{ width: 1 }, (lay) => lay.reshaped(0, "round"), { width: 1.2 }]) {
    assert.deepEqual(await Promise.all([edits.size(item, change), edits.remove(chair)]), [null, null]);
    assert.deepEqual([session.spec.items[0].chairs.length, session.result.analysis.dining[0].chairs.length], [3, 3]);
    await Promise.all([session.undo(), session.undo()]);
  }
});

// What an earlier version let be, a later one may find wrong: the plan is worked on as any other. The changes are made
// one after another, each to the one thing it is of; adds is a thing it brings.
test("a plan saved by an earlier version is worked on with all there is now, its issues left as they are", async () => {
  const saves = new URL("./saves/", import.meta.url), errors = ({ result }) => result.analysis.checks.filter((c) => c.severity === "error").flatMap((c) => Array(Math.max(1, c.count || 0)).fill(c.message.replace(/\d+/g, "#"))); // each as many times as it is so
  // more is what a list has and another has not, or has less of.
  const more = (list, than) => { const left = [...than]; return list.filter((one) => { const i = left.indexOf(one); if (i >= 0) left.splice(i, 1); return i < 0; }); };
  const parts = ({ runs, items, room: { openings, ...room }, finishes, edited, ...plan }) => [...runs.flatMap(({ modules, ...run }) => modules.map((module) => ({ ...run, ...module }))), ...items, ...openings,
    ...Object.entries(finishes).map(([surface, finish]) => ({ surface, ...finish })), room, plan].map((part) => JSON.stringify(part));
  for (const file of readdirSync(saves).filter((name) => !name.startsWith("."))) {
    const { session, edits } = await open(readFileSync(new URL(file, saves), "utf8")), saved = session.spec;
    const fridge = () => session.layout.units.find((o) => o.unit.kind.holds === "fridge"), { width } = fridge().unit, table = { type: "item", item: 0 };
    const door = { type: "opening", index: saved.room.openings.findIndex((o) => o.kind === "door") };
    const changes = [
      ["a narrower fridge", () => edits.unit(fridge(), (module) => ({ ...module, width: width - 0.05 })), { kind: "fridge", width: width - 0.05 }],
      ["one less deep, off the wall", () => edits.unit(fridge(), (module) => ({ ...module, depth: 0.6, gap: 0.03 })), { kind: "fridge", width: width - 0.05, depth: 0.6, gap: 0.03 }],
      ["the door opens the other way", () => edits.opening(door, (opening) => Object.assign(opening, { hinge: "end", swing: "out" })), { kind: "door", hinge: "end", swing: "out" }],
      ["a round table", () => edits.size(table, (lay, { item }) => lay.reshaped(item, "round")), { kind: "dining", shape: "round" }],
      ["a floor of another colour", () => edits.finish("floor", (finish) => ({ ...finish, colour: "#3a5a8c" })), { surface: "floor", colour: "#3a5a8c" }],
      ["a boiler", () => edits.add({ kind: "boiler", width: 0.4 }, null), { kind: "boiler", width: 0.4 }, true],
      ["a corner bench", () => edits.addItems({ kind: "bench", model: "nook_150" }), { kind: "bench", model: "nook_150" }, true],
      ["a bar counter", () => edits.addItems({ kind: "bar", model: "bar_160" }), { kind: "bar", model: "bar_160" }, true],
      ["the bar counter higher, and no more", () => edits.size({ type: "item", item: session.spec.items.length - 1 }, { height: 1.1 }), { kind: "bar", height: 1.1 }],
      ["a recess", () => edits.addOpening("niche"), { kind: "niche" }, true],
      ["an arch", () => edits.addOpening("arch"), { kind: "arch" }, true], // the last: where it is in the way of units they move next
    ];
    for (const [name, change, want, adds] of changes) {
      const was = parts(session.spec), had = errors(session);
      assert.equal(await change(), null, `${file}: ${name}`);
      const now = parts(session.spec), gone = more(was, now), came = more(now, was).map((part) => JSON.parse(part));
      assert.deepEqual([gone.length, came.length], [adds ? 0 : 1, 1], `${file}: ${name}: ${gone} became ${JSON.stringify(came)}`);
      assert.deepEqual({ ...came[0], ...want }, came[0], `${file}: ${name}`);
      if (want.kind !== "arch") assert.deepEqual(more(errors(session), had), [], `${file}: ${name} brought an error`);
    }
    for (const _ of changes) await session.undo();
    assert.deepEqual(session.spec, saved, `${file}: taken back`);
  }
});

test("a model asked of a unit that is of another kind by then is refused, and what was asked after it is done", async () => {
  const { session, edits } = await open([{ wall: 0, modules: [m("cooking", 0.6, 0), m("drawers", 0.6, 1)] }]), own = unit(0, 0);
  const asked = [edits.unit(own, (module, lay) => lay.ofKind(module, "sink")), edits.unit(own, (module, lay) => lay.withModel(module, "gas_60")), nudge(edits, unit(0, 1))];
  assert.deepEqual((await Promise.all(asked)).map((why) => why && /another kind/.test(why)), [null, true, null]);
  assert.deepEqual(session.spec.runs[0].modules.map((x) => [x.kind, x.at]), [["sink", 0], ["drawers", 1.05]]);
});

test("an arranged kitchen laid out anew: the same units where it comes out as it was, else others", async () => {
  const { session, log, edits } = await open([]);
  await session.run({ plan: () => ({ path: "/api/new", body: { shape: "rectangle" } }) });
  const { width } = session.spec.room.sizes;
  const steps = session.history.length;
  const { unit: { front }, line, s1 } = session.layout.units[0];
  assert.ok(front > 0 && session.spec.runs[0].modules[0].depth === undefined);
  for (const same of [{ gap: 0 }, { depth: front }]) assert.equal(await edits.unit(unit(0, 0), (module) => ({ ...module, ...same })), null);
  assert.equal(await edits.unitAt(unit(0, 0), line.length - s1 + 1e-9), null); // its left side, from the left corner
  assert.deepEqual([session.spec.edited, session.history.length], [false, steps], "what says the same is no change by hand");
  // Nor is the kind it is: a corner unit left out of its corner by a wider room stays where it is.
  const cornered = await open([{ wall: 0, modules: [{ kind: "corner_l", width: 0.9, at: 4.3, depth: 0.65 }] }]);
  await cornered.edits.room((spec) => { spec.edited = true; spec.room.sizes.width += 0.2; });
  const before = cornered.session.history.length;
  assert.equal(await cornered.edits.unit(unit(0, 0), (module, lay) => lay.ofKind(module, module.kind)), null);
  assert.deepEqual([cornered.session.spec.runs[0].modules[0].at, cornered.session.history.length], [4.3, before]);
  for (const [change, now] of [[(spec) => { spec.room.height += 0.05; }, unit(0, 0)], [(spec) => { spec.room.sizes.width = width + 0.8; }, null]]) {
    assert.equal(await edits.room(change), null);
    assert.deepEqual(log.moved(unit(0, 0)), now);
  }
});

test("a new window is no higher than a low ceiling leaves it, the openings there stay as they are", async () => {
  const { session, edits } = await open([]);
  assert.equal(await edits.addOpening("radiator"), null);
  assert.equal(await edits.room((spec) => { spec.room.height = served.catalog.height.min; }), null);
  const { openings: [radiator] } = session.spec.room;
  assert.equal(await edits.addOpening("window"), null);
  const { openings: [first, window_], height } = session.spec.room;
  assert.deepEqual(first, radiator);
  assert.ok(Math.abs(window_.sill + window_.height - height) < 1e-6);
});

// A new window comes with a radiator under it, in the middle, where the wall is free under it; over base units, without.
// So it does where a recess at the start of a wall would hold a radiator there, which tells nothing of the window's place.
// Over a recess under the window that holds it whole it stands at the recess's back, the base units before it or not,
// a cooker sunk there standing less deep before it, unless the recess is too shallow for both; half in one, lower than
// it, it does not come.
test("a new window comes with a radiator under it where there is room", async () => {
  const drawers = [0, 1, 2, 3].map((wall) => ({ wall, modules: [m("drawers", 0.9, 0.9), m("drawers", 0.9, 1.8), m("drawers", 0.9, 2.7)] }));
  const recesses = [0, 1, 2, 3].map((wall) => ({ kind: "niche", wall, offset: 0, width: 0.9, sill: 0, height: 2.4 }));
  const under = (height, depth = 0.3) => [0, 1, 2, 3].map((wall) => ({ kind: "niche", wall, offset: 0.5, width: 3.6, sill: 0, height, depth }));
  const cookers = [0, 1, 2, 3].map((wall) => ({ wall, modules: [m("cooker", 0.6, wall % 2 ? 2 : 2.3)] })); // under the middle of each wall
  for (const [runs, openings, radiators, edited = false] of [[[], [], 1], [drawers, [], 0], [drawers, recesses, 0], [[], under(0.8), 1], [drawers, under(0.8), 1], [cookers, under(0.89), 1, true], [cookers, under(0.89, 0.1), 0, true], [[], under(0.5), 0]]) {
    const { session, edits } = await open(runs, [], structuredClone(openings), { edited });
    assert.equal(await edits.addOpening("window"), null);
    const [window_, ...rest] = session.spec.room.openings.slice(openings.length);
    assert.deepEqual(rest.map(({ kind, wall, offset, width }) => [kind, wall, Math.round((offset + width / 2) * 1000)]), Array(radiators).fill(["radiator", window_.wall, Math.round((window_.offset + window_.width / 2) * 1000)]));
    assert.deepEqual(session.result.analysis.checks.filter((c) => c.severity === "error").map((c) => c.message), []);
  }
});

// A recess moved along its wall, by the keys or its offset, or to another wall carries the window and the radiator at its
// back as they stand in it; a window beside it stays.
test("a recess moved carries what stands at its back", async () => {
  const { session, edits } = await open([]);
  const placed = [{ kind: "niche", wall: 0, offset: 1, width: 1.4, sill: 0, height: 2.4 }, { kind: "window", wall: 0, offset: 1.1, width: 1.2, sill: 0.9, height: 1.4 },
    { kind: "radiator", wall: 0, offset: 1.2, width: 0.8, sill: 0.12, height: 0.5 }, { kind: "window", wall: 0, offset: 3.5, width: 1.2, sill: 0.9, height: 1.4 }];
  assert.equal(await edits.room((spec) => { spec.room.openings = structuredClone(placed); }), null);
  const recess = { type: "opening", index: 0 }, where = () => session.spec.room.openings.map(({ wall, offset }) => [wall, Math.round(offset * 1000)]);
  assert.equal(await edits.opening(recess, (o) => { o.offset += 0.5; }), null);
  assert.deepEqual(where(), [[0, 1500], [0, 1600], [0, 1700], [0, 3500]]);
  assert.equal(await edits.openingTo(recess, 2), null);
  const [{ offset }] = session.spec.room.openings;
  assert.deepEqual(where(), [[2, Math.round(offset * 1000)], [2, Math.round((offset + 0.1) * 1000)], [2, Math.round((offset + 0.2) * 1000)], [0, 3500]]);
  assert.deepEqual(session.result.analysis.checks.filter((c) => c.rule === "openings").map((c) => c.message), []);
  // To a wall with a fridge at it, where the recess alone could stand anywhere: it goes where what it carries is clear
  // of the fridge too. In the middle of the wall, its window would be behind the fridge.
  const tall = await open([{ wall: 2, modules: [m("fridge", 0.6, 2)] }]), errors = () => tall.session.result.analysis.checks.filter((c) => c.severity === "error").map((c) => c.rule);
  const along = (wall, at) => tall.edits.room((spec) => { spec.room.openings = placed.slice(0, 3).map((o) => ({ ...o, wall, offset: o.offset - 1 + at })); }, { arrange: false });
  assert.equal(await along(2, 1.9), null);
  assert.deepEqual(errors(), ["blocked"], "in the middle: the window behind the fridge");
  assert.equal(await along(0, 1), null);
  assert.equal(await tall.edits.openingTo(recess, 2), null);
  const [moved, carried] = tall.session.spec.room.openings;
  assert.ok(moved.wall === 2 && (carried.offset + carried.width <= 2 + 1e-6 || carried.offset >= 2.6 - 1e-6), `the window at ${carried.offset}`);
  assert.deepEqual(errors(), []);
  // To a wall whose window it could go round: the window it carries goes clear of that one as well.
  const glazed = await open([]), [hole, glass, , other] = placed;
  assert.equal(await glazed.edits.room((spec) => { spec.room.sizes = { width: 4, depth: 3 }; spec.room.openings = [{ ...hole, wall: 1, offset: 0.5 }, { ...glass, wall: 1, offset: 0.6 }, { ...other, offset: 1.4 }]; }, { arrange: false }), null);
  assert.equal(await glazed.edits.openingTo(recess, 0), null);
  assert.deepEqual(glazed.session.result.analysis.checks.filter((c) => c.severity === "error").map((c) => c.message), []);
});

test("what is refused, and a server that does not answer, leave the plan as it was", async () => {
  const { session, log, edits } = await open([{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.6)] }]), was = session.result;
  const onto = (strict) => session.run({ refs: [unit(0, 1)], strict, change: (spec) => { spec.runs[0].modules[1].at = 0.3; } });
  assert.match(await onto(true), /into drawers/);
  assert.match(await session.run({ change: (spec) => { spec.room.sizes.width = 99; } }), /room\.sizes\.width/);
  assert.equal(session.result, was);
  log.down = true;
  assert.deepEqual(await Promise.all([onto(false), onto(false)]), [NO_ANSWER, NO_ANSWER]);
  assert.deepEqual([session.result === was, log.failed, session.history.length], [true, 1, 0]);
  log.down = false;
  assert.equal(await onto(false), null, "and then goes on");
  assert.equal(session.history.length, 1);
  // Those two in one place may stay so, whatever is first in the plan; another two in one place are another error.
  const doors = (at) => session.run({ refs: [unit(0, 1)], strict: true, change: ({ runs: [{ modules }] }) => { modules.reverse().find((x) => x.kind === "doors").at = at; } });
  await session.run({ change: (spec) => { spec.runs[0].modules.push(m("pantry", 0.6, 1.6)); } });
  assert.deepEqual([await doors(0.4), /pantry/.test(await doors(1.3))], [null, true]);
  // Nor is another of the same name the same one.
  await session.run({ change: ({ runs: [{ modules }] }) => { modules.find((x) => x.kind === "pantry").kind = "drawers"; } });
  assert.match(await doors(1.3), /into/);
  // A place before a radiator, asked for by its number, says how far off the wall the unit stands clear of it; so set,
  // it goes there. The number is from the corner the plan measures from: from the right, where the wall starts, the
  // unit's right side; from the left, as a plan says by saying nothing, its left side.
  await session.run({ change: (spec) => { spec.room.openings = [{ kind: "radiator", wall: 0, offset: 2.4, width: 0.6, height: 0.5, sill: 0.12 }]; } });
  assert.equal(await edits.measureFrom("right"), null);
  assert.equal(session.spec.measure_from, "right");
  let marked;
  assert.match(await edits.unitAt(unit(0, 0), 2.4, (refs) => { marked = refs; }), /radiator is in its way there: 140 mm off the wall/);
  assert.deepEqual(marked, [{ type: "opening", index: 0 }]);
  assert.equal(await edits.unit(unit(0, 0), (module) => ({ ...module, gap: 0.14 })), null);
  assert.equal(await edits.measureFrom("left"), null);
  assert.ok(!("measure_from" in session.spec));
  const length = session.layout.walls[0].length, { width } = session.spec.runs[0].modules[0];
  assert.match(await edits.unitAt(unit(0, 0), -0.2), /nearest place with room for it is 0 mm from the left/);
  assert.equal(await edits.unitAt(unit(0, 0), length - 2.4 - width), null);
  assert.ok(Math.abs(session.spec.runs[0].modules[0].at - 2.4) < 1e-9, `at ${session.spec.runs[0].modules[0].at}`);
});
