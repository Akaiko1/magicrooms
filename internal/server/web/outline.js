// The outline of a room changed by hand: its corners, counter-clockwise, the wall of a number from the corner of that number
// to the next. Each change here gives the outline there would be, {outline, corners, walls}: where each corner and each wall
// there was is in it, -1 for one that is gone. What the plan has at the walls the server takes along (plan.Refit).
import { EPS, MM, alike, angleOf, at, cornerName, degrees, direction, dot, edges, frame, letter, local, nano, radians, refused, segmentsMeet, spanOf } from "./edit.js";
import { mm } from "./dom.js";

const STRAIGHT = Math.sin(radians(10)); // two walls that turn less at their corner go straight on there, for a wall moved off their line
const LEVEL = 0.05; // degrees off 180 a corner's walls are still one line, as its angle is shown, and off what it was it is the same
const X = frame({ x: 0, y: 0 }, { x: 1, y: 0 }), Y = frame({ x: 0, y: 0 }, { x: 0, y: 1 }); // the plan's axes, from its zero

const minus = (a, b) => ({ x: a.x - b.x, y: a.y - b.y }), plus = (a, b, k = 1) => ({ x: a.x + b.x * k, y: a.y + b.y * k });
const cross = (a, b) => a.x * b.y - a.y * b.x, far = (a, b) => Math.hypot(a.x - b.x, a.y - b.y);
const unit = (v) => { const length = Math.hypot(v.x, v.y); return { x: v.x / length, y: v.y / length }; };
const round = (i, n) => ((i % n) + n) % n;
const lineOf = ([a, b]) => ({ ...frame(a, unit(minus(b, a))), length: far(a, b) });

// wallOf is a wall of an outline as a line (origin, dir, normal into the room, length).
function wallOf(outline, i) { return lineOf([outline[i], outline[round(i + 1, outline.length)]]); }

// wallNear is the wall nearest to a point of the plan, and how far off it is ({line, off}).
export function wallNear(walls, point) {
  const all = walls.map((line) => { const { s, t } = local(line, point); return { line, off: Math.hypot(Math.max(-s, 0, s - line.length), t) }; });
  return all.reduce((best, one) => (one.off < best.off ? one : best));
}

// angleAt is the angle inside the room at a corner, degrees, over 180 where the room goes round it (plan.CornerAngle).
export function angleAt(outline, k) {
  const n = outline.length, next = minus(outline[round(k + 1, n)], outline[k]), prev = minus(outline[round(k - 1, n)], outline[k]);
  return (degrees(Math.atan2(cross(next, prev), dot(next, prev))) + 360) % 360;
}

// shownAngle is that angle as it is shown: to a tenth of a degree.
export const shownAngle = (outline, k) => Math.round(angleAt(outline, k) * 10) / 10;

// acrossAt is how far apart the two corners either side of a corner are: with the two walls there, what a tape measures of
// a corner that is not square.
export function acrossAt(outline, k) { const n = outline.length; return far(outline[round(k - 1, n)], outline[round(k + 1, n)]); }

// made is an outline of parts ({at: a corner, corner: the one it was, wall: the wall there was that starts there, null for
// a new one; step: a wall between two that went straight on, wallBy}), the corner 0 there was first. A wall of no length goes,
// its two corners one; of a room pushed flat onto one point nothing is left.
function made(parts, n) {
  const kept = parts.filter(({ at }, i) => far(at, parts[round(i + 1, parts.length)].at) > EPS), gone = new Map();
  parts.forEach(({ corner }, i) => {
    if (corner == null || !kept.length || kept.includes(parts[i])) return;
    for (let j = i; ; j++) { const next = parts[round(j, parts.length)]; if (kept.includes(next)) { gone.set(corner, next); break; } }
  });
  const first = Math.max(0, kept.findIndex(({ corner }) => corner === 0)), ring = [...kept.slice(first), ...kept.slice(0, first)];
  const old = Array.from({ length: n }, (_, k) => k);
  return { outline: ring.map(({ at }) => ({ x: nano(at.x), y: nano(at.y) })), corners: old.map((k) => ring.findIndex((part) => part.corner === k || part === gone.get(k))), walls: old.map((k) => ring.findIndex(({ wall }) => wall === k)),
    steps: ring.flatMap(({ step }, i) => (step ? [i] : [])) };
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
  const starts = a ? [{ at: a, corner: i, wall: i }] : [{ at: outline[i], corner: i, wall: null, step: true }, { at: over(outline[i]), corner: null, wall: i }];
  const ends = b ? [{ at: b, corner: j, wall: j }] : [{ at: over(outline[j]), corner: null, wall: null, step: true }, { at: outline[j], corner: j, wall: j }];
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

// ---- The grid --------------------------------------------------------------------------------------------------
//
// The lines of the grid are whole steps (metres) from the plan's zero. onGrid is how far along a line (a wall, the way a
// wall goes, an axis) a place on it goes: to the nearest of them that crosses the line, where the line runs along the
// grid, else to a whole number of steps from the line's start; with no grid (step 0) to a whole millimetre from there.
// nextOn is the next such place a way (1 or -1) from one.
const past = ({ origin, dir }) => (Math.abs(dir.y) < EPS ? origin.x * dir.x : Math.abs(dir.x) < EPS ? origin.y * dir.y : 0);
export function onGrid(line, s, step) {
  const from = step ? past(line) : 0, cell = step || MM; // with no grid by whole millimetres, as lengths are typed
  return nano(Math.round((from + s) / cell) * cell - from);
}
function nextOn(line, s, step, way) {
  const from = past(line), cells = (from + s) / step;
  return nano((way > 0 ? Math.floor(cells + EPS) + 1 : Math.ceil(cells - EPS) - 1) * step - from);
}

// cornerAt is where a corner put at a point goes: there, or to the nearest crossing of the grid; with a side (-1: the wall
// before it, 1: the one after it) on the line of that wall. sideNear is the side whose wall's line is the nearer to a point.
// wallAt is how far into the room a wall taken so far goes.
const lineTo = (outline, k, side) => lineOf([outline[round(k + side, outline.length)], outline[k]]);
export function cornerAt(outline, k, point, step, side = 0) {
  if (!side) return { x: onGrid(X, point.x, step), y: onGrid(Y, point.y, step) };
  const line = lineTo(outline, k, side);
  return at(line, onGrid(line, local(line, point).s, step));
}
export function sideNear(outline, k, point) {
  const [before, after] = [-1, 1].map((side) => Math.abs(local(lineTo(outline, k, side), point).t));
  return before <= after ? -1 : 1;
}
const inward = (outline, i) => { const { origin, normal } = wallOf(outline, i); return frame(origin, normal); };
export function wallAt(outline, i, by, step) { return onGrid(inward(outline, i), by, step); }

// cornerNext and wallNext are where an arrow key takes them on the grid: to its next line that way (ways: -1, 0 or 1 along x
// and y; way: 1 into the room).
export function cornerNext(outline, k, ways, step) {
  const { x, y } = outline[k];
  return { x: ways.x ? nextOn(X, x, step, ways.x) : x, y: ways.y ? nextOn(Y, y, step, ways.y) : y };
}
export function wallNext(outline, i, way, step) { return way ? nextOn(inward(outline, i), 0, step, way) : 0; }

// placeRange is where along x or y (axis) a corner may be, the others where they are: the room no farther across than it
// may be (free).
export function placeRange(outline, k, axis, free) {
  const [lo, hi] = spanOf(outline.filter((_, i) => i !== k), (p) => p[axis]);
  return [hi - free.across, lo + free.across];
}

// splitSpot is where a wall takes one more corner, as far along it: the nearest to a wanted place that is through nothing the
// wall has whole (Layout.splitting) and as far from its ends as a wall is long at least, with a grid (step) at a line of it;
// null where it takes none.
export function splitSpot(lay, index, wanted, step = 0) {
  const { ends, whole, through } = lay.splitting(index), line = lay.walls[index], clear = (s) => s >= ends[0] - EPS && s <= ends[1] + EPS && !through(s);
  const by = (s) => (step ? [onGrid(line, s, step), nextOn(line, s, step, -1), nextOn(line, s, step, 1)] : [s]);
  return [wanted, ...ends, ...whole.flatMap(({ lo, hi }) => [lo, hi])].flatMap(by).filter(clear).sort((a, b) => Math.abs(a - wanted) - Math.abs(b - wanted))[0] ?? null;
}

// inside is why a wall takes no corner at a place along it that is in what it has whole (refused, with that), null for one
// that is in nothing. The distances named are from the corner the plan measures from (measured).
const measured = (lay, index) => { const line = lay.walls[index], from = (s) => lay.near(line, s, s); return { from, stretch: (lo, hi) => [from(lo), from(hi)].sort((a, b) => a - b) }; };
function inside(lay, index, s) {
  const thing = lay.splitting(index).through(s), { from, stretch } = measured(lay, index);
  return thing ? refused(`${mm(from(s))} mm is in the ${lay.name(thing.ref).toLowerCase()}, which goes from ${stretch(thing.lo, thing.hi).map(mm).join(" to ")} mm`, [thing.ref]) : null;
}

// splitStop is why a wall takes no corner at one of some places along it, just there (refused), null where it takes them all.
function splitStop(lay, index, places) {
  const { ends } = lay.splitting(index), line = lay.walls[index], least = lay.free.wall, { from, stretch } = measured(lay, index);
  for (const s of places) {
    if (ends[0] > ends[1] + EPS) return refused(`Wall ${line.name} is too short for one more corner: each part of it is ${mm(least)} mm at least`);
    if (s < ends[0] - EPS || s > ends[1] + EPS) {
      const [lo, hi] = stretch(...ends);
      return refused(`${mm(from(s))} mm: a corner on wall ${line.name} may be from ${Math.ceil(lo / MM - EPS)} to ${Math.floor(hi / MM + EPS)} mm`);
    }
    const whole = inside(lay, index, s);
    if (whole) return whole;
  }
  const all = [...places].sort((a, b) => a - b), close = all.findIndex((s, i) => i > 0 && s - all[i - 1] < least - EPS);
  return close < 0 ? null : refused(`Corners at ${stretch(all[close - 1], all[close]).map(mm).join(" and ")} mm are too close: ${mm(least)} mm apart at least`);
}

// split is a wall of a plan with a corner at each of some places along it (cornerAdded), the first of them pulled to a point,
// where one is given (to): with the outline as it is once divided, before that (divided), and where its walls go then (to).
// Pulled onto another corner there is no more of it than before (merged). stop is why the wall takes none at one of the
// places (splitStop): the outline is as it was then. Each place is taken from the wall's end back, so that the first of the
// walls keeps its number.
export function split(lay, wall, places, to = null) {
  const stop = splitStop(lay, wall, places), on = (list, next) => list.map((i) => next[i]);
  let made = same(lay.outline);
  if (stop) return { ...made, stop };
  for (const s of [...places].sort((a, b) => b - a)) {
    const more = cornerAdded(made.outline, wall, s);
    made = { outline: more.outline, corners: on(made.corners, more.corners), walls: on(made.walls, more.walls) };
  }
  const { outline, corners, walls, steps } = to ? cornerTo(made.outline, wall + 1, to) : same(made.outline);
  return { outline, corners: on(made.corners, corners), walls: on(made.walls, walls), steps, divided: made.outline, to: walls, merged: outline.length < made.outline.length };
}

// ---- What is at the walls ----------------------------------------------------------------------------------------
//
// A room is the same one wherever its straight walls are divided: a corner put on one, moved along it or gone moves nothing,
// what is at the walls is where it was, each thing at the wall that is there now. sameRoom says whether two outlines are one
// room so: without the corners their walls go straight on at (bare), wherever each starts.
const linesOf = (outline) => edges(outline).map(lineOf);
function bare(outline) {
  const n = outline.length;
  return outline.filter((p, k) => {
    const line = lineOf([outline[round(k - 1, n)], outline[round(k + 1, n)]]), { s, t } = local(line, p);
    return !(Math.abs(t) < EPS && s > 0 && s < line.length);
  });
}
function sameRoom(one, other) {
  const [a, b] = [one, other].map(bare);
  return a.some((_, i) => alike([...a.slice(i), ...a.slice(0, i)], b));
}

// rehang has what is at the walls of a plan (lines: were) at those of the same room divided otherwise (are), where it is: an
// opening by its middle, a unit by where it starts. The units of a row that are at several walls then are a row at each.
export function rehang({ room, runs }, were, are) {
  // heirs are the walls there are now along each there was, a stretch of it at least: not one in line with it farther on. A
  // corner of a straight wall may be a hair off its line (bare), and a millimetre from it there is no other wall.
  const heirs = were.map((was) => are.map((line, index) => ({ index, line })).filter(({ line }) => {
    const [a, b] = [0, was.length].map((s) => local(line, at(was, s)));
    return dot(line.dir, was.dir) > 1 - EPS && Math.max(Math.abs(a.t), Math.abs(b.t)) < MM && Math.min(b.s, line.length) - Math.max(a.s, 0) > EPS;
  }));
  // on is the wall a place along one is on now, and how much further along that one it is; the first of two in line up to its end.
  const on = (wall, s) => {
    const { origin } = were[wall], point = at(were[wall], s), off = ({ here, line }) => Math.max(0, -here.s, here.s - line.length + 2 * EPS);
    const { index, line, here } = heirs[wall].map((one) => ({ ...one, here: local(one.line, point) })).reduce((best, one) => (off(one) < off(best) ? one : best));
    return { wall: index, by: far(line.origin, origin) < EPS ? 0 : here.s - s };
  };
  const further = (from, by) => (by ? nano(Math.max(0, from + by)) : from); // from the same corner it is the number it was
  for (const o of room.openings) {
    const { wall, by } = on(o.wall, o.offset + o.width / 2);
    Object.assign(o, { wall, offset: further(o.offset, by) });
  }
  for (const run of [...runs]) {
    if (run.wall < 0) continue;
    const rows = new Map();
    for (const module of run.modules) {
      const { wall, by } = on(run.wall, module.at);
      module.at = further(module.at, by);
      rows.set(wall, [...(rows.get(wall) || []), module]);
    }
    const [[wall, modules], ...more] = rows.size ? rows : [[on(run.wall, 0).wall, run.modules]];
    Object.assign(run, { wall, modules });
    runs.push(...more.map(([wall, modules]) => ({ ...run, wall, modules })));
  }
}

// settled is a change of the outline (made: one above) with what it comes to for what is at the walls. parts are the lines of
// the walls that is to be hung at first (rehang), of the room as it was divided otherwise: all there is to do where it stays the
// same room (stays), else what a wall divided and then pulled has (split); null for none. was is the room then, and to where
// its walls go from there (Layout.refits). anew says whether what the planner arranged is laid out anew for it: for another
// room, or for a corner that goes through what stands at a wall. One that would go through what a wall has whole is refused (stop).
export function settled(lay, made) {
  const was = structuredClone(lay.spec.room), stays = sameRoom(made.outline, lay.outline), outline = stays ? made.outline : made.divided; // a copy: the plan's own is changed next
  if (made.stop || !outline) return { ...made, stays, anew: !stays, parts: null, was, to: made.walls };
  const parts = linesOf(outline);
  Object.assign(was, { shape: lay.free.id, sizes: {}, outline });
  rehang({ room: was, runs: [] }, lay.walls, parts);
  const added = outline.filter((p) => !lay.outline.some((had) => far(had, p) < EPS)).map((p) => { const { line } = wallNear(lay.walls, p); return [line.wall, local(line, p).s]; });
  return { ...made, stays, parts, was, to: stays ? parts.map((_, i) => i) : made.to, anew: !stays || added.some(([wall, s]) => lay.splitting(wall).parts(s)),
    stop: added.map(([wall, s]) => inside(lay, wall, s)).find(Boolean) ?? null };
}

// full is why a room takes no more corners, "" while it does.
export const full = ({ outline, free }) => (outline.length < free.corners[1] ? "" : most(free));
const most = ({ corners: [, most] }) => `A room has ${most} corners at most`;

// wrong is why the planner does not take an outline, null for one it does; free is what one may be (rooms.yaml; plan's
// checkCorners, and that no walls run into one another).
export function wrong(outline, free) {
  const n = outline.length, [fewest] = free.corners;
  if (n < fewest) return `A room has ${fewest} corners at least`;
  if (n > free.corners[1]) return most(free);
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

// hindered is why a plan (its layout, lay) cannot have an outline changed so (settled), null where it can: it is none the
// planner takes, or a wall there would not hold what is in it, side by side, or has units put there by hand and would go
// (plan.Refit), which is marked.
export function hindered(lay, { outline, walls: now, was, to: walls, stays, merged = false, stop = null }) {
  if (stop) return stop;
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
  const lost = !lay.handmade || stays ? [] : lay.units.filter((o) => o.line.wall >= 0 && now[o.line.wall] < 0);
  return lost.length ? refused(`Wall ${lost[0].line.name} would go, and the units at it with it: move them first`, lost.map(({ run, index }) => ({ type: "module", run, index }))) : null;
}

// changed is what a view draws of an outline a plan would have (change: one here): the walls that are not as they were,
// each where it would stand with its length, the angles that are not, each outside its corner, a post at each corner put on
// a wall that is straight there yet, and whether it can be ({drawing, ok, why, blockers}).
export function changed(lay, change) {
  const made = settled(lay, change), { outline } = made, not = hindered(lay, made), walls = changedWalls(outline, lay.outline).map((i) => wallOf(outline, i));
  const labels = [...walls.map(lengthLabel), ...turnedCorners(made, lay.outline).map((k) => {
    const { dir } = wallOf(outline, k), out = direction(angleOf(dir) + angleAt(outline, k) / 2 + 180);
    return { at: plus(outline[k], out, lay.catalog.wall_thickness), out, text: `${shownAngle(outline, k)}°` };
  })];
  const posts = [...outline.keys()].filter((k) => !made.corners.includes(k) && level(outline, k)).map((k) => lay.cornerShape(null, outline[k]));
  return { ok: true, why: "", blockers: [], ...not, drawing: { ok: !not, outline: true, moves: [], shapes: [...walls.map((line) => lay.wallShape(null, line)), ...posts], labels, labelZ: 0 } };
}

// lengthLabel is the length of a wall as a view has a measure of it, inside the room at its middle.
export const lengthLabel = (line) => ({ at: at(line, line.length / 2), out: line.normal, text: String(mm(line.length)) });

// turnedCorners are the corners of a changed outline whose angle is another than it was. A square one of a wall that came
// between two (steps) is none of them: a piece of a wall moved in or out makes four at once.
function turnedCorners({ outline, corners, steps }, was) {
  const stepped = new Set(steps.flatMap((i) => [i, round(i + 1, outline.length)]));
  return [...outline.keys()].filter((k) => {
    const old = corners.indexOf(k), before = old < 0 ? 180 : angleAt(was, old), now = angleAt(outline, k);
    return Math.abs(now - before) >= LEVEL && !(stepped.has(k) && Math.abs(Math.abs(now - 180) - 90) < LEVEL);
  });
}

// changedWalls are the walls of an outline that are not as they were in another, by their numbers in it: their lengths are
// what a change shows.
export function changedWalls(outline, was) {
  const had = edges(was);
  return edges(outline).flatMap(([a, b], i) => (had.some(([c, d]) => far(a, c) < EPS && far(b, d) < EPS) ? [] : [i]));
}
