// Rooms of any shape (web/outline.js) and the furniture that is put in them freely, as the page has them, against a server:
// what it takes, the page allows, and nothing else; what is at a wall goes with it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Layout, optionOf, pieceOptions, soldIn } from "../web/edit.js";
import { Edits } from "../web/edits.js";
import { pieceGlyph } from "../web/glyphs.js";
import { Hands } from "../web/hands.js";
import { angleAt, changed, changedWalls, cornerAcross, cornerAdded, cornerAt, cornerGone, cornerNext, cornerReach, cornerTo, cornerTurned, split, splitSpot, wallAt, wallBy, wallLong, wallNext, wrong } from "../web/outline.js";
import { Panel } from "../web/panel.js";
import { PlanView } from "../web/plan.js";
import { Refusal, Session } from "../web/session.js";
import { ask, m, pointers } from "./server.mjs";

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
// stood is where all there is in a room stands, in the order of its places: units, furniture, what the openings keep clear.
const stood = ({ layout: { units, pieces, keepouts } }) => [...[...units, ...pieces].map((o) => rounded(o.corners || o.bodies[0].outline)), ...keepouts.map((k) => rounded(k.body.outline))].map((v) => JSON.stringify(v)).sort();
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
});

test("a corner or a wall dragged goes where it is put, and by the grid alone where there is one", () => {
  const slanted = points([0, 0], [3, 4], [-3, 4]); // wall A 5 m long, 3 along for 4 up
  for (const [name, outline, point, step, side, at] of [
    ["a little off its neighbours: it stays off", square, [4.0314, -0.0272], 0, 0, [4031, -27]],
    ["on the grid, its nearest crossing", square, [4.0314, -0.0272], 0.1, 0, [4000, 0]],
    ["on the grid, to the left of the zero and under it", square, [-0.26, -0.34], 0.1, 0, [-300, -300]],
    ["on the grid, from a place off it", points([0, 0], [4.03, 0.02], [4, 3], [0, 3]), [4.24, 0.07], 0.1, 0, [4200, 100]],
    ["kept on the line of its wall", slanted, [3.7, 4.7], 0, -1, [3588, 4784]],
    ["kept there with the grid: whole steps from the wall's other end", slanted, [3.7, 4.7], 0.1, -1, [3600, 4800]],
    ["kept on a level wall with the grid: a line of it", points([0.03, 0], [4, 0], [4, 3], [0, 3]), [4.24, 0.05], 0.1, -1, [4200, 0]],
    ["or of the wall after it", square, [4.24, 0.93], 0.1, 1, [4000, 900]],
  ]) assert.deepEqual(rounded([cornerAt(outline, 1, { x: point[0], y: point[1] }, step, side)])[0], at, name);
  // A level wall goes to a line of the grid from wherever it is, one at an angle by whole steps; the arrow keys to the next.
  const low = points([0, -0.63], [4, -0.63], [4, 3], [0, 3]);
  assert.deepEqual([wallAt(low, 0, 0.2342, 0), wallAt(low, 0, 0.2, 0.25), wallAt(slanted, 0, 0.27, 0.1)].map(mm), [234, 130, 300]);
  assert.deepEqual([wallNext(low, 0, 1, 0.1), wallNext(low, 0, -1, 0.1), wallNext(slanted, 0, 1, 0.1), wallNext(low, 0, 0, 0.1)].map(mm), [30, -70, 100, 0]);
  assert.deepEqual(rounded([cornerNext(low, 0, { x: 1, y: 0 }, 0.1), cornerNext(low, 0, { x: 0, y: -1 }, 0.1)]), [[100, -630], [0, -700]]);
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
      const name = `${space.id}, ${shape}`, session = await open({ ...(await ask("/api/new", { space: space.id, shape })).spec, edited: true }), { edits } = session, { runs, items, room } = session.spec, { outline } = session.layout;
      assert.equal(await edits.reshape(null, (lay) => cornerTo(lay.outline, 0, lay.outline[0])), null, name);
      assert.deepEqual([session.spec.room.shape, rounded(session.spec.room.outline)], ["custom", rounded(outline)], name);
      assert.deepEqual([session.spec.runs, session.spec.items, session.spec.room.openings, session.errors()], [runs, items, room.openings, []], name);
      // One more corner on each wall in turn, the last first: nothing moves, whatever stands or hangs there, of a room put
      // together by hand.
      const there = stood(session);
      let more = 0;
      for (let index = outline.length - 1; index >= 0; index--) {
        const spot = splitSpot(session.layout, index, session.layout.walls[index].length / 2), why = await edits.split({ type: "wall", index });
        assert.equal(why === null, spot !== null, `${name}, wall ${index}: ${why}`);
        if (spot !== null) { more++; assert.deepEqual(session.picked, { type: "corner", index: index + 1 }, name); }
      }
      assert.deepEqual([session.layout.walls.length, stood(session)], [outline.length + more, there], `${name}, its walls in two`);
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

test("what the planner arranged gives way to the room's shape, and only where it has to", async () => {
  const met = new Set();
  for (const { id } of spaces) {
    const { spec } = await ask("/api/new", { space: id, shape: "rectangle" }), session = await open(spec), { edits, layout } = session, stands = () => JSON.stringify([session.spec.runs.flatMap((r) => r.modules), session.spec.items]), was = stands();
    // Halfway through a unit or a thing that hangs, where there is one: just there, everything laid out anew, nothing wrong.
    for (const wall of layout.walls.keys()) {
      const { ends, whole } = layout.splitting(wall), units = layout.units.flatMap((o) => layout.arms(o)).filter((o) => o.line.wall === wall).map((o) => (o.s0 + o.s1) / 2);
      for (const [kind, things] of Object.entries({ units, hung: layout.thingsAt(layout.walls[wall]).filter((p) => p.hangs).map(({ lo, hi }) => (lo + hi) / 2) })) {
        const s = things.find((at) => at > ends[0] && at < ends[1] && !whole.some(({ lo, hi }) => at > lo && at < hi));
        if (s === undefined) continue;
        met.add(kind);
        assert.equal(await edits.split({ type: "wall", index: wall }, s), null, `${id}, wall ${wall}`);
        assert.deepEqual([mm(session.layout.walls[wall].length), session.errors(), session.spec.edited ?? false], [mm(s), [], false], `${id}, wall ${wall}`);
        await session.undo();
        assert.equal(stands(), was);
      }
    }
    // Beside all of them nothing moves, whatever number its wall has then, and what was said of the arrangement holds.
    const there = stood(session), last = [...session.spec.runs.map((r) => r.wall), ...session.spec.room.openings.map((o) => o.wall)].reduce((a, b) => Math.max(a, b));
    for (const wall of layout.walls.keys()) {
      const { ends, parts, through } = layout.splitting(wall), clear = ends.find((s) => !parts(s) && !through(s));
      if (clear === undefined) continue;
      if (wall < last) met.add("before others");
      session.result.notes = [id];
      assert.equal(await edits.split({ type: "wall", index: wall }, clear), null, id);
      assert.deepEqual([stood(session), session.result.notes], [there, [id]], `${id}, wall ${wall}`);
      for (const ref of layout.refs().filter(({ type }) => type === "module" || type === "item")) assert.ok(session.moved(ref), `${id}, wall ${wall}: ${JSON.stringify(ref)}`);
      await session.undo();
    }
  }
  assert.deepEqual([...met].sort(), ["before others", "hung", "units"]);
  const { spec } = await ask("/api/new", { space: "kitchen", shape: "rectangle", layout: "l" });
  // A wall moved that the arrangement comes out the same for: the units are the ones there were, and are followed.
  const kitchen = await open((await ask("/api/new", { space: "kitchen", shape: "l_shape", layout: "straight" })).spec), { runs } = kitchen.spec, unit = { type: "module", run: 0, index: 0 };
  assert.equal(await kitchen.edits.reshape({ type: "wall", index: 2 }, (lay, { index }) => wallBy(lay.outline, index, -0.1)), null);
  assert.deepEqual([kitchen.spec.runs, kitchen.moved(unit)], [runs, unit]);
  // A wall with units at it goes, of an arranged kitchen; of one put together by hand it does not.
  for (const edited of [false, true]) {
    const session = await open({ ...spec, edited }), wall = session.spec.runs.map((r) => r.wall).find((w) => !session.spec.room.openings.some((o) => o.wall === w)), next = (wall + 1) % 4;
    const why = await session.edits.reshape({ type: "corner", index: wall }, (lay) => cornerTo(lay.outline, wall, lay.outline[next]));
    if (edited) assert.match(why, /the units at it with it/);
    else assert.deepEqual([why, session.layout.walls.length], [null, 3]);
  }
});

test("what is at a wall goes with it, however the wall came to be another", async () => {
  // A vanity and the mirror over it on wall B, a window on wall C.
  const plan = await custom("bathroom", square, [thing("vanity", 3.765, 1.5, 90), thing("wall_mirror", 3.985, 1.5, 90)], [opening("window", 2, 1, 1.2)]);
  const session = await open(plan), { edits } = session, ref = (type, index) => ({ type, index }), at = (i) => { const found = session.layout.atWall(i); return found && [found.line.wall, mm(found.s), mm(found.gap)]; };
  const vanity = at(0), mirror = at(1), panel = Object.assign(Object.create(Panel.prototype), { openings: [], walls: [], made: 0 });
  assert.deepEqual([vanity[0], mirror[0], session.errors()], [1, 1, []]);
  // The wall turned: both turned with it.
  assert.equal(await edits.reshape(ref("corner", 1), (lay, { index }) => cornerTo(lay.outline, index, { x: 4.6, y: 0 })), null);
  assert.deepEqual([at(0)[0], at(1)[0], mm(at(1)[2]), session.errors()], [1, 1, 0, []]);
  assert.equal(session.spec.items[0].angle, session.spec.items[1].angle);
  await session.undo();
  assert.deepEqual([at(0), at(1)], [vanity, mirror]);
  // A corner before it gone, so that its wall is another by number and as it was in place; then the wall is one of the two.
  panel.follow(() => null, session.layout);
  const [a, b, c, d] = panel.walls;
  assert.equal(await edits.split(ref("wall", 0), 2), null);
  panel.follow(session.moved, session.layout);
  assert.deepEqual(panel.walls.toSpliced(1, 1), [a, b, c, d]); // the fields of each wall go with it, one of another number too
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

test("the same room with its straight walls divided elsewhere: nothing in it moves", async () => {
  // Wall C from the right: a window from 1 to 1.6 m, two units from 2.2 to 3.4 m, a corner between them at 2 m.
  const plan = await custom("kitchen", square, [], [opening("window", 2, 1, 0.6)], { runs: [{ wall: 2, modules: [m("drawers", 0.6, 2.2), m("drawers", 0.6, 2.8)] }] }), wall = { type: "wall", index: 2 }, corner = { type: "corner", index: 3 };
  const on = (x) => ({ x, y: 3 });
  for (const [name, how, openings, runs] of [
    ["a corner dragged past the window", ({ outline }) => cornerTo(outline, 3, on(3.4)), [[3, 400]], [[3, 1600, 2200]]],
    ["and between the units", ({ outline }) => cornerTo(outline, 3, on(1.2)), [[2, 1000]], [[2, 2200], [3, 0]]],
    ["how far it is typed", ({ outline }) => cornerReach(outline, 3, -1, 0.6), [[3, 400]], [[3, 1600, 2200]]],
    ["the wall before it made shorter", ({ outline }) => wallLong(outline, 2, 0.6), [[3, 400]], [[3, 1600, 2200]]],
    ["the corner gone", ({ outline }) => cornerGone(outline, 3), [[2, 1000]], [[2, 2200, 2800]]],
  ]) {
    const session = await open(plan), { edits } = session, there = stood(session), places = () => [session.spec.room.openings.map((o) => [o.wall, mm(o.offset)]), session.spec.runs.map((r) => [r.wall, ...r.modules.map(({ at }) => mm(at))])];
    assert.equal(await edits.split(wall, 2), null);
    assert.deepEqual([stood(session), ...places()], [there, [[2, 1000]], [[3, 200, 800]]], name);
    // Not through the window, nor through a unit put there by hand.
    for (const [x, why] of [[2.7, /in the window/], [1.5, /in the drawer/]]) assert.match(await edits.reshape(corner, ({ outline }) => cornerTo(outline, 3, on(x))), why, name);
    assert.equal(await edits.reshape(corner, how), null, name);
    assert.deepEqual([stood(session), ...places()], [there, openings, runs], name);
  }
  // A new corner pulled along its wall is one put there.
  const pulled = await open(plan), was = stood(pulled);
  for (const [x, why] of [[2.7, /in the window/], [1.5, /in the drawer/]]) assert.match(await pulled.edits.split(wall, 2, on(x)), why);
  assert.equal(await pulled.edits.split(wall, 2, on(3.4)), null);
  assert.deepEqual([stood(pulled), pulled.spec.room.openings[0].wall, pulled.spec.runs.map((r) => r.wall)], [was, 3, [3]]);
  // A unit placed freely at the wall is none to put a corner through either.
  const cabinet = await open(await custom("kitchen", square, [], [], { runs: [{ wall: -1, free: true, origin: { x: 0, y: 0 }, angle: 0, modules: [m("corner", 1.2, 0)] }] }));
  assert.match(await cabinet.edits.splitAt({ type: "wall", index: 0 }, [3.2]), /in the blind corner unit/);
  assert.equal(await cabinet.edits.splitAt({ type: "wall", index: 0 }, [2.8]), null);
  // What stands past the end of its wall stays at it, with another wall in line farther on; a wall whose corner is a hair off
  // its line is one all the same.
  for (const [outline, openings, runs, how] of [
    [bumped, [], [{ wall: 0, modules: [m("drawers", 0.6, 2.1)] }], (lay) => split(lay, 6, [2])],
    [points([0, 0], [6.495, 0.001], [13, 0.002], [13, 3], [0, 3]), [opening("window", 0, 5, 1.2)], [], ({ outline }) => cornerTo(outline, 1, { x: 6.505, y: 0.001 })],
  ]) {
    const session = await open(await custom("kitchen", outline, [], openings, { runs })), there = stood(session);
    assert.equal(await session.edits.reshape(null, how), null);
    assert.deepEqual([stood(session), session.spec.runs.map(({ wall }) => wall), session.spec.room.openings.map(({ wall }) => wall)], [there, runs.map(() => 0), openings.map(() => 0)]);
  }
  // What the planner arranged: a corner pulled and brought back to where it was leaves it as it is.
  const session = await open((await ask("/api/new", { space: "bedroom", shape: "rectangle" })).spec), there = stood(session), index = session.layout.walls.findIndex((line) => splitSpot(session.layout, line.wall, line.length / 2) === line.length / 2 && !session.layout.splitting(line.wall).parts(line.length / 2));
  const { origin, dir, length } = session.layout.walls[index];
  assert.equal(await session.edits.split({ type: "wall", index }, length / 2, { x: origin.x + (dir.x * length) / 2, y: origin.y + (dir.y * length) / 2 }), null);
  assert.deepEqual([session.layout.walls.length, stood(session)], [5, there]);
});

test("corners put on a wall by typed distances: just there, several at once, from the corner the plan measures from", async () => {
  const ref = (type, index) => ({ type, index }), session = await open(await custom("bedroom", square, [], [opening("window", 2, 1, 1.2)])), { edits } = session;
  const outline = () => rounded(session.spec.room.outline), was = outline();
  // A chimney breast on the last wall, D, seen from the room: its left corner is the first of the room, its right one the last.
  for (const [corner, breast] of [["left", [[0, 2000], [300, 2000], [300, 1200], [0, 1200]]], ["right", [[0, 1800], [300, 1800], [300, 1000], [0, 1000]]]]) {
    assert.equal(await edits.measureFrom(corner), null);
    assert.equal(await edits.splitAt(ref("wall", 3), [1.2, 2]), null);
    assert.deepEqual(session.picked, ref("wall", 4), `${corner}: the piece between them`);
    assert.equal(await edits.reshape(session.picked, (lay, { index }) => wallBy(lay.outline, index, 0.3)), null);
    assert.deepEqual([outline(), session.errors()], [[...was, ...breast], []], corner);
    const made = outline();
    await session.undo();
    await session.undo();
    assert.deepEqual(outline(), was);
    await session.redo();
    await session.redo();
    assert.deepEqual(outline(), made);
    await session.undo();
    await session.undo();
  }
  // Of four the piece between the first two from where the plan measures; what is in the wall is where it was, in its part.
  for (const [corner, index] of [["right", 3], ["left", 5]]) {
    assert.equal(await edits.measureFrom(corner), null);
    assert.equal(await edits.splitAt(ref("wall", 2), corner === "right" ? [0.2, 0.6, 2.4, 3] : [3.8, 3.4, 1.6, 1]), null);
    assert.deepEqual([outline().slice(3, 7).map(([x]) => x), session.picked, session.spec.room.openings.map((o) => [o.wall, mm(o.offset)])], [[3800, 3400, 1600, 1000], ref("wall", index), [[4, 400]]], corner);
    await session.undo();
  }
  // The window is from 1.8 to 3 m from the left: at its edge, not in it; nor too near an end or one another. Nothing changes.
  for (const [places, why] of [[[2.5], /^2500 mm is in the window, which goes from 1800 to 3000 mm$/], [[0.5, 1.9], /in the window/], [[0.04], /may be from 50 to 3950 mm/], [[4.2], /may be from 50 to 3950 mm/], [[0.5, 0.52], /500 and 520 mm are too close: 50 mm/]]) {
    assert.match(await edits.splitAt(ref("wall", 2), places), why);
    assert.deepEqual(outline(), was);
  }
  assert.equal(await edits.splitAt(ref("wall", 2), [1.8]), null);
  assert.deepEqual([outline()[3], session.picked, session.spec.room.openings.map((o) => [o.wall, mm(o.offset)])], [[1800, 3000], ref("corner", 3), [[2, 1000]]]);
  const round = await open(await custom("bedroom", Array.from({ length: 23 }, (_, i) => ({ x: 3 * Math.cos((2 * Math.PI * i) / 23), y: 3 * Math.sin((2 * Math.PI * i) / 23) }))));
  assert.match(await round.edits.splitAt(ref("wall", 22), [0.3, 0.6]), /24 corners at most/);
  assert.equal(await round.edits.splitAt(ref("wall", 22), [0.3]), null);
  assert.match(await round.edits.splitAt(ref("wall", 0), [0.3]), /24 corners at most/);
});

test("the pointer puts a corner where it was shown, by the grid, and changes nothing where it leaves all as it was", async (t) => {
  const { press, send } = pointers(t), door = opening("door", 0, 0.25, 0.8), wide = points([0, 0], [4.1, 0], [4.1, 3], [0, 3]);
  const session = await open(await custom("bedroom", wide, [], [door])), { edits } = session, outline = () => rounded(session.layout.outline);
  let step = 0, told = null, selected = null;
  const view = { kept: new Set(), planPoint: (x, y) => ({ x: x / 1000, y: y / 1000 }), metresPerPixel: () => 0.001, cornerUnder: PlanView.prototype.cornerUnder, preview(p) { this.shown = p; }, clearPreview() { this.preview(null); } };
  const hands = new Hands({ session, edits, still: () => false, select: (ref) => { selected = ref; }, dragFeedback() {}, toast: assert.fail, tell: (done) => (told = done), gridStep: (loose) => (loose ? 0 : step) });
  const spot = (x, y, loose = false) => hands.cornerSpot({ x: x / 1000, y: y / 1000 }, 0.03, loose), begin = (ref, x, y) => hands.press(press(x, y), view, ref, { x: x / 1000, y: y / 1000 });
  const drag = async (ref, from, all, keys) => {
    begin(ref, ...from);
    for (const to of all) send("pointermove", ...to, keys);
    send("pointerup", ...all.at(-1), keys);
    await told;
    return outline();
  };
  const quiet = async () => { for (let i = 0; i < 2; i++) { await session.settled(); await new Promise((done) => { setTimeout(done); }); } }; // what waited, then what it asked
  // Where a corner is offered: beside the door, with a grid at the nearest line of it that is free, with Alt anywhere.
  for (const [name, by, x, y, loose, at] of [
    ["in the door: at its edge", 0, 700, 10, false, [1050, 0]], ["on a wall, to the millimetre", 0, 400.4, 2990, false, [400, 3000]],
    ["by the grid: not at the corner on it, at the next line", 1, 400, 3000, false, [1000, 3000]], ["by the grid, past the door", 1, 600, 0, false, [2000, 0]], ["let go of the grid", 1, 400, 3000, true, [400, 3000]],
    ["on a wall no line of the grid crosses", 5, 400, 3000, false, null], ["far from every wall", 0, 2000, 1500, false, null],
  ]) {
    step = by;
    const there = spot(x, y, loose);
    assert.deepEqual(there && rounded([there.at])[0], at, name);
  }
  // Pulled from there by a pointer beside it: as far as the pointer went.
  step = 0;
  assert.deepEqual(await drag(spot(700, 10).ref, [700, 10], [[700, -90]]), [[0, 0], [1050, -100], [4100, 0], [4100, 3000], [0, 3000]]);
  await session.undo();
  // Pressed twice before the plan has it: the corner that is there by then is the one taken.
  const { ref } = spot(4100, 1500);
  for (let i = 0; i < 2; i++) { begin(ref, 4100, 1500); send("pointerup", 4100, 1500); }
  await quiet();
  assert.deepEqual([outline(), selected], [[[0, 0], [4100, 0], [4100, 1500], [4100, 3000], [0, 3000]], { type: "corner", index: 2 }]);
  await session.undo();
  // What was in its way moved meanwhile: by the grid still, past where the door is then; no place at all: the wall itself.
  step = 0.1;
  const { ref: offered } = spot(1900, 0), moved = edits.opening({ type: "opening", index: 0 }, (o) => { o.offset = 1.15; });
  begin(offered, 1900, 0);
  send("pointerup", 1900, 0);
  await moved;
  await quiet();
  assert.deepEqual([mm(session.spec.room.openings[0].offset), outline()[1]], [1150, [2000, 0]]);
  await session.undo();
  await session.undo();
  // Its wall moved meanwhile, another nearer to where it was: the corner goes on its own.
  step = 0;
  const { ref: near } = spot(1900, 0), out = edits.reshape({ type: "wall", index: 0 }, (lay, { index }) => wallBy(lay.outline, index, -2));
  begin({ ...near, at: { x: 1.9, y: 0 } }, 1900, 0);
  send("pointerup", 1900, 0);
  await out;
  await quiet();
  assert.deepEqual(outline().slice(0, 3), [[0, -2000], [1900, -2000], [4100, -2000]]);
  await session.undo();
  await session.undo();
  // Its wall pulled out at the middle meanwhile: the corner goes on the half that was pressed.
  const half = spot(3000, 3000).ref, pulled = edits.split({ type: "wall", index: 2 }, 2.05, { x: 2.05, y: 4 });
  begin(half, 3000, 3000);
  send("pointerup", 3000, 3000);
  await pulled;
  await quiet();
  assert.deepEqual([outline().length, outline()[4], outline()[3][0] > 2050 && outline()[3][0] < 4100], [6, [2050, 4000], true]);
  await session.undo();
  await session.undo();
  step = 5;
  begin({ ...ref, at: { x: 4.1, y: 1.5 } }, 4100, 1500);
  send("pointerup", 4100, 1500);
  assert.deepEqual([outline().length, selected], [4, { type: "wall", index: 1 }]);
  step = 0;
  // Shift: along the wall the corner is nearer to as it is pressed, however it goes on, until Shift is pressed again.
  const corner1 = { type: "corner", index: 1 };
  assert.deepEqual((await drag(corner1, [4100, 0], [[3800, 10], [3800, 900]], { shiftKey: true }))[1], [3800, 0]);
  await session.undo();
  const shift = () => window.dispatchEvent(Object.assign(new Event("keydown"), { key: "Shift" }));
  for (const [again, at] of [[false, [4000, 0]], [true, [4100, 900]]]) {
    begin(corner1, 4100, 0);
    send("pointermove", 3800, 10);
    shift();
    send("pointermove", 4090, 900, { shiftKey: true });
    if (again) shift();
    send("pointermove", 4000, 900, { shiftKey: true });
    send("pointerup", 4000, 900, { shiftKey: true });
    await told;
    assert.deepEqual(outline()[1], at);
    await session.undo();
  }
  // A wall along itself, and either by less than half a step of the grid: nothing to take back, a ready room no other.
  const ready = await open((await ask("/api/new", { space: "bedroom", shape: "rectangle" })).spec), [, corner] = ready.layout.outline.map(({ x, y }) => [x * 1000, y * 1000]), had = ready.history.length;
  Object.assign(hands.app, { session: ready, edits: ready.edits });
  step = 0.1;
  await drag({ type: "wall", index: 1 }, [corner[0], 1000], [[corner[0], 1400]]);
  await drag({ type: "wall", index: 1 }, [corner[0], 1000], [[corner[0] - 30, 1000]]);
  await drag({ type: "corner", index: 1 }, corner, [[corner[0] - 30, 20]]);
  assert.equal(await ready.edits.step({ type: "wall", index: 1 }, { x: 0, y: 0.05 }, () => 0, null, step), null);
  assert.deepEqual([ready.history.length, ready.spec.room.shape], [had, "rectangle"]);
  // What turns is shown: a wall pulled out at its middle, not the square corners of a piece of it moved in.
  const angles = (lay, made) => changed(lay, made).drawing.labels.map(({ text }) => text).filter((text) => text.endsWith("°")), even = await open(await custom("bedroom", square));
  assert.deepEqual(angles(even.layout, split(even.layout, 0, [2], { x: 2, y: 2 })), ["45°", "270°", "45°"]);
  assert.equal(await even.edits.splitAt({ type: "wall", index: 0 }, [1, 2]), null);
  assert.deepEqual(angles(even.layout, wallBy(even.layout.outline, 1, 0.3)), []);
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
