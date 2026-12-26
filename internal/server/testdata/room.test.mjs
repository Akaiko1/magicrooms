// Rooms of any shape (web/outline.js) and the furniture that is put in them freely, as the page has them, against a server:
// what it takes, the page allows, and nothing else; what is at a wall goes with it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Layout, optionOf, pieceOptions, soldIn } from "../web/edit.js";
import { Edits } from "../web/edits.js";
import { pieceGlyph } from "../web/glyphs.js";
import { angleAt, changedWalls, cornerAcross, cornerAdded, cornerGone, cornerIn, cornerReach, cornerTo, cornerTurned, wallBy, wallIn, wallLong, wrong } from "../web/outline.js";
import { Refusal, Session } from "../web/session.js";
import { ask } from "./server.mjs";

const served = await ask("/api/catalog"), { catalog } = served, spaces = catalog.spaces.filter((space) => space.ready);
const free = catalog.shapes.find((shape) => shape.free).free;
const points = (...all) => all.map(([x, y]) => ({ x, y })), mm = (v) => Math.round(v * 1000), rounded = (outline) => outline.map(({ x, y }) => [mm(x), mm(y)]);
const square = points([0, 0], [4, 0], [4, 3], [0, 3]), bumped = points([0, 0], [1, 0], [1, -0.6], [3, -0.6], [3, 0], [4, 0], [4, 3], [0, 3]);

// open is a session with a plan, what its last change selected and the errors of the plan.
async function open(spec) {
  const post = async (path, body) => { try { return await ask(path, body); } catch (error) { throw new Refusal(error.message); } };
  const session = new Session({ post, served, accepted: ({ picked, moved }) => Object.assign(session, { picked, moved }), failed: (why) => { throw new Error(why); }, busy: () => {} });
  assert.equal(await session.run({ plan: () => ({ path: "/api/build", body: spec }) }), null);
  return Object.assign(session, { edits: new Edits(session, catalog), errors: () => session.result.analysis.checks.filter((c) => c.severity === "error").map((c) => c.message) });
}
const custom = async (space, outline, items = [], openings = [], more = {}) => {
  const { spec } = await ask("/api/new", { space, shape: "custom" });
  return { ...spec, runs: [], items, edited: true, ...more, room: { ...spec.room, outline, openings } };
};
const thing = (model, x, y, angle = 0, more = {}) => ({ kind: "piece", model, x, y, angle, ...more });
const opening = (kind, wall, offset, width) => ({ ...{ door: { height: 2, sill: 0 }, window: { height: 1.4, sill: 0.9 } }[kind], kind, wall, offset, width });

test("a corner or a wall moved: the outline there is then, and where its walls went", () => {
  for (const [name, made, outline, walls, corners] of [
    ["a corner put elsewhere", cornerTo(square, 1, { x: 5, y: -1 }), [[0, 0], [5000, -1000], [4000, 3000], [0, 3000]], [0, 1, 2, 3], [0, 1, 2, 3]],
    ["a corner onto its neighbour: one of both", cornerTo(square, 1, { x: 4, y: 3 }), [[0, 0], [4000, 3000], [0, 3000]], [0, -1, 1, 2], [0, 1, 1, 2]],
    ["a wall in: the walls beside it grow shorter", wallBy(square, 0, 0.5), [[0, 500], [4000, 500], [4000, 3000], [0, 3000]], [0, 1, 2, 3], [0, 1, 2, 3]],
    ["a wall between two in one line, out: a bay", wallBy(points([0, 0], [1, 0], [3, 0], [4, 0], [4, 3], [0, 3]), 1, -0.6), rounded(bumped), [0, 2, 4, 5, 6, 7], [0, 1, 4, 5, 6, 7]],
    ["the bay's wall back in line: its sides go", wallBy(bumped, 2, 0.6), [[0, 0], [1000, 0], [3000, 0], [4000, 0], [4000, 3000], [0, 3000]], [0, -1, 1, -1, 2, 3, 4, 5], [0, 1, 1, 2, 2, 3, 4, 5]],
    ["a wall through all the room: nothing left of it", wallBy(points([0, 0], [4, 0], [2, 3]), 0, 3), [], [-1, -1, -1], [-1, -1, -1]],
    ["a wall longer: the one after it goes along", wallLong(square, 0, 5), [[0, 0], [5000, 0], [5000, 3000], [0, 3000]], [0, 1, 2, 3], [0, 1, 2, 3]],
    ["a corner more", cornerAdded(square, 1, 1), [[0, 0], [4000, 0], [4000, 1000], [4000, 3000], [0, 3000]], [0, 1, 3, 4], [0, 1, 3, 4]],
    ["the first corner less", cornerGone(square, 0), [[4000, 0], [4000, 3000], [0, 3000]], [2, 0, 1, 2], [-1, 0, 1, 2]],
    ["a corner of 135°: the wall after it turns", cornerTurned(square, 1, 135), [[0, 0], [4000, 0], [6121, 2121], [0, 3000]], [0, 1, 2, 3], [0, 1, 2, 3]],
    ["a square corner by its diagonal", cornerAcross(cornerTurned(square, 1, 100).outline, 1, 5), rounded(square), [0, 1, 2, 3], [0, 1, 2, 3]],
    ["a corner by two lengths", cornerReach(points([0, 0], [4, 0], [4, 3], [0, 4]), 1, -1, 3), [[0, 0], [2999, -85], [4000, 3000], [0, 4000]], [0, 1, 2, 3], [0, 1, 2, 3]],
    ["one its walls go straight on at, along them", cornerReach(cornerAdded(square, 0, 2).outline, 1, 1, 1.5), [[0, 0], [2500, 0], [4000, 0], [4000, 3000], [0, 3000]], [0, 1, 2, 3, 4], [0, 1, 2, 3, 4]],
  ]) {
    if (name === "a corner by two lengths") {
      const [a, at, b] = made.outline; // 3 m from the one, as far from the other as it was
      assert.deepEqual([mm(Math.hypot(at.x - a.x, at.y - a.y)), mm(Math.hypot(at.x - b.x, at.y - b.y))], [3000, 3000], name);
    } else assert.deepEqual(rounded(made.outline), outline, name);
    assert.deepEqual([made.walls, made.corners], [walls, corners], name);
  }
  assert.deepEqual([0, 1, 2].map((k) => Math.round(angleAt(bumped, k))), [90, 270, 90]);
  assert.deepEqual(changedWalls(wallBy(square, 0, 0.5).outline, square), [0, 1, 3]);
  // Dragged by the pointer: square with a neighbour and level with the other within the magnet, else on the grid.
  const cell = (v) => Math.round(v * 20) / 20;
  assert.deepEqual([[4.03, -0.03], [4.3, 0.02], [4.33, 0.41]].map(([x, y]) => rounded([cornerIn(square, 1, { x, y }, 0.05, cell)])[0]), [[4000, 0], [4300, 0], [4350, 400]]);
  assert.deepEqual([0.57, 0.31].map((by) => mm(wallIn(bumped, 2, by, 0.05, cell))), [600, 300]);
});

test("the page refuses the outlines the server refuses", async () => {
  const round = (n, r = 3) => Array.from({ length: n }, (_, i) => ({ x: r * Math.cos((2 * Math.PI * i) / n), y: r * Math.sin((2 * Math.PI * i) / n) }));
  for (const [name, outline, fine] of [
    ["a square", square, true], ["a bay", bumped, true], ["a triangle", points([-2, -1], [2, -1], [0, 2]), true], ["as many walls as a room may have", round(24), true],
    ["one too many", round(25), false], ["none", [], false], ["two corners", points([0, 0], [4, 0]), false], ["far from everything", points([1e16, 0], [1e16 + 4, 0], [1e16 + 4, 3], [1e16, 3]), null], ["a wall too short", points([0, 0], [4, 0], [4, 0.02], [0, 3]), false],
    ["a corner too sharp", points([0, 0], [4, 0], [4, 0.6]), false], ["walls that cross", points([0, 0], [4, 0], [1, 3], [3, 3]), false],
    ["a corner on another wall", points([0, 0], [4, 0], [4, 3], [2, 0], [0, 3]), false], ["clockwise", [...square].reverse(), false], ["too large", points([0, 0], [16, 0], [16, 3], [0, 3]), false],
  ]) {
    const answer = await ask("/api/build", await custom("bedroom", outline)).then(({ analysis }) => analysis.checks.find((c) => c.severity === "error")?.message, (error) => error.message);
    // One the page itself never makes is the server's alone to refuse (null).
    assert.deepEqual([!answer, !wrong(outline, free)], fine === null ? [false, true] : [fine, fine], `${name}: the server ${answer}, the page ${wrong(outline, free)}`);
  }
});

test("a room of any kind and shape made one of its own stays as it is, and is changed from there", async () => {
  for (const space of spaces) {
    for (const { id: shape } of space.shapes.filter((s) => !s.free)) {
      const name = `${space.id}, ${shape}`, session = await open((await ask("/api/new", { space: space.id, shape })).spec), { edits } = session, { runs, items, room } = session.spec, { outline } = session.layout;
      assert.equal(await edits.reshape(null, (lay) => cornerTo(lay.outline, 0, lay.outline[0]), { arrange: false }), null, name);
      assert.deepEqual([session.spec.room.shape, rounded(session.spec.room.outline)], ["custom", rounded(outline)], name);
      assert.deepEqual([session.spec.runs, session.spec.items, session.spec.room.openings, session.errors()], [runs, items, room.openings, []], name);
      // One more corner on each wall in turn, the last first: nothing moves, whatever stands or hangs there.
      const box = (o) => [o.corners || o.bodies[0].outline].map(rounded), stood = () => [...session.layout.units.map((o) => box(o)), ...session.layout.pieces.map(box), ...session.layout.keepouts.map((k) => rounded(k.body.outline))].map((v) => JSON.stringify(v)).sort();
      const there = stood();
      let more = 0;
      for (let index = outline.length - 1; index >= 0; index--) {
        const spot = session.layout.splitSpot(index, session.layout.walls[index].length / 2), why = await edits.split({ type: "wall", index });
        assert.equal(why === null, spot !== null, `${name}, wall ${index}: ${why}`);
        if (spot !== null) { more++; assert.deepEqual(session.picked, { type: "corner", index: index + 1 }, name); }
      }
      assert.deepEqual([session.layout.walls.length, stood()], [outline.length + more, there], `${name}, its walls in two`);
      if (space.planner === "furniture" && shape === "rectangle") { // as new, made too narrow for its window where that is
        const { width, depth } = room.sizes, fresh = await open((await ask("/api/new", { space: space.id, shape })).spec), window = room.openings.find((o) => o.kind === "window");
        if (window?.wall === 2) assert.equal(await fresh.edits.room((spec) => { spec.room.sizes = { width: width - window.offset - 0.2, depth }; }), null, name);
        assert.deepEqual([fresh.errors(), fresh.spec.edited ?? false], [[], false], name);
      }
      // Another ready shape, then this one again: as new.
      for (const id of [space.shapes.find((s) => !s.free && s.id !== shape).id, shape]) assert.equal(await edits.shape(id), null, `${name}, made ${id}`);
      assert.deepEqual([session.spec.room.shape, session.spec.room.sizes, session.spec.room.outline], [shape, room.sizes, undefined], name);
      while (session.history.length) await session.undo();
      assert.deepEqual(session.spec, { ...session.spec, room, runs, items }, `${name}, taken back`);
    }
  }
});

test("what is at a wall goes with it, however the wall came to be another", async () => {
  // A vanity and the mirror over it on wall B, a window on wall C.
  const plan = await custom("bathroom", square, [thing("vanity", 3.765, 1.5, 90), thing("wall_mirror", 3.985, 1.5, 90)], [opening("window", 2, 1, 1.2)]);
  const session = await open(plan), { edits } = session, ref = (type, index) => ({ type, index }), at = (i) => { const found = session.layout.atWall(i); return found && [found.line.wall, mm(found.s), mm(found.gap)]; };
  const vanity = at(0), mirror = at(1);
  assert.deepEqual([vanity[0], mirror[0], session.errors()], [1, 1, []]);
  // The wall turned: both turned with it.
  assert.equal(await edits.reshape(ref("corner", 1), (lay, { index }) => cornerTo(lay.outline, index, { x: 4.6, y: 0 })), null);
  assert.deepEqual([at(0)[0], at(1)[0], mm(at(1)[2]), session.errors()], [1, 1, 0, []]);
  assert.equal(session.spec.items[0].angle, session.spec.items[1].angle);
  await session.undo();
  assert.deepEqual([at(0), at(1)], [vanity, mirror]);
  // A corner before it gone, so that its wall is another by number and as it was in place; then the wall is one of the two.
  assert.equal(await edits.split(ref("wall", 0), 2), null);
  assert.deepEqual([at(0), at(1), session.moved(ref("wall", 1)), session.spec.room.openings[0].wall], [[2, ...vanity.slice(1)], [2, ...mirror.slice(1)], ref("wall", 2), 3]);
  assert.equal(await edits.remove(ref("corner", 1)), null);
  assert.deepEqual([at(0), at(1), session.moved(ref("wall", 2)), session.moved(ref("corner", 1))], [vanity, mirror, ref("wall", 1), null]);
  // A corner goes on a wall beside what is in it and hangs there, not through it: a window, a mirror.
  assert.equal(await edits.split(ref("wall", 2), 1.6), null);
  assert.ok([1000, 2200].includes(mm(session.layout.walls[2].length)), "at an edge of the window");
  await session.undo();
  // One pulled at once is one change; the window stays where it is on its half.
  assert.equal(await edits.split(ref("wall", 2), 2.6, { x: 1.4, y: 3.8 }), null);
  assert.deepEqual([rounded(session.spec.room.outline)[3], session.spec.room.openings[0].wall, session.errors()], [[1400, 3800], 2, []]);
  await session.undo();
  assert.deepEqual(session.spec, { ...plan, ...session.spec, room: { ...plan.room, ...session.spec.room, outline: plan.room.outline } });
  // A corner pulled onto another is none; two windows go along their wall side by side while it has room for both.
  assert.match(await edits.split(ref("wall", 2), 2.6, session.layout.outline[3]), /a corner there already/);
  const two = await open(await custom("bedroom", square, [], [opening("window", 0, 1.2, 1.2), opening("window", 0, 2.6, 1.2)])), shorter = (length) => two.edits.reshape(null, (lay) => wallLong(lay.outline, 0, length));
  assert.equal(await shorter(3), null);
  assert.deepEqual([two.spec.room.openings.map((o) => mm(o.offset)), two.errors()], [[600, 1800], []]);
  assert.match(await shorter(2.3), /too short for what is in it: 2400 mm/);
  // What the window's wall would not hold, and a wall that would go with it, are refused; nothing changes.
  const was = JSON.stringify(session.spec);
  for (const [how, why] of [[(lay) => wallLong(lay.outline, 2, 1), /too short for its window/], [(lay) => cornerTo(lay.outline, 3, lay.outline[2]), /the window with it/], [(lay) => cornerTo(lay.outline, 1, { x: -1, y: 2 }), /run into/]]) {
    assert.match(await edits.reshape(null, how), why);
    assert.equal(JSON.stringify(session.spec), was);
  }
});

test("a thing of furniture is the server's, of every shape, either way round and at any angle", async () => {
  const things = pieceOptions(catalog), alike = (one, other) => one.length === other.length && one.every((p) => other.some((q) => Math.hypot(p.x - q.x, p.y - q.y) < 1e-6));
  for (const { id, models } of spaces) {
    const items = things.filter((o) => models.piece?.includes(o.id)).flatMap((o) => (o.shapes?.length ? o.shapes : [undefined]).flatMap((shape) =>
      (o.stand === "wall" ? [0] : [0, 33]).flatMap((angle) => (["l", "quadrant"].includes(shape ?? o.shape) ? [undefined, true] : [undefined]).map((mirror) => thing(o.id, 3, 3, angle, { shape, mirror }))))
      .concat(soldIn(o).map((size) => thing(o.id, 3, 3, 0, size))));
    if (!items.length) continue;
    const { spec, analysis } = await ask("/api/build", await custom(id, points([0, 0], [7, 0], [7, 6], [0, 6]), items)), { pieces } = new Layout(spec, analysis, served);
    assert.deepEqual([pieces.length, analysis.pieces.length], [items.length, items.length], id);
    for (const [i, { parts, z0, z1 }] of analysis.pieces.entries()) {
      const { floors, base, height } = pieces[i], { model, shape, angle, mirror } = items[i], name = `${id}: ${model} ${shape} ${angle} ${mirror}`;
      assert.ok(floors.length === parts.length && floors.every((floor, k) => alike(floor, parts[k])), `${name}: its floor`);
      assert.deepEqual([mm(base), mm(height)], [mm(z0), mm(z1)], name);
    }
  }
  assert.deepEqual(things.filter((o) => !pieceGlyph(o) || !spaces.some(({ models }) => models.piece?.includes(o.id))).map((o) => o.id), [], "without a pictogram, or in no room");
});

test("a thing is dragged into the room, onto a wall and along it: where the page puts it the server finds nothing wrong", async () => {
  // Wall B leans: what is brought to it turns with it.
  const leaning = points([0, 0], [5, 0], [4.2, 4], [0, 4]), session = await open(await custom("living_room", leaning, [thing("bookcase", 1, 0.15)])), { edits } = session, lean = (Math.atan2(4, -0.8) * 180) / Math.PI;
  const drop = async (model, x, y) => {
    const lay = session.layout, item = { kind: "piece", model, x: 0, y: 0 }, placed = lay.newThing(item, lay.draggedThing(item, { x, y }, lay.heldThing(item, true), 0.006, false), lay.magnetAt(0.006, false));
    assert.equal(await edits.addItems(placed.item), null, model);
    return session.spec.items.length - 1;
  };
  const sofa = await drop("sofa", 4.1, 2.1), made = session.layout.atWall(sofa);
  assert.deepEqual([made.line.wall, mm(made.gap), Math.round(session.spec.items[sofa].angle * 1e3)], [1, 0, Math.round(lean * 1e3)]);
  const table = await drop("coffee_table", 2, 2);
  assert.equal(session.layout.atWall(table), null);
  const lying = await open(await custom("living_room", square, [thing("rug", 2, 0.65)])); // before a wall, at none
  assert.equal(lying.layout.atWall(0), null);
  // A picture hung on the wall over the sofa, then moved on along it by the keys, up, and to another wall.
  const picture = pieceOptions(catalog).find((o) => o.stand === "wall" && spaces.find(({ id }) => id === "living_room").models.piece.includes(o.id)), wall = (i) => session.layout.walls[i];
  const hang = (index, on, s, z) => session.layout.hangAt({ kind: "piece", model: picture.id, x: 0, y: 0, ...(index === undefined ? {} : session.spec.items[index]) }, index, on, { s, z }, 0.006, false);
  assert.equal(await edits.addItems(hang(undefined, wall(3), 2, 1.6).item), null);
  const hung = { type: "item", item: session.spec.items.length - 1 }, where = () => { const { line, s } = session.layout.atWall(hung.item); return [line.wall, mm(s)]; }, [, from] = where();
  assert.equal(await edits.step(hung, null, () => 0.05), null);
  assert.deepEqual(where(), [3, from + 50]);
  const { level } = session.layout.furniture(session.spec.items[hung.item]);
  assert.equal(await edits.raise(hung, 0.05), null);
  assert.equal(mm(session.layout.furniture(session.spec.items[hung.item]).level), mm(level + 0.05));
  assert.equal(await edits.hang(hung, hang(hung.item, wall(2), 2, 1.6).item), null);
  assert.equal(where()[0], 2);
  // Along its wall, off it, made wider, turned out of the wall, and one more beside it where the server finds room.
  const shelf = { type: "item", item: 0 }, width = optionOf(catalog, "piece", "bookcase").limits.width[1];
  assert.equal(await edits.wallTo(shelf, { s: 0.2, gap: 0.05 }), null);
  assert.deepEqual([mm(session.layout.atWall(0).s), mm(session.layout.atWall(0).gap)], [200, 50]);
  assert.equal(await edits.size(shelf, { width }), null);
  assert.equal(mm(session.layout.furniture(session.spec.items[0]).width), mm(width));
  assert.equal(await edits.duplicate(shelf), null);
  assert.deepEqual([session.picked, session.errors()], [{ type: "item", item: session.spec.items.length - 1 }, []]);
  // Another like one that is gone by then is refused, and what was asked after it is done.
  const last = { type: "item", item: session.spec.items.length - 1 }, there = session.spec.items.length;
  assert.deepEqual(await Promise.all([edits.remove(last), edits.duplicate(last), edits.wallTo(shelf, { gap: 0.02 })]), [null, "It is no longer in the plan", null]);
  assert.deepEqual([session.spec.items.length, mm(session.layout.atWall(0).gap)], [there - 1, 20]);
  // Its wall made two in its middle: it is at the first of them, as the server has it, and stays when the other moves.
  const split = await open(await custom("living_room", points([0, 0], [6, 0], [6, 4], [0, 4]), [thing("sofa", 3, 0.475)]));
  assert.equal(await split.edits.split({ type: "wall", index: 0 }), null);
  assert.equal(split.layout.atWall(0).line.wall, 0);
  assert.equal(await split.edits.reshape({ type: "wall", index: 1 }, ({ outline }) => wallBy(outline, 1, -0.5)), null);
  assert.equal(mm(split.spec.items[0].y), 475);
  // A thing with its middle just at the corner of two walls in line is at the first of them, for the page and the server.
  const parted = await open(await custom("bedroom", points([0, 0], [1.7, 0], [4, 0], [4, 3], [0, 3]), [thing("desk", 1.7, 0.3)]));
  assert.equal(parted.layout.atWall(0).line.wall, 0);
  assert.deepEqual(parted.result.elevations.map((wall) => wall.runs), [true, false, false, false, false]);
  // A small thing the room offers goes on a vanity beside its basin, and is changed for those the room offers alone.
  const bath = await open(await custom("bathroom", square, [thing("vanity", 2, 0.235)]));
  assert.equal(await bath.edits.addItems({ kind: "small", model: "vase" }, null, false, shelf), null);
  assert.deepEqual(bath.result.analysis.checks.filter((c) => c.item === 1).map((c) => c.message), []);
  assert.equal(bath.result.analysis.smalls[0].on.item, 0);
  for (const { id, models } of spaces) assert.deepEqual(new Layout({ ...bath.spec, space: id }, bath.result.analysis, served).offered("small").map((o) => o.id), models.small, id);
  // An L goes off its wall by its back, as deep as its arm.
  const corner = await open(await custom("living_room", square, [thing("corner_sofa", 2, 0.85)]));
  assert.equal(await corner.edits.wallTo(shelf, { gap: 0.1 }), null);
  assert.deepEqual([mm(corner.spec.items[0].y), mm(corner.layout.atWall(0).gap), corner.errors()], [950, 100, []]);
});

test("a recess goes in no wall with another part of the room close behind it", async () => {
  // Two halves of a room with 200 mm between them from y = 2 up.
  const halves = points([0, 0], [4, 0], [4, 4], [2, 4], [2, 2], [1.8, 2], [1.8, 4], [0, 4]), niche = { ...catalog.openings.niche, kind: "niche", offset: 0 }, width = 0.6;
  const lay = new Layout(...await ask("/api/build", await custom("bedroom", halves)).then(({ spec, analysis }) => [spec, analysis, served]));
  for (const wall of [...lay.walls.keys()].filter((i) => lay.walls[i].length > width)) {
    const at = lay.openingSpot({ ...niche, wall, width }, [wall]), { analysis } = await ask("/api/build", await custom("bedroom", halves, [], [{ kind: "niche", wall, offset: at?.offset ?? 0.2, width, height: niche.height, sill: niche.sill, depth: niche.depth }]));
    assert.equal(analysis.checks.some((c) => c.severity === "error"), !at, `wall ${lay.walls[wall].name}: ${analysis.checks.map((c) => c.message)}`);
  }
});
