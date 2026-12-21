// Moving things by hand, the same in the 3D view and on the plan: a press on a thing selects it, a drag moves it by
// the placing rules (edit.js) and shows where it would stand, a thing taken from the tray is put down where it is
// dropped. A view (viewer.js, plan.js) turns the pointer into a point of the room and draws the preview.
import { at, carry, dragged, local, refused, together, track } from "./edit.js";
import { el, mm } from "./dom.js";
import { SEATS, floorMove, furnish } from "./edits.js";

const LABEL_OVER = 0.05; // m the measures stand over the worktop, or under what hangs on the wall

// carriedPreview is what a view draws of a thing of the plan moved from where it stands to a frame (Layout.frameAt).
function carriedPreview(lay, ref, to, ok) {
  const from = lay.frameAt(ref), move = carry(from, to);
  return { ok, moves: [{ ref, from, to }], shapes: lay.shapesOf(ref).map((shape) => ({ ...shape, corners: shape.corners.map(move) })), labels: [] };
}

// movedTo is what a view draws of a unit of the plan going to a start on a line (stepping aside, a hood going with its
// hob), as it stands there, sunk in a recess there.
function movedTo(lay, ref, line, s0, unit) {
  return { ref: { type: "module", run: ref.run, index: ref.index }, from: lay.frameAt({ ...ref, type: "module" }), to: lay.frameOn(line, s0, lay.sunk(line, s0, unit).gap) };
}

// measured are the free stretches either side of something at a line, so far into the room.
const measured = (line, labels, t) => labels.map(({ s, length }) => ({ at: at(line, s, t), out: line.normal, text: String(mm(length)) }));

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

  // begin starts what a press (e) does by hand (go) and says whether it is taken: one at a time, and on the plan as
  // the page shows it. With a change not answered yet (a drop shown where the plan does not have it yet) it waits for
  // the answer, then goes when wait (a promise of why not: Session.run, settled) says it may; let go meanwhile it is a
  // click (follow, over), and nothing once Escape is pressed or what it is about is gone.
  begin(e, wait, go) {
    if (this.following) return false;
    this.following = true;
    if (!this.app.session.unanswered) {
      go();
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
      go();
    });
    return true;
  }

  // press follows a press on a thing of the plan in a view and says whether it takes it: not where nothing is moved
  // (app.js, still), nor while something else is followed (begin). The thing is taken where the plan has it once
  // what is asked is answered (its reference followed, Session.run), by the point it was pressed at.
  press(e, view, ref, point) {
    if (this.app.still(view)) return false;
    const width = ref.type === "width"; // the grip of a unit's width goes where its unit goes
    const wait = () => this.app.session.run({ refs: [width ? { ...ref, type: "module" } : ref], change: (spec, lay, now) => { ref = width ? { ...now, type: "width" } : now; } });
    return this.begin(e, wait, () => {
      if (ref.type === "module") this.unit(e, view, ref, point);
      else if (ref.type === "width") this.width(e, view, ref, point);
      else if (ref.type === "opening") this.opening(e, view, ref, point);
      else this.piece(e, view, ref, point);
    });
  }

  // follow follows a press that begin took to its end, the plan kept as it is meanwhile (Session.hold): click when it
  // was no drag, start once it is one, then move returns the placement for feedback. Drop asks for the change, clear
  // takes back what was shown. A press that ended while it waited (over) is a click when it was no drag, else nothing.
  follow(e, { click, start, move, drop, clear }) {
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
    const drag = { module, from: ref, grab: s - own.s0, behind: own.unit.front - t, taken: { key: line.key, t }, height: point.z ?? 0, line: lay.alone(ref.run) ? null : line };
    let placed = null;
    this.follow(e, {
      click: () => this.app.select(ref),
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
  // from it or runs along it, or meets it far past the room: View.onPlane) it keeps to its line.
  aim(view, lay, drag, ev) {
    const unit = lay.unit(drag.module), { clientX: x, clientY: y } = ev, over = view.planPoint(x, y, drag.height);
    const other = over && lay.target(over, unit, drag.from);
    let point = over, line = over ? other?.line ?? null : drag.line;
    if (!view.flat && line) {
      const gone = other && drag.line && other.away === 0 && other.line.key !== drag.line.key && lay.reached(drag.line, over, unit).away > 0;
      if (drag.line && !gone) line = drag.line;
      const t = line.key === drag.taken?.key ? drag.taken.t : lay.unitOn(drag.module, line).front - drag.behind;
      point = view.linePoint(x, y, line, t, drag.height);
    }
    if (!point) return null;
    const placed = lay.drag({ ...drag, point, line, free: !line, metresPerPixel: view.metresPerPixel(point, drag.height), fine: ev.altKey });
    drag.line = placed.line.wall < 0 && placed.line.run == null ? null : placed.line;
    view.preview(this.placedPreview(lay, placed, drag.from));
    return placed;
  }

  // placedPreview is what a view draws of a placement (Layout.place and its like): the unit at its new place, what
  // steps aside for it, the free stretches either side; each as it stands where it goes, sunk in a recess there.
  placedPreview(lay, { line, at: s, unit, ok, moves, labels }, from) {
    return {
      ok, ghost: !from, shapes: lay.unitShapes(line, s, unit), labels: measured(line, labels, lay.sunk(line, s, unit).front),
      labelZ: unit.floor ? lay.surfaceHeight(unit) + LABEL_OVER : unit.z0 - LABEL_OVER,
      moves: [...moves.map((m) => movedTo(lay, m, m.line, m.at, m.unit)), ...(from ? [movedTo(lay, from, line, s, unit)] : [])],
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
        view.preview({ ...preview, moves: preview.moves.slice(0, -1), labels: measured(line, [{ s: placed.at + width / 2, length: width }], placed.unit.front) });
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
      click: pick,
      start: pick,
      move: (ev) => {
        const now = view.planPoint(ev.clientX, ev.clientY, height);
        if (!now || !start) return placed;
        const delta = lay.stepped(start, now, ev.altKey);
        placed = floorMove(lay, ref, delta, { aim: { x: now.x - start.x, y: now.y - start.y }, magnet: lay.magnetAt(view.metresPerPixel(now, height), ev.altKey) });
        const { by } = placed, to = placed.seat ? lay.seatFrame(ref.item, placed.seat) : { ...own, x: own.x + by.x, y: own.y + by.y }, preview = carriedPreview(lay, ref, to, placed.ok);
        const hoods = ref.type === "run" ? (placed.moves || []).map((m) => movedTo(lay, m, m.line, m.at, m.unit)) : []; // going with an island's hobs
        view.preview({ ...preview, moves: [...preview.moves, ...hoods] });
        return placed; // short of a cell and of what it would meet, where it was, saying what stops it
      },
      drop: () => (placed && (placed.by.x || placed.by.y) ? this.land(view, placed, () => this.app.edits.shift(ref, placed.by)) : view.clearPreview()),
      clear: () => view.clearPreview(),
    });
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

  // ---- The tray ------------------------------------------------------------------------------------------------

  // take follows something new from the tray: what is {name, module} for a unit, {name, kind, model, table} for
  // furniture (edits.js, furnish), {name, chair} for a chair (chair: "dining", what it goes with) or a stool ("bar").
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
  offer(lay, { module, chair, ...what }) {
    const { edits } = this.app;
    if (module) {
      const { width, front, z0, z1 } = lay.unit(module), drag = { module, from: null, grab: width / 2, behind: front / 2, height: (z0 + z1) / 2, line: null };
      return { drag, aim: (view, ev) => this.aim(view, lay, drag, ev), put: (placed) => edits.drop(placed, null) };
    }
    // Furniture is put down by the pieces it is of, all of them.
    const show = (view, placed, pieces) => {
      view.preview({ ok: placed.ok, ghost: true, moves: [], shapes: pieces.flatMap((p) => lay.pieceShapes(p)), labels: [] });
      return placed;
    };
    const floor = (view, ev) => view.planPoint(ev.clientX, ev.clientY, 0);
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
