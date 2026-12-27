// Moving things by hand, the same in the 3D view and on the plan: a press on a thing selects it, a drag moves it by
// the placing rules (edit.js) and shows where it would stand, a thing taken from the tray is put down where it is
// dropped. A view (viewer.js, plan.js) turns the pointer into a point of the room and draws the preview.
import { EPS, at, carriedOn, carry, dragged, keyOf, local, refused, sameWidth, together, track, turned } from "./edit.js";
import { el, mm } from "./dom.js";
import { SEATS, floorMove, furnish } from "./edits.js";
import { changed, cornerAdded, cornerAt, cornerTo, lengthLabel, onGrid, sideNear, split, splitSpot, wallAt, wallBy, wallNear } from "./outline.js";

const ON_WALL = "Drop it on a wall";
const LABEL_OVER = 0.05; // m the measures stand over the worktop, or under what hangs on the wall

// carriedPreview is what a view draws of a thing of the plan moved from where it stands to a frame (Layout.frameAt).
function carriedPreview(lay, ref, to, ok) {
  const from = lay.frameAt(ref), move = carry(from, to), up = (to.z ?? 0) - (from.z ?? 0), moves = [{ ref, from, to }];
  const shapes = lay.shapesOf(ref).map((shape) => ({ ...shape, corners: shape.corners.map(move), z0: shape.z0 + up, z1: shape.z1 + up }));
  return { ok, moves: [...moves, ...laden(lay, moves)], shapes, labels: [] };
}

// laden is what a view draws of the small appliances standing on what moves, each going as that does (Layout.brought).
function laden(lay, moves) {
  return moves.flatMap(({ ref, from, to }) => lay.smallsOn(ref).map(({ item }) => {
    const own = { type: "item", item }, there = lay.frameAt(own);
    return { ref: own, from: there, to: carriedOn(there, from, to) };
  }));
}

// movedTo is what a view draws of a unit of the plan going to a start on a line (stepping aside, a hood going with its
// hob), as it stands there, sunk in a recess there.
function movedTo(lay, ref, line, s0, unit) {
  return { ref: { type: "module", run: ref.run, index: ref.index }, from: lay.frameAt({ ...ref, type: "module" }), to: lay.unitFrame(line, s0, lay.sunk(line, s0, unit)) };
}

// measured are the free stretches either side of something at a line, so far into the room.
const measured = (line, labels, t) => labels.map(({ s, length }) => ({ at: at(line, s, t), out: line.normal, text: String(mm(length)) }));

// wallLabels are the measures of something on a wall (from a start at, so wide, its bottom level high, its middle at mid): to
// the wall's ends, and in 3D under it to the floor. plateLabels are those of a socket or a switch (Layout.plateAt).
function wallLabels({ line, labels, at: from, width, level, mid }) {
  const up = measured(line, [{ s: from + width / 2, length: level }], 0).map((label) => ({ ...label, z: level - LABEL_OVER, only: "scene" }));
  return { labels: [...measured(line, labels, 0), ...up], labelZ: mid };
}
const plateLabels = ({ line, labels, opening: { offset, width, height, sill } }) => wallLabels({ line, labels, at: offset, width, level: sill, mid: sill + height / 2 });

// A queued refusal may arrive after a click, a key release or another move. Only the
// current request can mark obstacles. A drag takes over the marks until its next frame.
export class MoveFeedback {
  constructor(paint, duration) {
    this.paint = paint;
    this.duration = duration;
  }

  reset(refs = []) {
    if (this.timer) { clearTimeout(this.timer); this.timer = null; }
    this.current?.clear?.();
    this.current = null;
    this.paint(refs);
  }

  request(code) {
    if (!code || this.current?.code !== code) this.reset();
    const request = { code };
    this.current = request;
    return (refs) => {
      if (this.current !== request) return;
      this.paint(refs);
      if (!code) this.timer = setTimeout(() => this.reset(), this.duration);
    };
  }

  release(code) { if (this.current?.code === code) this.reset(); }

  // A typed size lasts for the whole edit, with no timer. Leaving a stale field must
  // not remove another field's preview or a drag that has already taken its place.
  preview(view, drawing, placed) {
    this.reset(placed.blockers);
    const request = { clear: () => view?.clearPreview() };
    this.current = request;
    view?.preview(drawing);
    return { why: placed.why, clear: () => { if (this.current === request) this.reset(); } };
  }
}

export class Hands {
  // app is the page (app.js): its session, its edits, what is selected, the views.
  constructor(app) { this.app = app; }

  get lay() { return this.app.session.layout; }

  size(view, ref, change) {
    const placed = this.app.edits.previewSize(ref, change);
    const drawing = placed.module ? this.placedPreview(this.lay, placed, ref) : {
      ok: placed.ok, moves: [], labels: [], shapes: placed.pieces.flatMap((piece) => this.lay.pieceShapes(piece)),
    };
    return this.app.moves.preview(view, { ...drawing, ghost: true }, placed);
  }

  // reshape shows the room in another outline while a length or an angle of it is typed: how is as Edits.reshape has it.
  reshape(view, ref, how) {
    const placed = changed(this.lay, how(this.lay, ref));
    return this.app.moves.preview(view, placed.drawing, placed);
  }

  // begin starts what a press (e) does by hand (go) and says whether it is taken: one at a time, and on the plan as
  // the page shows it. With a change not answered yet (a drop shown where the plan does not have it yet) it waits for
  // the answer, then goes when wait (a promise of why not: Session.run, settled) says it may; let go meanwhile it is a
  // click (follow, over), and nothing once Escape is pressed or what it is about is gone.
  begin(e, wait, go) {
    if (this.following) return false;
    this.following = true;
    const start = () => { try { go(); } catch (error) { this.following = false; throw error; } }; // the next press is taken still
    if (!this.app.session.unanswered) {
      start();
      return true;
    }
    let ended = null;
    const own = (ev) => { if (!ended && (ev.pointerId === e.pointerId || ev.key === "Escape")) ended = ev; };
    const types = ["pointerup", "pointercancel", "keydown"];
    for (const type of types) window.addEventListener(type, own);
    wait().then((why) => {
      for (const type of types) window.removeEventListener(type, own);
      if (why) return void (this.following = false);
      this.over = ended;
      start();
    });
    return true;
  }

  // press follows a press on a thing of the plan in a view and says whether it takes it: not where nothing is moved
  // (app.js, still), nor while something else is followed (begin). The thing is taken where the plan has it once
  // what is asked is answered (its reference followed, Session.run), by the point it was pressed at.
  press(e, view, ref, point) {
    if (this.app.still(view)) return false;
    const { type } = ref, { lay } = this, step = type === "split" ? this.app.gridStep(e.altKey) : 0, of = { width: "module", split: "wall" }[type]; // a grip goes where what it is of goes: a unit, a wall
    const near = type === "split" ? [{ type: "corner", index: (ref.index + 1) % lay.walls.length }] : []; // a wall goes up to its last corner, divided too
    const wait = () => this.app.session.run({ refs: [of ? { ...ref, type: of } : ref], near, change: (spec, lay, now, end) => { ref = { ...ref, ...now, type, end: end?.index }; } });
    return this.begin(e, wait, () => {
      if (type === "corner" || type === "wall" || type === "split") this.outline(e, view, type === "split" ? this.placeOf(view, ref, lay, step) : ref, point);
      else if (ref.type === "module") this.unit(e, view, ref, point);
      else if (this.lay.small(ref)) this.appliance(e, view, ref, point);
      else if (ref.type === "width") this.width(e, view, ref, point);
      else if (ref.type === "opening" && this.lay.plate(this.lay.spec.room.openings[ref.index])) this.plate(e, view, ref, point);
      else if (ref.type === "opening") this.opening(e, view, ref, point);
      else if (this.lay.hangs(ref)) this.hung(e, view, ref, point);
      else if (this.lay.thingOf(ref)) this.thing(e, view, ref, point);
      else this.piece(e, view, ref, point);
    });
  }

  // follow follows a press that begin took to its end, the plan kept as it is meanwhile (Session.hold): click when it
  // was no drag, start once it is one, then move returns the placement for feedback; keydown is told of a key pressed
  // meanwhile, after the moves before it. Drop asks for the change, clear takes back what was shown. A press that ended while it waited (over) is a
  // click when it was no drag, else nothing.
  follow(e, { click, start, move, drop, clear, keydown = () => {} }) {
    const { over } = this;
    this.over = null;
    if (over) {
      this.following = false;
      return over.type === "pointerup" && !dragged(e, over) ? click() : clear();
    }
    const release = this.app.session.hold();
    let moving = false;
    const ended = (act) => { try { act(); } finally { this.following = false; release(); if (moving) this.app.dragFeedback(); } };
    track(e, {
      key: keydown,
      move: (ev) => {
        if (!moving) { moving = true; start?.(); }
        this.app.dragFeedback(move(ev));
      },
      end: (ev, moved) => ended(() => (moved ? drop(ev) : click())),
      cancel: () => ended(clear),
    });
  }

  // land ends a drag over a view: what is put down stays where it was shown until the change (put) is answered,
  // through the plans and models that come meanwhile (the view's kept), or goes back with a word why.
  async land(view, placed, put) {
    if (this.app.still(view)) {
      view.clearPreview();
      return this.app.refuse(view);
    }
    if (!placed?.ok) {
      view.clearPreview();
      if (placed) this.app.toast(placed.why);
      return;
    }
    const kept = view.kept.add(view.shown?.moves || []);
    view.preview(null);
    await this.app.tell(put());
    view.kept.delete(kept);
    view.preview(view.shown);
  }

  // ---- Units ---------------------------------------------------------------------------------------------------

  unit(e, view, ref, point) {
    const { lay } = this, module = lay.moduleAt(ref), line = lay.lineOf(ref.run), own = lay.placedAt(ref), { s, t } = local(line, point);
    // Held at the point taken, whose height, depth and place along it the moves are read by (aim).
    const drag = { module, from: ref, grab: s - own.s0, behind: own.unit.front - t, taken: { key: line.key, t }, height: point.z ?? 0, over: (point.z ?? 0) - own.unit.z0, line: lay.alone(ref.run) ? null : line };
    let placed = null;
    this.follow(e, {
      click: () => this.clicked(e, view, ref),
      start: () => this.app.select(ref),
      move: (ev) => { placed = this.aim(view, lay, drag, ev) || placed; return placed; },
      drop: () => this.land(view, placed, () => this.app.edits.drop(placed, ref)),
      clear: () => view.clearPreview(),
    });
  }

  // aim is where a unit goes for the pointer over a view, shown there, the pointer read where the unit is held (drag:
  // height, behind its front, grab along it). One reading, at the height it is held at, says where it goes: far over
  // the open floor it stands free, read there; else to a line. On the plan that is the line nearest the pointer. In
  // 3D, where a pointer moving across the screen also moves towards the camera or away from it, it slides along the
  // line it is on (drag.line), or another when the pointer is over that one's units, the pointer read on that line's
  // plane (View.linePoint) from the very move that takes it, as far behind the front the unit has there as it is
  // held behind its own; on the line it was taken from, through the point it was taken at (drag.taken), wherever along
  // it the unit then stands, sunk in a recess or not. Where that height cannot be read (the pointer's ray points away
  // from it or runs along it, or meets it far past the room: View.onPlane) it keeps to its line. One that may hang at a
  // height of its own (a shelf, a rail) goes up and down its wall too, held at the height it was taken at (drag.over, over
  // its bottom), read on the wall's own plane (View.wallPoint); seen from above or along the wall it keeps its height.
  aim(view, lay, drag, ev) {
    const unit = lay.unit(drag.module), { clientX: x, clientY: y } = ev, over = view.planPoint(x, y, drag.height);
    const other = over && lay.target(over, unit, drag.from);
    let point = over, line = over ? other?.line ?? null : drag.line;
    if (!view.flat && line) {
      const gone = other && drag.line && other.away === 0 && other.line.key !== drag.line.key && lay.reached(drag.line, over, unit).away > 0;
      if (drag.line && !gone) line = drag.line;
      const t = line.key === drag.taken?.key ? drag.taken.t : lay.unitOn(drag.module, line).front - drag.behind, up = unit.kind.lowest && view.wallPoint(x, y, line, t);
      if (up) Object.assign(drag, { height: up.z, low: up.z - drag.over });
      point = up || view.linePoint(x, y, line, t, drag.height);
    }
    if (!point) return null;
    const placed = lay.drag({ ...drag, point, line, free: !line, metresPerPixel: view.metresPerPixel(point, drag.height), fine: ev.altKey });
    drag.line = placed.line.wall < 0 && placed.line.run == null ? null : placed.line;
    view.preview(this.placedPreview(lay, placed, drag.from));
    return placed;
  }

  // placedPreview is what a view draws of a placement (Layout.place and its like): the unit at its new place, what
  // steps aside for it, the free stretches either side; each as it stands where it goes, sunk in a recess there; and of
  // one that may hang at a height of its own how far its top is from the ceiling, over it, where heights show (scene).
  placedPreview(lay, { line, at: s, unit, ok, moves, labels }, from) {
    const { front } = lay.sunk(line, s, unit), top = unit.kind.lowest && lay.topOf(unit.kind, unit.z0);
    const high = top ? measured(line, [{ s: s + unit.width / 2, length: lay.spec.room.height - top }], front).map((label) => ({ ...label, z: top + LABEL_OVER, only: "scene" })) : [];
    // What stands on a unit stays where it is while the unit is made wider or narrower under it.
    const own = from ? [movedTo(lay, from, line, s, unit)] : [], aside = moves.map((m) => movedTo(lay, m, m.line, m.at, m.unit));
    const carrying = from && sameWidth(unit, lay.placedAt(from)) ? [...aside, ...own] : aside;
    return {
      ok, ghost: !from, shapes: lay.unitShapes(line, s, unit), labels: [...measured(line, labels, front), ...high],
      labelZ: unit.floor ? lay.surfaceHeight(unit) + LABEL_OVER : unit.z0 - LABEL_OVER,
      moves: [...aside, ...own, ...laden(lay, carrying)],
    };
  }

  // width follows the grip at a unit's end (the one it grows at: Layout.grows) by the point it was taken at: the nearest
  // width it comes in, with Alt any on the fine grid, the others stepping aside.
  width(e, view, { run, index }, point) {
    const { lay } = this, ref = { type: "module", run, index }, module = lay.moduleAt(ref), line = lay.lineOf(run), own = lay.placedAt(ref), end = lay.grows(ref);
    const grab = local(line, point).s - (end > 0 ? own.s1 : own.s0);
    let placed = null;
    this.follow(e, {
      click: () => {},
      move: (ev) => {
        const s = local(line, view.planPoint(ev.clientX, ev.clientY, 0)).s - grab, width = lay.widthAt(module, end > 0 ? s - own.s0 : own.s1 - s, ev.altKey);
        placed = lay.change(ref, { ...module, width });
        const preview = this.placedPreview(lay, placed, ref);
        view.preview({ ...preview, moves: preview.moves.filter((m) => keyOf(m.ref) !== keyOf(ref)), labels: measured(line, [{ s: placed.at + width / 2, length: width }], placed.unit.front) });
        return placed;
      },
      drop: () => this.land(view, placed, () => { const { width } = placed; return this.app.edits.unit(ref, (m) => ({ ...m, width })); }),
      clear: () => view.clearPreview(),
    });
  }

  // ---- What stands on the floor on its own, and what stands in the walls -----------------------------------------

  // piece follows a press on a table (its chairs go with it), a bench, a chair or an island's handle, by the point it
  // was taken at, in cells of the room's grid (Alt: the fine one), up against what is in its way there and what it
  // meets within the magnet of the pointer (not with Alt: floorMove). A chair beside its table turns to face it.
  piece(e, view, ref, point) {
    const { lay } = this, height = point.z ?? 0, start = view.planPoint(e.clientX, e.clientY, height), own = lay.frameAt(ref);
    const pick = () => { if (ref.type !== "run") this.app.select(ref); };
    let placed = null;
    this.follow(e, {
      click: () => (ref.type === "item" ? this.clicked(e, view, ref) : pick()),
      start: pick,
      move: (ev) => {
        const now = view.planPoint(ev.clientX, ev.clientY, height);
        if (!now || !start) return placed;
        const delta = lay.stepped(start, now, ev.altKey);
        placed = floorMove(lay, ref, delta, { aim: { x: now.x - start.x, y: now.y - start.y }, magnet: lay.magnetAt(view.metresPerPixel(now, height), ev.altKey) });
        const { by } = placed, to = placed.seat ? lay.seatFrame(ref.item, placed.seat) : { ...own, x: own.x + by.x, y: own.y + by.y }, preview = carriedPreview(lay, ref, to, placed.ok);
        const hoods = ref.type === "run" ? (placed.moves || []).map((m) => movedTo(lay, m, m.line, m.at, m.unit)) : []; // going with an island's hobs
        view.preview({ ...preview, moves: [...preview.moves, ...hoods, ...laden(lay, hoods)] });
        return placed; // short of a cell and of what it would meet, where it was, saying what stops it
      },
      drop: () => (placed && (placed.by.x || placed.by.y) ? this.land(view, placed, () => this.app.edits.shift(ref, placed.by)) : view.clearPreview()),
      clear: () => view.clearPreview(),
    });
  }

  // clicked selects a thing clicked in a view, or with it selected already the next of those over one another there (next).
  clicked(e, view, ref) { this.app.select(view.next?.(e, ref) || ref); }

  // thing follows a press on a thing of furniture that stands or lies on the floor, by the point it was taken at: over the
  // floor as piece does, its back to the wall it is brought near, turning to it (Layout.draggedThing).
  thing(e, view, ref, point) {
    const { lay } = this, item = lay.thingOf(ref), height = point.z ?? 0, start = view.planPoint(e.clientX, e.clientY, height), own = lay.frameAt(ref), drag = lay.heldThing(item);
    const by = (p) => ({ x: p.x - item.x, y: p.y - item.y });
    let placed = null;
    this.follow(e, {
      click: () => this.clicked(e, view, ref),
      start: () => this.app.select(ref),
      move: (ev) => {
        const now = view.planPoint(ev.clientX, ev.clientY, height);
        if (!now || !start) return placed;
        const scale = view.metresPerPixel(now, height), to = lay.draggedThing(item, { x: item.x + now.x - start.x, y: item.y + now.y - start.y }, drag, scale, ev.altKey, ref.item);
        placed = floorMove(lay, ref, by(to.at), { aim: by(to.aim), magnet: lay.magnetAt(scale, ev.altKey), turn: turned(to.angle - (item.angle || 0)), lined: to.lined });
        view.preview(carriedPreview(lay, ref, { ...own, x: own.x + placed.by.x, y: own.y + placed.by.y, angle: own.angle + placed.turn }, placed.ok));
        return placed;
      },
      drop: () => (placed && (placed.by.x || placed.by.y || placed.turn) ? this.land(view, placed, () => this.app.edits.shift(ref, placed.by, placed.turn)) : view.clearPreview()),
      clear: () => view.clearPreview(),
    });
  }

  // hung follows a press on a thing of furniture that hangs, by the point it was taken at: along its wall and onto any
  // other, in 3D up and down it too (Layout.hangAt).
  hung(e, view, ref, point) {
    const { lay } = this, item = lay.thingOf(ref), { line, s } = lay.hungAt(ref.item), { width, height, level } = lay.furniture(item);
    const held = this.grasp(view, e, point, line, s + width / 2, level + height / 2);
    let placed = null;
    this.follow(e, {
      click: () => this.clicked(e, view, ref),
      start: () => this.app.select(ref),
      move: (ev) => {
        const on = this.onWall(view, lay, held, ev);
        placed = on ? lay.hangAt(item, ref.item, on.line, on.to, on.scale, ev.altKey) : placed;
        if (placed) view.preview({ ...carriedPreview(lay, ref, placed.frame, placed.ok), ...wallLabels(placed) });
        return placed;
      },
      drop: () => this.land(view, placed, () => this.app.edits.hang(ref, placed.item)),
      clear: () => view.clearPreview(),
    });
  }

  // grasp is how a press holds something on a wall, its middle so far along it (s) and up (z). It is read as the moves are:
  // in 3D on the plane of its wall, however deep in a recess or far out of the wall it was taken; on the plan from the wall
  // it hangs on, where it is drawn off it. onWall is where the pointer has something held so: the wall there (View.wallUnder),
  // its middle along it and up (no z on the plan) and how much of the wall a pixel covers; null over none.
  grasp(view, e, point, line, s, z) {
    const own = at(line, s), on = view.flat ? null : view.wallPoint(e.clientX, e.clientY, line, 0) || point;
    return on ? { s: local(line, on).s - s, z: on.z - z } : { s: 0, z: 0, off: { x: point.x - own.x, y: point.y - own.y } };
  }
  onWall(view, lay, held, ev) {
    const on = view.wallUnder(ev.clientX, ev.clientY, lay, held.off);
    if (!on) return null;
    const { line, point } = on;
    return { line, to: { s: local(line, point).s - held.s, z: point.z === undefined ? undefined : point.z - held.z }, scale: view.metresPerPixel(point, point.z ?? 0) };
  }

  // appliance follows a press on a small appliance, by the point it was taken at (held).
  appliance(e, view, ref, point) {
    const { lay } = this, item = lay.spec.items[ref.item], own = lay.frameAt(ref);
    const held = { x: point.x - own.x, y: point.y - own.y, z: (point.z ?? own.z) - own.z };
    let placed = null;
    this.follow(e, {
      click: () => this.clicked(e, view, ref),
      start: () => this.app.select(ref),
      move: (ev) => {
        placed = this.atop(view, lay, item, held, ev, ref.item) || placed;
        if (placed) view.preview(carriedPreview(lay, ref, placed.frame, placed.ok));
        return placed;
      },
      drop: () => this.land(view, placed, () => this.app.edits.stand(ref, placed.asked)),
      clear: () => view.clearPreview(),
    });
  }

  // atop is where a small appliance (item; index: its place in the plan, none for a new one) goes for the pointer over a
  // view, held so far from its middle and over its bottom (held), in cells of the room's grid (Alt: the fine one). In 3D
  // the pointer may be over several tops at once, each read at its own height: it goes on the highest with room for it
  // there; over none, on the nearest to where it is by its own height, else it is on the floor, where it does not stand.
  // On the plan it goes on the lowest there, or on the one at the height it stands at already.
  atop(view, lay, item, held, ev, index) {
    const { height } = lay.furniture(item), was = index === undefined ? { x: 0, y: 0 } : item, own = index === undefined ? lay.worktop : lay.frameAt({ type: "item", item: index }).z;
    const read = (z) => {
      const point = view.planPoint(ev.clientX, ev.clientY, z + held.z);
      if (!point) return null;
      const by = lay.stepped(was, { x: point.x - held.x, y: point.y - held.y }, ev.altKey);
      return { x: was.x + by.x, y: was.y + by.y };
    };
    const put = (to, level) => to && lay.smallTo(item, { ...to, level }, index);
    if (view.flat) return put(read(0), item.level);
    for (const z of [...new Set(lay.surfaces.map((s) => s.z))].sort((a, b) => b - a)) {
      const to = read(z);
      if (to && lay.roomy(to, height).some((s) => s.z === z)) return put(to, z);
    }
    const near = put(read(own));
    return near?.on ? near : put(read(0));
  }

  // plate follows a press on a socket or a switch, by the point it was taken at (grasp): along its wall and onto any other
  // the pointer is over (plated), in 3D up and down it too.
  plate(e, view, ref, point) {
    const { lay } = this, opening = lay.spec.room.openings[ref.index], pick = () => this.app.select(ref);
    const held = this.grasp(view, e, point, lay.walls[opening.wall], opening.offset + opening.width / 2, opening.sill + opening.height / 2);
    let placed = null;
    this.follow(e, {
      click: pick,
      start: pick,
      move: (ev) => {
        placed = this.plated(view, lay, opening, ref.index, held, ev) || placed;
        if (placed) view.preview({ ...carriedPreview(lay, ref, lay.openingFrame(placed.opening), true), ...plateLabels(placed) });
        return placed;
      },
      drop: () => this.land(view, placed, () => { const { wall, offset, sill } = placed.opening; return this.app.edits.opening(ref, (o) => Object.assign(o, { wall, offset, sill })); }),
      clear: () => view.clearPreview(),
    });
  }

  // plated is where a socket or a switch (index: its place in the plan, -1 for a new one) goes for the pointer over a
  // view, held so (grasp): on the wall there (onWall, Layout.plateAt), null over none.
  plated(view, lay, opening, index, held, ev) {
    const on = this.onWall(view, lay, held, ev);
    return on && lay.plateAt(opening, index, on.line, on.to, on.scale, ev.altKey);
  }

  // opening follows a press on a door, an arch, a window, a radiator or the riser: it slides along its wall, the
  // pointer read where it was taken (View.linePoint).
  opening(e, view, ref, point) {
    const { lay } = this, opening = lay.spec.room.openings[ref.index], line = lay.walls[opening.wall], { s, t } = local(line, point);
    const read = (ev) => view.linePoint(ev.clientX, ev.clientY, line, t, point.z ?? 0), grab = s - opening.offset;
    let offset = opening.offset;
    this.follow(e, {
      click: () => this.app.select(ref),
      start: () => this.app.select(ref),
      move: (ev) => {
        const over = read(ev);
        if (!over) return;
        const slid = lay.slideOpening(ref.index, local(line, over).s - grab, view.metresPerPixel(over, point.z ?? 0), ev.altKey);
        offset = slid.at;
        const preview = carriedPreview(lay, ref, lay.frameOn(line, offset), true), [{ z0, z1 }] = preview.shapes;
        view.preview({ ...preview, labels: measured(line, slid.labels, 0), labelZ: (z0 + z1) / 2 });
      },
      drop: () => this.land(view, { ok: true }, () => this.app.edits.opening(ref, (o) => { o.offset = offset; })),
      clear: () => view.clearPreview(),
    });
  }

  // ---- The shape of the room -------------------------------------------------------------------------------------

  // placeOf is what a press on a place the plan offered for one more corner (at, a point of a wall: index) is on by the plan as
  // it is now: the wall there, or, gone from there, its own wherever it is, the nearest part of it where it was divided (up to
  // its last corner, end), and how far along it the corner goes (split: s), by the grid it was pressed with (step), just the wall
  // where that takes none; and on a plan changed since it was offered (shown, its layout then) the corner that is there by now,
  // not one more beside it.
  placeOf(view, { index, at, end = index + 1 }, shown, step) {
    const { lay } = this, there = lay === shown ? -1 : view.cornerUnder(lay.outline, at);
    if (there >= 0) return { type: "corner", index: there };
    const near = wallNear(lay.walls, at), own = lay.walls.slice(index, end > index ? end : lay.walls.length); // the outline starts at a corner of its own, never within a wall
    const { line } = near.off < EPS ? near : wallNear(own, at), s = splitSpot(lay, line.wall, local(line, at).s, step);
    return s === null ? { type: "wall", index: line.wall } : { type: "split", index: line.wall, s };
  }

  // outline follows a press on a corner of the room, a wall, or a place on a wall for one more corner (split: so far along it, s;
  // placeOf), on the plan, held by the point it was taken at. A corner goes anywhere (cornerAt), a wall in or out (wallAt), lined
  // up with nothing but the grid, where that is on (app.gridStep), Alt letting go of it; Shift keeps a corner on the line of one
  // of its walls, the one nearer to it as Shift goes down (sideNear), until it is let go. A click on the place puts the corner
  // there.
  outline(e, view, ref, point) {
    const { lay } = this, { edits } = this.app, { index, s } = ref, line = lay.walls[index], more = ref.type === "split", type = more ? "corner" : ref.type;
    const outline = more ? cornerAdded(lay.outline, index, s).outline : lay.outline, k = more ? index + 1 : index, own = outline[k], off = { x: point.x - own.x, y: point.y - own.y };
    let placed = null, to = null, side = 0, held = null;
    this.follow(e, {
      click: () => (more ? this.app.tell(edits.split({ type: "wall", index }, s)) : this.app.select({ type, index })),
      start: () => { if (!more) this.app.select({ type, index }); },
      keydown: ({ key, repeat }) => { if (key === "Shift" && !repeat && held) side = sideNear(outline, k, held); },
      move: (ev) => {
        const now = view.planPoint(ev.clientX, ev.clientY), step = this.app.gridStep(ev.altKey);
        held = { x: now.x - off.x, y: now.y - off.y };
        side = ev.shiftKey && type === "corner" ? side || sideNear(outline, k, held) : 0;
        if (type === "wall") to = wallAt(outline, index, local(line, now).t - local(line, point).t, step);
        else to = cornerAt(outline, k, held, step, side);
        placed = changed(lay, more ? split(lay, index, [s], to) : type === "wall" ? wallBy(outline, index, to) : cornerTo(outline, k, to));
        view.preview(placed.drawing);
        return placed;
      },
      drop: () => this.land(view, placed, () => (more ? edits.split({ type: "wall", index }, s, to)
        : edits.reshape({ type, index }, (now, at) => (type === "wall" ? wallBy(now.outline, at.index, to) : cornerTo(now.outline, at.index, to))))),
      clear: () => view.clearPreview(),
    });
  }

  // cornerSpot is where a press at a point of the plan, no farther from a wall than reach, puts one more corner on it, while
  // the plan is for that (PlanView.setAdding): the nearest place the wall takes one at (splitSpot), to the millimetre or by the
  // grid, unless let go of (loose). What is pressed there (ref), where that is and how long the two parts of the wall are; null
  // for none.
  cornerSpot(point, reach, loose) {
    const { lay } = this, { line, off } = wallNear(lay.walls, point), { wall: index } = line;
    const s = off <= reach ? splitSpot(lay, index, onGrid(line, local(line, point).s, 0), this.app.gridStep(loose)) : null;
    if (s === null) return null;
    const part = (from, to) => lengthLabel({ ...line, origin: at(line, from), length: to - from }), there = at(line, s);
    return { ref: { type: "split", index, at: there }, at: there, labels: [part(0, s), part(s, line.length)] };
  }

  // ---- The tray ------------------------------------------------------------------------------------------------

  // take follows something new from the tray: what is {name, module} for a unit, {name, kind, model, table} for
  // furniture, a small appliance or a thing of furniture.yaml (kind: "piece"; edits.js, furnish), {name, plate, gangs} for a socket or a switch (its kind; what is in a block's frame), {name, chair} for a chair (chair: "dining", what it goes with) or a stool ("bar").
  // Dropped on a wall or the floor in 3D or on the plan it goes there; a click (add) puts it where there is room. Like a
  // press on a thing, one at a time, on the plan as the page shows it (begin).
  take(e, what, add) {
    if (e.button !== 0) return;
    e.preventDefault();
    document.activeElement?.blur(); // a size being typed is taken first
    this.begin(e, () => this.app.session.settled(), () => {
      const { lay } = this, chip = el("div", { className: "drag-chip", textContent: what.name }), offer = this.offer(lay, what);
      let view = null, placed = null;
      const leave = (next = null) => {
        if (view !== next) { view?.clearPreview(); offer.drag.line = null; placed = null; }
        view = next;
      };
      this.follow(e, {
        click: add,
        start: () => document.body.append(chip),
        move: (ev) => {
          Object.assign(chip.style, { left: `${ev.clientX}px`, top: `${ev.clientY}px` });
          leave(this.app.viewAt(ev.clientX, ev.clientY));
          const open = view && !this.app.still(view);
          chip.classList.toggle("over", !!open);
          if (view?.flat && what.module) this.app.setLevel(lay.levelOf(what.module));
          if (open) placed = offer.aim(view, ev) || placed;
          return placed;
        },
        drop: () => { chip.remove(); if (view) this.land(view, placed, () => offer.put(placed)); },
        clear: () => { chip.remove(); leave(); },
      });
    });
  }

  // offer is how something from the tray is put down: aim is where it goes for the pointer over a view, shown there,
  // put asks for it.
  offer(lay, { module, chair, plate, gangs, ...what }) {
    const { edits } = this.app;
    if (plate) {
      const opening = edits.openingOf(plate, gangs, lay);
      return { drag: {}, put: ({ opening: { wall, offset, sill } }) => edits.addOpening(plate, { wall, offset, sill }, gangs), aim: (view, ev) => {
        const placed = this.plated(view, lay, opening, -1, { s: 0, z: 0 }, ev);
        view.preview(placed && { ok: true, ghost: true, moves: [], shapes: [lay.openingShape(placed.opening)], ...plateLabels(placed) });
        return placed || refused(ON_WALL);
      } };
    }
    if (module) {
      const { width, front, z0, z1 } = lay.unit(module), drag = { module, from: null, grab: width / 2, behind: front / 2, height: (z0 + z1) / 2, over: (z1 - z0) / 2, line: null };
      return { drag, aim: (view, ev) => this.aim(view, lay, drag, ev), put: (placed) => edits.drop(placed, null) };
    }
    // Furniture is put down by the pieces it is of, all of them.
    const show = (view, placed, pieces, more = { labels: [] }) => {
      view.preview({ ok: placed.ok, ghost: true, moves: [], shapes: pieces.flatMap((p) => lay.pieceShapes(p)), ...more });
      return placed;
    };
    if (what.kind === "small") {
      const item = { kind: what.kind, model: what.model }, held = { x: 0, y: 0, z: lay.furniture(item).height / 2 };
      return { drag: {}, put: ({ asked }) => edits.addItems(what, asked), aim: (view, ev) => {
        const placed = this.atop(view, lay, item, held, ev);
        return placed && show(view, placed, placed.pieces);
      } };
    }
    const floor = (view, ev) => view.planPoint(ev.clientX, ev.clientY, 0);
    if (what.kind === "piece") {
      const item = { kind: what.kind, model: what.model, x: 0, y: 0 }, held = lay.heldThing(item, true), put = (placed) => edits.addItems(placed.item);
      if (lay.furniture(item).stand === "wall") return { drag: {}, put, aim: (view, ev) => {
        const on = this.onWall(view, lay, { s: 0, z: 0 }, ev), placed = on && lay.hangAt(item, undefined, on.line, on.to, on.scale, ev.altKey);
        if (placed) return show(view, placed, placed.pieces, wallLabels(placed));
        view.preview(null);
        return refused(ON_WALL);
      } };
      return { drag: {}, put, aim: (view, ev) => {
        const point = floor(view, ev);
        if (!point) return null;
        const scale = view.metresPerPixel(point, 0), placed = lay.newThing(item, lay.draggedThing(item, point, held, scale, ev.altKey), lay.magnetAt(scale, ev.altKey));
        return show(view, placed, placed.pieces);
      } };
    }
    if (chair) {
      return { drag: {}, put: ({ item, seat }) => edits.addChair(item, seat, chair), aim: (view, ev) => {
        const point = floor(view, ev);
        if (!point) return null;
        const placed = lay.chairAt(point, chair);
        if (placed) return show(view, placed, placed.pieces);
        view.preview(null);
        return refused(SEATS[chair].none);
      } };
    }
    return { drag: {}, put: ({ point, fine }) => edits.addItems(what, point, fine), aim: (view, ev) => {
      const point = floor(view, ev), all = point && furnish(lay, what, point, ev.altKey);
      return all && show(view, { ...together(all), point, fine: ev.altKey }, all.flatMap((p) => p.pieces));
    } };
  }
}
