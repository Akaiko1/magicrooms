// What a person does to a plan by hand, each as a change the session makes in its turn (session.js, run): worked
// out on the plan as it is by then, by the placing rules (edit.js), or refused with the reason. Every one answers
// with a promise of null, or of why it was not made.
import { IN_CORNER, SEATS, SHOWN, apply, clamp, stays, tidy, together } from "./edit.js";
import { mm } from "./dom.js";
import { Refusal } from "./session.js";

export { SEATS };

// Keys and inspector controls show the same obstacles as a drag to that position.
function check(placed, blocked) {
  if (placed.ok) return;
  blocked?.(placed.blockers);
  throw new Refusal(placed.why);
}

// put makes a placement (Layout.place and its like), or says why it cannot be: none is the reason when there is
// no placement at all.
function put(spec, placed, from, { none = "The line it was placed on is gone", blocked } = {}) {
  if (!placed) throw new Refusal(none);
  check(placed, blocked);
  return apply(spec, placed, from);
}

// islandMoved is where an island stands moved over the floor by delta.
function islandMoved({ origin, angle }, delta) { return { origin: { x: origin.x + delta.x, y: origin.y + delta.y }, angle }; }

// floorMove checks the whole move, including the new direction a chair or stool will face.
export function floorMove(lay, ref, delta) {
  if (ref.type === "item") return lay.itemMove(ref.item, delta);
  if (ref.type === "chair") return lay.chairMove(ref.item, ref.chair, delta);
  return lay.islandMove(ref.run, islandMoved(lay.spec.runs[ref.run], delta));
}

// furnish is where new furniture stands, each piece of it as Layout.newItem has it: for a point of the floor
// (fine: on the fine grid), with none where there is room; null when there is nowhere. A bench may bring a table.
export function furnish(lay, { kind, model, table }, point = null, fine = false) {
  const set = (placed) => [placed, ...(table ? [lay.atBench(placed.item, table)] : [])];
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

  size(ref, change) {
    return this.run([ref], (spec, lay, from) => {
      const placed = this.sizePlacement(lay, from, change);
      if (placed.module) put(spec, placed, from);
      else check(placed);
    });
  }

  // ---- Units ---------------------------------------------------------------------------------------------------

  unitPlacement(lay, from, next) {
    const placed = lay.change(from, next), widest = placed.noRoom && lay.widest(from, next);
    return widest ? { ...placed, why: `${placed.why}. There is room for ${mm(widest)} mm: make a unit beside it narrower, or take one away` } : placed;
  }

  // unit gives a unit other sizes, a model or a kind where it stands: how(module, layout) is what it becomes, null when
  // that is not for the unit it is by then, the module itself when nothing changes (nor then does the plan). Too wide
  // for the room the others leave, it says how wide it could be.
  unit(ref, how, blocked) {
    return this.run([ref], (spec, lay, from) => {
      const now = lay.moduleAt(from), next = how(now, lay);
      if (!next) throw new Refusal("It is another kind of unit by now: choose again");
      if (next === now) return;
      put(spec, this.unitPlacement(lay, from, next), from, { blocked });
    });
  }

  // unitAt puts a unit with its nearer side so far from the corner of its wall the plan measures from (Layout.near),
  // and nowhere else: where others leave no room there it says how near it could stand.
  unitAt(ref, distance, blocked) {
    return this.run([ref], (spec, lay, from) => {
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

  // measureFrom measures every size along a wall from its corner on a side, as seen from the room: "left", which a plan
  // says by saying nothing, or "right".
  measureFrom(corner) { return this.room((spec) => { if (corner === "left") delete spec.measure_from; else spec.measure_from = corner; }, { arrange: false }); }

  // step moves a thing by a key: delta is its step over the floor, along(line) that along a line (0: not at all). A unit
  // at a wall or of an island goes along it, an opening along its wall, all else over the floor; a corner unit of two
  // walls stays in its corner.
  step(ref, delta, along, blocked) {
    if (ref.type === "opening") return this.opening(ref, (opening, spec, at, lay) => { opening.offset = clamp(opening.offset + along(lay.walls[opening.wall]), lay.offsets(opening)); });
    return this.run([ref], (spec, lay, from) => {
      const { type, run } = from;
      if (type !== "module") return this.moved(spec, lay, from, delta, blocked);
      if (lay.alone(run)) return this.moved(spec, lay, { type: "run", run }, delta, blocked);
      if (lay.placedAt(from).unit.kind.two_walls) throw new Refusal(IN_CORNER);
      const by = along(lay.lineOf(run)), placed = by && lay.nudge(from, by);
      if (!by) return null;
      return put(spec, placed, from, { blocked });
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

  duplicate(ref) { return this.run([ref], (spec, lay, from) => put(spec, lay.spot(lay.moduleAt(from), from), null, { none: "There is no free wall for another" })); }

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
  // table with its chairs, a bench, a chair.
  turn(ref, blocked) {
    return this.run([ref], (spec, lay, from) => {
      if (from.type === "module") {
        const placed = lay.quarter(from);
        if (!placed) throw new Refusal(stays(lay.placedAt(from).unit.kind));
        check(placed, blocked);
        if (placed.module) apply(spec, placed, from);
        else Object.assign(spec.runs[placed.run], { origin: placed.origin, angle: placed.angle });
        return;
      }
      const placed = from.type === "item" ? lay.quarterItem(from.item) : lay.quarterChair(from.item, from.chair);
      check(placed, blocked);
      if (from.type === "item") Object.assign(spec.items[from.item], placed.item);
      else this.seat(spec, lay, from, placed.seat);
    });
  }

  // shift moves what stands on the floor by delta: a table with its chairs, a bench, a chair, an island.
  shift(ref, delta) { return this.run([ref], (spec, lay, from) => this.moved(spec, lay, from, delta)); }
  moved(spec, lay, from, delta, blocked) {
    const placed = floorMove(lay, from, delta);
    check(placed, blocked);
    if (from.type === "run") Object.assign(spec.runs[from.run], islandMoved(spec.runs[from.run], delta));
    else if (from.type === "chair") this.seat(spec, lay, from, placed.seat);
    else { const item = spec.items[from.item]; item.x += delta.x; item.y += delta.y; }
  }

  // remove takes a thing away, whatever that leaves: a hood whose hob is gone may hang lower, in front of a window.
  remove(ref) {
    const done = `${this.name(ref)} deleted`;
    if (ref.type === "opening") return this.opening(ref, (_, spec, { index }) => { spec.room.openings.splice(index, 1); }, done);
    return this.run([ref], (spec, lay, { type, run, index, item, chair }) => {
      if (type === "item") spec.items.splice(item, 1);
      else if (type === "chair") spec.items[item].chairs = lay.seats(item).filter((_, c) => c !== chair);
      else spec.runs[run].modules.splice(...(type === "run" ? [0] : [index, 1]));
      tidy(spec);
    }, { done, strict: false });
  }

  // ---- Furniture -----------------------------------------------------------------------------------------------

  // addItems puts new furniture in the plan: what is as furnish has it, point and fine where it was dropped.
  addItems(what, point, fine) {
    return this.run([], (spec, lay) => {
      const all = furnish(lay, what, point, fine);
      if (!all) throw new Refusal("There is no room for it on the floor");
      check(together(all));
      spec.items.push(...all.map((placed) => placed.item));
      return all[0].item;
    });
  }

  // tableTo gives a bench a table of a model in its corner.
  tableTo(ref, model) {
    return this.run([ref], (spec, lay, { item }) => {
      const placed = lay.atBench(spec.items[item], model);
      if (!placed.ok) throw new Refusal("There is no room for a table at the bench");
      spec.items.push(placed.item);
      return placed.item;
    });
  }

  // item gives a table, a bench or a bar counter another shape, sizes or legs: change has what is new (or works it out, of the layout
  // and the item's place), null for the model's own. What the planner then finds wrong with it, a chair in the way
  // of a wall, is why it is not made.
  item(ref, change) {
    return this.run([ref], (spec, lay, { item }) => {
      const why = lay.resize(item, typeof change === "function" ? change(lay, item) : change);
      if (why) throw new Refusal(why);
    });
  }

  // itemModel gives a table, a bench or a bar counter another model in its sizes, a table or a counter with the chairs or
  // stools of that model.
  itemModel(ref, model) {
    return this.run([ref], (spec, lay, { item }) => {
      const why = lay.remodel(item, model);
      if (why) throw new Refusal(why);
    });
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
  room(change, more) { return this.session.run({ arrange: true, change: (spec) => { change(spec); }, ...more }); }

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
  // at the back of a recess under the window that holds it whole.
  addOpening(kind) {
    return this.session.run({ arrange: true, change: (spec, lay) => {
      const opening = this.openingOf(kind), at = lay.openingSpot(opening);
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

  // openingOf is a new opening of a kind for the room as it is.
  openingOf(kind) { return { ...this.session.result.openings.find((o) => o.kind === kind) }; }

  // finish gives a surface another finish: how(finish) is what it becomes, of the one it has by then.
  finish(surface, how) { return this.session.run({ change: (spec) => { spec.finishes[surface] = how(spec.finishes[surface]); } }); }
}
