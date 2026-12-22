// The placing rules of the page (web/edit.js), run by TestPageScripts against a server: the rooms are analysed
// by it, and whatever the page lets go somewhere is sent back, to come without a new error of the plan.
import { test } from "node:test";
import assert from "node:assert/strict";
import { IN_CORNER, Layout, apply, at, find, together } from "../web/edit.js";
import { floorMove, furnish } from "../web/edits.js";
import { ask, m } from "./server.mjs";

const served = await ask("/api/catalog"), { catalog } = served;
const { spec: room } = await ask("/api/new", { shape: "rectangle" }), ceiling = room.room.height;
const grid = catalog.kitchen.edit.grid, clearance = catalog.kitchen.rules.door_clearance;
const near = (a, b) => Math.abs(a - b) < 1e-6;

// open is a layout of a room with the runs, furniture and openings given, none but these.
function open(runs, { openings = [], items = [], sizes = room.room.sizes, height = room.room.height, shape = room.room.shape } = {}) {
  const spec = { ...structuredClone(room), runs: structuredClone(runs), items: structuredClone(items) };
  spec.room = { ...spec.room, openings, sizes, height, shape };
  return sent(spec);
}

// sent sends a plan to the server, which finds no error in it: none in those the tests start from, none in what
// the page makes of them.
async function sent(spec) {
  const layout = await built(spec);
  assert.deepEqual(layout.errors, [], JSON.stringify([spec.runs, spec.items]));
  return layout;
}

// built is a plan's layout whatever is wrong with it, with the errors the server finds in it.
async function built(spec) {
  const { spec: as, analysis } = await ask("/api/build", spec);
  return Object.assign(new Layout(as, analysis, served), { errors: analysis.checks.filter((c) => c.severity === "error").map((c) => c.message) });
}

// put makes a placement in the layout's plan, as the page does on a copy of it, and sends it. unit is the module
// placed, at its place now.
async function put(layout, placed, from) {
  assert.ok(placed?.ok, `refused: ${JSON.stringify({ why: placed?.why, at: placed?.at, moves: placed?.moves?.map((x) => [x.index, x.at]) })}`);
  const spec = structuredClone(layout.spec), unit = apply(spec, placed, from);
  const at = find(spec, unit), layout_ = await sent(spec);
  return { layout: layout_, spec: layout_.spec, unit: layout_.moduleAt(at), at };
}

// ---- Units along the walls --------------------------------------------------------------------------------

const door = { kind: "door", wall: 0, offset: 0.3, width: 0.8, height: 2, sill: 0 };
const pastDoor = door.offset + door.width + clearance;
const corner = [{ wall: 0, modules: [m("corner", 1.0, 2.6)] },
  { wall: 1, modules: [m("doors", 0.2, 0.6), m("cooking", 0.6, 0.8), m("drawers", 0.6, 1.4), m("fridge", 0.6, 2.0)] }];

const window_ = { kind: "window", wall: 0, offset: 0, width: 0.9, height: 1.2, sill: 1.0 }; // a fridge beside it stands from 1.0

// Each case drags module from to a place s along a wall; at is where every unit of its run then is (its start, by
// the module's place in the plan), null for a drop refused.
for (const c of [
  { name: "into free floor, on the grid", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }], from: 1, s: 1.43, at: [0, 1.45] },
  { name: "near a neighbour's edge, against it", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }], from: 1, s: 0.62, at: [0, 0.6] },
  { name: "with Alt, on the fine grid and past the magnet", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }], from: 1, s: 0.627, fine: true, at: [0, 0.63] },
  { name: "onto a neighbour: it steps aside", runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0), m("doors", 0.6, 2.4)] }], from: 1, s: 1.3, at: [0.7, 1.3] },
  { name: "two packed units swap", runs: [{ wall: 0, modules: [m("sink", 0.6, 0), m("dishwasher", 0.6, 0.6), m("drawers", 0.6, 1.2)] }], from: 1, s: 0, at: [0.6, 0, 1.2] },
  { name: "the hob onto the middle of the drawers beside it: they swap", runs: corner, run: 1, from: 1, s: 1.45, at: [0.6, 1.45, 0.85, 2.05] },
  { name: "before a door: beside what it keeps clear", openings: [door], runs: [{ wall: 0, modules: [m("drawers", 0.6, 2.0)] }], from: 0, s: 0.5, at: [pastDoor] },
  { name: "a neighbour is not pushed into a door's way: the two swap", openings: [door], runs: [{ wall: 0, modules: [m("drawers", 0.6, pastDoor), m("doors", 0.6, pastDoor + 0.6)] }], from: 1, s: pastDoor, at: [pastDoor + 0.6, pastDoor] },
  { name: "against a radiator: beside it", openings: [{ kind: "radiator", wall: 0, offset: 1, width: 0.8, height: 0.5, sill: 0.12 }], runs: [{ wall: 0, modules: [m("fridge", 0.6, 2.4)] }], from: 0, s: 1.3, at: [1.8 + clearance] },
  { name: "off the wall by a radiator's depth: before it", openings: [{ kind: "radiator", wall: 0, offset: 1, width: 0.8, height: 0.5, sill: 0.12 }], runs: [{ wall: 0, modules: [m("fridge", 0.6, 2.4, { gap: 0.14 })] }], from: 0, s: 1.3, at: [1.3] },
  { name: "a full wall refuses another unit", runs: [{ wall: 0, modules: [m("drawers", 0.9, 0), m("drawers", 0.9, 0.9), m("drawers", 0.9, 1.8), m("drawers", 0.9, 2.7)] }, { wall: 2, modules: [m("doors", 0.6, 1.0)] }], run: 1, from: 0, s: 1.0, at: null },
  { name: "past the wall's end: at the end", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0)] }], from: 0, s: 3.4, at: [3.0] },
  { name: "clear of the corner unit of the run round the corner", runs: [{ wall: 0, modules: [m("corner", 1.0, 2.6)] }, { wall: 1, modules: [m("doors", 0.6, 1.0)] }], run: 1, from: 0, wall: 1, s: 0.1, at: [0.6] },
  { name: "clear of a deeper one", runs: [{ wall: 0, modules: [m("corner", 1.0, 2.6, { depth: 0.75 })] }, { wall: 1, modules: [m("doors", 0.6, 1.2)] }], run: 1, from: 0, wall: 1, s: 0.1, at: [0.75] },
  { name: "onto the corner unit of the run round the corner, at the end of the wall: beside it", runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }, { wall: 1, modules: [m("drawers", 0.6, 0)] }], from: 0, s: 3.3, at: [2.4], others: [0] },
  { name: "a wall cabinet onto a window, a tall unit past it leaving too little room: before the window", openings: [{ kind: "window", wall: 0, offset: 1.4, width: 1.2, height: 1.2, sill: 1.0 }], runs: [{ wall: 0, modules: [m("pantry", 0.6, 3.0), m("wall_cabinet", 0.6, 0)] }], from: 1, s: 2.1, at: [3.0, 1.4 - 0.6] },
  { name: "drawers onto a window whose sill is under the worktop: there, the worktop warned of", openings: [{ kind: "window", wall: 0, offset: 1.0, width: 1.2, height: 1.2, sill: 0.85 }], runs: [{ wall: 0, modules: [m("drawers", 0.6, 0)] }], from: 0, s: 1.3, at: [1.3] },
  { name: "a wall cabinet onto the middle of a window: past it, on the right", openings: [{ kind: "window", wall: 0, offset: 1.0, width: 1.2, height: 1.2, sill: 1.0 }], runs: [{ wall: 0, modules: [m("wall_cabinet", 0.6, 0)] }], from: 0, s: 1.3, at: [2.2] },
  { name: "onto a fridge round the corner kept off its wall, too little room behind it: before it", runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }, { wall: 1, modules: [m("fridge", 0.6, 0, { model: "free_60", gap: 0.1 })] }], from: 0, s: 3.0, at: [2.25], others: [0] },
  { name: "a wall cabinet over the base units, beside a tall unit", runs: [{ wall: 0, modules: [m("pantry", 0.6, 0), m("drawers", 0.6, 0.6), m("wall_cabinet", 0.6, 1.8)] }], from: 2, s: 0.3, at: [0, 0.6, 0.6] },
  { name: "a tall unit moves the base units and the wall cabinets out of its way", runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0), m("wall_cabinet", 0.6, 1.0), m("pantry", 0.6, 0)] }], from: 2, s: 1.1, at: [0.5, 0.5, 1.1] },
  { name: "a boiler over a fridge cut too high for its pipes: beside it", runs: [{ wall: 0, modules: [m("fridge", 0.6, 1.2, { height: 1.4 }), m("boiler", 0.4, 2.4)] }], from: 1, s: 1.3, at: [1.2, 1.8] },
  { name: "a wall cabinet round the corner from a window: clear of its sill", openings: [{ kind: "window", wall: 0, offset: 2.4, width: 1.2, height: 1.4, sill: 0.9 }], runs: [{ wall: 1, modules: [m("wall_cabinet", 0.6, 1.5)] }], from: 0, wall: 1, s: 0, at: [0.015] },
  { name: "a fridge to drawers that stand half under a window: they stay", openings: [window_], runs: [{ wall: 0, modules: [m("drawers", 0.6, 0.6), m("fridge", 0.6, 2.6)] }], from: 1, s: 2.0, at: [0.6, 2.0] },
  { name: "drawers onto a fridge with a window behind it: the fridge goes the other way", openings: [window_], runs: [{ wall: 0, modules: [m("fridge", 0.6, 1.0), m("drawers", 0.6, 2.6)] }], from: 1, s: 1.1, at: [1.7, 1.1] },
  { name: "past the units of another run of the wall: they step aside", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0.6)] }, { wall: 0, modules: [m("doors", 0.6, 2.4)] }], run: 1, from: 0, s: 1.1, at: [1.1], others: [0.5] },
  { name: "one that misses the second and pushes the first: the second makes room for that", runs: [{ wall: 0, modules: [m("wall_cabinet", 0.6, 0.6), m("wall_cabinet", 0.6, 1.2, { gap: 0.2 }), m("wall_cabinet", 0.6, 3.0, { depth: 0.15 })] }], from: 2, s: 0.6, at: [1.2, 1.8, 0.6] },
  { name: "pushed past units of both depths: the shallow ones share their stretch with no other", runs: [{ wall: 0, modules: [m("drawers", 0.6, 0.8), m("wall_cabinet", 0.6, 0.8), m("fridge", 0.6, 2.6)] }], from: 2, s: 1.0, at: [0.4, 0.4, 1.0] },
]) {
  test(c.name, async () => {
    const layout = await open(c.runs, { openings: c.openings });
    const from = { run: c.run || 0, index: c.from }, own = layout.spec.runs[from.run];
    const line = layout.walls[c.wall ?? (c.at ? own.wall : 0)], module = own.modules[from.index];
    const placed = layout.drag({ module, from, grab: 0, point: at(line, c.s, 0.3), metresPerPixel: 0.005, fine: c.fine });
    if (!c.at) return assert.ok(!placed.ok, `let in at ${placed.at}`);
    const { spec } = await put(layout, placed, from);
    const got = spec.runs.flatMap((run, r) => (r === from.run ? run.modules : [])).map((x) => x.at), others = spec.runs.flatMap((run, r) => (r === from.run ? [] : run.modules)).map((x) => x.at);
    for (const [is, want] of [[got, c.at], [others, c.others]]) if (want) assert.ok(is.length === want.length && is.every((at, i) => near(at, want[i])), `at ${is}, want ${want}`);
  });
}

test("a packed row names what stops the neighbour in the preview", async () => {
  const runs = [{ wall: 0, modules: [1.1, 2, 2.9].map((x) => m("drawers", 0.9, x)) }, { wall: 2, modules: [m("doors", 0.6, 1.2)] }];
  const layout = await open(runs, { sizes: { width: 3.8, depth: 2.8 }, openings: [{ ...door, offset: 0.2 }] });
  const existing = { type: "module", run: 1, index: 0 }, module = layout.moduleAt(existing);
  for (const from of [existing, null]) {
    const placed = layout.drag({ module, from, grab: 0.3, point: { x: 2.4, y: 0.3 }, metresPerPixel: 0.003 });
    assert.ok(!placed.ok && placed.moves.some((o) => o.index === 0 && o.at < 1));
    assert.match(placed.why, /Drawers.*passage.*door on wall A/);
    assert.deepEqual(placed.blockers, [{ type: "opening", index: 0 }]);
  }
});

// A place asked for by its number is the one taken, whatever has to go to the other side for it. The room is the
// rectangle unless a row says (its sizes, shape and the wall the run is at).
for (const [name, modules, index, x, want, room = {}] of [
  ["close past a neighbour: that goes past it", [m("drawers", 0.6, 0), m("doors", 1, 2)], 1, 0.2, [1.2, 0.2]],
  ["one goes past another it would stand in only on the way: that stays", [m("wall_cabinet", 0.6, 0), m("wall_cabinet", 0.3, 0.6, { gap: 0.2 }), m("wall_cabinet", 1, 0.6, { depth: 0.15 })], 2, 0, [1, 0.6, 0]],
  ["where only all of them on one side fit: there they go", [m("drawers", 0.45, 0), m("drawers", 0.45, 0.45), m("doors", 0.9, 1.8)], 2, 0, [0.9, 1.35, 0]],
  ["a fridge steps aside, and the cabinet beside it makes room for that", [m("drawers", 0.6, 0), m("fridge", 0.6, 0.6), m("wall_cabinet", 0.6, 1.2)], 0, 0.1, [0.1, 0.7, 1.3]],
  ["a fridge goes to where drawers with a cabinet over them were: the cabinet is over them again", [m("drawers", 0.6, 0), m("fridge", 0.6, 0.6), m("wall_cabinet", 0.6, 0)], 0, 0.6, [0.6, 0, 0.6], { sizes: { width: 1.6, depth: 2.8 } }],
  ["a pantry steps aside onto a cabinet that is beside the fridge now: that goes past it", [m("pantry", 0.6, 0), m("wall_cabinet", 0.6, 0.6), m("fridge", 0.91, 2.4, { model: "side_by_side" })], 2, 0, [0.91, 1.51, 0]],
  ["two cabinets on either side of a fridge swap", [m("wall_cabinet", 0.6, 0.1), m("fridge", 0.6, 0.9), m("wall_cabinet", 0.6, 1.5)], 2, 0.3, [1.5, 0.9, 0.3], { sizes: { width: 3, depth: 2.8 } }],
  ["with no room there: the nearest place, on either side", [m("drawers", 0.6, 0), m("doors", 1, 0.6)], 1, 0.2, [1.1, 0.1], { sizes: { width: 1.7, depth: 2.8 } }],
  ["beside a low cooker whose hood hangs low too: the hood makes room", [m("cooker", 0.6, 1, { height: 0.5 }), m("chimney_hood", 1.2, 1), m("fridge", 0.6, 3, { height: 1.2 })], 2, 1.6, [1, 0.4, 1.6]],
  ["where a hob was, its hood over it: that would hang lower over the fridge, and goes with the hob", [m("cooking", 0.6, 1.2, { model: "gas_60" }), m("chimney_hood", 0.6, 1.2), m("fridge", 0.6, 0, { height: 1.55 })], 2, 1.2, [1.8, 1.8, 1.2]],
  ["a hob moved along: its hood goes with it", [m("cooking", 0.6, 1), m("chimney_hood", 0.6, 1), m("drawers", 0.6, 2.5)], 0, 1.6, [1.6, 1.6, 2.5]],
  ["a hob moved along under a hood cabinet: it goes with it", [m("cooking", 0.6, 1), m("hood_cabinet", 0.6, 1), m("drawers", 0.6, 2.5)], 0, 1.6, [1.6, 1.6, 2.5]],
  ["a hob stepping aside for drawers: its hood goes with it", [m("drawers", 0.6, 0), m("cooking", 0.6, 1), m("chimney_hood", 0.6, 1)], 0, 0.7, [0.7, 1.3, 1.3]],
  ["a hob moved under a cabinet beside its hood: the hood stays", [m("cooking", 0.6, 1), m("chimney_hood", 0.6, 1), m("wall_cabinet", 0.6, 1.6)], 0, 1.6, [1.6, 1, 1.6]],
  ["a corner unit put in the corner a hob stands at: the hob steps aside, its hood with it", [m("cooking", 0.6, 0), m("chimney_hood", 0.6, 0), m("corner_l", 0.9, 2.1)], 2, 0, [0.9, 0.9, 0], { sizes: { width: 3, depth: 2.8 } }],
  ["a hob moved along under a wider hood cabinet that would go past the wall's end: it stays", [m("cooking", 0.6, 0.5), m("hood_cabinet", 0.9, 0.5)], 0, 0.8, [0.8, 0.5], { shape: "l_shape", sizes: { width: 4.2, depth: 3.4, cut_width: 1.4, cut_depth: 1.2 }, wall: 2 }],
  ["where a fridge stands, a recess beside it and a table before that: the fridge steps into the recess, clear of the table", [m("fridge", 0.6, 0), m("drawers", 0.6, 2.6)], 1, 0, [0.6, 0],
    { openings: [{ kind: "niche", wall: 0, offset: 0.6, width: 0.6, sill: 0, height: 2.4, depth: 0.3 }], items: [{ kind: "dining", model: "table_120", x: 1.5, y: 0.875, angle: 0, chairs: [] }] }],
  ["a fridge into a recess with a radiator at one end of its back, a table before it: deep in, clear of the radiator and the table", [m("fridge", 0.6, 2.6)], 0, 0.4, [0.4],
    { openings: [{ kind: "niche", wall: 0, offset: 0.4, width: 1.2, sill: 0, height: 2.4, depth: 0.3 }, { kind: "radiator", wall: 0, offset: 1.1, width: 0.5, height: 0.5, sill: 0.12 }], items: [{ kind: "dining", model: "table_120", x: 1, y: 0.875, angle: 0, chairs: [] }] }],
  ["a fridge into a recess just past the riser at its back, a table before it: as deep as there, clear of the table", [m("fridge", 0.6, 2.6, { depth: 0.65 })], 0, 0.5, [0.5],
    { openings: [{ kind: "niche", wall: 0, offset: 0.4, width: 0.7, sill: 0, height: ceiling, depth: 0.3 }, { kind: "riser", wall: 0, offset: 0.4, width: 0.1 }], items: [{ kind: "dining", model: "table_120", x: 0.8, y: 0.85, angle: 0, chairs: [] }] }],
  ["a fridge to where another stands wholly in a recess: that steps aside in it", [m("fridge", 0.6, 1), m("fridge", 0.6, 2.8)], 1, 1, [1.6, 1],
    { openings: [{ kind: "niche", wall: 0, offset: 1, width: 1.2, sill: 0, height: 2.4, depth: 0.7 }] }],
  ["drawers put between two hobs: each hob steps aside, the hood that can go with it, the other stays", [m("wall_cabinet", 0.6, 0.4), m("cooking", 0.6, 1), m("chimney_hood", 0.6, 1), m("cooking", 0.6, 1.6), m("chimney_hood", 0.6, 1.6), m("drawers", 0.6, 3)], 5, 1.3, [0.4, 0.7, 1, 1.9, 1.9, 1.3]],
]) {
  test(`at so many millimetres: ${name}`, async () => {
    const { wall = 0, ...shape } = room, layout = await open([{ wall, modules }], shape), from = { run: 0, index };
    const { spec } = await put(layout, layout.place(layout.walls[wall], layout.moduleAt(from), x, from, true), from), got = spec.runs[0].modules.map((own) => own.at);
    assert.ok(got.every((at, i) => near(at, want[i])), `at ${got}, want ${want}`);
  });
}

test("to another wall: a run there, the old one gone", async () => {
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }]), from = { run: 0, index: 0 };
  const { spec, at: there } = await put(layout, layout.drag({ module: layout.spec.runs[0].modules[0], from, grab: 0, point: at(layout.walls[2], 1, 0.3), metresPerPixel: 0.005 }), from);
  assert.deepEqual([spec.runs.length, spec.runs[0].wall, there], [1, 2, { type: "module", run: 0, index: 0 }]);
  // Where it was, round the corner, is no longer in the way of what steps aside.
  const small = await open([{ wall: 0, modules: [m("drawers", 0.6, 0.6)] }, { wall: 3, modules: [m("drawers", 0.6, 2.2)] }], { sizes: { width: 1.6, depth: 2.8 } }), leaving = { run: 1, index: 0 };
  const moved = await put(small, small.drag({ module: small.moduleAt(leaving), from: leaving, grab: 0.3, point: at(small.walls[0], 1.3, 0.3), metresPerPixel: 0.005 }), leaving);
  assert.ok(near(moved.unit.at, 1) && near(moved.spec.runs[0].modules[0].at, 0.4), `it at ${moved.unit.at}, the other at ${moved.spec.runs[0].modules[0].at}`);
});

// A unit's sizes are its own: what stands beside it makes room, what cannot refuses them.
test("sizes given to a unit where it stands", async () => {
  const layout = await open([{ wall: 0, modules: [m("fridge", 0.6, 0), m("drawers", 0.7, 0.6), m("doors", 1.5, 2.1)] }, { wall: 3, modules: [m("drawers", 0.6, 1.4)] }]);
  const from = { run: 0, index: 0 }, fridge = layout.spec.runs[0].modules[0];
  const { spec, unit } = await put(layout, layout.change(from, { ...fridge, width: 0.8, depth: 0.73 }), from);
  assert.deepEqual([unit.width, unit.depth, spec.runs[0].modules[1].at], [0.8, 0.73, 0.8]);
  const deep = await put(layout, layout.change(from, { ...fridge, depth: 0.9, gap: 0.3 }), from);
  assert.equal(deep.unit.at, 0.6, "reaching the drawers round the corner, it moves over");
  assert.ok(!layout.change(from, { ...fridge, width: 1.5 }).ok, "with no room for them all");
  assert.deepEqual(layout.limits(fridge).width, catalog.kitchen.sizes.free.width, "any width its row allows");
  // The cabinet beside it has no room but where the fridge moves over for it.
  const snug = await open([{ wall: 0, modules: [m("fridge", 0.6, 0.4), m("wall_cabinet", 0.6, 1)] }], { sizes: { width: 1.6, depth: 2.8 } });
  assert.ok(near((await put(snug, snug.change(from, { ...snug.moduleAt(from), width: 0.8 }), from)).unit.at, 0.2));
  const low = await open([{ wall: 0, modules: [m("fridge", 0.6, 0)] }], { height: 2.2 }), [own] = low.spec.runs[0].modules;
  assert.match(low.change(from, { ...own, height: 2.3 }).why, /higher than the room/);
  const open_ = await open([], { ...big, height: 2.2 }), free = open_.drag({ module: m("fridge", 0.6, 0, { height: 2.3 }), from: null, grab: 0.3, point: { x: 2.6, y: 2.3 }, metresPerPixel: 0.005 });
  assert.ok(free.line.wall < 0 && !free.ok && /higher than the room/.test(free.why), `on open floor too: ${JSON.stringify([free.line.wall, free.why])}`);
  assert.match(low.spot(m("boiler", 0.45, 0, { model: "combi_45" }), null).why, /higher than the room/, "a boiler too high to hang there");
  // A shelf hung by its board's height hangs there on the page as on the server, the room over its board ending at the
  // ceiling; made a wall cabinet, it hangs where that comes.
  const shelves = await open([{ wall: 0, modules: [m("wall_shelf", 0.6, 0.3)] }], { height: 2.7 }), [shelf] = shelves.spec.runs[0].modules;
  const hung = await put(shelves, shelves.change(from, { ...shelf, bottom: 2.55 }), from), { analysis } = await ask("/api/build", hung.spec);
  const { z0, z1 } = hung.layout.placedAt({ type: "module", ...from }).unit;
  assert.deepEqual([hung.unit.bottom, z0, z1], [2.55, analysis.uppers[0].z0, analysis.uppers[0].z1]);
  assert.ok(near(z1, 2.7), `the room over its board ends at the ceiling: ${z1}`);
  assert.equal(shelves.ofKind({ ...shelf, bottom: 2.55 }, "wall_cabinet").bottom, undefined);
});

// Shelves and rails hang one over another. The shelf there hangs from the height it comes at (own); the others' heights
// are said from it. do is what is done to the last one; at is where it then starts and hangs from, null for refused; the
// others stay as they are unless pushed says where the first goes.
test("shelves and rails hang one over another, where nothing makes room sideways for a height", async () => {
  const kind = (id) => catalog.modules.find((k) => k.id === id).sizes[""], own = kind("wall_shelf").bottom, { shelf_step: step, shelf_room: gap, shelf } = catalog.kitchen.wall_cabinet, board = shelf + gap;
  const boiler = catalog.modules.find((k) => k.id === "boiler"), { bottom: hangs, height: tall } = boiler.sizes[boiler.model], flued = hangs + tall + boiler.above; // over the flue
  const s = (at, up = 0, width = 0.6) => m("wall_shelf", width, at, up ? { bottom: own + up } : {}), rail = kind("rail");
  const drag = (point, more = {}) => (lay, from) => lay.drag({ module: lay.moduleAt(from), from, grab: 0.3, point: at(lay.walls[0], point + 0.3, 0.1), metresPerPixel: 0.005, line: lay.walls[0], ...more });
  const raise = (by) => (lay, from) => lay.raised(from, by), typed = (bottom) => (lay, from) => lay.change(from, { ...lay.moduleAt(from), bottom });
  for (const { name, height = 2.7, openings, hung, how, to, pushed, why } of [
    { name: "dropped on another: a step over it", hung: [s(1), s(2)], how: drag(1), to: [1, step] },
    { name: "on two: under them, the nearer", hung: [s(1, step), s(1), s(2)], how: drag(1), to: [1, -step] },
    { name: "on three: past them", hung: [s(1), s(1, step), s(1, -step), s(2)], how: drag(1), to: [1, 2 * step] },
    { name: "with no step free under a low ceiling: as close as it goes", height: 2.3, hung: [s(1), s(1, 0.25), s(1, -0.25), s(2)], how: drag(1), to: [1, 0.25 + board] },
    { name: "beside another: that steps aside", hung: [s(1), s(2)], how: drag(1.4), to: [1.4, 0], pushed: 0.8 },
    { name: "held higher in 3D: there, on the grid from the ceiling, in line with the one under it", hung: [s(1), s(2)], how: drag(1.02, { low: 2.7 - shelf - 0.51 }), to: [1, 2.7 - shelf - 0.5 - own] },
    { name: "held a little off the height of the other: in line with it", hung: [s(1, 0.13), s(2)], how: drag(2.4, { low: own + 0.11 }), to: [2.4, 0.13] },
    { name: "raised past the one over it", hung: [s(1, 0.25), s(1)], how: raise(0.05), to: [1, 0.25 + board] },
    { name: "raised past a window", openings: [{ kind: "window", wall: 0, offset: 1, width: 1, sill: 1.65, height: 0.45 }], hung: [s(1, 1.41 - own)], how: raise(0.05), to: [1, 2.1 - own] },
    { name: "a rail raised past the flue over a boiler", hung: [m("boiler", 0.4, 1), m("rail", 0.4, 1, { bottom: 1.16 })], how: raise(0.05), to: [1, flued - own] },
    { name: "dropped on a shelf beside a boiler: past both", hung: [s(1, 0, 0.4), m("boiler", 0.4, 1.4), s(2, 0, 0.8)], how: drag(1), to: [1, flued - own] },
    { name: "lowered", hung: [s(1), s(2)], how: raise(-0.05), to: [2, -0.05] },
    { name: "typed into another: refused for it", hung: [s(1, 0.4), s(1)], how: typed(own + 0.35), to: null, why: /Open shelf would overlap the open shelf/ },
    { name: "typed between two", hung: [s(1), s(1, 0.5), s(1, -0.25)], how: typed(own + 0.25), to: [1, 0.25] },
    { name: "a rail under a wall cabinet, over the worktop", hung: [m("wall_cabinet", 0.6, 1), m("rail", 0.6, 2)], how: drag(1), to: [1, rail.bottom - own] },
    { name: "a rail on another: a step over it", hung: [m("rail", 0.6, 1), m("rail", 0.6, 2)], how: drag(1), to: [1, rail.bottom - own + step] },
  ]) {
    const layout = await open([{ wall: 0, modules: hung }], { height, openings }), from = { run: 0, index: hung.length - 1 }, placed = how(layout, from);
    if (!to) { assert.ok(!placed.ok && why.test(placed.why), `${name}: ${placed.why}`); continue; }
    const now = await put(layout, placed, from), { s0, unit } = now.layout.placedAt(now.at), others = (lay, not) => lay.units.filter((o) => o.index !== not).map((o) => [o.s0, o.unit.z0]);
    assert.ok(near(s0, to[0]) && near(unit.z0, own + to[1]), `${name}: from ${s0}, ${unit.z0 - own} over the first`);
    if (pushed) assert.ok(near(now.layout.units[0].s0, pushed), `${name}: the other from ${now.layout.units[0].s0}`);
    else assert.deepEqual(others(now.layout, from.index), others(layout, from.index), name);
  }
  // Added or duplicated with a shelf selected, it goes over that one; made wider, a shelf pushes the one beside it still.
  const layout = await open([{ wall: 0, modules: [s(1), s(1.6)] }], { height: 2.7 }), from = { run: 0, index: 0 }, over = await put(layout, layout.spot(s(0), { type: "module", ...from }), null);
  assert.deepEqual([over.unit.at, near(over.unit.bottom, own + step)], [1, true]);
  // Of two, over the one selected, or under it where the other is over it: a new one as a copy of it.
  const two = await open([{ wall: 0, modules: [s(1), s(1, step)] }], { height: 2.7 });
  for (const [index, up] of [[0, -step], [1, 2 * step]]) {
    const near_ = { type: "module", run: 0, index };
    assert.deepEqual([s(0), two.moduleAt(near_)].map((module) => Math.round((two.spot(module, near_).unit.z0 - own) * 1000)), [up, up].map((v) => Math.round(v * 1000)), `by the shelf ${index}`);
  }
  assert.ok(near((await put(layout, layout.change(from, { ...layout.moduleAt(from), width: 1.2 }), from)).spec.runs[0].modules[1].at, 2.2));
});

test("a window leaves a hood over an electric cooker no room: one lower than the hood says, one higher", async () => {
  // Over the cooker the hood's bottom is at 1.5 m, over a gas hob at 1.6: the window ends between.
  const layout = await open([{ wall: 0, modules: [m("cooker", 0.6, 1.5), m("cooking", 0.6, 2.7, { model: "gas_60" })] }], { openings: [{ kind: "window", wall: 0, offset: 1.2, width: 2.2, height: 0.554, sill: 1.0 }] });
  const over = (x) => layout.place(layout.walls[0], m("chimney_hood", 0.6), x);
  assert.ok(!near(over(1.5).at, 1.5), "over the cooker");
  assert.ok(near(over(2.7).at, 2.7), "over the gas hob");
  // With no hob under it the hood hangs lower, in front of the window: the hob stays where it is under the hood.
  const { layout: under } = await put(layout, over(2.7), null), gas = { type: "module", run: 0, index: 1 }, hob = under.moduleAt(gas);
  for (const [name, placed, ok] of [
    ["to the next wall with no hood over it", layout.place(layout.walls[1], hob, 1, gas), true],
    ["to the next wall from under it", under.place(under.walls[1], hob, 1, gas), false],
    ["off the wall, under it still", under.change(gas, { ...hob, gap: 0.1 }), true],
    ["deep and off the wall, its hob out from under it", under.change(gas, { ...hob, gap: 0.3, depth: 0.9 }), false],
  ]) {
    assert.equal(placed.ok, ok, name);
    if (ok) await put(name.includes("no hood") ? layout : under, placed, gas);
  }
});

test("a new unit: above the base unit selected or beside it, a hood over the hob, else the first free place", async () => {
  const layout = await open([{ wall: 1, modules: [m("drawers", 0.6, 0.2), m("cooking", 0.6, 1.4)] }]), selected = { type: "module", run: 0, index: 0 };
  for (const [module, near_, wall, at] of [[m("wall_cabinet", 0.6), selected, 1, 0.2], [m("doors", 0.6), selected, 1, 0.8], [m("chimney_hood", 0.6), selected, 1, 1.4], [m("boiler", 0.4), null, 1, 0]]) {
    const placed = layout.spot(module, near_);
    assert.ok(placed.line.wall === wall && near(placed.at, at), `${module.kind}: wall ${placed.line.wall} at ${placed.at}, want ${at}`);
    await put(layout, placed, null);
  }
  // A hood that hangs low, over a low cooker, runs into the fridge beside it only where it is wider than the cooker.
  const low = await open([{ wall: 0, modules: [m("cooker", 0.45, 1, { height: 0.5 }), m("fridge", 0.6, 1.45, { height: 1.2 })] }]), hood = low.spot(m("chimney_hood", 0.6), null);
  assert.deepEqual([hood.line.wall, Math.round(hood.at * 1000)], [0, 850]);
  await put(low, hood, null);
  // Over a unit where some wall over it is free, nothing moving: a wall cabinet over the drawers selected, a hood over
  // the hob (the one selected).
  const window_ = { kind: "window", wall: 0, offset: 0, width: 1.2, height: 1.2, sill: 1 }, arch = { kind: "arch", wall: 0, offset: 0.2, width: 0.9, height: 2.1, sill: 0, rise: 0.45 };
  for (const [name, modules, openings, kind, index, want] of [
    ["drawers past an arch, not before it", [m("drawers", 0.6, 2.4)], [arch], "drawers", null, 1100],
    ["a wall cabinet where a window leaves room over the drawers", [m("drawers", 0.9, 1), m("wall_cabinet", 0.6, 1.9)], [window_], "wall_cabinet", 0, 1200],
    ["a wall cabinet between two over the drawers", [m("drawers", 0.9, 1), m("wall_cabinet", 0.3, 1), m("wall_cabinet", 0.6, 1.9)], [], "wall_cabinet", 0, 1300],
    ["a hood beside a cabinet over the hob", [m("cooking", 0.6, 1), m("wall_cabinet", 0.6, 0.5)], [], "chimney_hood", 0, 1100],
    ["a hood over the second hob, selected", [m("cooking", 0.6, 0.2), m("drawers", 0.6, 0.8), m("cooking", 0.6, 2)], [], "chimney_hood", 2, 2000],
    ["a wall cabinet beside a raised sink's tap, at its wall", [m("sink", 0.6, 1, { height: 1.2 }), m("drawers", 0.6, 1.6)], [], "wall_cabinet", 0, 1318],
    ["a hood over a gas hob, as high over it as clears a fridge", [m("cooking", 0.6, 1, { model: "gas_60" }), m("wall_cabinet", 0.6, 0.5), m("fridge", 0.6, 1.6, { height: 1.55 })], [], "chimney_hood", null, 1100],
  ]) {
    const plan = await open([{ wall: 0, modules }], { openings }), placed = plan.spot(m(kind, 0.6), index == null ? null : { type: "module", run: 0, index });
    assert.deepEqual([Math.round(placed.at * 1000), placed.moves.length], [want, 0], name);
    await put(plan, placed, null);
  }
  // So over the unit selected placed freely (a base unit given a height of its own is) at wall A, no further off it than a
  // unit of the wall's run may stand (plan.Analysis.Against); further off it is at no wall: the first free place.
  for (const [name, kind, off, want] of [
    ["a hood over a hob placed freely at the wall", "cooking", 0.02, 1500],
    ["a wall cabinet over drawers placed freely at the wall", "drawers", 0.02, 1500],
    ["a hood with the hob placed freely further off", "cooking", 0.35, 0],
  ]) {
    const plan = await open([{ wall: 0, modules: [m("drawers", 0.6, 0.2)] }, { wall: -1, free: true, origin: { x: 1.5, y: off }, angle: 0, modules: [m(kind, 0.6, 0, { height: 0.9 })] }]);
    const placed = plan.spot(m(kind === "cooking" ? "chimney_hood" : "wall_cabinet", 0.6), { type: "module", run: 1, index: 0 });
    assert.deepEqual([placed.line.wall, Math.round(placed.at * 1000), placed.moves.length], [0, want, 0], name);
    await put(plan, placed, null);
  }
  // Another beside drawers with a radiator in the way on their right: against their left side.
  const warm = await open([{ wall: 0, modules: [m("drawers", 0.6, 1)] }], { openings: [{ kind: "radiator", wall: 0, offset: 1.7, width: 0.4, height: 0.5, sill: 0.12 }] });
  const copy = warm.spot(m("drawers", 0.6), { type: "module", run: 0, index: 0 });
  assert.deepEqual([copy.line.wall, Math.round(copy.at * 1000)], [0, 400]);
  await put(warm, copy, null);
  // In a room with a corner cut so deep that its straight walls have no room, a fridge goes along the cut, clear of the
  // walls either side of it.
  const { spec: cut } = await ask("/api/new", { shape: "chamfer" });
  const cutRoom = await sent({ ...cut, runs: [], items: [], room: { ...cut.room, sizes: { width: 2.1, depth: 2.1, cut_width: 1.8 }, openings: [{ kind: "window", wall: 0, offset: 0.1, width: 1.2, height: 1.4, sill: 0.9 }] } });
  const fridge = cutRoom.spot(m("fridge", 0.6), null);
  assert.equal(fridge?.line.wall, 2);
  // Moved along the cut, it measures the floor free before it from the wall past the corner, not from the cut's end.
  assert.equal(Math.round(cutRoom.place(fridge.line, fridge.module, 0.25).labels[0].length * 1000), 24);
  await put(cutRoom, fridge, null);
  // With a table too near the wall for it but before a recess, it goes into the recess, standing sunk there.
  const nook = await open([], { sizes: { width: 2, depth: 2.8 }, openings: [{ kind: "niche", wall: 0, offset: 0.7, width: 0.7, sill: 0, height: 2.4, depth: 0.3 }], items: [{ kind: "dining", model: "table_120", x: 1, y: 0.875, angle: 0, chairs: [] }] });
  const sunk = nook.spot(m("fridge", 0.6), null);
  assert.deepEqual([sunk?.line.wall, Math.round(sunk?.at * 1000)], [0, 700]);
  await put(nook, sunk, null);
});

const big = { sizes: { width: 5.2, depth: 4.6 } }; // a room with open floor

test("a corner unit of two walls stands in a square corner of the room, what is along both walls stepping aside", async () => {
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 2.4), m("drawers", 0.6, 3.0)] }, { wall: 1, modules: [m("doors", 0.6, 0.6), m("doors", 0.6, 1.2)] }]);
  const [a, b] = layout.walls, ats = (spec, wall) => spec.runs.filter((r) => r.wall === wall).flatMap((r) => r.modules.map((x) => Math.round(x.at * 1000))).sort((p, q) => p - q);
  // Dropped by either end of a wall: into that corner, the units of both walls stepping aside for its two arms.
  for (const [name, line, kind, x, at, want] of [
    ["L-shaped, by the end of wall A", a, "corner_l", 2.6, 2700, [[1500, 2100, 2700], [900, 1500]]],
    ["diagonal, by the start of wall B", b, "corner_diagonal", 0.1, 0, [[1500, 2100], [0, 900, 1500]]],
  ]) {
    const placed = layout.place(line, m(kind, 0.9), x);
    assert.deepEqual([placed.ok, Math.round(placed.at * 1000)], [true, at], `${name}: ${placed.why}`);
    const { spec } = await put(layout, placed, null);
    assert.deepEqual([ats(spec, 0), ats(spec, 1)], want, name);
  }
  // Asked for the middle of an empty wall it goes to the nearer end; nowhere off the walls, nor at a wall with no such end.
  const empty = await open([]), length = empty.walls[0].length;
  assert.deepEqual([1.2, 2.2].map((x) => Math.round(empty.place(empty.walls[0], m("corner_l", 0.9), x).at * 1000)), [0, Math.round((length - 0.9) * 1000)]);
  const floor = (await open([], big)).drag({ module: m("corner_l", 0.9), from: null, grab: 0.45, point: { x: 2.6, y: 2.3 }, metresPerPixel: 0.005 });
  const { spec: cut } = await ask("/api/new", { shape: "chamfer" }), chamfer = await sent({ ...cut, runs: [], items: [], room: { ...cut.room, openings: [] } });
  assert.deepEqual([floor.why, chamfer.place(chamfer.walls[2], m("corner_l", 0.9), 0.2).why], [IN_CORNER, IN_CORNER]);
  // Where the nearer corner has no room it does not jump the wall to the other.
  const doorway = await open([], { openings: [{ ...door, wall: 1, offset: 0.4 }] });
  const blocked = doorway.place(doorway.walls[0], m("corner_l", 0.9), 2.6);
  assert.deepEqual([blocked.ok, doorway.place(doorway.walls[0], m("corner_l", 0.9), 0.2).ok], [false, true]);
  assert.match(blocked.why, /door on wall B/);
  assert.deepEqual(blocked.blockers, [{ type: "opening", index: 0 }]);
  // By a window round the corner whose sill is under the worktop its arm there stands before the window, as base units of
  // that wall do, where drawers of its own wall keep clear of the sill.
  const low = await open([], { openings: [{ kind: "window", wall: 1, offset: 0.3, width: 1.2, height: 1.4, sill: 0.85 }] });
  const byWindow = low.place(low.walls[0], m("corner_l", 0.9), 2.7), drawersBy = low.place(low.walls[0], m("drawers", 0.6), 3.0);
  assert.deepEqual([byWindow.ok, Math.round(byWindow.at * 1000), drawersBy.at < 3.0 - 0.01], [true, 2700, true], byWindow.why);
  await put(low, byWindow, null);
  // A door brought onto the wall round the corner keeps clear of the arm along it; the slant of a diagonal one keeps to
  // the room, out of an L-shaped room's cut-out, where the L of an L-shaped one fits.
  const short = await open([], { sizes: { ...room.room.sizes, depth: 1.9 } }), { layout: armed } = await put(short, short.place(short.walls[0], m("corner_l", 0.9), 2.7), null);
  const doorSpot = armed.openingSpot({ ...door, wall: 1 }, [1]);
  await sent({ ...armed.spec, room: { ...armed.spec.room, openings: [{ ...door, ...doorSpot }] } });
  // A window whose sill is under the worktop, brought there, may stand over that arm as over a base unit of the wall.
  const pantried = await open([{ wall: 1, modules: [m("pantry", 0.6, 1.3)] }], { sizes: { ...room.room.sizes, depth: 2.0 } });
  const { layout: lit } = await put(pantried, pantried.place(pantried.walls[0], m("corner_l", 0.9), 2.7), null), lowWindow = { kind: "window", wall: 1, offset: 0, width: 1.2, height: 1.4, sill: 0.85 };
  await sent({ ...lit.spec, room: { ...lit.spec.room, openings: [{ ...lowWindow, ...lit.openingSpot(lowWindow, [1]) }] } });
  const { spec: cutOut } = await ask("/api/new", { shape: "l_shape" });
  const narrow = await built({ ...cutOut, runs: [], items: [], room: { ...cutOut.room, openings: [], sizes: { width: 3.6, depth: 3.6, cut_width: 2.9, cut_depth: 2.9 } } });
  assert.deepEqual(["corner_diagonal", "corner_l"].map((kind) => narrow.place(narrow.walls[0], m(kind, 0.9), 0).ok), [false, true]);
  // In its corner nothing moves it: a unit dragged into its arm round the corner stops there; it does not turn, nor leave the
  // walls; given a width it keeps its corner; a corner cabinet hangs over it.
  let { layout: cornered, at: ref } = await put(empty, empty.place(empty.walls[0], m("corner_l", 0.9), 2.7), null);
  const pushed = cornered.place(cornered.walls[1], m("drawers", 0.6), 0.4);
  assert.deepEqual([pushed.ok, Math.round(pushed.at * 1000), pushed.moves.length], [true, 900, 0], "stopped at its arm");
  assert.deepEqual([cornered.quarter(ref), cornered.detach(ref)], [null, null]);
  const wider = cornered.change(ref, { ...cornered.moduleAt(ref), width: 1.0 });
  assert.ok(wider.ok && near(wider.at, length - 1.0), `widened to ${wider.at}`);
  const over = cornered.place(cornered.walls[0], m("wall_corner_l", 0.6), 3.0);
  assert.deepEqual([over.ok, Math.round(over.at * 1000), over.moves.length], [true, 3000, 0]);
  ({ layout: cornered } = await put(cornered, over, null));
  // Given another shape it keeps the sizes it was given, its own shape changing nothing; the widths offered leave room for
  // its doors.
  const given = { ...cornered.moduleAt(ref), width: 1.1, depth: 0.7 }, sizes = ({ width, depth }) => [width, depth];
  assert.deepEqual([cornered.ofKind(given, "corner_l") === given, sizes(cornered.ofKind(given, "corner_diagonal"))], [true, [1.1, 0.7]]);
  assert.deepEqual(cornered.widths({ ...given, depth: 0.8 }), [1.0]);
  // Clicked in, it goes into the first corner with room, the selected unit's wall first.
  const clicked = cornered.spot(m("corner_diagonal", 0.9), { type: "module", ...ref });
  assert.deepEqual([clicked.ok, clicked.line.wall, Math.round(clicked.at * 1000)], [true, 0, 0]);
  await put(cornered, clicked, null);
});

// ---- Standing free ----------------------------------------------------------------------------------------

test("a unit dropped on the open floor stands free, facing the nearest wall; its old run goes", async () => {
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.0, { gap: 0.1 })] }], big), from = { run: 0, index: 0 };
  const placed = layout.drag({ module: layout.spec.runs[0].modules[0], from, grab: 0.3, point: { x: 2.6, y: 1.9 }, metresPerPixel: 0.005 });
  assert.ok(near(placed.line.normal.x, 0) && near(placed.line.normal.y, -1), "its front faces wall A, the nearest");
  const { spec, unit } = await put(layout, placed, from);
  assert.deepEqual([spec.runs.length, spec.runs[0].wall, unit.gap], [1, -1, undefined]);
  const { x } = spec.runs[0].origin;
  assert.ok(near(x / grid, Math.round(x / grid)), "its line on the room's grid");
});

test("a fridge dropped on the open floor turns its doors to the room, and keeps the way it is turned when moved", async () => {
  const base = await open([{ wall: 0, modules: [m("drawers", 1.5, 1.5), m("drawers", 1.2, 3)] }], big);
  const drop = (layout, point, from = null) => layout.drag({ module: from ? layout.moduleAt(from) : m("fridge", 0.6), from, grab: 0.3, point, metresPerPixel: 0.005 });
  const placed = drop(base, { x: 2.6, y: 1.9 });
  assert.ok(placed.line.wall < 0 && near(placed.line.normal.y, 1), `faces ${JSON.stringify(placed.line.normal)}`);
  const beside = await open([], { sizes: { width: 6, depth: 5 }, items: [{ kind: "dining", model: "table_120", width: 0.9, depth: 0.6, x: 2.9, y: 2, angle: 0, chairs: [] }] }), past = drop(beside, { x: 2, y: 2 });
  assert.ok(past.line.wall < 0 && near(past.line.normal.y, 1), `a table in its way, it faces ${JSON.stringify(past.line.normal)}`);
  const deep = await open([{ wall: 0, modules: [m("drawers", 1.2, 2, { depth: 1.2 })] }], { sizes: { width: 6, depth: 5 } });
  assert.deepEqual([[2.6, 1.6], [3.4, 1.6], [4.4, 1.6], [2.6, 2.2]].map(([x, y]) => drop(deep, { x, y }).line.wall), [0, 0, -1, -1], "open floor begins as far from a deep unit as from a wall's other units");
  const off = deep.drag({ module: m("drawers", 0.6, 0, { gap: 0.25 }), from: null, grab: 0.3, point: { x: 4.2, y: 1.6 }, metresPerPixel: 0.005 });
  assert.equal(off.line.wall, 0, "and from where one kept off the wall would stand");
  // The wall of the cut-out is behind the point, its line as near as the wall that is.
  const cut = await ask("/api/new", { shape: "l_shape" }), shaped = await built({ ...cut.spec, runs: [], items: [], room: { ...cut.spec.room, openings: [], sizes: { width: 6, depth: 6, cut_width: 2, cut_depth: 3 } } });
  const { normal } = shaped.drag({ module: m("drawers", 0.6), from: null, grab: 0.3, point: { x: 2.25, y: 4 }, metresPerPixel: 0.005 }).line;
  assert.ok(near(normal.x, 1) && near(normal.y, 0), `a base unit faces ${JSON.stringify(normal)}, not the nearest wall`);
  let { layout, at } = await put(base, placed, null);
  ({ layout, at } = await turn(layout, at));
  const moved = drop(layout, { x: 2.2, y: 2.4 }, at);
  assert.deepEqual([moved.line.wall, moved.line.angle], [-1, layout.lineOf(at.run).angle]);
  ({ layout, at } = await put(layout, moved, at));
  assert.equal(drop(layout, { x: 4.2, y: 2.4 }).line.run, null, "another dropped two metres past it does not join it");
  assert.equal(drop(layout, { x: 2.2, y: 0.3 }, at).line.wall, 0, "taken to the wall it stands at it");
});

test("a unit placed freely stands where it is put, lined up with nothing, till it is lined up again", async () => {
  const radiator = { kind: "radiator", wall: 0, offset: 2, width: 0.8, height: 0.5, sill: 0.12 }, first = { run: 0, index: 0 };
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.0, { gap: 0.1 }), m("fridge", 0.6, 3.6)] }], { ...big, openings: [radiator] }), wallA = layout.walls[0];
  const corner = (lay, ref) => at(lay.lineOf(ref.run), lay.placedAt(ref).s0, lay.placedAt(ref).unit.gap), same = (p, q) => near(p.x, q.x) && near(p.y, q.y);
  // Set free where it stands: on a run of its own, its body where it was, no distance to a wall, no overhang behind it.
  let { layout: free, at: freed, unit } = await put(layout, layout.detach(first), first);
  const { depth } = free.comes(unit), run = () => free.spec.runs[freed.run];
  assert.deepEqual([run().wall, run().free, unit.gap, near(free.placedAt(freed).unit.back, 0)], [-1, true, undefined, true]);
  assert.ok(same(corner(free, freed), at(wallA, 1.0, 0.1)), "its body where it was");
  const recessed = await open([{ wall: 0, modules: [m("fridge", 0.6, 1.05)] }], { openings: [{ kind: "niche", wall: 0, offset: 1, width: 0.7, sill: 0, height: 2.4, depth: 0.3 }] });
  const lifted = await put(recessed, recessed.detach(first), first);
  assert.ok(same(corner(lifted.layout, lifted.at), at(recessed.walls[0], 1.05, 0)), "one sunk in a recess out of it, at the wall's line");
  // Dragged, it goes where it is put: before a radiator, nearer the wall than a unit at the wall may stand by it; so near
  // the wall that one not placed freely goes to it.
  const drag = (lay, from, module, s, t) => lay.drag({ module, from, grab: 0.3, behind: depth / 2, point: at(wallA, s + 0.3, t + depth / 2), metresPerPixel: 0.005 });
  for (const [s, t] of [[2.1, 0.15], [0.3, 0.05]]) {
    const placed = drag(free, freed, unit, s, t), lined = drag(free, null, m("drawers", 0.6), s, t);
    assert.deepEqual([placed.ok, placed.line.wall, placed.line.free, lined.line.wall], [true, -1, true, 0], `to ${[s, t]}`);
    ({ layout: free, at: freed, unit } = await put(free, placed, freed));
    assert.ok(same(corner(free, freed), at(wallA, s, t)) && run().free, `it stands at ${[s, t]}, placed freely`);
  }
  // Flush with the wall before a window there, its sill lower than the worktop, as a unit of the wall's run may stand: its
  // worktop over the sill warned of, not refused (plan.Analysis.lets).
  const low = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }], { ...big, openings: [{ kind: "window", wall: 0, offset: 1.6, width: 1.2, height: 1.2, sill: 0.85 }] });
  const set = await put(low, low.detach(first), first), sill = drag(set.layout, set.at, set.unit, 2.0, 0);
  assert.deepEqual([sill.ok, sill.line.wall, sill.line.free], [true, -1, true], `before the window: ${sill.why}`);
  const { analysis: under } = await ask("/api/build", (await put(set.layout, sill, set.at)).spec);
  assert.deepEqual(under.checks.filter((c) => /window/.test(c.message)).map((c) => [c.severity, c.rule]), [["warning", "sill"]]);
  // With no overhang behind it, it moves nearer the wall; turned, it stays placed freely, its back by the wall or not.
  const nearer = { origin: at(wallA, 0.3, 0.02), angle: run().angle };
  assert.ok(free.islandFits(freed.run, nearer) && !free.islandFits(freed.run, { ...nearer, origin: at(wallA, 0.3, 0.01 - free.overhang) }));
  for (let quarter = 0; quarter < 4; quarter++) {
    ({ layout: free, at: freed } = await turn(free, freed, `turn ${quarter + 1}`));
    assert.deepEqual([run().wall, run().free, run().modules.length], [-1, true, 1], `turn ${quarter + 1}`);
  }
  // Nothing goes beside it but another placed freely, of its own: from the tray, or a copy.
  const { layout: out, at: middle } = await put(free, drag(free, freed, unit, 2.3, 2), freed);
  const beside = drag(out, null, m("doors", 0.6), 2.9, 2), copy = out.spot(m("doors", 0.6), { type: "module", ...middle });
  assert.ok(beside.line.run !== middle.run && copy.line.free && copy.line.run == null, `dropped beside it on ${beside.line.key}, copied on ${copy.line.key}`);
  const copied = await put(out, copy, null);
  assert.deepEqual(copied.spec.runs.map((r) => [r.wall, !!r.free, r.modules.length]), [[0, false, 1], [-1, true, 1], [-1, true, 1]]);
  // Widened towards the copy beside it, it grows the other way; lined up again with no wall in reach, it stays there.
  const widened = await put(copied.layout, copied.layout.change(middle, { ...copied.layout.moduleAt(middle), width: 0.8 }), middle);
  const was = corner(widened.layout, widened.at), stays = await put(widened.layout, widened.layout.attach(widened.at), widened.at);
  assert.ok(stays.spec.runs[stays.at.run].wall < 0 && same(corner(stays.layout, stays.at), was), "it stays where it stood");
  // Lined up again: at the wall its back is by, as far off it; else at the wall within reach; else standing free where it
  // is, with the overhang behind its worktop an island's base unit has.
  for (const [name, s, t, wall, gap] of [["by the wall", 0.3, 0.05, 0, 0.05], ["within reach of the wall", 1.2, 0.4, 0, undefined], ["far from it", 2.3, 2, -1, undefined]]) {
    const { layout: there, at: ref } = await put(free, drag(free, freed, unit, s, t), freed);
    const back = await put(there, there.attach(ref), ref), stood = back.spec.runs[back.at.run];
    assert.deepEqual([stood.wall, !!stood.free, back.unit.gap], [wall, false, gap], name);
    if (wall < 0) assert.ok(near(back.layout.placedAt(back.at).unit.back, -back.layout.overhang) && same(corner(back.layout, back.at), at(wallA, s, t)), `${name}: where it was, its overhang behind it`);
  }
});

// turn turns a unit a quarter as Rotate does, sends the plan and says where the unit is then; what is turned, for a refusal.
async function turn(layout, from, what = "") {
  const turned = layout.quarter(from);
  assert.ok(turned.ok, `${what} refused: ${turned.why}`);
  if (turned.module) return put(layout, turned, from);
  const spec = structuredClone(layout.spec);
  Object.assign(spec.runs[turned.run], { origin: turned.origin, angle: turned.angle });
  return { layout: await sent(spec), at: from };
}

test("a fridge at a wall turned a quarter at a time comes back to the wall", async () => {
  // Drawers standing free have their worktop's overhang behind them: they turn where it misses the next drawers.
  for (const [name, beside, module, extra = {}] of [["a fridge kept off it", 0.6, m("fridge", 0.6, 1.2, { gap: 0.1 })], ["a fridge less than a grid cell off it", 0.6, m("fridge", 0.6, 1.2, { gap: 0.03 })],
    ["drawers wider than deep, kept off it", 0, m("drawers", 0.8, 1.2, { gap: 0.2 })], ["drawers whose overhang meets the next", 1.8, m("drawers", 0.6, 1.2)],
    ["a fridge deeper than wide by the corner, its turns going by the next wall, drawers beside", 3.75, m("fridge", 0.6, 4.35, { gap: 0.2, depth: 0.8 })],
    ["drawers deeper than wide moved in from the wall on a turn, a table in front", 3, m("drawers", 0.6, 1.5, { depth: 0.8 }), { items: [{ kind: "dining", model: "nook_90", x: 1.8, y: 1.15, angle: 0, chairs: [] }] }],
    ["a fridge between windows, as close to them as a unit at the wall may be", 4.2, m("fridge", 0.6, 1.5, { gap: 0.025 }), { openings: [0.2, 2.2].map((offset) => ({ kind: "window", wall: 0, offset, width: 1.2, height: 1.4, sill: 0.9 })) }],
    ["a fridge by a window, the drawers beside it stepping aside to the end of the wall", 2.1, m("fridge", 0.6, 1.5, { gap: 0.05, depth: 0.7 }), { sizes: { width: 2.75, depth: 2.8 }, openings: [{ kind: "window", wall: 0, offset: 0.2, width: 1.2, height: 1.4, sill: 0.9 }] }],
    ["drawers whose worktop passes over a table, a shallow unit beside stepping aside", m("doors", 0.6, 0.6, { depth: 0.4 }), m("drawers", 0.6, 0), { items: [{ kind: "dining", model: "nook_90", x: 1.1, y: 0.8, angle: 0, chairs: [] }] }],
    ["a fridge sunk in a recess: out of it at the wall's line, back in it", 0.6, m("fridge", 0.6, 1.5, { depth: 0.6 }), { openings: [{ kind: "niche", wall: 0, offset: 1.4, width: 0.8, sill: 0, height: 2.4, depth: 0.3 }] }]]) {
    let layout = await open([{ wall: 0, modules: [typeof beside === "number" ? m("drawers", 0.6, beside) : beside, module] }], { ...big, ...extra });
    let from = { run: 0, index: 1 };
    const faces = [];
    for (let quarter = 0; quarter < 4; quarter++) {
      ({ layout, at: from } = await turn(layout, from, `${name}, turn ${quarter + 1}`));
      const { normal } = layout.lineOf(from.run);
      faces.push([Math.round(normal.x), Math.round(normal.y)].join());
    }
    assert.equal(new Set(faces).size, 4, `${name}: it faced ${faces.join(" ")}`);
    const back = layout.moduleAt(from);
    assert.ok(layout.spec.runs[from.run].wall === 0 && near(back.at, module.at) && near(back.gap || 0, module.gap || 0), `${name}: back at wall A where it was: ${JSON.stringify(back)}`);
  }
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 0.6)] }], big);
  await put(layout, layout.quarter({ run: 0, index: 0 }), { run: 0, index: 0 }); // a base unit turns too
  const under = await open([{ wall: 0, modules: [m("fridge", 0.6, 1.2), m("wall_cabinet", 0.6, 1.8)] }]), turned = await put(under, under.quarter({ run: 0, index: 0 }), { run: 0, index: 0 });
  assert.ok(near(turned.spec.runs.find((run) => run.wall === 0).modules[0].at, 1.825), "the cabinet beside it makes room for its depth");
  const hob = await open([{ wall: 0, modules: [m("fridge", 0.6, 1.2), m("cooking", 0.6, 1.8), m("chimney_hood", 0.6, 1.8)] }]), stepped = await put(hob, hob.quarter({ run: 0, index: 0 }), { run: 0, index: 0 });
  const where = (kind) => stepped.spec.runs.find((run) => run.wall === 0).modules.find((x) => x.kind === kind).at;
  assert.ok(near(where("cooking"), 1.825) && near(where("chimney_hood"), 1.825), `the hob beside it steps aside, its hood with it: ${where("cooking")}, ${where("chimney_hood")}`);
  const last = { run: 0, index: 1 }, end = await open([{ wall: 0, modules: [m("drawers", 0.6, 2.4), m("fridge", 0.6, 3)] }]), next = await put(end, end.quarter(last), last);
  assert.deepEqual([next.spec.runs[next.at.run].wall, next.spec.runs[0].modules[0].at], [1, 2.35], "by the corner it turns to the next wall, the drawers stepping aside");
  const pair = await open([{ wall: 0, modules: [m("drawers", 0.6, 2.4), m("drawers", 0.6, 3)] }]), flush = await put(pair, pair.quarter(last), last);
  const nook = await open([{ wall: 0, modules: [m("drawers", 0.6, 1), m("doors", 0.6, 1.6, { depth: 0.4 })] }], { ...big, items: [{ kind: "dining", model: "nook_90", x: 2.1, y: 0.8, angle: 0, chairs: [] }] });
  const over = await put(nook, nook.quarter({ run: 0, index: 0 }), { run: 0, index: 0 }), freed = over.spec.runs[over.at.run];
  assert.deepEqual([freed.wall, Math.round(freed.origin.x * 1000), Math.round(over.spec.runs[0].modules[0].at * 1000)], [-1, 1600, 1900], "its worktop over a table: it keeps its middle, the shallow unit beside steps past the overhang");
  // A radiator put by the wall while it stood free: turned back, it stands as far off the wall as it is clear of it.
  let warm = await open([{ wall: 0, modules: [m("fridge", 0.8, 1.4, { gap: 0.1, depth: 0.6 })] }]), lone = { run: 0, index: 0 };
  for (let quarter = 0; quarter < 3; quarter++) ({ layout: warm, at: lone } = await turn(warm, lone));
  const radiator = await built({ ...structuredClone(warm.spec), room: { ...warm.spec.room, openings: [{ kind: "radiator", wall: 0, offset: 1.4, width: 0.8, height: 0.5, sill: 0.12 }] } });
  const back = await put(radiator, radiator.quarter(lone), lone);
  assert.deepEqual([radiator.errors.length, back.spec.runs[back.at.run].wall], [1, 0], "back at its wall, out of the radiator's way");
  const low = await open([{ wall: 0, modules: [m("drawers", 0.9, 0), m("drawers", 0.6, 0.9), m("drawers", 0.6, 1.5), m("drawers", 0.6, 2.1), m("fridge", 0.6, 2.7, { height: 0.75 })] }]);
  const still = await put(low, low.quarter({ run: 0, index: 3 }), { run: 0, index: 3 }), stood = still.spec.runs[still.at.run];
  assert.deepEqual([stood.wall, Math.round(stood.origin.x * 1000), still.spec.runs[0].modules.map((x) => Math.round(x.at * 1000))], [-1, 2700, [0, 900, 1500, 2700]], "its overhang over a low fridge: it turns where it stands, nothing moved");
  assert.deepEqual([flush.spec.runs[flush.at.run].wall, flush.unit.gap, flush.spec.runs[0].modules[0].at], [1, undefined, 2.4], "drawers turned there stand against it, the others where they are");
  // By an inner corner of the room the floor goes on past the end of a wall: a unit turned at that end may stand there,
  // the run behind it stepping aside as far as it can, or not at all.
  const l = await ask("/api/new", { shape: "l_shape" }), corner = { run: 0, index: 2 };
  for (const start of [0, 0.05]) {
    const inner = await built({ ...l.spec, items: [], room: { ...l.spec.room, openings: [], sizes: { width: 3.6, depth: 2.8, cut_width: 2.1, cut_depth: 1.5 } }, runs: [{ wall: 2, modules: [m("drawers", 0.9, start), m("drawers", 0.55, 0.9 + start), m("fridge", 0.6, 1.5, { depth: 0.7 })] }] });
    const past = await put(inner, inner.quarter(corner), corner);
    assert.equal(past.spec.runs[past.at.run].wall, -1, `the run from ${start}: past the end of its wall it stands free`);
  }
});

test("an island fits on open floor, not over a run, the table or through a wall; it turns round its middle", async () => {
  const table = { kind: "dining", model: "table_120", x: 1.2, y: 3.6, angle: 0, chairs: [] };
  const layout = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }, { wall: -1, origin: { x: 3.4, y: 2.6 }, angle: 180, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.6)] }], { ...big, items: [table] });
  const fits = (x, y) => layout.islandFits(1, { origin: { x, y }, angle: 180 });
  assert.deepEqual([fits(3.4, 2.6), fits(2.2, 0.6), fits(5.6, 2.6), fits(1.8, 3.8)], [true, false, false, false]);
  const { origin, angle, ok } = layout.quarter({ run: 1, index: 0 }), spec = structuredClone(layout.spec);
  Object.assign(spec.runs[1], { origin, angle });
  const a = layout.islandCentre(1), b = (await sent(spec)).islandCentre(1);
  assert.ok(ok && near(a.x, b.x) && near(a.y, b.y) && angle === 270);
  // The corner of the room stands where the shallower unit is not.
  const { spec: l } = await ask("/api/new", { shape: "l_shape" }), run = { wall: -1, origin: { x: 1.85, y: 2.6 }, angle: 270, modules: [m("drawers", 0.8, 0, { depth: 0.9 }), m("doors", 0.8, 0.8)] };
  const by = await sent({ ...l, runs: [run], items: [], room: { ...l.room, openings: [] } }), whole = by.quarter({ run: 0, index: 0 }), then = structuredClone(by.spec);
  Object.assign(then.runs[0], { origin: whole.origin, angle: whole.angle });
  const c = by.islandCentre(0), d = (await sent(then)).islandCentre(0);
  assert.ok(whole.ok && near(c.x, d.x) && near(c.y, d.y), `it moved by ${[d.x - c.x, d.y - c.y]}`);
});

// ---- Openings ---------------------------------------------------------------------------------------------

test("a door slides along its wall on the grid, lines up with a window, stays on the wall", async () => {
  const layout = await open([], { openings: [{ ...door, offset: 1.0 }, { kind: "window", wall: 0, offset: 2.5, width: 1.0, height: 1.4, sill: 0.9 }] });
  const length = layout.walls[0].length, slide = (x, fine = false) => layout.slideOpening(0, x, 0.005, fine);
  for (const [x, fine, want] of [[1.03, false, 1.05], [1.66, false, 1.7], [1.66, true, 1.66], [5, false, length - 0.8], [-1, false, 0]]) {
    assert.ok(near(slide(x, fine).at, want), `${x}: ${slide(x, fine).at}, want ${want}`);
  }
  assert.deepEqual(slide(1.03).labels.map((l) => Math.round(l.length * 1000)), [1050, Math.round((length - 1.85) * 1000)]);
  // Moved to another wall, a door goes into the free stretch that wall has, not past its end where a unit was left outside the room.
  const past = await built({ ...structuredClone(room), items: [], runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("drawers", 0.9, 0.6), m("fridge", 0.6, 4)] }], room: { ...room.room, openings: [{ ...door, wall: 1 }], sizes: { width: 2.6, depth: 2.8 } } });
  const to = past.openingSpot(past.spec.room.openings[0], [0], 0);
  assert.ok(to.offset > 1.5 - 1e-6 && to.offset + door.width < 2.6 + 1e-6, `at ${to.offset}`);
  // A new opening goes clear of what it keeps clear: a window over a run whose worktop passes under its sill, or over
  // drawers placed freely at its wall as a unit of the run may stand there, and up to a tall unit beside it; a radiator behind units set off the wall farther than it reaches, not
  // into flush ones, and out of the way through a door round the corner; a door clear of the units round the corner, of
  // a bench and of a radiator round the corner, and where its leaf has room to open, by a wall that leans over it, on
  // the fine grid when the grid has no start for that; a socket over units, which it keeps nothing clear of, beside a
  // window at its height; a window at the back of a recess that holds it, where its wall has
  // no other room; a recess round a window it holds whole, where it has no other room, and clear of one it would meet
  // behind an inside corner; the riser at the back of a recess where what stands in it would not come out onto a table,
  // and a radiator moved there (given by its place in the openings) so, where it was on another wall no matter.
  const window_ = { kind: "window", width: 1.2, height: 1.4, sill: 0.9 }, radiator = { kind: "radiator", width: 0.8, height: 0.5, sill: 0.12 };
  const rect = (width) => ({ sizes: { width, depth: 2.8 } }), cut = { shape: "chamfer", sizes: { width: 2.1, depth: 2.1, cut_width: 1.8 } };
  for (const [name, opening, runs, items, openings, shape, walls, wall, offset] of [
    ["a window over a run whose worktop passes under its sill", window_, [{ wall: 0, modules: [m("drawers", 0.6, 1.5)] }], [], [], rect(3.6), undefined, 0, 1.2],
    ["so too over drawers placed freely there, flush with the wall, their worktop over the sill (warned of)", window_,
      [{ wall: -1, free: true, origin: { x: 1.5, y: 0 }, angle: 0, modules: [m("drawers", 0.6, 0, { height: 0.92 })] }], [], [], rect(3.6), undefined, 0, 1.2],
    ["a window up to a tall unit", window_, [{ wall: 0, modules: [m("pantry", 0.65, 0)] }], [], [], rect(2), [0], 0, 0.7],
    ["a radiator behind units off the wall", radiator, [{ wall: 0, modules: [m("drawers", 0.9, 0, { gap: 0.2 }), m("drawers", 0.6, 1.4)] }], [], [], rect(2), [0], 0, 0.25],
    ["a radiator before a door round the corner", radiator, [], [], [{ ...door, wall: 1, offset: 0.05 }], rect(2), [0], 0, 0.2],
    ["an arch where nothing hangs over it, units along all the wall", { kind: "arch", width: 0.9, height: 2.1, sill: 0, rise: 0.45 }, [{ wall: 0, modules: [...[0, 1, 2, 3].map((at) => m("drawers", 1, at)), m("wall_cabinet", 1, 1.5)] }], [], [], rect(4), [0], 0, 0.3],
    ["a door beside units round the corner", door, [{ wall: 1, modules: [m("drawers", 0.6, 0)] }], [], [], rect(2), [0], 0, 0.25],
    ["a door beside a bench", door, [], [{ kind: "bench", model: "nook_150", x: 0.75, y: 0.55 }], [], rect(2.6), [0], 0, 1.65],
    ["a door beside a radiator round the corner", door, [], [], [{ ...window_, wall: 0, offset: 0.26 }, { ...radiator, wall: 1, offset: 0.2 }], rect(2.4), [0], 0, 1.46],
    ["a door past a cut corner", door, [], [], [{ ...window_, wall: 2, offset: 1.3 }], cut, [2], 2, 0.4],
    ["a wide door with 15 mm of starts to open from", { ...door, width: 1.3 }, [], [], [], { shape: "chamfer", sizes: { width: 2, depth: 2, cut_width: 1.77 } }, [2], 2, 0.98],
    ["a window where a recess that holds it is the wall's only room", window_, [], [], [{ kind: "niche", wall: 0, offset: 0.7, width: 1.4, sill: 0, height: 2.4, depth: 0.3 }], rect(2.8), [0], 0, 0.8],
    ["a recess round the window of a wall that has no other room for it", { kind: "niche", width: 1.4, sill: 0, height: 2.4, depth: 0.3 }, [], [], [{ ...window_, wall: 0, offset: 0.8 }], rect(2.8), [0], 0, 0.7],
    ["a recess clear of one behind an inside corner", { kind: "niche", width: 1.4, sill: 0, height: 2.4, depth: 0.3 }, [], [], [{ kind: "niche", wall: 2, offset: 0.8, width: 0.6, sill: 0, height: 2.4, depth: 0.3 }], { shape: "l_shape", sizes: { width: 4.2, depth: 3.4, cut_width: 1.4, cut_depth: 1.8 } }, [3], 3, 0.35],
    ["a recess touching one behind an inside corner", { kind: "niche", width: 1.4, sill: 0, height: 2.4, depth: 0.3 }, [], [], [{ kind: "niche", wall: 2, offset: 0.8, width: 0.6, sill: 0, height: 2.4, depth: 0.301 }], { shape: "l_shape", sizes: { width: 4.2, depth: 3.4, cut_width: 1.4, cut_depth: 1.7 } }, [3], 3, 0.3],
    ["the riser into a recess beside a fridge in it, not behind it where it would come out onto a table", { kind: "riser", width: 0.1 }, [{ wall: 0, modules: [m("fridge", 0.6, 1.15, { depth: 0.65 })] }], [{ kind: "dining", model: "table_120", x: 1.45, y: 0.85, angle: 0, chairs: [] }],
      [{ kind: "niche", wall: 0, offset: 0, width: 2.9, sill: 0, height: ceiling, depth: 0.3 }], rect(2.9), [0], 0, 0.5],
    ["a socket over units, beside a window at its height", { kind: "socket", width: 0.08, height: 0.08, sill: 1.06 }, [{ wall: 0, modules: [m("drawers", 0.6, 0), m("wall_cabinet", 0.6, 0)] }], [],
      [{ ...window_, wall: 0, offset: 0.7 }], rect(2), [0], 0, 0.3],
    ["a radiator moved into a recess behind the fridge that stays clear of a table, not the one it would push onto it", 1, [{ wall: 0, modules: [m("fridge", 0.6, 0.25), m("fridge", 0.6, 1.4)] }],
      [{ kind: "dining", model: "table_120", x: 0.65, y: 0.85, angle: 0, chairs: [] }], [{ kind: "niche", wall: 0, offset: 0, width: 2, sill: 0, height: 2.4, depth: 0.3 }, { ...radiator, wall: 1, offset: 0.5 }], rect(2), [0], 0, 1.1],
    ["a radiator moved from one recess to the next: behind a pantry that may come out where a column round the corner goes back in", 2,
      [{ wall: 0, modules: [m("fridge", 0.6, 0.25), m("pantry", 0.6, 1.4, { depth: 0.6 })] }, { wall: 1, modules: [m("oven_column", 0.6, 0.4, { depth: 0.6 })] }], [{ kind: "dining", model: "table_120", x: 0.65, y: 0.85, angle: 0, chairs: [] }],
      [{ kind: "niche", wall: 0, offset: 0, width: 2.4, sill: 0, height: 2.4, depth: 0.3 }, { kind: "niche", wall: 1, offset: 0, width: 2.8, sill: 0, height: 2.4, depth: 0.3 }, { ...radiator, wall: 1, offset: 0.4 }], rect(2.4), [0], 0, 1.25],
  ]) {
    const plan = await open(runs, { items, openings, ...shape }), index = typeof opening === "number" ? opening : -1, spot = plan.openingSpot(openings[index] || opening, walls, index);
    assert.deepEqual([spot.wall, Math.round(spot.offset * 1000)], [wall, Math.round(offset * 1000)], name);
    await sent({ ...plan.spec, room: { ...plan.spec.room, openings: index < 0 ? [...openings, { ...opening, ...spot }] : openings.map((o, i) => (i === index ? { ...o, ...spot } : o)) } });
  }
});

// A new socket is of use where it goes: over a worktop, clear of the sink, the hob, a tall unit and what is at its height;
// a new switch by the door on its handle side, else by the other, or as any opening. The server then says nothing of it. at
// is its start along wall, in mm. One dragged goes on the wall and at the height asked for.
test("a socket and a switch go where they are of use, or where they are put", async () => {
  const { socket_to_sink: sink, switch_to_door: gap } = catalog.kitchen.rules, kind = (id) => ({ kind: id, ...Object.fromEntries(["width", "height", "sill"].map((key) => [key, catalog.openings[id][key]])) });
  const row = [{ wall: 2, modules: [m("pantry", 0.6, 0), m("sink", 0.6, 0.6), m("drawers", 1, 1.2), m("cooking", 0.6, 2.2)] }], socket = kind("socket"), switch_ = kind("switch"), size = { sizes: { width: 3.6, depth: 2.8 } };
  const [door, other] = ["", "end"].map((hinge) => ({ kind: "door", wall: 1, offset: 1, width: 0.8, height: 2, sill: 0, hinge }));
  const arch = { kind: "arch", wall: 0, offset: 1, width: 0.9, height: 2.1, sill: 0, rise: 0.45 };
  for (const [name, plate, runs, openings, wall, least, most] of [
    ["a socket between the sink and the hob", socket, row, [], 2, 1200 + sink * 1000 - 60, 2200 - 200], // off the sink's cut-out, in its unit
    ["another beside it", socket, row, [{ ...socket, wall: 2, offset: 1.7 }], 2, 1200, 2200],
    ["over drawers placed freely at the wall", socket, [{ wall: -1, free: true, origin: { x: 2.2, y: 2.8 }, angle: 180, modules: [m("drawers", 0.8, 0)] }], [], 2, 1400, 2200 - 80],
    ["a socket with no worktop anywhere: as any opening", socket, [], [door], 0, 0, 3600],
    ["a switch by the door, its hinges at its start", switch_, row, [door], 1, 1800 + gap * 1000, 1800 + gap * 1000],
    ["its hinges at its end", switch_, row, [other], 1, 1000 - gap * 1000 - 80, 1000 - gap * 1000 - 80],
    ["an arch: by it", switch_, row, [arch], 0, 1900 + gap * 1000, 1900 + gap * 1000],
    ["an arch and a door: by the door", switch_, row, [arch, door], 1, 1800 + gap * 1000, 1800 + gap * 1000],
    ["a tall unit there: at the other side", switch_, [{ wall: 1, modules: [m("pantry", 0.6, 2)] }], [door], 1, 1000 - gap * 1000 - 80, 1000 - gap * 1000 - 80],
  ]) {
    const plan = await open(runs, { ...size, openings }), spot = plan.plateSpot(plate), at = Math.round(spot.offset * 1000);
    assert.ok(spot.wall === wall && least - 1 <= at && at <= most + 1, `${name}: ${at} on wall ${spot.wall}`);
    const { analysis } = await ask("/api/build", { ...plan.spec, room: { ...plan.spec.room, openings: [...openings, { ...plate, ...spot }] } });
    assert.deepEqual(analysis.checks.filter((c) => ["plates", "openings"].includes(c.rule) && !/behind .* when it opens/.test(c.message)).map((c) => c.message), [], name);
  }
  const plan = await open(row, { ...size, openings: [{ ...socket, wall: 0, offset: 1 }] }), put = (s, z, wall = 1, fine = false) => { const { opening: o } = plan.plateAt(plan.spec.room.openings[0], 0, plan.walls[wall], { s, z }, 0.002, fine); return [o.wall, ...[o.offset, o.sill].map((v) => Math.round(v * 1000))]; };
  assert.deepEqual([put(1.04, 0.34), put(1.04, 1.11), put(1.04), put(1.043, 0.343, 2, true), put(9, 9), put(-1, -1)],
    [[1, 1000, 300], [1, 1000, 1060], [1, 1000, 1060], [2, 1000, 300], [1, 2720, 2620], [1, 0, 0]]); // 1060: in line with the height one comes at
});

// What is in the frame of a socket changed: the frame is as long as such frames are made, its left end as seen from the
// room and its bottom where they were, or at the nearest place the wall has; one of another size keeps it while as many
// are in it. want is its kind, how far its left end is from the wall's, its bottom and its size, in mm.
test("a frame grows from its left end, and moves only as far as it has to", async () => {
  const at = (left, width, more = {}) => ({ kind: "socket", wall: 0, offset: 3.6 - left - width, width, height: 0.08, sill: 1.06, gangs: ["socket"], ...more });
  const window = (left, width) => ({ kind: "window", wall: 0, offset: 3.6 - left - width, width, sill: 0.9, height: 1.4 });
  const [one, two, both] = [["socket"], ["socket", "socket"], ["socket", "switch"]], arch = (left, width) => ({ ...window(left, width), kind: "arch", sill: 0, height: 2.65 });
  for (const [name, plate, others, gangs, upright, want] of [
    ["one more", at(1, 0.08), [], both, false, ["socket", 1000, 1060, 151, 80]],
    ["one less", at(1, 0.151, { gangs: two }), [], one, false, ["socket", 1000, 1060, 80, 80]],
    ["the socket alone made a switch", at(1, 0.08), [], ["switch"], false, ["switch", 1000, 1060, 80, 80]],
    ["one of a double of an earlier version made a switch", at(1, 0.16, { gangs: two }), [], both, false, ["socket", 1000, 1060, 160, 80]],
    ["a window 30 mm beside it", at(1, 0.08), [window(1.11, 1)], two, false, ["socket", 959, 1060, 151, 80]],
    ["the wall's end", at(3.5, 0.08), [], two, false, ["socket", 3449, 1060, 151, 80]],
    ["in a column", at(1, 0.151, { gangs: two }), [], two, true, ["socket", 1000, 1060, 80, 151]],
    ["in a column under the ceiling", at(1, 0.151, { gangs: two, sill: 2.6 }), [], two, true, ["socket", 1000, 2549, 80, 151]],
    ["at the back of a recess, at its end", at(1.9, 0.08), [{ kind: "niche", wall: 0, offset: 1.6, width: 1, height: 2.4, sill: 0, depth: 0.3 }], two, false, ["socket", 1849, 1060, 151, 80]],
    ["in a column at the back of a recess, under its top", at(1.5, 0.151, { gangs: two }), [{ kind: "niche", wall: 0, offset: 1.6, width: 1, height: 0.3, sill: 0.9, depth: 0.3 }], two, true, ["socket", 1500, 1049, 80, 151]],
    ["one less of seven of an earlier version", at(1, 0.56, { gangs: Array(7).fill("socket") }), [], Array(6).fill("socket"), false, ["socket", 1000, 1060, 435, 80]],
    ["in a column in a narrow recess, another over it: under that", at(0.904, 0.151, { gangs: two, sill: 0.96 }), [{ kind: "niche", wall: 0, offset: 2.54, width: 0.16, height: 0.3, sill: 0.9, depth: 0.1 }, at(0.94, 0.08)], two, true, ["socket", 904, 909, 80, 151]],
    ["windows all along the wall: under them", at(1, 0.08), [window(0, 1), window(1.08, 2.52)], two, false, ["socket", 1000, 820, 151, 80]],
    ["arches all along the wall", at(1, 0.08), [arch(0, 1), arch(1.08, 2.52)], two, false, null],
  ]) {
    const plan = await open([], { sizes: { width: 3.6, depth: 2.8 }, openings: [plate, ...others] }), made = plan.reframed(0, gangs, upright);
    const mm = (v) => Math.round(v * 1000);
    assert.deepEqual(made && [made.kind, mm(3.6 - made.offset - made.width), ...[made.sill, made.width, made.height].map(mm)], want, name);
    if (!made) continue;
    const { analysis } = await ask("/api/build", { ...plan.spec, room: { ...plan.spec.room, openings: [made, ...others] } });
    assert.deepEqual(analysis.checks.filter((c) => c.rule === "openings").map((c) => c.message), [], name);
  }
});

// What each opening keeps clear is the server's (plan.keepouts): a recess's mouth, and of a window, a radiator at its back
// set back as deep as it goes; of those beside it, as they are. A cabinet does not hang at its mouth, a column stands in it.
test("what openings keep clear, in a recess and beside it, as the server has it", async () => {
  const openings = [{ kind: "niche", wall: 0, offset: 1, width: 1.4, sill: 0, height: 2.4, depth: 0.35 }, { kind: "window", wall: 0, offset: 1.1, width: 1.2, sill: 0.9, height: 1.4 },
    { kind: "radiator", wall: 0, offset: 1.2, width: 0.8, sill: 0.12, height: 0.5 }, { kind: "window", wall: 2, offset: 1, width: 1.2, sill: 0.9, height: 1.4 }, { kind: "radiator", wall: 2, offset: 1.2, width: 0.8, sill: 0.12, height: 0.5 },
    { kind: "arch", wall: 1, offset: 0.5, width: 0.9, sill: 0, height: 2.1, rise: 0.45 }];
  const layout = await open([], { openings }), round = ({ zone: { Origin, Length, Depth }, from, to, clear, clearance }) => [clear, ...[Origin.x, Origin.y, Length, Depth, from, to, clearance].map((v) => Math.round(v * 1000))];
  const page = openings.flatMap((o) => layout.keepoutsOf(o).map(round)), server = layout.keepouts.map(round);
  assert.deepEqual(page, server);
  const hangs = layout.lets(layout.keepouts[0], layout.walls[0], layout.unitOn(m("wall_cabinet", 0.6, 1.2), layout.walls[0]));
  const stands = layout.lets(layout.keepouts[0], layout.walls[0], layout.unitOn(m("fridge_column", 0.6, 1.2), layout.walls[0]));
  assert.deepEqual([hangs.lets, stands.lets], [false, true]);
});

// A unit in a recess stands as deep in it as the server has it (plan.setback): a tall one or one standing free, from the
// floor, as deep as it is free before what stands at its back at its heights, or beside it within the room that keeps,
// its front no further than the wall; any other on the line. Each is moved there from along the wall. What stands before it has the room it leaves; one dragged
// in stands so there, a table before it; a hood over a cooker sunk there hangs as high as the server hangs it.
test("a unit in a recess stands as deep in it as the server has it, and leaves the room before it", async () => {
  const recess = (more) => ({ kind: "niche", wall: 0, offset: 1, width: 0.7, sill: 0, height: 2.4, depth: 0.3, ...more }), radiator = (sill, offset = 1.1) => ({ kind: "radiator", wall: 0, offset, width: 0.5, sill, height: 0.5 });
  for (const [name, module, openings] of [
    ["a built-in fridge", m("fridge_column", 0.6, 1.05), [recess()]],
    ["a free fridge", m("fridge", 0.6, 1.05), [recess()]],
    ["in one deeper than it: its front at the wall", m("fridge_column", 0.6, 1.05), [recess({ depth: 1.2 })]],
    ["before a radiator at its back", m("fridge_column", 0.6, 1.05), [recess(), radiator(0.12)]],
    ["50 mm beside a radiator at its back: before it, clear of the room it keeps", m("fridge_column", 0.6, 1), [recess({ width: 1.2 }), radiator(0.12, 1.65)]],
    ["a cooker under a radiator high at its back", m("cooker", 0.6, 1.05), [recess(), radiator(1.2)]],
    ["drawers: on the line", m("drawers", 0.6, 1.05), [recess()]],
    ["wider than its stretch", m("fridge_column", 0.6, 1.3), [recess()]],
    ["higher than it", m("fridge_column", 0.6, 1.05), [recess({ height: 2 })]],
    ["one off the floor", m("fridge_column", 0.6, 1.05), [recess({ sill: 0.1, height: 2.3 })]],
  ]) {
    const along = await open([{ wall: 0, modules: [{ ...module, at: 2.5 }] }], { openings }), from = { run: 0, index: 0 };
    const { layout } = await put(along, along.place(along.walls[0], along.moduleAt(from), module.at, from, true), from), [{ unit }] = layout.units;
    const { analysis: { placed: [server] } } = await ask("/api/build", layout.spec);
    assert.deepEqual([unit.setback || 0, unit.gap, unit.front].map((v) => Math.round(v * 1e6)), [server.setback, server.gap, server.depth].map((v) => Math.round(v * 1e6)), name);
  }
  // A table 450 mm from wall A before a free fridge 650 mm deep: in a recess 300 mm deep it has the room; on the line not.
  const fridge = (at) => [{ wall: 0, modules: [m("fridge", 0.6, at)] }], line = (await open([])).walls[0], centre = at(line, 1.35, 0.85);
  const table = { kind: "dining", model: "table_120", x: centre.x, y: centre.y, angle: Math.atan2(line.dir.y, line.dir.x) * 180 / Math.PI, chairs: [] };
  for (const [name, openings, ok] of [["in a recess", [recess()], true], ["on the line", [], false]]) {
    const layout = await open(fridge(1.05), { openings }), made = layout.newItem(table);
    assert.equal(made.ok, ok, `a table before a fridge ${name}: ${made.why}`);
    if (ok) await sent({ ...structuredClone(layout.spec), items: [table] });
  }
  // The fridge dragged into the recess, the table before it already: it stands there, sunk.
  const before = await open(fridge(2.5), { openings: [recess()], items: [table] }), from = { run: 0, index: 0 };
  const { spec } = await put(before, before.place(before.walls[0], before.moduleAt(from), 1.05, from), from);
  assert.ok(near(spec.runs[0].modules[0].at, 1.05), `at ${spec.runs[0].modules[0].at}`);
  const cooked = await open([{ wall: 0, modules: [m("cooker", 0.6, 1.05), m("chimney_hood", 0.6, 1.05, { gap: 0.25 })] }], { openings: [recess({ depth: 0.45, height: 1.4 })] });
  const { analysis: { uppers: [hood] } } = await ask("/api/build", cooked.spec);
  assert.equal(Math.round(cooked.units[1].unit.z0 * 1e6), Math.round(hood.z0 * 1e6), "the hood off the wall over a cooker sunk from under it");
});

// ---- Furniture --------------------------------------------------------------------------------------------

const furnished = (item) => open([{ wall: 0, modules: [m("drawers", 1.2, 1.2), m("doors", 1.2, 2.4)] }], { items: [{ kind: "dining", model: "table_120", x: 1.5, y: 1.9, angle: 0, ...item }] });

test("a chair: on open floor, facing the table beside it, never onto the units, another chair, or under the table's middle", async () => {
  const layout = await furnished();
  layout.seats(0).forEach((seat, c) => {
    const want = layout.pieces.find((p) => p.name === "chair" && p.chair === c).corners;
    assert.ok(layout.chairCorners(layout.frameOf(layout.spec.items[0]), seat).every((p) => want.some((q) => near(p.x, q.x) && near(p.y, q.y))), `chair ${c} read back stands where the server put it`);
  });
  const move = (x, y) => layout.chairMove(0, 0, { x, y });
  const { y } = layout.seats(0)[0], end = move(-0.6, -y);
  assert.ok(end.ok && near(end.seat.facing, 0), `to the table's end, turned to face it: ${JSON.stringify(end)}`);
  assert.deepEqual([move(0, -0.8).ok, move(0.4, 0).ok, move(-1.2, 0).ok, move(0, 0.45).ok], [false, false, false, false]);
  const spec = structuredClone(layout.spec);
  spec.items[0].chairs = layout.seats(0).map((seat, c) => (c ? seat : end.seat));
  await sent(spec);
});

test("blocked walls follow the footprint across outer and inner corners and clear on contact", async () => {
  const table = { kind: "dining", model: "table_120", x: 1, y: 1.8, angle: 0, chairs: [] };
  const sizes = { width: 4.2, depth: 3.4, cut_width: 1.4, cut_depth: 1.2 };
  for (const shape of ["rectangle", "oval"]) {
    const lay = await open([], { shape: "l_shape", sizes, items: [{ ...table, shape }] });
    for (const [x, y, walls] of [
      [0.6, 0.4, []], [0, 0, [0, 5]], [-1, 1.8, [5]],
      [2.1, 2.2, []], [2.8, 2.2, [2, 3]], [3.5, 2.2, [2]], [2.4, 2.85, [3]],
    ]) {
      const result = lay.itemMove(0, { x: x - table.x, y: y - table.y });
      assert.equal(result.ok, !walls.length);
      assert.deepEqual(result.blockers, walls.map((index) => ({ type: "wall", index })));
      assert.deepEqual(lay.blockedShapes(result.blockers).walls.map((w) => w.wall), walls);
    }
  }
});

// Each case moves a thing on the floor by hand (floorMove) towards what is in its way: a drag (magnet: metres; none,
// with Alt; aim: where the pointer is, by the grid's cell when not said) or an arrow key (step), along x and, where
// said, y (byY, aimY). A counter's top may pass over the drawers (230 to 830 mm along wall A; modules, when said), its
// legs not; runs, openings, sizes and more furniture (also), when said, are the room's own. end is where its left end
// then is and endY its back (to within off, else 10 µm), middle its middle, origin an island's; contact, that it stands up against what
// stops it: a millimetre further towards the pointer (the pointer's way, where it is there), the walls' tolerance
// aside, it would not; short, that it stopped short of the pointer (off it, not past it its way), where it would not
// stand, saying why and what stopped it (stopped, where given; nothing, where it would stand on nothing: held).
const counter = (x, y = 0.2) => ({ kind: "bar", model: "bar_160", width: 1.6, depth: 0.4, x, y, angle: 0, chairs: [] });
const table80 = (x) => ({ kind: "dining", model: "table_80", width: 0.8, depth: 0.6, x, y: 0.5, angle: 0, chairs: [] });
for (const c of [
  { name: "a counter dragged within the magnet short of a unit's side goes to its edge", item: counter(2), by: -0.34, magnet: 0.05, end: 0.83 },
  { name: "and within the magnet past it", item: counter(2), by: -0.4, magnet: 0.05, end: 0.83 },
  { name: "the magnet reckoned from the pointer, not from the grid's cell", item: counter(2), by: -0.35, aim: -0.365, magnet: 0.012, end: 0.83 },
  { name: "dragged into the unit past the magnet, its legs up against its side, not past it", item: counter(2), by: -0.8, magnet: 0.05, contact: true, short: true },
  { name: "a step stops at a unit's edge, its top over another already", modules: [m("drawers", 0.6, 0.23), m("drawers", 0.6, 2.43)], item: counter(1.66), by: -0.05, step: true, end: 0.83 },
  { name: "with Alt, where it is dragged", item: counter(2), by: -0.34, end: 0.86 },
  { name: "dragged further, its top over the unit up to its legs", item: counter(2), by: -0.5, magnet: 0.05, contact: true, short: true },
  { name: "a step that would pass the edge goes to it", item: counter(1.66), by: -0.05, step: true, end: 0.83 },
  { name: "a step from the edge goes on over the unit", item: counter(1.63), by: -0.05, step: true, end: 0.78 },
  { name: "a counter dragged into a wall off the grid goes against it", item: counter(1.83, 1.4), by: -1.05, magnet: 0.05, end: 0, contact: true, short: true },
  { name: "a table stepped towards a wall goes against it", item: { kind: "dining", model: "table_120", width: 1.2, depth: 0.8, x: 0.63, y: 1.4, angle: 0, chairs: [] }, by: -0.05, step: true, end: 0, contact: true, short: true },
  { name: "an island stepped towards a wall goes against it", island: { wall: -1, origin: { x: 0.33, y: 1.4 }, angle: 270, modules: [m("drawers", 0.6, 0)] }, by: -0.05, step: true, contact: true, short: true },
  { name: "a drag to open floor goes where it is dragged", item: counter(2, 1.4), by: -0.5, magnet: 0.05, end: 0.7 },
  { name: "a drag aslant to within the magnet of a wall goes against it the pointer's way, not the cell's",
    item: counter(2, 0.42), by: 0.5, byY: -0.2, aimY: -0.22, magnet: 0.01, end: 1.7, endY: 0, contact: true },
  ...[[1.1, 2.6, 1.8], [1.11, 2.54, 1.74], [1.1, 2.5, 1.7], [1.105, 2.505, 1.705], [1.105, 2.508, 1.708]].map(([first, second, end]) => ({
    name: `a drag into units goes back to the nearest stretch it stands clear in, however short, to its end nearest the pointer: between ${first + 0.6} and ${second}`,
    modules: [m("drawers", 0.6, first), m("drawers", 0.6, second)], item: table80(0.5), by: 2.2, magnet: 0.05, end, contact: true, short: true })),
  { name: "a drag to a gap as wide as it, the pointer in it off the grid's cell, goes into it", modules: [m("drawers", 0.6, 1.105), m("drawers", 0.6, 2.505)],
    item: table80(0.5), by: 1.6, aim: 1.605, magnet: 0.05, end: 1.705, contact: true },
  { name: "and between a wall and a unit, a hair past the pointer", modules: [m("drawers", 0.6, 0.8)], item: table80(2.003), by: -1.6, magnet: 0.05, end: 0, contact: true },
  { name: "past the grid's cell by more than the magnet, the pointer in it", modules: [m("drawers", 0.6, 0.8)], item: table80(2.023), by: -1.6, aim: -1.623, magnet: 0.01, end: 0, contact: true },
  { name: "the pointer in a gap wider than it, up against the wall it meets only past the cell", modules: [m("drawers", 0.6, 0.82)], item: table80(2.023), by: -1.6, aim: -1.623, magnet: 0.05, end: 0, contact: true },
  { name: "and slid along a wall, the pointer a little into it", modules: [m("drawers", 0.6, 0.8)], item: { ...table80(2.003), y: 0.3 }, by: -1.6, aim: -1.603, aimY: -0.01, magnet: 0.05,
    end: 0, endY: 0, contact: true, short: true },
  ...[-2.013, -2.012].map((aimY) => ({ name: `into a corner as big as it, aslant, off the cell's way, the pointer at ${aimY}`, runs: [{ wall: 0, modules: [m("drawers", 0.6, 0.8)] }, { wall: 3, modules: [m("drawers", 0.6, 1.8)] }],
    sizes: { width: 4, depth: 3 }, item: { ...table80(2.003), y: 2.313 }, by: -1.6, byY: -2, aim: -1.603, aimY, magnet: 0.05, end: 0, endY: 0, contact: true })),
  { name: "a counter by a riser goes beside its round pipe, next to the pointer", runs: [], openings: [{ kind: "riser", wall: 0, offset: 0.78, width: 0.1 }],
    item: { ...counter(2.003, 0.31), width: 0.8, legs: 2 }, by: -1.6, magnet: 0.05, end: 0.003, off: 0.001, contact: true, short: true, stopped: [{ type: "opening", index: 0 }] },
  { name: "with Alt, into a wall off the cell's way, it keeps to that way", runs: [], item: { ...table80(0.637), y: 1.4 }, by: -0.24, aim: -0.236, aimY: 0.004, end: 0, endY: 1.1 },
  { name: "dragged into a wall, the grid's cell clear of it, it says so", runs: [], item: table80(0.61), by: -0.2, aim: -0.22, magnet: 0.05, end: 0, contact: true, short: true,
    stopped: [{ type: "wall", index: 3 }] },
  { name: "and slid along a wall it stands flush with, the pointer a little into it, the grid's cell clear of it", runs: [], item: { ...table80(1), y: 0.3 }, by: 1, aimY: -0.01,
    magnet: 0.05, end: 1.6, endY: 0, contact: true, short: true, stopped: [{ type: "wall", index: 0 }] },
  { name: "a counter on no legs dragged off its wall past its brackets' reach stays within it", runs: [], sizes: { width: 5, depth: 3 }, item: { ...counter(1.5), legs: 0 },
    by: 2, byY: 0.1, aimY: 0.08, magnet: 0.05, end: 2.7, endY: 0.05, contact: true, short: true, held: true },
  { name: "and off the unit it rests on, on its edge", runs: [{ wall: -1, free: true, origin: { x: 1.5, y: 1.2 }, angle: 0, modules: [m("drawers", 0.6, 0)] }],
    item: { ...counter(1.8, 1.5), height: 0.898, legs: 0 }, by: 0, byY: 0.55, aimY: 0.53, magnet: 0.05, end: 1, endY: 1.8, contact: true, short: true, held: true },
  { name: "an L-shaped one off a unit under its first arm, as far as its middle line reaches", runs: [{ wall: -1, free: true, origin: { x: 3.1, y: 1.2 }, angle: 0, modules: [m("drawers", 0.6, 0)] }],
    sizes: { width: 5, depth: 4 }, item: { kind: "bar", model: "bar_l_160", shape: "l", width: 1.6, depth: 0.4, side: 1.2, x: 2.53, y: 2.1, angle: 0, height: 0.898, legs: 0, chairs: [] },
    by: -0.05, byY: 0.25, aim: -0.06, aimY: 0.25, magnet: 0.05, middle: [2.5, 2.35], contact: true, short: true, held: true },
  ...[
    { aim: 1.12 },
    { aim: 1.1 },
    { aim: 1.12, more: { wall: 0, modules: [m("drawers", 0.6, 1.51)] }, also: "a unit further off by the wall" },
    { aim: 1.12, more: { wall: -1, free: true, origin: { x: 3.74, y: 2.23 }, angle: 0, modules: [m("drawers", 0.6, 0)] }, also: "another unit standing free just past it, so on that one's corner, past the pointer", end: 2.1401, endY: 1.8301, short: false },
  ].map(({ aim, more, also, end = 2.0999, endY = 1.7999, short = true }) => ({
    name: `and off the corner of a unit's top, on that corner, the pointer at ${aim}${also ? `, ${also}` : ""}`,
    runs: [{ wall: -1, free: true, origin: { x: 1.5, y: 1.2 }, angle: 0, modules: [m("drawers", 0.6, 0)] }, ...(more ? [more] : [])],
    sizes: { width: 5, depth: 4 }, item: { ...counter(1.8, 1.88), height: 0.898, legs: 0 }, by: 1.1, byY: 0.15, aim, aimY: 0.14, magnet: 0.05, end, endY, off: 1e-4, contact: true, short, held: short })),
  { name: "one at a wall where units stand in its brackets' way goes aside to where one is clear", runs: [{ wall: 0, modules: [m("drawers", 0.8, 1.1), m("drawers", 0.8, 1.9)] }],
    sizes: { width: 4, depth: 3 }, item: { ...counter(1.85, 2.8), angle: 180, legs: 0 }, by: 0, byY: -2.6, aimY: -2.58, magnet: 0.05, end: 1.035, endY: 0.02, contact: true, short: true, stopped: [{ type: "module", run: 0, index: 0 }, { type: "module", run: 0, index: 1 }] },
  { name: "and so where the pointer has it just past their reach", runs: [{ wall: 0, modules: [m("drawers", 0.8, 1.1), m("drawers", 0.8, 1.9)] }],
    sizes: { width: 4, depth: 3 }, item: { ...counter(1.85, 2.8), angle: 180, legs: 0 }, by: 0, byY: -2.55, aimY: -2.53, magnet: 0.05, end: 1.035, endY: 0.05, contact: true },
  { name: "a table dragged into the last bracket of a counter on no legs goes aside to where one is clear", runs: [],
    item: { kind: "dining", model: "table_120", width: 1.5, depth: 0.8, x: 1.79, y: 2.2, angle: 0, chairs: [] }, also: [{ kind: "bar", model: "counter_160", x: 1.8, y: 0.25, angle: 0, height: 0.9, legs: 0, chairs: [] }],
    by: 0, byY: -1.8, magnet: 0.05, end: 1.035, endY: 0, contact: true, short: true, stopped: [{ type: "item", item: 1 }] },
  { name: "a rounded one at a wall by its end, as far off it as its brackets still hold it", runs: [], sizes: { width: 5, depth: 4 },
    item: { kind: "bar", model: "bar_rounded_140", shape: "rounded", width: 1.4, depth: 0.5, x: 4.3, y: 1, angle: 0, legs: 0, chairs: [] },
    by: -0.1, byY: 2, aim: -0.08, aimY: 2, magnet: 0.05, end: 3.55, off: 1e-4, endY: 2.75, contact: true, short: true, held: true },
  // Where it stands nearest the pointer, found by trying every place on a grid of 0.02 mm round it: further in and aside at
  // once there, as its two brackets spread, to within what is shown (half a millimetre).
  ...[{ at: 2.99, where: "aside to where its one bracket is clear of them, held up no nearer", end: 3.55, endY: 2.725, off: 1e-4, held: true },
    { at: 2.965, where: "further in and aside at once, where it has two and one is clear of them", end: 3.5654, endY: 2.7349, off: 5e-4, stopped: [{ type: "module", run: 0, index: 0 }] },
    { at: 2.965, where: "so too with a socket below its brackets beside them, which holds no bracket off", end: 3.5654, endY: 2.7349, off: 5e-4, stopped: [{ type: "module", run: 0, index: 0 }],
      openings: [{ kind: "socket", wall: 1, offset: 3.015, width: 0.08, height: 0.08, sill: 0.3 }] },
  ].map(({ at, where, ...row }) => ({
    name: `and where drawers stand in that bracket's way, from ${at}: ${where}`, runs: [{ wall: 1, modules: [m("drawers", 0.6, at)] }], sizes: { width: 5, depth: 4 },
    item: { kind: "bar", model: "bar_rounded_140", shape: "rounded", width: 1.4, depth: 0.5, x: 4.3, y: 1, angle: 0, legs: 0, chairs: [] },
    by: -0.1, byY: 2, aim: -0.08, aimY: 2, magnet: 0.05, contact: true, short: true, ...row })),
  // Its two brackets where the pointer has it (the grid's cell 24 mm short of it) both in the drawers' way, one in the
  // middle fits between them further out: as near the pointer as the 0.02 mm grid round it has the nearest place it stands
  // (two are about as near). With a gap as wide as a bracket, no cell of a grid round it stands, but one place is known
  // to: (4267.104, 3000), where one fits it exactly; no further than that.
  ...[{ at: [2.37, 3.03], where: "a gap one fits in, further out, with one", magnet: 0.022, near: 0.016463 },
    { at: [2.425, 3.055], where: "a gap as wide as one", magnet: 0.012, atMost: Math.hypot(4.267104 - 4.276, 0) },
  ].map(({ at, where, ...row }) => ({
    name: `and where its two brackets meet drawers either side of ${where}`, runs: [{ wall: 1, modules: at.map((x) => m("drawers", 0.6, x)) }], sizes: { width: 5, depth: 4 },
    item: { kind: "bar", model: "bar_rounded_140", shape: "rounded", width: 1.4, depth: 0.5, x: 4.3, y: 1, angle: 0, legs: 0, chairs: [] },
    by: 0, byY: 2, aim: -0.024, aimY: 2, contact: true, short: true, ...row })),
  { name: "the drawers a counter on no legs rests on dragged from under it, as far as it still rests on them", modules: [], sizes: { width: 5, depth: 3 },
    island: { wall: -1, free: true, origin: { x: 1.2, y: 1.48 }, angle: 0, modules: [m("drawers", 0.6, 0)] }, item: { ...counter(1.8, 1.3), height: 0.898, legs: 0 },
    by: 1.2, byY: 0.05, magnet: 0.05, origin: [2.4, 1.5], contact: true, short: true },
  { name: "a table over a bench's seat up against the wall", runs: [], item: { ...table80(2.003), y: 1.1 }, also: [{ kind: "bench", model: "nook_150", width: 1.17, depth: 1.4, x: 0.585, y: 1.3, angle: 180, chairs: [] }],
    by: -1.6, magnet: 0.05, end: 0, contact: true },
  { name: "a counter up against a wall and a sink's tap", modules: [m("sink", 0.6, 0.518)], item: { ...counter(2.003), shape: "straight", width: 0.8, height: 1.1, legs: 0 },
    by: -1.6, magnet: 0.05, end: 0, contact: true },
  { name: "a counter on end panels dragged past the unit they fit round goes back over it, flush with its sides", modules: [m("drawers", 0.8, 1.605)],
    item: { ...counter(0.6), shape: "straight", width: 0.88, legs: 2, leg: "panel" }, by: 1.85, magnet: 0.05, end: 1.565, contact: true, short: true },
]) {
  test(`up against what is in its way: ${c.name}`, async () => {
    const lay = await open(c.runs || [{ wall: 0, modules: c.modules || [m("drawers", 0.6, 0.23)] }, ...(c.island ? [c.island] : [])],
      { items: c.item ? [c.item, ...(c.also || [])] : [], ...(c.sizes && { sizes: c.sizes }), ...(c.openings && { openings: c.openings }) });
    const ref = c.island ? { type: "run", run: 1 } : { type: "item", item: 0 }, delta = { x: c.by, y: c.byY ?? 0 }, aim = { x: c.aim ?? c.by, y: c.aimY ?? delta.y };
    const placed = floorMove(lay, ref, delta, { aim, magnet: c.magnet, step: c.step }), spec = structuredClone(lay.spec);
    assert.ok(placed.ok, placed.why);
    const norm = Math.hypot(aim.x, aim.y), way = { x: aim.x / norm, y: aim.y / norm }, gap = Math.hypot(aim.x - placed.by.x, aim.y - placed.by.y);
    assert.deepEqual([!!placed.why, placed.blockers.length > 0], [!!c.short, !!c.short && !c.held]);
    if (c.stopped) assert.deepEqual(placed.blockers, c.stopped);
    if (c.held) assert.match(placed.why, /stand on nothing/);
    if (c.short) assert.ok(gap >= 0.0005 && placed.by.x * way.x + placed.by.y * way.y < norm + 0.0005, `moved ${placed.by.x}, ${placed.by.y}: at the pointer or past it`); // half a millimetre: what is shown
    if (c.near !== undefined) assert.ok(Math.abs(gap - c.near) < 0.0005, `${gap} from the pointer`);
    if (c.atMost !== undefined) assert.ok(gap <= c.atMost + 1e-6, `${gap} from the pointer`);
    const moved = c.island ? spec.runs[1].origin : spec.items[0];
    Object.assign(moved, { x: moved.x + placed.by.x, y: moved.y + placed.by.y });
    if (c.end !== undefined) assert.ok(Math.abs(spec.items[0].x - c.item.width / 2 - c.end) < (c.off ?? 1e-5), `its end at ${spec.items[0].x - c.item.width / 2}`);
    if (c.endY !== undefined) assert.ok(Math.abs(spec.items[0].y - c.item.depth / 2 - c.endY) < (c.off ?? 1e-5), `its back at ${spec.items[0].y - c.item.depth / 2}`);
    if (c.middle) assert.ok(Math.hypot(spec.items[0].x - c.middle[0], spec.items[0].y - c.middle[1]) < 1e-5, `its middle at ${spec.items[0].x}, ${spec.items[0].y}`);
    if (c.origin) assert.ok(Math.hypot(moved.x - c.origin[0], moved.y - c.origin[1]) < 1e-5, `it stands at ${moved.x}, ${moved.y}`);
    const to = gap > 1e-6 ? { x: (aim.x - placed.by.x) / gap, y: (aim.y - placed.by.y) / gap } : way, further = { x: placed.by.x + 0.001 * to.x, y: placed.by.y + 0.001 * to.y };
    assert.equal(lay.exactly(() => c.island ? lay.islandFits(1, { origin: { x: c.island.origin.x + further.x, y: c.island.origin.y + further.y }, angle: c.island.angle }) : lay.itemFits(0, further)), !c.contact);
    await sent(spec);
  });
}

// A chair turns to face its table where it comes beside it: dragged along wall A past a gap between drawers as wide as it
// facing the table (440 mm), it goes into the gap facing the table, though it came facing along the wall, 480 mm deep
// that way. Beside a round table it fits the gap only facing it, for a few millimetres up to where it comes out of a
// chair's depth of it and turns back: there, from the pointer past it far or near; stepped by the keys, it goes on from
// where it turns as far as it stands clear. Dragged 40 m off, it looks for a place no further than the room, in its fine
// cells: so few checks.
test("a chair dragged past a gap it fits facing its table goes into it; far off, no further than the room", async () => {
  const seat = { x: 0.5 - 2.105, y: 0.5 - 1.05, facing: 0 }; // at (500, 500) in the room, facing along x
  const lay = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.285), m("drawers", 0.6, 2.325)] }],
    { items: [{ ...table80(2.105), y: 1.05, chairs: [seat] }] }), chair = { type: "chair", item: 0, chair: 0 };
  const into = floorMove(lay, chair, { x: 2.2, y: 0 }, { magnet: 0.05 }), spec = structuredClone(lay.spec);
  assert.ok(into.ok && Math.abs(into.by.x - 1.605) < 1e-6 && Math.abs(into.by.y) < 1e-9, `moved ${into.by?.x}, ${into.by?.y}: ${into.why}`);
  assert.ok(Math.abs(into.seat.facing - 90) < 1e-6, `facing ${into.seat.facing}`);
  spec.items[0].chairs[0] = into.seat;
  await sent(spec);
  const round = await open([{ wall: 0, modules: [m("drawers", 0.6, 1.25), m("drawers", 0.6, 2.45)] }],
    { items: [{ kind: "dining", model: "round_100", width: 0.6, depth: 0.6, x: 1.983, y: 1.12, angle: 0, chairs: [{ x: 0.5 - 1.983, y: 0.35 - 1.12, facing: 45 }] }] });
  const edge = 1.983 + Math.sqrt(0.78 ** 2 - 0.77 ** 2), facing = (Math.atan2(1.12 - 0.35, 1.983 - edge) * 180) / Math.PI; // 300 + 480 mm from its middle
  // Dragged far past it, and with the pointer 12 mm past that place, the grid's cell short of it (at 2100 mm).
  const beside = floorMove(round, chair, { x: 2.2, y: 0 }, { magnet: 0.05 }), placed = structuredClone(round.spec);
  for (const there of [beside, floorMove(round, chair, { x: 1.6, y: 0 }, { aim: { x: 1.62, y: 0 }, magnet: 0.02 })]) {
    assert.ok(there.ok && Math.abs(0.5 + there.by.x - edge) < 5e-5 && Math.abs(there.seat.facing - facing) < 1e-3, `at ${0.5 + there.by.x}, facing ${there.seat.facing}: ${there.why}`);
  }
  placed.items[0].chairs[0] = beside.seat;
  await sent(placed);
  // Stepped left by the keys from 478 mm off a table's edge, facing along it: a hair on it is out of a chair's depth
  // and faces as it did, clear of the drawers up to 5 mm on, where its side (220 mm off its middle) meets their end.
  const stepped = await open([{ wall: 0, modules: [m("drawers", 0.6, 0.625)] }], { items: [{ ...table80(2.35), width: 0.844, y: 0.4, chairs: [{ x: 1.45 - 2.35, y: 0, facing: 90 }] }] });
  const left = floorMove(stepped, chair, { x: -0.05, y: 0 }, { step: true }), moved = structuredClone(stepped.spec);
  assert.ok(left.ok && Math.abs(left.by.x + (1.45 - 0.22 - 1.225)) < 1e-5 && left.seat.facing === 90, `stepped ${left.by.x}, facing ${left.seat.facing}: ${left.why}`);
  moved.items[0].chairs[0] = left.seat;
  await sent(moved);
  let checks = 0;
  const { exactly } = lay;
  lay.exactly = (f) => { checks++; return exactly.call(lay, f); };
  const far = floorMove(lay, chair, { x: 40, y: 0 }, { magnet: 0.05 });
  assert.ok(far.ok && checks < 1000, `${checks} checks, at ${far.by.x}: ${far.why}`);
});

// A unit placed freely, dragged over the floor (Layout.drag), goes as far as it stands clear, up against what is in its
// way: held at its back corner, the point is where that corner goes, to the grid. Dragged into the table (its right
// edge at 1800 mm) it stops against it, short of the pointer, saying so, and so within the magnet short of it; over
// open floor it goes where it is dragged.
test("a unit placed freely dragged over the floor goes up against what is in its way", async () => {
  const island = { wall: -1, free: true, origin: { x: 2, y: 1.4 }, angle: 0, modules: [m("drawers", 0.6, 0)] };
  const lay = await open([island], { items: [{ kind: "dining", model: "table_120", x: 1.2, y: 1.8, angle: 0, chairs: [] }] });
  const from = { type: "module", run: 0, index: 0 }, module = lay.moduleAt(from), behind = lay.placedAt(from).unit.front;
  for (const [x, end, short] of [[1.5, 1.8, true], [1.83, 1.8, false], [2.5, 2.5, false]]) {
    const placed = lay.drag({ module, from, grab: 0, behind, point: { x, y: 1.4 }, metresPerPixel: 0.005 }), { origin } = placed.line;
    assert.ok(placed.ok, placed.why);
    assert.ok(Math.abs(origin.x - end) < 1e-5 && Math.abs(origin.y - 1.4) < 1e-9, `at ${origin.x}, ${origin.y}`);
    assert.deepEqual([!!placed.why, placed.blockers || []], [short, short ? [{ type: "item", item: 0 }] : []], "stopped short, it says by what");
    const spec = structuredClone(lay.spec);
    apply(spec, placed, from);
    await sent(spec);
  }
  // Up against a wall off the grid, it slides along the wall: it goes by whole cells from where it stood.
  const width = 3.63, walled = await open([{ ...island, origin: { x: width - 0.6, y: 1.43 } }], { sizes: { ...room.room.sizes, width } });
  const slide = walled.drag({ module, from, grab: 0, behind, point: { x: width - 0.6, y: 2.03 }, metresPerPixel: 0.005 }), slid = slide.line.origin;
  assert.ok(slide.ok, slide.why);
  assert.ok(Math.abs(slid.x - (width - 0.6)) < 1e-9 && Math.abs(slid.y - 2.03) < 1e-9, `at ${slid.x}, ${slid.y}`);
  const spec = structuredClone(walled.spec);
  apply(spec, slide, from);
  await sent(spec);
});

test("a table moves and turns with its chairs; one more goes where there is room", async () => {
  const layout = await furnished();
  const with_ = (change) => { const spec = structuredClone(layout.spec); change(spec.items[0]); return sent(spec); };
  assert.ok(layout.itemFits(0, { x: 0, y: 0 }, 90), "it turns where it stands");
  await with_((table) => { table.angle = 90; });
  assert.ok(!layout.itemFits(0, { x: 0.4, y: -0.6 }), "its chairs would stand on the units");
  const spot = layout.chairSpot(0);
  assert.ok(spot && Math.abs(spot.x) > 0.6, `a fifth chair at a free end: ${JSON.stringify(spot)}`);
  const dropped = layout.chairAt({ x: 2.4, y: 1.9 });
  assert.ok(dropped.item === 0 && dropped.ok && near(dropped.seat.facing, 180), `one dropped by the table's end faces it: ${JSON.stringify(dropped.seat)}`);
  // The end of an oval one is nearest there, and far enough to its long side that one by it is beside it too.
  const oval = await open([], { sizes: { width: 5.2, depth: 4.6 }, items: [{ kind: "dining", model: "oval_140", width: 2.4, depth: 0.8, x: 2.4, y: 2, angle: 0, chairs: [] }] });
  for (const [x, y, least, most] of [[1.5, 0.25, -180, -135], [1.05, 0.7, -135, -90]]) {
    const { facing } = oval.chairAt({ x: 2.4 + x, y: 2 + y }).seat;
    assert.ok(facing > least && facing < most, `one dropped at ${[x, y]} of an oval one faces ${facing}`);
  }
  // Off the corner of one with sides it faces the corner; where a long table's end is nearer than another's middle, it
  // goes to that one. The unit kept off its wall goes to an island with no distance to it, by the edge there.
  const tables = await open([{ wall: -1, origin: { x: 2, y: 3.6 }, angle: 0, modules: [m("drawers", 0.6, 0)] }], { sizes: { width: 5.2, depth: 4.6 }, items: [{ kind: "dining", model: "table_120", width: 2.4, depth: 0.8, x: 1.9, y: 2, angle: 0, chairs: [] }, { kind: "dining", model: "table_120", width: 0.9, depth: 0.8, x: 4.25, y: 2, angle: 0, chairs: [] }] });
  const corner_ = tables.chairAt({ x: 1.9 + 1.45, y: 2.6 }), end_ = tables.chairAt({ x: 3.4, y: 2 });
  assert.ok(corner_.ok && Math.abs(corner_.seat.facing + 141.34) < 0.1, `one off the corner faces ${corner_.seat.facing}`);
  assert.ok(end_.item === 0 && end_.ok, `one by the long table's end joins it: ${JSON.stringify(end_)}`);
  await sent({ ...structuredClone(tables.spec), items: tables.spec.items.map((item, i) => ({ ...item, chairs: i ? [] : [corner_.seat, end_.seat] })) });
  const before = await open([{ wall: -1, origin: { x: 2, y: 2 }, angle: 0, modules: [m("drawers", 0.6, 0)] }], { sizes: { width: 5.2, depth: 4.6 }, items: [{ kind: "dining", model: "table_120", x: 3.25, y: 3.1, angle: 0, chairs: [] }] });
  const island = before.drag({ module: m("fridge", 0.6, 0, { gap: 0.3 }), from: null, grab: 0, point: at(before.lineOf(0), 0.64, 0.3), metresPerPixel: 0.005, line: before.lineOf(0) });
  assert.ok(island.ok && near(island.at, 0.6) && !("gap" in island.module), `on the island at ${island.at}, ${JSON.stringify(island.module)}`);
  for (const seat of [spot, dropped.seat]) await with_((table) => { table.chairs = [...layout.seats(0), seat]; });
  assert.deepEqual((await furnished({ chairs: [] })).seats(0), [], "a table set to have no chairs has none");
});

test("a table of any shape is clear by its own outline and its legs", async () => {
  const runs = [{ wall: 0, modules: [m("drawers", 0.6, 0)] }], openings = [{ kind: "radiator", wall: 0, offset: 1, width: 1.2, height: 0.5, sill: 0.12 }];
  const layout = await open(runs, { openings });
  const item = (model, x, y, more) => ({ kind: "dining", model, x, y, angle: 0, chairs: [], ...more });
  for (const [name, at, ok] of [
    ["a round one by the corner of a unit", item("round_100", 1, 1), true],
    ["a square one there", item("round_100", 1, 1, { shape: "rectangle" }), false],
    ["its top over the radiator", item("nook_90", 1.6, 0.37), true],
    ["its legs on it", item("nook_90", 1.6, 0.33), false],
    ["an oval one turned past the unit", item("oval_140", 1.2, 1, { angle: 135 }), true],
  ]) {
    assert.equal(layout.newItem(at).ok, ok, name);
    if (!ok) continue;
    await sent({ ...structuredClone(layout.spec), items: [at] });
  }
});

test("a table clicked in goes to the free place nearest the room's middle, on the grid a drag has", async () => {
  const sides = [1, 3].map((wall) => ({ wall, modules: [m("drawers", 1.4, 0, { depth: 0.63 }), m("drawers", 1.4, 1.4, { depth: 0.63 })] }));
  const [placed] = (await open(sides, { sizes: { width: 2.5, depth: 2.8 } })).itemSpot("dining", "table_120");
  assert.ok(placed.ok && placed.full && near(placed.item.x, 1.25) && near(placed.item.y, 1.4), JSON.stringify(placed.item));
});

// With its table: in the first corner whose way through an arch it leaves clear; where none does, before the arch.
test("a bench clicked in goes before an arch only where there is no other place", async () => {
  for (const [name, sizes, clear] of [["room in another corner", { width: 3.6, depth: 2.8 }, true], ["none", { width: 2, depth: 1.8 }, false]]) {
    const layout = await open([], { sizes, openings: [{ kind: "arch", wall: 0, offset: 0.5, width: 0.9, height: 2.1, sill: 0, rise: 0.45 }] });
    const all = furnish(layout, { kind: "bench", model: "nook_150", table: catalog.kitchen.bench.table });
    assert.equal(all?.length, 2, name);
    const { analysis } = await ask("/api/build", { ...layout.spec, items: all.map(({ item }) => item) });
    assert.equal(!analysis.checks.some((c) => c.rule === "ways"), clear, name);
  }
});

test("a bench clicked in goes where its seats fit, its middle off the floor in an L-shaped room", async () => {
  const { spec: l } = await ask("/api/new", { shape: "l_shape" }), run = (wall, widths) => ({ wall, modules: widths.map((w, i) => m("drawers", w, i * w, { depth: 0.8 })) });
  const layout = await sent({ ...l, runs: [run(0, [1.2, 1.2, 1.2]), run(5, [1, 1])], items: [], room: { ...l.room, openings: [], sizes: { width: 3.6, depth: 2.8, cut_width: 2.1, cut_depth: 1.5 } } });
  const [bench] = layout.itemSpot("bench", "nook_150");
  assert.ok(bench.ok && bench.item.x > 1.5 && bench.item.y > 1.3, `its middle in the cut-out: ${JSON.stringify(bench.item)}`);
  await sent({ ...structuredClone(layout.spec), items: [bench.item] });
});

test("a new table brings the chairs there is room for", async () => {
  const layout = await open([], big), count = ({ pieces }) => pieces.length - 1;
  for (const [name, [placed], chairs] of [
    ["in the open", layout.itemAt("dining", "table_120", { x: 2.6, y: 2.3 }), 4],
    ["its side against a wall", layout.itemAt("dining", "table_120", { x: 2.6, y: 0.4 }), 2],
    ["in a place of its own", layout.itemSpot("dining", "oval_140"), 4],
  ]) {
    assert.ok(placed.ok && count(placed) === chairs, `${name}: ${count(placed)} chairs`);
    await sent({ ...structuredClone(layout.spec), items: [placed.item] });
  }
  // Before a counter on no legs, held by its brackets at wall A, the two chairs at its side would stand in all of them
  // together, though each leaves one: the table brings those that leave it held, as the server finds them all at once.
  const counter = { kind: "bar", model: "counter_160", x: 2, y: 0.2, angle: 0, width: 0.6, depth: 0.4, height: 1.05, legs: 0, chairs: [] };
  const held = await open([], { items: [counter] }), [table] = held.itemAt("dining", "table_120", { x: 2, y: 0.85 });
  assert.ok(table.ok && count(table) === 3, `before a counter at the wall: ${count(table)} chairs`);
  await sent({ ...structuredClone(held.spec), items: [counter, table.item] });
});

test("a corner bench goes into a corner, its table to its seats; resized, it keeps its corner", async () => {
  const layout = await open([], big);
  const [bench] = layout.itemAt("bench", "nook_150", { x: 4.2, y: 0.9 });
  assert.ok(bench.ok && bench.item.angle === 90 && bench.item.x > 4, `in the corner by the pointer: ${JSON.stringify(bench.item)}`);
  const table = layout.atBench(bench.item, "nook_90");
  const set = await sent({ ...structuredClone(layout.spec), items: [bench.item, table.item] });
  assert.ok(set.itemFits(1, { x: -0.5, y: 0.5 }) && !set.itemFits(1, { x: 0.2, y: 0 }), "the table away from the bench, not over its seat");
  assert.ok(layout.atBench(bench.item, "table_120").pieces.length < 5, "a larger table there leaves the chairs the bench is in the way of");
  const longer = await sent({ ...structuredClone(layout.spec), items: [bench.item] });
  assert.equal(longer.resizePlacement(0, { width: 1.9 }).why, "");
  assert.ok((await sent(longer.spec)).pieces[0].corners.some((p) => near(p.x, 5.2) && near(p.y, 0)), "still in the corner");
});

test("a table turned by a corner of the room goes no farther than it has to", async () => {
  for (const [name, shape, sizes, runs, model, from, to] of [
    ["a round one by a corner cut off stays", "chamfer", { width: 4, depth: 4, cut_width: 2 }, [], "round_100", [2.6, 2.6], [2.6, 2.6]],
    ["one by a corner looking into the room: in from one of its walls", "l_shape", { width: 4.2, depth: 3.4, cut_width: 1.4, cut_depth: 1.2 }, [{ wall: 0, modules: [m("drawers", 0.6, 2.3, { depth: 1.1 })] }], "table_120", [2.65, 1.8], [2.4, 1.8]],
  ]) {
    const spec = { ...structuredClone(room), runs, items: [{ kind: "dining", model, x: from[0], y: from[1], angle: 0, chairs: [] }] };
    spec.room = { ...spec.room, shape, openings: [], sizes };
    const layout = await sent(spec), { item, ok } = layout.quarterItem(0);
    assert.ok(ok && near(item.x, to[0]) && near(item.y, to[1]) && item.angle === 90, `${name}: ${JSON.stringify([ok, item])}`);
    await sent({ ...structuredClone(layout.spec), items: [{ ...layout.spec.items[0], ...item }] });
  }
});

test("a bench dropped by a corner with a radiator in it stands where it was dropped", async () => {
  const layout = await open([], { ...big, openings: [{ kind: "radiator", wall: 0, offset: 0.1, width: 0.6, height: 0.5, sill: 0.12 }] });
  const [placed] = layout.itemAt("bench", "nook_150", { x: 1.1, y: 1.0 });
  assert.ok(placed.ok && near(placed.item.y, 1.0), JSON.stringify(placed.item));
  await sent({ ...structuredClone(layout.spec), items: [placed.item] });
});

test("a bench with a table, dropped near a corner with room for the bench alone, stands where it was dropped", async () => {
  const layout = await open([{ wall: -1, origin: { x: 0.5, y: 0.6 }, angle: 0, modules: [m("fridge", 0.3, 0, { depth: 0.3 })] }], { sizes: { width: 3.6, depth: 3.2 } });
  const what = { kind: "bench", model: "nook_150", table: "nook_90" };
  const corner = furnish(layout, what, { x: 0.75, y: 0.55 }), stopped = together(corner);
  assert.deepEqual(corner.map((p) => p.ok), [true, false]);
  assert.match(stopped.why, /Table.*fridge/);
  assert.deepEqual(stopped.blockers, [{ type: "module", run: 0, index: 0 }]);
  for (const [point, x] of [[{ x: 1.6, y: 0.55 }, 1.6], [null, null]]) {
    const all = furnish(layout, what, point);
    assert.ok(all.every((p) => p.ok) && (!x || near(all[0].item.x, x)), JSON.stringify(all.map((p) => [p.ok, p.item])));
    await sent({ ...structuredClone(layout.spec), items: all.map((p) => p.item) });
  }
});

test("a table given other sizes keeps its listed chairs at its edge", async () => {
  const layout = await furnished(), listed = structuredClone(layout.spec);
  listed.items[0].chairs = layout.seats(0);
  const from = (l, x, y) => Math.abs(y) - l.frameOf(l.spec.items[0]).half.y, out = (l) => l.seats(0).map(({ x, y }) => Math.round(from(l, x, y) * 1000));
  let wide = await sent(listed);
  const [first] = wide.spec.items[0].chairs;
  assert.equal(wide.resizePlacement(0, { width: 1.5, depth: 0.9 }).why, "");
  assert.equal(wide.spec.items[0].chairs[0], first, "each is the chair it was");
  wide = await sent(wide.spec);
  assert.deepEqual(out(wide), out(layout));
  for (const width of [1.2, 1.6]) {
    const oval = await sent({ ...structuredClone(listed), items: [{ ...structuredClone(listed.items[0]), width }] });
    assert.equal(oval.resizePlacement(0, oval.reshaped(0, "oval")).why, "", `${width} m wide as an oval one`);
    assert.equal((await sent(oval.spec)).seats(0).length, 4, "with all its chairs, those with no room side by side in other places");
  }
  wide.spec.items[0].chairs[0].y = -0.1;
  assert.equal(wide.resizePlacement(0, { depth: 0.8 }).why, "");
  await sent(wide.spec); // one under the top goes to a place at it
});

// Made larger between two things, an item takes all the room there is between them, whichever side of it that is on: two
// tables 900 mm apart, or a table and a wall, it 50 mm from the one.
test("an item made larger grows to the side with room for it", async () => {
  const table = (x, y, more) => ({ kind: "dining", model: "table_120", width: 1, depth: 1, x, y, angle: 0, chairs: [], ...more }), sizes = { width: 4, depth: 4 };
  const pair = [table(0.7, 2), table(2.6, 2)], bar = { kind: "bar", model: "bar_160", width: 0.6, depth: 0.4, height: 0.75, y: 2, angle: 0, chairs: [] }; // its top at the tables'
  const small = table(0, 2, { width: 0.6, depth: 0.6 }), chairs = [{ x: 0.372, y: 0, facing: 180 }]; // at its right end
  for (const [name, items, own, change, ends, , within = 1e-4] of [
    ["a table nearer the left one", pair, { ...small, x: 1.55 }, { width: 0.9 }, [1.2, 2.1]],
    ["a table nearer the right one", pair, { ...small, x: 1.75 }, { width: 0.9 }, [1.2, 2.1]],
    ["a counter nearer the left one", pair, { ...bar, x: 1.55 }, { width: 0.9 }, [1.2, 2.1]],
    ["one with room to spare: no further over than it has to", pair, { ...small, x: 1.55 }, { width: 0.7 }, [1.2, 1.9]],
    ["one with a chair at its end, which goes with it", [table(0.7, 2), table(3.3, 2)], { ...small, x: 1.55, chairs }, { width: 1.2 }, [1.2, 2.4]],
    ["one between a round table and a square one: its corner at the round edge", [table(1, 1.48, { shape: "round" }), table(2.75, 2, { width: 0.8, depth: 0.8 })], { ...small, x: 1.75 }, { width: 0.9 }, [1.449, 2.349], "x", 2e-3],
    ["one turned a quarter, by a wall", [], { ...small, x: 1, y: 0.35, angle: 90 }, { width: 1 }, [0, 1], "y"],
    ["a counter deeper, its front at a table: back from it", [table(1.7, 2.8)], { ...bar, x: 1.7, y: 2.05 }, { depth: 0.6 }, [1.7, 2.3], "y"],
  ]) {
    const layout = await open([], { sizes, items: [...items, own] }), index = items.length;
    assert.equal(layout.resizePlacement(index, change).why, "", name);
    const after = await sent(layout.spec), at = after.pieces.filter((p) => p.item === index && p.name !== "chair").flatMap((p) => p.corners.map((c) => c[own.angle || change.depth ? "y" : "x"]));
    for (const [is, want] of [[Math.min(...at), ends[0]], [Math.max(...at), ends[1]]]) assert.ok(Math.abs(is - want) < within, `${name}: from ${Math.min(...at)} to ${Math.max(...at)}, want ${ends}`);
  }
  // Another model, deeper, before another counter: back from that one.
  const counters = await open([], { sizes, items: [2.55, 2.05].map((y, i) => ({ kind: "bar", model: i ? "bar_160" : "counter_160", height: 0.9, x: 1.7, y, angle: 0, chairs: [] })) });
  assert.equal(counters.remodel(1, "counter_160").why, "");
  assert.ok(Math.abs((await sent(counters.spec)).spec.items[1].y - 2.05) < 1e-4, JSON.stringify(counters.spec.items[1]));
  // With more than there is it is refused, and left as it was about its middle.
  const full = await open([], { sizes, items: [...pair, { ...small, x: 1.55 }] });
  assert.match(full.resizePlacement(2, { width: 0.95 }).why, /table/);
});

test("a table's chairs stay where they are when it stays as it is, and where they have no other place", async () => {
  const sit = (x, y, facing) => ({ x, y, facing }), round = { kind: "dining", model: "round_100", x: 2.6, y: 2.3, angle: 0, chairs: [sit(0.75, 0, 90)] };
  const turned = await open([], { ...big, items: [round] });
  assert.equal(turned.resizePlacement(0, turned.reshaped(0, "round")).why, "");
  assert.deepEqual(turned.spec.items[0].chairs, round.chairs, "the one turned away from the table still is");
  // As deep as it is wide, it is an oval one still, and as a round one takes the same floor.
  const even = await open([], { ...big, items: [{ kind: "dining", model: "oval_140", depth: 1.4, x: 2.6, y: 2.3, angle: 0 }] }), seats = even.seats(0);
  assert.deepEqual([even.resizePlacement(0, even.reshaped(0, "oval")).why, even.spec.items[0].depth, even.resizePlacement(0, even.reshaped(0, "round")).why, even.spec.items[0].chairs], ["", 1.4, "", seats]);
  // The size a round one is shown with, given to it, leaves it the sides it had.
  const sides = await open([], { ...big, items: [{ kind: "dining", model: "table_120", width: 1.2, depth: 0.8, x: 2.6, y: 2.3, angle: 0 }] });
  sides.resizePlacement(0, sides.reshaped(0, "round"));
  sides.resizePlacement(0, { width: 0.8, depth: 0.8 });
  assert.deepEqual([sides.spec.items[0].width, sides.spec.items[0].depth], [1.2, 0.8]);
  // Between two rows of units there is a metre: no chair finds a place at the sides.
  const row = (wall) => ({ wall, modules: [m("drawers", 0.9, 0.3), m("drawers", 0.9, 1.2)] });
  const chairs = [[-1, -1], [1, -1], [-1, 1], [1, 1]].map(([x, y]) => sit(0.22 * x, 0.472 * y, -90 * y));
  const tight = await open([row(1), row(3)], { sizes: { width: 2.2, depth: 2.4 }, items: [{ kind: "dining", model: "table_120", width: 1, depth: 0.8, x: 1.1, y: 1.2, angle: 0, chairs }] });
  assert.equal(tight.resizePlacement(0, { width: 0.82 }).why, "");
  await sent(tight.spec);
});

// ---- Plans with things in each other ------------------------------------------------------------------------

test("what a thing stands in already does not hold it; anything more does", async () => {
  // A wall full but for 50 mm before the last unit: the fridge with a wall cabinet in its top, the last unit and the
  // shelf over it past the wall's end.
  // Drawers stand free across it, the table's end over them and its side out of the room.
  const width = 3.2, spec = structuredClone(room);
  spec.room = { ...spec.room, openings: [], sizes: { ...spec.room.sizes, width } };
  spec.runs = [
    { wall: 0, modules: [m("fridge", 0.6, 0), m("doors", 1.45, 0.6), m("drawers", width - 2.05, 2.1), m("wall_cabinet", 0.9, 0), m("wall_cabinet", 1.5, 0.9), m("wall_shelf", width - 2.35, 2.4)] },
    { wall: -1, origin: { x: 1.0, y: 1.9 }, angle: 90, modules: [m("drawers", 0.6, 0)] },
  ];
  spec.items = [{ kind: "dining", model: "table_120", x: 0.35, y: 2.2, angle: 90, chairs: [] }];
  // Turned in place it is less out of the room, and off the drawers it would be pushed onto.
  const tight = structuredClone(room);
  Object.assign(tight, { runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.95, { depth: 0.3 })] }], items: [{ kind: "dining", model: "table_120", x: 3, y: 0.85, angle: 0, chairs: [] }] });
  tight.room = { ...tight.room, openings: [], sizes: { ...tight.room.sizes, width: 3.3 } };
  const turned = (await built(tight)).quarterItem(0);
  assert.deepEqual([turned.ok, turned.item.x, turned.item.y, turned.item.angle], [true, 3, 0.85, 90]);
  // A unit in a door's way turned goes where it is clear of it, rather than into its way again.
  const inDoor = await built({ ...structuredClone(room), items: [], runs: [{ wall: 0, modules: [m("fridge", 0.6, 1.5, { model: "free_60" })] }], room: { ...room.room, openings: [{ ...door, offset: 2.05 }] } });
  assert.equal(inDoor.errors.length, 1);
  await put(inDoor, inDoor.quarter({ run: 0, index: 0 }), { run: 0, index: 0 });
  const layout = await built(spec);
  assert.deepEqual([layout.errors.length, layout.had("table:0").into], [4, new Set(["module:1:0"])], layout.errors.join("; "));
  // Each change is made to the plan (to) where the page lets it be: a unit given other sizes stays where it is.
  const unit = (index, change) => (to) => {
    const from = { run: 0, index }, own = layout.moduleAt(from), placed = layout.change(from, { ...own, ...change });
    assert.ok(!placed.ok || near(placed.at, own.at) && !placed.moves.length, `${JSON.stringify(change)} moves it to ${placed.at}, others ${placed.moves.length}`);
    if (placed.ok) apply(to, placed, from);
    return placed.ok;
  };
  const island = (x, y) => (to) => { const there = { origin: { x, y }, angle: 90 }; Object.assign(to.runs[1], there); return layout.islandFits(1, there); };
  const table = (x, y) => (to) => { to.items[0].x += x; to.items[0].y += y; return layout.itemFits(0, { x, y }); };
  // A unit's start typed: the inspector's range (startLimits) takes it as far past the wall's end as the layout lets
  // it go, and no farther.
  const typed = (index, at) => (to) => {
    const from = { run: 0, index }, own = layout.moduleAt(from), placed = layout.place(layout.walls[0], own, at, from, true), there = placed.ok && near(placed.at, at);
    const [least, most] = layout.startLimits(layout.walls[0], own.width, from);
    assert.equal(at >= least && at <= most, there, `${at} in [${least}, ${most}], placed at ${placed.at}`);
    if (there) apply(to, placed, from);
    return there;
  };
  for (const [name, change, want] of [
    ["the fridge deeper, under the same cabinet", unit(0, { depth: 0.75 }), true],
    ["wider, onto the unit beside it", unit(0, { width: 0.7 }), false],
    ["the cabinet over it lower", unit(3, { height: 0.6 }), true],
    ["the last unit less deep, as far past the end", unit(2, { depth: 0.5 }), true],
    ["wider than the gap before it, farther past it", unit(2, { width: width - 1.9 }), false],
    ["typed nearer the end", typed(2, 2.08), true],
    ["typed farther past it", typed(2, 2.12), false],
    ["the drawers standing free, out from under the table", island(1.1, 1.9), true],
    ["onto the units at the wall", island(1.1, 0.4), false],
    ["the table into the room", table(0.1, 0), true],
    ["farther out of it", table(-0.1, 0), false],
    ["onto the units at the wall", table(0.1, -1.2), false],
    ["a new unit into the fridge", () => layout.place(layout.walls[0], m("wall_cabinet", 0.6), 0).ok, false],
  ]) {
    const to = structuredClone(layout.spec);
    assert.equal(change(to), want, name);
    if (want) assert.ok((await built(to)).errors.length <= layout.errors.length, name);
  }
  // Dragged into what is in its way, it goes to the nearest place it may stand: as far into what it stands in already
  // (a corner bench's first seat), as far out of the room as a chair of it is (wholly past wall C).
  const table80 = (x, y, chairs = []) => ({ kind: "dining", model: "table_80", width: 0.8, depth: 0.6, x, y, angle: 0, chairs });
  const nook = { kind: "bench", model: "nook_150", x: 0.75, y: 0.55, angle: 0, chairs: [] };
  for (const [name, items, sizes, by, aim, want] of [
    ["the table over a bench's first seat", [table80(0.8, 0.66), nook], spec.room.sizes, { x: -0.05, y: -0.35 }, { x: -0.06, y: -0.36 }, [0.77, 0.3]],
    ["a chair of it past a wall", [table80(0.73, 2.6, [{ x: -0.5, y: 1, facing: 0 }])], { width: 4, depth: 3 }, { x: -0.35, y: -1.6 }, { x: -0.35, y: -1.6 }, [0.4, 1]],
  ]) {
    const old = await built({ ...structuredClone(room), runs: [], items, room: { ...room.room, openings: [], sizes } }), placed = floorMove(old, { type: "item", item: 0 }, by, { aim, magnet: 0.05 });
    assert.ok(old.errors.length && placed.ok && Math.hypot(items[0].x + placed.by.x - want[0], items[0].y + placed.by.y - want[1]) < 1e-5, `${name}: ${placed.by.x}, ${placed.by.y} ${placed.why}`);
  }
});

test("a unit in a radiator's way is moved along it as asked, not past it", async () => {
  const spec = { ...structuredClone(room), runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }], items: [] };
  spec.room.openings = [{ kind: "radiator", wall: 0, offset: 1, width: 0.8, height: 0.5, sill: 0.12 }];
  const layout = await built(spec), from = { run: 0, index: 0 }, placed = layout.place(layout.walls[0], layout.moduleAt(from), 1.05, from);
  assert.ok(layout.errors.length === 1 && placed.ok && near(placed.at, 1.05), `at ${placed.at}`);
  apply(spec, placed, from);
  assert.equal((await built(spec)).errors.length, 1);
});

test("a unit that stands in another is not moved out of it by the size and the place it has", async () => {
  const spec = { ...structuredClone(room), runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.5)] }], items: [] };
  spec.room.openings = [];
  const layout = await built(spec), from = { run: 0, index: 0 }, own = layout.moduleAt(from);
  for (const [placed, moves] of [[layout.change(from, { ...own, width: 0.6, depth: 0.6 }), 0], [layout.place(layout.walls[0], own, 0, from, true), 0], [layout.change(from, { ...own, width: 0.8 }), 1]]) {
    assert.deepEqual([placed.ok, placed.at, placed.moves.length], [true, 0, moves]);
  }
});

test("in a room whose walls cross, a table moves towards its floor and not away from it", async () => {
  const spec = { ...structuredClone(room), runs: [], items: [{ kind: "dining", model: "table_80", x: 0.2, y: 2.9, angle: 0, chairs: [] }] };
  spec.room = { ...spec.room, shape: "l_shape", openings: [], sizes: { width: 4.2, depth: 3.4, cut_width: 5, cut_depth: 1 } };
  const layout = await built(spec), fits = (x) => layout.itemFits(0, { x, y: 0 });
  assert.deepEqual([fits(-0.05), fits(0.05)], [true, false]);
  spec.items[0].x -= 0.05;
  assert.equal((await built(spec)).errors.length, layout.errors.length);
});

// ---- Bar counters -----------------------------------------------------------------------------------------------

// A counter of each shape, turned, on each kind of leg: its top, its legs and its stools as the page has them (piecesOf,
// what a drag shows and checks) are the server's, to a millionth of a millimetre; so are the stools a new one comes
// with from the tray (newItem, from the catalog the server serves, all but those that would stand in its legs: drop),
// which the server takes. One sized otherwise (null) comes so only through a resize.
test("a bar counter's top, legs and stools are the server's, of every shape and kind of leg", async () => {
  const far = (a, b) => (a.length === b.length ? Math.max(0, ...a.map((p, i) => Math.hypot(p.x - b[i].x, p.y - b[i].y))) : Infinity);
  for (const [more, drop = []] of [[{ model: "bar_160", leg: "panel", legs: 2 }], [{ model: "bar_rounded_140", leg: "ceiling_pipe", legs: 1, height: 1.1 }], [{ model: "bar_l_160" }],
    [{ model: "bar_arc_160", leg: "post", legs: 4 }], [{ model: "bar_arc_160", leg: "panel", legs: 3 }, [1]], [{ model: "bar_arc_160", width: 0.6, depth: 0.3, leg: "panel", legs: 2 }, null],
    [{ model: "counter_160", legs: 0 }]]) {
    const spec = { ...structuredClone(room), runs: [], items: [{ kind: "bar", x: 1.8, y: 1.4, angle: 30, ...more }] };
    spec.room = { ...spec.room, openings: [] };
    const { spec: as, analysis: { bars: [bar] } } = await ask("/api/build", spec), layout = await built(spec);
    const [own, ...stools] = layout.piecesOf(as.items[0], layout.seats(0), 0), theirs = layout.pieces.filter((p) => p.item === 0 && p.name === "chair");
    const gaps = [far(own.parts.flat(), bar.parts.flat()), far(own.outline, bar.outline), far(own.legs.flatMap((l) => l.outline), bar.legs.flatMap((l) => l.outline)),
      ...own.legs.map((l, i) => Math.abs(l.z1 - bar.legs[i].z1)), far(stools.flatMap((s) => s.corners), theirs.flatMap((s) => s.corners)), Math.abs(own.under - bar.under)];
    if (drop) {
      const made = layout.newItem({ kind: "bar", x: 1.8, y: 1.4, angle: 30, ...more }, [], 0), sentNew = await built({ ...spec, items: [made.item] });
      const fresh = made.pieces.filter((p) => p.name === "chair").flatMap((s) => s.corners);
      gaps.push(far(fresh, sentNew.pieces.filter((p) => p.item === 0 && p.name === "chair").flatMap((s) => s.corners)), far(fresh, theirs.filter((_, i) => !drop.includes(i)).flatMap((s) => s.corners)));
      assert.deepEqual(sentNew.errors.filter((e) => e.startsWith("A stool")), [], JSON.stringify(more));
    }
    assert.ok(gaps.every((gap) => gap < 1e-9) && own.legs.length === bar.legs.length && stools.length === bar.chairs.length, `${JSON.stringify(more)}: ${gaps}`);
  }
  // A small half-moon one has room for so many posts under it, as the server says.
  const small = await built({ ...structuredClone(room), runs: [], items: [{ kind: "bar", model: "bar_arc_160", width: 0.6, depth: 0.3, x: 1.8, y: 1.4, angle: 0, chairs: [] }] });
  for (const [legs, apart] of [[3, true], [6, false]]) {
    const meet = (await built({ ...structuredClone(small.spec), items: [{ ...small.spec.items[0], legs, leg: "post" }] })).errors.some((e) => e.includes("legs stand in one another"));
    assert.deepEqual([small.legsApart(small.spec.items[0], legs, "post"), !meet], [apart, apart], `${legs} posts`);
  }
});

// What a piece of furniture shows to finish (plan.Shows): a table its top, a bar counter its top and its end panels where it
// stands on them. A table is so in a catalog without bar counters too, which has no kinds of leg. A unit shows its kind's
// (plan.UnitShows), a microwave cabinet its doors only where it is high enough for one over the microwave.
test("the surfaces a piece of furniture or a unit shows to finish, in a catalog without bar counters too", async () => {
  const counter = { kind: "bar", model: "bar_160", x: 2.5, angle: 0, legs: 2, chairs: [] };
  const spec = { ...structuredClone(room), runs: [{ wall: 0, modules: [m("microwave_cabinet", 0.6, 0.6), m("microwave_cabinet", 0.6, 1.2, { height: 0.45 })] }],
    items: [{ kind: "dining", model: "table_120", x: 1, y: 1, angle: 0, chairs: [] }, { ...counter, y: 1.2, leg: "panel" }, { ...counter, y: 2.2, leg: "post" }] };
  spec.room = { ...spec.room, openings: [] };
  const { spec: as, analysis } = await ask("/api/build", spec), layout = new Layout(as, analysis, served);
  const legacy = new Layout(as, analysis, { ...served, catalog: { ...catalog, kitchen: { ...catalog.kitchen, bar: { ...catalog.kitchen.bar, legs: null } } } });
  assert.deepEqual([...as.items.map((item) => layout.shows(item)), legacy.shows(as.items[0])], [["table"], ["worktop", "panels"], ["worktop"], ["table"]]);
  assert.deepEqual([0, 1].map((index) => layout.surfacesOf({ type: "module", run: 0, index })), [["wall_fronts"], []]);
});

test("a bar counter dropped by a wall stands with its back to it, off a riser; its stools keep off its legs", async () => {
  const layout = await open([]), [placed] = layout.itemAt("bar", "bar_160", { x: 1.73, y: 2.5 }, false);
  assert.ok(placed.ok && placed.item.angle === 180 && near(placed.item.y, 2.6) && near(placed.item.x, 1.75), JSON.stringify(placed.item));
  await sent({ ...structuredClone(layout.spec), items: [placed.item] });
  // A riser in wall D at y 1.75 (the server's fixtures): its top would run through it there, not beside it.
  const risen = await open([], { openings: [{ kind: "riser", wall: 3, offset: 1.0, width: 0.1, height: 0, sill: 0 }] });
  const [through] = risen.itemAt("bar", "bar_160", { x: 0.3, y: 1.5 }, false);
  assert.ok(!through.ok && /water riser/.test(through.why), "through the riser");
  assert.deepEqual(through.blockers, [{ type: "opening", index: 0 }]);
  const sink = await open([{ wall: 0, modules: [m("sink", 0.6, 1.5)] }]);
  const tap = sink.newItem({ kind: "bar", model: "bar_160", x: 1.8, y: 0.2, angle: 0, legs: 0, chairs: [] });
  assert.match(tap.why, /tap of the sink/);
  assert.deepEqual(tap.blockers, [{ type: "module", run: 0, index: 0 }]);
  const [beside] = risen.itemAt("bar", "bar_160", { x: 0.3, y: 0.9 }, false);
  await sent({ ...structuredClone(risen.spec), items: [beside.item] });
  const bar = await open([], { items: [{ kind: "bar", model: "bar_160", x: 1.8, y: 1.4, angle: 0, chairs: [] }] }), seat = (x) => ({ x, y: 0.21, facing: -90 });
  assert.deepEqual([bar.chairFits(0, -1, seat(-0.7)), bar.chairFits(0, -1, seat(0))], [false, true], "in a leg, its middle off the top; clear of it");
  const stopped = bar.chairPlacement(0, -1, seat(-0.7));
  assert.match(stopped.why, /stool.*bar counter/);
  assert.deepEqual(stopped.blockers, [{ type: "item", item: 0 }]);
  assert.equal(bar.chairAt({ x: 1.8, y: 2.2 }, "bar").item, 0);
  assert.equal(bar.chairAt({ x: 1.8, y: 2.2 }), null, "no table for a chair");
  // Where two parts of a half-moon's top meet is under it too.
  const moon = await open([], { items: [{ kind: "bar", model: "bar_arc_160", x: 1.8, y: 1.4, angle: 0, legs: 2, chairs: [] }] });
  assert.deepEqual([moon.chairFits(0, -1, { x: 0, y: 0.3, facing: -90 }), moon.chairFits(0, -1, { x: 0, y: 0.6, facing: -90 })], [false, true], "on the seam; before the top");
  // A few thousandths of a millimetre off a smaller one's edge is off it, as the server has it.
  const small = await open([], { items: [{ kind: "bar", model: "bar_arc_160", width: 1.12, x: 1.8, y: 1.4, angle: 0, legs: 2, chairs: [] }] }), edge = { x: 0.41, y: 0.1, facing: -137 };
  assert.ok(small.chairFits(0, -1, edge), "just off the edge");
  await sent({ ...structuredClone(small.spec), items: [{ ...small.spec.items[0], chairs: [edge] }] });
});

test("a bar counter given another height or more legs is checked as it is then", async () => {
  const drawers = [{ wall: 1, modules: [m("drawers", 0.8, 0.6), m("drawers", 0.8, 1.4)] }];
  const resting = await open(drawers, { items: [{ kind: "bar", model: "counter_160", x: 3.35, y: 1.4, angle: 90, height: 0.898, legs: 0, chairs: [] }] });
  const lowered = resting.resizePlacement(0, { height: 0.85 }); // its top into the worktop, and why
  assert.deepEqual([lowered.why, lowered.blockers], ["Bar counter would overlap the drawers on wall B", [{ type: "module", run: 0, index: 0 }, { type: "module", run: 0, index: 1 }]]);
  const bar = await open([], { items: [{ kind: "bar", model: "bar_160", x: 1.8, y: 1.4, angle: 0, chairs: [{ x: 0, y: 0.21, facing: -90 }] }] });
  assert.deepEqual([bar.resizePlacement(0, { height: 1.1 }).why, bar.spec.items[0].height], ["", 1.1]);
  assert.equal(bar.resizePlacement(0, { legs: 3 }).why, "");
  const [moved] = bar.spec.items[0].chairs; // where the third leg goes, under its middle
  assert.ok(moved.y > 0.21 + 1e-9 && bar.chairFits(0, 0, moved), `the stool there moves off it: ${JSON.stringify(moved)}`);
  await sent(bar.spec);
  // Made deeper at wall C, its back stays there: it comes forward.
  const walled = await open([], { items: [{ kind: "bar", model: "bar_160", x: 1.75, y: 2.6, angle: 180, chairs: [] }] });
  assert.equal(walled.resizePlacement(0, { depth: 0.5 }).why, "");
  assert.ok(near(walled.spec.items[0].y, 2.55), JSON.stringify(walled.spec.items[0]));
  await sent(walled.spec);
  // So it does given a deeper model.
  const remodelled = await open([], { items: [{ kind: "bar", model: "bar_160", x: 1.75, y: 2.6, angle: 180, chairs: [] }] });
  assert.equal(remodelled.remodel(0, "counter_160").why, "");
  assert.ok(near(remodelled.spec.items[0].y, 2.55), JSON.stringify(remodelled.spec.items[0]));
  await sent(remodelled.spec);
  // An L-shaped one's other arm made longer: its first arm and the stools at it stay where they were.
  const ell = await open([], { sizes: { width: 5, depth: 5 }, items: [{ kind: "bar", model: "bar_l_160", x: 2.5, y: 2, angle: 0 }] });
  const centres = (pieces) => pieces.filter((p) => p.name === "chair").map(({ corners }) => ({ x: corners.reduce((s, c) => s + c.x, 0) / 4, y: corners.reduce((s, c) => s + c.y, 0) / 4 }));
  const before = centres(ell.pieces.filter((p) => p.item === 0));
  assert.equal(ell.resizePlacement(0, { side: 2.4 }).why, "");
  const after = centres(ell.piecesOf(ell.spec.items[0], ell.spec.items[0].chairs, 0));
  assert.ok(before.length === 2 && after.every((c, i) => near(c.x, before[i].x) && near(c.y, before[i].y)), JSON.stringify({ before, after }));
  await sent(ell.spec);
  // A half-moon made so small that its six posts would stand in one another is refused, as the server would.
  const moon = await open([], { items: [{ kind: "bar", model: "bar_arc_160", x: 1.8, y: 1.4, angle: 0, legs: 6, leg: "post", chairs: [] }] });
  assert.equal(moon.resizePlacement(0, { width: 0.6 }).why, "The legs of the bar counter would overlap");
});

// What holds a bar counter up, as the page has it while it is dragged, dropped or changed (Layout.held), is the server's:
// its legs, brackets where its top runs along a wall within reach of it and there is wall to fix them to, a unit its
// top rests on. One on nothing is refused there, and why; one that stood on nothing already may still move.
test("what holds a bar counter up is the server's: legs, brackets at a wall, a unit under it", async () => {
  const bar = (more) => ({ kind: "bar", model: "bar_160", x: 1.8, y: 1.4, angle: 0, chairs: [], ...more }), atC = (y) => bar({ legs: 0, x: 1.75, y, angle: 180 });
  const drawers = [{ wall: 1, modules: [m("drawers", 0.8, 0.6), m("drawers", 0.8, 1.4)] }], onDrawers = (height) => ({ kind: "bar", model: "counter_160", x: 3.35, y: 1.4, angle: 90, height, legs: 0, chairs: [] });
  const recess = (height, sill = 0) => ({ kind: "niche", wall: 2, offset: 0.7, width: 2.2, height, sill, depth: 0.3 });
  // An L-shaped one (its first arm from x 0.8 to 2.4, its middle line to x 2.2 and up its other arm, from y 1.0) on a
  // unit placed freely at x: one under the end of that arm past its middle line holds none of it there.
  const ell = { kind: "bar", model: "bar_l_160", x: 1.6, y: 1.2, angle: 0, height: 0.898, legs: 0, chairs: [] }, under = (x) => [{ wall: -1, free: true, origin: { x, y: 0.35 }, angle: 0, modules: [m("drawers", 0.6, 0)] }];
  // Brackets: how many hold it, 45 cm apart at most and 5 cm in from the ends of its 160 cm along the wall (kitchen.yaml).
  const opening = (index) => ({ type: "opening", index }), drawer = (index) => ({ type: "module", run: 0, index });
  for (const [name, item, held, many, runs = [], openings = [], blocked = []] of [
    ["on its legs", bar(), true, 0],
    ["on no legs in the middle of the room", bar({ legs: 0 }), false, 0],
    ["its back to wall C", atC(2.6), true, 5],
    ["3 cm off it", atC(2.57), true, 5],
    ["8 cm off it, past the brackets' reach", atC(2.52), false, 0],
    ["before a recess as high as its brackets", atC(2.6), false, 0, [], [recess(2.4)], [opening(0)]],
    ["before a recess under them", atC(2.6), true, 5, [], [recess(0.8)]],
    ["before two, one over the other, that take all their heights between them", atC(2.6), false, 0, [], [recess(0.9), recess(0.6, 0.9)], [opening(0), opening(1)]],
    ["the last bracket spans two recesses", atC(2.6), false, 0, [], [{ ...recess(2.4), width: 1.9 }, { ...recess(2.4), offset: 2.6, width: 0.3 }], [opening(0), opening(1)]],
    ["its top on the drawers' worktop", onDrawers(0.898), true, 0, drawers],
    ["2 cm over it, its brackets in the drawers", onDrawers(0.918), false, 0, drawers, [], [drawer(0), drawer(1)]],
    ["an L-shaped one on a unit under its first arm", ell, true, 0, under(1.5)],
    ["on one under that arm's end past its middle line", ell, false, 0, under(2.25)],
  ]) {
    const empty = await open(runs, { openings }), made = empty.newItem(item), [piece] = empty.piecesOf(item);
    const { analysis: { checks, bars: [{ brackets }] } } = await ask("/api/build", { ...structuredClone(empty.spec), items: [item] });
    const server = checks.filter((c) => c.severity === "error").map((c) => c.message), corners = ({ Origin: o, Dir: d, Length: l, Depth: w }) => [[0, 0], [l, 0], [l, w], [0, w]].map(([u, v]) => [o.x + d.x * u - d.y * v, o.y + d.y * u + d.x * v]);
    const apart = (ours, theirs) => ours.length === theirs.length && ours.every((p, i) => Math.hypot(p.x - theirs[i][0], p.y - theirs[i][1]) < 1e-9);
    assert.deepEqual([made.ok, server], held ? [true, []] : [false, [server.find((e) => e.startsWith("The bar counter stands on nothing"))]], `${name}: ${made.why} / ${server}`);
    assert.ok(brackets.length === many && apart(empty.brackets(piece, []).flatMap((b) => b.outline), brackets.flatMap(corners)), `${name}: its ${brackets.length} brackets are the server's`);
    if (!held) assert.match(made.why, /stand on nothing/, name);
    assert.deepEqual(made.blockers, blocked, name);
    if (blocked.length) assert.match(made.why, /wall brackets.*(recess|drawers)/i, name);
  }
  // Dragged off wall C into the room it is refused, with why; one an earlier plan has on nothing moves as it is, in the
  // room or from a wall where its brackets would stand in the units.
  const walled = await open([], { items: [atC(2.6)] }), loose = await built({ ...structuredClone(walled.spec), items: [bar({ legs: 0 })] });
  const over = await built({ ...structuredClone(walled.spec), runs: drawers, items: [onDrawers(0.918)] });
  assert.deepEqual([walled.itemMove(0, { x: 0, y: -0.5 }).why, walled.itemMove(0, { x: -0.5, y: 0 }).why, loose.itemFits(0, { x: 0.3, y: 0 }), over.itemFits(0, { x: -0.5, y: 0 })],
    ["It would stand on nothing there: give it legs, or stand it at a wall or on a unit", "", true, true]);
  // The drawers a counter of their width rests on, 10 cm off wall B where no bracket reaches, moved out from under it, are
  // refused, and why; moved along under it they go, and from under one at the wall, which its brackets hold then.
  const one = [{ wall: 1, modules: [m("drawers", 0.8, 1)] }], moving = { run: 0, index: 0 };
  for (const [name, x0, x, why] of [["out from under it", 3.25, 2, "A bar counter would stand on nothing then: give it legs first"], ["along under it", 3.25, 1.1, ""], ["from under one at the wall", 3.35, 2, ""]]) {
    const layout = await open(one, { items: [{ ...onDrawers(0.898), x: x0, y: 1.4, width: 0.8 }] }), placed = layout.place(layout.walls[1], layout.moduleAt(moving), x, moving, true);
    assert.deepEqual([placed.why, placed.ok && near(placed.at, x)], [why, !why], name);
    assert.deepEqual(placed.blockers, why ? [{ type: "item", item: 0 }] : []);
    if (!why) await put(layout, placed, moving);
  }
});
