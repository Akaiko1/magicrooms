// What a person does to a plan by hand, each as a change the session makes in its turn (session.js, run): worked
// out on the plan as it is by then, by the placing rules (edit.js), or refused with the reason. Every one answers
// with a promise of null, or of why it was not made.
import { IN_CORNER, SEATS, SHOWN, alike, apply, become, clamp, dot, finishIn, given, islandMoved, keyOf, ownerIn, ownerRef, owners, parseTarget, stays, tidy, together, turned } from "./edit.js";
import { mm } from "./dom.js";
import { cornerGone, cornerNext, cornerTo, hindered, rehang, settled, split, splitSpot, wallBy, wallNext } from "./outline.js";
import { Refusal } from "./session.js";

export { SEATS };

// Keys and inspector controls show the same obstacles as a drag to that position.
function check(placed, blocked) {
  if (!placed.ok || placed.blockers.length) blocked?.(placed.blockers); // what it cannot go into, or stopped short at
  if (!placed.ok) throw new Refusal(placed.why);
}

// put makes a placement (Layout.place and its like), or says why it cannot be: none is the reason when there is
// no placement at all.
function put(spec, placed, from, { none = "The line it was placed on is gone", blocked } = {}) {
  if (!placed) throw new Refusal(none);
  check(placed, blocked);
  return apply(spec, placed, from);
}

// walled refuses a place at a wall for a unit (from) that stands on the floor by then: its distances from the corner
// and off the wall, typed as it stood at one, are no place on the floor.
function walled(lay, from) {
  if (lay.lineOf(from.run).wall < 0) throw new Refusal("It stands on the floor by now, not at a wall");
}

// across is how far into the room a step over the floor (delta) takes a wall: all of it, in or out, where it points to
// either side of the wall, nothing where it goes along it.
function across({ normal }, delta) {
  const step = Math.hypot(delta.x, delta.y), by = dot(delta, normal);
  return Math.abs(by) > step / 2 ? Math.sign(by) * step : 0;
}

// own gives a unit or a piece of furniture (thing) its own finish of a surface; none takes it away.
function own(thing, surface, finish) {
  if (!thing) throw new Refusal("It is gone from the plan");
  const { [surface]: _, ...rest } = thing.finishes || {}, next = finish ? { ...rest, [surface]: finish } : rest;
  if (Object.keys(next).length) thing.finishes = next;
  else delete thing.finishes;
}

// finished gives a plan's finish (target) another one, how(finish) of the one it has: a thing's own (it refuses one
// that is gone), or the plan's, which takes every thing's own of that surface away (Edits.finish; Finishes.planned
// shows the choices not answered yet so).
export function finished(spec, target, how) {
  const { surface, owner } = parseTarget(target);
  if (owner) return own(ownerIn(spec, owner), surface, how(finishIn(spec, target)));
  spec.finishes[surface] = how(spec.finishes[surface]);
  for (const [, thing] of owners(spec)) own(thing, surface, null);
}

// floorMove is a thing on the floor moved by delta, as far as it goes (Layout.pushed: up against what stops it, within
// magnet metres of the pointer, aim, for a drag; an item's top, which may pass over what is lower, to the edge of that
// first, there or on the way of a step), including the new direction a chair or stool will face; by is the move it
// makes. What an item's floor meets already does not stop it. A thing of furniture may turn as it goes, by so many degrees
// (turn): all of the way as it stands then, nothing it goes over stopping it; lined: it goes in line at a wall.
export function floorMove(lay, ref, delta, { aim = delta, magnet = 0, step = false, turn = 0, lined = false } = {}) {
  const move = ref.type === "item" ? (by) => lay.itemMove(ref.item, by, turn)
    : ref.type === "chair" ? (by) => lay.chairMove(ref.item, ref.chair, by)
    : (by) => lay.islandMove(ref.run, islandMoved(lay.spec.runs[ref.run], by));
  const met = (by) => lay.floorMet(lay.itemMoved(ref.item, by, 0, true), ref.item), had = ref.type === "item" && !lay.thingOf(ref) && met({ x: 0, y: 0 });
  const bare = had ? (by) => [...met(by)].every((id) => had.has(id)) : null;
  // A chair turns to face its table as it goes: where it touches what is in its way is found from each way it may face,
  // and the way back looks where it turns.
  const turns = ref.type === "chair"
    ? { own: lay.chairRound(ref.item, ref.chair), shapes: lay.chairTurns(ref.item, ref.chair, aim), turns: (dir, far) => lay.chairTurnsAt(ref.item, ref.chair, dir, far) }
    : { own: turn ? lay.turnedAs(ref.item, turn) : lay.occupied(ref) };
  return { ...lay.pushed(move, delta, { aim, magnet, bare, step, lined, ...turns }), turn };
}

// furnish is where new furniture stands, each piece of it as Layout.newItem has it: for a point of the floor
// (fine: on the fine grid), with none where there is room; null when there is nowhere. A bench may bring a table. A small
// appliance ({kind, model} and sizes of its own) goes on what there is at the point (Layout.smallTo), or where there is
// room for it, on the thing selected (near) first (Layout.smallSpot). A thing of furniture.yaml says itself where it was
// dropped (hands.js, offer).
export function furnish(lay, { name, table, ...what }, point = null, fine = false, near = null) {
  const { kind, model } = what;
  if (kind === "small") {
    const placed = point ? lay.smallTo(what, point) : lay.smallSpot(what, near);
    return placed && [placed];
  }
  if (kind === "piece") return [lay.stoodAs(what)];
  const set = (placed, there) => [placed, ...(table ? [there.atBench(placed.item, table)] : [])];
  return point ? lay.itemAt(kind, model, point, fine, set) : lay.itemSpot(kind, model, set);
}

export class Edits {
  constructor(session, catalog) {
    this.session = session;
    this.catalog = catalog;
  }

  // run puts a change of the units or the furniture in line; done is what is said once it is made. One that the server
  // finds a new error in is not made: the rules here are its own, but it has the last word.
  run(refs, change, more) { return this.session.run({ refs, change, edited: true, strict: true, ...more }); }

  // name is what a thing of the plan is called.
  name(ref) { return this.session.layout.name(ref); }

  // Use the same placement on a scratch plan while typing and on the session's draft
  // when confirmed. A furniture resize also puts its seats in place on that draft.
  sizePlacement(lay, ref, change) {
    if (ref.type === "item") return lay.resizePlacement(ref.item, change);
    return this.unitPlacement(lay, ref, { ...lay.moduleAt(ref), ...change });
  }

  previewSize(ref, change) {
    return this.sizePlacement(this.session.layoutOf(structuredClone(this.session.spec)), ref, change);
  }

  // size gives a unit or an item other sizes, an item another shape or legs too: change has what is new, or works it
  // out of the layout and the thing as it is by then (change(lay, ref)), null for the model's own. The placement is the
  // one previewSize showed; what stops it is said, and what stands in the way marked (blocked).
  size(ref, change, blocked) {
    return this.run([ref], (spec, lay, from) => {
      const placed = this.sizePlacement(lay, from, typeof change === "function" ? change(lay, from) : change);
      if (placed.module) put(spec, placed, from, { blocked });
      else check(placed, blocked);
    });
  }

  // ---- Units ---------------------------------------------------------------------------------------------------

  unitPlacement(lay, from, next) {
    const placed = lay.change(from, next), widest = placed.noRoom && lay.widest(from, next);
    return widest ? { ...placed, why: `${placed.why}. There is room for ${mm(widest)} mm: make a unit beside it narrower, or take one away` } : placed;
  }

  // unit gives a unit other sizes, a model or a kind where it stands: how(module, layout, ref) is what it becomes, null when
  // that is not for the unit it is by then, the module itself when nothing changes (nor then does the plan). Too wide
  // for the room the others leave, it says how wide it could be.
  unit(ref, how, blocked) {
    return this.run([ref], (spec, lay, from) => {
      const now = lay.moduleAt(from), next = how(now, lay, from);
      if (!next) throw new Refusal("It is another kind of unit by now: choose again");
      if (next === now) return;
      put(spec, this.unitPlacement(lay, from, next), from, { blocked });
    });
  }

  // unitAt puts a unit with its nearer side so far from the corner of its wall the plan measures from (Layout.near),
  // and nowhere else: where others leave no room there it says how near it could stand. unitOff stands its back so far
  // off its wall. Either is refused for a unit that stands on the floor by then (walled).
  unitAt(ref, distance, blocked) {
    return this.run([ref], (spec, lay, from) => {
      walled(lay, from);
      const line = lay.lineOf(from.run), module = lay.moduleAt(from), at = lay.startAt(line, distance, module.width);
      const placed = lay.place(line, module, at, from, true);
      if (placed.ok && Math.abs(placed.at - at) > SHOWN) {
        const stopped = lay.blockedAt(placed, from), gap = lay.clearOff(line, module, at);
        const why = gap ? `A radiator is in its way there: ${mm(gap)} mm off the wall it stands clear of it`
          : `${stopped.why}. The nearest place with room for it is ${mm(lay.near(line, placed.at, placed.at + module.width))} mm from the ${lay.corner}`;
        check({ ...stopped, why }, blocked);
      }
      put(spec, placed, from, { blocked });
    });
  }
  unitOff(ref, gap, blocked) { return this.unit(ref, (module, lay, from) => { walled(lay, from); return { ...module, gap }; }, blocked); }

  // measureFrom measures every size along a wall from its corner on a side, as seen from the room: "left", which a plan
  // says by saying nothing, or "right".
  measureFrom(corner) { return this.room((spec) => { if (corner === "left") delete spec.measure_from; else spec.measure_from = corner; }, { arrange: false }); }

  // step moves a thing by a key: delta is its step over the floor, along(line) that along a line (0: not at all). A unit
  // at a wall or of an island goes along it, an opening along its wall, all else over the floor; a corner unit of two
  // walls stays in its corner. A corner of the room goes as the floor does, a wall in or out: each to the next line of the
  // grid that way, where the room goes by one (its step; outline.js).
  step(ref, delta, along, blocked, grid = 0) {
    if (ref.type === "opening") return this.opening(ref, (opening, spec, at, lay) => { opening.offset = clamp(opening.offset + along(lay.walls[opening.wall]), lay.offsets(opening)); });
    if (ref.type === "corner") return this.reshape(ref, ({ outline }, { index }) => cornerTo(outline, index, grid ? cornerNext(outline, index, { x: Math.sign(delta.x), y: Math.sign(delta.y) }, grid) : { x: outline[index].x + delta.x, y: outline[index].y + delta.y }), { blocked });
    if (ref.type === "wall") return this.reshape(ref, ({ outline, walls }, { index }) => { const by = across(walls[index], delta); return wallBy(outline, index, grid ? wallNext(outline, index, Math.sign(by), grid) : by); }, { blocked });
    return this.run([ref], (spec, lay, from) => {
      const { type, run } = from;
      if (lay.hangs(from)) return this.hung(spec, lay.hungMoved(from.item, along), from, blocked);
      if (type !== "module") return this.moved(spec, lay, from, delta, blocked, true);
      if (lay.alone(run)) return this.moved(spec, lay, { type: "run", run }, delta, blocked, true);
      if (lay.placedAt(from).unit.kind.two_walls) throw new Refusal(IN_CORNER);
      const by = along(lay.lineOf(run)), placed = by && lay.nudge(from, by);
      if (!by) return null;
      return put(spec, placed, from, { blocked });
    });
  }

  // raise hangs a unit that may hang at a height of its own a step higher or lower (Layout.raised), a thing on a wall, and a
  // socket or a switch; nothing for any other.
  raise(ref, step, blocked) {
    if (ref.type === "opening") return this.opening(ref, (opening, spec, at, lay) => { if (lay.plate(opening)) opening.sill = clamp(opening.sill + step, [0, spec.room.height - opening.height]); });
    return this.run([ref], (spec, lay, from) => {
      if (lay.hangs(from)) return this.hung(spec, lay.hungMoved(from.item, () => 0, step), from, blocked);
      if (!lay.placedAt(from).unit.kind.lowest) return null;
      return put(spec, lay.raised(from, step), from, { blocked });
    });
  }

  // drop puts a unit where a drag left it (from: the unit dragged, none for a new one), the plan having changed
  // since it may be.
  drop(placed, from) {
    const { run } = placed.line;
    return this.run([from || undefined], (spec, lay, unit, line) => put(spec, lay.again(placed, unit, line), unit), { near: [run == null ? undefined : { type: "run", run }] });
  }

  // add puts a new unit where there is room: where Layout.spot says, for the unit selected.
  add(module, near) { return this.run([], (spec, lay, beside) => put(spec, lay.spot(module, beside), null, { none: "There is no free wall long enough for it" }), { near: [near] }); }

  // duplicate puts another unit like one beside it, another small appliance like one on what that stands on, another thing
  // of furniture, as this one is, where there is room for it, the nearest to this one.
  duplicate(ref) {
    const thing = this.session.layout.thingOf(ref);
    if (thing) return this.addThing(({ x, y, ...own }) => own, ref, [ref]);
    return this.run([ref], (spec, lay, from) => {
      if (from.type !== "item") return put(spec, lay.spot(lay.moduleAt(from), from), null, { none: "There is no free wall for another" });
      const { x, y, angle, level, ...what } = spec.items[from.item];
      return this.furnished(spec, lay, what, { near: from });
    });
  }

  // free places a unit freely where it stands (on: Layout.detach), or lines it up again (Layout.attach); refused for one
  // that stays where it is (stays: a wall unit, a corner unit of two walls).
  free(ref, on, blocked) {
    return this.run([ref], (spec, lay, from) => {
      if (on === lay.placedFreely(from.run)) return;
      const why = stays(lay.placedAt(from).unit.kind);
      if (why) throw new Refusal(why);
      put(spec, on ? lay.detach(from) : lay.attach(from), from, { blocked });
    });
  }

  // ---- Anything ------------------------------------------------------------------------------------------------

  // turn turns what stands on the floor a quarter round its middle: a unit (with the whole island it is of), a
  // table with its chairs, a bench, a chair; a small appliance on what it stands on; a thing of furniture by any angle (by).
  turn(ref, blocked, by = 90) {
    return this.run([ref], (spec, lay, from) => {
      if (from.type === "module") {
        const placed = lay.quarter(from);
        if (!placed) throw new Refusal(stays(lay.placedAt(from).unit.kind));
        check(placed, blocked);
        if (placed.module) apply(spec, placed, from);
        else Object.assign(spec.runs[placed.run], { origin: placed.origin, angle: placed.angle });
        return;
      }
      const placed = from.type === "item" ? lay.quarterItem(from.item, by) : lay.quarterChair(from.item, from.chair);
      check(placed, blocked);
      if (from.type === "item") become(spec.items[from.item], placed.item);
      else this.seat(spec, lay, from, placed.seat);
    });
  }

  // shift moves what stands on the floor by delta, as far as it goes (floorMove): a table with its chairs, a bench, a
  // chair, an island; a small appliance over what there is to stand on; a thing of furniture turned by turn degrees too.
  shift(ref, delta, turn = 0) { return this.run([ref], (spec, lay, from) => this.moved(spec, lay, from, delta, undefined, false, turn)); }
  moved(spec, lay, from, delta, blocked, step = false, turn = 0) {
    if (lay.small(from)) {
      const { x, y, level } = spec.items[from.item];
      return this.stood(spec, lay, from, { x: x + delta.x, y: y + delta.y, level }, blocked);
    }
    const placed = floorMove(lay, from, delta, { step, turn }), { by } = placed;
    check(placed, blocked);
    if (from.type === "run") {
      Object.assign(spec.runs[from.run], islandMoved(spec.runs[from.run], by));
      for (const move of placed.moves || []) spec.runs[move.run].modules[move.index].at = move.at; // the hoods over its hobs (Layout.trailed)
    }
    else if (from.type === "chair") this.seat(spec, lay, from, placed.seat);
    else { const item = spec.items[from.item]; item.x += by.x; item.y += by.y; if (turn) item.angle = turned((item.angle || 0) + turn); }
  }

  // hang puts a thing that hangs where a drag left it ({x, y, angle, level}: Layout.hangAt); hung makes such a placement.
  hang(ref, { x, y, angle, level = null }) { return this.run([ref], (spec, lay, from) => this.hung(spec, lay.stoodAs(given({ ...spec.items[from.item], x, y, angle, level }), from.item), from)); }
  hung(spec, placed, { item }, blocked) {
    check(placed, blocked);
    become(spec.items[item], placed.item);
  }

  // wallTo puts a thing at a wall elsewhere along it, off it or up it (Layout.wallTo).
  wallTo(ref, to, blocked) { return this.run([ref], (spec, lay, from) => this.hung(spec, lay.wallTo(from.item, to), from, blocked)); }
  // mirror gives a thing its other hand: a corner sofa its arm at the other end, a quadrant shower its round corner.
  mirror(ref, blocked) { return this.size(ref, (lay, { item }) => ({ mirror: lay.spec.items[item].mirror ? null : true }), blocked); }

  // stand puts a small appliance somewhere else ({x, y, level}, what is not said as it is: Layout.smallTo).
  stand(ref, to, blocked) { return this.run([ref], (spec, lay, from) => this.stood(spec, lay, from, to, blocked)); }
  stood(spec, lay, { item: index }, to, blocked) {
    const item = spec.items[index], placed = lay.smallTo(item, { x: item.x, y: item.y, ...to }, index);
    check(placed, blocked);
    become(item, placed.item);
  }

  // remove takes a thing away, whatever that leaves: a hood whose hob is gone may hang lower, in front of a window.
  remove(ref) {
    const done = `${this.name(ref)} deleted`;
    if (ref.type === "wall") return Promise.resolve("A wall goes with a corner of it: delete that");
    if (ref.type === "corner") return this.reshape(ref, ({ outline }, { index }) => cornerGone(outline, index), { done });
    if (ref.type === "opening") return this.opening(ref, (_, spec, { index }) => { spec.room.openings.splice(index, 1); }, done);
    return this.run([ref], (spec, lay, { type, run, index, item, chair }) => {
      if (type === "item") spec.items.splice(item, 1);
      else if (type === "chair") spec.items[item].chairs = lay.seats(item).filter((_, c) => c !== chair);
      else spec.runs[run].modules.splice(...(type === "run" ? [0] : [index, 1]));
      tidy(spec);
    }, { done, strict: false });
  }

  // ---- Furniture -----------------------------------------------------------------------------------------------

  // addItems puts new furniture in the plan: what and near are as furnish has them, point and fine where it was dropped.
  addItems(what, point, fine, near = null) {
    return this.run([], (spec, lay, beside) => this.furnished(spec, lay, what, { point, fine, near: beside }), { near: [near] });
  }
  // addThing puts one more thing of furniture where the server finds the best place for it (plan.Place), near another; made is
  // what it is, of the one it is near by then; of is what has to be there still for it (Session.run, refs).
  addThing(made, near = null, of = []) {
    return this.run(of, (spec, lay, ...refs) => {
      const thing = { ...made(lay.thingOf(refs.at(-1))), x: 0, y: 0 };
      spec.items.push(thing);
      return thing;
    }, { near: [near], asks: (spec, beside) => ({ path: "/api/place", body: { spec, near: beside?.type === "item" ? beside.item : -1 } }) });
  }
  furnished(spec, lay, what, { point, fine, near }) {
    const all = furnish(lay, what, point, fine, near);
    if (!all) throw new Refusal(what.kind === "small" ? "There is no room for it on a worktop, a table or a shelf" : "There is no room for it on the floor");
    check(together(all));
    spec.items.push(...all.map((placed) => placed.item));
    return all[0].item;
  }

  // tableTo gives a bench a table of a model in its corner, or says what is in its way there.
  tableTo(ref, model, blocked) {
    return this.run([ref], (spec, lay, { item }) => {
      const placed = lay.atBench(spec.items[item], model);
      check({ ...placed, why: `There is no room for a table at the bench. ${placed.why}` }, blocked);
      spec.items.push(placed.item);
      return placed.item;
    });
  }

  // itemModel gives a table, a bench or a bar counter another model in its sizes, a table or a counter with the chairs or
  // stools of that model; refused as size is.
  itemModel(ref, model, blocked) {
    return this.run([ref], (spec, lay, { item }) => check(lay.remodel(item, model), blocked));
  }

  // seat puts a chair of a table, or a stool of a counter, where a seat says: from then on the plan lists them all.
  seat(spec, lay, { item, chair }, seat) {
    const seats = lay.seats(item);
    Object.assign(seats[chair], seat);
    spec.items[item].chairs = seats;
  }

  // tableNear is the table a new chair goes to, or the bar counter a new stool does (kind: what it goes with): the one
  // selected or of the chair or stool selected, else the first; -1 for none.
  tableNear(ref, kind = "dining") {
    const { items } = this.session.spec, table = (item) => item?.kind === kind;
    return table(items[ref?.item]) ? ref.item : items.findIndex(table);
  }

  // addChair puts one more chair at a table or stool at a bar counter (kind: what it goes with, for when there is none):
  // where a seat of its frame says, with none where there is room.
  addChair(item, seat = null, kind = "dining") {
    if (item < 0) return Promise.resolve(SEATS[kind].none);
    return this.run([{ type: "item", item }], (spec, lay, at) => {
      const there = seat || lay.chairSpot(at.item), called = SEATS[spec.items[at.item].kind];
      if (!there) throw new Refusal(`There is no room for another ${called.seat} at the ${called.at}`);
      if (seat) check(lay.chairPlacement(at.item, -1, seat));
      spec.items[at.item].chairs = [...lay.seats(at.item), there];
      return there;
    });
  }

  // ---- The room ------------------------------------------------------------------------------------------------

  // room changes the room, the layout or the name: change(spec); an arranged kitchen is laid out anew for it.
  room(change, more) { return this.session.run({ arrange: true, change: (spec, lay) => { change(spec, lay); }, ...more }); }

  // shape gives the room one of the ready shapes of its kind, in the sizes and with the openings a new one has; one of that
  // shape by then stays as it is.
  shape(id) {
    return this.room((spec, lay) => {
      if (spec.room.shape === id) return;
      const { params, openings } = lay.space.shapes.find((shape) => shape.id === id);
      Object.assign(spec, { runs: [], items: [], edited: false });
      delete spec.room.outline; // a shape of its own had it
      Object.assign(spec.room, { shape: id, sizes: Object.fromEntries(params.map(({ key, value }) => [key, value.default])), openings: openings.map((o) => ({ ...this.openingOf(o.kind), ...o })) });
    });
  }

  // reshape gives the room another outline: how(lay, ref) is what outline.js makes of the one it has, for what is changed (ref:
  // a wall, a corner; none: the outline as a whole). The room is of a shape of its own from then on; a wall or a corner left
  // where it is changes nothing. What is at the walls goes with them, or stays where it is (outline.js, settled). picked is
  // what to select of it; blocked marks what in a wall is in the way.
  reshape(ref, how, { done, blocked, picked = null } = {}) {
    let made = null;
    return this.session.run({ refs: ref ? [ref] : [], arrange: () => made.anew, done, reshaped: () => made, change: (spec, lay, at) => {
      made = settled(lay, how(lay, at));
      check(hindered(lay, made) || { ok: true, blockers: [] }, blocked);
      if (ref && alike(made.outline, lay.outline)) return null;
      if (made.parts) rehang(spec, lay.walls, made.parts);
      Object.assign(spec.room, { shape: lay.free.id, sizes: {}, outline: made.outline });
      return picked && picked(at);
    } });
  }

  // split gives a wall one more corner, the nearest to a place along it (s, none: its middle) it takes one at
  // (outline.js, splitSpot), pulled to a point (to) at once. splitAt gives it one at each of some distances from the corner the
  // plan measures from, just there or none at all.
  split(ref, s, to = null) {
    return this.cornered(ref, (lay, index) => {
      const at = splitSpot(lay, index, s ?? lay.walls[index].length / 2);
      if (at === null) throw new Refusal(`${lay.name({ type: "wall", index })} has no place for a corner: what is in it and at it takes all of it`);
      return [at];
    }, { to });
  }
  splitAt(ref, distances, blocked) { return this.cornered(ref, (lay, index) => lay.placesAt(index, distances), { blocked }); }

  // cornered puts corners on a wall at places(layout, index) along it, the first pulled to a point (to). The corner is selected,
  // or, of several, the wall between the first two from where the plan measures: the piece to be moved in or out next.
  cornered(ref, places, { to = null, blocked }) {
    let next = 1, type = "corner";
    return this.reshape(ref, (lay, { index }) => {
      const at = places(lay, index);
      if (at.length > 1) [type, next] = ["wall", lay.corner === "left" ? at.length - 1 : 1];
      return split(lay, index, at, to);
    }, { blocked, picked: ({ index }) => ({ type, index: index + next }) });
  }

  // rename gives the plan another name: its files are named after it.
  rename(name) { return this.room((spec) => { spec.name = name; }, { arrange: false }); }

  // opening changes an opening: change(opening, spec, ref, layout); a recess moved along its wall or to another carries
  // what stands at its back with it. openingTo moves one to another wall, where that has room for it and for what it
  // carries (Layout.openingSpot).
  opening(ref, change, done) {
    return this.session.run({ refs: [ref], arrange: true, done, change: (spec, lay, at) => {
      const opening = spec.room.openings[at.index], was = { ...opening }, carried = lay.inNiche(at.index).map((i) => spec.room.openings[i]);
      change(opening, spec, at, lay);
      for (const o of carried) Object.assign(o, { wall: opening.wall, offset: o.offset + opening.offset - was.offset });
    } });
  }

  openingTo(ref, wall) {
    return this.opening(ref, (opening, spec, { index }, lay) => {
      const at = lay.openingSpot(opening, [wall], index, lay.inNiche(index));
      if (!at) throw new Refusal(`The wall has no free stretch of ${mm(opening.width)} mm`);
      Object.assign(opening, at);
    });
  }

  // addOpening puts a new opening of a kind where a wall has room for it (Layout.openingSpot); a window comes with a
  // radiator under it, in the middle and no wider, where it fits as it would stand there (Layout.fitsAt): at the wall, or
  // at the back of a recess under the window that holds it whole. A socket or a switch, alone or a block of them (gangs:
  // Layout.framed), goes where it was dropped (dropped: {wall, offset, sill}), else where one is of use (Layout.plateSpot).
  addOpening(kind, dropped = null, gangs = null) {
    return this.session.run({ arrange: true, change: (spec, lay) => {
      const opening = this.openingOf(kind, gangs, lay), at = dropped || (lay.plate(opening) ? lay.plateSpot(opening) : lay.openingSpot(opening));
      if (!at) throw new Refusal(`No wall has a free stretch of ${mm(opening.width)} mm`);
      spec.room.openings.push(Object.assign(opening, at));
      if (this.catalog.openings[kind].clear === "light") {
        const radiator = this.openingOf("radiator"), width = Math.min(radiator.width, opening.width);
        Object.assign(radiator, { wall: opening.wall, width, offset: opening.offset + (opening.width - width) / 2 });
        if (radiator.sill + radiator.height < opening.sill && lay.fitsAt(radiator)) spec.room.openings.push(radiator);
      }
      return opening;
    } });
  }

  // openingOf is a new opening of a kind for the room as it is, a block of sockets and switches with these in it (gangs).
  openingOf(kind, gangs = null, lay = this.session.layout) {
    const opening = { ...this.session.result.openings.find((o) => o.kind === kind) };
    return gangs ? lay.framed(opening, gangs) : opening;
  }

  // reframe puts others in the frame of a socket or a switch, how({gangs, upright}) of what is in it by then, or turns it
  // between a row and a column (Layout.reframed).
  reframe(ref, how) {
    return this.opening(ref, (opening, spec, { index }, lay) => {
      const { gangs, upright = false } = opening, to = { gangs, upright, ...how({ gangs, upright }) }, made = lay.reframed(index, to.gangs, to.upright && to.gangs.length > 1);
      if (!made) throw new Refusal("The wall has no room there for a longer frame");
      Object.assign(opening, made);
    });
  }

  // finish gives a surface another finish, how(finish) of the one it has by then: the plan's (target: the surface), every
  // unit's and piece of furniture's own of it going, one finish for all; or one's own (target: surface@owner, ownTarget),
  // where that one is in the plan by then and shows that surface (Layout.ownTargetOf).
  finish(target, how) {
    const { surface, owner } = parseTarget(target);
    if (owner) {
      return this.run([ownerRef(owner)], (spec, lay, from) => {
        const its = lay.ownTargetOf(surface, from);
        if (!its) throw new Refusal(`It has no ${this.catalog.finishes.find((f) => f.key === surface).value.name.toLowerCase()} now`);
        finished(spec, its, how);
      }, { strict: false });
    }
    return this.session.run({ change: (spec) => finished(spec, surface, how) });
  }

  // plain gives a unit or a piece of furniture the plan's finishes again: none of its own.
  plain(ref) { return this.run([ref], (spec, lay, from) => { delete ownerIn(spec, keyOf(from)).finishes; }, { strict: false }); }
}
