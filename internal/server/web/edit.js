// Placing units and furniture by hand: where a thing may go, what steps aside for it, and the plan edit that
// puts it there. The plan and the 3D view share it: they turn the pointer into a point of the floor plan and
// draw what comes back. Plan metres; a line's s runs along it from its start, t into the room.

export const EPS = 1e-6;
export const MM = 0.001; // sizes are shown and typed in whole millimetres
export const SHOWN = MM / 2; // less is no distance to show, and no other size than the one shown
const HAIR = 4 * EPS; // how far off what it meets a thing pushed up against it stops: clear of it by the server's reckoning too
const HERE = { x: 0, y: 0 }; // no move: where a thing stands
const NEARBY = 48; // the most planes a drag's place near the pointer is looked for on (Layout.nearby): a bound on the work, not a rule
const REFINED = 4; // the most places held up only further in (Layout.nearby) whose edge is looked for: the same
// nano is a place to a nanometre: what a sum of lengths leaves past it goes (1.4 - 1.35 coming as 0.04999999999999988),
// as the plan reads a unit's place at a wall (plan.Analysis.Against), and no zero is less than nothing.
export const nano = (v) => Math.round(v * 1e9) / 1e9 + 0;
const NONE = new Set();
const ON_NOTHING = "It would stand on nothing there: give it legs, or stand it at a wall or on a unit"; // a bar counter held by none of them
const LEFT_ON_NOTHING = "A bar counter would stand on nothing then: give it legs first"; // a unit moved from under the one it held up
export const IN_CORNER = "A corner unit stands in a corner of the room, against both walls"; // why it goes nowhere else
export const HANGS = "It hangs on the wall: it faces the room"; // why it cannot be turned

const CLEAR = { ok: true, why: "", blockers: [] };
// A piece may hit both the sill and the glass, or several parts may hit the same thing.
export function refused(why, refs = []) {
  const blockers = new Map(refs.map((ref) => [keyOf(ref), ref]));
  return { ok: false, why, blockers: [...blockers.values()] };
}
const noRoom = (why, refs) => ({ ...refused(why, refs), noRoom: true });

// A seat's class and what it belongs to, by the kind of the item.
export const SEATS = {
  dining: { seat: "chair", at: "table", none: "A chair goes with a table: add a table first" },
  bar: { seat: "stool", at: "counter", none: "A stool goes with a bar counter: add one first" },
};

// stays is why a unit cannot be turned or placed freely, "" for one that can: what hangs on a wall faces the room (HANGS),
// a corner unit of two walls stands in its corner (IN_CORNER).
export function stays(kind) { return !kind.floor ? HANGS : kind.two_walls ? IN_CORNER : ""; }
export const MAJOR = 10; // every so many lines of the floor grid is a darker one, in both views

// ---- What a thing of the plan is called ------------------------------------------------------------------

// letter is what a wall of a number is called (plan.WallName), cornerName what the corner it starts at is, of so many: by the
// two walls it is of.
export const letter = (wall) => String.fromCharCode(65 + wall);
export const cornerName = (corner, walls) => letter((corner + walls - 1) % walls) + letter(corner);

// refOf is the thing of the plan a part of the scene, a check or a group of a drawing belongs to, by the
// numbers they carry (-1 or none: not that): a unit, a chair, a table or a bench, an opening; null for the
// room itself.
export function refOf(of) {
  const at = (key) => (of?.[key] === undefined ? -1 : Number(of[key]));
  if (at("run") >= 0) return { type: "module", run: at("run"), index: at("index") };
  if (at("chair") >= 0) return { type: "chair", item: at("item"), chair: at("chair") };
  if (at("item") >= 0) return { type: "item", item: at("item") };
  if (at("opening") >= 0) return { type: "opening", index: at("opening") };
  return null;
}

// refsOf are the things of the plan a check is about: two for one of two in one place.
export function refsOf(check) { return [refOf(check), refOf(check.with)].filter(Boolean); }

// keyOf is a reference as text, "" for none.
export function keyOf(ref) {
  if (!ref) return "";
  return [ref.type, ref.run, ref.item, ref.index, ref.chair].filter((v) => v !== undefined).join(":");
}

// A finish is the plan's of a surface (target: the surface) or one a unit or a piece of furniture has of its own over
// it (target: surface@owner, the owner its keyOf: module:run:index or item:index; plan.Owner names it so). A chair is
// of its table's (ownerOf); nothing else has a finish of its own (ownTarget: null).
export function ownerOf(ref) {
  if (ref?.type === "module" || ref?.type === "item") return ref;
  return ref?.type === "chair" ? { type: "item", item: ref.item } : null;
}
export const ownTarget = (surface, ref) => (ownerOf(ref) ? `${surface}@${keyOf(ownerOf(ref))}` : null);
export function parseTarget(target) { const [surface, owner = ""] = target.split("@"); return { surface, owner }; }
// ownerRef is the reference of the unit or the piece of furniture an owner names (keyOf), null for anything else.
export function ownerRef(owner) {
  const [type, a, b] = owner.split(":");
  return type === "module" ? { type, run: Number(a), index: Number(b) } : type === "item" ? { type, item: Number(a) } : null;
}
// ownerIn is the unit or the piece of furniture of a plan an owner names, null for none there.
export function ownerIn(spec, owner) {
  const ref = ownerRef(owner);
  return (ref?.type === "module" ? spec.runs[ref.run]?.modules[ref.index] : ref && spec.items[ref.item]) || null;
}
// finishIn is the finish of a target in a plan: its owner's own, else the plan's.
export function finishIn(spec, target) {
  const { surface, owner } = parseTarget(target);
  return (owner && ownerIn(spec, owner)?.finishes?.[surface]) || spec.finishes[surface];
}
// owners are every unit and piece of furniture of a plan, each with its reference (things).
export function owners(spec) {
  return things(spec).filter(([, ref]) => ownerOf(ref) === ref).map(([thing, ref]) => [ref, thing]);
}

// partOf says whether a reference is (or, for a table, has) the other: a table's chairs move with it.
export function partOf(ref, whole) {
  if (!ref || !whole) return false;
  if (whole.type === "run") return ref.type === "module" && ref.run === whole.run;
  if (whole.type === "item") return ref.item === whole.item;
  return keyOf(ref) === keyOf(whole);
}

// things lists everything of a plan that can be referred to, each with its reference: runs, units,
// furniture, the chairs a table lists, openings.
function things(spec) {
  const out = [];
  spec.runs.forEach((run, r) => {
    out.push([run, { type: "run", run: r }]);
    run.modules.forEach((module, index) => out.push([module, { type: "module", run: r, index }]));
  });
  spec.items.forEach((item, i) => {
    out.push([item, { type: "item", item: i }]);
    item.chairs?.forEach((seat, chair) => out.push([seat, { type: "chair", item: i, chair }]));
  });
  spec.room.openings.forEach((opening, index) => out.push([opening, { type: "opening", index }]));
  return out;
}

// ofRoom says whether a reference is of the room itself: an opening, a wall or a corner of its outline, which stay when it
// is laid out anew.
export function ofRoom(ref) { return ["opening", "wall", "corner"].includes(ref?.type); }

// find is a thing's reference in a plan, null when the plan has no such object.
export function find(spec, thing) { return things(spec).find(([object]) => object === thing)?.[1] || null; }

// ---- What the catalog offers -------------------------------------------------------------------------------

// optionsOf are the models of a kind of appliance or furniture, optionOf one of them.
export function optionsOf(catalog, kind) { return catalog.appliances.find((a) => a.key === kind).value.options; }
// pieceOptions are the things of furniture.yaml, none in a catalog without it.
export function pieceOptions(catalog) { return catalog.appliances.find((a) => a.key === "piece")?.value.options ?? []; }
// offeredOf are the models of a kind of furniture a kind of room offers (space.models, plan's Offered), and one more it has
// already (own).
export function offeredOf(catalog, space, kind, own = "") { return (catalog.appliances.find((a) => a.key === kind)?.value.options ?? []).filter(({ id }) => id === own || space.models[kind]?.includes(id)); }
// soldIn are the sizes a thing of furniture.yaml is sold in, each as what of its own sizes it changes.
export function soldIn({ sizes = [], limits = {} }) {
  return sizes.map((size) => Object.fromEntries(["width", "depth", "height"].flatMap((key, i) => (size[i] && limits[key] ? [[key, size[i]]] : []))));
}
export function optionOf(catalog, kind, id) { return optionsOf(catalog, kind).find((o) => o.id === id); }

// spaceOf is a kind of room of spaces.yaml.
export function spaceOf(catalog, id) { return catalog.spaces.find((space) => space.id === id); }

// className is what the things of a class are called.
export function className(catalog, key) { return catalog.classes.find((c) => c.key === key).name; }

// ---- Placing -----------------------------------------------------------------------------------------------

// Layout answers placing questions about a plan (spec) in its room as the server analysed it: its outline,
// what its doors, arches, windows and radiators keep clear, the furniture. The rules are the server's
// (internal/plan, place.go and furniture.go), which has the last word on every change; here they run while
// a thing is still under the pointer. served is what the server says once (/api/catalog): the catalog, the
// chairs each model of a table comes with (seats), the model a new table of each shape is (tables), how far a floor
// may reach out of the room and still be in it (inside), how many corners stand for an ellipse, how far an island's
// worktop reaches behind its units (overhang), how a hob or sink sits on its unit (cooktop: forward of the worktop's middle,
// the edge left round it, what a cooker keeps off its neighbours), how far a window's sill stands out of its wall (proud),
// how far a bar counter's underside may be from the top of a unit and still rest on it (rest_on), how high over what a small
// appliance stands on a thing beside it takes its air (air_from), how long a frame with one, two and more sockets or
// switches in it is, by the kind (frames), how round the front of a quadrant is and by how many corners (quadrant), how far
// off its wall what hangs there may be (hung_within), how much of a chair's depth its back takes (chair_back).
export class Layout {
  constructor(spec, analysis, { catalog, seats, tables, inside: tolerance, ellipse: corners, leg_corners: legCorners, rest_on: restOn, air_from: airFrom, frames, overhang, cooktop, tap, proud, touching, quadrant, hung_within: hungWithin, chair_back: chairBack }) {
    this.spec = spec;
    this.names = new Map(things(spec));
    this.catalog = catalog;
    this.settings = new Map(spec.items.map((item) => [item, this.setting(item)]));
    this.comesWith = seats;
    this.tables = tables;
    this.sits = cooktop;
    this.tap = tap;
    this.overhang = overhang;
    this.tolerance = this.loose = tolerance;
    this.proud = proud;
    this.touching = touching;
    this.oval = (rect) => ellipse(rect, corners);
    this.ellipseCorners = corners;
    this.legCorners = legCorners;
    this.restOn = restOn;
    this.airFrom = airFrom;
    this.frames = frames;
    this.quadrant = quadrant;
    this.hungWithin = hungWithin;
    this.chairBack = chairBack;
    this.kinds = new Map(catalog.modules.map((m) => [m.id, m]));
    this.sizes = catalog.kitchen.sizes;
    this.edit = catalog.kitchen.edit;
    this.outline = analysis.outline;
    this.walls = this.wallLines(analysis.walls);
    this.called = analysis.names; // the openings, by their places
    this.keepouts = analysis.keepouts.map((keep, i) => this.keepout(keep, `keepout:${i}`));
    // What a bar counter keeps clear besides (plan.Fixture): the water risers, the sinks' taps, the hobs' tops (Go
    // Placed.onWorktop), as the server found them.
    this.fixtures = analysis.fixtures.map(({ name, ref, outline, z0, z1 }, i) => ({ id: `fixture:${i}`, name, ref, bodies: [{ outline, z0, z1 }] }));
    // The tops a small appliance may stand on, what it may not stand in, and where those of the plan stand (plan.Surface,
    // plan.Small), as the server found them.
    this.surfaces = analysis.surfaces.map((s) => ({ ...s, ref: refOf(s.ref), held: s.parts.map((part) => inset(part, -this.touching / 2)) })); // held: plan.Surface
    this.solids = analysis.solids.map(({ name, ref, outline, z0, z1 }) => ({ name, ref: refOf(ref), bodies: [{ outline, z0, z1 }] }));
    this.smalls = analysis.smalls.map(({ item, box, z0, z1, on }) => ({ ...this.smallPiece(item, rectCorners(box), z0, z1), on: refOf(on), bodies: [{ outline: rectCorners(box), z0, z1 }] }));
    // A table's chairs and a bar counter's stools are its "chair" pieces; under: its middle is under the top.
    const seated = (item, chairs) => chairs.map((rect, chair) => {
      const of = this.frameOf(spec.items[item]), corners = rectCorners(rect);
      return this.piece("chair", item, corners, { rect, chair, under: onTop(of, inFrame(of, middle(corners))) });
    });
    this.pieces = [
      ...analysis.dining.flatMap(({ table, item, chairs }) => [this.piece("table", item, rectCorners(table)), ...seated(item, chairs)]),
      ...analysis.benches.flatMap(({ item, seats }) => seats.map((rect, part) => this.piece("bench", item, rectCorners(rect), { part }))),
      ...analysis.bars.flatMap(({ item, box, outline, parts, path, legs, brackets, under, chairs }) => [
        this.piece("bar", item, rectCorners(box), { outline, parts, path, under, bracketed: !!brackets?.length, legs: legs.map(({ outline, z0, z1 }) => ({ outline, z0, z1 })) }),
        ...seated(item, chairs),
      ]),
      ...spec.items.flatMap((item, i) => (item.kind === "piece" ? [{ ...this.thing(item, i), item: i }] : [])),
    ].map((piece) => ({ ...piece, bodies: this.pieceBodies(piece) }));
    this.counters = this.pieces.filter((p) => p.parts);
    this.known = new Map(); // what had found of the things asked about
    this.worktop = Math.max(...catalog.modules.filter((m) => m.row === "base").flatMap((m) => Object.values(m.sizes).map((s) => s.height))); // its top
    this.units = this.standing(spec.runs.flatMap((run, r) => { const line = this.lineOf(r); return run.modules.map((module, index) =>
      ({ run: r, index, line, at: module.at, unit: this.unit(module, line) })); }));
  }

  // setting is what decides the chairs a table or the stools a bar counter comes with; build all that makes an item
  // what it stands as: its setting, and its height, a counter's legs, how high a thing hangs and which way round it is.
  setting(item) {
    const { shape, width, depth, side } = this.furniture(item);
    return JSON.stringify([item.model, shape, width, depth, side, item.chairs]);
  }
  build(item) { const { height, legs, leg, level } = this.furniture(item); return JSON.stringify([this.setting(item), height, legs, leg, level, !!item.mirror]); }

  // follow says, after the plan was changed in place, where each of its things went: the same object somewhere
  // else, or null when it is gone. A wall or a corner is the one of its number, of so many (count), or, with the outline
  // changed by hand, the one that change says it is (outline.js: walls, corners).
  follow(reshaped = null, count = this.walls.length) {
    const now = new Map(), kept = new Map();
    for (const [object, ref] of things(this.spec)) {
      const was = this.names.get(object);
      if (!was) continue;
      now.set(keyOf(was), ref);
      if (ref.type === "item" && this.settings.get(object) === this.setting(object)) kept.set(was.item, ref.item);
    }
    return (ref) => {
      if (ref?.type === "wall" || ref?.type === "corner") {
        const index = reshaped ? reshaped[ref.type === "wall" ? "walls" : "corners"][ref.index] : ref.index;
        return index >= 0 && index < count ? { ...ref, index } : null;
      }
      const found = now.get(keyOf(ref));
      if (found || ref?.type !== "chair" || !kept.has(ref.item)) return found || null;
      return { ...ref, item: kept.get(ref.item) }; // one the table comes with: they are not listed
    };
  }

  // refs are everything there is in the plan, the chairs a table comes with too, and the walls and corners of the room.
  refs() {
    const chairs = this.spec.items.flatMap((item, i) => (item.kind === "bench" || item.chairs ? [] : this.seats(i).map((_, chair) => ({ type: "chair", item: i, chair }))));
    return [...things(this.spec).map(([, ref]) => ref), ...chairs, ...this.walls.flatMap((_, index) => [{ type: "wall", index }, { type: "corner", index }])];
  }

  // moduleAt is the module at a place of the plan ({run, index}), placedAt it as it stands there, alone whether a run
  // is one unit standing free, placedFreely whether it is one placed freely by hand (plan.Run.Free), which stands alone.
  moduleAt({ run, index }) { return this.spec.runs[run].modules[index]; }
  placedAt(ref) { return this.units.find((o) => same(o, ref)); }
  alone(run) { const { wall, modules } = this.spec.runs[run]; return wall < 0 && modules.length === 1; }
  island(run) { const { wall, modules } = this.spec.runs[run]; return wall < 0 && modules.length > 1; }
  placedFreely(run) { return !!this.spec.runs[run]?.free; }

  // cellSize is the step a thing moves by, by hand or by the arrow keys: the room's grid, or the fine one (Alt).
  cellSize(fine = false) { return fine ? this.edit.fine : this.edit.grid; }
  // cell is a length on the room's grid (fine: the fine one).
  cell(v, fine = false) { const step = this.cellSize(fine); return Math.round(v / step) * step; }

  kind(id) { return this.kinds.get(id); }

  // modelOf is the model of what a module holds, "" for a unit that holds nothing; comes are the sizes it comes
  // in with it.
  modelOf(module) { return module.model || this.kind(module.kind).model; }
  // levelOf is the level of the plan a module is drawn and handled on: the floor for what stands on it, else the wall.
  levelOf(module) { return this.kind(module.kind).floor ? "floor" : "wall"; }
  comes(module) { return this.kind(module.kind).sizes[this.modelOf(module)]; }

  // unit settles a module's sizes as the server does (plan.place) on a line (none: a wall's): its own where the plan
  // gives them, else those it comes in; where it stands in a recess, sunk says how. From its line: back is where the floor it takes starts, gap where its body does,
  // front its front; volumes are what it takes of the room: its body and, on a base unit, its worktop, which reaches
  // back to the wall, and off the walls past the line by the line's overhang (over the seats of an island, none for a
  // unit placed freely); a boiler's pipes and flue go to the wall.
  unit(module, line = null) {
    const kind = this.kind(module.kind), comes = this.comes(module), { worktop } = this.catalog.kitchen;
    const gap = module.gap || 0, front = gap + (module.depth || comes.depth);
    const z0 = kind.lowest && module.bottom || comes.bottom, top = z0 + (!kind.height_by && module.height || comes.height), ceiling = this.spec.room.height;
    // plan.place: a chimney hood goes up to the ceiling; the room over a shelf's board for what stands on it ends there.
    const z1 = kind.chimney ? ceiling : kind.shelf ? Math.max(Math.min(top, ceiling), this.topOf(kind, z0)) : top;
    const { below = 0, above = 0, floor } = kind, unit = { module, kind, width: module.width, back: gap, gap, front, z0, z1, floor };
    unit.volumes = [{ back: below + above ? 0 : gap, front, z0: z0 - below, z1: z1 + above }];
    if (kind.row === "base") {
      const top = z1 - worktop.thickness, slab = { back: line?.wall < 0 ? -line.overhang : worktop.wall_gap, front, z0: top, z1 };
      unit.back = Math.min(gap, slab.back);
      unit.volumes = [{ back: gap, front, z0, z1: top }, slab];
    }
    return unit;
  }

  // unitOn is a module's unit as it stands on a line (onLine).
  unitOn(module, line) { return this.unit(this.onLine(module, line), line); }

  // onLine is a module as it stands on a line: off the walls with no distance to one, nor one of 0 anywhere.
  onLine(module, line) {
    if (!("gap" in module) || module.gap && line.wall >= 0) return module;
    const { gap, ...rest } = module;
    return rest;
  }

  // sunk is a unit as it stands from a start on a line (plan.place): so far behind the line as setback says, its floor,
  // its body and its front with it, else as it is. It is settled from the unit as it comes (base), so that one moved on
  // stands as it does where it goes. Given an end further on (to), it is as it stands anywhere from the start to there:
  // as far back as it stands at the least. sunkBy is a unit as it comes (base) so far behind its line (back).
  sunk(line, at, unit, to = at + (unit.base || unit).width) { const base = unit.base || unit; return this.sunkBy(base, this.setback(line, base, at, to)); }
  sunkBy(base, back) {
    if (!back) return base;
    const by = (v) => ({ ...v, back: v.back - back, front: v.front - back });
    return { ...base, base, setback: back, back: base.back - back, gap: base.gap - back, front: base.front - back, volumes: base.volumes.map(by) };
  }

  // setback is how far behind its line a unit on the floor stands for a recess of its wall it stands in, from s0 to s1
  // (plan.setback): a tall unit or one standing free, not a corner unit of two walls, whose stretch lies within a recess
  // from the floor as high as it or higher stands as deep in it as the recess is free there, before what stands at its
  // back at its heights (a radiator, the riser) where it comes within the stretch that keeps it off (backs, but those
  // gone, their places; and more given there), but no further than its front comes to the wall; 0 for any other.
  // recessOf is the place of that recess in the plan's openings, -1 for none.
  setback(line, unit, s0, s1, more = [], gone = NONE) {
    const recess = this.recessOf(line, unit, s0, s1), { z1, front } = unit;
    if (recess < 0) return 0;
    const deep = this.nicheDepth(this.spec.room.openings[recess]);
    const free = [...this.backs(recess, z1, gone), ...more].filter((b) => shares(s0, s1, b.lo, b.hi)).reduce((free, b) => Math.min(free, deep - b.out), deep);
    return Math.max(0, Math.min(free, front));
  }
  recessOf(line, { kind, z1 }, s0, s1) {
    if (line.wall < 0 || kind.row !== "tall" && kind.row !== "free" || kind.two_walls) return -1;
    return this.spec.room.openings.findIndex((n) => n.wall === line.wall && this.catalog.openings[n.kind].clear === "recess" &&
      this.span(n).z0 <= EPS && n.offset <= s0 + EPS && s1 <= n.offset + n.width + EPS && z1 <= this.span(n).z1 + EPS);
  }

  // backs are what stands at the back of a recess (its place) at the heights of a unit from the floor up to z1 (backOf),
  // but those gone (their places).
  // backOf is what a radiator or the riser at the back of a recess keeps a unit standing in it off (plan.back): its
  // stretch with the clearance round it of one that keeps its body clear (lo, hi; its kind's: the riser keeps nothing), and
  // how far out from that back it comes (out, depthOf); null for an opening of any other kind.
  backs(recess, z1, gone = NONE) {
    return this.spec.room.openings.flatMap((o, i) => {
      const back = this.backOf(o), { z0, z1: top } = this.span(o);
      return back && !gone.has(i) && this.nicheFor(o, i) === recess && shares(0, z1, z0, top) ? [back] : [];
    });
  }
  backOf(o) {
    const { clear, clearance } = this.catalog.openings[o.kind], side = clear === "body" ? clearance : 0;
    return clear === "body" || clear === "none" ? { lo: o.offset - side, hi: o.offset + o.width + side, out: this.depthOf(o, 0)[1] } : null;
  }

  // shallower are the units of a line among those given (occupants) that stand sunk in a recess not given (host, its place;
  // skip) as deep as they would not with an opening at its back where they come within what it keeps them off (backOf),
  // and without those gone (their places) where they were: each with that stretch for the opening's place (lo, hi) and
  // as it would stand then (there, sunkBy). unmoored is a unit (o, as standing has it) as it would stand without those
  // gone: itself where that is as it stands.
  shallower(line, opening, host, occupants, skip, gone = NONE) {
    const back = host >= 0 && !skip.has(host) && this.backOf({ ...opening, offset: 0 });
    if (!back) return [];
    const { z0, z1 } = this.span(opening);
    return occupants.flatMap((o) => {
      if (!o.unit?.setback || o.line?.wall !== line.wall || !shares(0, o.unit.z1, z0, z1) || this.recessOf(line, o.unit.base, o.s0, o.s1) !== host) return [];
      const deep = this.setback(line, o.unit.base, o.s0, o.s1, [{ ...back, lo: o.s0, hi: o.s1 }], gone);
      if (deep > o.unit.setback - EPS) return [];
      const unit = this.sunkBy(o.unit.base, deep);
      return [{ o, lo: o.s0 - back.hi + opening.width, hi: o.s1 - back.lo, there: { ...o, unit, bodies: this.bodiesOf(o.line, o.s0, unit) } }];
    });
  }
  unmoored(o, gone) {
    if (!gone.size || !o.unit || !(o.line?.wall >= 0)) return o;
    const base = o.unit.base || o.unit, unit = this.sunkBy(base, this.setback(o.line, base, o.s0, o.s1, [], gone));
    return near(unit.setback || 0, o.unit.setback || 0) ? o : { ...o, unit, bodies: this.bodiesOf(o.line, o.s0, unit) };
  }

  // sinks are the recesses of a line's wall a unit stands sunk in (sunk), by the starts it has in each between which the
  // same of what stands at the recess's back keeps it off (backs): those starts (lo, hi), and the unit as it stands
  // there. A start where it only touches one of those, deeper there than to either side of it, comes first, alone.
  sinks(line, unit) {
    const base = unit.base || unit, { width } = base;
    if (line.wall < 0 || !base.floor) return [];
    return this.spec.room.openings.flatMap((n, i) => {
      if (n.wall !== line.wall || this.catalog.openings[n.kind].clear !== "recess" || n.width < width - EPS) return [];
      const lo = n.offset, hi = Math.max(lo, n.offset + n.width - width), edges = this.backs(i, base.z1).flatMap((b) => [b.lo - width, b.hi]);
      const cuts = [lo, ...edges.filter((s) => s > lo + EPS && s < hi - EPS).sort((p, q) => p - q), hi];
      const sunk = (from, to) => ({ lo: from, hi: to, unit: this.sunk(line, from, base, to + width) }), deeper = (one, than) => (one.unit.setback || 0) > (than.unit.setback || 0) + EPS;
      const spans = cuts.slice(1).map((to, k) => sunk(cuts[k], to)), points = cuts.map((s) => sunk(s, s)).filter((p, k) => [spans[k - 1], spans[k]].some((s) => s && deeper(p, s)));
      return [...points, ...spans].filter((s) => s.unit !== base);
    });
  }

  // higher is why a unit is refused for the room's height, what stands on its worktop too (rises), "" when it is not: one
  // too high already (where it stands now, from) may still be moved, as it is no worse off.
  higher(unit, from) {
    const top = (u) => Math.max(u.z1, this.rises(u)?.z[1] ?? -Infinity), z1 = top(unit);
    if (z1 <= this.spec.room.height + EPS || from && top(this.placedAt(from).unit) > z1 - EPS) return "";
    return unit.z1 > this.spec.room.height + EPS ? "It is higher than the room" : `Its ${this.rises(unit).what} is higher than the room`;
  }

  // bodies are a unit's volumes where it stands (sunk there; bodiesOf, as it is given): of a corner unit of two walls in
  // its corner, the parts it fills of the floor along both (cornerParts).
  bodies(line, at, unit) { return this.bodiesOf(line, at, this.sunk(line, at, unit)); }
  bodiesOf(line, at, unit) {
    const bend = unit.kind.two_walls && this.bendOf(line, at, unit.width);
    return unit.volumes.flatMap((v) => (bend ? this.cornerParts(line, bend, unit.width, unit.kind.corner, v.back, v.front) : [footprint(line, at, unit.width, v.back, v.front)])
      .map((outline) => ({ outline, z0: v.z0, z1: v.z1 })));
  }

  // bendOf is the corner a corner unit of two walls so wide stands in from a start on a line, as the server has it
  // (plan.Analysis.cornered): at an end of a wall where it and the wall round it meet square inside the room, the wall
  // round it (round) and whether that is the line's end (hi), else its start; null where it stands in no such corner.
  bendOf(line, at, width) {
    if (line.wall < 0) return null;
    const n = this.walls.length;
    if (line.square.hi && Math.abs(at + width - line.length) < this.touching) return { round: this.walls[(line.wall + 1) % n], hi: true };
    if (line.square.lo && Math.abs(at) < this.touching) return { round: this.walls[(line.wall + n - 1) % n], hi: false };
    return null;
  }

  // cornerParts are the convex parts of the floor a corner unit of two walls of a shape takes in its corner (bend) between
  // two distances from both walls (plan.Placed.Parts), as far along each as it is wide: of an L-shaped one each arm, of a
  // diagonal one the whole, its slant across the corner from the front of one arm to the other's.
  cornerParts(line, { hi }, w, shape, b, f) {
    const corner = { origin: at(line, hi ? line.length : 0), dir: hi ? { x: -line.dir.x, y: -line.dir.y } : line.dir, normal: line.normal };
    const of = (points) => counterClockwise(points.map(([u, t]) => at(corner, u, t)));
    if (shape === "diagonal") return [of([[w, b], [b, b], [b, w], [f, w], [w, f]])];
    return [of([[b, b], [w, b], [w, f], [b, f]]), of([[b, b], [f, b], [f, w], [b, w]])];
  }

  // floors are the floor a unit as standing has it takes, as convex outlines (floorOf; plan.Placed.Parts): of a corner
  // unit of two walls in its corner its arms, or the arms with the slant between them; floorOut is how much of them is
  // out of the room: of one in a recess (sunk), what is before its wall, the rest being in the recess, none when it is
  // all in it (plan.within).
  floors(o) {
    const bend = o.unit.kind.two_walls && this.bendOf(o.line, o.s0, o.width);
    return bend ? this.cornerParts(o.line, bend, o.width, o.unit.kind.corner, o.unit.back, o.unit.front) : [floorOf(o)];
  }
  floorOut(o, walls) {
    const back = o.unit.setback ? Math.max(o.unit.back, 0) : o.unit.back;
    if (o.unit.front - back < 1e-9) return 0;
    return this.floors({ ...o, unit: { ...o.unit, back } }).reduce((out, floor) => out + this.outOf(floor, this.tolerance.unit, false, walls), 0);
  }

  // standing are units ({run, index, line, at, unit}) where they stand or hang in the room together: each with
  // its name (id), its stretch of the line and its bodies, sunk where it stands in a recess, and a chimney hood at the
  // height the hobs under it, as they stand, ask for (plan.hangHood).
  standing(units) {
    const all = units.map(({ at, ...o }) => ({ ...o, unit: this.sunk(o.line, at, o.unit), id: unitId(o), s0: at, s1: at + o.unit.width, width: o.unit.width }));
    const { above_gas, above_electric, height } = this.catalog.kitchen.hood;
    return all.map((o) => {
      let { unit } = o;
      if (unit.kind.chimney) {
        unit = this.unit(unit.module); // from where it hangs with no hob: the one it hung over may be gone
        const wants = all.filter((hob) => this.covers(o, hob)).map((hob) => hob.unit.z1 + (this.model(hob.unit.module).fuel === "gas" ? above_gas : above_electric));
        if (wants.length) {
          const z0 = Math.min(Math.max(...wants), unit.z1 - height);
          unit = { ...unit, z0, volumes: [{ ...unit.volumes[0], z0 }] };
        }
      }
      return { ...o, unit, bodies: this.bodies(o.line, o.s0, unit) };
    });
  }

  // covers says whether a hood hangs over a hob (plan.covers), each on its own line: over its top, along half the
  // narrower of the two or more. Both are units as standing has them.
  covers(hood, hob) {
    if (hob.unit.kind.holds !== "hob") return false;
    const top = this.cutout(hob), over = this.strip(bodyOf(hood), hob.line, ...top.t);
    return Math.min(top.s[1], Math.max(...over)) - Math.max(top.s[0], Math.min(...over)) >= Math.min(top.s[1] - top.s[0], hood.width) / 2 - EPS;
  }

  // cutout is where a hob or sink sits (plan.OnTop): along the line (s) and out from it (t), in the middle of the
  // worktop as large as there is room for, or the whole top of a cooker.
  cutout({ s0, s1, width, unit: { kind, module, gap, front } }) {
    const { forward, aside } = this.sits, edge = kind.holds === "sink" ? this.sits.sink_edge : this.sits.edge;
    if (kind.own) return { s: [s0 + aside, s1 - aside], t: [gap, front] };
    const model = this.model(module), s = (s0 + s1) / 2, t = (gap + front) / 2 + forward;
    const wide = Math.min(model.width, width - edge) / 2, deep = Math.min(model.depth / 2, front - t - edge / 2);
    return { s: [s - wide, s + wide], t: [t - deep, t + deep] };
  }

  // onWorktop is what stands on a unit's worktop and the room it takes (plan.Placed.onWorktop), where the unit stands,
  // including when a neighbour pushes it aside: a sink's tap (what: "tap"), a hob's top, its glass and a gas one's
  // grates, in the top of a cooker (what: "top"); no bodies on another unit.
  onWorktop(o) {
    const rises = this.rises(o.unit), ref = refOf(o);
    if (!rises) return { ref, bodies: [] };
    const at = this.cutout(o), [z0, z1] = rises.z;
    if (rises.what === "top") return { ref, what: "top", bodies: [{ outline: footprint(o.line, at.s[0], at.s[1] - at.s[0], ...at.t), z0, z1 }] };
    const { behind, radius, reach } = this.tap, s = (at.s[0] + at.s[1]) / 2, back = at.t[0], t = Math.max(back - behind, this.proud + radius);
    return { ref, what: "tap", bodies: [{ outline: footprint(o.line, s - radius, 2 * radius, t - radius, back + reach), z0, z1 }] };
  }

  // rises is what stands on a unit's worktop (onWorktop) and from how high to how high it rises (z), null for a unit with
  // nothing on it (plan.Placed.taps, plan.Placed.hobTop).
  rises(unit) {
    const { holds, own } = unit.kind;
    if (holds === "sink") return { what: "tap", z: [unit.z1, unit.z1 + this.tap.height] };
    if (holds !== "hob") return null;
    const z0 = unit.z1 - (own ? this.sits.thick : 0);
    return { what: "top", z: [z0, z0 + (this.model(unit.module).fuel === "gas" ? this.sits.rise_gas : this.sits.rise)] };
  }

  // model is the appliance a unit holds, null for one that holds none.
  model(module) {
    const { holds } = this.kind(module.kind);
    return holds ? this.option(holds, this.modelOf(module)) : null;
  }

  offered(kind, own) { return offeredOf(this.catalog, this.space, kind, own); }
  option(kind, id) { return optionOf(this.catalog, kind, id); }

  // topOf is how high a kind that may hang at a height of its own is built, hung from one (bottom; plan.Placed.Top): a
  // shelf's board's top (catalog.Kitchen.BoardTop), a rail's. Its distance from the ceiling is measured to it.
  topOf(kind, bottom) { return bottom + (kind.shelf ? this.catalog.kitchen.wall_cabinet.shelf : kind.sizes[kind.model].height); }

  // limits are the sizes a module may be given on a line (none: a wall's), [least, most] each, its kind's (catalog.Module.Limits): null for the height when
  // something else sets it, and for the distance to a wall off the walls; how high it may hang (bottom) for one that may
  // hang at a height of its own, up to its top at the ceiling, else null. A corner unit of two walls keeps room
  // for its doors (as catalog.Load checks its widths and plan.Analysis its sizes): each arm as long as it is deep and
  // sizes.corner_front more.
  limits(module, line = null) {
    const kind = this.kind(module.kind), of = kind.limits;
    const limits = { width: of.width, depth: of.depth, height: kind.height_by ? null : of.height,
      gap: line?.wall < 0 || kind.two_walls ? null : [0, this.sizes.wall_gap], bottom: kind.lowest ? [kind.lowest, this.spec.room.height - this.topOf(kind, 0)] : null };
    if (kind.two_walls) {
      const front = this.sizes.corner_front, depth = module.depth || this.comes(module).depth;
      limits.width = [Math.max(limits.width[0], depth + front), limits.width[1]];
      limits.depth = [limits.depth[0], Math.min(limits.depth[1], module.width - front)];
    }
    return limits;
  }

  // hungFrom is a module hung from a height (bottom), as high or as low as it may (limits); one that hangs where it comes
  // is as it is.
  hungFrom(module, bottom) {
    const { bottom: range } = this.limits(module);
    if (!range) return module;
    const { bottom: _, ...rest } = module, from = nano(clamp(bottom, range));
    return near(from, this.comes(module).bottom) ? rest : { ...rest, bottom: from };
  }

  // widths are the quick picks of a module's width: those its kind comes in that have room for its model,
  // in order; none for a filler and for an appliance standing on its own, which comes as its model is.
  widths(module) {
    const least = Math.max(this.comes(module).least, this.limits(module).width[0]); // a corner unit's arms room for its doors
    return (this.kind(module.kind).widths || []).filter((w) => w >= least - EPS);
  }

  // withModel is a module holding another model: as wide as it is if that fits the model, else as the
  // narrowest pick that does; an appliance on its own comes in its new model's sizes. It is null for a model that
  // its kind does not take.
  withModel(module, model) {
    if (!this.kind(module.kind).models?.includes(model)) return null;
    const { depth, height, ...rest } = module, next = { ...module, model };
    if (this.kind(module.kind).own) return { ...rest, model, width: this.comes(next).width };
    return { ...next, width: module.width >= this.comes(next).least - EPS ? module.width : this.widths(next)[0] };
  }

  // ofKind is a module turned into another kind of its row: as wide as it is where that kind comes so, else
  // as the nearest it comes in, with its model where the kind takes it, and as far off its wall but into a corner. A
  // corner unit given another shape of corner keeps the sizes it has where the shape may have them (limits). Of its own
  // kind it is itself.
  ofKind(module, id) {
    if (id === module.kind) return module;
    const kind = this.kind(id), next = { kind: id, at: module.at, width: module.width, ...(module.gap && !kind.two_walls ? { gap: module.gap } : {}),
      ...(kind.lowest && kind.rail === this.kind(module.kind).rail && module.bottom >= kind.lowest - EPS ? { bottom: module.bottom } : {}) };
    if (kind.models?.includes(module.model)) next.model = module.model;
    if (kind.row === "base" && module.height && !kind.height_by) next.height = module.height;
    if (kind.corner && this.kind(module.kind).corner) {
      const shaped = { ...next, ...("depth" in module ? { depth: module.depth } : {}), ...("height" in module && !kind.height_by ? { height: module.height } : {}) };
      const limits = this.limits(shaped), holds = (key) => !(key in shaped) || !limits[key] || shaped[key] >= limits[key][0] - EPS && shaped[key] <= limits[key][1] + EPS;
      if (["width", "depth", "height"].every(holds)) return shaped;
    }
    return { ...next, width: kind.own ? this.comes(next).width : this.widthAt(next, module.width) };
  }

  // widthAt is the width a unit dragged to want becomes: the nearest quick pick; with none, or fine, any on
  // the grid within its limits.
  widthAt(module, want, fine = false) {
    const widths = this.widths(module);
    if (widths.length && !fine) return widths.reduce((a, b) => (Math.abs(b - want) < Math.abs(a - want) ? b : a));
    return clamp(this.cell(want, fine), this.limits(module).width);
  }

  // nextWidth is a width a step up or down: the next quick pick that way, past the last of them a cell of the
  // grid on, within the module's limits.
  nextWidth(module, step) {
    const widths = this.widths(module).filter((w) => (w - module.width) * step > EPS);
    if (widths.length) return step > 0 ? widths[0] : widths.at(-1);
    return clamp(this.cell(module.width + step * this.edit.grid), this.limits(module).width);
  }

  // ---- Lines: what a unit stands along -----------------------------------------------------------------------

  // wallLines are the room's walls (named: their names and lengths) as lines a unit can stand along, with the run
  // standing there and whether each end is a square corner of the room inside it (square: lo at its start, hi at its end).
  wallLines(named) {
    return edges(this.outline).map(([a, b], i) => {
      const { name, length, prev_square: lo, next_square: hi } = named[i];
      const run = this.spec.runs.findIndex((r) => r.wall === i);
      return { key: keyOf({ type: "wall", index: i }), wall: i, name, run: run >= 0 ? run : null, length, square: { lo, hi }, ...frame(a, { x: (b.x - a.x) / length, y: (b.y - a.y) / length }) };
    });
  }

  // freeLine is the line of an island from its origin at an angle (none in the plan: 0), or of a unit placed freely
  // (free: that of the run, for one in the plan): with the overhang behind its worktops, none for one placed freely.
  // offWall is that line where no line is yet, for a unit's sizes off the walls.
  freeLine(origin, angle = 0, run = null, free = this.placedFreely(run)) {
    return { key: run == null ? "island:new" : `run:${run}`, wall: -1, run, length: Infinity, angle, free, overhang: free ? 0 : this.overhang, ...frame(origin, direction(angle)) };
  }
  offWall(free = false) { return this.freeLine({ x: 0, y: 0 }, 0, null, free); }

  // lineOf is the line a run stands along.
  lineOf(run) {
    const { wall, origin, angle } = this.spec.runs[run];
    return wall < 0 ? this.freeLine(origin, angle, run) : { ...this.walls[wall], run };
  }

  // lines are the lines a unit can go on: the walls, and for one standing on the floor the islands; a unit placed freely
  // stands alone, and no other goes beside it.
  lines(floor) {
    return floor ? [...this.walls, ...this.spec.runs.flatMap((run, r) => (run.wall < 0 && !run.free ? [this.lineOf(r)] : []))] : this.walls;
  }

  // along says whether a unit stands along a line: at the same wall, in whichever of its runs, or in the same
  // island.
  along(line, o) { return line.wall >= 0 ? o.line.wall === line.wall : line.run != null && o.run === line.run; }

  // ---- What is in the way -------------------------------------------------------------------------------------

  // A plan may come with things that run into each other: made by an earlier version, by other rules, or by hand in
  // its file. That is an issue of the plan and stops no one from working on it: a thing is refused a place only for
  // what it runs into there and does not where it stands now, and for reaching farther out of the room than it does.

  // had is what a thing of the plan runs into where it stands, by their names (into), and how much of its floor is out
  // of the room (out), by its own name: nothing for a new one.
  had(id) {
    if (!this.known.has(id)) {
      const unit = this.units.find((o) => o.id === id), piece = this.pieces.find((p) => p.id === id), exact = this.tolerance;
      const into = unit ? this.meets(unit, this.units.filter((o) => o !== unit)) : piece ? this.clashes(piece, this.pieces.filter((p) => p !== piece)) : [];
      this.tolerance = this.loose; // what it had is had as the plan has it, whatever is being looked for
      const out = unit ? this.floorOut(unit) : piece ? this.pieceOut(piece) : 0;
      this.tolerance = exact;
      this.known.set(id, { into: new Set(into.map((other) => other.id)), out });
    }
    return this.known.get(id);
  }

  // exactly is what check finds with nothing let past the room's walls (tolerance): pushed looks for the place up
  // against a wall so, not a tolerance into it.
  exactly(check) {
    this.tolerance = { ...this.loose, unit: 0, furniture: 0 };
    try { return check(); } finally { this.tolerance = this.loose; }
  }

  // conflict keeps the actual objects that cause a refusal. An old overlap is allowed by its id,
  // even when the plan contains several objects of the same kind.
  conflict(part, others, strict = false) {
    const { into, out } = this.had(strict ? "" : part.id);
    const walls = [], outside = part.unit ? this.floorOut(part, walls) : this.pieceOut(part, walls);
    const hits = others.filter((o) => !into.has(o.id)), beyond = outside > out + EPS;
    return hits.length || beyond ? { part, hits, walls: beyond ? walls : [] } : null;
  }

  // name is the class of a thing on the plan or in the tray.
  name(ref) {
    if (ref.type === "wall") return `Wall ${this.walls[ref.index].name}`;
    if (ref.type === "corner") return `Corner ${cornerName(ref.index, this.walls.length)}`;
    if (ref.type === "module") return this.kind(this.moduleAt(ref).kind).name;
    if (ref.type === "opening") return this.called[ref.index];
    if (ref.type === "run") return "Island";
    const { kind, model } = this.itemOf(ref);
    if (kind === "small" || kind === "piece") return this.option(kind, model).name;
    return className(this.catalog, ref.type === "chair" ? SEATS[kind].seat : kind === "dining" ? "table" : kind);
  }

  // describe works on a single piece, so a chair that stops its table is named in its own right.
  describe(part) {
    if (part.unit) return part.unit.kind.name;
    const seat = part.name === "chair";
    return this.name({ type: seat ? "chair" : "item", item: part.item }) + (seat && part.chair >= 0 ? ` ${part.chair + 1}` : "");
  }

  // explain names the first obstruction and marks every distinct object in the way. Window glass
  // and sill refer to the same window, a fixture to its unit or opening. A new piece has no reference.
  explain(conflicts, moving = null) {
    const blockers = [];
    const mark = (other) => {
      const ref = other.ref ? refOf(other.ref) : typeof other.item === "object" ? null : refOf(other);
      if (ref && !partOf(ref, moving)) blockers.push(ref);
      return ref;
    };
    let why = "", outside = "", support = "";
    for (const { part, hits, walls } of conflicts.filter(Boolean)) {
      const name = this.describe(part);
      if (walls.length) {
        blockers.push(...walls);
        outside ||= `${name} would extend outside the room at wall ${this.walls[walls[0].index].name}`;
      }
      for (const other of hits) {
        if (other.id === unheld(part)) {
          support = ON_NOTHING;
          const [first] = other.obstacles.map(mark).filter(Boolean);
          if (first) support += `. The wall brackets are blocked by the ${this.name(first).toLowerCase()}`;
          continue;
        }
        if (other.legsMeet) { why ||= "The legs of the bar counter would overlap"; continue; }
        if (other.high) { why ||= `${name} would be higher than the room`; continue; }
        if (other.unhung) {
          const [hole] = other.unhung;
          blockers.push(...other.unhung);
          why ||= hole ? `${name} would hang over the ${this.name(hole).toLowerCase()}, where there is no wall` : `${name} hangs on a wall: its whole back goes against one`;
          continue;
        }
        mark(other);
        if (why) continue;
        if (other.ref) why = `${name} would hit ${other.name}`;
        else if (other.clear) {
          const what = `the ${other.what.toLowerCase()} on wall ${this.walls[other.wall].name}`;
          why = other.clear === "passage" ? `${name} would block the passage at ${what}` : `${name} needs more clearance from ${what}`;
        } else {
          const obstacle = this.describe(other), seat = other.name === "chair" && other.chair >= 0;
          const where = other.line?.wall >= 0 ? ` on wall ${other.line.name}` : "";
          const what = seat ? obstacle : `${name === obstacle && !other.unit ? "another" : "the"} ${obstacle.toLowerCase()}`;
          why = `${name} would overlap ${what}${where}`;
        }
      }
    }
    if (why || outside) return noRoom(why || outside, blockers);
    return support ? refused(support, blockers) : CLEAR;
  }

  // tangled says whether a unit of the plan runs into anything, or past an end of its wall.
  get tangled() {
    this.knot ??= this.units.some((o) => this.had(o.id).into.size || this.had(o.id).out || o.s0 < this.ends(o.line).lo - EPS || o.s1 > this.ends(o.line).hi + EPS);
    return this.knot;
  }

  // ends are those of a line: an island's has none.
  ends({ wall, length }) { return wall < 0 ? { lo: -Infinity, hi: Infinity } : { lo: 0, hi: length }; }

  // bounds are how far along a line a unit may stand: between the line's ends, or, for one standing on it already (own),
  // as far past them as it stands now and no farther.
  bounds(line, own = null) {
    const { lo, hi } = this.ends(line), now = own && this.placedAt(own);
    return now && this.along(line, now) ? { lo: Math.min(lo, now.s0), hi: Math.max(hi, now.s1) } : { lo, hi };
  }

  // occupants are the units along a line that a unit has to keep clear of: those that would run into it side by side,
  // both as they stand on the line (one sunk in a recess may come out of it, another go into it: sideBySide), without the
  // one excluded and those passed over (by their names); of units, as they may come to hang, or as they are. A corner
  // unit of two walls is in its corner, where nothing moves it: an obstacle.
  occupants(line, unit, exclude, over = NONE, units = this.units) {
    return units.filter((o) => this.along(line, o) && !o.unit.kind.two_walls && !same(o, exclude) && !over.has(o.id) && sideBySide(o.unit, unit));
  }

  // obstacles are the stretches of a line a unit may not take: what the openings keep clear (of a unit at a wall, with
  // the clearance round it; of one standing free, free, their bodies), the units not along it (the corner unit of the
  // run round the corner, a wall cabinet in the corner), what stands on the worktop of a unit that does not step aside
  // for it (a raised sink's tap under a wall cabinet: onWorktop) and the furniture, each where it is as high as the unit
  // and reaches into its depth (a corner unit of two walls along it too); none for those passed over (by their names);
  // of units, as for occupants.
  obstacles(line, unit, exclude, over = NONE, units = this.units) {
    const others = units.filter((o) => !same(o, exclude) && !over.has(o.id)), steps = new Set(this.occupants(line, unit, exclude, over, units));
    const bodies = [...others.filter((o) => !this.along(line, o) || o.unit.kind.two_walls).flatMap((o) => o.bodies), ...others.filter((o) => !steps.has(o)).flatMap((o) => this.onWorktop(o).bodies),
      ...this.pieces.flatMap((o) => (over.has(o.id) ? [] : o.bodies))];
    const out = [], kept = this.keepouts.filter((keep) => !over.has(keep.id));
    if (line.wall >= 0 && !unit.free) out.push(...kept.map((keep) => this.takes(keep, line, unit)).filter(Boolean));
    else bodies.push(...kept.filter((keep) => line.wall >= 0 || !this.letsFree(keep, line, unit, local(line, middle(keep.body.outline)).s - unit.width / 2)).map((keep) => keep.body));
    for (const body of bodies) {
      const stretch = this.reach(line, unit, body);
      if (stretch) out.push(stretch);
    }
    return [...out, ...this.wallsBefore(line, unit.front)];
  }
  // wallsBefore are the stretches of a line's wall another wall of the room comes before, no further out than something
  // stands (front): by a corner sharper than a right angle, or where the room is narrower (plan.Analysis.wallsBefore).
  wallsBefore(line, front) {
    if (line.wall < 0) return [];
    return this.walls.filter((other) => other.wall !== line.wall).map((other) => this.strip([at(other, 0), at(other, other.length)], line, 0, front))
      .filter((s) => s.length && Math.max(...s) - Math.min(...s) > EPS).map((s) => ({ lo: Math.min(...s), hi: Math.max(...s) }));
  }

  // lets says whether what an opening keeps clear lets a unit of a line stand in it, and the clearance the unit keeps
  // round it if not (the opening kind's: catalog.OpeningKind.Clearance; plan.Analysis.lets): a window lets a base unit
  // standing at its wall (an arm of a corner unit of two walls by the other arm too: arms) stand before its glass and its
  // sill, its worktop warned of instead; a recess's or an arch's mouth lets what stands on the floor stand before it or in
  // it, not what hangs.
  lets(keep, line, unit) {
    const { clearance } = keep;
    if (keep.clear === "recess" || keep.clear === "open") return { lets: !!unit.floor, clearance };
    if (keep.clear !== "light") return { lets: false, clearance };
    return { lets: unit.kind.row === "base" && (keep.wall === line.wall || keep.wall === unit.round), clearance };
  }
  // letsFree says whether what an opening keeps clear lets a unit standing free on a line stand in it, the unit starting
  // so far along the line (plan.Analysis.lets): a window lets a base unit standing at its wall (wallAt) as it lets the
  // units of that wall's run; nothing else does.
  letsFree(keep, line, unit, s0) {
    if (keep.clear !== "light") return false;
    const wall = this.wallAt(line, { s0, width: unit.width, unit });
    return !!wall && this.lets(keep, wall.line, unit).lets;
  }

  // arms are a unit as standing has it at each wall it stands at (plan.Placed.Arms): itself; a corner unit of two walls in
  // its corner also as a unit of the wall round it, from the corner as far as it is wide, each with the other's wall
  // (round). What an opening asks of the units of its wall it asks of these.
  arms(o) {
    const bend = o.unit.kind.two_walls && this.bendOf(o.line, o.s0, o.width);
    if (!bend) return [o];
    const { round, hi } = bend, s0 = hi ? 0 : round.length - o.width;
    return [{ ...o, unit: { ...o.unit, round: round.wall } }, { ...o, line: round, s0, s1: s0 + o.width, unit: { ...o.unit, round: o.line.wall } }];
  }

  // takes is the stretch of a wall a keepout takes from a unit, with the clearance round it (lets: guarded, cleared),
  // null when the two are nowhere in each other's way. A window's glass has no depth: in its way are the units of its
  // own wall.
  takes(keep, line, unit) {
    const { lets, clearance } = this.lets(keep, line, unit);
    if (lets || keep.flat && keep.wall !== line.wall) return null;
    const stretch = this.reach(line, this.guarded(unit, clearance, keep.flat), keep.body);
    return stretch && this.cleared(stretch, clearance);
  }

  // guarded is a unit at a wall as far round it as what an opening keeps clear stays off it (plan.takes): each volume
  // to a clearance before its front (which cleared keeps at its sides), or, from a window's glass (flat), however far
  // it stands off its wall. guardOf is that room of a unit where it stands, as bodies.
  guarded(unit, clearance, flat = false) {
    return { ...unit, volumes: unit.volumes.map((v) => (flat ? { ...v, back: -Infinity, front: Infinity } : { ...v, front: v.front + clearance })) };
  }
  guardOf({ line, s0, s1, unit }, clearance) {
    const { lo, hi } = this.cleared({ lo: s0, hi: s1 }, clearance);
    return this.guarded(unit, clearance).volumes.map(({ back, front, z0, z1 }) => ({ outline: footprint(line, lo, hi - lo, back, front), z0, z1 }));
  }

  // keepingWays is the place a search (find, of a layout) gives something new with the ways through the arches kept clear
  // as those through the doors are, else the one it gives anywhere: things may stand before an arch, but none is put there
  // unasked while there is room elsewhere, as no arrangement puts one (plan.arches).
  keepingWays(find) {
    const ways = this.spec.room.openings.flatMap((o, opening) => (this.catalog.openings[o.kind].clear === "open" ? this.keepoutsOf(o, 0, true).map((keep) => ({ ...keep, id: `way:${opening}`, opening })) : []));
    const placed = ways.length ? find(Object.assign(Object.create(this), { keepouts: [...this.keepouts, ...ways], known: new Map(), knot: undefined })) : null;
    return placed && placed.ok !== false ? placed : find(this);
  }

  // cleared is a stretch of a wall with a clearance at either side.
  cleared({ lo, hi }, clearance) { return { lo: lo - clearance, hi: hi + clearance }; }

  // clearOff is how far off its wall a unit on the floor stands clear of a radiator in its way at a place on the wall
  // (plan.Analysis.clearOff), 0 when none is or no distance it may stand off clears it.
  clearOff(line, module, x) {
    if (line.wall < 0) return 0;
    const unit = this.unitOn(module, line), inWay = (u) => (keep) => this.inWay(keep, line, u, x, x + u.width);
    if (!unit.floor) return 0;
    const keep = this.keepouts.find((k) => k.clear === "body" && k.wall === line.wall && inWay(unit)(k));
    if (!keep) return 0;
    const gap = local(line, keep.zone.Origin).t + keep.zone.Depth;
    return gap <= this.sizes.wall_gap + EPS && !this.keepouts.some(inWay(this.unitOn({ ...module, gap }, line))) ? gap : 0;
  }

  // inWay says whether a unit at a wall from s0 to s1 is in the way of what an opening keeps clear (plan.inWayOf).
  inWay(keep, line, unit, s0, s1) { const cut = this.takes(keep, line, unit); return !!cut && shares(s0, s1, cut.lo, cut.hi); }

  // keepout is one of what an opening keeps clear (plan.Keepout) as placing reads it: with its name, whether it is
  // flat (a window's glass, of no depth) and the room it takes.
  keepout(keep, id = "") { return { ...keep, id, flat: !keep.zone.Depth, body: { outline: rectCorners(keep.zone), z0: keep.from, z1: keep.to } }; }

  // keepoutsOf are what an opening keeps clear where it is (plan.keepouts): a door's the floor one walks
  // through it on, from the floor to the ceiling, as deep as a leaf opening into the room sweeps, else as a walkway or as
  // it is wide (plan.passage), an arch's its mouth alone, but where it asks for a place of its own (wanted) that floor too;
  // a window's the wall along its glass and, at its back in a recess (back: recessed, unless given), the
  // glass and its sill, proud of it, from the sill up (span); a radiator's its own room; a recess's its mouth.
  keepoutsOf(opening, back = this.recessed(opening), wanted = false) {
    const { kind, wall, width } = opening, { name: what, clear, clearance } = this.catalog.openings[kind], { rules } = this.catalog.kitchen;
    const span = this.span(opening), keep = (depth, { z0, z1 }, as = clear) => this.keepout({ zone: this.zoneOf(opening, depth), wall, from: z0, to: z1, what, clear: as, clearance, top: span.z1 });
    if (clear === "passage" || clear === "open" && wanted) return [keep([0, swingsIn(opening) ? width : Math.min(width, rules.walkway)], { z0: 0, z1: this.spec.room.height }, "passage")];
    if (clear === "light") return [keep([0, 0], span), keep([-back, this.proud - back], span)];
    if (clear === "recess" || clear === "open") return [keep([0, 0], span)];
    return clear === "body" ? [keep(this.depthOf(opening, back), span)] : [];
  }

  // zoneOf is the floor of an opening's stretch of its wall between two distances from its line (t0, t1; depthOf).
  zoneOf({ wall, offset, width }, [t0, t1]) { const line = this.walls[wall]; return { Origin: at(line, offset, t0), Dir: line.dir, Length: width, Depth: t1 - t0 }; }

  // nicheFor is the place in the plan's openings of the recess (a niche) an opening stands in, at its back (plan.NicheOf):
  // the first of its wall but itself (its place, index) that holds it; -1 for none, and for a recess, a door or an arch,
  // which stand in none (inside). recessed is how far behind its wall that puts it (plan.Recessed), nicheDepth how deep a
  // recess goes (plan.NicheDepth): its own depth, else its kind's.
  nicheFor(opening, index = this.spec.room.openings.indexOf(opening)) {
    if (!this.inside(opening)) return -1;
    return this.spec.room.openings.findIndex((n, i) => i !== index && this.holds(n, opening));
  }
  recessed(opening) { const n = this.nicheFor(opening); return n < 0 ? 0 : this.nicheDepth(this.spec.room.openings[n]); }
  nicheDepth({ kind, depth }) { return depth || this.catalog.openings[kind].depth; }

  // holds says whether a recess (n) holds an opening whole: its stretch of their wall and its heights. inside says whether
  // an opening is of a kind that may stand in one.
  holds(n, opening) {
    const { z0, z1 } = this.span(opening), { offset, width } = opening;
    return this.catalog.openings[n.kind].clear === "recess" && n.wall === opening.wall && n.offset <= offset + EPS && offset + width <= n.offset + n.width + EPS &&
      n.sill <= z0 + EPS && z1 <= n.sill + n.height + EPS;
  }
  inside({ kind }) { const { clear, walked } = this.catalog.openings[kind]; return clear !== "recess" && !walked; }

  // arranged is a plan as an arrangement goes by it: all of it but its sockets and switches, which a kitchen is not laid
  // out anew for, as the plan leaves their advice out of an arrangement's score (plateAdvice).
  arranged(spec) {
    return JSON.stringify({ ...spec, room: { ...spec.room, openings: spec.room.openings.filter((o) => this.catalog.openings[o.kind].clear !== "plate") } });
  }

  // space is the kind of room the plan is of (spaces.yaml), furnished whether it is one of things placed freely, no kitchen.
  // free is what a room whose corners are moved by hand may be (rooms.yaml, with the id of its shape), null in a catalog
  // without it; longest is how long a wall of it may be at most, from corner to corner of the largest room there is.
  get space() { return spaceOf(this.catalog, this.spec.space); }
  get furnished() { return this.space?.planner === "furniture"; }
  get free() { const shape = this.space?.shapes.find((s) => s.free); return shape ? { id: shape.id, ...shape.free, longest: shape.free.across * Math.SQRT2 } : null; }

  // refits is what the server takes everything at the walls along by (plan.Refit), once the room (spec's) is another than
  // it was (before): of a room of furniture in other sizes; of an outline changed by hand (reshaped: outline.js, with the
  // room its walls are of, was, and where they are now, to, where those are not the ones of before). null for any other
  // change.
  refits({ room: before }, spec, reshaped) {
    const { room } = spec, text = JSON.stringify;
    if (!reshaped) return this.furnished && before.shape === room.shape && text(before.sizes) !== text(room.sizes) ? { spec, was: before } : null;
    const { was = before, to = reshaped.walls } = reshaped;
    return alike(was.outline || this.outline, room.outline) ? null : { spec, was, to };
  }

  // handmade says whether what stands in the room was put together by hand: that stays as its walls are changed, while what
  // the planner arranged gives way to them and is laid out anew.
  get handmade() { return !!this.spec.edited; }

  // splitting is what a wall leaves for one more corner (outline.js, splitSpot): between which places from its start (ends),
  // as far from its own as a wall is long at least; what it has whole, each from where to where along it (lo, hi) with its
  // reference, and through(s), which of those a place is in: an opening, and, put there by hand, a unit, one placed freely
  // at the wall too (atWalls), or a thing that hangs. parts(s) is which of those a place is in where they give way.
  splitting(index) {
    const line = this.walls[index], openings = this.spec.room.openings.flatMap((o, i) => (o.wall === index ? [{ lo: o.offset, hi: o.offset + o.width, ref: { type: "opening", index: i } }] : []));
    const units = this.atWalls.filter((o) => o.line.wall === index).map((o) => ({ lo: o.s0, hi: o.s1, ref: { type: "module", run: o.run, index: o.index } }));
    const hung = this.thingsAt(line).filter((p) => p.hangs).map(({ lo, hi, item }) => ({ lo, hi, ref: { type: "item", item } }));
    const standing = [...units, ...hung], whole = [...openings, ...(this.handmade ? standing : [])], within = (all) => (s) => all.find(({ lo, hi }) => s > lo + EPS && s < hi - EPS);
    return { ends: [this.free.wall, line.length - this.free.wall], whole, through: within(whole), parts: within(this.handmade ? [] : standing) };
  }
  // placesAt are places along a wall by their distances from the corner the plan measures from.
  placesAt(index, distances) { return distances.map((distance) => this.startAt(this.walls[index], distance, 0)); }

  // hosts are the places of the recesses of a line's wall an opening (its place, index) could stand in: each that would
  // hold it from its start. guests, of a recess, are the places of the openings of the wall it would hold from theirs, but
  // those that go with it (moving).
  hosts(line, opening, index = -1) {
    if (!this.inside(opening)) return [];
    return this.spec.room.openings.flatMap((n, i) => (i !== index && this.holds(n, { ...opening, wall: line.wall, offset: n.offset }) ? [i] : []));
  }
  guests(line, recess, moving) {
    if (this.catalog.openings[recess.kind].clear !== "recess") return [];
    return this.spec.room.openings.flatMap((o, i) => (!moving.has(i) && o.wall === line.wall && this.inside(o) && this.holds({ ...recess, wall: line.wall, offset: o.offset }, o) ? [i] : []));
  }

  // inNiche are the places in the plan's openings of what stands at the back of a recess (its place).
  inNiche(index) { return this.spec.room.openings.flatMap((o, i) => (this.nicheFor(o, i) === index ? [i] : [])); }

  // sweptOf is the floor a door's leaf sweeps opening into the room (plan.Opening.Sweep): its hinges, then the arc between
  // where it is shut and where it stands open, counter-clockwise (from shut for hinges at its start, from open for hinges
  // at its end), as finely as an ellipse is drawn; null for any other opening.
  sweptOf(opening) {
    if (!swingsIn(opening)) return null;
    const { wall, offset, width, hinge } = opening, line = this.walls[wall], hinges = hinge ? offset + width : offset, steps = this.ellipseCorners / 4;
    const arc = Array.from({ length: steps + 1 }, (_, i) => { const turn = direction((90 * i) / steps); return at(line, hinges + (hinge ? -width : width) * turn.x, width * turn.y); });
    return [at(line, hinges), ...(hinge ? arc.reverse() : arc)];
  }

  // keptOff are the stretches of a wall that an opening on it may not share for one of its keepouts (keepoutsOf,
  // wherever along the wall) to be clear of a unit or a piece of furniture (o), as meets and clashes have it: a unit of the
  // wall with the clearance at its sides where the keepout meets it (takes: the same wherever along the wall, as for a
  // window's glass, which meets no unit of another wall); where the keepout would reach into the room round a unit of
  // another wall (guardOf), or into each body of one standing free (unless it lets it: letsFree) or of furniture (a bar counter's top before a window
  // too, where the server would only warn). A unit at the walls is so taken by each of its arms (arms; keptOffBy, one of
  // them), the stretch from the first to the last. null where nowhere.
  keptOff(line, keep, o) {
    if (o.name === "thing" && this.letsThing(o, keep)) return [];
    if (o.line?.wall >= 0) return [hull(this.arms(o).map((arm) => this.keptOffBy(line, keep, arm)))];
    if (o.unit && this.letsFree(keep, o.line, o.unit, o.s0)) return []; // standing free at the wall, as its units may
    return o.bodies.map((body) => this.keptOffBy(line, keep, { bodies: [body] }));
  }
  keptOffBy(line, keep, o) {
    const wall = o.line?.wall >= 0, { lets, clearance } = wall ? this.lets(keep, o.line, o.unit) : {};
    if (lets) return null;
    if (wall && (keep.flat || o.line.wall === line.wall)) return this.takes(keep, o.line, o.unit) && this.cleared({ lo: o.s0, hi: o.s1 }, clearance);
    const t0 = local(line, keep.zone.Origin).t, opening = { volumes: [{ back: t0, front: t0 + keep.zone.Depth, z0: keep.from, z1: keep.to }] };
    return hull((wall ? this.guardOf(o, clearance) : o.bodies).map((body) => this.reach(line, opening, body)));
  }

  // reach is the stretch of a line where a body is as high as a unit standing along it and reaches into its depth; null
  // when it does not.
  reach(line, unit, body) {
    let lo = Infinity, hi = -Infinity;
    for (const v of unit.volumes) {
      if (!high(v, body)) continue;
      for (const s of this.strip(body.outline, line, v.back, v.front)) { lo = Math.min(lo, s); hi = Math.max(hi, s); }
    }
    return lo <= hi ? { lo, hi } : null;
  }

  // strip is how far along a line the part of an outline between two distances from it goes: the places of its
  // corners; none when the outline is not there.
  strip(outline, line, back, front) {
    const out = [];
    edges(outline.map((p) => local(line, p))).forEach(([p, q]) => {
      if (p.t > back + EPS && p.t < front - EPS) out.push(p.s);
      for (const edge of [back + EPS, front - EPS]) if ((p.t - edge) * (q.t - edge) < 0) out.push(p.s + ((q.s - p.s) * (edge - p.t)) / (q.t - p.t));
    });
    return out;
  }

  // openings are the doors and windows (and what else stands in the wall) of a line's wall, as stretches.
  openings(line) {
    return line.wall < 0 ? [] : this.spec.room.openings.filter((o) => o.wall === line.wall).map((o) => ({ lo: o.offset, hi: o.offset + o.width }));
  }

  // unitPlacement checks the units where they would stand, including neighbours that step aside
  // and hoods whose height changes. A unit cannot leave a supported counter on nothing.
  unitPlacement(placed, strict = false) {
    const rest = toStand(this.units.filter((o) => !placed.some((p) => same(o, p))));
    const all = this.standing([...placed, ...rest]), hung = (o) => !o.unit.kind.chimney || near(o.unit.z0, this.placedAt(o).unit.z0);
    const still = all.slice(placed.length).filter(hung), moved = all.filter((o) => !still.includes(o));
    const conflicts = moved.map((o, i) => this.unitConflict(o, [...still, ...moved.slice(0, i)], strict));
    if (conflicts.some(Boolean)) return this.explain(conflicts, refOf(moved[0]));
    return this.counterImpact(all, this.pieces, moved);
  }

  unitConflict(o, units, strict = false, pieces = this.pieces, keepouts = this.keepouts) {
    return this.conflict(o, this.meets(o, units, pieces, keepouts), strict);
  }

  // Check counters that stayed put against the whole proposed layout. The counter
  // being edited is checked directly by clashes. Existing faults may remain.
  counterImpact(units, pieces, moved = []) {
    const counters = this.counters.filter((p) => pieces.includes(p));
    if (!counters.length) return CLEAR;
    const tops = moved.map((o) => this.onWorktop(o)).filter((top) => top.bodies.length);
    const fixtures = moved.length ? [...this.fixtures.filter((f) => !moved.some((o) => same(o, f.ref))), ...tops] : this.fixtures;
    const hits = [], left = [];
    let hit = null;
    for (const counter of counters) {
      const top = tops.find((top) => collide(top.bodies, counter.bodies) && !this.fixtures.some((f) => same(f.ref, top.ref) && collide(f.bodies, counter.bodies)));
      if (top) hits.push(refOf(counter)), hit ||= top;
      if (!this.held(counter, pieces, { units, fixtures }) && this.held(counter, this.pieces)) left.push(counter);
    }
    if (hits.length) return refused(`The ${hit.what === "tap" ? "sink tap" : "hob"} would hit the bar counter`, [...hits, ...left.map(refOf)]);
    if (!left.length) return CLEAR;
    const why = left[0].bracketed ? "That would block the last wall bracket supporting the bar counter" : LEFT_ON_NOTHING;
    return { ...refused(why, left.map(refOf)), unsupported: true };
  }

  // meets are what a unit as standing has it runs into: what the openings keep clear (keepouts: all), the
  // furniture (pieces: all), and of the units given, what stands on a unit's worktop taken as the unit's (onWorktop;
  // plan.checkFit).
  meets(o, units, pieces = this.pieces, keepouts = this.keepouts) {
    const { line, bodies } = o, kept = (keep) => (line.wall < 0 ? collide(bodies, [keep.body]) && !this.letsFree(keep, line, o.unit, o.s0) : this.arms(o).some((arm) => this.inWay(keep, arm.line, arm.unit, arm.s0, arm.s1)));
    const top = (u) => this.onWorktop(u).bodies, own = top(o);
    return [...keepouts.filter(kept), ...pieces.filter((p) => collide(bodies, p.bodies)),
      ...units.filter((u) => collide(bodies, u.bodies) || collide(bodies, top(u)) || collide(own, u.bodies))];
  }

  // outOf is how much of a convex outline, or with oval of the ellipse in a rectangle given by its corners, is out of the
  // room, in square metres: 0 for one that is within it.
  outOf(corners, tolerance, oval = false, walls) {
    if (this.within(corners, tolerance, oval, walls)) return 0;
    return Math.max(2 * EPS, outside(oval ? this.oval(corners) : corners, this.outline));
  }

  // within says whether a convex outline, or with oval the ellipse in a rectangle given by its corners, is inside the room,
  // up to a tolerance (inset).
  within(corners, tolerance, oval = false, walls) {
    const own = inset(corners, tolerance), outline = oval ? this.oval(own) : own;
    if (this.contains(outline)) return true;
    if (walls) {
      // Use finite wall segments, including the sides of a concave corner. A fast drag
      // may have taken the whole footprint outside, past the nearest wall.
      const crossed = edges(this.outline).flatMap((edge, i) => overlap(outline, edge) ? [i] : []);
      if (!crossed.length) crossed.push(nearestOn(this.outline, middle(own), false).edge);
      for (const index of crossed) walls.push({ type: "wall", index });
    }
    return false;
  }

  // contains says whether a convex outline, counter-clockwise, is inside the room (geom.Polygon.ContainsOutline).
  contains(outline) {
    const walls = edges(this.outline);
    return outline.every((p) => inside(this.outline, p)) && !this.outline.some((p) => strictlyInside(outline, p)) &&
      !edges(outline).some(([p, q]) => walls.some(([a, b]) => crossing(p, q, a, b)));
  }

  // ---- Where a unit goes --------------------------------------------------------------------------------------

  // target is the line a unit would go on for a point of the floor, and where along it the point is: the nearest
  // wall or island, by the floor its units take. Null for a unit of the floor over the open floor, far from them
  // all: it would stand free there; and for one placed freely (from), which goes where it is put and nowhere else. One
  // standing free on its own is no island to go to itself.
  target(point, unit, from = null) {
    if (from && this.placedFreely(from.run)) return null;
    const own = from && this.spec.runs[from.run], alone = from && this.alone(from.run);
    let best = null;
    for (const line of this.lines(unit.floor)) {
      if (alone && line.run === from.run) continue;
      const found = this.reached(line, point, unit, from);
      if (!best || found.aim < best.aim) best = found;
    }
    if (unit.floor && best.away >= this.edit.island && inside(this.outline, point)) return null;
    // Moved along its own wall it stays in its run.
    return own && best.line.wall >= 0 && own.wall === best.line.wall ? { ...best, line: this.lineOf(from.run) } : best;
  }

  // reached is how far a point is from the floor of a line (away, 0 over it) and where along the line it is: an
  // island's whole floor, at a wall that the unit itself would take anywhere along it and that of the units there. aim
  // tells two lines as far from it apart.
  reached(line, point, unit, from) {
    const { s, t } = local(line, point), wall = line.wall >= 0;
    const there = wall && unit.floor ? this.units.filter((o) => o.unit.floor && this.along(line, o) && !same(o, from)).map((o) => ({ s0: o.s0, s1: o.s1, t0: o.unit.back, t1: o.unit.front })) : [];
    const { lo, hi } = this.ends(line);
    return [wall ? { s0: lo, s1: hi, t0: 0, t1: unit.front } : this.islandBox(line.run), ...there].map(({ s0, s1, t0, t1 }) => {
      const away = Math.hypot(beyond(s, s0, s1), beyond(t, t0, t1));
      return { line, s, away, aim: away + Math.abs(t - (t0 + t1) / 2) * 0.01 };
    }).reduce((a, b) => (b.aim < a.aim ? b : a));
  }

  // snap moves a wanted start x of a unit to a neighbour's edge, a wall's end, an obstacle's or an opening's
  // edge within the magnet, or else to the grid from the line's start. fine: the fine grid, no magnet.
  snap(line, width, x, others, obstacles, metresPerPixel, fine) {
    const { lo, hi } = this.ends(line), edges = [lo, hi].filter(Number.isFinite);
    for (const o of others) edges.push(o.s0, o.s1);
    for (const o of [...obstacles, ...this.openings(line)]) edges.push(o.lo, o.hi);
    return this.edgeOrGrid(edges, width, x, metresPerPixel, fine);
  }

  // magnetAt is how far the magnet reaches, in metres, where a pixel covers so many; none on the fine grid.
  magnetAt(metresPerPixel, fine) { return fine ? 0 : this.edit.magnet * metresPerPixel; }

  // edgeOrGrid is where a stretch of a width wanted from x starts: its start or its end at the nearest
  // edge within the magnet, or at one of the starts given, else on the grid from the line's start. fine: the fine grid, no
  // magnet.
  edgeOrGrid(edges, width, x, metresPerPixel, fine, starts = []) {
    const magnet = this.magnetAt(metresPerPixel, fine);
    let best = null;
    for (const [candidate, edge] of [...edges.flatMap((edge) => [[edge, edge], [edge - width, edge]]), ...starts.map((start) => [start, null])]) {
      const d = Math.abs(candidate - x);
      if (d <= magnet && (!best || d < best.d)) best = { x: candidate, d, edge };
    }
    if (best) return { x: best.x, edge: best.edge };
    return { x: this.cell(x, fine), edge: null };
  }

  // offsets are the starts an opening may have along its wall: [least, most].
  offsets({ wall, width }) { return this.startLimits(this.walls[wall], width); }

  // startLimits are the starts a thing so wide may have along a line: within its bounds, a unit standing there (own)
  // as far out as it stands now.
  startLimits(line, width, own = null) { return starts(this.bounds(line, own), width); }

  // corner is the corner of each wall the plan measures along it from, as seen from the room (plan.Spec.Corner): the
  // left one, unless the plan says the right, where a wall starts.
  get corner() { return this.spec.measure_from === "right" ? "right" : "left"; }

  // near is how far the nearer end of a stretch from lo to hi along a line is from that corner (plan.Spec.Near); along
  // an island's line, which has no corners, its start.
  near(line, lo, hi) { return line.wall >= 0 && this.corner === "left" ? line.length - hi : lo; }

  // startAt is near's inverse: the start of a stretch so wide whose nearer end is a distance from that corner.
  startAt(line, distance, width) { return line.wall >= 0 && this.corner === "left" ? line.length - distance - width : distance; }

  // nearLimits are the distances from that corner a stretch so wide may be at, of the starts it may have [least, most].
  nearLimits(line, [lo, hi], width) { return [this.near(line, lo, lo + width), this.near(line, hi, hi + width)].sort((a, b) => a - b); }

  // slideOpening is where an opening goes along its wall for a wanted start x: lined up with the wall's ends
  // and the other openings' edges within the magnet, else on the grid, never past the wall's ends; with the
  // measures from it to the ends. Units do not stop it: one it ends up in front of is an issue of the plan,
  // as when its offset is typed. slide is that of an opening as given (index: its place in the plan, -1 for a new one).
  slideOpening(index, x, metresPerPixel, fine) { return this.slide(this.spec.room.openings[index], index, x, metresPerPixel, fine); }
  slide(opening, index, x, metresPerPixel, fine) {
    const line = this.walls[opening.wall], { lo, hi } = this.ends(line);
    const edges = [lo, hi];
    this.spec.room.openings.forEach((o, i) => { if (i !== index && o.wall === opening.wall) edges.push(o.offset, o.offset + o.width); });
    const at = clamp(this.edgeOrGrid(edges, opening.width, x, metresPerPixel, fine).x, this.offsets(opening)), end = at + opening.width;
    const labels = [{ s: (lo + at) / 2, length: at - lo }, { s: (end + hi) / 2, length: hi - end }].filter((l) => l.length > EPS);
    return { line, at, width: opening.width, labels };
  }

  // A socket or a switch is a plate on the wall (plate: whether an opening is one). plateAt is where one (index: its place
  // in the plan, -1 for a new one) goes on a line's wall with its middle s along it and z up, no z for the height it has:
  // along the wall as any opening (slide), up and down it in line with the height a new one comes at and the plates there
  // within the magnet, else on the grid; never past the floor or the ceiling. The opening as it is there, and the measures.
  plate(opening) { return this.catalog.openings[opening.kind].clear === "plate"; }
  plateAt(opening, index, line, { s, z }, metresPerPixel, fine) {
    const { width, height, kind } = opening, there = this.spec.room.openings.filter((o, i) => i !== index && o.wall === line.wall && this.plate(o));
    const { at: offset, labels } = this.slide({ ...opening, wall: line.wall }, index, s - width / 2, metresPerPixel, fine);
    const up = z === undefined ? opening.sill : this.edgeOrGrid([this.catalog.openings[kind].sill, ...there.map((o) => o.sill)], 0, z - height / 2, metresPerPixel, fine).x;
    return { ok: true, line, labels, opening: { ...opening, wall: line.wall, offset, sill: clamp(up, [0, this.spec.room.height - height]) } };
  }

  // framed is a plate with these in its frame (gangs: their kinds, from the left as seen from the room, from the top of an
  // upright one): of the kind it has while that is among them, else of the first's, in a frame as long as they are made
  // (frames). reframed is that of one in the plan (its place): as large as it is while as many go the same way in it, else
  // with its left end and its bottom where they are, or the nearest to there the wall has room beside the other openings,
  // else over or under one of them, the nearest height with room, in the recess it stands in if it does; null where it has
  // none.
  framed(opening, gangs, upright = false) {
    const kind = this.gangKind(opening, gangs), across = this.catalog.openings[kind].height, long = this.frames[kind][gangs.length - 1];
    return { ...opening, kind, gangs, upright, width: upright ? across : long, height: upright ? long : across };
  }
  gangKind({ kind }, gangs) { return gangs.includes(kind) ? kind : gangs[0]; }
  reframed(index, gangs, upright) {
    const { openings, height } = this.spec.room, was = openings[index], line = this.walls[was.wall], host = this.nicheFor(was, index);
    if (gangs.length === was.gangs.length && upright === !!was.upright) return { ...was, kind: this.gangKind(was, gangs), gangs };
    const to = this.framed(was, gangs, upright), left = was.offset + was.width - to.width, { z0, z1 } = host < 0 ? { z0: 0, z1: height } : this.span(openings[host]);
    if (to.height > z1 - z0 + EPS) return null;
    const sills = openings.flatMap((o, i) => { if (i === index || i === host || o.wall !== was.wall) return []; const { z0, z1 } = this.span(o); return [z1, z0 - to.height]; });
    const off = (sill) => Math.abs(sill - was.sill), nearest = (values, from) => values.sort((a, b) => Math.abs(a - from) - Math.abs(b - from));
    for (const sill of [clamp(was.sill, [z0, Math.max(z0, z1 - to.height)]), ...nearest(sills.filter((sill) => beyond(sill, z0, z1 - to.height) < EPS), was.sill)]) {
      let free = startsIn(this.roomOn(line, { ...to, sill, offset: left }, index, [], host), to.width);
      if (host >= 0) free = both(free, [{ lo: openings[host].offset, hi: openings[host].offset + openings[host].width - to.width }]);
      const [offset] = nearest(free.map(({ lo, hi }) => clamp(left, [lo, Math.max(lo, hi)])), left);
      if (offset !== undefined) return { ...to, sill, offset };
    }
    return null;
  }

  // plateSpot is where a new one goes: a socket over a worktop at a wall, one placed freely there too, in the middle of the longest stretch there clear
  // of what stands or hangs before it and of the sinks and the hobs (rules.socket_to_sink, socket_to_hob, as
  // plan.checkPlates has them); a switch by a door, on its handle side first, or by an arch where no door has room for it
  // (rules.switch_to_door). In a room of furniture none goes behind what would hide it, nor by a bath or a shower
  // (furniture.yaml, rules: socket_to_wet, wet_up_to), and a socket goes in the middle of the longest stretch left. Where
  // there is no such place, where a wall has room for any opening (openingSpot).
  plateSpot(opening) {
    const { width, kind } = opening, { socket_to_sink: sink, socket_to_hob: hob, switch_to_door: door } = this.catalog.kitchen.rules;
    const before = { volumes: [{ ...this.span(opening), back: 0, front: this.sizes.wall_gap }] }, hides = (item) => ["bar", "bench"].includes(item.kind) || item.kind === "piece" && this.furniture(item).hides;
    const fixed = this.solids.filter(({ ref }) => ref?.type === "module" || ref?.type === "item" && hides(this.spec.items[ref.item]));
    const { socket_to_wet: splash, wet_up_to: dry } = this.catalog.rules, things = this.pieces.filter((p) => p.name === "thing"), wets = things.filter((p) => this.span(opening).z0 < dry && this.furniture(this.itemOf(p)).wet);
    const damp = (line) => wets.flatMap((p) => p.floors).map((floor) => floor.map((q) => local(line, q))).filter((floor) => Math.min(...floor.map((q) => q.t)) < splash)
      .map((floor) => { const [lo, hi] = spanOf(floor, (q) => q.s); return { lo: lo - splash - width, hi: hi + splash }; });
    const startsOn = (line) => without(startsIn(this.roomOn(line, opening, -1, []), width),
      [...fixed.flatMap((o) => o.bodies).map((body) => this.reach(line, before, body)).filter(Boolean).map(({ lo, hi }) => ({ lo: lo - width, hi })), ...damp(line)]);
    if (kind === "switch") {
      const ways = this.spec.room.openings.filter((o) => this.catalog.openings[o.kind].walked), leaf = (o) => Number(this.catalog.openings[o.kind].clear === "passage");
      for (const { wall, offset, width: wide, hinge } of ways.sort((a, b) => leaf(b) - leaf(a))) {
        const sides = [offset + wide + door, offset - door - width], places = hinge ? sides.reverse() : sides; // the handle's first
        const at = places.find((s) => startsOn(this.walls[wall]).some(({ lo, hi }) => lo - EPS <= s && s <= hi + EPS));
        if (at !== undefined) return { wall, offset: at };
      }
      return this.openingSpot(opening);
    }
    const stand = this.atWalls;
    const longest = (of) => this.walls.flatMap((line) => of(line).map(({ lo, hi }) => ({ lo, hi, wall: line.wall }))).reduce((best, s) => (best && best.hi - best.lo >= s.hi - s.lo - EPS ? best : s), null);
    const over = longest((line) => {
      const here = stand.filter((o) => o.line.wall === line.wall), tops = merged(here.filter((o) => o.unit.kind.row === "base").map((o) => ({ lo: o.s0, hi: o.s1 })));
      const wet = here.flatMap((o) => {
        const keep = { sink, hob }[o.unit.kind.holds];
        if (!keep || this.span(opening).z1 <= o.unit.z1 + this.touching) return []; // under its top: nothing gets to it
        const { s: [lo, hi] } = this.cutout(o);
        return [{ lo: lo - keep - width, hi: hi + keep }];
      });
      return without(both(startsOn(line), startsIn(tops, width)), wet);
    }) || things.length > 0 && longest(startsOn);
    return over ? { wall: over.wall, offset: clamp(this.cell((over.lo + over.hi) / 2), [over.lo, over.hi]) } : this.openingSpot(opening);
  }

  // span is how high an opening is in its wall: from the floor to the ceiling for one of a kind that has no height. depthOf
  // is how far off its wall it is, from and to (plan.Stands, plan.Radiator, plan.Riser): a recess from its back; one
  // through the wall in the wall's thickness, one standing before it (a radiator, a riser, a socket's or a switch's plate)
  // from its standoff, as deep as it is (a riser as deep as it is wide), each further back by the recess it stands in
  // (back: recessed, unless given).
  span({ kind, sill, height }) { return this.catalog.openings[kind].height ? { z0: sill, z1: sill + height } : { z0: 0, z1: this.spec.room.height }; }
  depthOf(opening, back = this.recessed(opening)) {
    const { through, depth, standoff, clear } = this.catalog.openings[opening.kind];
    if (clear === "recess") return [-this.nicheDepth(opening), 0];
    return through ? [-this.catalog.wall_thickness - back, -back] : [standoff - back, standoff + (depth || opening.width) - back];
  }

  // openingSpot is where a new opening goes, on the walls given (all): the middle of the longest stretch of a wall, between
  // its ends, free of the other openings it cannot share the wall with or that are in its way or it in theirs (blocking:
  // a radiator and a door, on any wall), and with nothing in what it keeps clear (keptOff: the units, the furniture);
  // where no wall has one, with no unit in it (furniture moves easily); else free of the openings alone. An arch looks so
  // for a place with the way through it clear (keepoutsOf, wanted), though things may stand there; that is given up
  // before the units are, what hangs on the wall staying off it. At each of those
  // steps it goes at the wall, else at the back of a recess that holds it whole (hosts), within it. A recess may go round
  // an opening it would hold (guests), never across part of one; one that is moved goes where what stands at its back
  // (carried, their places) has room as far along it as now, clear of those it would go round as well. A door opening into the room goes where its leaf has room to
  // open (swingOf), unless no such stretch has a start for that: what is given up last at each of those steps, never for
  // a unit or furniture in its way. null when no stretch is long enough. index is its own place in the plan when it is
  // there already.
  openingSpot(opening, walls = this.walls.map((line) => line.wall), index = -1, carried = []) {
    const { width } = opening, { openings } = this.spec.room, moving = new Set([index, ...carried]);
    // stretches are those of a line it may take, each from a start it may have to as far as it reaches from the last.
    const stretches = (line, occupants, host, wanted) => {
      const guests = this.guests(line, opening, moving), skip = new Set([...moving, ...guests]);
      let at = startsIn(this.roomOn(line, opening, index, occupants, host, skip, wanted), width);
      if (host >= 0) at = both(at, [{ lo: openings[host].offset, hi: openings[host].offset + openings[host].width - width }]);
      at = without(at, guests.flatMap((g) => { const { offset, width: wide } = openings[g]; return [{ lo: offset - width, hi: offset + wide - width }, { lo: offset, hi: offset + wide }]; }));
      for (const c of carried) {
        const o = openings[c], by = o.offset - opening.offset;
        at = both(at, startsIn(this.roomOn(line, { ...o, wall: line.wall }, c, occupants, index, moving), o.width).map(({ lo, hi }) => ({ lo: lo - by, hi: hi - by })));
      }
      return at.map(({ lo, hi }) => ({ lo, hi: hi + width, line }));
    };
    const open = this.catalog.openings[opening.kind].clear === "open", tries = [[[...this.units, ...this.pieces], true], [this.units, true], [this.units, false], [[], true], [[], false]];
    for (const [occupants, wanted] of tries.filter(([, wanted]) => wanted || open)) for (const hosted of [false, true]) {
      const free = walls.map((wall) => this.walls[wall]).flatMap((line) => (hosted ? this.hosts(line, opening, index) : [-1]).flatMap((host) => stretches(line, occupants, host, wanted)));
      for (const leaf of swingsIn(opening) ? [true, false] : [false]) {
        let best = null;
        for (const { lo, hi, line } of free) {
          if (hi - lo <= (best?.length || 0) + EPS) continue;
          const middle = clamp(this.cell((lo + hi - width) / 2), starts({ lo, hi }, width));
          const offset = leaf ? this.swingOf({ ...opening, wall: line.wall }, { lo, hi }, middle) : middle;
          if (offset !== null) best = { length: hi - lo, wall: line.wall, offset };
        }
        if (best) return { wall: best.wall, offset: best.offset };
      }
    }
    return null;
  }

  // roomOn are the stretches of a line's wall an opening may take (its place in the plan, index, when it is there): free
  // of the other openings it cannot share the wall with or that are in its way or it in theirs (blocking), and with none
  // of the occupants in what it keeps clear (keptOff). A recess at its heights is one of those it cannot share the wall
  // with, but for the one it stands in (host, the place of that recess; -1 for none): what it keeps clear is of one at
  // its back there, else of one at the wall. A unit standing sunk in that recess that would stand less deep with it at
  // its back (shallower) is in its way only where it would not stand clear so of the occupants and of what the openings
  // would keep clear then, its own there, not where it was; each as it would stand without it there (unmoored). A recess goes into no other
  // behind an inside corner at their heights, nor into another part of the room behind its wall, past touching
  // (plan.Analysis.checkOpenings). Those given (skip, their
  // places) are not in its way. fitsAt says whether one
  // may be where it is, of the units and the furniture as well: at the wall, or at the back of a recess that holds it
  // whole (nicheFor), never half in one.
  roomOn(line, opening, index, occupants, host = -1, skip = NONE, wanted = false) {
    const { openings } = this.spec.room, through = (o) => this.catalog.openings[o.kind].through, own = this.span(opening), recess = (o) => this.catalog.openings[o.kind].clear === "recess";
    let behind = null; // what a recess takes behind its wall, up to touching (plan.Touching)
    if (recess(opening)) { const [back, front] = this.depthOf(opening); behind = { volumes: [{ ...own, back: back + this.touching, front: front - this.touching }] }; }
    // Moved out of the recess it stands in on its own (not with that recess), it leaves the units there as they would stand without it.
    const was = openings[index], gone = was && this.backOf(was) && !skip.has(this.nicheFor(was, index)) ? new Set([index]) : NONE, standing = occupants.map((o) => this.unmoored(o, gone));
    const back = host < 0 ? 0 : this.nicheDepth(openings[host]), shallower = this.shallower(line, opening, host, standing, skip, gone);
    const keeps = this.keepoutsOf({ ...opening, wall: line.wall, offset: 0 }, back, wanted), others = this.keepouts.filter((other) => other.opening !== index);
    const units = standing.filter((o) => !this.pieces.includes(o)), pieces = standing.filter((o) => this.pieces.includes(o));
    const past = (at) => (at && at.hi - at.lo > 2 * this.touching ? { lo: at.lo + this.touching, hi: at.hi - this.touching } : null);
    const corner = (o) => past(this.reach(line, behind, { outline: inset(rectCorners(this.zoneOf(o, this.depthOf(o))), this.touching), ...this.span(o) }));
    const room = () => merged(edges(this.outline).map((wall) => this.reach(line, behind, { outline: wall, z0: 0, z1: this.spec.room.height })).filter(Boolean)).map(past);
    const taken = [...openings.filter((o, i) => i !== index && i !== host && !skip.has(i) && o !== opening && o.wall === line.wall && (through(o) && through(opening) || high(this.span(o), own))).map((o) => ({ lo: o.offset, hi: o.offset + o.width })),
      ...keeps.flatMap((keep) => others.filter((other) => blocking(keep, other)).flatMap((other) => this.keptOff(line, keep, { bodies: [other.body] }))),
      ...(through(opening) || recess(opening) ? pieces.filter((o) => o.hangs && shares(own.z0, own.z1, o.base, o.height)).map((o) => this.behindOf(line, o)) : []),
      ...standing.filter((o) => !shallower.some((c) => c.o === o)).flatMap((o) => keeps.flatMap((keep) => this.keptOff(line, keep, o))),
      ...shallower.filter(({ o, there }) => this.unitConflict(there, units.filter((u) => u !== o), false, pieces, [...others, ...this.keepoutsOf({ ...opening, wall: line.wall, offset: o.s0 }, back)])),
      ...(behind ? openings.filter((o, i) => i !== index && !skip.has(i) && o.wall !== line.wall && recess(o)).map(corner) : []),
      ...(behind ? room() : [])].filter(Boolean);
    return this.freeStretches(this.ends(line), taken);
  }
  // behindOf is the stretch of a line's wall behind what hangs on it, null for what hangs on another.
  behindOf(line, piece) {
    const wall = this.backWall(piece.corners);
    return wall?.line.wall === line.wall ? { lo: wall.s, hi: wall.s + wall.width } : null;
  }
  fitsAt(opening, index = -1) {
    const { offset, width } = opening, host = this.nicheFor(opening, index);
    return this.roomOn(this.walls[opening.wall], opening, index, [...this.units, ...this.pieces], host).some(({ lo, hi }) => lo <= offset + EPS && offset + width <= hi + EPS);
  }

  // swingOf is where in a free stretch of a wall a door whose leaf opens into the room goes, wanted at a start: there when
  // its leaf sweeps the floor within the walls from there (sweptOf; plan's check of openings), else at the start nearest
  // it from which it does, of the stretch's ends and the grid between them (the one the middle of a stretch is put on),
  // else the fine grid (the cells a door moves in with Alt). null when there is none.
  swingOf(opening, stretch, wanted) {
    const clear = (offset) => this.contains(this.sweptOf({ ...opening, offset }));
    if (clear(wanted)) return wanted;
    const [first, last] = starts(stretch, opening.width);
    for (const step of [this.edit.grid, this.edit.fine]) {
      const tried = [first, last];
      for (let k = Math.ceil((first + EPS) / step); k * step < last - EPS; k++) tried.push(k * step);
      const found = tried.filter(clear).sort((p, q) => Math.abs(p - wanted) - Math.abs(q - wanted) || p - q)[0];
      if (found !== undefined) return found;
    }
    return null;
  }

  // taken is how much of a wall openings in it take side by side, those that share a stretch of it or touch as one
  // (plan.together).
  taken(openings) {
    return merged(openings.map(({ offset, width }) => ({ lo: offset, hi: offset + width + this.touching }))).reduce((sum, { lo, hi }) => sum + hi - lo - this.touching, 0);
  }

  // freeStretches are the stretches of a line between its ends (lo and hi) that none of the obstacles takes, in order.
  freeStretches({ lo, hi }, obstacles) {
    const free = [];
    let from = lo;
    for (const o of [...obstacles].sort((a, b) => a.lo - b.lo)) {
      if (from >= hi) break;
      if (o.lo > from + EPS) free.push({ lo: from, hi: Math.min(o.lo, hi) });
      from = Math.max(from, o.hi);
    }
    if (hi > from + EPS) free.push({ lo: from, hi });
    return free;
  }

  // stretch is the free stretch of a line that a unit so wide centred at c goes into: the one c is in, else (c on an
  // obstacle, or past an end) the nearest one it fits in, else the nearest one; of two as near, the one on the right.
  // None (no room) where there is none.
  stretch(ends, obstacles, c, width) {
    const free = this.freeStretches(ends, obstacles), off = (s) => beyond(c, s.lo, s.hi);
    const nearest = (stretches) => stretches.reduce((best, s) => (best && off(best) < off(s) - EPS ? best : s), null), there = nearest(free);
    if (!there) return { lo: c, hi: c };
    return (off(there) > EPS && nearest(free.filter((s) => roomFor(s, width)))) || there;
  }

  // ways are those for a unit to stand at x on a line, the others making room for it: those on its left step left, those
  // on its right step right, as far as they need, each within the room it has itself; where one runs out of it the unit
  // moves over. What stands on the floor makes room first, then what hangs on the wall, for those too: it never pushes
  // what stands. The first way leaves each on the side its middle is on. The others send the first few of those it
  // would stand in left and the rest right, so that two units of a packed run swap; so they do with what hangs where
  // one of those comes to stand. The last let what hangs go past a unit that stays where it is. Unless strict, what
  // each already runs into where it is (had) is not in its way, nor the end of the wall it reaches past. Each way says
  // where everything goes and whether there is room (ok). A hob that goes takes the hood's height with it: after the ways
  // with the hoods as they hang come those with them as they would hang in one of the ways before. Before each way where
  // a hob goes along its line comes the same with the hood over it going with it (trailing), with all those that may go,
  // then with fewer of them, so that one that cannot go leaves the others to: whoever places the unit, dragged, a corner
  // unit put in its corner or one turned at its wall, takes the first that is clear. Of the units given (rest), standing
  // as standing has them: all but the one placed.
  *ways(line, unit, x, from, strict, rest = this.units.filter((o) => !same(o, from))) {
    const heights = (units) => JSON.stringify(units.map((o) => o.unit.z0));
    const plans = [{ unit, units: rest }], known = new Set([heights([{ unit }, ...rest])]);
    const hoods = [{ unit }, ...rest].some((o) => o.unit.kind.chimney);
    for (const plan of plans) {
      for (const way of this.waysPast(plan.units, line, plan.unit, x, from, strict)) {
        const goes = this.trailing(line, way, from, unit);
        for (const some of subsets(goes)) yield { ...way, moves: [...way.moves, ...some] };
        yield way;
        if (!hoods) continue;
        const [own, ...units] = this.standing([{ ...from, line, unit, at: way.at }, ...toStand(rest, way.moves)]);
        const key = heights([own, ...units]);
        if (known.has(key)) continue;
        known.add(key);
        plans.push({ unit: own.unit, units: rest.map((o, i) => ({ ...o, unit: units[i].unit, bodies: this.bodies(o.line, o.s0, units[i].unit) })) });
      }
    }
  }

  // waysPast are the ways with the other units as given.
  *waysPast(units, line, unit, x, from, strict) {
    const { width } = unit, centre = (o) => (o.s0 + o.s1) / 2, before = (o) => centre(o) < x + width / 2;
    const over = (id) => this.had(strict ? "" : id).into, beside = this.occupants(line, unit, from, over(unitId(from)), units), met = [...beside];
    for (const o of met) met.push(...this.occupants(line, o.unit, from, over(o.id), units).filter((p) => !met.includes(p))); // who those beside it may push in their turn
    // room is the stretch round c that what is not along the line leaves a unit (own, where it is in the plan), with the
    // ends (its bounds, unless strict) and what is in its way it was found between (bounds, blocked), the unit as it comes
    // (base); and of each recess along the line it stands sunk in (sinks), the room it has there as it stands there
    // (sunk), for the starts it has in it. roomAt is the room a unit so found has at a start.
    const room = (u, c, own) => {
      const base = u.base || u, bounds = this.bounds(line, strict ? null : own), past = over(unitId(own)), blocked = this.obstacles(line, base, from, past, units);
      const sunk = this.sinks(line, base).map(({ lo, hi, unit: there }) => {
        const ends = { lo: Math.max(bounds.lo, lo), hi: Math.min(bounds.hi, hi + base.width) };
        return { starts: { lo, hi }, ...this.stretch(ends, this.obstacles(line, there, from, past, units), c, base.width) };
      });
      return { ...this.stretch(bounds, blocked, c, base.width), bounds, blocked, sunk };
    };
    const roomAt = (o, start) => o.sunk?.find(({ starts }) => beyond(start, starts.lo, starts.hi) < EPS) || o;
    // One judged by its own bodies where it goes (loose: a turned unit's floor) has no room of its own to keep to.
    const asked = { unit, width, over: over(unitId(from)), ...(unit.loose ? { lo: -Infinity, hi: Infinity } : room(unit, x + width / 2, from)) };
    const others = met.map((o) => ({ ...o, beside: beside.includes(o), over: over(o.id), ...room(o.unit, centre(o), o) })).sort((a, b) => a.s0 - b.s0);
    const bars = (o, p) => !o.over.has(p.id) && sideBySide(p.unit, o.unit);
    // pass is where everything goes with the unit at start and left of those that may go either way on its left: what
    // moves, and how far something is out of its room (short of its start, beyond its end). What hangs has the units that
    // stay standing beside it for the ends of its room, or goes past them (hop).
    const pass = (start, hop, left, either) => {
      const moves = [], stay = () => toStand(others.filter((p) => p.unit.floor && !moves.some((m) => same(m, p))));
      const within = (o, c) => (o.unit.floor || !o.blocked ? o : this.stretch(o.bounds, [...o.blocked, ...stay().filter((p) => bars(o, p)).map((p) => ({ lo: p.s0, hi: p.s1 }))], c, o.width));
      const own = roomAt(within(asked, x + width / 2), start);
      let short = own.lo - start, beyond = start + width - own.hi;
      for (const floor of unit.floor ? [true, false] : [false]) {
        const barriers = hop && !floor ? stay() : [];
        for (const side of [-1, 1]) {
          const row = others.filter((o) => o.unit.floor === floor && (either.includes(o) ? left.includes(o) : before(o)) === side < 0);
          for (const o of side < 0 ? row.reverse() : row) { // from the unit out
            // Past the unit where it would run into that, then past those that moved to where it would run into them: a
            // deep one and a shallow one may share a place.
            const past = (p) => (side < 0 ? p.at - o.width : p.at + p.width);
            let at = o.beside ? side * Math.max(side * o.s0, side * past({ at: start, width })) : o.s0;
            for (let p; (p = [...moves, ...barriers].find((q) => bars(o, q) && shares(q.at, q.at + q.width, at, at + o.width))); ) at = past(p);
            if (near(at, o.s0)) continue;
            const has = roomAt(hop ? o : within(o, centre(o)), at);
            moves.push({ ...o, at });
            if (side < 0) short = Math.max(short, has.lo - at);
            else beyond = Math.max(beyond, at + o.width - has.hi);
          }
        }
      }
      return { at: start, moves, short, beyond };
    };
    const fit = (...sides) => {
      let way = pass(x, ...sides);
      if (way.short > EPS) way = pass(x + way.short, ...sides);
      if (way.beyond > EPS) way = pass(way.at - way.beyond, ...sides);
      return { ...way, ok: way.short <= EPS && way.beyond <= EPS };
    };
    // parted are the ways to part a group: the list of those that go left.
    const parted = (group) => {
      const nearer = group.filter(before);
      return [nearer, ...[...group, null].map((_, n) => group.slice(0, n)).filter((left) => left.length !== nearer.length || left.some((o) => !nearer.includes(o)))];
    };
    const under = others.filter((o) => o.beside && (unit.floor || !o.unit.floor) && shares(o.s0, o.s1, x, x + width)), hung = under.filter((o) => !o.unit.floor);
    for (const hop of [false, true]) for (const floor of parted(under.filter((o) => o.unit.floor))) {
      const sides = [hop, [...floor, ...hung.filter(before)], under], moves = [pass(x, ...sides), fit(...sides)].flatMap((way) => way.moves);
      const hit = others.filter((o) => !o.unit.floor && !hung.includes(o) && moves.some((p) => p.unit.floor && bars(o, p) && shares(p.at, p.at + p.width, o.s0, o.s1)));
      for (const up of parted(others.filter((o) => hung.includes(o) || hit.includes(o)))) yield fit(hop, [...floor, ...up], [...under, ...hit]);
    }
  }

  // place is where a module goes, asked to start at x on a line: what steps aside for it, and the
  // distances to what stands either side; why is the reason when it cannot. from: where it is now
  // when it moves, null for a new one. Off a wall it has no distance to it. It goes where it was asked to, clear of
  // everything or else of all but what each unit had; only then to the nearest place, again clear of everything first.
  // exact is for a place asked for by its number: a neighbour goes to its other side for it, where in a drag the unit
  // would stop at it. One that stays as and where it is stays the module it was and leaves the others so, whatever they
  // stand in.
  place(line, module, x, from = null, exact = false) {
    if (this.kind(module.kind).two_walls) return this.placeCorner(line, module, x, from);
    const candidate = this.unitOn(module, line), was = from && this.placedAt(from);
    const takes = ({ kind, module: { model }, width, volumes }) => JSON.stringify([kind.id, model, width, volumes]);
    if (was && this.along(line, was) && near(was.s0, x) && takes(candidate) === takes(this.unit(was.unit.module, line))) {
      return { line, module: was.unit.module, unit: was.unit, asked: x, at: was.s0, width: was.width, ...CLEAR, moves: [], labels: this.labels(line, was.unit, was.s0, [], from) };
    }
    const clear = this.placeBy(line, candidate, x, from, true, exact), there = (placed) => placed.ok && near(placed.at, x);
    if (there(clear) || !this.tangled) return clear;
    const eased = this.placeBy(line, candidate, x, from, false, exact);
    return there(eased) || eased.ok && !clear.ok ? eased : clear;
  }

  // placeCorner is place for a corner unit of two walls: into a square corner of the room at an end of the line, the one
  // it stands in when asked to stay where it is (x its start now), else the one nearer where it is asked to start, and no
  // other, so that it never jumps the wall; what is in its way along the wall round the corner stepping aside, then what
  // is along its own (the ways of each, the unit at the place asked for), clear of everything first. Refused off the
  // walls and at a wall with no such corner (IN_CORNER), and where there is no room.
  placeCorner(line, module, x, from) {
    const unit = this.unitOn(module, line), { width } = unit, was = from && this.placedAt(from);
    const kept = was && this.along(line, was) && near(was.s0, x) && this.bendOf(was.line, was.s0, was.width);
    const ends = kept ? [kept.hi ? line.length - width : 0] : line.wall < 0 ? [] : [[line.square.lo, 0], [line.square.hi, line.length - width]]
      .filter(([square]) => square).map(([, at]) => at).sort((p, q) => Math.abs(p - x) - Math.abs(q - x)).slice(0, 1);
    const placed = (at, moves, result) => ({ line, module: unit.module, unit, asked: x, at, width, ...result, moves, labels: result.ok ? this.labels(line, unit, at, moves, from) : [] });
    const why = this.higher(unit, from) || (ends.length ? "" : IN_CORNER);
    if (why) return placed(x, [], refused(why));
    const { run, index } = from || {}, rest = this.units.filter((o) => !same(o, from));
    let left = null; // a way with room that would leave a bar counter on nothing (placeBy)
    for (const strict of this.tangled ? [true, false] : [true]) {
      for (const at of ends) {
        const { round, hi } = this.bendOf(line, at, width), across = hi ? 0 : round.length - width;
        for (const turn of this.ways(round, { ...unit, round: line.wall }, across, from, strict, rest.filter((o) => !this.along(line, o)))) {
          if (!turn.ok || !near(turn.at, across)) continue;
          const moved = this.standing(toStand(rest, turn.moves));
          for (const way of this.ways(line, { ...unit, round: round.wall }, at, from, strict, moved)) {
            const moves = [...turn.moves, ...way.moves];
            if (!way.ok || !near(way.at, at)) continue;
            const result = this.unitPlacement([{ run, index, line, at, unit }, ...moves], strict);
            if (result.ok) return placed(at, moves, result);
            if (result.unsupported) left ||= placed(at, moves, result);
          }
        }
      }
    }
    return left || placed(ends[0], [], this.blockedUnit({ run, index, line, at: ends[0], unit }));
  }

  // A packed run can fail before the collision check. Check the whole preview, including
  // neighbours pushed past the end of their free stretch.
  blockedUnit(own, moves = [], strict = false) {
    const result = this.unitPlacement([own, ...moves], strict);
    return result.ok ? this.noStretch(own) : result;
  }

  noStretch(own) {
    const where = own.line.wall < 0 ? "the island" : `wall ${own.line.name}`;
    return noRoom(`There is no free stretch wide enough for ${this.describe(own).toLowerCase()} on ${where}`);
  }

  // Snapping found a different position. Explain what stopped a drag, step or exact
  // distance where the unit was asked to stand.
  blockedAt({ line, asked, unit }, from) {
    if (unit.kind.two_walls) return refused(IN_CORNER);
    return this.blockedUnit({ ...from, line, at: asked, unit });
  }

  // A drag or step snapped back to its starting place did not move anything. A magnet
  // on that very spot, a move to another line or, for a drag, a rearrangement is still a valid placement; a step by a
  // key (itself) moves the unit or nothing.
  moveOn(line, module, x, from, itself = false) {
    const placed = this.place(line, module, x, from), was = from && this.placedAt(from);
    if (!placed.ok || !was || !this.along(line, was) || placed.moves.length && !itself) return placed;
    const stopped = Math.abs(x - was.s0) >= SHOWN && Math.abs(placed.at - was.s0) < SHOWN && near(placed.unit.z0, was.unit.z0);
    return stopped ? { ...placed, ...this.blockedAt(placed, from) } : placed;
  }

  // placeBy is place's search for a unit as it stands on the line (candidate, unitOn), clear of everything (strict) or not.
  placeBy(line, candidate, x, from, strict, exact) {
    const { run, index } = from || {}, own = { run, index, line, at: x, unit: candidate };
    const rest = toStand(this.units), hung = (at) => this.hanging(own, at, rest);
    let unit = hung(x);
    // The first way with room for all is the one to take, unless it has the unit far from where it was asked to (for an
    // exact place, anywhere else) and another has it nearer. Test each arrangement as a whole (unitPlacement).
    const off = (way) => Math.abs(way.at - x), far = exact ? EPS : unit.width / 2;
    let first = null, best = null, left = null;
    for (const found of this.ways(line, unit, x, from, strict)) {
      first ||= found;
      if (!found.ok || best && off(found) > off(best) - EPS) continue;
      const result = this.unitPlacement([{ ...own, at: found.at }, ...found.moves], strict);
      if (!result.ok) {
        if (found === first) first = { ...found, result };
        if (result.unsupported) left ||= { ...found, result };
        continue;
      }
      best = found;
      if (off(best) < far) break;
    }
    const { at, moves, result: refusal } = best || left || first;
    unit = hung(at); // a hood over another hob, or over none, than where it was asked to
    const high = this.higher(unit, from);
    const result = high ? refused(high) : best ? CLEAR : refusal || this.blockedUnit({ ...own, at }, moves, strict);
    return { line, module: candidate.module, unit, asked: x, at, width: unit.width, ...result, moves, labels: this.labels(line, unit, at, moves, from) };
  }

  // trailing are the moves of each hood (a chimney one or a hood cabinet) that may go with a way: one that hangs over a
  // hob going (the unit placed, a hob itself, from where it was, or one stepping aside) goes with it (trail).
  trailing(line, way, from, unit) {
    const was = unit.kind.holds === "hob" && from && this.placedAt(from);
    return this.trail([...way.moves, ...(was ? [{ ...was, line, at: way.at }] : [])], from);
  }

  // trail are the moves of each hood that goes with hobs going (goes: each with its line and start there): one that
  // hangs over a hob of its line, or of its wall standing at it (against: one standing free there), goes with it as far
  // along, where it hangs over no hob there that stays or goes otherwise (covers, as the units stand now) and goes no
  // further than a move of its own could take it (startLimits); one whose hob leaves its wall stays.
  trail(goes, from = null) {
    if (!goes.some((g) => g.unit.kind.holds === "hob")) return [];
    const under = (hood, hob) => (this.along(hood.line, hob) || hood.line.wall >= 0 && this.against(hob)?.line.wall === hood.line.wall) && this.covers(hood, hob);
    const by = (hob) => {
      const to = goes.find((g) => same(g, hob));
      if (!to) return 0;
      if (sameLine(to.line, hob.line)) return to.at - hob.s0;
      const was = this.against(hob), now = this.against({ ...hob, line: to.line, s0: to.at, s1: to.at + hob.width });
      return was && now?.line.wall === was.line.wall ? now.s0 - was.s0 : NaN;
    };
    return this.units.flatMap((hood) => {
      if (hood.unit.kind.holds !== "hood" || same(hood, from) || goes.some((g) => same(g, hood))) return [];
      const moved = this.units.filter((hob) => hob.unit.kind.holds === "hob" && under(hood, hob)).map(by), at = hood.s0 + moved[0];
      const [lo, hi] = this.startLimits(hood.line, hood.width, hood);
      return moved.length && moved.every((d) => near(d, moved[0])) && !near(moved[0], 0) && at > lo - EPS && at < hi + EPS ? [{ ...hood, at }] : [];
    });
  }

  // hanging is a unit ({run, index, line, unit}) as it hangs at a start on its line among the others (rest, as standing
  // takes them): a chimney hood at the height the hobs under it there ask for, anything else as it is.
  hanging(own, at, rest = toStand(this.units)) {
    return own.unit.kind.chimney ? this.standing([{ ...own, at }, ...rest])[0].unit : own.unit;
  }

  // labels are the free stretches either side of a placed unit, as it stands there (sunk): to its neighbours, the
  // obstacles, the other walls (wallsIn) or the wall's ends.
  labels(line, unit, at, moves, exclude) {
    unit = this.sunk(line, at, unit);
    const end = at + unit.width;
    let { lo: left, hi: right } = this.ends(line);
    const consider = (lo, hi) => {
      if (hi <= at + EPS && hi > left) left = hi;
      if (lo >= end - EPS && lo < right) right = lo;
    };
    for (const o of this.occupants(line, unit, exclude)) {
      const s0 = startOf(o, moves);
      consider(s0, s0 + o.width);
    }
    for (const o of [...this.obstacles(line, unit, exclude), ...this.wallsIn(line, unit)]) consider(o.lo, o.hi);
    const out = [];
    if (Number.isFinite(left) && at - left > SHOWN) out.push({ s: (left + at) / 2, length: at - left });
    if (Number.isFinite(right) && right - end > SHOWN) out.push({ s: (end + right) / 2, length: right - end });
    return out;
  }

  // drag is where a module goes for a pointer at a point of the floor: on the line given, else the
  // nearest, its grabbed point under the pointer, snapped, the others stepping aside; a floor unit over
  // the room's floor far from every wall's units and every island stands free there. It is held grab along
  // its width and behind (the middle of its depth when not said) behind its front. A caller that has found where
  // it goes says so: the line, or free; and how high a unit that may hang at a height of its own is held (low, its
  // bottom: heightFor), which goes over or under another such one it is dropped on (stacked).
  drag({ module, from, grab, behind, point, metresPerPixel, fine, line: on = null, free = false, low = null }) {
    const over = free ? null : on ? { line: on, s: local(on, point).s } : this.target(point, this.unit(module), from);
    if (!over) return this.newIsland(point, module, from, { grab, behind, magnet: this.magnetAt(metresPerPixel, fine) }, fine);
    const { line, s } = over;
    if (low !== null) module = this.hungFrom(module, this.heightFor(line, module, low, from, metresPerPixel, fine));
    const unit = this.unitOn(module, line), beside = [...this.occupants(line, unit, from), ...(unit.kind.lowest ? this.hungAlong(line, from) : [])];
    const snapped = this.snap(line, unit.width, s - grab, beside, this.obstacles(line, unit, from), metresPerPixel, fine);
    const placed = this.moveOn(line, this.stacked(line, module, snapped.x, from), snapped.x, from);
    return { ...placed, edge: near(placed.at, snapped.x) ? snapped.edge : null };
  }

  // hungAlong are the units along a line that hang at heights of their own (shelves, rails), without the one excluded.
  hungAlong(line, exclude) { return this.units.filter((o) => o.unit.kind.lowest && this.along(line, o) && !same(o, exclude)); }

  // heightFor is what a unit held at a height (its bottom) hangs from: its top in line with where it hangs now or with
  // another such unit of the line within the magnet, else its distance from the ceiling on the grid.
  heightFor(line, module, bottom, from, metresPerPixel, fine) {
    const down = (kind, z0) => this.spec.room.height - this.topOf(kind, z0), kind = this.kind(module.kind);
    const hung = [...(from ? [this.placedAt(from)] : []), ...this.hungAlong(line, from)].map(({ unit }) => down(unit.kind, unit.z0));
    return down(kind, this.edgeOrGrid(hung, 0, down(kind, bottom), metresPerPixel, fine).x);
  }

  // stacked is a module that may hang at a height of its own, put at a start on a line, as high as it hangs there: as it
  // is, but where it would hang mostly in another such unit (along half the narrower of the two or more). They go over
  // one another, not aside: a step (wall_cabinet.shelf_step) over or under one of those there, the nearest height that
  // is clear, else as close to one as it goes, else the nearest clear of all there is. With no such height it is as it is.
  stacked(line, module, x, from = null) {
    const unit = this.unitOn(module, line), { width } = unit, { bottom: range } = this.limits(module), { shelf_step: step } = this.catalog.kitchen.wall_cabinet;
    if (!range) return module;
    const there = this.hungAlong(line, from).filter((o) => shares(o.s0, o.s1, x, x + width));
    if (!there.some((o) => high(o.unit, unit) && Math.min(o.s1, x + width) - Math.max(o.s0, x) >= Math.min(o.width, width) / 2 - EPS)) return module;
    const off = (bottom) => Math.round(Math.abs(bottom - unit.z0) / EPS), clear = (things) => [1, -1].flatMap((way) => this.past(module, unit, things, way));
    for (const heights of [step ? there.flatMap((o) => [o.unit.z0 + step, o.unit.z0 - step]) : [], clear(there.flatMap((o) => o.unit.volumes)), clear(this.hungOver(from))]) {
      for (const bottom of heights.filter((z) => beyond(z, ...range) < EPS).sort((p, q) => off(p) - off(q) || q - p)) {
        const hung = this.hungFrom(module, bottom), placed = this.place(line, hung, x, from);
        if (placed.ok && !placed.moves.length && near(placed.at, x)) return hung;
      }
    }
    return module;
  }

  // raised is a placed unit that may hang at a height of its own hung a step higher (below 0: lower), nothing beside it
  // moving: past what is in its way there (a unit, a window) to the first height that is clear, else refused for it.
  raised(from, step) {
    const { line, s0, unit } = this.placedAt(from), module = this.moduleAt(from), way = Math.sign(step), { bottom: range } = this.limits(module);
    const put = (bottom) => this.put(line, s0, this.hungFrom(module, bottom), from), first = put(unit.z0 + step);
    if (first.ok) return first;
    for (const bottom of this.past(module, unit, this.hungOver(from), way).filter((z) => (z - unit.z0) * way > EPS && beyond(z, ...range) < EPS).sort((p, q) => (p - q) * way)) {
      const placed = put(bottom);
      if (placed.ok) return placed;
    }
    return first;
  }

  // hungOver are the heights (z0, z1) of all there is that a unit may hang over or under, wherever it is, without the one
  // excluded: a height clear of everything is at the edge of one. past are the heights its bottom (unit, as it hangs now)
  // may go to to be clear of such things, over each (way 1) or under each (-1): by its own body, as high as it comes, and
  // with what it takes under and over that (volumes: a boiler's pipes and flue).
  hungOver(exclude) { return [...this.units.filter((o) => !same(o, exclude)).flatMap((o) => o.unit.volumes), ...this.keepouts.map((k) => k.body), ...this.fixtures.flatMap((f) => f.bodies)]; }
  past(module, { z0: bottom, volumes }, things, way) {
    const { height } = this.comes(module), under = bottom - Math.min(...volumes.map((v) => v.z0)), over = Math.max(...volumes.map((v) => v.z1)) - bottom;
    return [...new Set(things.flatMap(({ z0, z1 }) => (way > 0 ? [z1, z1 + under] : [z0 - height, z0 - over])))];
  }

  // again works a drag out anew in this layout, the plan having changed since: the thing dragged as it is now
  // (from, null for a new one), hung as high as it was put, asked to the same place of the same line (run is where the line's run is now) or to
  // the same point of the open floor (aimed). Null when that line is gone.
  again({ line, module, unit, asked, aimed }, from, run) {
    if (from) module = this.hungFrom(this.moduleAt(from), unit.z0);
    if (aimed) return this.newIsland(aimed.point, module, from, aimed, aimed.fine);
    const on = run ? this.lineOf(run.run) : this.walls[line.wall];
    return on ? this.moveOn(on, module, asked, from) : null;
  }

  // newIsland is a unit standing free under the pointer, its back line on the room's grid. One that stood free
  // keeps the way it faces and the point it is held by (held: grab along its line, behind its front), and one placed
  // freely stays so; any other has its middle there. A base unit then faces the nearest wall, where the worktops are;
  // any other, the side with the most room, so that its doors open into it. One standing on its own goes over the
  // floor as an island does, by whole cells from where it stood (stepped), so that it slides along a wall it is up
  // against, and up against what it meets within the magnet (metres) of the pointer or on its way (pushed), saying
  // what that is where it stops short.
  newIsland(point, module, from, { grab, behind, magnet = 0 }, fine) {
    const run = from && this.spec.runs[from.run], free = run?.wall < 0, { width, front: depth } = this.unitOn(module, this.offWall(run?.free));
    const angle = free ? run.angle || 0 : this.facing(point, module, from), along = free ? grab : width / 2, back = free ? depth - (behind ?? depth / 2) : depth / 2;
    const corner = at(frame(point, direction(angle)), -along, -back);
    let start = { x: this.cell(corner.x, fine), y: this.cell(corner.y, fine) }, stopped = {};
    if (free && this.alone(from.run)) {
      const own = this.placedAt(from), now = at(own.line, own.s0), aim = { x: corner.x - now.x, y: corner.y - now.y };
      const { by, ok, why, blockers } = this.pushed((by) => this.islandMove(from.run, islandMoved(run, by)), this.stepped(now, corner, fine), { aim, magnet, own: this.occupied({ type: "run", run: from.run }) });
      start = { x: nano(now.x + by.x), y: nano(now.y + by.y) };
      if (ok && why) stopped = { why, blockers }; // stopped short: what it stands up against
    }
    const line = this.freeLine(start, turned(angle), null, !!run?.free), unit = this.unitOn(module, line);
    const placed = this.trailed(from ? [{ ...from, line, at: 0, unit }] : [], (moves) => this.put(line, 0, module, from, moves));
    return { ...placed, ...(placed.ok && stopped), aimed: { point, grab, behind, magnet, fine } };
  }

  // put is a module standing at a place of a line and nowhere else, what is beside it where it was stepping aside (moves);
  // clear there of all but what each had, or of everything (strict).
  put(line, at, module, from, moves = [], strict = false) {
    const unit = this.unitOn(module, line), { run, index } = from || {};
    const why = this.higher(unit, from) || (unit.kind.two_walls && !this.bendOf(line, at, unit.width) ? IN_CORNER : "");
    const result = why ? refused(why) : this.unitPlacement([{ line, at, unit, run, index }, ...moves], strict);
    return { line, module: unit.module, unit, asked: at, at, width: unit.width, ...result, moves, labels: [] };
  }

  // facing is the angle of a module's line when it is put down on the open floor.
  facing(point, module, from) {
    let wall = null, nearest = Infinity;
    for (const line of this.walls) {
      const { s, t } = local(line, point), { lo, hi } = this.ends(line), d = Math.hypot(t, beyond(s, lo, hi));
      if (d < nearest) { nearest = d; wall = line; }
    }
    const angle = angleOf({ x: -wall.dir.x, y: -wall.dir.y });
    if (this.kind(module.kind).row === "base") return angle;
    const room = (a) => this.ahead(point, direction(a + 90), from);
    return [0, 90, 180, 270].map((turn) => angle + turn).reduce((a, b) => (room(b) > room(a) + EPS ? b : a));
  }

  // ahead is how far the way from a point is free, to a wall, a unit standing on the floor or a piece of furniture.
  ahead(point, dir, exclude) {
    let far = Infinity;
    const meets = (corners) => edges(corners).forEach(([a, b]) => {
      const edge = { x: b.x - a.x, y: b.y - a.y }, rel = { x: a.x - point.x, y: a.y - point.y };
      const across = dir.x * edge.y - dir.y * edge.x;
      if (Math.abs(across) < EPS) return;
      const t = (rel.x * edge.y - rel.y * edge.x) / across, u = (rel.x * dir.y - rel.y * dir.x) / across;
      if (t > EPS && u >= -EPS && u <= 1 + EPS) far = Math.min(far, t);
    });
    meets(this.outline);
    for (const o of this.units) if (o.unit.floor && !same(o, exclude)) this.floors(o).forEach(meets);
    for (const { bodies } of this.pieces) for (const { outline } of bodies) meets(outline);
    return far;
  }

  // ---- Units standing free ------------------------------------------------------------------------------------

  // islandBox is the stretch of its line an island's units take, and how far behind and before the line: the floor they
  // take or, bodies, their own bodies, without a worktop's overhang.
  islandBox(run, bodies = false) {
    const units = this.units.filter((o) => o.run === run);
    return { s0: Math.min(...units.map((o) => o.s0)), s1: Math.max(...units.map((o) => o.s1)), t0: Math.min(...units.map((o) => (bodies ? o.unit.gap : o.unit.back))), t1: Math.max(...units.map((o) => o.unit.front)) };
  }

  // islandMiddle is the middle of an island's units' own bodies in its line's frame (s along it, t out from it), what it
  // turns round; islandCentre is that middle on the floor.
  islandMiddle(run) {
    const b = this.islandBox(run, true);
    return { s: (b.s0 + b.s1) / 2, t: (b.t0 + b.t1) / 2 };
  }
  islandCentre(run) {
    const { s, t } = this.islandMiddle(run);
    return at(this.lineOf(run), s, t);
  }

  // Keep the handle and measures above a custom worktop, even after joining an island.
  surfaceHeight(unit) { return unit.kind.row === "base" ? unit.z1 : Math.min(unit.z1, this.worktop); }
  islandTop(run) {
    const tops = this.units.filter((o) => o.run === run && o.unit.kind.row === "base").map((o) => o.unit.z1);
    return tops.length ? Math.max(...tops) : this.worktop;
  }

  // islandMove checks all units of an island at the same new origin and angle.
  islandMove(run, { origin, angle }, strict = false) {
    const line = this.freeLine(origin, angle, run), units = toStand(this.units.filter((o) => o.run === run)).map((o) => ({ ...o, line }));
    return this.trailed(units, (moves) => this.unitPlacement([...units, ...moves], strict));
  }

  // trailed is a placement of units going somewhere other than along their line (place, of the hoods going with them),
  // with the hoods over hobs among them going with them (trail) where they can: all, else as many as can (subsets, as
  // ways tries them), the others staying: moves are those that go.
  trailed(goes, place) {
    for (const some of subsets(this.trail(goes))) { const placed = place(some); if (placed.ok) return { ...placed, moves: some }; }
    return { ...place([]), moves: [] };
  }
  islandFits(run, position, strict) { return this.islandMove(run, position, strict).ok; }

  // quarter is a unit turned a quarter round its middle, with the whole island it belongs to; one at a wall
  // leaves it, the units beside it stepping aside where it needs the room, its middle where it was along the wall and
  // its side as far from the wall as its back was on the line (out of a recess it stood sunk in, at the wall's line). A
  // unit at a wall or standing on its own that turns its back to a wall
  // goes to it the other way round where there is room, else as it turned (turnedTo); one whose back comes close enough
  // to be a wall's stands at it (backed). One placed freely only turns, staying so. It returns the placement, or an
  // island's new place ({run, origin, angle}); null for what hangs on a wall and for a corner unit of two walls.
  quarter({ run, index }) {
    const from = { run, index }, own = this.placedAt(from), line = this.lineOf(run);
    if (stays(own.unit.kind)) return null;
    if (line.wall >= 0) {
      const unit = this.unitOn(own.unit.module, this.offWall()), { module, z0, z1 } = unit, shape = { s0: 0, width: own.width, unit }, { gap } = own.unit.base || own.unit;
      // Turned, its width runs away from the wall and its front looks back along it: backAt(s) is the line it stands
      // on with its back at s along the wall.
      const angle = turned(angleOf(line.dir) + 90), backAt = (s) => this.freeLine(at(line, s, gap), angle);
      const asks = this.turnedTo(backAt(own.s0 + (own.width + unit.front) / 2), shape, from).map((to) => local(line, to.origin).s - unit.front);
      // The floor it will take, as a plain box where each line it tries puts it (the last, its body in the middle of
      // where it was, also to stand free): as at a wall it may come to, else with the overhang its worktop has standing
      // free, behind it. The box keeps to its room on the wall as the units there do, moving over in from a wall or off
      // what stands there; but it never stands at the wall it leaves, so what that wall keeps clear for its own units (a
      // window) is not in its way (free). Where that finds no place, the box only makes the units beside it step aside,
      // each within its own room, and the unit is judged where it goes by its own bodies (loose): the wall's ends are not
      // its, and what is under its worktop's overhang may stay. Of the places found, the first that is clear of everything
      // (clean), else (a plan with errors) of all but what each had; found keeping clear of everything (strict); on the
      // first line it tries; where it was asked to (off: how far the box moved from there), else at a wall, else the
      // nearest: the box is only a guess at what is in its way, so the unit keeps its middle where its bodies let it.
      const tries = (this.tangled ? [true, false] : [true]).flatMap((strict) => asks.flatMap((asked, i) => [false, true].flatMap((loose) => [...new Set([0, unit.back])].flatMap((back) => {
        const deep = unit.front - back, volume = { back: gap, front: gap + own.width, z0, z1 };
        return [...this.ways(line, { ...volume, width: deep, floor: true, free: true, loose, kind: {}, volumes: [volume] }, asked, from, strict)].flatMap((way) => {
          const free = backAt(way.at + unit.front), off = Math.round(Math.abs(way.at - asked) / EPS), last = i === asks.length - 1;
          let stood = null;
          for (const clean of this.tangled ? [true, false] : [true]) {
            const walled = (way.ok || !way.moves.length) && this.backed(free, shape, from, way.moves, clean);
            if (walled) return [{ placed: walled, clean, strict, i, off }];
            if (!last) continue;
            stood = this.put(free, 0, module, from, way.moves, clean);
            if (!way.ok) break;
            if (stood.ok) return [{ placed: stood, clean, strict, i, off }];
          }
          return stood ? [{ placed: stood.ok ? { ...stood, ...this.noStretch(stood) } : stood, clean: false, strict, i, off }] : [];
        });
      }))));
      const moved = (t) => Number(t.off > 0), apart = (t) => Number(t.placed.line.wall < 0);
      const found = tries.filter((t) => t.placed.ok).sort((a, b) => b.clean - a.clean || b.strict - a.strict || a.i - b.i || moved(a) - moved(b) || apart(a) - apart(b) || a.off - b.off)[0];
      return (found || tries[0]).placed;
    }
    const { s, t } = this.islandMiddle(run), centre = at(line, s, t), angle = turned(line.angle + 90);
    const start = at(frame(centre, direction(angle)), -s, -t);
    const lines = this.alone(run) && !this.placedFreely(run) ? this.turnedTo(this.freeLine(start, angle, run), own, from) : [], moved = (shift) => ({ x: start.x + shift.x, y: start.y + shift.y });
    const corners = this.units.filter((o) => o.run === run).flatMap((o) => floorOf({ ...o, line: this.freeLine(start, angle, run) }));
    // As at a wall: clear of everything first, else (a plan with errors) of all but what each had; at the wall its back
    // comes to, else standing free.
    let free = null;
    for (const clean of this.tangled ? [true, false] : [true]) {
      for (const to of lines) {
        const walled = this.backed(to, own, from, [], clean);
        if (walled) return walled;
      }
      const { shift, result } = this.inward(corners, (by) => this.islandMove(run, { origin: moved(by), angle }, clean));
      free = { run, origin: moved(shift), angle, ...result };
      if (result.ok) break;
    }
    return free;
  }

  // turnedTo are the lines a unit turned round its middle to stand free on a line tries, in turn: that line moved along
  // its front so that its back is as far from the wall behind it as its body was where it stood (from), when that is
  // close enough to be that wall's; then the line as it is.
  turnedTo(line, own, from) {
    const wall = this.wallBehind(line, own);
    if (!wall) return [line];
    const side = Math.min(...bodyOf(this.placedAt(from)).map((p) => local(wall.line, p).t)), by = Math.max(side, 0) - wall.t;
    if (side > this.sizes.wall_gap + EPS || near(by, 0)) return [line];
    return [{ ...line, origin: at(line, 0, by) }, line];
  }

  // backed is a unit turned to stand free on a line put instead at the wall its back is along, as far off it as its back
  // is, those it moved from its way where they went (moves). Null when there is no such wall, the back is too far from
  // it to be that wall's, or there is no room for it there.
  backed(line, own, from, moves = [], strict = false) {
    const wall = this.wallAt(line, own);
    if (!wall) return null;
    const placed = this.put(wall.line, wall.at, { ...own.unit.module, gap: wall.t > EPS ? wall.t : 0 }, from, moves, strict);
    return placed.ok ? placed : null;
  }

  // Try the shortest shift first, including a shift from just one wall of a concave corner.
  // If all fail, keep the reason for the shift from all walls together.
  inward(corners, place) {
    const from = this.walls.flatMap((line) => {
      const out = Math.min(...corners.filter((p) => !inside(this.outline, p)).map((p) => {
        const { s, t } = local(line, p), { lo, hi } = this.ends(line);
        return s > lo - EPS && s < hi + EPS ? t : 0;
      }), 0);
      return out ? [{ x: -line.normal.x * out, y: -line.normal.y * out }] : [];
    });
    const all = from.reduce((sum, by) => ({ x: sum.x + by.x, y: sum.y + by.y }), { x: 0, y: 0 });
    let fallback;
    for (const shift of [{ x: 0, y: 0 }, ...from, all].sort((a, b) => Math.hypot(a.x, a.y) - Math.hypot(b.x, b.y))) {
      const result = place(shift);
      if (result.ok) return { shift, result };
      if (shift === all) fallback = { shift, result };
    }
    return fallback;
  }

  // wallBehind is the wall a unit standing free on a line has its back along, the nearest behind it (or its back in it
  // by less than half its depth; the first of two as near, or of two walls in line its middle is over the corner of, as
  // plan.Analysis.Behind has it), where on it the unit starts (s) and where it may start (at), and how far off it is (t).
  // Null when there is none as long as the unit.
  wallBehind(line, { s0, width, unit }) {
    let near = null;
    for (const wall of this.walls) {
      if (dot(wall.dir, line.dir) < 1 - EPS) continue;
      const { s, t } = local(wall, at(line, s0));
      const ends = this.ends(wall);
      if (t < -unit.front / 2 || near && t > near.t - EPS || beyond(s + width / 2, ends.lo, ends.hi) > EPS || !roomFor(ends, width)) continue;
      near = { line: wall, s, at: clamp(s, starts(ends, width)), t };
    }
    return near;
  }

  // wallAt is the wall a unit standing free on a line stands at: the one its back is along (wallBehind), no further off
  // it than a unit of the wall's run may stand (sizes.wall_gap). Null for none. plan.Analysis.Against has the same wall.
  wallAt(line, own) {
    const wall = this.wallBehind(line, own);
    return wall && wall.t <= this.sizes.wall_gap + EPS ? wall : null;
  }

  // against is a placed unit as it stands at its wall: one of a wall's run as it is; one standing free on the wall it
  // stands at (wallAt), where along it. Null for one standing free elsewhere.
  against(o) {
    if (o.line.wall >= 0) return o;
    const wall = this.wallAt(o.line, o);
    return wall && { ...o, line: wall.line, s0: wall.s, s1: wall.s + o.width };
  }

  // atWalls are the units as they stand at the walls (against), a corner unit of two walls by its arms at both (arms).
  get atWalls() { return this.units.map((o) => this.against(o)).filter(Boolean).flatMap((o) => this.arms(o)); }

  // ---- Units placed freely --------------------------------------------------------------------------------------

  // detach is a unit of the floor placed freely where it stands (plan.Run.Free): its body where it was on its line (out of
  // a recess it stood sunk in, at the wall's line), on a line of its own along its back, with no distance to a wall and no
  // seating overhang behind its worktop. Null for what hangs on a wall and for a corner unit of two walls, which stands
  // against both.
  detach(from, module = this.moduleAt(from)) {
    const { line, s0, unit } = this.placedAt(from);
    if (stays(unit.kind)) return null;
    return this.put(this.freeLine(at(line, s0, (unit.base || unit).gap), turned(angleOf(line.dir)), null, true), 0, module, from);
  }

  // attach is a unit placed freely lined up again: at the wall its back is along, as far off it as its back is, when
  // that is near enough to be the wall's (backed); else at the nearest wall or island within reach of its middle, as a
  // drag there puts it; else standing free where it is, an island's base unit with the seating overhang behind it.
  attach(from) {
    const own = this.placedAt(from), { line, unit } = own, { module } = unit, backed = this.backed(line, own, from);
    if (backed) return backed;
    const point = middle(bodyOf(own)), over = this.target(point, this.unit(module));
    const lined = over && this.drag({ module, from, grab: own.width / 2, point, metresPerPixel: 0, line: over.line });
    if (lined?.ok) return lined;
    const stays = this.put(this.freeLine(at(line, own.s0), line.angle, null, false), 0, module, from);
    return stays.ok || !lined ? stays : lined;
  }

  // ---- Where a new unit goes ------------------------------------------------------------------------------------

  // grows is the end of a placed unit its width changes at: its end (1), or its start (-1) for a corner unit of two walls
  // whose corner is at its end.
  grows(ref) { const { line, s0, width, unit } = this.placedAt(ref); return unit.kind.two_walls && this.bendOf(line, s0, width)?.hi ? -1 : 1; }

  // nudge moves a placed module by a step along its line.
  nudge(from, step) {
    const module = this.moduleAt(from);
    return this.moveOn(this.lineOf(from.run), module, module.at + step, from, true);
  }

  // A base unit given its own height leaves the run with its own top, in place.
  // It can later join an island without giving up its height. A shelf or a rail hung at another height goes straight up
  // or down, or not at all: nothing beside it makes room for that.
  change(from, module) {
    const own = this.placedAt(from);
    if (own.unit.kind.row === "base" && module.height && !near(module.height, own.unit.z1) && !stays(own.unit.kind)) {
      if (this.placedFreely(from.run)) return this.put(own.line, own.s0, module, from);
      return this.detach(from, module);
    }
    if (own.unit.kind.lowest && module.kind === own.unit.kind.id && !near(this.unitOn(module, own.line).z0, own.unit.z0)) return this.put(own.line, own.s0, module, from);
    return this.place(this.lineOf(from.run), module, module.at, from);
  }

  // widest is how wide, short of what is asked, a placed module could become where it stands: 0 when not even as wide
  // as it is.
  widest(from, module) {
    const { fine } = this.edit, has = this.moduleAt(from).width, fits = (width) => width < module.width - EPS && this.change(from, { ...module, width }).ok;
    let n = Math.ceil(module.width / fine - EPS) - 1;
    while (n * fine > has + EPS && !fits(n * fine)) n--;
    let wide = n * fine > has + EPS ? n * fine : fits(has) ? has : 0;
    if (wide) while (fits(wide + MM)) wide += MM;
    return wide;
  }

  // spot is where a new module goes when added without dragging: a corner unit of two walls into a corner of the room
  // (placeCorner), of the wall of the unit selected first; a hood over a hob at a wall (against: one placed freely there
  // too), the one selected first; else a wall unit over the unit selected, at its wall; a shelf over the shelf selected,
  // else under it (stacked, from as high as that hangs); else beside the unit selected
  // (one of the floor beside a unit placed freely, placed freely too); else in the first free stretch of the walls that
  // fits it, the walls with a run first, on the wall row over the base units. Over a unit, nothing else moves. Before an
  // arch only where there is no other place (keepingWays). Null when no wall has room.
  spot(module, selected) { return this.keepingWays((lay) => lay.spotFor(module, selected)); }
  spotFor(module, selected) {
    const unit = this.unit(module), width = unit.width, high = this.higher(unit, null);
    if (high) return refused(high);
    if (unit.kind.two_walls) {
      // Into a square corner of the room: of the wall of the unit selected first, then of those with a run.
      const own = selected?.type === "module" && this.lineOf(selected.run).wall, order = (line) => [line.wall !== own, line.run == null, line.wall];
      for (const line of [...this.walls].sort((p, q) => compare(order(p), order(q)))) {
        for (const x of [0, line.length - width]) {
          const placed = this.place(line, module, x);
          if (placed.ok) return placed;
        }
      }
      return null;
    }
    if (unit.kind.holds === "hood") {
      const hobs = this.units.filter((o) => o.unit.kind.holds === "hob").map((o) => [o, this.against(o)]).filter(([, wall]) => wall).sort(([p], [q]) => same(q, selected) - same(p, selected));
      for (const [o, wall] of hobs) {
        const placed = this.serving(wall.line, module, wall.s0 + (o.width - width) / 2, wall, (p) => this.covers({ line: p.line, s0: p.at, s1: p.at + width, width, unit: p.unit }, o));
        if (placed) return placed;
      }
    }
    const beside = selected?.type === "module" && this.placedAt(selected);
    if (beside) {
      // Over it, from its start, at the wall it stands at (against).
      const line = this.lineOf(selected.run), wall = !unit.floor && beside.unit.floor && this.against(beside);
      const over = wall && this.serving(wall.line, module, wall.s0, wall);
      if (over) return over;
      if (unit.kind.shelf && beside.unit.kind.shelf) {
        const placed = this.place(line, this.stacked(line, this.hungFrom(module, beside.unit.z0), beside.s0), beside.s0);
        if (placed.ok && !placed.moves.length && near(placed.at, beside.s0)) return placed;
      }
      if (line.free && unit.floor) {
        const placed = [beside.s1, beside.s0 - width].map((s) => this.put(this.freeLine(at(line, s), line.angle, null, true), 0, module)).find((p) => p.ok);
        if (placed) return placed;
      } else if (line.wall >= 0 || unit.floor) {
        // Else against it on either side (sides: where it stands then, if it stepped aside), the others stepping aside,
        // before anywhere they make room.
        const sides = (s0) => [s0 + beside.width, s0 - width], tried = sides(beside.s0).map((x) => this.place(line, module, x));
        const against = (placed) => sides(startOf(beside, placed.moves)).some((x) => near(placed.at, x));
        const placed = tried.find((p) => p.ok && against(p)) || tried.find((p) => p.ok);
        if (placed) return placed;
      }
    }
    for (const line of [...this.walls].sort((p, q) => (p.run == null) - (q.run == null) || p.wall - q.wall)) {
      const free = this.freeFor(line, unit).filter((s) => roomFor(s, width));
      const bases = unit.floor ? [] : this.units.filter((o) => this.along(line, o) && o.unit.kind.row === "base").map((o) => o.s0);
      for (const x of [...bases, ...free.map((s) => s.lo)].sort((p, q) => p - q)) {
        if (!free.some((s) => beyond(x, ...starts(s, width)) < EPS)) continue;
        const placed = this.place(line, module, x);
        if (placed.ok) return placed;
      }
    }
    return null;
  }

  // serving is where a new module goes on a wall over a unit standing there (served), nothing else moving: asked to
  // start at x, else at the start nearest x in a free stretch of the wall for it as it would hang at x (a hood over a
  // hob), over some of the unit and as serves says of the place. Null when there is none.
  serving(line, module, x, served, serves = () => true) {
    const unit = this.hanging({ line, unit: this.unit(module) }, x), { width } = unit, over = (at, wide) => shares(at, at + wide, served.s0, served.s1);
    const nearest = this.freeFor(line, unit).filter((s) => roomFor(s, width)).map((s) => clamp(x, starts(s, width))).filter((at) => !near(at, x));
    for (const at of [x, ...nearest.sort((p, q) => Math.abs(p - x) - Math.abs(q - x))].filter((at) => over(at, width))) {
      const placed = this.place(line, module, at);
      if (placed.ok && !placed.moves.length && over(placed.at, placed.width) && serves(placed)) return placed;
    }
    return null;
  }

  // freeFor are the free stretches of a line for a unit: between its ends, clear of what is in its way there, of the
  // units it would run into and of the room's other walls (wallsIn); and in each recess of its wall it stands sunk in
  // (sinks), those there for it as it stands there.
  freeFor(line, unit) {
    const free = (u, ends) => this.freeStretches(ends, [...this.obstacles(line, u), ...this.occupants(line, u).map((o) => ({ lo: o.s0, hi: o.s1 })), ...this.wallsIn(line, u)]);
    return [free(unit, this.ends(line)), ...this.sinks(line, unit).map((r) => free(r.unit, { lo: r.lo, hi: r.hi + unit.width }))].flat();
  }

  // wallsIn are the stretches of a line that the room's other walls take for a unit: where they come into its depth (a
  // cut corner's).
  wallsIn(line, unit) {
    return this.walls.filter((w) => w.wall !== line.wall).map((w) => {
      const { lo, hi } = this.ends(w);
      return this.reach(line, unit, { outline: [at(w, lo), at(w, hi)], z0: 0, z1: this.spec.room.height });
    }).filter(Boolean);
  }

  // ---- Furniture ------------------------------------------------------------------------------------------------

  // piece is a piece of furniture on the floor (plan.piece): the corners of its rectangle, from its back; a
  // round or an oval table and a stool are the ellipse in it; a bar counter's, the box round it, with its top's edge
  // (outline), its top in convex parts (parts) from its underside (under) up, its middle line (path), as deep as it is
  // across that line (depth), and the bodies of its legs (legs). item is the place of its table, bench or counter in the
  // plan, or what the plan would say of it; of is then its place, where it has one: it, with the number of a chair or a
  // stool (both "chair") or of a bench's seat (part), is the piece's name (id).
  piece(name, item, corners, { of = item, ...rest } = {}) {
    const own = this.itemOf({ item }), { oval, height, depth } = this.furniture(own), stool = own.kind === "bar";
    const id = typeof of === "number" ? keyOf({ type: name, item: of, index: rest.part, chair: rest.chair }) : "";
    const seat = stool ? height - this.catalog.kitchen.bar.stool.below : this.catalog.kitchen.chair.back;
    return { id, name, item, corners, oval: name === "table" && oval || name === "chair" && stool, height: name === "chair" ? seat : height, ...(name === "bar" ? { depth } : {}), ...rest };
  }

  // thing is a thing of furniture.yaml where an item puts it (plan.stand), index its place in the plan, none for a new one:
  // the box round it, from its back (corners), its edge (outline) and that in convex parts (floors), its bottom and its top
  // (base, height), whether it hangs on a wall or lies on the floor, and what it takes of the room (takes, plan.Stood.bodies):
  // a table its top and its legs, so that a chair goes under it, a chair its seat and its back, what lies nothing.
  thing(item, index) {
    const made = this.furniture(item), of = this.frameOf(item), { x, y } = of.half, w = 2 * x, deep = 2 * y, hangs = made.stand === "wall", lies = made.stand === "flat";
    const own = (points) => { const out = points.map(([u, v]) => at(of, (item.mirror ? w - u : u) - x, v - y)); return item.mirror ? out.reverse() : out; };
    const corners = [[-x, -y], [x, -y], [x, y], [-x, y]].map(([u, v]) => at(of, u, v)), arm = made.depth;
    let outline = corners, floors = null;
    if ((made.shape === "oval" || made.shape === "round") && !hangs) outline = this.oval(corners); // what hangs has its shape seen from the front
    else if (made.shape === "quadrant") {
      const { round, corners: count } = this.quadrant, r = round * Math.min(w, deep);
      const front = Array.from({ length: count + 1 }, (_, i) => { const turn = direction((90 * i) / count); return [w - r + r * turn.x, deep - r + r * turn.y]; });
      outline = own([[0, 0], [w, 0], ...front, [0, deep]]);
    } else if (made.shape === "l") {
      outline = own([[0, 0], [w, 0], [w, deep], [w - arm, deep], [w - arm, arm], [0, arm]]);
      floors = [own([[0, 0], [w, 0], [w, arm], [0, arm]]), ...(deep - arm > EPS ? [own([[w - arm, arm], [w, arm], [w, deep], [w - arm, deep]])] : [])];
    }
    floors ||= [outline];
    const base = made.level || 0, height = base + made.height, solid = (outlines, z0, z1) => outlines.map((o) => ({ outline: o, z0, z1 }));
    const back = frame(corners[0], of.dir), leg = this.catalog.kitchen.table.leg, patch = (s, t) => footprint(back, s, leg, t, t + leg);
    const legs = () => (made.shape === "rectangle" ? [patch(0, 0), patch(w - leg, 0), patch(0, deep - leg), patch(w - leg, deep - leg)]
      : [Array.from({ length: this.legCorners }, (_, i) => { const turn = direction((360 * i) / this.legCorners); return { x: of.origin.x + turn.x * leg, y: of.origin.y + turn.y * leg }; })]);
    const takes = lies ? [] : made.under > 0 ? [...solid(floors, height - made.under, height), ...solid(legs(), base, height - made.under)]
      : made.seat > 0 ? [...solid(floors, base, base + made.seat), ...solid([footprint(back, 0, w, 0, this.chairBack * deep)], base + made.seat, height)] : solid(floors, base, height);
    return { id: typeof index === "number" ? keyOf({ type: "thing", item: index }) : "", name: "thing", item, corners, outline, floors, base, height, hangs, lies, takes };
  }
  // floorsOf are the convex outlines of the floor a piece of furniture is over, those of a rug too, which takes no room.
  floorsOf(piece) { return piece.floors || this.pieceBodies(piece).map((b) => b.outline); }

  // pieceBodies are what a piece of furniture takes of the room: all its height, a table its top and, in from
  // its edge, the room its legs stand round, a bar counter its top and its legs, a thing what it says (takes).
  pieceBodies({ name, corners, oval, height, parts, under, legs, takes }) {
    if (takes) return takes;
    if (parts) return [...parts.map((outline) => ({ outline, z0: under, z1: height })), ...legs];
    const floor = (margin) => { const own = margin ? inset(corners, margin) : corners; return oval ? this.oval(own) : own; };
    if (name !== "table") return [{ outline: floor(0), z0: 0, z1: height }];
    const { top, under: inner } = this.catalog.kitchen.table; // inner: how far in from its edge its legs stand
    return [{ outline: floor(0), z0: height - top, z1: height }, { outline: floor(inner), z0: 0, z1: height - top }];
  }

  // Check all the parts that move together, including every seat. Keep the other pieces
  // (except what skip picks), and any added for this placement, where they stand.
  hindrance(pieces, skip = () => false, also = []) {
    const others = [...this.pieces.filter((p) => !skip(p)), ...also];
    const result = this.explain(pieces.map((piece) => this.conflict(piece, this.clashes(piece, others))));
    return result.ok && this.counters.length ? this.counterImpact(this.units, [...others, ...pieces]) : result;
  }
  standsClear(pieces, skip, also) { return this.hindrance(pieces, skip, also).ok; }

  // pieceOut is how much of a piece of furniture's floor is out of the room (outOf): of a bar counter's, of all its top.
  pieceOut({ corners, oval, parts, floors }, walls) {
    return (floors || parts || [corners]).reduce((out, outline) => out + this.outOf(outline, this.tolerance.furniture, oval, walls), 0);
  }

  // clashes are what a piece of furniture runs into: the units, what the openings keep clear, a bar
  // counter the fixtures, its own legs one another (plan.legsMeet) and nothing under it (held: unheld), and of the
  // pieces given; a thing the ceiling, and one that hangs where there is no wall behind it (unhung).
  clashes(piece, pieces) {
    const own = this.pieceBodies(piece), fixtures = meetsFixtures({ piece }) ? this.fixtures : [], legs = piece.legs && legsMeet(piece.legs.map((l) => l.outline)) ? [{ id: `${piece.id}:legs`, legsMeet: true }] : [];
    // Keep one identity for an existing lack of support, whatever prevents the brackets now.
    const obstacles = [];
    const nothing = piece.parts && !this.held(piece, pieces, { obstacles }) ? [{ id: unheld(piece), obstacles }] : [];
    if (piece.name === "thing" && piece.height > this.spec.room.height + EPS) nothing.push({ id: `${piece.id}:high`, high: true });
    const holes = piece.hangs && this.unhung(piece);
    if (holes) nothing.push({ id: `${piece.id}:unhung`, unhung: holes });
    return [...this.units.filter((o) => collide(own, o.bodies)), ...this.keepouts.filter((keep) => this.blocksPiece(piece, keep)), ...fixtures.filter((f) => collide(own, f.bodies)), ...legs, ...nothing, ...pieces.filter((other) => this.clash(piece, other))];
  }

  // held says whether something holds a bar counter up (plan.checkBars): a leg of its own, a bracket at a wall (brackets),
  // a unit its top rests on (restsOn), the unit's top no further than restOn from its underside; others are the pieces
  // beside it, units the units as they stand (those of the plan, unless given).
  held(piece, others, state = {}) {
    const rests = (body) => this.bears(body, piece) && restsOn(piece, body.outline);
    return piece.legs.length > 0 || (state.units ?? this.units).some((o) => o.bodies.some(rests)) || this.brackets(piece, others, state).length > 0;
  }
  // bears says whether a unit's body is as high as a bar counter's underside, to restOn: what its top may rest on.
  bears(body, piece) { return Math.abs(body.z1 - piece.under) <= this.restOn; }

  // brackets are the floor and heights of the brackets that hold a bar counter at the walls its top runs along within
  // reach (plan.AtWall, plan.bracketsOf): of its places (bracketPlaces), each where there is wall to fix it to (walled)
  // and nothing in its way (bracketsMeet).
  brackets(piece, others, { units = this.units, fixtures = this.fixtures, obstacles } = {}) {
    const { thick } = this.catalog.kitchen.bar.bracket, around = this.bracketsMeet(piece, others, { units, fixtures });
    const free = (body) => {
      const hits = around.filter((o) => collide([body], o.bodies));
      obstacles?.push(...hits);
      return !hits.length;
    };
    return this.bracketPlaces(piece).filter(({ line, s, body }) => this.walled(line.wall, s - thick / 2, s + thick / 2, body.z0, body.z1, obstacles)).map(({ body }) => body).filter(free);
  }
  // bracketPlaces are where a bar counter's brackets go, whatever is there: evenly along each stretch of a wall its top
  // runs along within reach (kitchen.yaml, bar.bracket), each with the wall's line, how far along it (s) and its body.
  bracketPlaces(piece) {
    const { reach, in: from, every, thick, depth, height } = this.catalog.kitchen.bar.bracket, z0 = piece.under - height, z1 = piece.under;
    return this.walls.flatMap((line) => merged(piece.parts.flatMap((part) => alongWall(line, part, reach))).flatMap((stretch) => evenly(stretch, from, every))
      .map((s) => ({ line, s, body: { outline: footprint(line, s - thick / 2, thick, 0, Math.min(depth, piece.depth)), z0, z1 } })));
  }
  // bracketsMeet is what a bracket may not stand in: a unit (of those given, as held has them), what an opening keeps
  // clear, a fixture, a piece of another item.
  bracketsMeet(piece, others, { units = this.units, fixtures = this.fixtures } = {}) {
    const theirs = others.filter((p) => this.itemOf(p) !== this.itemOf(piece)).map((p) => ({ ...p, bodies: this.pieceBodies(p) }));
    return [...units, ...fixtures, ...this.keepouts.map((keep) => ({ ...keep, bodies: [keep.body] })), ...theirs];
  }

  // walled says whether a wall's face (its place in the walls) is there to fix a thing to over a stretch of it between two
  // heights (plan.Walled): nowhere along the stretch do the holes there (ways through it and recesses in it that stand
  // in no recess) take all of those heights between them.
  walled(wall, s0, s1, z0, z1, obstacles) {
    const holes = this.holesIn(wall).filter((o) => shares(s0, s1, o.offset, o.offset + o.width));
    const cuts = [s0, s1, ...holes.flatMap((o) => [o.offset, o.offset + o.width])].map((s) => Math.min(Math.max(s, s0), s1)).sort((a, b) => a - b);
    let solid = true;
    for (let k = 0; k + 1 < cuts.length; k++) {
      const hi = cuts[k + 1];
      if (hi - cuts[k] <= EPS) continue;
      const middle = (cuts[k] + hi) / 2, there = holes.filter((o) => o.offset < middle && middle < o.offset + o.width);
      if (!merged(there).some((h) => h.lo <= z0 + EPS && z1 <= h.hi + EPS)) continue;
      if (!obstacles) return false;
      solid = false;
      obstacles.push(...there.filter((h) => shares(z0, z1, h.lo, h.hi)));
    }
    return solid;
  }
  // holesIn are the holes in a wall's face (its place in the walls) that hold nothing fixed to it (plan.Walled): ways
  // through it and recesses in it that stand in no recess, each with its stretch along it and its heights (lo, hi).
  holesIn(wall) {
    return this.spec.room.openings.flatMap((o, opening) => {
      const { through, clear } = this.catalog.openings[o.kind];
      if (o.wall !== wall || !(through || clear === "recess") || this.nicheFor(o, opening) >= 0) return [];
      const { z0: lo, z1: hi } = this.span(o);
      return [{ lo, hi, offset: o.offset, width: o.width, opening }];
    });
  }

  // itemOf is the item of the plan a piece of furniture is of: by its place, or a new one itself.
  itemOf({ item }) { return typeof item === "number" ? this.spec.items[item] : item; }

  // unhung is what is wrong with where a thing hangs (plan.hung), null for nothing: the holes in the wall behind it, by
  // their references, none of them where its whole back is on no wall.
  unhung(piece) {
    const wall = this.backWall(piece.corners), near = this.hungWithin;
    if (!wall || Math.abs(wall.t) > near) return [];
    const from = wall.s, to = from + wall.width;
    if (from < -near || to > wall.line.length + near) return [];
    const holes = this.holesIn(wall.line.wall).filter((o) => shares(from + near, to - near, o.offset, o.offset + o.width) && shares(piece.base, piece.height, o.lo, o.hi));
    return holes.length ? holes.map(({ opening }) => ({ type: "opening", index: opening })) : null;
  }
  // backWall is the wall a box (its corners, from its back) has its back along, as wallBehind has a unit's, and how wide it is.
  backWall(corners) {
    const [a, b, , d] = corners, width = Math.hypot(b.x - a.x, b.y - a.y), front = Math.hypot(d.x - a.x, d.y - a.y);
    const wall = this.wallBehind(this.freeLine(a, angleOf({ x: b.x - a.x, y: b.y - a.y })), { s0: 0, width, unit: { front } });
    return wall && { ...wall, width };
  }

  // blocksPiece says whether a piece of furniture stands in what an opening keeps clear (plan.inWayOfPiece): a bar
  // counter's top may go before a window, as a worktop may (the server warns of it), never its legs. letsThing says whether
  // a thing may stand there: before a window (the server warns of it), a recess and an arch, and over a door.
  letsThing(piece, keep) {
    return keep.clear === "light" || keep.clear === "recess" || keep.clear === "open" || keep.clear === "passage" && piece.base >= (keep.top ?? this.span(this.spec.room.openings[keep.opening]).z1) - EPS;
  }
  blocksPiece(piece, keep) { return !(piece.name === "thing" && this.letsThing(piece, keep)) && collide(piece.parts && keep.clear === "light" ? piece.legs : this.pieceBodies(piece), [keep.body]); }

  // clash says whether two pieces stand in one place (plan.clash). A table's top may reach over the edge of a bench's
  // seat; its own chairs, a counter's own stools, stand under its top (chairFits says how far), never in its legs.
  // pairBodies are what of each of two pieces may not take the same room as the other, one's then other's: a chair's
  // all and its own table's or counter's legs, a bench's seat without that edge beside a table, else all of each.
  clash(one, other) { return collide(...this.pairBodies(one, other)); }
  pairBodies(one, other) {
    const [seat, of] = one.name === "chair" ? [one, other] : [other, one];
    if (seat.name === "chair" && of.name !== "chair" && this.itemOf(seat) === this.itemOf(of)) {
      const pair = [this.pieceBodies(seat), of.legs || []];
      return seat === one ? pair : pair.reverse();
    }
    const bodies = (p, by) => this.pieceBodies(p.name === "bench" && by.name === "table" ? { ...p, corners: this.seatEdge(p.corners) } : p);
    return [bodies(one, other), bodies(other, one)];
  }

  // seatEdge is a bench's seat without the edge a table's top may reach over: its corners go from its back.
  seatEdge([a, b, c, d]) {
    const deep = Math.hypot(d.x - a.x, d.y - a.y), keep = (deep - this.catalog.kitchen.bench.table_over) / deep;
    const part = (p, q) => ({ x: p.x + (q.x - p.x) * keep, y: p.y + (q.y - p.y) * keep });
    return [a, b, part(b, c), part(a, d)];
  }

  // furniture is the table, the bench or the bar counter an item is (plan.Furniture): its model with the item's own
  // shape, sizes and a counter's legs (none, 0, is the item's own too), oval for a table's top with no sides (a round
  // one's too). A round table is as wide as the smaller of them; a counter no deeper than it is wide, a half-moon one
  // than half that, and an L-shaped one's other arm (side) as long as it is wide where it is not given, never shorter
  // than it is deep.
  // An L-shaped thing is wider than its arm, one that hangs has its shape seen from the front: as high as it is wide.
  furniture(item) {
    const model = this.option(item.kind, item.model), own = (key) => item[key] || model[key];
    const out = { ...model, shape: own("shape"), width: own("width"), depth: own("depth"), height: own("height"), side: own("side") || 0, level: own("level") || 0, legs: item.legs ?? model.legs ?? 0, leg: own("leg") };
    const across = model.stand === "wall" ? "height" : "depth";
    if (out.shape === "round") out.width = out[across] = Math.min(out.width, out[across]);
    if (item.kind === "piece" && out.shape === "l") out.depth = Math.min(out.depth, out.width);
    if (item.kind === "bar") out.depth = Math.min(out.depth, out.shape === "arc" ? out.width / 2 : out.width);
    if (out.shape === "l") out.side = Math.max(out.side || (item.kind === "piece" ? 0 : out.width), out.depth);
    return { ...out, oval: item.kind === "dining" && out.shape !== "rectangle" };
  }

  // frameOf is an item's own frame (at, local): from its middle along its width, its half sizes, whether its edge is
  // an oval's (a round one's too), a bar counter's top in it (bar: barShape), and the floor each of its seats takes
  // (seat: a chair's or a stool's, plan.SeatSize).
  frameOf(item) {
    const piece = this.furniture(item), of = frame({ x: item.x, y: item.y }, direction(item.angle || 0));
    const { chair, bar: { stool } } = this.catalog.kitchen, seat = item.kind === "bar" ? { width: stool.width, depth: stool.width } : { width: chair.width, depth: chair.depth };
    if (item.kind === "bar") { const bar = { ...barShape(piece, this.ellipseCorners), depth: piece.depth }; return { ...of, half: bar.half, oval: false, bar, seat }; }
    return { ...of, half: { x: piece.width / 2, y: (item.kind === "piece" && piece.shape === "l" ? piece.side : piece.depth) / 2 }, oval: piece.oval, seat };
  }

  // piecesOf are the pieces an item is, where it says, with chairs or stools where the seats say; index is its place
  // in the plan, none for a new one. A bar counter's legs go up to its top's underside, or to the ceiling (placeBar).
  piecesOf(item, seats = [], index = undefined) {
    const of = this.frameOf(item), { x, y } = of.half, deep = this.catalog.kitchen.bench.seat_depth;
    const on = (...corners) => corners.map(([u, v]) => at(of, u, v)), mapped = (points) => points.map((p) => at(of, p.x, p.y));
    const chairs = () => seats.map((seat, chair) => this.piece("chair", item, this.chairCorners(of, seat), { of: index, chair }));
    if (item.kind === "bar") {
      const { bar } = of, piece = this.furniture(item), under = piece.height - this.catalog.kitchen.bar.top, { kind, outlines } = this.barLegs(piece, bar);
      const legs = outlines.map((outline) => ({ outline: mapped(outline), z0: 0, z1: kind.ceiling ? this.spec.room.height : under }));
      return [this.piece("bar", item, on([-x, -y], [x, -y], [x, y], [-x, y]), { of: index, outline: mapped(bar.outline), parts: bar.parts.map(mapped), path: mapped(bar.path), under, legs }), ...chairs()];
    }
    if (item.kind === "piece") return [this.thing(item, index)];
    // Each of a bench's seats goes from its back: one along its width, one back along its depth (plan.furnish).
    if (item.kind === "small") return this.setDown(item, index).pieces;
    if (item.kind === "bench") return [on([-x, -y], [x, -y], [x, deep - y], [-x, deep - y]), on([-x, y], [-x, deep - y], [deep - x, deep - y], [deep - x, y])].map((corners, part) => this.piece("bench", item, corners, { of: index, part }));
    return [this.piece("table", item, on([-x, -y], [x, -y], [x, y], [-x, y]), { of: index }), ...chairs()];
  }

  // barLegs are the legs of a bar counter (as furniture has it) of a shape (barShape): their kind, and the floor each
  // takes in the counter's frame (placeBar). legsApart says whether so many of a kind (its id) stand apart under an item's
  // counter, none in another (plan.legsMeet).
  barLegs(piece, shape) {
    const kind = this.legKind(piece.leg);
    const spots = legSpots(piece.legs, kind, shape), end = (k) => kind.shape === "panel" && (k === 0 || k === spots.length - 1); // an end panel: square to its end
    return { kind, outlines: spots.map((s, k) => { const { point, dir } = end(k) ? pathAtEnd(shape, s, k === spots.length - 1) : pathAt(shape, s); return legOutline(kind, shape, point, dir, piece.depth, this.legCorners); }) };
  }
  // shows are the finished surfaces a piece of furniture shows as it is now (plan.Shows): a bar counter its end panels
  // where it stands on them; unitShows a unit's (plan.UnitShows): its kind's, but no fronts on a wall cabinet too low
  // for a door over its microwave (door_from). surfacesOf are those of a unit or a piece of furniture, a chair's its
  // table's: the surfaces it may have finishes of its own of (plan.Owner). ownTargetOf is its own finish of a surface
  // where it shows that surface (ownTarget), else null: what a finish of its own may be of.
  shows(item) {
    if (item.kind === "piece") return this.option(item.kind, item.model).shows || [];
    const { legs, leg } = this.furniture(item), kind = this.legKind(leg);
    return this.catalog.item_surfaces[item.kind].filter((surface) => surface !== "panels" || legs > 0 && kind?.shape === "panel");
  }
  unitShows(module) {
    const kind = this.kind(module.kind), from = kind.door_from?.[this.modelOf(module)], { z0, z1 } = this.unit(module);
    return from && z1 - z0 < from - 1e-9 ? kind.surfaces.filter((surface) => surface !== "wall_fronts") : kind.surfaces;
  }
  surfacesOf(ref) {
    const owner = ownerOf(ref);
    return owner?.type === "module" ? this.unitShows(this.moduleAt(owner)) : owner ? this.shows(this.spec.items[owner.item]) : [];
  }
  ownTargetOf(surface, ref) { return ref && this.surfacesOf(ref).includes(surface) ? ownTarget(surface, ref) : null; }
  // ownable says whether some unit or piece of furniture may have a finish of its own of a surface: not the room's, nor
  // the backsplash, which are the kitchen's alone.
  ownable(surface) {
    return [...this.kinds.values()].some((kind) => kind.surfaces.includes(surface)) || pieceOptions(this.catalog).some((o) => o.shows?.includes(surface)) || Object.values(this.catalog.item_surfaces).some((shows) => shows.includes(surface));
  }
  // legKind is a bar counter's kind of leg of an id; none in a catalog without bar counters, which has no kinds of leg.
  legKind(id) { return this.catalog.kitchen.bar.legs?.find((k) => k.id === id); }
  legsApart(item, legs, leg) {
    const piece = this.furniture({ ...item, legs, leg });
    return !legsMeet(this.barLegs(piece, barShape(piece, this.ellipseCorners)).outlines);
  }

  // itemMove checks a table with its chairs, a bench or a bar counter with its stools moved by delta
  // and turned by turn degrees round its middle.
  itemMove(index, delta, turn = 0) {
    return this.hindrance(this.itemMoved(index, delta, turn), (p) => p.item === index);
  }
  // itemMoved are the pieces of an item so moved, its chairs or stools too unless alone.
  itemMoved(index, delta, turn = 0, alone = false) {
    const item = this.spec.items[index], moved = { ...item, x: item.x + delta.x, y: item.y + delta.y, angle: (item.angle || 0) + turn };
    return this.piecesOf(moved, alone ? [] : this.seats(index), index);
  }
  // floorMet is what the floor the pieces of an item (index: its place in the plan) take, a top's that may pass over
  // lower ones too, meets: the units standing on the floor and the pieces of other items, by their names.
  floorMet(pieces, index) {
    const floor = [...this.units.map((o) => [o.id, o.bodies.filter((b) => b.z0 < EPS)]), ...this.pieces.filter((p) => p.item !== index && !p.hangs).map((p) => [p.id, this.pieceBodies(p)])];
    const bodies = pieces.flatMap((piece) => this.pieceBodies(piece));
    return new Set(floor.filter(([, of]) => of.some((c) => bodies.some((b) => overlap(b.outline, c.outline)))).map(([id]) => id));
  }
  itemFits(index, delta, turn = 0) { return this.itemMove(index, delta, turn).ok; }

  // quarterItem is a table with its chairs, a bench or a thing turned a quarter round its middle (or by so many degrees),
  // in from the walls it would reach past: its new place, whether it stands clear there and why not (itemMove). What hangs
  // on a wall faces the room.
  quarterItem(index, by = 90) {
    const item = this.spec.items[index], angle = turned((item.angle || 0) + by);
    if (this.hangs({ type: "item", item: index })) return refused(HANGS);
    if (item.kind === "small") return this.smallTo({ ...item, angle }, item, index);
    const corners = this.piecesOf({ ...item, angle }, this.seats(index)).flatMap((p) => this.floorsOf(p).flat());
    const { shift, result } = this.inward(corners, (to) => this.itemMove(index, to, by));
    return { item: { ...item, x: item.x + shift.x, y: item.y + shift.y, angle }, ...result };
  }

  // ---- Things of furniture --------------------------------------------------------------------------------------
  // What furniture.yaml has stands, hangs or lies where it is put. One whose back goes to a wall (back) turns to the wall it
  // is dragged near; one that hangs goes along the walls and up and down them.

  // thingOf is the item of a thing a reference is of, null for anything else, hangs whether it hangs on a wall.
  thingOf(ref) { const item = ref?.type === "item" && this.spec.items[ref.item]; return item?.kind === "piece" ? item : null; }
  hangs(ref) { const item = this.thingOf(ref); return !!item && this.furniture(item).stand === "wall"; }

  // stoodAs is a thing as an item has it (index: its place in the plan, none for a new one): its pieces and its frame, as a
  // preview draws them, and whether it may be there.
  stoodAs(item, index = undefined) {
    const pieces = this.piecesOf(item, [], index), [{ base, hangs }] = pieces;
    return { item, pieces, frame: { x: item.x, y: item.y, angle: item.angle || 0, ...(hangs ? { z: base } : {}) }, ...this.hindrance(pieces, (p) => p.item === index) };
  }

  // heldThing is how a drag starts with a thing (item): the way it faces, the wall its back is at (its place in the walls, -1
  // for none), and whether it goes with its back to the walls it comes near (pulls): one whose back goes to a wall, but for
  // one that stands by a wall turned another way, which stays as it was turned.
  heldThing(item, isNew = false) {
    const angle = item.angle || 0, near = this.catalog.rules.to_wall + EPS, { corners } = this.thing(item), at_ = isNew ? null : this.backWall(corners), wall = at_ && at_.t <= near ? at_.line.wall : -1;
    const loose = () => corners.every((p) => nearestOn(this.outline, p, false).away > near);
    return { angle, wall, pulls: !!this.furniture(item).back && (isNew || wall >= 0 || loose()) };
  }
  // draggedThing is where a drag (heldThing, which it keeps up to date) takes a thing for its middle at a point: with its back
  // to the wall behind it (pulled), else there, on the grid, facing as it did last. at is the place asked for, aim where the
  // pointer has it, lined whether at is in line at a wall (pushed); with Alt (fine) no wall draws it. index is its place in
  // the plan, none for a new one.
  draggedThing(item, point, drag, metresPerPixel, fine, index = undefined) {
    const to = drag.pulls && !fine ? this.pulled(item, point, drag.wall, metresPerPixel, index) : null, by = this.stepped(item, point, fine);
    Object.assign(drag, to ? { wall: to.wall, angle: to.angle } : { wall: -1 });
    return to || { at: { x: item.x + by.x, y: item.y + by.y }, aim: point, angle: drag.angle };
  }
  // pulled is a thing against the wall no further behind it than rules.to_wall with its middle at a point: the one it is at
  // (on, its place in the walls) while that is so near, else the nearest; of a point out of the room the wall it is past.
  // Along it it goes in line with what is there (inLine). null over the open floor.
  pulled(item, point, on, metresPerPixel, index) {
    const { half } = this.frameOf(item), width = 2 * half.x, within = inside(this.outline, point);
    const near = this.walls.flatMap((line) => {
      const { s, t } = local(line, point), ends = this.ends(line), past = beyond(s, ends.lo, ends.hi);
      if (!roomFor(ends, width) || (within ? past > EPS || t < 0 || t - half.y > this.catalog.rules.to_wall : t > EPS)) return [];
      return [{ line, start: s - half.x, limits: starts(ends, width), away: Math.hypot(past, t) }];
    });
    const to = near.find(({ line }) => line.wall === on) || near.sort((a, b) => a.away - b.away)[0];
    if (!to) return null;
    const middle_ = (start) => at(to.line, clamp(start, to.limits) + half.x, half.y);
    return { wall: to.line.wall, angle: turned(angleOf(to.line.dir)), at: middle_(this.inLine(to.line, { width, depth: 2 * half.y }, to.start, index, false, metresPerPixel)), aim: middle_(to.start), lined: true };
  }
  // thingsAt are the things that stand or hang at a line's wall but for one (index), and the stretch of it each takes.
  thingsAt(line, index) {
    return this.pieces.flatMap((p) => {
      const wall = p.name === "thing" && !p.lies && p.item !== index && this.backWall(p.corners);
      return wall && wall.line.wall === line.wall && wall.t <= this.catalog.rules.to_wall + EPS ? [{ ...p, lo: wall.s, hi: wall.s + wall.width }] : [];
    });
  }
  // inLine is where a thing so wide and deep, wanted from a start along a line's wall, starts there: with its side at the
  // wall's ends or where another wall leaves it room (wallsBefore), at an opening's edge or beside what stands there (hangs:
  // what hangs there), or with its middle at the wall's, an opening's or that of anything there, within the magnet, else on
  // the grid.
  inLine(line, { width, depth }, start, index, hangs, metresPerPixel, fine = false) {
    const whole = this.ends(line), there = this.thingsAt(line, index), openings = this.openings(line);
    const edges = [whole, ...openings, ...there.filter((p) => !!p.hangs === hangs)].flatMap((o) => [o.lo, o.hi]);
    edges.push(...this.wallsBefore(line, depth).flatMap((o) => [o.lo, o.hi]));
    return this.edgeOrGrid(edges, width, start, metresPerPixel, fine, [whole, ...openings, ...there].map((o) => (o.lo + o.hi - width) / 2)).x;
  }
  // turnedAs is what of a thing of the plan moves once it is turned by so many degrees (occupied, as it would stand then).
  turnedAs(index, turn) { return this.itemMoved(index, HERE, turn).map((piece) => ({ piece: { ...piece, item: index, bodies: this.pieceBodies(piece) } })); }

  // newThing is a new thing where a drag has it (draggedThing), clear of what it would meet within the magnet of there
  // (pushed), else there, saying what is in its way.
  newThing(item, { at: to, aim, angle, lined }, magnet) {
    const put = ({ x, y }) => this.stoodAs({ ...item, x, y, angle }), own = this.piecesOf({ ...item, x: 0, y: 0, angle }).map((piece) => ({ piece: { ...piece, bodies: this.pieceBodies(piece) } }));
    const placed = this.pushed(put, to, { aim, magnet, own, lined });
    return placed.ok && Math.hypot(placed.by.x - aim.x, placed.by.y - aim.y) <= magnet + this.edit.grid ? placed : put(to);
  }

  // hungOn is a thing that hangs (index: its place in the plan, none for a new one) on a line's wall from a start, its bottom
  // so high: neither past the wall's ends nor out of the heights it may hang at (hangsAt), with the measures either side of
  // it. hangAt is one with its middle s along the wall and z up, no z for the height it has: in line with what is there
  // (inLine), its bottom or its top with what hangs there, within the magnet, else on the grid.
  hungOn(item, index, line, start, level) {
    const made = this.furniture(item), { width, depth } = made, from = clamp(start, this.startLimits(line, width)), up = clamp(level, this.hangsAt(made)), { lo, hi } = this.ends(line), to = from + width;
    const { level: _, ...rest } = item, { x, y } = at(line, from + width / 2, depth / 2), own = near(up, this.option(item.kind, item.model).level) ? {} : { level: up };
    const labels = [{ s: (lo + from) / 2, length: from - lo }, { s: (to + hi) / 2, length: hi - to }].filter((l) => l.length > EPS);
    return { ...this.stoodAs({ ...rest, x, y, angle: turned(angleOf(line.dir)), ...own }, index), line, labels, at: from, width, level: up, mid: up + made.height / 2 };
  }
  hangAt(item, index, line, { s, z }, metresPerPixel, fine) {
    const made = this.furniture(item), { width, height } = made, start = this.inLine(line, made, s - width / 2, index, true, metresPerPixel, fine);
    const levels = [this.option(item.kind, item.model).level, ...this.thingsAt(line, index).filter((p) => p.hangs).flatMap((p) => [p.base, p.height - height])];
    return this.hungOn(item, index, line, start, z === undefined ? made.level : this.edgeOrGrid(levels, 0, z - height / 2, metresPerPixel, fine).x);
  }
  // hangsAt are the least and the most the bottom of a thing (as furniture has it) may be up: what furniture.yaml lets it, no
  // higher than the ceiling leaves; the height it has where that says nothing.
  hangsAt({ height, level, limits }) {
    if (!limits?.level) return [level, level];
    const [least, most] = limits.level;
    return [least, Math.max(least, Math.min(most, this.spec.room.height - height))];
  }
  // hungAt is where a thing of the plan hangs: the wall behind it, or the nearest for one with none, and how far along it it
  // starts. hungMoved is one moved so far along that wall (along: of its line) and up.
  hungAt(index) {
    const { corners } = this.thing(this.spec.items[index]), wall = this.backWall(corners), centre = middle(corners);
    if (wall) return { line: wall.line, s: wall.s };
    const line = this.walls[nearestOn(this.outline, centre, false).edge];
    return { line, s: local(line, centre).s - this.furniture(this.spec.items[index]).width / 2 };
  }
  hungMoved(index, along, up = 0) {
    const item = this.spec.items[index], { line, s } = this.hungAt(index);
    return this.hungOn(item, index, line, s + along(line), this.furniture(item).level + up);
  }

  // atWall is the wall a thing of the plan has its back at, no further from it than a drag draws it (rules.to_wall): how far
  // along it it starts (s), how far off it its back is (gap) and how wide it is; null for one in the open, or turned
  // another way, and for what lies flat (plan.StandsAt). wallTo is it put elsewhere there: its start, its gap, how high its bottom is, what is not said as it is.
  atWall(index) {
    const { width } = this.furniture(this.spec.items[index]), { corners, hangs, lies } = this.thing(this.spec.items[index]);
    if (hangs) return { ...this.hungAt(index), gap: 0, width };
    const wall = !lies && this.backWall(corners);
    return wall && wall.t <= this.catalog.rules.to_wall + EPS ? { line: wall.line, s: wall.s, gap: Math.max(0, wall.t), width } : null;
  }
  wallTo(index, { s, gap, level }) {
    const item = this.spec.items[index], now = this.atWall(index), made = this.furniture(item);
    if (!now) return refused("It stands in the open by now, not at a wall");
    if (made.stand === "wall") return this.hungOn(item, index, now.line, s ?? now.s, level ?? made.level);
    return this.stoodAs({ ...item, ...at(now.line, (s ?? now.s) + now.width / 2, (gap ?? now.gap) + this.frameOf(item).half.y) }, index);
  }

  // resizedThing gives a thing of the plan another model, shape or sizes, or another height to hang at: one that hangs about
  // its middle on its wall, one whose back goes to a wall with its back where it was, any other about its middle; moved over
  // where something is in its way there (madeRoom).
  resizedThing(index, change) {
    const item = this.spec.items[index], was = this.frameOf(item), next = given({ ...item, ...change }), made = this.furniture(next);
    if (this.build(next) === this.build(item)) return { ...CLEAR, pieces: this.piecesOf(item, [], index) };
    const { line, s } = made.stand === "wall" ? this.hungAt(index) : {};
    const placed = line ? this.hungOn(next, index, line, s + was.half.x - made.width / 2, made.level) : this.stoodAs(this.keptBack(next, was), index);
    become(item, placed.item);
    const by = !placed.ok && this.madeRoom(index, was, []);
    if (!by) return placed;
    const moved = this.stoodAs({ ...item, x: item.x + by.x, y: item.y + by.y }, index);
    become(item, moved.item);
    return moved;
  }

  // newItem is a new table or bench standing where an item says, as it would be drawn and whether it stands clear;
  // also are pieces that will stand there with it, index the place in the plan of the one it stands in for. Of the
  // chairs its model comes with it brings those there is room for: each clear of the table or the counter and of those
  // before it, so that all of them together leave every bar counter held (plan.checkBars sees them together).
  newItem(item, also = [], index = undefined) {
    const skip = (p) => p.item === index, [own] = this.piecesOf(item); // own: the table or the counter, for its chairs or stools (clash)
    const { width, depth, height } = this.furniture(item), comes = item.chairs || this.comesWith[item.kind]?.[item.model] || [];
    const seats = [];
    for (const seat of comes) {
      const [, ...chairs] = this.piecesOf(item, [...seats, seat]);
      if (this.standsClear(chairs.slice(-1), skip, [...also, own, ...chairs.slice(0, -1)])) seats.push(seat);
    }
    const full = seats.length === comes.length, { corners: [corner] } = own;
    const result = this.hindrance(this.piecesOf(item, [], index), skip, also);
    return { item: full ? item : { ...item, chairs: seats }, pieces: this.piecesOf(item, seats), full, line: this.freeLine(corner, item.angle), at: 0, width, depth, height, ...result };
  }

  // itemAt is where a new table, bench or bar counter of a model goes for a point of the floor: a table or a counter
  // with its middle there, on the room's grid; a bench in the room's corner when the point is near where it would stand
  // there, a counter with its back to a wall the point is near (backTo), the nearest first, where there is room for it.
  // With it goes what comes with it there (set, of it and of the layout it is put in): all of it, as newItem has each.
  itemAt(kind, model, point, fine, set = (placed) => [placed]) {
    const here = this.newItem({ kind, model, x: this.cell(point.x, fine), y: this.cell(point.y, fine), angle: 0 });
    const away = (p) => Math.hypot(p.item.x - point.x, p.item.y - point.y);
    const by = kind === "bench" ? this.corners(model).filter((p) => away(p) < this.edit.island) : kind === "bar" ? this.backTo(model, point, fine) : [];
    const all = [...by.sort((a, b) => away(a) - away(b)), here].map((placed) => set(placed, this));
    return all.find(stand) || all[0];
  }

  // backTo are a new bar counter of a model with its back to each wall a point is near (edit.island) in front of it:
  // across from the point, on the room's grid, and no further along than the wall goes.
  backTo(model, point, fine) {
    const { half } = this.frameOf({ kind: "bar", model, x: 0, y: 0 });
    return this.walls.flatMap((line) => {
      const { s, t } = local(line, point);
      if (t < -EPS || t > this.edit.island || s < 0 || s > line.length || line.length < 2 * half.x) return [];
      const { x, y } = at(line, clamp(this.cell(s, fine), [half.x, line.length - half.x]), half.y);
      return [this.newItem({ kind: "bar", model, x, y, angle: turned(angleOf(line.dir)) })];
    });
  }

  // corners are a bench of a model in each corner of the room: along the wall that starts there and back along
  // the one that ends there.
  corners(model) {
    const { width, depth } = this.option("bench", model);
    return this.walls.flatMap((line, i) => {
      if (!line.square.lo) return []; // not a square corner of the room
      const { x, y } = at(line, width / 2, depth / 2);
      return [this.newItem({ kind: "bench", model, x, y, angle: turned(angleOf(line.dir)) })];
    });
  }

  // itemSpot is a place for a new table or bench of a model: a bench in the first free corner of the room, a
  // table in the clear place nearest the room's middle, one with room for all its chairs first; null when there
  // is none. Before an arch only where there is no other place (keepingWays). With it goes what comes with it there, as for
  // itemAt.
  itemSpot(kind, model, set = (placed) => [placed]) { return this.keepingWays((lay) => lay.itemSpotFor(kind, model, set)); }
  itemSpotFor(kind, model, set) {
    const corner = kind === "bench" && this.corners(model).map((placed) => set(placed, this)).find(stand);
    if (corner) return corner;
    const xs = this.outline.map((p) => p.x), ys = this.outline.map((p) => p.y), step = this.edit.grid, spots = [];
    const middle = { x: (Math.min(...xs) + Math.max(...xs)) / 2, y: (Math.min(...ys) + Math.max(...ys)) / 2 }, { half } = this.frameOf({ kind, model, x: 0, y: 0 });
    // Its middle is as far in from the room's extent as half its box, and a table's on the floor: a bench's seats and an
    // L-shaped or a half-moon counter's top go round its middle, which may not be.
    for (let x = this.cell(Math.min(...xs) + half.x); x <= Math.max(...xs) - half.x + EPS; x += step) {
      for (let y = this.cell(Math.min(...ys) + half.y); y <= Math.max(...ys) - half.y + EPS; y += step) {
        const spot = { x: this.cell(x), y: this.cell(y) };
        if (kind !== "dining" || inside(this.outline, spot)) spots.push({ ...spot, d: Math.hypot(x - middle.x, y - middle.y) });
      }
    }
    let some = null; // the nearest without room for all its chairs
    for (const { x, y } of spots.sort((p, q) => p.d - q.d)) {
      if (!this.standsClear(this.piecesOf({ kind, model, x, y, angle: 0 }))) continue; // the table first: it is quicker alone
      const placed = this.newItem({ kind, model, x, y, angle: 0 });
      if (!placed.ok || some && !placed.full) continue;
      const all = set(placed, this);
      if (!stand(all)) continue;
      if (placed.full) return all;
      some = all;
    }
    return some;
  }

  // atBench is a table of a model standing in the corner of a bench (in the plan or about to be), its top over the
  // seats' edges as far as it may reach.
  atBench(bench, model) {
    const { seat_depth: deep, table_over: over } = this.catalog.kitchen.bench;
    const seats = this.frameOf(bench), table = this.option("dining", model);
    const { x, y } = at(seats, deep - over + table.width / 2 - seats.half.x, deep - over + table.depth / 2 - seats.half.y);
    return this.newItem({ kind: "dining", model, x, y, angle: bench.angle }, this.piecesOf(bench));
  }

  // ---- Small appliances ---------------------------------------------------------------------------------------------
  // They stand on the worktops, the tables and the shelves (plan.Small). Nothing gives way to one or is stopped by it: the
  // server warns of one left standing wrong. Here one under the pointer finds what it stands on by the same rule, and is
  // not put into anything.

  small(ref) { return ref?.type === "item" && this.spec.items[ref.item]?.kind === "small"; }
  smallPiece(item, corners, z0, z1) { return { id: keyOf({ type: "item", item }), name: "small", item, corners, base: z0, height: z1 }; }
  // smallsOn are the appliances that stand on a thing of the plan: a unit, an island's units, a table or a counter.
  smallsOn(ref) { return this.smalls.filter((small) => small.on && (partOf(small.on, ref) || keyOf(small.on) === keyOf(ref))); }

  // tops are the surfaces over a point of the floor, the lowest first; roomy those with room there for an appliance so high
  // under what is over them. under is the one it stands on: the nearest to a level asked for, else the lowest with room
  // for it, the lowest where none has (plan.under).
  tops(point) { return this.surfaces.filter((s) => holds(s, point)).sort((a, b) => a.z - b.z); }
  roomy(point, height) {
    const over = (s) => Math.min(this.spec.room.height, ...this.solids.flatMap((o) => o.bodies).filter((b) => b.z0 > s.z + EPS && inside(b.outline, point)).map((b) => b.z0));
    return this.tops(point).filter((s) => over(s) - s.z >= height - EPS);
  }
  under(point, height, level = 0) {
    const all = this.tops(point), off = (s) => Math.abs(s.z - level);
    if (level > 0) return all.reduce((best, s) => (best && off(best) <= off(s) + EPS ? best : s), null);
    return this.roomy(point, height)[0] || all[0] || null;
  }

  // level are the surfaces so high; whole says whether an appliance (item) stands on those with its middle and the whole
  // floor it takes, a hole in a half-moon counter under none of it (plan.Analysis.appliances: over the edge).
  level(z) { return this.surfaces.filter((s) => Math.abs(s.z - z) < this.touching); }
  whole(item, z) {
    const level = this.level(z), floor = inset(this.boxOf(item).corners, this.loose.furniture);
    return [item, ...floor].every((p) => level.some((s) => holds(s, p))) && !uncovered(floor, level.flatMap((s) => s.held)).length;
  }

  // grounds are the convex floors an appliance may stand whole on, on a surface, in the surface's own frame (of): its
  // parts (a round table's top, an arm of a counter), and along its back the tops level with it, their backs in line with
  // it, as far as they go side by side: each as deep as one of them, along those as deep.
  grounds(surface, of) {
    const flat = (s) => s.parts.map((part) => counterClockwise(part.map((p) => inFrame(of, p)))), parts = flat(surface), half = this.touching / 2;
    const boxes = (all) => all.flatMap((part) => {
      const x = spanOf(part, (p) => p.x), y = spanOf(part, (p) => p.y), ends = (v, [lo, hi]) => near(v, lo) || near(v, hi);
      return part.length === 4 && part.every((p) => ends(p.x, x) && ends(p.y, y)) ? [{ x, y }] : [];
    });
    const level = boxes(this.level(surface.z).flatMap(flat));
    return [...parts, ...boxes(parts).flatMap(({ x, y: [back] }) => {
      const row = level.filter((b) => Math.abs(b.y[0] - back) < this.touching);
      return [...new Set(row.map((b) => b.y[1]))].flatMap((front) => {
        const along = merged(row.filter((b) => b.y[1] > front - this.touching).map((b) => ({ lo: b.x[0] - half, hi: b.x[1] + half }))).find((s) => shares(s.lo, s.hi, ...x));
        return along ? [[[along.lo + half, back], [along.hi - half, back], [along.hi - half, front], [along.lo + half, front]].map(([u, v]) => ({ x: u, y: v }))] : [];
      });
    })];
  }

  // footing says where the middle of an appliance (as an item has it, turned as it is) goes for it to stand whole on a
  // surface, as near as may be to a point: there, else on one of its grounds, or where none is that large on a top of
  // many parts (a half-moon counter's) at the nearest cell of it that takes it; with the air its maker wants behind it where
  // its back is to the wall and there is room for that (airy; false: right up to the wall). One too large for any of them goes over the middle of the one it is
  // least too large for, as far as it is.
  footing(item, surface, airy = true) {
    const of = frame(HERE, direction(surface.angle)), grounds = this.grounds(surface, of), { corners, made } = this.boxOf(item), own = inFrame(of, item);
    const reach = corners.map((p) => { const { x, y } = inFrame(of, p); return { x: x - own.x, y: y - own.y }; }), least = Math.min(...reach.map((r) => r.y));
    // Where its middle may be on a ground; on one just as large as it is, but for the rounding (1e-9), there alone.
    const within = (ground, slack) => edges(ground).reduce((left, [a, b]) => {
      const long = Math.hypot(b.x - a.x, b.y - a.y), out = Math.min(...reach.map((r) => (b.x - a.x) * r.y - (b.y - a.y) * r.x));
      return long < EPS ? left : cut(left, (p) => (turn(a, b, p) + out) / long + slack);
    }, ground);
    const stands = grounds.map((ground) => [0, 1e-9].map((slack) => within(ground, slack)).find((left) => left.length)).filter(Boolean);
    const all = surface.parts.flat().map((p) => inFrame(of, p)), [x0, x1] = spanOf(all, (p) => p.x), [y0, y1] = spanOf(all, (p) => p.y);
    const taken = (point) => this.whole({ ...item, x: point.x, y: point.y }, surface.z);
    for (const step of surface.parts.length > 2 ? [this.edit.grid, this.edit.grid / 2] : []) {
      if (stands.length) break;
      for (let y = y0; y <= y1; y += step) for (let x = x0; x <= x1; x += step) if (taken(at(of, x, y))) stands.push([{ x, y }]);
    }
    const back = y0 + made.air.behind, walled = surface.ref.type === "module" && this.lineOf(surface.ref.run).wall >= 0 && near(turned((item.angle || 0) - surface.angle), 0);
    const aired = airy && walled ? stands.map((left) => cut(left, (p) => p.y + least - back + 1e-9)).filter((left) => left.length) : [], places = aired.length ? aired : stands;
    const put = (p, all) => { const to = all.map((outline) => closest(outline, p)).reduce((best, q) => (best && Math.hypot(best.x - p.x, best.y - p.y) <= Math.hypot(q.x - p.x, q.y - p.y) ? best : q), null); return at(of, to.x, to.y); };
    if (places.length) return (point) => (walled || !taken(point) ? put(inFrame(of, point), places) : { x: point.x, y: point.y });
    const half = { x: Math.max(...reach.map((r) => Math.abs(r.x))), y: Math.max(...reach.map((r) => Math.abs(r.y))) };
    const { ground, x, y } = grounds.map((ground) => ({ ground, x: spanOf(ground, (p) => p.x), y: spanOf(ground, (p) => p.y) }))
      .sort((a, b) => { const over = ({ x, y }) => Math.max(0, 2 * half.x - x[1] + x[0]) + Math.max(0, 2 * half.y - y[1] + y[0]); return over(a) - over(b); })[0];
    const fit = (v, [lo, hi], by) => (hi - lo < 2 * by ? (lo + hi) / 2 : clamp(v, [lo + by, hi - by]));
    return (point) => { const p = inFrame(of, point); return put({ x: fit(p.x, x, half.x), y: fit(p.y, y, half.y) }, [ground]); };
  }

  // boxOf is the floor an appliance takes, from its back, and what it is (furniture); setDown how it stands where an item
  // says: on what, how high, and whether it goes there: not on nothing, nor into what is there, another appliance too
  // (index: its own place in the plan; on: what it stands on, where that is known). Its pieces and its frame are as a
  // preview draws them.
  boxOf(item) {
    const of = this.frameOf(item), { x, y } = of.half;
    return { made: this.furniture(item), corners: [[-x, -y], [x, -y], [x, y], [-x, y]].map(([u, v]) => at(of, u, v)) };
  }
  setDown(item, index = undefined, on = this.under(item, this.furniture(item).height, item.level)) {
    const { made, corners } = this.boxOf(item), z0 = on?.z ?? 0, z1 = z0 + made.height, own = [{ outline: corners, z0, z1 }];
    const hits = on ? [...this.solids, ...this.smalls.filter((s) => s.item !== index).map((s) => ({ ...s, name: `the ${this.name({ type: "item", item: s.item }).toLowerCase()}`, ref: { type: "item", item: s.item } }))].filter((o) => collide(own, o.bodies)) : [];
    const result = !on ? refused("There is nothing to stand on there: a worktop, a table or a shelf")
      : z1 > this.spec.room.height + EPS ? refused("It is too high to stand there under the ceiling")
      : hits.length ? refused(`There is no room for it there: ${hits[0].name} is in its way`, hits.map((o) => o.ref).filter(Boolean))
      : this.intoWall(corners, z0) ? refused("There is no room for it there: the wall is in its way") : CLEAR;
    return { ...result, item, on, pieces: [this.smallPiece(index, corners, z0, z1)], frame: { x: item.x, y: item.y, angle: item.angle || 0, z: z0 } };
  }

  // intoWall says whether a rectangle on what is so high reaches into a wall: a corner of it out of the room, over no top.
  intoWall(corners, z) { return inset(corners, this.loose.furniture).some((p) => !inside(this.outline, p) && !this.level(z).some((s) => holds(s, p))); }
  // airy says whether an appliance put down (setDown) has the air its maker wants: nothing over it, behind it and at each
  // side of it so near, no ceiling and no wall (plan.airless).
  airy({ item, frame: { z } }) {
    const of = this.frameOf(item), { x, y } = of.half, { height, air: { above, behind, beside } } = this.furniture(item), top = z + height;
    const free = (x0, x1, y0, y1, z0, z1) => {
      const outline = [[x0, y0], [x1, y0], [x1, y1], [x0, y1]].map(([u, v]) => at(of, u, v));
      return !collide([{ outline, z0, z1 }], [...this.solids, ...this.smalls].flatMap((o) => o.bodies)) && (z0 >= top || !this.intoWall(outline, z));
    };
    const low = Math.min(z + this.airFrom, top);
    return (!above || top + above <= this.spec.room.height + EPS && free(-x, x, -y, y, top, top + above)) && (!behind || free(-x, x, -y - behind, -y, low, top))
      && (!beside || free(-x - beside, -x, -y, y, low, top) && free(x, x + beside, -y, y, low, top));
  }

  // smallTo is an appliance (item; index: its place in the plan, none for a new one) with its middle taken to a point: on
  // what is there, whole (footing), turned to it as it was to what it stood on; to a point past an edge by less than it is
  // large, on what is nearest. level is the one of the tops over one another it is to stand on, none: the lowest. asked is
  // what was asked for: that puts it there again, where its own place may be taken for one on something else.
  smallTo(item, { x, y, level }, index = undefined) {
    const { level: _, ...own } = item, made = this.furniture(item), was = this.smalls.find((s) => s.item === index)?.on;
    const from = was && this.surfaces.find((s) => keyOf(s.ref) === keyOf(was)), reach = Math.max(made.width, made.depth) / 2;
    const off = (s) => Math.min(...s.parts.map((part) => distance(part, { x, y })));
    const on = this.under({ x, y }, made.height, level) || this.surfaces.map((s) => ({ s, d: off(s) })).filter(({ d }) => d < reach).sort((a, b) => a.d - b.d || a.s.z - b.s.z)[0]?.s;
    const next = { ...own, x, y, angle: turned((item.angle || 0) + (on ? on.angle - (from ? from.angle : 0) : 0)) };
    return { ...(on ? this.putOn(next, on, index) : this.setDown(next, index)), asked: { x, y, level } };
  }
  // putOn is an appliance put whole on a top (footing), near where it is, its level said where it would be taken to stand on
  // another there (leveled).
  putOn(item, on, index, to = null) {
    const put = (to) => { const next = { ...item, ...to(item) }; return this.setDown({ ...next, ...this.leveled(next, on) }, index, on); };
    if (to) return put(to);
    const placed = put(this.footing(item, on)), close = placed.ok ? null : put(this.footing(item, on, false)); // what is before it may leave no room for its air
    return close?.ok ? close : placed;
  }
  leveled(item, on) { return this.under(item, this.furniture(item).height, item.level)?.z === on.z ? {} : { level: on.z }; }
  // levels are the tops over one another an appliance of the plan may stand on where it is: the one it is on, and those
  // with room for it.
  levels(index) {
    const item = this.spec.items[index], roomy = this.roomy(item, this.furniture(item).height), on = this.under(item, this.furniture(item).height, item.level);
    return this.tops(item).filter((s) => s === on || roomy.includes(s));
  }

  // smallSpot is a place for a new appliance of a model (or as an item has it), whole on what it stands on: on the thing
  // selected (near) where there is one, else on the worktops along the walls, the islands', the tables and the counters,
  // where none of them has one on whatever else there is; along each from its start, at its back first, by the cells of the
  // grid and right up to what stands on it, with the air it wants from that and without. Of the places on
  // the thing selected, and of those on the worktops, the tables and the counters, the first with the air its maker wants,
  // the first of all where none has it. Null when there is none.
  smallSpot(item, near_ = null) {
    const made = this.furniture(item), step = this.edit.grid;
    const rank = (s) => {
      if (near_ && (keyOf(s.ref) === keyOf(near_) || this.small(near_) && keyOf(this.smalls.find((o) => o.item === near_.item)?.on) === keyOf(s.ref))) return 0;
      if (s.ref.type === "item") return 3;
      const { line, unit } = this.placedAt(s.ref);
      return unit.kind.row === "base" ? (line.wall >= 0 ? 1 : 2) : 4;
    };
    let some = null;
    for (const s of [...this.surfaces].sort((a, b) => rank(a) - rank(b))) {
      if (some && (rank(some.on) === 0 && rank(s) || rank(s) === 4)) break; // there without its air, if with none
      const of = frame(HERE, direction(s.angle)), all = s.parts.flat().map((p) => inFrame(of, p)), turnedTo = { ...item, x: 0, y: 0, angle: s.angle }, ways = [true, false].map((airy) => this.footing(turnedTo, s, airy)), tried = new Set();
      const there = [...this.solids, ...this.smalls].flatMap((o) => o.bodies).filter((b) => b.z1 > s.z + EPS && b.z0 < s.z + made.height - EPS).map((b) => b.outline.map((p) => inFrame(of, p)));
      const from = (along, size, air) => {
        const [lo, hi] = spanOf(all, along), out = there.flatMap((b) => { const [b0, b1] = spanOf(b, along); return [0, air].flatMap((off) => [b0 - off - size / 2, b1 + off + size / 2]); }).filter((v) => lo < v && v < hi);
        for (let v = lo + Math.min(size, hi - lo) / 2; v <= hi + EPS; v += step) out.push(v);
        return out.sort((a, b) => a - b);
      };
      if (!this.whole({ ...turnedTo, ...ways[0](at(of, all[0].x, all[0].y)) }, s.z)) continue; // too large for it
      for (const to of ways) for (const y of from((p) => p.y, made.depth, made.air.behind)) for (const x of from((p) => p.x, made.width, made.air.beside)) {
        const point = to(at(of, x, y)), key = `${point.x.toFixed(6)},${point.y.toFixed(6)}`;
        if (tried.has(key)) continue;
        tried.add(key);
        const placed = this.putOn({ ...turnedTo, ...point }, s, undefined, () => point);
        if (!placed.ok) continue;
        if (this.airy(placed)) return placed;
        some ||= placed;
      }
    }
    return some;
  }

  // brought is where the appliances of the plan go with what they stand on once a change is made: was is the layout before
  // it, moved where each thing of that went. One goes as its unit, its table or its counter goes and turns, up and down
  // with its shelf; one on a unit made wider or narrower stays where it is while the unit is still under it. It stands on
  // the same thing after, whatever is over that by then (leveled); where that thing is gone it stays as it was, as does one
  // the change itself put somewhere.
  brought(was, moved) {
    return was.smalls.flatMap(({ item: index, on }) => {
      const ref = moved({ type: "item", item: index }), to = on && moved(on), top = to && this.surfaces.find((s) => keyOf(s.ref) === keyOf(to));
      const item = ref && this.spec.items[ref.item];
      if (!item || !top || JSON.stringify(item) !== JSON.stringify(was.spec.items[index])) return [];
      const from = was.frameAt(on), now = this.frameAt(to);
      const still = Math.hypot(now.x - from.x, now.y - from.y) < SHOWN && near(turned(turnOf(from, now)), 0);
      const sized = on.type === "module" && !sameWidth(this.placedAt(to), was.placedAt(on)) && holds(top, item);
      const turn = still || sized ? {} : { ...carry(from, now)(item), angle: turned((item.angle || 0) + turnOf(from, now)) }, next = { ...item, ...turn };
      const place = holds(top, next) ? turn : { ...turn, ...this.footing(next, top)(next) }, change = { ...place, ...this.leveled({ ...next, ...place }, top) };
      return Object.keys(change).length ? [{ item: ref.item, ...change }] : [];
    });
  }

  // ---- Chairs: each stands where its table's frame says (spec item.chairs), null for its model's own.

  // resizePlacement gives a draft item another model, shape or sizes (a bar counter's height and legs too):
  // a table or a counter about its middle, a counter's back and a bench's corner where they were, else, with something
  // in its way there, moved over to where there is room for it (madeRoom). Its
  // chairs or stools stay as far from its edge as they are; one with no room there then goes to the next free place at
  // it. Where they leave it none, all are seated anew, or else stay on the floor where they are.
  resizePlacement(index, change) {
    if (this.small({ type: "item", item: index })) return this.resized(index, change);
    if (this.thingOf({ type: "item", item: index })) return this.resizedThing(index, change);
    const item = this.spec.items[index], was = this.frameOf(item), seats = item.kind === "bench" ? [] : this.seats(index);
    const placed = (result, chairs = seats) => ({ ...result, pieces: this.piecesOf(item, chairs, index) });
    const next = given({ ...item, ...change });
    if (this.build(next) === this.build(item)) return placed(CLEAR);
    become(item, next);
    let now = this.frameOf(item);
    if (seats.length) item.chairs = seats; // those its model comes with are the ones that stay: from now on the plan lists them
    // On the same floor a table or a bench stands as it did; a bar counter may stand on other legs, up to another height.
    if (item.kind !== "bar" && now.oval === was.oval && now.half.x === was.half.x && now.half.y === was.half.y) return placed(CLEAR);
    if (item.kind === "bench") Object.assign(item, at(was, now.half.x - was.half.x, now.half.y - was.half.y));
    Object.assign(item, this.keptBack(item, was));
    now = this.frameOf(item);
    const own = (p) => p.item === index, chairs = item.chairs || [], preferred = chairs.map((seat) => this.reseated(seat, was, now)), { x, y } = item;
    // stands is how it stands where it is by now: whether its floor is clear there (result), and the places of all its
    // chairs at it, null when one finds none.
    const stands = () => {
      const body = this.piecesOf(item, [], index), result = this.hindrance(body, own);
      // seated are all the chairs at the table, each where stay has it if it fits there, null when one finds no place.
      const seated = (stay) => {
        const to = new Map(), fits = (seat, chair) => this.chairFits(index, chair, seat, own, [...body, ...[...to].map(([c, at]) => this.chairPiece(index, c, at))]);
        stay.forEach((there, c) => { if (there && fits(there, c)) to.set(c, there); });
        const all = chairs.every((_, c) => { const at = to.get(c) || this.placeAt(now, (seat) => fits(seat, -1)) || this.placeAt(now, (seat) => fits(seat, c)); if (at) to.set(c, at); return at; });
        return all ? to : null;
      };
      return { body, result, places: result.ok && (seated(preferred) || seated([]) || seated(chairs)) };
    };
    // Where it was asked to; else moved over with its chairs as they would stand at it; else alone, they finding theirs.
    const there = stands();
    let { places } = there;
    for (const with_ of places ? [] : chairs.length ? [preferred, []] : [[]]) {
      const by = this.madeRoom(index, was, with_);
      if (!by) continue;
      Object.assign(item, { x: x + by.x, y: y + by.y });
      if ((places = stands().places)) break;
      Object.assign(item, { x, y });
    }
    if (!places) {
      const { body, result } = there;
      // Diagnose the arrangement drawn, never the last seat tried during the search.
      const shown = preferred.map((seat, c) => seat || chairs[c]);
      const others = shown.map((seat, c) => this.chairPiece(index, c, seat));
      const stopped = together([result, ...shown.map((seat, c) =>
        this.chairPlacement(index, c, seat, own, [...body, ...others.filter((p) => p.chair !== c)]))]);
      if (!result.ok) return placed({ ...result, blockers: stopped.blockers }, shown);
      const why = `There is no room for all its ${SEATS[item.kind].seat}s: take one away`;
      return placed(refused([why, stopped.why].filter(Boolean).join(". "), stopped.blockers), shown);
    }
    for (const [c, at] of places) Object.assign(chairs[c], at);
    return placed(CLEAR, chairs);
  }

  // madeRoom is how far an item given another box (was: its frame before) moves over to stand clear with those of its
  // chairs or stools given: to the nearest place where it does, up against what was in its way (nearby), of those where
  // the larger of its two boxes takes all the floor of the smaller, so that it grows to the side with room for it, in a
  // gap as wide as it too, and never leaves its place. null when it stands clear at none.
  madeRoom(index, was, seats) {
    const item = this.spec.items[index], { x, y } = item, { half } = this.frameOf(item), own = (p) => p.item === index, seen = new Map();
    const slack = { x: Math.abs(half.x - was.half.x), y: Math.abs(half.y - was.half.y) }, reach = 2 * Math.hypot(slack.x, slack.y);
    if (reach < EPS) return null;
    const pieces = (by) => this.piecesOf({ ...item, x: x + by.x, y: y + by.y }, seats, index);
    const clear = (by) => {
      const off = inFrame(was, { x: x + by.x, y: y + by.y });
      if (Math.abs(off.x) > slack.x + EPS || Math.abs(off.y) > slack.y + EPS) return false;
      const there = this.exactly(() => this.hindrance(pieces(by), own));
      for (const ref of there.blockers) seen.set(keyOf(ref), ref);
      return there.ok;
    };
    // How far each way it may go at most, a side of the larger box in line with the smaller one's.
    const from = moveIn(was, { x: x - was.origin.x, y: y - was.origin.y });
    const bounds = [[was.dir, slack.x, from.s], [was.normal, slack.y, from.t]].flatMap(([n, most, off]) => [{ n, k: -most - off, side: 1 }, { n, k: most - off, side: -1 }]);
    const none = { x: 0, y: 0 }, moving = pieces(none).map((piece) => ({ piece: { ...piece, item: index, bodies: this.pieceBodies(piece) } }));
    clear(none);
    // What it meets where it is tried may be more than it met before: looked for again round that, until it is not.
    for (let met = 0; met < seen.size;) {
      met = seen.size;
      const round = [...seen.values()].flatMap((ref) => this.occupied(ref).filter((thing) => !thing.piece || !own(thing.piece)).map((thing) => ({ ...thing, ref })));
      const by = this.nearby(moving, this.apartOf(moving, round), none, reach, clear, bounds);
      if (by) return by;
    }
    return null;
  }

  // resized gives a small appliance another model or sizes, where it stands and whole on it, on that same thing.
  resized(index, change) {
    const item = this.spec.items[index], next = given({ ...item, ...change });
    const own = this.smalls.find((s) => s.item === index).on, on = own && this.surfaces.find((s) => keyOf(s.ref) === keyOf(own));
    const placed = on ? this.putOn(next, on, index) : this.smallTo(next, item, index);
    become(item, placed.item);
    return placed;
  }

  // reshaped is the change (resize) that gives a table or a bar counter another shape: an oval of one as deep as it is
  // wide is as deep for its width as the catalog's own.
  reshaped(index, shape) {
    const item = this.spec.items[index], { width, depth, shape: now } = this.furniture(item), model = this.option(item.kind, item.model);
    if (shape === now) return {};
    const change = { shape: shape === model.shape ? null : shape };
    if (item.kind === "piece" || shape !== "oval" || Math.abs(width - depth) > EPS) return change;
    const own = this.option(item.kind, this.tables.find((t) => t.shape === shape).model);
    return { ...change, width, depth: clamp(this.cell((width * own.depth) / own.width), this.sizes.table.depth) };
  }

  // remodel gives an item of the plan another model in its sizes, a bench in its corner, a table with the chairs
  // of that model there is room for, moved over where it has none where it stood (madeRoom): whether it stands clear
  // then, why not and what is in its way (newItem, resizePlacement).
  remodel(index, model) {
    const item = this.spec.items[index], { kind, x, y, angle } = item, was = this.frameOf(item);
    if (kind === "bench" || kind === "small") return this.resizePlacement(index, { model, width: null, depth: null, height: null });
    if (kind === "piece") return this.resizePlacement(index, { model, shape: null, width: null, depth: null, height: null, side: null, level: null, mirror: null });
    const next = this.keptBack({ kind, model, x, y, angle }, was), placed = this.newItem(next, [], index);
    become(item, placed.item);
    const by = !placed.ok && this.madeRoom(index, was, []);
    if (!by) return placed;
    const moved = this.newItem({ ...next, x: next.x + by.x, y: next.y + by.y }, [], index);
    become(item, moved.item);
    return moved;
  }

  // keptBack is a bar counter, or a thing whose back goes to a wall, as an item has it once its box is another (was: its frame before), its back where it was,
  // at a wall or not: made deeper, given a longer other arm or another model, it comes forward. Anything else is as it is.
  keptBack(item, was) { return item.kind === "bar" || item.kind === "piece" && this.furniture(item).back ? { ...item, ...at(was, 0, this.frameOf(item).half.y - was.half.y) } : item; }

  // reseated is where a chair stands once its table's frame is another: as far from the edge, on the same side of
  // a table with sides, the same way from the middle of an oval one. A stool at a bar counter stays at the stretch of
  // its middle line it is nearest (reseatedBar).
  reseated({ x, y, facing }, was, now) {
    if (was.bar && now.bar) return reseatedBar({ x, y, facing }, was.bar, now.bar);
    if (!was.oval && !now.oval) {
      const along = (v, half, next) => (Math.abs(v) > half ? v + Math.sign(v) * (next - half) : (v * next) / half);
      return { x: along(x, was.half.x, now.half.x), y: along(y, was.half.y, now.half.y), facing };
    }
    const from = Math.hypot(x, y);
    if (from < EPS) return { x, y, facing };
    const out = { x: x / from, y: y / from }, to = from - edgeAt(was, out) + edgeAt(now, out);
    return { x: out.x * to, y: out.y * to, facing: this.facingTable(now, out.x * to, out.y * to, facing) };
  }

  // seats are where a table's chairs stand in its frame, as the plan file keeps them: the file's own, or
  // those of the model where the server put them. They can be changed and given to the plan.
  seats(index) {
    const item = this.spec.items[index], of = this.frameOf(item);
    return item.chairs || this.pieces.filter((p) => p.name === "chair" && p.item === index).map(({ rect, chair }) => {
      const { s: x, t: y } = moveIn(of, left(rect.Dir)), seat = { ...inFrame(of, middle(rectCorners(rect))), facing: angleOf({ x, y }) };
      this.names.set(seat, { type: "chair", item: index, chair });
      return seat;
    });
  }

  // chairCorners are the floor a chair or a stool takes where a seat puts it in its table's or counter's frame (the
  // server's SeatRect).
  chairCorners(of, { x, y, facing }) {
    const { width, depth } = of.seat, seat = frame({ x, y }, direction(facing));
    return [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([a, f]) => { const p = at(seat, (f * depth) / 2, (-a * width) / 2); return at(of, p.x, p.y); });
  }

  // chairPiece is a chair of a table (its number, -1 for a new one) where a seat puts it.
  chairPiece(index, chair, seat) { return this.piece("chair", index, this.chairCorners(this.frameOf(this.spec.items[index]), seat), { chair }); }

  // chairPlacement checks a chair where a seat puts it: clear of everything but what skip picks (itself), its
  // own table or counter as clash has it, and under that no further than its front (its middle off the top), unless it
  // stands so already.
  chairPlacement(index, chair, seat, skip = (p) => p.item === index && p.name === "chair" && p.chair === chair, also = []) {
    const piece = this.chairPiece(index, chair, seat), under = this.pieces.find((p) => p.id === piece.id)?.under;
    const result = this.hindrance([piece], skip, also);
    if (under || !onTop(this.frameOf(this.spec.items[index]), seat)) return result;
    const table = { type: "item", item: index };
    return refused(`${this.describe(piece)} would be too far under the ${this.name(table).toLowerCase()}`, [table, ...result.blockers]);
  }
  chairFits(...args) { return this.chairPlacement(...args).ok; }

  // quarterChair is a chair turned a quarter where it stands: its seat, and whether it fits so.
  quarterChair(index, chair) {
    const own = this.seats(index)[chair], seat = { ...own, facing: turned(own.facing + 90) };
    return { seat, ...this.chairPlacement(index, chair, seat) };
  }

  // facingTable is the way a chair at a point of a table's frame faces: the table, as nearestEdge has it, when it stands
  // within a chair's depth of it (facingAt: that edge, else null), else the way it faced.
  facingTable(of, x, y, facing) { return this.facingAt(of, x, y)?.inward ?? facing; }
  facingAt(of, x, y) {
    const edge = nearestEdge(of, { x, y });
    return edge.away <= of.seat.depth ? edge : null;
  }

  // chairTurnsAt are how far along a way (dir: of one metre) a chair dragged so, up to far, comes within a chair's depth
  // of its table or goes out of it (facingAt), so turning to face it or back (chairMove): found a fine cell at a time,
  // then to the edge (boundary). Between two such, or one and what is in its way, it may stand clear for less than a
  // cell (Layout.pushed: turns).
  chairTurnsAt(index, chair, dir, far) {
    const of = this.frameOf(this.spec.items[index]), seat = this.seats(index)[chair];
    const faces = (d) => { const by = moveIn(of, { x: dir.x * d, y: dir.y * d }); return !!this.facingAt(of, seat.x + by.s, seat.y + by.t); };
    const out = [];
    for (let lo = 0; lo < far; lo += this.edit.fine) {
      const hi = Math.min(lo + this.edit.fine, far), was = faces(lo);
      if (faces(hi) !== was) out.push(this.boundary((d) => faces(d) === was, lo, hi));
    }
    return out;
  }

  // chairTurns are a chair where it stands as it may come to face once moved (chairMove turns it to face its table where
  // it comes beside it): as it faces now, as it would where the pointer has it (moved by aim), and square to each side of
  // its table's frame (Layout.pushed: shapes); chairRound is the room it may take whichever way it faces, a circle round
  // its middle through its corners (pushed: own).
  chairTurns(index, chair, aim) {
    const of = this.frameOf(this.spec.items[index]), seat = this.seats(index)[chair], by = moveIn(of, aim);
    const facings = new Set([seat.facing, this.facingTable(of, seat.x + by.s, seat.y + by.t, seat.facing), 0, 90, 180, -90]);
    return [...facings].map((facing) => { const piece = this.chairPiece(index, chair, { ...seat, facing }); return [{ piece: { ...piece, bodies: this.pieceBodies(piece) } }]; });
  }
  chairRound(index, chair) {
    const { corners } = this.chairPiece(index, chair, this.seats(index)[chair]), centre = middle(corners);
    return [{ round: { centre, radius: Math.max(...corners.map((p) => Math.hypot(p.x - centre.x, p.y - centre.y))) } }];
  }

  // chairMove is where a chair dragged by delta on the floor goes (delta on the grid already): its seat,
  // facing the table when it ends up beside it, and whether it fits there.
  chairMove(index, chair, delta) {
    const of = this.frameOf(this.spec.items[index]), seat = this.seats(index)[chair], by = moveIn(of, delta);
    const x = seat.x + by.s, y = seat.y + by.t;
    const next = { x, y, facing: this.facingTable(of, x, y, seat.facing) };
    return { seat: next, ...this.chairPlacement(index, chair, next) };
  }

  // chairAt is a new chair for a point of the floor at the table whose edge is nearest it, facing that table when it
  // is beside it, a new stool (kind: "bar") so at a bar counter; null without one.
  chairAt(point, kind = "dining") {
    const tables = this.spec.items.flatMap((item, index) => {
      if (item.kind !== kind) return [];
      const of = this.frameOf(item), { x, y } = inFrame(of, point);
      return [{ index, of, x, y, away: nearestEdge(of, { x, y }).away }];
    });
    if (!tables.length) return null;
    const { index, x, y, of } = tables.reduce((a, b) => (b.away < a.away ? b : a)), seat = { x, y, facing: this.facingTable(of, x, y, 90) };
    const { width, depth } = of.seat, piece = this.chairPiece(index, -1, seat), [a, b] = piece.corners;
    const line = this.freeLine(a, angleOf({ x: b.x - a.x, y: b.y - a.y }));
    return { item: index, seat, pieces: [piece], line, at: 0, width, depth, height: piece.height, ...this.chairPlacement(index, -1, seat) };
  }

  // chairSpot is a place for one more chair at a table or stool at a counter, null when none is free; placeAt the first
  // place at a table (its frame) where a chair fits, pushed in and facing it: along the longer sides of one with sides
  // first, from their middles out, then at its ends; all round an oval one; at a counter, as far out as its stools are put
  // (plan.BarSeats), along its front from the middle of its middle line out, then along its back.
  chairSpot(index) { return this.placeAt(this.frameOf(this.spec.items[index]), (seat) => this.chairFits(index, -1, seat)); }
  placeAt(of, fits) {
    const { half, oval, bar } = of, { depth, tuck } = this.catalog.kitchen.chair;
    const out = depth / 2 - depth * tuck, places = [];
    if (bar) {
      const { stool } = this.catalog.kitchen.bar, off = bar.depth / 2 + stool.width / 2 - stool.width * stool.tuck, mid = pathLength(bar.path) / 2, along = [mid];
      for (let s = this.edit.grid; s <= mid + EPS; s += this.edit.grid) along.push(mid + s, mid - s);
      const side = (sign) => along.map((s) => { const { point, dir } = pathAt(bar, s), out = left(dir); return { x: point.x + sign * out.x * off, y: point.y + sign * out.y * off, facing: angleOf({ x: -sign * out.x, y: -sign * out.y }) }; });
      return [...side(1), ...side(-1)].find(fits) || null;
    }
    if (oval) {
      for (let k = 0; k < 24; k++) {
        const edge = direction((k * 360) / 24), x = half.x * edge.x, y = half.y * edge.y, back = direction(this.facingTable(of, x, y, 0));
        places.push([x - back.x * out, y - back.y * out]);
      }
    } else {
      const along = [0], long = half.x >= half.y, sides = (s, off) => [-1, 1].map((sign) => (long === off ? [sign * (half.x + out), s] : [s, sign * (half.y + out)]));
      for (let s = this.edit.grid; s <= Math.max(half.x, half.y); s += this.edit.grid) along.push(s, -s);
      places.push(...along.flatMap((s) => sides(s, false)), ...sides(0, true));
    }
    return places.map(([x, y]) => ({ x, y, facing: this.facingTable(of, x, y, 0) })).find(fits) || null;
  }

  // stepped is a move on the floor from one point to another in cells of the room's grid (fine: the fine one).
  stepped(from, to, fine) {
    return { x: this.cell(to.x - from.x, fine), y: this.cell(to.y - from.y, fine) };
  }

  // pushed is where a thing on the floor goes when moved by delta (move(by): its placement moved by so much; a drag's
  // delta is on the grid, aim where the pointer is), up against what it meets. Of a drag, what it would meet within
  // the magnet of the pointer, the pointer's way, stops it there; of a step, what it meets on the way. Else it goes the
  // whole way where it stands clear there, or as far towards there as it does, never past what is in the way. What its
  // floor first meets (bare(by): whether it meets nothing new), a top that may pass over a lower unit too, stops it at its
  // edge first, within the magnet or on the way of a step: pushed again, it goes on over it. The placement has the move
  // it makes (by); one that stops short of the pointer goes, saying what it stands up against (settle). One that cannot
  // leave its place says why: a step what it stands up against, a drag as the whole move would. A drag that cannot end
  // where it is asked to ends at the clear place nearest the pointer (given own: what of the thing moves, occupied): the
  // pointer's own place; else, within the magnet of it, where the thing touches what is round it there or is still held up
  // (nearby: flush with it, in a corner or in a gap as wide as it); else back on its way where it stands clear (lastClear),
  // or on that way or the pointer's, up to the magnet past it, flush with what was in the way (flush), in a gap as wide as
  // it too. With Alt (no magnet) a drag keeps to the cell's way (lastClear, flush); a step, or a drag without own, goes
  // back on it alone (lastClear). What it touches is found from how it stands (shapes: own as it is), or, of a thing that
  // turns as it goes (a chair), from each way it may come to face, each place found checked as it comes to stand there;
  // own is then the room it may take whichever way it faces (round), which bounds how far its way goes (roomAhead), and
  // turns(dir, far) how far along a way it turns: a hair either side of each is tried too, on both ways and a step's,
  // near the pointer among what touches there, else among the rest. A place in line at a wall (lined: inLine) is taken as
  // it is where it stands clear there.
  pushed(move, delta, { aim = delta, magnet = 0, bare = null, step = false, own = null, shapes = own && [own], turns = null, lined = false } = {}) {
    const length = Math.hypot(delta.x, delta.y), whole = { ...move(delta), by: delta };
    if (lined && whole.ok) return whole;
    const seen = new Map(), clear = (by) => { // whether it stands clear moved so, what is in its way into seen
      const there = this.exactly(() => move(by));
      for (const ref of there.blockers) seen.set(keyOf(ref), ref);
      return there.ok;
    };
    const off = (by) => Math.hypot(by.x - aim.x, by.y - aim.y); // from the pointer
    // settle is the placement moved by so much, saying what it stands up against where that falls short of the pointer (a
    // distance to show off it, and not so far past it its way): what a move a hair further towards it would, else what the
    // whole move would.
    const settle = (by) => {
      const there = { ...move(by), by }, gap = off(by), asked = Math.hypot(aim.x, aim.y), past = asked < EPS ? -Infinity : dot(by, aim) / asked - asked;
      if (!there.ok || gap < SHOWN || past >= SHOWN) return there;
      const further = this.exactly(() => move({ x: by.x + ((aim.x - by.x) / gap) * 2 * HAIR, y: by.y + ((aim.y - by.y) / gap) * 2 * HAIR }));
      const { why, blockers } = further.ok ? whole : further;
      return { ...there, why, blockers };
    };
    // A way: along(d) a move so far along it (dir: of one metre; norm: as far as it was asked to), fits(d) whether the
    // thing stands clear there.
    const way = (to) => {
      const norm = Math.hypot(to.x, to.y), dir = { x: to.x / norm, y: to.y / norm }, along = (d) => ({ x: dir.x * d, y: dir.y * d });
      return norm < EPS ? null : { norm, dir, along, fits: (d) => clear(along(d)) };
    };
    const ahead = (step || magnet) && way(step ? delta : aim);
    if (ahead) {
      const asked = step ? length : Math.hypot(aim.x, aim.y), { along, fits } = ahead;
      const lo = step ? 0 : Math.max(asked - magnet, 0), hi = step ? length : asked + magnet;
      const stop = this.firstMet(fits, lo, hi), edge = bare && this.firstMet((d) => bare(along(d)), lo, stop ?? hi);
      if (edge >= SHOWN && fits(edge)) return settle(along(edge));
      if (stop != null && stop >= SHOWN) return settle(along(stop));
      if (step && stop != null) { const past = this.exactly(() => move(along(stop + 2 * HAIR))); return past.ok ? whole : { ...past, by: along(stop) }; }
    }
    const straight = way(delta); // the way of the cells
    if (!straight || whole.ok && straight.fits(length)) return settle(delta);
    const pointer = shapes && !step && magnet > 0 && way(aim); // with Alt, no pull: the cell's way alone
    if (pointer && clear(aim) && Math.hypot(aim.x, aim.y) >= SHOWN) return settle(aim);
    const met = () => [...seen.values()].flatMap((ref) => this.occupied(ref).map((thing) => ({ ...thing, ref }))); // what it met so far
    const bound = (w, far) => (own ? Math.min(far, this.roomAhead(own, w.dir)) : far); // no further than the room
    // A thing that turns as it goes may stand clear only from or up to where it turns, for less than a cell: a hair either
    // side of each place it does on either way (a step's too), up to the magnet past it, where it stands clear there, on
    // towards where it was asked to go to where it stands clear no more, within a cell (boundary).
    const towards = (w, d) => { const to = d + Math.sign(w.norm - d) * Math.min(this.edit.fine, Math.abs(w.norm - d)); return Math.abs(to - d) > EPS ? this.boundary(w.fits, d, to) : d; };
    const turned = turns ? [straight, pointer].filter(Boolean).flatMap((w) => turns(w.dir, bound(w, w.norm + magnet)).flatMap((t) => [t - 2 * HAIR, t + 2 * HAIR]).filter((d) => d >= SHOWN && w.fits(d)).map((d) => w.along(towards(w, d)))) : [];
    if (pointer) {
      const round = [{ x: 1, y: 0 }, { x: 0, y: 1 }, { x: Math.SQRT1_2, y: Math.SQRT1_2 }, { x: Math.SQRT1_2, y: -Math.SQRT1_2 }, pointer.dir];
      for (const u of round) for (const s of [magnet, -magnet]) clear({ x: aim.x + u.x * s, y: aim.y + u.y * s }); // what is round the pointer
      const touching = shapes.map((shape) => this.nearby(shape, this.apartOf(shape, met()), aim, magnet, clear)).filter((by) => by && Math.hypot(by.x, by.y) >= SHOWN);
      const near = [...touching, ...turned.filter((by) => off(by) <= magnet)].sort((a, b) => off(a) - off(b))[0];
      if (near) return settle(near);
    }
    const back = this.lastClear(straight.fits, bound(straight, length)), found = [...(back >= SHOWN ? [straight.along(back)] : []), ...turned];
    if (shapes && !step) {
      for (const shape of shapes) {
        const apart = this.apartOf(shape, met());
        for (const w of [straight, pointer].filter(Boolean)) {
          const d = this.flush(w, apart, bound(w, w.norm + magnet), (d) => off(w.along(d)), Math.min(...found.map(off))); // up to the magnet past it
          if (d != null && d >= SHOWN) found.push(w.along(d));
        }
      }
    }
    const best = found.sort((a, b) => off(a) - off(b))[0];
    return best ? settle(best) : whole;
  }
  // roomAhead is how far along a way (dir) a thing (own: occupied, or the circle a thing that turns takes any way it faces:
  // round) may go before all of it is past the room's furthest corner that way: no further can it stand clear.
  roomAhead(own, dir) {
    const [, far] = spanOf(this.outline, (p) => dot(p, dir));
    const near = Math.min(...own.flatMap((thing) => (thing.round ? [dot(thing.round.centre, dir) - thing.round.radius] : this.takenOf(thing).flatMap((b) => b.outline.map((p) => dot(p, dir))))));
    return far - near + EPS;
  }
  // takenOf are the bodies a thing round another takes (occupied); pairOf those of a part of a thing that moves (one) and
  // of a thing round it (other) that may not take the same room (pairBodies, of two pieces), one's then other's.
  // A rug takes no room, and is stopped by the walls alone: at the floor.
  takenOf(thing) { return thing.bodies || (thing.piece.lies ? thing.piece.floors.map((outline) => ({ outline, z0: 0, z1: thing.piece.height })) : thing.piece.bodies); }
  pairOf(one, other) { return one.piece && other.piece && !one.piece.lies ? this.pairBodies(one.piece, other.piece) : [this.takenOf(one), this.takenOf(other)]; }
  // apartOf are the ways of each two bodies of a thing that moves (own) and of what is round it (met: with the reference of
  // each) that may not take the same room (separations), each with whether the placement check surely says they do not
  // (firm): not an opening's (not all it keeps clear is in the way of everything), not a fixture's but with what it is in
  // the way of (meetsFixtures), none of a fixture that moves (one that was in a counter may stay in it: counterImpact),
  // not two things of which one ran into the other where it stood already (had: an old plan's, let be, as conflict has
  // it), not a wall's where the thing stood out of the room already (as far out as that, it may).
  apartOf(own, met) {
    const ids = (thing) => (thing.piece ? [thing.piece.id] : thing.ids || []), had = (thing) => ids(thing).map((id) => this.had(id));
    const out = own.some((one) => had(one).some((it) => it.out > 0));
    const firm = (one, other) => other.ref.type !== "opening" && !(out && other.ref.type === "wall") && !one.fixture && (!other.fixture || meetsFixtures(one)) &&
      !had(one).some((it) => ids(other).some((id) => it.into.has(id)));
    return own.flatMap((one) => met.flatMap((other) => { const sure = firm(one, other); return separations(...this.pairOf(one, other)).map((ways) => ({ ways, firm: sure })); }));
  }

  // firstMet is how far from lo towards hi a thing goes before it first meets something (clear(d): whether it meets
  // nothing so far along), null where it meets something at lo already or nothing up to hi: a fine cell at a time, so
  // that it meets what is thin too, then to the edge (boundary).
  firstMet(clear, lo, hi) {
    if (!clear(lo)) return null;
    for (let from = lo; from < hi;) {
      const to = Math.min(from + this.edit.fine, hi);
      if (!clear(to)) return this.boundary(clear, from, to);
      from = to;
    }
    return null;
  }
  // lastClear is how far towards far a thing goes where it meets something at far (clear(d): whether it meets nothing
  // so far along): back from there a fine cell at a time, so that it finds a clear stretch as short as one, to where it
  // stands clear, then to the edge (boundary); 0 where it stands clear nowhere on the way. A clear place no cell falls
  // in, a gap as wide as it, is where it touches what is round it (flush, nearby), or, of a thing that turns as it goes,
  // where it turns (pushed: turns).
  lastClear(clear, far) {
    clear(far);
    for (let k = 1; far - (k - 1) * this.edit.fine > 0; k++) {
      const from = Math.max(far - k * this.edit.fine, 0), to = Math.min(from + this.edit.fine, far);
      if (clear(from)) return this.boundary(clear, from, to);
    }
    return 0;
  }
  // flush is how far along a way (fits, dir), as far as reach, the thing touches what is round it (apart: as apartOf has
  // them), at the place first by rank and before within: a hair off it where it stands clear so, else touching it (flush
  // with two at once, in a gap as wide as it); null where it stands clear at none. A place where two bodies surely take
  // the same room (firm) is not tried.
  flush({ fits, dir }, apart, reach, rank, within = Infinity) {
    const first = (a, b) => rank(a) - rank(b), places = new Map();
    for (const { ways } of apart) for (const t of contacts(ways, dir)) if (t > 0 && t <= reach && rank(t) < within) places.set(t.toFixed(9), t);
    const firm = apart.filter((a) => a.firm).map(({ ways }) => contacts(ways, dir, EPS)).filter((c) => c.length && c[1] > 0 && c[0] < reach);
    const stands = (t) => !firm.some(([a, b]) => t > a && t < b) && fits(t);
    for (const t of [...places.values()].sort(first)) {
      if (!stands(t)) continue; // in the way of something else there
      return [t - HAIR, t + HAIR].filter((d) => d <= reach && stands(d)).sort(first)[0] ?? t;
    }
    return null;
  }
  // nearby is the clear place within reach of a point (a move: where the pointer has the thing) nearest it where the
  // thing (own) touches what is round it (apart: as apartOf has them) or is just still held up: on a plane where a body of
  // the one just touches a body of the other from one side (separations), or where a bar counter with no legs of its own
  // just still rests on a unit or is within its brackets' reach of a wall (held), it or the unit under it moving, or where
  // two such planes meet (in a corner); a hair off each where it stands clear so (clear(by)), else just on it (in a gap as
  // wide as it), else, held up only further in, at the check's own edge. Null where it stands clear at none. Two bodies
  // further apart than reach across any way give no planes (they meet nowhere within it); a place where two surely take
  // the same room (firm) is not tried, and none is where they do deeper than reach. The planes nearest the point are
  // taken, so many at most (NEARBY); and those it may go no further than, where there are such (bounds: {n, k, side}).
  nearby(own, apart, point, reach, clear, bounds = []) {
    const planes = new Map(), firm = [];
    const plane = (n, k, side, soft = false) => { // n·by = k, held on its side (-1: below it, 1: above it); soft: by the check, not the shapes
      if (Math.abs(dot(n, point) - k) > reach) return;
      const s = n.x < -1e-12 || (Math.abs(n.x) <= 1e-12 && n.y < 0) ? -1 : 1, p = { n: { x: s * n.x, y: s * n.y }, k: s * k, side: s * side, soft };
      planes.set(`${p.n.x.toFixed(9)},${p.n.y.toFixed(9)},${p.k.toFixed(9)},${p.side}`, p);
    };
    const near = (ways) => depth(ways, point) > -reach; // two bodies that may meet within reach: none further apart than that across any way
    for (const { ways, firm: sure } of apart.filter(({ ways }) => near(ways))) {
      if (sure) {
        if (depth(ways, point) > reach + EPS) return null; // in deeper than the magnet reaches
        firm.push(ways);
      }
      for (const { n, lo, hi } of ways) { plane(n, lo, -1); plane(n, hi, 1); }
    }
    // Where a bar counter with no legs of its own is just still held up (held): within its brackets' reach of a wall, a
    // bracket clear of what is in its way along it (a unit, a hole in the wall), or resting on a unit by its own piece of
    // the middle line (restsOn); the counter moving, or what moves under it or by its brackets.
    const { reach: bracket, thick } = this.catalog.kitchen.bar.bracket, flat = (outline) => ({ outline, z0: 0, z1: 1 });
    const rest = (moving, standing) => { for (const ways of separations(moving.map(flat), standing.map(flat)).filter(near)) for (const { n, lo, hi } of ways) { plane(n, lo, 1, true); plane(n, hi, -1, true); } };
    const onTop = (bodies, counter) => bodies.filter((b) => this.bears(b, counter)).map((b) => b.outline);
    const loose = (piece) => piece.parts && !piece.legs.length;
    // What stands still: all but what moves (its units, pieces and fixtures, by name).
    const moving = new Set(own.flatMap((thing) => (thing.piece ? [thing.piece.id] : thing.ids || [])));
    const still = this.pieces.filter((p) => !moving.has(p.id)), fixed = { units: this.units.filter((o) => !moving.has(o.id)), fixtures: this.fixtures.filter((f) => !moving.has(f.id)) };
    const aside = []; // places moved along a wall from where its brackets meet what is in their way to clear of it (tries)
    for (const one of own) {
      if (one.piece && loose(one.piece)) {
        const walls = one.piece.parts.flatMap((part) => this.walls.map((line) => ({ line, k: bracket - Math.min(...part.map((p) => inFrame(line, p).y)) })));
        for (const { line, k } of walls) plane(line.normal, k, -1, true);
        // Its brackets where the pointer has it, just within reach of a wall the pointer has it a little past, and, within
        // the magnet further in or further out, wherever it has more or fewer of them at a wall (what of it is within reach
        // there grows further in: a rounded end has none at first, then one in the middle, then two; halved for in
        // boundary, a plane there too, held on either side of it): each along its wall to clear of what is in its way there.
        const moved = (q) => this.itemMoved(one.piece.item, q, 0, true).find((p) => p.parts);
        // asideOf are the places moved along its wall from where the pointer has it moved to q, where a bracket of it meets
        // what is in its way there (a unit, a hole in the wall at its heights: holesIn), to clear of that (tries, a hair off
        // first), each with its plane (mark); nearest is how far from the pointer the nearest of them is where a bracket of
        // it holds it there (brackets: clear of all that is in their way, on wall), at the first of its tries that does, as
        // a place is taken below (a hair off, else just on it: in a gap as wide as the bracket).
        const asideOf = (q, mark = false) => {
          const there = moved(q), out = [];
          if (!there) return out;
          const around = this.bracketsMeet(there, still, fixed);
          for (const { line, s, body } of this.bracketPlaces(there)) {
            const along = (t, side) => {
              if (mark) plane(line.dir, dot(line.dir, q) + t, side, true);
              const to = (d) => ({ x: q.x + line.dir.x * d, y: q.y + line.dir.y * d });
              out.push([to(t + side * HAIR), to(t)]);
            };
            for (const o of around) for (const ways of separations([body], o.bodies)) { const [t0, t1] = contacts(ways, line.dir); if (t0 !== undefined) { along(t0, -1); along(t1, 1); } }
            for (const o of this.holesIn(line.wall)) if (shares(body.z0, body.z1, o.lo, o.hi)) { along(o.offset - s - thick / 2, -1); along(o.offset + o.width - s + thick / 2, 1); }
          }
          return out;
        };
        const holds = (q) => { const there = moved(q); return !!there && this.brackets(there, still, fixed).length > 0; };
        const nearest = (q) => Math.min(...asideOf(q).map((tries) => tries.find(holds)).filter(Boolean).map((p) => Math.hypot(p.x - point.x, p.y - point.y)));
        const further = walls.flatMap(({ line, k }) => {
          const q = (t) => { const d = k - t - dot(line.normal, point); return { x: point.x + d * line.normal.x, y: point.y + d * line.normal.y }; };
          const count = (t) => { const there = moved(q(t)); return there ? this.bracketPlaces(there).filter((p) => p.line === line).length : 0; };
          const deep = k - dot(line.normal, point), lo = Math.max(HAIR, deep - reach), hi = Math.min(bracket, deep + reach), out = []; // how far within reach: the pointer's, the least, the most
          if (lo > hi) return out;
          let had = count(lo);
          const most = count(hi), cuts = [lo];
          if (deep < lo && had) out.push(q(lo));
          while (most > had) {
            const t = this.boundary((t) => count(t) > had, hi, lo);
            plane(line.normal, k - t, -1, true); // with more of them
            plane(line.normal, k - t, 1, true); // with fewer
            out.push(q(t));
            cuts.push(t);
            had = count(t);
          }
          // As it goes further in, its brackets spread along what of it comes within reach (evenly): between where their
          // count changes, either way of the pointer, the depth where they come clear of what is in their way along the
          // wall nearest the pointer.
          cuts.push(hi);
          for (let i = 1; i < cuts.length; i++) if (count((cuts[i - 1] + cuts[i]) / 2)) out.push(q(least((t) => nearest(q(t)), cuts[i - 1], cuts[i], this.edit.fine)));
          return out;
        });
        for (const q of [point, ...further]) aside.push(...asideOf(q, true));
        rest(middleParts(one.piece), onTop(fixed.units.flatMap((o) => o.bodies), one.piece));
      }
      // A counter that stands still: what moves under it, and clear of the brackets what stands still leaves it.
      for (const counter of this.counters.filter((c) => loose(c) && !moving.has(c.id))) {
        if (!one.piece && !one.fixture) rest(onTop(one.bodies, counter), middleParts(counter));
        for (const ways of separations(this.takenOf(one), this.brackets(counter, still, fixed)).filter(near)) for (const { n, lo, hi } of ways) { plane(n, lo, -1, true); plane(n, hi, 1, true); }
      }
    }
    const from = (by) => Math.hypot(by.x - point.x, by.y - point.y), places = new Map(); // by where it is exactly: each way there, with its own planes
    const all = [...[...planes.values()].sort((a, b) => Math.abs(dot(a.n, point) - a.k) - Math.abs(dot(b.n, point) - b.k)).slice(0, NEARBY), ...bounds];
    const onto = (p, h) => { const d = p.k + p.side * h - dot(p.n, point); return { x: point.x + d * p.n.x, y: point.y + d * p.n.y }; };
    const meet = (p, q, hp, hq) => {
      const det = p.n.x * q.n.y - p.n.y * q.n.x, a = p.k + p.side * hp, b = q.k + q.side * hq;
      return { x: (a * q.n.y - b * p.n.y) / det, y: (p.n.x * b - q.n.x * a) / det };
    };
    const add = (tries, ...on) => {
      const at = tries.at(-1), key = `${at.x.toFixed(9)},${at.y.toFixed(9)}`;
      if (from(at) <= reach) places.set(key, [...(places.get(key) || []), { tries, soft: on.filter((p) => p.soft) }]);
    };
    for (const tries of aside) add(tries);
    all.forEach((p, i) => {
      add([onto(p, HAIR), onto(p, 0)], p);
      for (const q of all.slice(i + 1)) {
        if (Math.abs(p.n.x * q.n.y - p.n.y * q.n.x) > 1e-9) add([meet(p, q, HAIR, HAIR), meet(p, q, HAIR, 0), meet(p, q, 0, HAIR), meet(p, q, 0, 0)], p, q);
      }
    });
    // Where it is held up only a little further in than its planes (a rounded end at a wall: what of it is within reach
    // there is too little; the corner of a unit's top), the edge the check has there, in from all of them at once, found
    // by halving from a fine cell in (boundary) where it stands there: a few such at most.
    const stands = (by) => !firm.some((ways) => into(ways, by)) && clear(by);
    let best = null, refined = 0;
    for (const { tries, soft } of [...places.values()].flat().sort((a, b) => from(a.tries.at(-1)) - from(b.tries.at(-1)))) {
      if (best && from(tries.at(-1)) >= from(best)) break;
      const found = tries.find(stands);
      if (found) return found;
      const inward = soft.reduce((sum, p) => ({ x: sum.x + p.side * p.n.x, y: sum.y + p.side * p.n.y }), { x: 0, y: 0 }), size = Math.hypot(inward.x, inward.y);
      if (size < 1e-9 || refined >= REFINED) continue;
      const at = tries.at(-1), moved = (r) => ({ x: at.x + (inward.x / size) * r, y: at.y + (inward.y / size) * r });
      if (!stands(moved(this.edit.fine))) continue;
      refined++;
      const by = moved(this.boundary((r) => stands(moved(r)), this.edit.fine, 0));
      if (from(by) <= reach && (!best || from(by) < from(best))) best = by;
    }
    return best;
  }
  // boundary is the edge between a place where a thing stands clear (clear(from)) and one where it does not (to),
  // the stretch between them halved to within EPS: the last clear place, a hair (HAIR) back from it where it stands
  // clear there too, else that place (a thing that fits there exactly, between two).
  boundary(clear, from, to) {
    while (Math.abs(to - from) > EPS) { const d = (from + to) / 2; if (clear(d)) from = d; else to = d; }
    const back = from - Math.sign(to - from) * HAIR;
    return clear(back) ? back : from;
  }

  // ---- Where things stand, for the views that move what is drawn of them -----------------------------------------

  // frameAt is where a thing of the plan stands: a point that goes with it and the way it is turned ({x, y, angle}), and
  // for a unit that may hang at a height of its own, a small appliance, what hangs and a plate on a wall how high (z); frameOn is that of what starts
  // at a place of a line, so far off it (a unit's back), unitFrame of a unit as it stands there (sunk), seatFrame of a
  // chair where a seat puts it.
  frameAt(ref) {
    if (ref.type === "module") { const { line, s0, unit } = this.placedAt(ref); return this.unitFrame(line, s0, unit); }
    if (ref.type === "run") return this.frameOn(this.lineOf(ref.run), 0);
    if (ref.type === "opening") return this.openingFrame(this.spec.room.openings[ref.index]);
    if (ref.type === "chair") return this.seatFrame(ref.item, this.seats(ref.item)[ref.chair]);
    const { x, y, angle = 0 } = this.spec.items[ref.item], up = this.smalls.find((s) => s.item === ref.item) || this.pieces.find((p) => p.hangs && p.item === ref.item);
    return { x, y, angle, ...(up ? { z: up.base } : {}) };
  }
  openingFrame(opening) {
    const line = this.walls[opening.wall];
    return this.plate(opening) ? { ...this.frameOn(line, opening.offset, -this.recessed(opening)), z: opening.sill } : this.frameOn(line, opening.offset);
  }
  frameOn(line, s, off = 0) { return { ...at(line, s, off), angle: angleOf(line.dir) }; }
  unitFrame(line, s, unit) { return { ...this.frameOn(line, s, unit.gap), ...(unit.kind.lowest ? { z: unit.z0 } : {}) }; }
  seatFrame(index, { x, y, facing }) {
    const item = this.spec.items[index];
    return { ...at(this.frameOf(item), x, y), angle: (item.angle || 0) + facing };
  }

  // A passage occupies its whole footprint even beyond the door's swing. An opening
  // belongs to a wall that can be cut away, hiding the obstacle in 3D.
  blockedShapes(refs) {
    const blocked = refs.filter((ref) => ref.type === "opening");
    const passages = this.keepouts.filter((k) => k.clear === "passage" && blocked.some((ref) => ref.index === k.opening)).map((k) => k.body.outline);
    const openings = blocked.flatMap((ref) =>
      this.shapesOf(ref).map((shape) => ({ ...shape, wall: this.spec.room.openings[ref.index].wall })));
    const walls = refs.filter((ref) => ref.type === "wall").map(({ index }) => ({ wall: index, ...this.wallShape(index) }));
    return { passages, openings, walls };
  }

  // shapesOf are the boxes a thing of the plan fills, each the corners of its floor (oval: the ellipse in them)
  // between two heights: a unit, the units of an island, a table with its chairs, a bench, a chair, an opening.
  shapesOf(ref) {
    if (ref.type === "opening") return [this.openingShape(this.spec.room.openings[ref.index])];
    if (ref.item === undefined) return this.unitsOfRef(ref).flatMap((o) => this.unitShapes(o.line, o.s0, o.unit));
    return this.piecesOfRef(ref).flatMap((p) => this.pieceShapes(p));
  }
  openingShape(opening) {
    const { wall, offset, width } = opening, [t0, t1] = this.depthOf(opening);
    return { corners: footprint(this.walls[wall], offset, width, t0, t1), ...this.span(opening) };
  }
  // unitsOfRef are the units a thing of the plan is (a unit, the units of an island), piecesOfRef the pieces of furniture
  // (a table with its chairs, a bench, a chair).
  unitsOfRef(ref) { return this.units.filter((o) => partOf({ type: "module", run: o.run, index: o.index }, ref)); }
  piecesOfRef(ref) { return [...this.pieces, ...this.smalls].filter((p) => p.item === ref.item && (ref.type === "item" || p.name === "chair" && p.chair === ref.chair)); }
  // occupied is what of a thing of the plan what moves meets (clashes), as it stands: its pieces of furniture ({piece}: a
  // table's with its chairs, a chair's), else the bodies it takes ({bodies}, with their names, ids): a unit's or an
  // island's units', an opening's own and what it keeps clear, a wall's, all its thickness behind its line; and apart, the
  // fixtures that are its (fixture: a sink's tap, a hob's top, a riser's pipe; by their names and their units', as a unit
  // meets what stands on another's worktop).
  // Nothing for what is in the way and takes no room (a counter held by nothing).
  occupied(ref) {
    const fixtures = (list, owners = []) => (list.length ? [{ bodies: list.flatMap((f) => f.bodies), ids: [...list.map((f) => f.id), ...owners], fixture: true }] : []);
    if (ref.type === "wall") { const { corners: outline, z0, z1 } = this.wallShape(ref.index); return [{ bodies: [{ outline, z0, z1 }] }]; }
    if (ref.type === "opening") {
      const own = this.shapesOf(ref).map(({ corners: outline, z0, z1 }) => ({ outline, z0, z1 })), riser = this.fixtures.filter((f) => f.ref?.opening === ref.index);
      return [{ bodies: [...own, ...this.keepouts.filter((k) => k.opening === ref.index).map((k) => k.body)] }, ...fixtures(riser)];
    }
    if (ref.type === "module" || ref.type === "run") {
      const units = this.unitsOfRef(ref), tops = this.fixtures.filter((f) => units.some((o) => same(o, f.ref)));
      return [{ bodies: units.flatMap((o) => o.bodies), ids: units.map((o) => o.id) }, ...fixtures(tops, units.filter((o) => tops.some((f) => same(o, f.ref))).map((o) => o.id))];
    }
    return ref.type === "item" || ref.type === "chair" ? this.piecesOfRef(ref).map((piece) => ({ piece })) : [];
  }
  // wallShape is a wall's box: all its thickness behind its line, floor to ceiling; line is one there is not yet (outline.js).
  // cornerShape is a post at a corner of the room, for the corner selected in 3D, and for one there would be (at).
  cornerShape(index, { x, y } = this.outline[index]) {
    const half = this.catalog.wall_thickness / 2;
    return { corners: footprint(frame({ x: x - half, y: y - half }, { x: 1, y: 0 }), 0, 2 * half, 0, 2 * half), z0: 0, z1: this.spec.room.height };
  }
  wallShape(index, line = this.walls[index]) {
    return { corners: footprint(line, 0, line.length, -this.catalog.wall_thickness, 0), z0: 0, z1: this.spec.room.height };
  }
  unitShapes(line, s, unit) { return this.bodies(line, s, unit).map(({ outline, z0, z1 }) => ({ corners: outline, z0, z1 })); }
  // pieceShapes are a piece's: a bar counter's top in its convex parts (prism: of any outline, not a box) and its legs,
  // with the edge of its top for the plan alone (only: the one view that draws it); a thing's edge there, what it takes of
  // the room elsewhere.
  pieceShapes({ corners, oval, base = 0, height, parts, under, legs, outline, floors, takes }) {
    if (floors) {
      const filled = takes.length ? takes : floors.map((floor) => ({ outline: floor, z0: base, z1: height }));
      return [{ corners: outline, z0: base, z1: height, only: "plan" }, ...filled.map((b) => ({ corners: b.outline, z0: b.z0, z1: b.z1, prism: true, only: "scene" }))];
    }
    if (!parts) return [{ corners, oval, z0: base, z1: height }];
    return [{ corners: outline, z0: under, z1: height, only: "plan" }, ...parts.map((part) => ({ corners: part, z0: under, z1: height, prism: true, only: "scene" })),
      ...legs.map((leg) => ({ corners: leg.outline, z0: leg.z0, z1: leg.z1, prism: true }))];
  }
}

// turnOf is how far one frame of the plan is turned from another, in degrees; carry is the move that takes what stands
// in the one to the other, as a function of a point of the floor.
export function turnOf(from, to) { return to.angle - from.angle; }
export function carry(from, to) {
  const turned = frame(to, direction(turnOf(from, to)));
  return ({ x, y }) => at(turned, x - from.x, y - from.y);
}

// islandMoved is where an island ({origin, angle} of its run) stands moved over the floor by delta.
export function islandMoved({ origin, angle }, delta) { return { origin: { x: origin.x + delta.x, y: origin.y + delta.y }, angle }; }

// carriedOn is where what stands in one frame of the plan goes with a thing that goes from there to another.
export function carriedOn(own, from, to) { return { ...carry(from, to)(own), angle: own.angle + turnOf(from, to), z: (own.z ?? 0) + (to.z ?? 0) - (from.z ?? 0) }; }

// apply makes a placement in a plan: the others stepped aside, the module moved there (from its place, or
// new when from is null), as the placement has it. Runs left empty go. It returns the module.
export function apply(spec, placed, from) {
  for (const move of placed.moves) spec.runs[move.run].modules[move.index].at = move.at;
  const { wall, run: known, origin, angle } = placed.line;
  let run = known != null ? spec.runs[known] : wall >= 0 ? spec.runs.find((r) => r.wall === wall) : null;
  if (!run) {
    run = wall >= 0 ? { wall, modules: [] } : { wall, origin: { ...origin }, angle, ...(placed.line.free ? { free: true } : {}), modules: [] };
    spec.runs.push(run);
  }
  // The same object goes on: whoever refers to it follows it (Layout.follow).
  const module = from ? spec.runs[from.run].modules[from.index] : {};
  become(module, { ...placed.module, at: placed.at });
  if (!from || spec.runs[from.run] !== run) {
    if (from) spec.runs[from.run].modules.splice(from.index, 1);
    run.modules.push(module);
  }
  tidy(spec);
  return module;
}

// tidy drops the runs left without units.
export function tidy(spec) { spec.runs = spec.runs.filter((run) => run.modules.length); }

// ---- Geometry ------------------------------------------------------------------------------------------------

export function dot(a, b) { return a.x * b.x + a.y * b.y; }
export function clamp(v, [least, most]) { return Math.min(most, Math.max(least, v)); }
// beyond is how far a value is out of a stretch, 0 inside it.
function beyond(v, lo, hi) { return Math.max(0, lo - v, v - hi); }
function left(dir) { return { x: -dir.y, y: dir.x }; }
export function degrees(rad) { return (rad * 180) / Math.PI; }
export function radians(deg) { return (deg * Math.PI) / 180; }
// direction is the way an angle points, as a vector a metre long; angleOf is the angle a vector points, in degrees.
export function direction(angle) { const a = radians(angle); return { x: Math.cos(a), y: Math.sin(a) }; }
export function angleOf({ x, y }) { return degrees(Math.atan2(y, x)); }
export function frame(origin, dir) { return { origin: { x: origin.x, y: origin.y }, dir, normal: left(dir) }; }

// at is a point of a frame: s along it, t to its left. footprint is the floor a stretch from s0 of it takes between
// two distances from it, as its corners.
export function at({ origin, dir, normal }, s, t = 0) { return { x: origin.x + dir.x * s + normal.x * t, y: origin.y + dir.y * s + normal.y * t }; }
// local is the other way: how far a point is along a frame (s) and to its left (t), as moveIn has a move (a
// vector) of the floor; inFrame the same as x and y, the way an item's frame keeps its seats.
export function local(of, point) { return moveIn(of, { x: point.x - of.origin.x, y: point.y - of.origin.y }); }
function moveIn({ dir, normal }, by) { return { s: dot(by, dir), t: dot(by, normal) }; }
function inFrame(of, point) { const { s: x, t: y } = local(of, point); return { x, y }; }
function footprint(line, s0, width, t0, t1) { return [[s0, t0], [s0 + width, t0], [s0 + width, t1], [s0, t1]].map(([s, t]) => at(line, s, t)); }

// counterClockwise is an outline's corners in that order, which they may be already.
function counterClockwise(outline) { return turning(outline) < 0 ? outline.reverse() : outline; }
// turning is twice the area of an outline, less than nothing where its corners go clockwise.
function turning(outline) { return edges(outline).reduce((area, [p, q]) => area + p.x * q.y - q.x * p.y, 0); }

// compare orders two lists of what sorts them by, the first that differs deciding.
function compare(a, b) { for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return a[i] < b[i] ? -1 : 1; return 0; }

// turned is an angle between 0 and 360 degrees, a quarter turn exactly one.
export function turned(angle) { return (Math.round((((angle % 360) + 360) % 360) * 1e6) / 1e6) % 360; }

// given is an item without what it says nothing of (null): its model's then.
export function given(item) { return Object.fromEntries(Object.entries(item).filter(([, value]) => value != null)); }

// become makes an object another in place. A unit or a piece of furniture made another kind or model, or another
// anyhow, keeps the finishes it has of its own, unless the other has its own: they go only by hand, all of them
// (Edits.plain) or those of a surface given one finish for all (Edits.finish).
export function become(object, next) {
  const { finishes } = object;
  for (const key of Object.keys(object)) delete object[key];
  Object.assign(object, finishes && !("finishes" in next) ? { finishes } : {}, next);
}

// near says whether two lengths are the same.
function near(a, b) { return Math.abs(a - b) < EPS; }
// sameWidth says whether a unit is as wide as it was: what stands on one that is not stays where it is (Layout.brought).
export function sameWidth(one, other) { return near(one.width, other.width); }

// shares says whether two stretches (from a0 to a1, from b0 to b1: of a line, of heights, of distances from a line)
// have any length in common; touching is not. roomFor says whether a stretch has room for a thing so wide, starts
// what starts it may have in one.
function shares(a0, a1, b0, b1) { return a1 > b0 + EPS && b1 > a0 + EPS; }
// hull is the stretch from the first of some stretches to the last, null for none (those null left out).
function hull(stretches) {
  const some = stretches.filter(Boolean);
  return some.length ? { lo: Math.min(...some.map((s) => s.lo)), hi: Math.max(...some.map((s) => s.hi)) } : null;
}
function roomFor({ lo, hi }, width) { return hi - lo > width - EPS; }
function starts({ lo, hi }, width) { return [lo, Math.max(lo, hi - width)]; }

// A bench and the table that comes with it are placed as one, in the preview and on drop.
export function together(all) {
  const first = all.find((placed) => !placed.ok);
  return first ? refused(first.why, all.flatMap((placed) => placed.blockers)) : CLEAR;
}
function stand(all) { return together(all).ok; }

// toStand are units as Layout.standing takes them: each from its start, startOf, or from where one of the moves given
// puts it.
function toStand(units, moves = []) { return units.map((o) => ({ ...o, at: startOf(o, moves) })); }
function startOf(o, moves) { return moves.find((m) => same(m, o))?.at ?? o.s0; }

// swingsIn says whether an opening is a door whose leaf opens into the room (plan.Opening.SwingsIn).
function swingsIn({ kind, swing }) { return kind === "door" && !swing; }

// blocking says whether two of what openings keep clear may not take the same room (plan.checkOpenings): the way
// through a door or an arch, and a thing standing there (a radiator).
function blocking(one, other) { return one.clear === "passage" && other.clear === "body" || one.clear === "body" && other.clear === "passage"; }

// same says whether a unit is the one at a place of the plan ({run, index}, or none), unitId is its name.
function same(unit, ref) { return !!ref && unit.run === ref.run && unit.index === ref.index; }
// sameLine says whether two lines are one: a wall's, or one off the walls where it was (an island's moved is another).
function sameLine(a, b) { return a.wall >= 0 ? a.wall === b.wall : b.wall < 0 && Math.hypot(a.origin.x - b.origin.x, a.origin.y - b.origin.y, a.dir.x - b.dir.x, a.dir.y - b.dir.y) < EPS; }
function unitId(ref) { return ref?.run === undefined ? "" : keyOf({ type: "module", run: ref.run, index: ref.index }); }

// floorOf is the floor a unit as Layout.standing has it takes, as its corners; bodyOf that of its body alone, without a
// worktop's overhang or the gap behind it.
function floorOf({ line, s0, width, unit }) { return footprint(line, s0, width, unit.back, unit.front); }
function bodyOf({ line, s0, width, unit }) { return footprint(line, s0, width, unit.gap, unit.front); }

// Starts are where along a line a thing so wide may start, as stretches from the first to the last ({lo, hi}, the ends
// in them). startsIn are those it has in free stretches; both, those in both of two; without, those but for the ones
// strictly between the ends of each given.
function startsIn(stretches, width) { return stretches.map(({ lo, hi }) => ({ lo, hi: hi - width })).filter((s) => s.hi > s.lo - EPS); }
function both(one, other) { return one.flatMap((a) => other.map((b) => ({ lo: Math.max(a.lo, b.lo), hi: Math.min(a.hi, b.hi) }))).filter((s) => s.hi > s.lo - EPS); }
function without(starts, gone) {
  return gone.reduce((left, { lo, hi }) => left.flatMap((s) => [{ lo: s.lo, hi: Math.min(s.hi, lo) }, { lo: Math.max(s.lo, hi), hi: s.hi }].filter((p) => p.hi > p.lo - EPS)), starts);
}

// choose are the ways to take n of a list, in its order.
function choose(list, n) { return n === 0 ? [[]] : list.flatMap((first, i) => choose(list.slice(i + 1), n - 1).map((rest) => [first, ...rest])); }
// subsets are the choices of some of a list, the most first: all of it, then all but one, down to one alone.
function subsets(list) { return list.map((_, k) => list.length - k).flatMap((n) => choose(list, n)); }

// high says whether two volumes or bodies are at the same height somewhere, sideBySide whether two units side by side
// on a line would run into each other, each as it comes (not sunk in a recess): one sunk in a recess keeps the floor
// before it as deep as it comes, where its door opens, and what would stand there steps aside or makes it.
function high(v, w) { return shares(v.z0, v.z1, w.z0, w.z1); }
function sideBySide(one, other) { return (one.base || one).volumes.some((v) => (other.base || other).volumes.some((w) => high(v, w) && shares(v.back, v.front, w.back, w.front))); }

// A body is a part of the room something takes: a convex outline on the floor between two heights. collide
// says whether two things take the same room somewhere.
function collide(one, other) { return one.some((b) => other.some((c) => high(b, c) && overlap(b.outline, c.outline))); }

// holds says whether a surface is over a point of the floor, its edge too; closest is the point of an outline nearest a
// point, that itself within it, and distance how far it is.
function holds(surface, point) { return surface.held.some((part) => inside(part, point)); }
function closest(outline, p) {
  if (inside(outline, p)) return p;
  let best = null;
  for (const [a, b] of edges(outline)) {
    const along = { x: b.x - a.x, y: b.y - a.y }, long = dot(along, along), t = long > 0 ? clamp(dot({ x: p.x - a.x, y: p.y - a.y }, along) / long, [0, 1]) : 0;
    const q = { x: a.x + along.x * t, y: a.y + along.y * t }, far = Math.hypot(p.x - q.x, p.y - q.y);
    if (!best || far < best.far) best = { q, far };
  }
  return best.q;
}
function distance(outline, p) { const q = closest(outline, p); return Math.hypot(p.x - q.x, p.y - q.y); }
// middle is the middle of a rectangle given by its corners.
export function middle([a, , c]) { return { x: (a.x + c.x) / 2, y: (a.y + c.y) / 2 }; }
// inset is a convex outline moved in by a distance at every edge, out for less than nothing, its corners in their order
// (geom.Inset): each where its two edges, so moved, meet.
function inset(outline, by) {
  const n = outline.length, d = turning(outline) < 0 ? -by : by, unit = (p, q) => { const l = Math.hypot(q.x - p.x, q.y - p.y); return { x: (q.x - p.x) / l, y: (q.y - p.y) / l }; };
  return outline.map((corner, i) => {
    const a = unit(outline[(i + n - 1) % n], corner), b = unit(corner, outline[(i + 1) % n]), bend = a.x * b.y - a.y * b.x;
    const along = Math.abs(bend) > 1e-12 ? (-d * (1 - (a.x * b.x + a.y * b.y))) / bend : 0;
    return { x: corner.x - a.y * d + a.x * along, y: corner.y + a.x * d + a.y * along };
  });
}

// ellipse is the outline of the ellipse that fills a rectangle given by its corners, with so many corners
// (geom.Rect.Ellipse).
function ellipse([a, b, c, d], count) {
  const half = (p, q) => ({ x: (q.x - p.x) / 2, y: (q.y - p.y) / 2 }), axes = { origin: middle([a, b, c, d]), dir: half(a, b), normal: half(a, d) };
  return Array.from({ length: count }, (_, i) => { const turn = direction((360 * i) / count); return at(axes, turn.x, turn.y); });
}

// edgeAt is how far from its middle a table's edge is in a direction of its frame, onTop whether a point of the
// frame is under its top or a bar counter's, off the edge (plan.onTop).
function edgeAt({ half, oval }, { x, y }) {
  return oval ? 1 / Math.hypot(x / half.x, y / half.y) : Math.min(half.x / Math.max(EPS, Math.abs(x)), half.y / Math.max(EPS, Math.abs(y)));
}
function onTop(of, { x, y }) {
  if (of.bar) return strictlyWithin(of.bar.outline, { x, y }); // where two parts meet too
  const far = Math.hypot(x, y);
  return far < EPS || far < edgeAt(of, { x: x / far, y: y / far }) - EPS;
}

// nearestEdge is how far a point of a table's or a bar counter's frame is from its top (away, 0 under it) and the way
// into the top (inward, as an angle): towards the nearest point of its edge, and from on or under it square to the edge
// there (a counter's: nearestOn).
function nearestEdge({ half, oval, bar }, { x, y }) {
  if (bar) return nearestOn(bar.outline, { x, y }, onTop({ bar }, { x, y }));
  let edge, square;
  if (oval) {
    // The edge is (half.x·cos, half.y·sin) of an angle: along the quarter the point is in, that gets nearer up to one.
    let lo = 0, hi = Math.PI / 2;
    for (let i = 0; i < 40; i++) {
      const angle = (lo + hi) / 2, cos = Math.cos(angle), sin = Math.sin(angle);
      if ((Math.abs(x) - half.x * cos) * half.x * sin < (Math.abs(y) - half.y * sin) * half.y * cos) lo = angle;
      else hi = angle;
    }
    edge = { x: Math.sign(x || 1) * half.x * Math.cos(lo), y: Math.sign(y || 1) * half.y * Math.sin(lo) };
    square = angleOf({ x: -edge.x / half.x ** 2, y: -edge.y / half.y ** 2 });
  } else {
    const past = { x: Math.abs(x) - half.x, y: Math.abs(y) - half.y };
    edge = { x: clamp(x, [-half.x, half.x]), y: clamp(y, [-half.y, half.y]) };
    square = past.x > past.y ? (x > 0 ? 180 : 0) : y > 0 ? -90 : 90;
  }
  const away = onTop({ half, oval }, { x, y }) ? 0 : Math.hypot(x - edge.x, y - edge.y);
  return { away, inward: away > EPS ? angleOf({ x: edge.x - x, y: edge.y - y }) : square };
}

// ---- A bar counter, in its own frame (plan.shapeOf): its origin the middle of the box round it, x along its width,
// y to its front, its back at -y. The server's are checked against these (edit.test.mjs).

// barShape is a bar counter's top (its sizes as furniture has them): half the box round it, its edge (outline,
// counter-clockwise), its convex parts, part i along its middle line (path, from its left end to its right) from point i
// to point i+1, and how far along that line it is its whole depth across (full: to a rounded end's round). An ellipse
// has so many corners (corners), a rounded end and a half-moon half as many.
function barShape({ shape, width: w, depth: d, side }, corners) {
  const n = corners / 2, rect = (x0, y0, x1, y1) => [{ x: x0, y: y0 }, { x: x1, y: y0 }, { x: x1, y: y1 }, { x: x0, y: y1 }];
  const straight = (half) => {
    const top = rect(-w / 2, -half.y, w / 2, -half.y + d), y = -half.y + d / 2;
    return { half, outline: top, parts: [top], path: [{ x: -w / 2, y }, { x: w / 2, y }], full: w };
  };
  if (shape === "rounded") {
    const r = d / 2, round = Array.from({ length: n + 1 }, (_, i) => { const turn = direction(-90 + (180 * i) / n); return { x: w / 2 - r + turn.x * r, y: turn.y * r }; });
    const outline = [{ x: -w / 2, y: -r }, ...round, { x: -w / 2, y: r }];
    return { half: { x: w / 2, y: r }, outline, parts: [outline], path: [{ x: -w / 2, y: 0 }, { x: w / 2, y: 0 }], full: w - r };
  }
  if (shape === "l") {
    const half = { x: w / 2, y: side / 2 }, out = straight(half), y0 = -half.y, y1 = half.y;
    if (side - d < EPS) return out; // no other arm: a straight one
    out.outline = [{ x: -w / 2, y: y0 }, { x: w / 2, y: y0 }, { x: w / 2, y: y1 }, { x: w / 2 - d, y: y1 }, { x: w / 2 - d, y: y0 + d }, { x: -w / 2, y: y0 + d }];
    out.parts.push(rect(w / 2 - d, y0 + d, w / 2, y1));
    out.path = [out.path[0], { x: w / 2 - d / 2, y: y0 + d / 2 }, { x: w / 2 - d / 2, y: y1 }];
    return { ...out, full: pathLength(out.path) };
  }
  if (shape === "arc") {
    const outer = w / 2, inner = outer - d, centre = { x: 0, y: -outer / 2 }, disc = inner < 1e-9; // disc: a half disc, its parts meeting in its middle
    const on = (radius, k) => { const turn = direction((180 * k) / n); return { x: centre.x + turn.x * radius, y: centre.y + turn.y * radius }; };
    // hole, rim: how far from its round's middle a point of the floor stands under its top (plan.barShape)
    const out = { half: { x: outer, y: outer / 2 }, outline: [], parts: [], path: [], round: centre, hole: Math.max(0, inner), rim: outer * Math.cos(Math.PI / (2 * n)) };
    for (let k = n; k >= 0; k--) {
      out.path.push(on(outer - d / 2, k));
      if (k > 0) { const part = [on(inner, k - 1), on(outer, k - 1), on(outer, k), on(inner, k)]; out.parts.push(disc ? part.slice(1) : part); }
    }
    for (let k = 0; k <= n; k++) out.outline.push(on(outer, k));
    if (disc) out.outline.push(centre);
    else for (let k = n; k >= 0; k--) out.outline.push(on(inner, k));
    return { ...out, full: pathLength(out.path) };
  }
  return straight({ x: w / 2, y: d / 2 });
}

// reseatedBar is where a stool stands once its counter's top is another: at the stretch of the middle line it is
// nearest, as far along it for its length (past an end, as far past it) and as far off the edge it is at, facing it the
// same way; along the line as far for its whole length when the line has other stretches now (another shape).
function reseatedBar({ x, y, facing }, was, now) {
  const stretches = (path) => path.slice(1).map((b, i) => { const a = path[i], length = Math.hypot(b.x - a.x, b.y - a.y); return { a, length, dir: { x: (b.x - a.x) / length, y: (b.y - a.y) / length } }; });
  const from = stretches(was.path), to = stretches(now.path), into = (p, { a, dir }) => ({ s: (p.x - a.x) * dir.x + (p.y - a.y) * dir.y, t: (p.x - a.x) * -dir.y + (p.y - a.y) * dir.x });
  const far = ({ s, t }, { length }) => Math.hypot(Math.max(0, -s, s - length), t);
  const i = from.reduce((best, stretch, k) => (far(into({ x, y }, stretch), stretch) < far(into({ x, y }, from[best]), from[best]) - EPS ? k : best), 0);
  const { s, t } = into({ x, y }, from[i]), off = Math.sign(t) * Math.max(0, Math.abs(t) - was.depth / 2 + now.depth / 2);
  let point, dir;
  if (to.length === from.length) {
    const { length } = from[i], next = to[i], along = s < 0 ? s : s > length ? next.length + s - length : (s * next.length) / length;
    ({ dir } = next);
    point = { x: next.a.x + dir.x * along, y: next.a.y + dir.y * along };
  } else {
    const before = from.slice(0, i).reduce((sum, st) => sum + st.length, 0) + clamp(s, [0, from[i].length]);
    ({ point, dir } = pathAt(now, (before / pathLength(was.path)) * pathLength(now.path)));
  }
  return { x: point.x - dir.y * off, y: point.y + dir.x * off, facing: facing + angleOf(dir) - angleOf(from[i].dir) };
}

// pathLength is how long a line through points is; pathAt the point of a bar counter's middle line so far along it and
// the way the line goes there (plan barShape.at): at a corner, the way it comes in; round a half-moon, the way its round
// goes there.
function pathLength(path) { return path.slice(1).reduce((sum, p, i) => sum + Math.hypot(p.x - path[i].x, p.y - path[i].y), 0); }
function pathAt({ path, round }, s) {
  const last = path.length - 1;
  for (let i = 1; i <= last; i++) {
    const { from: a, dir, length: step } = pieceOf(path, i - 1);
    if (s <= step + 1e-9 || i === last) {
      const point = { x: a.x + dir.x * s, y: a.y + dir.y * s };
      return { point, dir: round ? roundTangent(round, point) : dir };
    }
    s -= step;
  }
  return { point: path[0], dir: { x: 1, y: 0 } };
}

// pathAtEnd is where an end panel stands so far along a counter's middle line, and the way it goes (plan barShape.atEnd):
// square to the line's left end, or to its right one (right), however short the line's stretch there.
function pathAtEnd({ path, round }, s, right) {
  const [end, next] = right ? [path[path.length - 1], path[path.length - 2]] : [path[0], path[1]], far = right ? s - pathLength(path) : s;
  const step = Math.hypot(next.x - end.x, next.y - end.y), sign = right ? -1 : 1;
  const dir = round ? roundTangent(round, end) : { x: (sign * (next.x - end.x)) / step, y: (sign * (next.y - end.y)) / step };
  return { point: { x: end.x + dir.x * far, y: end.y + dir.y * far }, dir };
}

// roundTangent is the way a half-moon's middle line goes round at a point (plan barShape.tangent).
function roundTangent(round, p) { const out = { x: p.x - round.x, y: p.y - round.y }, far = Math.hypot(out.x, out.y); return { x: out.y / far, y: -out.x / far }; }

// legsMeet says whether any two of a counter's legs, their outlines, stand in one another (plan.legsMeet).
function legsMeet(outlines) { return outlines.some((one, i) => outlines.slice(0, i).some((other) => overlap(one, other))); }

// meetsFixtures says whether the fixtures (a sink's tap, a hob's top, a riser's pipe) are in the way of a thing that moves (as occupied
// has it): a unit's, a bar counter's or a thing's (clashes, meets; plan.Fixture), no other furniture's.
function meetsFixtures(thing) { return !thing.piece || !!thing.piece.parts || thing.piece.name === "thing"; }

// unheld is the name a bar counter with nothing to hold it runs into (Layout.held): what clashes calls it.
function unheld(piece) { return `${piece.id}:nothing`; }

// pieceOf is the piece of a path from its point i to the next: where it starts (from), its way (dir: of one metre) and how
// long it is; along is how far along it a point is.
function pieceOf(path, i) {
  const a = path[i], b = path[i + 1], length = Math.hypot(b.x - a.x, b.y - a.y), dir = { x: (b.x - a.x) / length, y: (b.y - a.y) / length };
  return { from: a, dir, length, along: (p) => dot(p, dir) - dot(a, dir) };
}

// restsOn says whether a convex outline holds a bar counter's top from under it (plan.restsOn): it shares floor with a
// part of the top over some of the part's own piece of the middle line (part i over the piece from point i of its path,
// pieceOf), as far as its end. middleParts are those parts cut to their own pieces of it: where what is under one may
// hold it (Layout.nearby: the planes where it just does).
function middleParts({ parts, path }) {
  return parts.map((part, i) => { const { along, length } = pieceOf(path, i); return [along, (p) => length - along(p)].reduce(cut, part); }).filter((part) => part.length >= 3);
}
function restsOn({ parts, path }, outline) {
  const sides = edges(counterClockwise([...outline]));
  return parts.some((part, i) => {
    const common = sides.reduce((kept, [p, q]) => cut(kept, (x) => turn(p, q, x)), part);
    if (common.length < 3 || Math.abs(turning(common)) / 2 <= 1e-8) return false;
    const { along, length } = pieceOf(path, i), [lo, hi] = spanOf(common, along);
    return Math.max(0, lo) <= Math.min(length, hi);
  });
}

// alongWall is the stretch of a wall (its line), along it from its start, that a convex outline runs along within reach
// of it, none when it is further off (plan.AtWall): what of it is between the wall and reach in front of it, no less.
function alongWall(line, outline, reach) {
  const own = outline.map((p) => inFrame(line, p)), sides = [(p) => p.y + 1e-6, (p) => reach + 1e-6 - p.y, (p) => p.x, (p) => line.length - p.x];
  if (sides.some((side) => own.every((p) => side(p) < 0))) return []; // all of it past one side: none of it there (most walls)
  const near = sides.reduce(cut, own);
  if (near.length < 3 || Math.abs(turning(near)) / 2 <= 1e-9) return [];
  const [lo, hi] = spanOf(near, (p) => p.x);
  return [{ lo, hi }];
}

// uncovered is what of a convex outline lies on none of some convex parts, in convex pieces (geom.Uncovered).
function uncovered(outline, parts) {
  return parts.reduce((left, part) => left.flatMap((piece) => {
    if (!overlap(piece, part)) return [piece];
    const out = [];
    for (const [p, q] of edges(part)) { out.push(cut(piece, (x) => -turn(p, q, x))); piece = cut(piece, (x) => turn(p, q, x)); }
    return out.filter((left) => left.length > 2 && Math.abs(turning(left)) / 2 > 1e-9);
  }), [outline]);
}

// cut is what of a convex outline lies where a value, linear over the plan, is 0 or more.
function cut(outline, value) {
  return edges(outline).flatMap(([p, q]) => {
    const a = value(p), b = value(q), kept = a >= 0 ? [p] : [];
    return (a >= 0) === (b >= 0) ? kept : [...kept, { x: p.x + ((q.x - p.x) * a) / (a - b), y: p.y + ((q.y - p.y) * a) / (a - b) }];
  });
}

// merged are stretches with those that overlap or touch made one, in order (plan.merged); evenly are places along a
// stretch, the end ones in in from its ends, the rest evenly between no more than every apart, one in the middle of a
// stretch too short for two (plan.Evenly).
function merged(stretches) {
  return [...stretches].sort((a, b) => a.lo - b.lo).reduce((out, { lo, hi }) => {
    const last = out[out.length - 1];
    if (last && lo <= last.hi + EPS) last.hi = Math.max(last.hi, hi);
    else out.push({ lo, hi });
    return out;
  }, []);
}
function evenly({ lo, hi }, from, every) {
  const span = hi - lo - 2 * from;
  if (span <= EPS) return [(lo + hi) / 2];
  const n = Math.ceil(span / every - 1e-9);
  return Array.from({ length: n + 1 }, (_, k) => lo + from + (k * span) / n);
}

// legSpots are how far along a counter's middle line its legs stand (plan.legSpots): one alone its kind's in from the
// right end, more evenly from in in from the left end to in in from the right; a panel no further right than the top
// is its whole depth.
function legSpots(n, leg, shape) {
  const to = leg.shape === "panel" ? shape.full : pathLength(shape.path);
  return n === 1 ? [to - leg.in] : Array.from({ length: n }, (_, k) => leg.in + (k * (to - 2 * leg.in)) / (n - 1));
}

// legOutline is the floor a leg of a kind takes at a point of a counter of a shape, as deep as depth, its middle line
// going dir there (plan.legOutline): a round one's with so many corners; a panel across the whole top, on a half-moon
// no further than its corners stay under the top.
function legOutline(leg, shape, p, dir, depth, corners) {
  if (leg.shape === "round") return Array.from({ length: corners }, (_, i) => { const turn = direction((360 * i) / corners); return { x: p.x + (turn.x * leg.size) / 2, y: p.y + (turn.y * leg.size) / 2 }; });
  const along = leg.size / 2, side = left(dir);
  let [toLeft, toRight] = leg.shape === "panel" ? [depth / 2, depth / 2] : [along, along];
  if (leg.shape === "panel" && shape.round) {
    const from = { x: p.x - shape.round.x, y: p.y - shape.round.y }, off = Math.abs(dot(from, dir)), across = dot(from, side), out = Math.abs(across);
    const reach = (radius, off) => Math.sqrt(Math.max(0, radius * radius - off * off)); // how far out a corner so far off the radius stays under the top
    const outward = Math.min(depth / 2, reach(shape.rim, off + along) - out), inward = Math.min(depth / 2, out - reach(shape.hole, Math.max(0, off - along)));
    [toLeft, toRight] = across < 0 ? [inward, outward] : [outward, inward];
  }
  return [[-1, -toRight], [1, -toRight], [1, toLeft], [-1, toLeft]].map(([a, c]) => ({ x: p.x + dir.x * along * a + side.x * c, y: p.y + dir.y * along * a + side.y * c }));
}

// nearestOn is how far a point is from an outline's edge (away, 0 inside it) and the way into the outline (inward, as an
// angle): towards the nearest point of its edge, and from inside square to the edge nearest it. The outline goes
// counter-clockwise.
function nearestOn(outline, point, within) {
  let best = null;
  for (const [i, [a, b]] of edges(outline).entries()) {
    const edge = { x: b.x - a.x, y: b.y - a.y }, length = Math.hypot(edge.x, edge.y);
    if (length < EPS) continue;
    const t = clamp(((point.x - a.x) * edge.x + (point.y - a.y) * edge.y) / length, [0, length]), on = { x: a.x + (edge.x * t) / length, y: a.y + (edge.y * t) / length };
    const far = Math.hypot(point.x - on.x, point.y - on.y);
    if (!best || far < best.far) best = { far, on, square: angleOf(left(edge)), edge: i };
  }
  return within ? { away: 0, inward: best.square } : { edge: best.edge, away: best.far, inward: best.far > EPS ? angleOf({ x: best.on.x - point.x, y: best.on.y - point.y }) : best.square };
}

// rectCorners are a rectangle of the server's (Origin, Dir, Length, Depth to Dir's left) as its corners.
function rectCorners(r) { return footprint(frame(r.Origin, r.Dir), 0, r.Length, 0, r.Depth); }

// inside says whether a point is inside a polygon (on its edge counts).
function inside(polygon, p) {
  let into = false;
  for (const [a, b] of edges(polygon)) {
    if (Math.abs(turn(a, b, p)) < EPS && Math.min(a.x, b.x) - EPS <= p.x && p.x <= Math.max(a.x, b.x) + EPS && Math.min(a.y, b.y) - EPS <= p.y && p.y <= Math.max(a.y, b.y) + EPS) return true;
    const x = across([a, b], p.y);
    if (x !== null && p.x < x) into = !into;
  }
  return into;
}

// outside is how much of a convex outline is out of a polygon as inside has it, one that crosses itself too, in square
// metres: added up over the strips between the heights where an edge of theirs ends or crosses another, in each of which
// what is out is as wide at the middle as it is on the whole.
function outside(outline, polygon) {
  // Where no edge of the polygon comes near it (most of what is out of a room, far off its walls), it is all in or all out;
  // of a convex polygon (most rooms), what is out is what is left of it cut by the polygon's edges.
  const [x0, x1] = spanOf(outline, (p) => p.x), [y0, y1] = spanOf(outline, (p) => p.y), whole = Math.abs(turning(outline)) / 2;
  const away = ([a, b]) => Math.max(a.x, b.x) < x0 - EPS || Math.min(a.x, b.x) > x1 + EPS || Math.max(a.y, b.y) < y0 - EPS || Math.min(a.y, b.y) > y1 + EPS;
  if (edges(polygon).every(away)) return inside(polygon, outline[0]) ? 0 : whole;
  const way = convex(polygon);
  if (way) return Math.max(0, whole - Math.abs(turning(edges(polygon).reduce((left, [a, b]) => cut(left, (p) => way * turn(a, b, p)), outline))) / 2);
  const all = [...edges(outline), ...edges(polygon)];
  const heights = all.flatMap(([a, b], i) => [a.y, ...all.slice(0, i).flatMap(([c, d]) => {
    const p = turn(c, d, a), q = turn(c, d, b);
    return crossing(a, b, c, d) ? [a.y + ((b.y - a.y) * p) / (p - q)] : [];
  })]).sort((p, q) => p - q);
  // cuts are where the edges of a shape are at a height, in order: what is between the first two is in it, and so on.
  const cuts = (shape, y) => edges(shape).map((edge) => across(edge, y)).filter((x) => x !== null).sort((p, q) => p - q);
  let out = 0;
  for (let i = 1; i < heights.length; i++) {
    const y = (heights[i - 1] + heights[i]) / 2, [from, to] = cuts(outline, y), room = cuts(polygon, y);
    if (from === undefined) continue;
    let wide = to - from;
    for (let k = 0; k < room.length; k += 2) wide -= Math.max(0, Math.min(to, room[k + 1]) - Math.max(from, room[k]));
    out += wide * (heights[i] - heights[i - 1]);
  }
  return out;
}

// convex is which way a polygon turns where it is convex and goes round once (1: anticlockwise, -1: clockwise), else 0:
// every corner turns that way or not at all, the turns adding up to one round. Kept with the polygon (a room's outline).
const CONVEX = new WeakMap();
function convex(polygon) {
  if (!CONVEX.has(polygon)) {
    const way = Math.sign(turning(polygon)), n = polygon.length;
    let round = 0, one = way !== 0;
    for (let i = 0; i < n && one; i++) {
      const a = polygon[i], b = polygon[(i + 1) % n], c = polygon[(i + 2) % n], t = turn(a, b, c);
      one = way * t >= -EPS;
      round += Math.atan2(t, dot({ x: b.x - a.x, y: b.y - a.y }, { x: c.x - b.x, y: c.y - b.y }));
    }
    CONVEX.set(polygon, one && Math.abs(Math.abs(round) - 2 * Math.PI) < 1e-6 ? way : 0);
  }
  return CONVEX.get(polygon);
}

// strictlyWithin says whether a point is inside an outline that need not be convex, more than a millionth of a
// millimetre off its edges, as the server has it (geom.Polygon.StrictlyContains): how far, then which side by the edges
// it crosses to its right.
function strictlyWithin(outline, p) {
  return nearestOn(outline, p, false).away > 1e-9 && edges(outline).reduce((into, edge) => { const x = across(edge, p.y); return x !== null && p.x < x ? !into : into; }, false);
}

// strictlyInside says whether a point is inside a convex outline (counter-clockwise), off its edges.
function strictlyInside(outline, p) { return edges(outline).every(([a, b]) => turn(a, b, p) > EPS); }

// edges are the sides of a closed outline, each from a corner to the next, the last back to the first. across is where
// an edge crosses a height: its x, null for none; its lower end counts and its upper does not, so an outline that
// passes through a corner at that height crosses it once.
export function edges(shape) { return shape.map((a, i) => [a, shape[(i + 1) % shape.length]]); }
function across([a, b], y) { return (a.y > y) !== (b.y > y) ? a.x + ((b.x - a.x) * (y - a.y)) / (b.y - a.y) : null; }

// turn is how far to the left of the way from a to b a point is, times that way's length; crossing whether
// two segments cross at a point inside both.
function turn(a, b, p) { return (b.x - a.x) * (p.y - a.y) - (b.y - a.y) * (p.x - a.x); }
function crossing(a, b, c, d) {
  const apart = (p, q) => (p > EPS && q < -EPS) || (p < -EPS && q > EPS);
  return apart(turn(a, b, c), turn(a, b, d)) && apart(turn(c, d, a), turn(c, d, b));
}
// alike says whether two outlines are one, corner by corner.
export function alike(one, other) { return one.length === other.length && one.every((p, i) => Math.hypot(p.x - other[i].x, p.y - other[i].y) < EPS); }
// segmentsMeet says whether two segments have a point in common, an end of one on the other counted (geom.SegmentsMeet).
export function segmentsMeet(a, b, c, d) {
  const on = (p, from, to) => nearestOn([from, to], p, false).away <= EPS;
  return crossing(a, b, c, d) || on(c, a, b) || on(d, a, b) || on(a, c, d) || on(b, c, d);
}

// spanOf is how far a shape reaches along a measure of its corners (along): the least and the most of it.
export function spanOf(shape, along) {
  let lo = Infinity, hi = -Infinity;
  for (const p of shape) { const v = along(p); if (v < lo) lo = v; if (v > hi) hi = v; }
  return [lo, hi];
}

// overlap says whether two convex footprints overlap; touching is not overlapping. They do when how far they reach shares
// a stretch along the plan's x and y (most are far apart) and across each of their edges; an edge of no length (a corner
// given twice, the ends of a window's glass) has no way across it and parts nothing.
function overlap(a, b) {
  const apart = (along) => { const [p0, p1] = spanOf(a, along), [q0, q1] = spanOf(b, along); return !shares(p0, p1, q0, q1); };
  if (apart((pt) => pt.x) || apart((pt) => pt.y)) return false;
  for (const shape of [a, b]) {
    for (const [p, q] of edges(shape)) {
      const length = Math.hypot(q.x - p.x, q.y - p.y);
      if (!(length > 0)) continue;
      const axis = { x: (p.y - q.y) / length, y: (q.x - p.x) / length };
      if (apart((pt) => dot(pt, axis))) return false;
    }
  }
  return true;
}

// separations are, for each body of one thing (moving) as high as a body of another (standing), the ways along the
// plan's x and y and across the edges of both (n: of one metre), as overlap has them, each with how far the one moves
// along it (n·by) where it just touches the other from either side (lo, hi): they take the same room where a move lies
// between the two along every way of theirs.
function separations(moving, standing) {
  const out = [], extent = (shape, n) => spanOf(shape, (p) => dot(p, n));
  for (const b of moving) {
    for (const c of standing) {
      if (!high(b, c)) continue;
      const across = (n) => { const [b0, b1] = extent(b.outline, n), [c0, c1] = extent(c.outline, n); return { n, lo: c0 - b1, hi: c1 - b0 }; };
      const ways = [across({ x: 1, y: 0 }), across({ x: 0, y: 1 })];
      for (const shape of [b.outline, c.outline]) {
        for (const [p, q] of edges(shape)) {
          const length = Math.hypot(q.x - p.x, q.y - p.y);
          if (length > 0) ways.push(across({ x: (p.y - q.y) / length, y: (q.x - p.x) / length }));
        }
      }
      out.push(ways);
    }
  }
  return out;
}
// least is where between lo and hi f is least, to within a micrometre (EPS): in the dip that is deepest at a cell's grain
// (tried at each cell's edge), by golden section within the cells round it.
function least(f, lo, hi, cell) {
  const r = (Math.sqrt(5) - 1) / 2, n = Math.max(1, Math.ceil((hi - lo) / cell)), at = (i) => lo + ((hi - lo) * i) / n;
  let i = 0;
  for (let j = 1, fi = f(at(0)); j <= n; j++) { const fj = f(at(j)); if (fj < fi) { i = j; fi = fj; } }
  let a = at(Math.max(i - 1, 0)), b = at(Math.min(i + 1, n)), c = b - r * (b - a), d = a + r * (b - a), fc = f(c), fd = f(d);
  while (b - a > EPS) {
    if (fc <= fd) { b = d; d = c; fd = fc; c = b - r * (b - a); fc = f(c); }
    else { a = c; c = d; fc = fd; d = a + r * (b - a); fd = f(d); }
  }
  return (a + b) / 2;
}

// contacts are how far along a way (dir: of one metre) a body that moves, of two (ways: as separations has them), first
// touches the other and last does, going through it: the ends of the stretch where they overlap along every way of
// theirs (by more than inset); none where they never do.
function contacts(ways, dir, inset = 0) {
  let lo = -Infinity, hi = Infinity;
  for (const { n, lo: from, hi: to } of ways) {
    const v = dot(dir, n), a = from + inset, b = to - inset;
    if (Math.abs(v) < 1e-12) {
      if (!(a < 0 && 0 < b)) return []; // apart across it all the way
      continue;
    }
    const [t0, t1] = [a / v, b / v].sort((x, y) => x - y);
    lo = Math.max(lo, t0);
    hi = Math.min(hi, t1);
  }
  return lo < hi ? [lo, hi] : [];
}
// depth is how far a move (by) has a body that moves into another (ways: as separations has them), the least it would
// go to leave it along any way of theirs; less than nothing, how far apart they are. into says whether it is in by more
// than EPS, as collide has it.
function depth(ways, by) { return Math.min(...ways.map(({ n, lo, hi }) => { const v = dot(n, by); return Math.min(v - lo, hi - v); })); }
function into(ways, by) { return depth(ways, by) > EPS; }

// ---- Pointer ---------------------------------------------------------------------------------------------------

// Kept is what the drops asked for and not answered yet move, which a view shows moved until each is answered
// (Hands.land), through the plans and models that come meanwhile: a list of moves ({ref, from, to}) for each.
export class Kept {
  constructor() { this.lists = new Set(); }
  add(moves) { const list = [...moves]; this.lists.add(list); return list; }
  delete(list) { this.lists.delete(list); }
  get moves() { return [...this.lists].flat(); }
  // follow gives the moves the references their things have in a new plan (moved) and the frames it has them at
  // (frameAt): each goes from there, to where its drop put it. One gone goes.
  follow(moved, frameAt) {
    for (const list of this.lists) {
      const now = list.map(({ ref, to }) => { const at = moved(ref); return at && { ref: at, from: frameAt(at), to }; });
      list.splice(0, list.length, ...now.filter(Boolean));
    }
  }
}

// dragged says whether a pointer has gone far enough from where it was pressed to be a drag and no click.
export function dragged(press, ev) { return Math.hypot(ev.clientX - press.clientX, ev.clientY - press.clientY) >= 4; }

// track follows a press (its event) until that pointer is released: move gets the pointer, once it is dragged, at most
// once a frame (the latest move of the frame: pointers report faster than a placement needs working out), end the
// release (moved says whether it did; the last move is worked out first), Escape cancels.
export function track(press, { move, end, cancel, key }) {
  let moved = false, pending = null, frame = 0;
  const flush = () => {
    frame = 0;
    if (!pending) return;
    const ev = pending;
    pending = null;
    move(ev);
  };
  const own = (act) => (ev) => { if (ev.pointerId === press.pointerId) act(ev); }; // another finger is not this press
  const onMove = own((ev) => {
    if (!moved && !dragged(press, ev)) return;
    moved = true;
    pending = ev;
    if (!frame) frame = requestAnimationFrame(flush);
  });
  const finish = (ev, cancelled) => {
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("pointercancel", onCancel);
    window.removeEventListener("keydown", onKey, true);
    cancelAnimationFrame(frame);
    if (cancelled) { pending = null; cancel?.(); return; }
    flush();
    end(ev, moved);
  };
  const onUp = own((ev) => finish(ev, false));
  const onCancel = own((ev) => finish(ev, true));
  const onKey = (ev) => {
    if (ev.key === "Escape") { ev.stopPropagation(); return finish(ev, true); }
    flush(); // what the pointer did before it comes first
    key?.(ev);
  };
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
  window.addEventListener("pointercancel", onCancel);
  window.addEventListener("keydown", onKey, true);
}
