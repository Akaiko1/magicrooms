// The outline of a room changed by hand: its corners, counter-clockwise, the wall of a number from the corner of that number
// to the next. Each change here gives the outline there would be, {outline, corners, walls}: where each corner and each wall
// there was is in it, -1 for one that is gone. What the plan has at the walls the server takes along (plan.Refit).
import { angleOf, at, degrees, direction, dot, edges, frame, local, radians, refused, segmentsMeet, spanOf } from "./edit.js";
import { mm } from "./dom.js";

const EPS = 1e-6;
const STRAIGHT = Math.sin(radians(10)); // two walls that turn less at their corner go straight on there, for a wall moved off their line
const LEVEL = 0.05; // degrees off 180 a corner's walls are still one line, as its angle is shown

const minus = (a, b) => ({ x: a.x - b.x, y: a.y - b.y }), plus = (a, b, k = 1) => ({ x: a.x + b.x * k, y: a.y + b.y * k });
const cross = (a, b) => a.x * b.y - a.y * b.x, far = (a, b) => Math.hypot(a.x - b.x, a.y - b.y);
const unit = (v) => { const length = Math.hypot(v.x, v.y); return { x: v.x / length, y: v.y / length }; };
const round = (i, n) => ((i % n) + n) % n;
const exact = (v) => Math.round(v * 1e9) / 1e9; // a corner is kept without the noise of its working out
const lineOf = ([a, b]) => ({ ...frame(a, unit(minus(b, a))), length: far(a, b) });

// wallOf is a wall of an outline as a line (origin, dir, normal into the room, length).
export function wallOf(outline, i) { return lineOf([outline[i], outline[round(i + 1, outline.length)]]); }

// letter is what a wall is called (plan.WallName), cornerName what the corner it starts at is: by the two walls it is of.
export const letter = (wall) => String.fromCharCode(65 + wall);
export function cornerName(k, n) { return letter(round(k - 1, n)) + letter(k); }

// angleAt is the angle inside the room at a corner, degrees, over 180 where the room goes round it (plan.CornerAngle).
export function angleAt(outline, k) {
  const n = outline.length, next = minus(outline[round(k + 1, n)], outline[k]), prev = minus(outline[round(k - 1, n)], outline[k]);
  return (degrees(Math.atan2(cross(next, prev), dot(next, prev))) + 360) % 360;
}

// acrossAt is how far apart the two corners either side of a corner are: with the two walls there, what a tape measures of
// a corner that is not square.
export function acrossAt(outline, k) { const n = outline.length; return far(outline[round(k - 1, n)], outline[round(k + 1, n)]); }

// made is an outline of parts ({at: a corner, corner: the one it was, wall: the wall there was that starts there}, null for
// a new one), the corner 0 there was first. A wall of no length goes, its two corners one; of a room pushed flat onto one
// point nothing is left.
function made(parts, n) {
  const kept = parts.filter(({ at }, i) => far(at, parts[round(i + 1, parts.length)].at) > EPS), gone = new Map();
  parts.forEach(({ corner }, i) => {
    if (corner == null || !kept.length || kept.includes(parts[i])) return;
    for (let j = i; ; j++) { const next = parts[round(j, parts.length)]; if (kept.includes(next)) { gone.set(corner, next); break; } }
  });
  const first = Math.max(0, kept.findIndex(({ corner }) => corner === 0)), ring = [...kept.slice(first), ...kept.slice(0, first)];
  const old = Array.from({ length: n }, (_, k) => k);
  return { outline: ring.map(({ at }) => ({ x: exact(at.x), y: exact(at.y) })), corners: old.map((k) => ring.findIndex((part) => part.corner === k || part === gone.get(k))), walls: old.map((k) => ring.findIndex(({ wall }) => wall === k)) };
}
const asParts = (outline) => outline.map((at, k) => ({ at, corner: k, wall: k }));

// same is an outline as it is.
export function same(outline) { return made(asParts(outline), outline.length); }

// cornerTo is a corner somewhere else, the others where they are.
export function cornerTo(outline, k, at) { return made(asParts(outline).map((part) => (part.corner === k ? { ...part, at } : part)), outline.length); }

// wallBy is a wall moved so far into the room, in line with where it was: the walls either side of it grow or shrink the way
// they go. Where one goes straight on from it, it stays, and a wall comes between them.
export function wallBy(outline, i, by) {
  const n = outline.length, j = round(i + 1, n), { dir, normal } = wallOf(outline, i), before = wallOf(outline, round(i - 1, n)).dir, after = wallOf(outline, j).dir;
  const slid = (corner, way) => (Math.abs(cross(way, dir)) < STRAIGHT ? null : plus(corner, way, by / dot(way, normal)));
  const a = slid(outline[i], before), b = slid(outline[j], after), over = (corner) => plus(corner, normal, by);
  const starts = a ? [{ at: a, corner: i, wall: i }] : [{ at: outline[i], corner: i, wall: null }, { at: over(outline[i]), corner: null, wall: i }];
  const ends = b ? [{ at: b, corner: j, wall: j }] : [{ at: over(outline[j]), corner: null, wall: null }, { at: outline[j], corner: j, wall: j }];
  const others = Array.from({ length: n - 2 }, (_, k) => round(i + 2 + k, n)).map((k) => ({ at: outline[k], corner: k, wall: k }));
  return made([...starts, ...ends, ...others], n);
}

// wallLong is a wall of another length, its start where it is: the wall after it goes along as it is turned, so that the
// corners keep their angles; where that one cannot, only the corner between them moves.
export function wallLong(outline, i, length) {
  const n = outline.length, j = round(i + 1, n), k = round(i + 2, n), { origin, dir } = wallOf(outline, i), end = plus(origin, dir, length);
  const after = wallOf(outline, j), last = wallOf(outline, k), parts = asParts(outline);
  parts[j].at = end;
  const turns = cross(after.dir, last.dir);
  if (Math.abs(cross(dir, after.dir)) >= STRAIGHT && Math.abs(turns) >= STRAIGHT) parts[k].at = plus(end, after.dir, cross(minus(last.origin, end), last.dir) / turns);
  return made(parts, n);
}

// cornerTurned is a corner of another angle: the wall that starts there turns round it, as long as it is, and with it the
// corner at its other end. cornerAcross is it by how far apart the corners either side of it are.
export function cornerTurned(outline, k, angle) {
  const n = outline.length, at = outline[k], next = round(k + 1, n), way = direction(angleOf(minus(outline[round(k - 1, n)], at)) - angle);
  return cornerTo(outline, next, plus(at, way, far(at, outline[next])));
}
export function acrossRange(outline, k) {
  const n = outline.length, one = far(outline[k], outline[round(k - 1, n)]), other = far(outline[k], outline[round(k + 1, n)]);
  return [Math.abs(one - other), one + other];
}
export function cornerAcross(outline, k, across) {
  const n = outline.length, one = far(outline[k], outline[round(k - 1, n)]), other = far(outline[k], outline[round(k + 1, n)]);
  const angle = degrees(Math.acos(Math.min(1, Math.max(-1, (one * one + other * other - across * across) / (2 * one * other)))));
  return cornerTurned(outline, k, angleAt(outline, k) > 180 ? 360 - angle : angle);
}

// cornerReach is a corner so far from the one before it (side -1) or after it (1): it alone moves. Where its walls go
// straight on it goes along them, else it stays as far from the other corner as it is, so that the last corner of a room
// closes on two lengths. reachRange is how far that may be. level says whether its walls go straight on.
export function level(outline, k) { return Math.abs(angleAt(outline, k) - 180) < LEVEL; }
export function reachRange(outline, k, side) {
  const apart = acrossAt(outline, k), kept = far(outline[k], outline[round(k - side, outline.length)]);
  return level(outline, k) ? [0, apart] : [Math.abs(apart - kept), apart + kept];
}
export function cornerReach(outline, k, side, length) {
  const n = outline.length, at = outline[k], one = outline[round(k + side, n)], other = outline[round(k - side, n)], apart = far(one, other), kept = far(at, other);
  const way = unit(minus(other, one));
  if (level(outline, k)) return cornerTo(outline, k, plus(one, way, length));
  const along = (length * length - kept * kept + apart * apart) / (2 * apart), off = Math.sqrt(Math.max(0, length * length - along * along));
  return cornerTo(outline, k, plus(plus(one, way, along), { x: -way.y, y: way.x }, off * Math.sign(cross(way, minus(at, one)))));
}

// cornerAdded is an outline with one more corner, so far along a wall, which is two walls then: the first of them its own.
// cornerGone is one with a corner less: the walls either side of it are one, for both.
export function cornerAdded(outline, i, s) {
  const { origin, dir } = wallOf(outline, i), parts = asParts(outline);
  parts.splice(i + 1, 0, { at: plus(origin, dir, s), corner: null, wall: null });
  return made(parts, outline.length);
}
export function cornerGone(outline, k) {
  const n = outline.length, left = made(asParts(outline).filter(({ corner }) => corner !== k), n);
  left.walls[k] = left.walls[round(k - 1, n)];
  return left;
}

// divide gives a plan the walls it has once a wall is two (cornerAdded): what is at it past the corner is at the second.
export function divide(spec, wall, s) {
  const past = (from) => from >= s - EPS, on = (from) => exact(Math.max(0, from - s));
  for (const o of spec.room.openings) {
    if (o.wall === wall && past(o.offset)) Object.assign(o, { wall: wall + 1, offset: on(o.offset) });
    else if (o.wall > wall) o.wall++;
  }
  for (const run of [...spec.runs]) {
    if (run.wall > wall) run.wall++;
    if (run.wall !== wall) continue;
    const second = run.modules.filter((module) => past(module.at));
    for (const module of second) module.at = on(module.at);
    if (second.length === run.modules.length) run.wall++;
    else if (second.length) {
      run.modules = run.modules.filter((module) => !second.includes(module));
      spec.runs.push({ ...run, wall: wall + 1, modules: second });
    }
  }
}

// split is a wall of a plan made two at a place along it (cornerAdded), the corner there pulled to a point, where one is
// given (to): with the room as it is once divided (was) and where the walls it has then go (to), as the server is to have it
// (Layout.refits). Pulled onto another corner there is no more of it than before (merged).
export function split(lay, wall, s, to = null) {
  const added = cornerAdded(lay.outline, wall, s), pulled = to ? cornerTo(added.outline, wall + 1, to) : same(added.outline);
  const was = { ...structuredClone(lay.spec.room), shape: lay.free.id, sizes: {}, outline: added.outline }, on = (list, next) => list.map((i) => next[i]);
  divide({ room: was, runs: [] }, wall, s);
  return { outline: pulled.outline, corners: on(added.corners, pulled.corners), walls: on(added.walls, pulled.walls), was, to: pulled.walls, merged: pulled.outline.length < added.outline.length };
}

// wrong is why the planner does not take an outline, null for one it does; free is what one may be (rooms.yaml; plan's
// checkCorners, and that no walls run into one another).
export function wrong(outline, free) {
  const n = outline.length, [fewest, most] = free.corners;
  if (n < fewest) return `A room has ${fewest} corners at least`;
  if (n > most) return `A room has ${most} corners at most`;
  for (const axis of [{ x: 1, y: 0 }, { x: 0, y: 1 }]) {
    const [lo, hi] = spanOf(outline, (p) => dot(p, axis));
    if (hi - lo > free.across + EPS) return `The room would be ${mm(hi - lo)} mm across: ${mm(free.across)} at most`;
  }
  const walls = edges(outline);
  for (const [i, [a, b]] of walls.entries()) {
    if (far(a, b) < free.wall - EPS) return `Wall ${letter(i)} would be ${mm(far(a, b))} mm: ${mm(free.wall)} at least`;
  }
  for (const [i, [a, b]] of walls.entries()) {
    const other = walls.findIndex(([c, d], j) => j < i && i - j > 1 && i - j < n - 1 && segmentsMeet(a, b, c, d));
    if (other >= 0) return `Wall ${letter(i)} would run into wall ${letter(other)}`;
  }
  for (const k of outline.keys()) {
    const angle = angleAt(outline, k);
    if (angle < free.angle - EPS || angle > 360 - free.angle + EPS) return `Corner ${cornerName(k, n)} would be too sharp: ${free.angle}° at least`;
  }
  return walls.reduce((area, [p, q]) => area + cross(p, q), 0) > 0 ? null : "The walls would run into one another";
}

// hindered is why a plan (its layout, lay) cannot have an outline changed so, null where it can: it is none the planner
// takes, or a wall there would not hold what is in it, side by side, or stands at it (plan.Refit), which is marked.
export function hindered(lay, { outline, walls: now, was = lay.spec.room, to: walls = now, merged = false }) {
  const why = merged ? "There is a corner there already" : wrong(outline, lay.free);
  if (why) return refused(why);
  const lines = edges(outline).map(([a, b]) => far(a, b)), { openings } = was;
  for (const [index, o] of openings.entries()) {
    const ref = { type: "opening", index }, name = lay.name(ref).toLowerCase(), wall = walls[o.wall];
    if (wall < 0) return refused(`${lay.name({ type: "wall", index: o.wall })} would go, and the ${name} with it: move that first`, [ref]);
    if (o.width > lines[wall] + EPS) return refused(`Wall ${letter(wall)} would be ${mm(lines[wall])} mm, too short for its ${name}`, [ref]);
  }
  for (const [wall, length] of lines.entries()) {
    // In each wall it was in, what shares a stretch of it goes as one.
    const takes = walls.reduce((sum, to, from) => (to === wall ? sum + lay.taken(openings.filter((o) => o.wall === from)) : sum), 0);
    if (takes > length + EPS) return refused(`Wall ${letter(wall)} would be ${mm(length)} mm, too short for what is in it: ${mm(takes)} mm side by side`, openings.flatMap((o, index) => (walls[o.wall] === wall ? [{ type: "opening", index }] : [])));
  }
  const lost = lay.units.filter((o) => o.line.wall >= 0 && now[o.line.wall] < 0);
  return lost.length ? refused(`Wall ${lost[0].line.name} would go, and the units at it with it: move them first`, lost.map(({ run, index }) => ({ type: "module", run, index }))) : null;
}

// changed is what a view draws of an outline a plan would have (made: a change here): the walls that are not as they were,
// each where it would stand with its length, and whether it can be ({drawing, ok, why, blockers}).
export function changed(lay, made) {
  const not = hindered(lay, made), walls = changedWalls(made.outline, lay.outline).map((i) => wallOf(made.outline, i));
  const labels = walls.map((line) => ({ at: at(line, line.length / 2), out: line.normal, text: String(mm(line.length)) }));
  return { ok: true, why: "", blockers: [], ...not, drawing: { ok: !not, moves: [], shapes: walls.map((line) => lay.wallShape(null, line)), labels, labelZ: 0 } };
}

// cornerIn is where a corner dragged to a point goes: within the magnet, where it makes a right angle with the wall the other
// side of a neighbour or goes straight on from it, or stands level with the neighbour or upright over it; both neighbours'
// at once where they meet there, else on the grid along that line, from the neighbour (cell: a length on the grid), else on
// the room's grid.
export function cornerIn(outline, k, point, magnet, cell) {
  const n = outline.length, ways = [-1, 1].map((side) => {
    const from = outline[round(k + side, n)], other = unit(minus(from, outline[round(k + 2 * side, n)]));
    return [other, { x: -other.y, y: other.x }, { x: 1, y: 0 }, { x: 0, y: 1 }].map((dir) => frame(from, dir));
  });
  const near = (points) => points.map((at) => ({ at, off: far(at, point) })).filter(({ off }) => off <= magnet).sort((a, b) => a.off - b.off)[0]?.at;
  const [before, after] = ways, meets = before.flatMap((one) => after.flatMap((other) => {
    const turns = cross(one.dir, other.dir);
    return Math.abs(turns) < STRAIGHT ? [] : [plus(one.origin, one.dir, cross(minus(other.origin, one.origin), other.dir) / turns)];
  }));
  const on = near(meets) || near([...before, ...after].map((line) => plus(line.origin, line.dir, cell(local(line, point).s))));
  return on || { x: cell(point.x), y: cell(point.y) };
}

// wallIn is how far into the room a wall dragged so far goes: within the magnet in line with a corner of the room, else on
// the grid from where it is.
export function wallIn(outline, i, by, magnet, cell) {
  const line = wallOf(outline, i), n = outline.length;
  const levels = outline.flatMap((p, k) => (k === i || k === round(i + 1, n) ? [] : [local(line, p).t])).filter((t) => Math.abs(t) > EPS && Math.abs(t - by) <= magnet);
  return levels.sort((a, b) => Math.abs(a - by) - Math.abs(b - by))[0] ?? cell(by);
}

// changedWalls are the walls of an outline that are not as they were in another, by their numbers in it: their lengths are
// what a change shows.
export function changedWalls(outline, was) {
  const had = edges(was);
  return edges(outline).flatMap(([a, b], i) => (had.some(([c, d]) => far(a, c) < EPS && far(b, d) < EPS) ? [] : [i]));
}
