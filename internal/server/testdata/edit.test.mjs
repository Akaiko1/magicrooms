// The placing rule, run by TestEditScript (internal/server) with the catalog and a plan the server made:
// a module goes where it is dropped, on the grid or against a neighbour's edge; what stands in its way
// steps aside along the wall while there is room, else the drop is refused; nothing ends up overlapping.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Layout, apply, levels } from "../web/edit.js";

const fixture = JSON.parse(readFileSync(process.env.KITCHEN_FIXTURE, "utf8"));
const catalog = fixture.catalog;
const grid = catalog.kitchen.edit.grid;

// plan is the server's room (a 3600 x 2800 mm rectangle) with no openings and the runs given; with door,
// the room's door on wall A and the stretch the server keeps clear in front of it.
function plan(runs, { door = false } = {}) {
  const result = structuredClone(fixture.result);
  result.spec.room.openings = door ? fixture.result.spec.room.openings.filter((o) => o.kind === "door") : [];
  result.analysis.blocked = result.analysis.blocked.map((wall) => (wall || []).filter((b) => door && b.what === "Door"));
  result.spec.runs = runs;
  return result;
}
const m = (kind, width, at) => ({ kind, width, at });
// doorClear is the stretch of wall A the server keeps clear in front of the room's door.
const doorClear = () => fixture.result.analysis.blocked[0].find((b) => b.what === "Door");
const near = (a, b) => Math.abs(a - b) < 1e-6;

// overlaps lists the modules of a run that take the same stretch of the same level.
function overlaps(spec) {
  const kinds = new Map(catalog.modules.map((k) => [k.id, k]));
  const out = [];
  spec.runs.forEach((run, r) => {
    run.modules.forEach((a, i) => run.modules.forEach((b, j) => {
      if (j <= i) return;
      const shared = levels(kinds.get(a.kind).row).some((l) => levels(kinds.get(b.kind).row).includes(l));
      if (shared && Math.min(a.at + a.width, b.at + b.width) - Math.max(a.at, b.at) > 1e-6) out.push(`run ${r}: ${a.kind}@${a.at} and ${b.kind}@${b.at}`);
    }));
  });
  return out;
}

// drop drags module from of a plan to a point of wall line `wall` at s (its start), and applies it.
function drop(result, from, wall, s, { fine = false } = {}) {
  const layout = new Layout(result.spec, result.analysis, catalog);
  const module = result.spec.runs[from.run].modules[from.index];
  const line = layout.walls[wall];
  const kind = layout.kind(module.kind);
  const t = layout.depth(kind) / 2;
  const placed = layout.drag({ kind, width: module.width, from, grab: 0, point: layout.at(line, s, t), metresPerPixel: 0.005, fine });
  const spec = structuredClone(result.spec);
  const selection = placed.ok ? apply(spec, placed, { kind: module.kind, width: module.width }, from) : null;
  return { placed, spec, selection };
}

const cases = [
  {
    name: "into free floor, on the grid",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }],
    from: { run: 0, index: 1 }, wall: 0, s: 1.43,
    want: (r) => near(r.placed.at, Math.round(1.43 / grid) * grid) && r.placed.moves.length === 0,
  },
  {
    name: "near a neighbour's edge, against it",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }],
    from: { run: 0, index: 1 }, wall: 0, s: 0.62,
    want: (r) => near(r.placed.at, 0.6) && r.placed.edge === 0.6,
  },
  {
    name: "with Alt, on the fine grid and past the magnet",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 2.0)] }],
    from: { run: 0, index: 1 }, wall: 0, s: 0.627, fine: true,
    want: (r) => near(r.placed.at, 0.63),
  },
  {
    name: "onto a neighbour: it steps aside",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0), m("doors", 0.6, 2.4)] }],
    from: { run: 0, index: 1 }, wall: 0, s: 1.3,
    want: (r) => r.placed.ok && r.placed.moves.length === 1 && near(r.spec.runs[0].modules[0].at, 0.7),
  },
  {
    name: "two packed modules swap",
    runs: [{ wall: 0, modules: [m("sink", 0.6, 0), m("dishwasher", 0.6, 0.6), m("drawers", 0.6, 1.2)] }],
    from: { run: 0, index: 1 }, wall: 0, s: 0,
    want: (r) => near(r.spec.runs[0].modules[1].at, 0) && near(r.spec.runs[0].modules[0].at, 0.6),
  },
  {
    name: "onto a neighbour in a run packed against the corner unit: they swap",
    runs: [{ wall: 0, modules: [m("corner", 1.0, 2.6)] },
      { wall: 1, modules: [m("doors", 0.2, 0.6), m("cooking", 0.6, 0.8), m("drawers", 0.8, 1.4), m("fridge", 0.6, 2.2)] }],
    from: { run: 1, index: 2 }, wall: 1, s: 0.9,
    want: (r) => r.placed.ok && near(r.spec.runs[1].modules[2].at, 0.8) && near(r.spec.runs[1].modules[1].at, 1.6) && near(r.spec.runs[1].modules[0].at, 0.6),
  },
  {
    name: "the hob onto the middle of the wider drawers beside it: they swap",
    runs: [{ wall: 0, modules: [m("corner", 1.0, 2.6)] },
      { wall: 1, modules: [m("doors", 0.2, 0.6), m("cooking", 0.6, 0.8), m("drawers", 0.8, 1.4), m("fridge", 0.6, 2.2)] }],
    from: { run: 1, index: 1 }, wall: 1, s: 1.5,
    want: (r) => r.placed.ok && near(r.spec.runs[1].modules[1].at, 1.6) && near(r.spec.runs[1].modules[2].at, 0.8),
  },
  {
    name: "dropped in front of the door: beside the stretch it keeps clear",
    door: true,
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 2.0)] }],
    from: { run: 0, index: 0 }, wall: 0, s: 0.5,
    want: (r) => r.placed.ok && near(r.placed.at, doorClear().hi),
  },
  {
    name: "a neighbour is not pushed into the door's way: the two swap",
    door: true,
    runs: [{ wall: 0, modules: [m("drawers", 0.6, doorClear().hi), m("doors", 0.6, doorClear().hi + 0.6)] }],
    from: { run: 0, index: 1 }, wall: 0, s: doorClear().hi,
    want: (r) => r.placed.ok && near(r.spec.runs[0].modules[1].at, doorClear().hi) && r.spec.runs[0].modules[0].at >= doorClear().hi - 1e-6,
  },
  {
    name: "a full wall refuses another module",
    runs: [{ wall: 0, modules: [m("drawers", 0.9, 0), m("drawers", 0.9, 0.9), m("drawers", 0.9, 1.8), m("drawers", 0.9, 2.7)] },
      { wall: 2, modules: [m("doors", 0.6, 1.0)] }],
    from: { run: 1, index: 0 }, wall: 0, s: 1.0,
    want: (r) => !r.placed.ok,
  },
  {
    name: "past the wall's end, at the end",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 0)] }],
    from: { run: 0, index: 0 }, wall: 0, s: 3.4,
    want: (r) => r.placed.ok && near(r.placed.at, 3.0),
  },
  {
    name: "clear of the corner unit of the run round the corner",
    runs: [{ wall: 0, modules: [m("corner", 1.0, 2.6)] }, { wall: 1, modules: [m("doors", 0.6, 1.0)] }],
    from: { run: 1, index: 0 }, wall: 1, s: 0.1,
    want: (r) => r.placed.ok && r.placed.at >= catalog.kitchen.worktop.depth - 1e-6,
  },
  {
    name: "a wall cabinet hangs over the base units, beside a tall unit",
    runs: [{ wall: 0, modules: [m("pantry", 0.6, 0), m("drawers", 0.6, 0.6), m("wall_cabinet", 0.6, 1.8)] }],
    from: { run: 0, index: 2 }, wall: 0, s: 0.3,
    want: (r) => r.placed.ok && near(r.placed.at, 0.6) && r.placed.moves.length === 0,
  },
  {
    name: "a tall unit moves the base units and the wall cabinets out of its way",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0), m("wall_cabinet", 0.6, 1.0), m("pantry", 0.6, 0)] }],
    from: { run: 0, index: 2 }, wall: 0, s: 1.1,
    want: (r) => r.placed.ok && r.placed.moves.length === 2,
  },
  {
    name: "to another wall: a run there, the old one gone",
    runs: [{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }],
    from: { run: 0, index: 0 }, wall: 2, s: 1.0,
    want: (r) => r.spec.runs.length === 1 && r.spec.runs[0].wall === 2 && r.selection.run === 0 && r.selection.index === 0,
  },
];

for (const c of cases) {
  test(c.name, () => {
    const r = drop(plan(structuredClone(c.runs), { door: c.door }), c.from, c.wall, c.s, { fine: c.fine });
    assert.ok(c.want(r), JSON.stringify({ at: r.placed.at, ok: r.placed.ok, edge: r.placed.edge, moves: r.placed.moves.map((x) => [x.index, x.at]), runs: r.spec.runs }));
    assert.deepEqual(overlaps(r.spec), []);
  });
}

test("a module added with a base unit selected hangs above it, or goes beside it", () => {
  const result = plan([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }]);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const cabinet = layout.spot(layout.kind("wall_cabinet"), 0.6, { type: "module", run: 0, index: 0 });
  assert.ok(cabinet.ok && near(cabinet.at, 1.0) && cabinet.line.wall === 0);
  const doors = layout.spot(layout.kind("doors"), 0.6, { type: "module", run: 0, index: 0 });
  assert.ok(doors.ok && near(doors.at, 1.6));
  const nothing = layout.spot(layout.kind("doors"), 0.6, null);
  assert.ok(nothing.ok && nothing.line.wall === 0 && near(nothing.at, 0));
});

test("a hood added goes over the hob, whatever is selected", () => {
  const result = plan([{ wall: 1, modules: [m("drawers", 0.6, 0.2), m("cooking", 0.6, 1.4)] }]);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const hood = layout.spot(layout.kind("chimney_hood"), 0.6, { type: "module", run: 0, index: 0 });
  assert.ok(hood.ok && hood.line.wall === 1 && near(hood.at, 1.4));
});

test("a wider module pushes its neighbour on", () => {
  const result = plan([{ wall: 0, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.6)] }]);
  const placed = new Layout(result.spec, result.analysis, catalog).resize({ run: 0, index: 0 }, 0.9);
  assert.ok(placed.ok && placed.moves.length === 1 && near(placed.moves[0].at, 0.9));
});

// A big room: 5200 x 4600 mm, the runs given, no openings.
function bigRoom(runs) {
  const result = plan(runs);
  const [w, d] = [5.2, 4.6];
  result.analysis.outline = [{ x: 0, y: 0 }, { x: w, y: 0 }, { x: w, y: d }, { x: 0, y: d }];
  result.analysis.blocked = [[], [], [], []];
  return result;
}

test("a unit dropped in the middle of the floor starts an island facing the nearest wall; its old run goes", () => {
  const result = bigRoom([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }]);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const placed = layout.drag({ kind: layout.kind("drawers"), width: 0.6, from: { run: 0, index: 0 }, grab: 0.3, point: { x: 2.6, y: 1.9 }, metresPerPixel: 0.005, fine: false });
  assert.ok(placed.ok && placed.island && placed.line.wall === -1);
  assert.ok(near(placed.line.normal.x, 0) && near(placed.line.normal.y, -1), "its front faces wall A, the nearest");
  const spec = structuredClone(result.spec);
  const selection = apply(spec, placed, { kind: "drawers", width: 0.6 }, { run: 0, index: 0 });
  assert.equal(spec.runs.length, 1);
  assert.equal(spec.runs[0].wall, -1);
  assert.ok(spec.runs[0].origin && Number.isFinite(spec.runs[0].angle) && selection.run === 0);
  assert.ok(near(spec.runs[0].origin.x / grid, Math.round(spec.runs[0].origin.x / grid)), "the island's line on the room's grid");
});

test("an island turns a quarter round its middle", () => {
  const result = bigRoom([{ wall: -1, origin: { x: 3.4, y: 2.6 }, angle: 180, modules: [m("drawers", 0.6, 0), m("doors", 0.6, 0.6)] }]);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const before = layout.islandCentre(0);
  const turned = layout.turned(0);
  const spec = structuredClone(result.spec);
  Object.assign(spec.runs[0], turned);
  const after = new Layout(spec, result.analysis, catalog).islandCentre(0);
  assert.ok(near(before.x, after.x) && near(before.y, after.y) && turned.angle === 270);
});

test("an island fits in open floor, not over a run or through a wall", () => {
  const result = bigRoom([{ wall: 0, modules: [m("drawers", 0.6, 1.0)] }, { wall: -1, origin: { x: 3.4, y: 2.6 }, angle: 180, modules: [m("drawers", 1.2, 0)] }]);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const at = (x, y) => layout.islandFits(1, { origin: { x, y }, angle: 180 });
  assert.ok(at(3.4, 2.6), "where it stands");
  assert.ok(!at(2.2, 0.6), "over the run of wall A");
  assert.ok(!at(5.6, 2.6), "through wall B");
});

test("the dining table is in the way of an island and of the units along a wall", () => {
  const result = bigRoom([{ wall: 0, modules: [m("drawers", 0.6, 0.2)] }, { wall: -1, origin: { x: 3.4, y: 2.6 }, angle: 180, modules: [m("drawers", 1.2, 0)] }]);
  result.analysis.dining = [{ item: 0, table: { Origin: { x: 1.6, y: 0.3 }, Dir: { x: 1, y: 0 }, Length: 1.2, Depth: 0.8 } }];
  const layout = new Layout(result.spec, result.analysis, catalog);
  assert.ok(!layout.islandFits(1, { origin: { x: 2.6, y: 1.2 }, angle: 180 }), "an island over the table");
  const placed = layout.drag({ kind: layout.kind("drawers"), width: 0.6, from: { run: 0, index: 0 }, grab: 0, point: layout.at(layout.walls[0], 1.8, 0.3), metresPerPixel: 0.005, fine: false });
  assert.ok(placed.ok && (placed.at + 0.6 <= 1.6 + 1e-6 || placed.at >= 2.8 - 1e-6), `drawers beside the table, at ${placed.at}`);
  assert.ok(layout.tableFits(0, { x: 0, y: 0.5 }), "the table moved into open floor");
  assert.ok(!layout.tableFits(0, { x: -1.3, y: 0 }), "the table moved onto the drawers");
  assert.ok(!layout.tableFits(0, { x: 0, y: -0.5 }), "the table moved through wall A");
});

test("a door slides along its wall on the grid, lines up with a window, stays on the wall", () => {
  const result = plan([]);
  result.spec.room.openings = [
    { kind: "door", wall: 0, offset: 1.0, width: 0.8, height: 2.0, sill: 0 },
    { kind: "window", wall: 0, offset: 2.5, width: 1.0, height: 1.4, sill: 0.9 },
  ];
  const layout = new Layout(result.spec, result.analysis, catalog);
  const length = layout.walls[0].length;
  const slide = (x, fine = false) => layout.slideOpening(0, x, 0.005, fine).at;
  assert.ok(near(slide(1.03), 1.05), "on the grid; its own edges where it stood do not hold it");
  assert.ok(near(slide(1.66), 1.7), "its end lined up with the window's start");
  assert.ok(near(slide(1.66, true), 1.66), "Alt: the fine grid, no lining up");
  assert.ok(near(slide(5), length - 0.8) && near(slide(-1), 0), "never past the wall's ends");
  const labels = layout.slideOpening(0, 1.03, 0.005, false).labels.map((l) => l.length);
  assert.ok(near(labels[0], 1.05) && near(labels[1], length - 1.05 - 0.8), `the measures to the wall's ends: ${labels}`);
  assert.ok(near(layout.nudgeOpening(0, grid).at, 1.0 + grid) && near(layout.nudgeOpening(0, -grid).at, 1.0 - grid), "the arrow keys: a grid step");
});

// The server's kitchen: a 1200 x 800 table at (1.3, 1.7) with its four chairs, two on each long side; the
// units of wall A from x = 1.15.
test("a chair moves on its own: in open floor, facing the table beside it, never onto the units, another chair or the table", () => {
  const result = structuredClone(fixture.result);
  const layout = new Layout(result.spec, result.analysis, catalog);
  layout.seats(0).forEach((seat, c) => {
    const want = layout.chairs.find((x) => x.item === 0 && x.chair === c).corners;
    assert.ok(layout.chairCorners(0, seat).every((p) => want.some((q) => near(p.x, q.x) && near(p.y, q.y))), `chair ${c} read back stands where the server put it`);
  });
  const end = layout.chairMove(0, 0, { x: -0.6, y: 0.45 });
  assert.ok(end.ok && near(end.seat.facing, 0), `to the table's end, turned to face it: ${JSON.stringify(end)}`);
  assert.ok(!layout.chairMove(0, 0, { x: 0, y: -0.8 }).ok, "onto the units of wall A");
  assert.ok(!layout.chairMove(0, 0, { x: 0.4, y: 0 }).ok, "onto the chair beside it");
  assert.ok(!layout.chairMove(0, 0, { x: -1.2, y: 0 }).ok, "through wall D");
  assert.ok(!layout.chairMove(0, 0, { x: 0, y: 0.45 }).ok, "onto the table's top");
});

test("a table moves and turns with its chairs; one more chair goes where there is room", () => {
  const result = structuredClone(fixture.result);
  const layout = new Layout(result.spec, result.analysis, catalog);
  const down = { x: 0, y: -0.45 };
  const tableAlone = layout.tables[0].corners.map((p) => ({ x: p.x + down.x, y: p.y + down.y }));
  assert.ok(layout.standsClear(tableAlone, [], (f) => f.item === 0), "the table alone clears the units there");
  assert.ok(!layout.tableFits(0, down), "but its chairs would stand on them");
  assert.ok(layout.tableFits(0, { x: 0, y: 0 }, 90), "it turns where it stands");
  const spot = layout.chairSpot(0);
  assert.ok(spot && spot.x > 0.6 && near(spot.facing, 180) && layout.chairFits(0, -1, spot), `a fifth chair at the free end: ${JSON.stringify(spot)}`);
  const dropped = layout.chairAt({ x: 2.1, y: 1.7 });
  assert.ok(dropped.item === 0 && dropped.ok && near(dropped.seat.facing, 180), `a chair dropped by the table's end faces it: ${JSON.stringify(dropped.seat)}`);
  result.spec.items[0].chairs = [];
  assert.deepEqual(new Layout(result.spec, result.analysis, catalog).seats(0), [], "a table set to have no chairs has none");
});
