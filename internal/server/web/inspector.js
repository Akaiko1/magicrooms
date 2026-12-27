// The inspector: what is selected, its sizes, its place, its model and finish, what can be done with it. Its parts
// stay the same elements while the same thing is selected, whatever the plan does: what is being typed is kept.
import { $, ANGLE, check, choice, el, fieldNote, keyed, lengths, measure, mm, seg, svgIcon } from "./dom.js";
import { HANGS, IN_CORNER, SHOWN, keyOf, ownerIn, partOf, refsOf, soldIn, stays } from "./edit.js";
import { SEATS } from "./edits.js";
import { BAR_GLYPHS, CORNER_GLYPHS, PIECE_SHAPES, TABLE_GLYPHS, legGlyph } from "./glyphs.js";
import { fromCorner, openingFields } from "./openings.js";
import { acrossAt, acrossRange, angleAt, cornerAcross, cornerReach, cornerTo, cornerTurned, full, level, placeRange, reachRange, shownAngle, split, splitSpot, wallBy, wallLong } from "./outline.js";

const FREE = "It stands free: drag it, or move it with the arrow keys";
const PLACED = "It stands where you put it, lined up with no wall and no other unit: drag it, or move it with the arrow keys";
const PLACING = "Off the walls where you put it, lined up with nothing, its worktop no deeper than the unit: by a radiator or a window";
const SHAPE_NAMES = { rectangle: "With sides", oval: "Oval", round: "Round" };
const PIECE_NAMES = { rectangle: "Rectangular", oval: "Oval", round: "Round", quadrant: "Quadrant" };
const BAR_NAMES = { straight: "Straight", rounded: "Rounded", l: "L-shaped", arc: "Half-moon" };

const RAISES = " · <kbd>⇧</kbd><kbd>↑</kbd><kbd>↓</kbd> height"; // the keys of what hangs at a height of its own

// What can be done with most things; what it does to one is in the title.
const rotate = (title, off) => ({ label: "Rotate", title: `${title} (R)`, off, act: (edits, ref, blocked) => edits.turn(ref, blocked) });
const remove = (title = "Delete it") => ({ label: "Delete", title: `${title} (⌫)`, danger: true, act: (edits, ref) => edits.remove(ref) });
// addSeat is one more chair at a table or stool at a bar counter (SEATS: what each is called, by what it goes with).
const addSeat = ({ seat, at }) => ({ label: `Add a ${seat}`, title: `One more ${seat} where there is room at the ${at} (D)`, act: (edits, { item }) => edits.addChair(item) });

// named are models or kinds of unit as a choice has them (dom.js).
const named = (list) => list.map(({ id, name }) => ({ value: id, name }));

// section is a group of the inspector under a heading, which is its name too; heading(text) gives it another.
const section = (title, ...content) => {
  const caption = el("span", { className: "caption" }), node = el("div", { className: "row", role: "group" }, caption, ...content);
  node.heading = (text) => { caption.textContent = text; node.setAttribute("aria-label", text); };
  if (title != null) node.heading(title); // none for one its show heads
  return node;
};

export class Inspector {
  constructor(app) {
    this.app = app;
    this.box = $("inspector");
    this.box.addEventListener("input", () => { this.hideRefusal?.(); app.moves.reset(); }, true);
    this.box.addEventListener("keydown", (e) => { if (e.key === "Escape") app.moves.reset(); }, true);
  }

  // What is selected, as it is in the plan now: a part is made once for a thing, which may move in the plan since.
  get ref() { return this.app.selection; }
  get lay() { return this.app.session.layout; }
  get spec() { return this.app.session.spec; }
  get unit() { return this.lay.moduleAt(this.ref); }
  get item() { return this.spec.items[this.ref.item]; }
  get opening() { return this.spec.room.openings[this.ref.index]; }

  // show brings the inspector to the plan: a part ({name, make, show}) is kept while the same thing is selected.
  show() {
    const { ref } = this;
    this.box.hidden = !ref;
    const own = { module: () => this.unitParts(), item: () => this.itemParts(), chair: () => this.chairParts(), opening: () => this.openingParts(), wall: () => this.wallParts(), corner: () => this.cornerParts() };
    const parts = ref ? [this.head(), ...own[ref.type](), this.issues(), this.hints()] : [];
    keyed(this.box, parts.filter(Boolean).map(({ name, make, show }) => ({ key: `${this.app.pickId}:${name}`, make, show })));
  }

  // leave takes what is being typed here, as it is taken when its field is left.
  leave() { if (this.box.contains(document.activeElement)) document.activeElement.blur(); }

  // ask puts a change of what is selected in line, and says why when it is not made.
  ask(change) { return this.app.tell(change(this.app.edits, this.ref, this.app.moves.request())); }

  // ---- What every thing has ------------------------------------------------------------------------------------

  head() {
    return { name: "head", make: () => el("header", {}, el("div", {}, el("h3"), el("div", { className: "where" })),
      el("button", { type: "button", className: "icon", "aria-label": "Close", title: "Close (Esc)", textContent: "×", onclick: () => this.app.select(null) })),
    show: (node) => {
      node.querySelector("h3").textContent = this.app.edits.name(this.ref);
      node.querySelector(".where").textContent = this.where();
    } };
  }

  where() {
    const { ref, lay, spec } = this;
    if (ref.type === "opening") return `Wall ${lay.walls[this.opening.wall].name}`;
    if (ref.type === "wall") return `From ${this.cornersOf(ref.index).map((corner) => lay.name(corner).toLowerCase().replace(/\w+$/, (name) => name.toUpperCase())).join(" to ")}`;
    if (ref.type === "corner") return `Walls ${this.sidesOf(ref.index).map((i) => lay.walls[i].name).join(" and ")}${level(lay.outline, ref.index) ? " go straight on here" : " meet here"}`;
    if (ref.type === "chair") return `${ref.chair + 1} of ${lay.seats(ref.item).length} at the ${SEATS[this.item.kind].at}`;
    if (lay.small(ref)) {
      const { on, base } = lay.smalls.find((s) => s.item === ref.item);
      return on ? `On the ${this.topName({ ref: on, z: base }).toLowerCase()}` : "On nothing";
    }
    if (lay.thingOf(ref)) {
      const at = lay.atWall(ref.item);
      return at ? `${lay.hangs(ref) ? "On" : "At"} wall ${at.line.name}` : lay.furniture(this.item).stand === "flat" ? "On the floor" : "In the open";
    }
    if (ref.type === "item") {
      const called = SEATS[this.item.kind], { length } = called ? lay.seats(ref.item) : [];
      return length ? `${length} ${called.seat}${length === 1 ? "" : "s"}` : "";
    }
    const { wall, modules } = spec.runs[ref.run];
    if (wall >= 0) return `Wall ${lay.walls[wall].name}`;
    return lay.placedFreely(ref.run) ? "Placed freely" : lay.island(ref.run) ? `In an island of ${modules.length} units` : "Stands free";
  }

  // topName is a top a small appliance stands on (Layout.surfaces) as the inspector has it: what it is of and how high.
  topName({ ref, z }) { return `${this.lay.name(ref)}, ${mm(z)} mm up`; }

  // actions are the buttons of what can be done with the thing: {label, title, act(edits, ref, blocked), danger, off: why not};
  // others once there are others to it (a shower of another shape can be mirrored).
  actions(list, name = "actions") {
    return { name: `${name} ${list.map(({ label }) => label)}`, make: () => el("div", { className: "actions" }, list.map(({ label, act, danger }) => el("button", { type: "button", className: danger ? "danger" : "", textContent: label, onclick: () => this.ask(act) }))),
      show: (node) => list.forEach(({ title, off }, i) => Object.assign(node.children[i], { disabled: !!off, title: off || title })) };
  }

  // finish is the finishes of a thing's surfaces, each a button that opens the board: of this one, its own over the
  // room's, or of every one, the plan's (Finishes.scope, the same for every thing); and a way back to the room's finishes
  // for one that has its own.
  finish(surfaces) {
    const { finishes } = this.app, { scope } = finishes;
    return surfaces.length > 0 && { name: `finish ${surfaces} ${scope} ${keyOf(this.ref)}`, make: () => {
      const whose = seg({ label: "Whose finish", pick: (to) => { finishes.close(); finishes.scope = to; this.show(); }, options: [
        { value: "one", name: "This one", title: "Its own finish: the others stay as they are" },
        { value: "all", name: "All", title: "The room's finish, for every one: their own ones go" },
      ] });
      const chips = surfaces.map((surface) => finishes.chip(finishes.target(surface, this.ref), "finish-chip", ({ left, top }) => ({ before: left, y: top - 8 })));
      const plain = el("div", { className: "add-row" }, el("button", { type: "button", textContent: "Use the room's finishes", title: "Take its own finishes away", onclick: () => this.ask((edits, ref) => edits.plain(ref)) }));
      return Object.assign(el("div", { className: "row", role: "group", "aria-label": "Finish" }, el("div", { className: "finish-head" }, el("span", { className: "caption", textContent: "Finish" }), whose),
        el("div", { className: "finish-chips" }, chips), plain), { whose, plain });
    }, show: ({ whose, plain }) => {
      whose.show(scope);
      plain.hidden = scope !== "one" || !ownerIn(this.spec, keyOf(this.ref))?.finishes;
    } };
  }

  issues() {
    return { name: "issues", make: () => el("div", { className: "issues" }), show: (node) => {
      const own = this.app.session.result.analysis.checks.filter((check) => refsOf(check).some((ref) => partOf(ref, this.ref)));
      node.replaceChildren(...own.map(({ severity, message }) => el("p", { className: `issue ${severity}`, textContent: message })));
      node.hidden = !own.length;
    } };
  }

  hints() {
    const { grid, fine } = this.app.catalog.kitchen.edit, { ref, app } = this, ruled = ["wall", "corner"].includes(ref.type) && app.gridStep(), line = "<kbd>←</kbd><kbd>→</kbd>", floor = "<kbd>←</kbd><kbd>↑</kbd><kbd>→</kbd><kbd>↓</kbd>";
    const [text, arrows, more] = {
      module: () => (this.lay.kind(this.unit.kind).two_walls ? ["Drag it into another corner of the room", "", `<kbd>⇧</kbd>${line} width`]
        : [this.lay.placedFreely(ref.run) ? "Drag it over the floor" : this.lay.kind(this.unit.kind).floor ? "Drag it along the walls or onto the floor" : `Drag it along the walls${this.lay.kind(this.unit.kind).lowest && app.tab === "3d" ? ", up or down" : ""}`,
          this.lay.alone(ref.run) ? floor : line, ` · <kbd>⇧</kbd>${line} width${this.lay.kind(this.unit.kind).lowest ? RAISES : ""}`]),
      item: () => (this.lay.hangs(ref) ? [app.tab === "3d" ? "Drag it over the walls" : "Drag it along the walls", line, RAISES]
        : this.lay.thingOf(ref) ? [`Drag it over the floor${this.lay.furniture(this.item).back ? ", to a wall to stand it there" : ""}`, app.tab === "elevations" ? line : floor, ` · <kbd>⇧</kbd><kbd>R</kbd> turns it ${app.catalog.rules.turn}°`]
        : this.lay.small(ref) ? ["Drag it over the worktops, the tables and the shelves", app.tab === "elevations" ? line : floor, ""] : ["Drag it over the floor", floor, ""]),
      chair: () => [`Beside the ${SEATS[this.item.kind].at} it turns to face it`, floor, ""],
      opening: () => (this.lay.plate(this.opening) ? [app.tab === "3d" ? "Drag it over the walls" : "Drag it along its wall", line, RAISES] : ["Drag it along its wall", line, ""]),
      wall: () => [`${app.tab === "3d" ? "On the plan, drag" : "Drag"} it in or out of the room`, floor, ""],
      corner: () => [`${app.tab === "3d" ? "On the plan, drag" : "Drag"} it anywhere, with <kbd>⇧</kbd> along one of its walls`, floor, ""],
    }[ref.type]();
    return { name: "keys", make: () => el("p", { className: "keys" }), show: (node) => {
      const steps = arrows ? `${arrows} ${ruled ? `to the next line of the grid` : `${mm(grid)} mm`}, with <kbd>Alt</kbd> ${mm(fine)}${ruled ? " mm" : ""}` : ""; // none for what the keys do not move
      node.innerHTML = app.still()?.why || `${app.tab === "elevations" ? "" : `${text} · `}${steps}${more}`;
    } };
  }

  // ---- A unit --------------------------------------------------------------------------------------------------

  unitParts() {
    const { lay, unit, ref } = this, kind = lay.kind(unit.kind), island = lay.island(ref.run);
    return [
      this.actions([
        rotate(island ? "Turn the whole island a quarter" : "Turn it a quarter round its middle", stays(kind)),
        { label: "Duplicate", title: kind.shelf ? "Another over it (D)" : "Another beside it (D)", act: (edits, at) => edits.duplicate(at) },
        remove(),
      ]),
      this.unitSize(),
      this.unitPlace(),
      kind.corner && this.unitCorner(),
      this.unitKind(),
      this.finish(this.lay.surfacesOf(this.ref)),
      island && this.actions([{ label: "Delete the island", title: "Delete the island with all its units", danger: true, act: (edits, { run }) => edits.remove({ type: "run", run }) }], "island"),
    ];
  }

  // live is a measure shown in the view while it is typed (preview), why it is not taken said beside the page.
  live({ preview, ...field }) {
    return measure({ ...field, preview: (value) => { this.hideRefusal?.(); return preview(value); }, rejected: (why) => { this.hideRefusal = this.app.toast(why); } });
  }

  // A size previews and commits the same change, including both axes of a diameter.
  sizeField(note, label, key, range, title = "", change = (value) => ({ [key]: value })) {
    const { app } = this;
    return this.live({ label, name: key, title, note, range, preview: (value) => app.hands.size(app.sizeView(), this.ref, change(value)), commit: (value) => app.edits.size(this.ref, change(value)) });
  }

  // unitSize is a unit's width, depth and height, any within its limits, and the widths it comes in.
  unitSize() {
    const limits = () => this.lay.limits(this.unit);
    return { name: "size", make: () => {
      const note = fieldNote(this.app.toast), size = (label, key, title) => this.sizeField(note, label, key, () => limits()[key] || [0, 0], title);
      const node = section("Size"), picks = el("div", { className: "widths", role: "group", "aria-label": "Widths it comes in" });
      node.fields = { width: size("Width", "width"), depth: size("Depth", "depth"), height: size("Height", "height",
        () => this.lay.kind(this.unit.kind).row === "base" ? "Includes the worktop. Changing the height places this unit freely." : "") };
      node.picks = picks;
      node.append(el("div", { className: "three" }, Object.values(node.fields)), note, picks);
      return node;
    }, show: ({ fields, picks }) => {
      const { lay, unit } = this, { kind, gap, front, z0, z1 } = lay.placedAt(this.ref).unit, widths = lay.widths(unit);
      fields.width.show(unit.width);
      fields.depth.show(front - gap, kind.rail ? "Set by the catalog" : "");
      const own = kind.shelf ? "Its board and the room kept over it for what stands on it, set" : "Set";
      fields.height.show(z1 - z0, limits().height ? "" : `${own} by ${kind.height_by}`);
      picks.hidden = widths.length < 2;
      keyed(picks, widths.map((width) => ({ key: mm(width), make: () => el("button", { type: "button", textContent: mm(width), title: `${mm(width)} mm wide`, onclick: () => this.ask((edits, ref, blocked) => edits.unit(ref, (module) => ({ ...module, width }), blocked)) }),
        show: (button) => button.setAttribute("aria-pressed", String(Math.abs(width - unit.width) < SHOWN)) })));
    } };
  }

  // unitPlace is where a unit stands: at its wall, how far from the corner the plan measures from and how far off the
  // wall; for one that may hang at a height of its own (an open shelf, a rail), how far its top is from the ceiling;
  // for one of the floor, whether it is placed freely (Layout.detach), which the box says when nothing else can.
  unitPlace() {
    const line = () => this.lay.lineOf(this.ref.run), limits = () => this.lay.limits(this.unit, line()), ceiling = () => this.spec.room.height;
    return { name: "place", make: () => {
      const note = fieldNote(this.app.toast), node = section(null);
      node.fields = [
        measure({ label: () => fromCorner(this.lay).label, name: "at", title: () => fromCorner(this.lay).title, note,
          range: () => this.lay.nearLimits(line(), this.lay.startLimits(line(), this.unit.width, this.ref), this.unit.width), commit: (value) => this.app.edits.unitAt(this.ref, value, this.app.moves.request()) }),
        measure({ label: "Off the wall", name: "gap", title: "Between its back and the wall: for a radiator, a pipe or a socket behind it", note,
          range: () => limits().gap || [0, 0], commit: (gap) => this.app.edits.unitOff(this.ref, gap, this.app.moves.request()) }),
      ];
      // From the ceiling to its top (a shelf's board's), as far as it may hang: from its top at the ceiling to as low as it may.
      const top = (bottom) => this.lay.topOf(this.lay.kind(this.unit.kind), bottom);
      node.high = measure({ label: "From the ceiling", name: "bottom", title: "From the ceiling down to its top: a shelf's board, a rail's tube", note,
        range: () => { const [low, high] = limits().bottom; return [ceiling() - top(high), ceiling() - top(low)]; },
        commit: (value) => this.app.edits.unit(this.ref, (module, lay) => lay.hungFrom(module, ceiling() - value - lay.topOf(lay.kind(module.kind), 0)), this.app.moves.request()) });
      node.row = el("div", { className: "two" }, node.high);
      node.wall = el("div", { className: "two" }, node.fields);
      node.loose = check({ label: "Placed freely", title: PLACING, pick: (on) => this.ask((edits, ref, blocked) => edits.free(ref, on, blocked)) });
      node.free = el("p", { className: "hint" });
      node.append(node.wall, node.row, node.loose, node.free, note);
      return node;
    }, show: (node) => {
      const { fields: [at, gap], high, row, wall, loose, free } = node, { lay, ref } = this, { kind } = lay.placedAt(ref).unit, walled = line().wall >= 0;
      node.heading(walled ? "At the wall" : "On the floor");
      wall.hidden = !walled;
      // Hidden, as they do not apply, fields keep nothing typed or refused in them for when they apply again.
      if (walled) {
        at.show(lay.near(line(), this.unit.at, this.unit.at + this.unit.width), kind.two_walls ? IN_CORNER : "");
        gap.show(this.unit.gap || 0, kind.two_walls ? IN_CORNER : "");
      } else for (const field of [at, gap]) field.reset();
      loose.show(lay.placedFreely(ref.run), stays(kind));
      free.hidden = walled;
      free.textContent = lay.placedFreely(ref.run) ? PLACED : FREE;
      row.hidden = !limits().bottom;
      if (!row.hidden) high.show(ceiling() - lay.topOf(kind, lay.placedAt(ref).unit.z0));
      else high.reset();
    } };
  }

  // unitCorner is the shape of a corner unit (catalog.CornerShape), the others its row comes in to choose from: each
  // drawn on the plan, its name the form's.
  unitCorner() {
    const { lay, app } = this, { row } = lay.kind(this.unit.kind), kinds = app.served.corners.flatMap(({ shape, name }) => {
      const kind = app.catalog.modules.find((m) => m.row === row && m.corner === shape);
      return kind ? [{ value: kind.id, name, icon: [svgIcon(CORNER_GLYPHS[shape], "0 0 24 18"), name], title: kind.name }] : [];
    });
    return kinds.length > 1 && { name: `corner ${row}`, make: () => {
      const shapes = seg({ label: "Corner", className: "wide shapes-seg", options: kinds, pick: (id) => this.ask((edits, ref, blocked) => edits.unit(ref, (module, lay) => lay.ofKind(module, id), blocked)) });
      return Object.assign(section(shapes.label, shapes), { shapes });
    }, show: ({ shapes }) => shapes.show(this.unit.kind) };
  }

  // unitKind is what the unit is, another of its row to put in its place, and the model of what it holds.
  unitKind() {
    return { name: "kind", make: () => {
      const model = choice({ label: "Model", pick: (id) => this.ask((edits, ref, blocked) => edits.unit(ref, (module, lay) => lay.withModel(module, id), blocked)) });
      const kind = choice({ label: "Unit", pick: (id) => this.ask((edits, ref, blocked) => edits.unit(ref, (module, lay) => lay.ofKind(module, id), blocked)) });
      return Object.assign(section(null, el("div", { className: "stack" }, kind, model)), { model, kind });
    }, show: (node) => {
      const { lay, unit } = this, { holds, models, row } = lay.kind(unit.kind), kinds = this.app.catalog.modules.filter((m) => m.row === row);
      node.heading(holds ? "Kind and model" : "Kind");
      node.model.hidden = !holds;
      if (holds) node.model.show(named(models.map((id) => lay.option(holds, id))), lay.modelOf(unit));
      node.model.disabled = models?.length < 2;
      node.kind.show(named(kinds), unit.kind);
      node.kind.disabled = kinds.length < 2;
    } };
  }

  // ---- Furniture -----------------------------------------------------------------------------------------------

  itemParts() {
    const { item } = this, bench = item.kind === "bench", { table } = this.app.catalog.kitchen.bench, { shape } = this.lay.furniture(item);
    if (item.kind === "small") {
      return [
        this.actions([rotate("Turn it a quarter round its middle"), { label: "Duplicate", title: "Another where there is room, on the same top first (D)", act: (edits, at) => edits.duplicate(at) }, remove()]),
        this.itemSize("small"),
        this.standsOn(),
        this.itemModel(),
      ];
    }
    if (item.kind === "piece") return this.thingParts();
    if (item.kind === "bar") {
      return [
        this.actions([rotate("Turn it with its stools a quarter"), addSeat(SEATS.bar), remove("Delete it with its stools")]),
        this.itemShape(this.app.served.bars, BAR_NAMES, BAR_GLYPHS),
        this.counterSize(shape),
        this.counterLegs(),
        this.itemModel(),
        this.finish(this.lay.surfacesOf(this.ref)),
      ];
    }
    return [
      this.actions([
        rotate(bench ? "Turn it a quarter" : "Turn it with its chairs a quarter"),
        bench ? { label: "Add its table", title: `${this.lay.option("dining", table).name}, in the bench's corner`, act: (edits, at, blocked) => edits.tableTo(at, table, blocked) }
          : addSeat(SEATS.dining),
        remove(bench ? undefined : "Delete it with its chairs"),
      ]),
      !bench && this.itemShape(this.app.served.tables, SHAPE_NAMES, TABLE_GLYPHS),
      this.itemSize(bench ? "bench" : shape === "round" ? "round" : "table"),
      this.itemModel(),
      this.finish(this.lay.surfacesOf(this.ref)),
    ];
  }

  // itemShape is the shape of a table or a bar counter, the others it comes in to choose from (served: {shape, name}),
  // each drawn as the plan draws it (glyphs) and called by its short name (names).
  itemShape(served, names, glyphs) {
    return { name: `shape ${served.map(({ shape }) => shape)}`, make: () => {
      const shapes = seg({ label: "Shape", className: "wide shapes-seg", options: served.map(({ shape: value, name }) => ({ value, name: names[value], title: name, icon: [svgIcon(glyphs[value], "0 0 24 18"), names[value]] })),
        pick: (shape) => this.ask((edits, ref, blocked) => edits.size(ref, (lay, { item }) => lay.reshaped(item, shape), blocked)) });
      return Object.assign(section(shapes.label, shapes), { shapes });
    }, show: ({ shapes }) => shapes.show(this.lay.furniture(this.item).shape) };
  }

  // counterSize is a bar counter's length (a half-moon one's width across its back), depth and height, and an L-shaped
  // one's other arm, each within the catalog's sizes and what its shape leaves (Layout.furniture): no deeper than it is
  // long, a half-moon one than half its width, the other arm no shorter than it is deep.
  counterSize(shape) {
    const limits = () => this.app.catalog.kitchen.sizes.bar, now = () => this.lay.furniture(this.item);
    const ranges = {
      width: () => limits().width,
      depth: () => [limits().depth[0], Math.min(limits().depth[1], shape === "arc" ? now().width / 2 : now().width)],
      height: () => limits().height,
      side: () => [Math.max(limits().width[0], now().depth), limits().width[1]],
    };
    return { name: `size bar ${shape}`, make: () => {
      const note = fieldNote(this.app.toast), node = section("Size");
      const field = (label, key, title) => this.sizeField(note, label, key, ranges[key], title);
      node.fields = {
        width: shape === "arc" ? field("Width", "width", "Across its straight back") : field("Length", "width"),
        depth: field("Depth", "depth", shape === "arc" ? "Of its top, from its round edge in" : "Of its top"),
        height: field("Height", "height", "From the floor to its top"),
        ...(shape === "l" ? { side: field("Other arm", "side", "The arm at its right end, from its back to the arm's end") } : {}),
      };
      const { side, ...three } = node.fields;
      node.append(el("div", { className: "three" }, Object.values(three)), ...(side ? [el("div", { className: "two" }, side)] : []), note);
      return node;
    }, show: ({ fields }) => { const size = now(); for (const [key, field] of Object.entries(fields)) field.show(size[key]); } };
  }

  // counterLegs are what a bar counter stands on: the kind of its legs (kitchen.yaml, bar.legs), each drawn from its
  // front, and how many, from none (held by brackets at a wall, or resting on units) up; a count or a kind whose legs
  // would stand in one another is not offered (Layout.legsApart).
  counterLegs() {
    const { legs: kinds, most_legs: most } = this.app.catalog.kitchen.bar, counts = Array.from({ length: most + 1 }, (_, n) => n);
    return { name: "legs", make: () => {
      const kind = seg({ label: "Legs", className: "wide shapes-seg", options: kinds.map((leg) => ({ value: leg.id, name: leg.name, icon: [svgIcon(legGlyph(leg), "0 0 24 18"), leg.name] })),
        pick: (leg) => this.ask((edits, ref, blocked) => edits.size(ref, { leg }, blocked)) });
      const count = seg({ label: "How many legs", className: "wide", options: counts.map((n) => ({ value: n, name: String(n), title: n ? `${n} ${n === 1 ? "leg" : "legs"}` : "No legs: held by brackets at a wall, or resting on units" })),
        pick: (legs) => this.ask((edits, ref, blocked) => edits.size(ref, { legs }, blocked)) });
      return Object.assign(section(kind.label, kind, count), { kind, count });
    }, show: ({ kind, count }) => {
      const { legs, leg } = this.lay.furniture(this.item), apart = (n, id) => this.lay.legsApart(this.item, n, id);
      kind.show(leg, Object.fromEntries(kinds.filter((k) => !apart(legs, k.id)).map((k) => [k.id, `${legs} legs of this kind would stand in one another: give it fewer first`])));
      count.show(legs, Object.fromEntries(counts.filter((n) => !apart(n, leg)).map((n) => [n, `${n} legs would stand in one another under it`])));
    } };
  }

  // standsOn is which of the tops over one another a small appliance stands on, where there is more than one with room for
  // it: a worktop, the shelf over it, a counter over a unit.
  standsOn() {
    return { name: "stands on", make: () => {
      const top = choice({ label: "Stands on", pick: (z) => this.ask((edits, ref, blocked) => edits.stand(ref, { level: Number(z) }, blocked)) });
      return Object.assign(section(top.label, top), { top });
    }, show: (node) => {
      const levels = this.lay.levels(this.ref.item), own = this.lay.smalls.find((s) => s.item === this.ref.item);
      node.hidden = levels.length < 2;
      if (!node.hidden) node.top.show(levels.map((top) => ({ value: String(top.z), name: this.topName(top) })), String(own.base));
    } };
  }

  // itemSize is a table's or a bench's width and depth (the height is its model's), one size for a round table; a small
  // appliance's height too.
  itemSize(of) {
    const limits = () => this.app.catalog.kitchen.sizes[of === "round" ? "table" : of], round = of === "round";
    const both = ([a, b], [c, d]) => [Math.max(a, c), Math.min(b, d)];
    return { name: `size ${of}`, make: () => {
      const note = fieldNote(this.app.toast), size = (label, key, title) => this.sizeField(note, label, key,
        () => round ? both(limits().width, limits().depth) : limits()[key], title, round ? (value) => ({ width: value, depth: value }) : undefined);
      const node = section("Size");
      node.fields = round ? [size("Diameter", "width")] : of === "bench" ? [size("One side", "width", "Seen from its corner, the one to the right"), size("Other side", "depth", "Seen from its corner, the one to the left")] : [size("Width", "width"), size("Depth", "depth"), ...(of === "small" ? [size("Height", "height")] : [])];
      node.append(el("div", { className: of === "small" ? "three" : "two" }, node.fields), note);
      return node;
    }, show: ({ fields: [width, depth, height] }) => {
      const size = this.lay.furniture(this.item);
      width.show(size.width);
      depth?.show(size.depth);
      height?.show(size.height);
    } };
  }

  // itemModel is the model of a piece of furniture, the others the room offers (models) to put in its place.
  itemModel(label = "Model", models = () => this.lay.offered(this.item.kind, this.item.model)) {
    return { name: "model", make: () => {
      const model = choice({ label, pick: (id) => this.ask((edits, ref, blocked) => edits.itemModel(ref, id, blocked)) });
      return Object.assign(section(model.label, model), { model });
    }, show: ({ model }) => model.show(named(models()), this.item.model) };
  }

  // ---- A thing of furniture.yaml -------------------------------------------------------------------------------

  thingParts() {
    const { lay, item, ref } = this, made = lay.furniture(item), hangs = lay.hangs(ref), { turn } = this.app.catalog.rules, off = hangs ? HANGS : "";
    // What can stand in its place: the things of its group that stand as it does, those the room offers and its own.
    const others = lay.offered("piece", item.model).filter((o) => o.id === item.model || o.group === made.group && o.stand === made.stand);
    return [
      this.actions([
        rotate("Turn it a quarter round its middle", off),
        { label: `${turn}°`, title: `Turn it ${turn}° round its middle (⇧R)`, off, act: (edits, at, blocked) => edits.turn(at, blocked, turn) },
        ...(["l", "quadrant"].includes(made.shape) ? [{ label: "Mirror", title: made.shape === "l" ? "Its other arm at the other end" : "Its round corner on the other side", act: (edits, at, blocked) => edits.mirror(at, blocked) }] : []),
        { label: "Duplicate", title: "Another of it, where there is room (D)", act: (edits, at) => edits.duplicate(at) },
        remove(),
      ]),
      made.shapes?.length > 1 && this.itemShape(made.shapes.map((shape) => ({ shape, name: PIECE_NAMES[shape] })), PIECE_NAMES, PIECE_SHAPES),
      this.thingSize(made),
      this.thingPlace(hangs),
      others.length > 1 && this.itemModel("Kind", () => others),
      this.finish(lay.surfacesOf(ref)),
    ];
  }

  // thingSize are the sizes of a thing that can be changed, each within its own limits (furniture.yaml), one across for a
  // round one, and those it is sold in.
  thingSize({ limits = {}, shape, stand, sizes = [] }) {
    const now = () => this.lay.furniture(this.item), hangs = stand === "wall", round = shape === "round", across = hangs ? "height" : "depth", of = (key) => () => this.lay.furniture(this.item).limits[key];
    const both = () => { const { limits: { width, [across]: other = width } } = now(); return [Math.max(width[0], other[0]), Math.min(width[1], other[1])]; };
    const keys = ["width", "depth", "height", "side"].filter((key) => limits[key] && !(round && key === across));
    const called = { width: round ? "Diameter" : "Width", depth: "Depth", height: "Height", side: "Other arm" }, titles = { side: "Its second arm, from its back to the arm's end" };
    const picks = round ? [] : soldIn({ sizes, limits });
    const same = (a, b) => Object.entries(a).every(([key, value]) => Math.abs(value - b[key]) < SHOWN);
    return keys.length > 0 && { name: `size ${this.item.model} ${shape}`, make: () => {
      const note = fieldNote(this.app.toast), node = section("Size");
      node.fields = Object.fromEntries(keys.map((key) => [key, round && key === "width" ? this.sizeField(note, called.width, key, both, "", (value) => ({ width: value, [across]: value }))
        : this.sizeField(note, called[key], key, of(key), titles[key])]));
      node.picks = el("div", { className: "widths", role: "group", "aria-label": "Sizes it is sold in" }, picks.map((size) => {
        const text = `${mm(size.width)}×${mm(hangs && size.height ? size.height : size.depth)}`;
        return Object.assign(el("button", { type: "button", textContent: text, title: `${Object.values(size).map(mm).join(" × ")} mm`, onclick: () => this.ask((edits, ref, blocked) => edits.size(ref, size, blocked)) }), { size });
      }));
      const { side, ...three } = node.fields;
      node.append(el("div", { className: keys.length === 2 ? "two" : "three" }, Object.values(three)), ...(side ? [el("div", { className: "two" }, side)] : []), note, node.picks);
      return node;
    }, show: ({ fields, picks: { children } }) => {
      const made = now();
      for (const [key, field] of Object.entries(fields)) field.show(made[key]);
      for (const button of children) button.setAttribute("aria-pressed", String(same(button.size, made)));
    } };
  }

  // thingPlace is where a thing is at its wall: how far from the corner the plan measures from, and how far off the wall or,
  // for one that hangs, how high its bottom is. One in the open has no wall to say it by.
  thingPlace(hangs) {
    const at = () => this.lay.atWall(this.ref.item), made = () => this.lay.furniture(this.item);
    const put = (to) => this.app.edits.wallTo(this.ref, to, this.app.moves.request());
    return { name: "place", make: () => {
      const note = fieldNote(this.app.toast), node = section("At the wall");
      node.along = measure({ label: () => fromCorner(this.lay).label, name: "at", title: () => fromCorner(this.lay).title, note,
        range: () => { const now = at(); return now ? this.lay.nearLimits(now.line, this.lay.startLimits(now.line, now.width), now.width) : [0, 0]; },
        commit: (value) => { const { line, width } = at(); return put({ s: this.lay.startAt(line, value, width) }); } });
      node.off = hangs ? measure({ label: "From the floor", name: "level", title: "From the floor up to its bottom", note, range: () => this.lay.hangsAt(made()), commit: (level) => put({ level }) })
        : measure({ label: "Off the wall", name: "gap", title: "Between its back and the wall: for a radiator or a pipe behind it", note, range: () => [0, this.app.catalog.rules.to_wall], commit: (gap) => put({ gap }) });
      node.append(el("div", { className: "two" }, node.along, node.off), note);
      return node;
    }, show: (node) => {
      const now = at();
      node.hidden = !now;
      if (!now) return [node.along, node.off].forEach((field) => field.reset());
      node.along.show(this.lay.near(now.line, now.s, now.s + now.width));
      node.off.show(hangs ? made().level : now.gap);
    } };
  }

  chairParts() { return [this.actions([rotate("Turn it a quarter"), addSeat(SEATS[this.item.kind]), remove()])]; }

  // ---- The room's walls and corners ------------------------------------------------------------------------------

  // cornersOf are the corners a wall is between, sidesOf the walls a corner is of.
  cornersOf(index) { return [index, (index + 1) % this.lay.outline.length].map((i) => ({ type: "corner", index: i })); }
  sidesOf(index) { const { length } = this.lay.outline; return [(index + length - 1) % length, index]; }

  // outlineField is a length or an angle (unit) of the room's outline: range(outline, index) is what it may be, how(outline,
  // index, value) the outline with it (outline.js).
  outlineField(note, label, name, title, range, how, unit) {
    const { app } = this, change = (value) => (lay, { index }) => how(lay.outline, index, value);
    return this.live({ label, name, title, note, unit, range: () => range(this.lay.outline, this.ref.index),
      preview: (value) => app.hands.reshape(app.sizeView(), this.ref, change(value)), commit: (value) => app.edits.reshape(this.ref, change(value)) });
  }

  // wallParts are a wall's length and how far to move it, corners to put on it, one or several at once, and the two it is
  // between, to go on to.
  wallParts() {
    const { app } = this, { wall, longest, across } = this.lay.free;
    const placed = (distances) => (lay, { index }) => split(lay, index, lay.placesAt(index, distances));
    return [
      { name: "length", make: () => {
        const note = fieldNote(app.toast), length = this.outlineField(note, "Length", "length", "The wall after it goes along as it is turned, the corners keep their angles", () => [wall, longest], wallLong);
        const into = this.outlineField(note, "Move into the room", "into", "How far the whole wall goes into the room, less than 0 out of it. The walls beside it grow or shrink; one in line with it stays, with a short wall between them", () => [-across, across], wallBy);
        return Object.assign(section("Length and place", el("div", { className: "two" }, length, into), note), { length, into });
      }, show: ({ length, into }) => { length.show(this.lay.walls[this.ref.index].length); into.show(0); } },
      { name: "corners on it", make: () => {
        const note = fieldNote(app.toast), places = lengths({ label: () => fromCorner(this.lay).label, title: () => `From the wall's ${this.lay.corner} corner, as seen from the room, to the new corner: one distance, or several at once`, name: "places", button: "Add", note,
          preview: (distances) => app.hands.reshape(app.sizeView(), this.ref, placed(distances)), commit: (distances) => this.addCorners(distances) });
        return Object.assign(section("New corners", places, note, el("p", { className: "hint", textContent: "One or several at once: 1200, 2000. Two make a piece of the wall to move in or out." })), { places });
      }, show: ({ places }) => {
        const { lay, ref: { index } } = this, line = lay.walls[index], middle = splitSpot(lay, index, line.length / 2);
        places.show(middle === null ? "" : String(mm(lay.near(line, middle, middle))), full(lay) || (middle === null ? "What is in this wall and at it takes all of it" : ""));
      } },
      { name: "corners", make: () => {
        const buttons = [0, 1].map((end) => el("button", { type: "button", onclick: () => this.app.select(this.cornersOf(this.ref.index)[end]) }));
        return Object.assign(section("Its corners", el("div", { className: "add-row" }, buttons)), { buttons });
      }, show: ({ buttons }) => this.cornersOf(this.ref.index).forEach((corner, end) => {
        const name = this.lay.name(corner);
        Object.assign(buttons[end], { textContent: `${name.split(" ")[1]} ${shownAngle(this.lay.outline, corner.index)}°`, title: `${name}: its angle and how far it is from the others` });
      }) },
    ];
  }

  // addCorners puts corners on the wall selected at distances from the corner the plan measures from, none: one in its middle.
  // Of several the piece between the first two is selected then, and how far it goes into the room is what is typed next.
  async addCorners(distances) {
    const { edits, moves } = this.app, why = await (distances.length ? edits.splitAt(this.ref, distances, moves.request()) : edits.split(this.ref));
    if (!why && distances.length > 1) this.box.querySelector('[name="into"]')?.select();
    return why;
  }

  // cornerParts are a corner's angle, the lengths of its two walls and how far apart their other ends are: what a tape
  // measures of a corner that is not square; then where it is from the plan's zero. A length or a place moves this corner
  // alone.
  cornerParts() {
    const { lay } = this, { corners: [fewest], angle, longest } = lay.free, own = [0, longest];
    const within = (range) => (outline, k) => { const [lo, hi] = range(outline, k); return [Math.max(lo, own[0]), Math.min(hi, own[1])]; };
    return [
      this.actions([{ ...remove("Delete it: the walls either side of it become one"), off: lay.outline.length > fewest ? "" : `A room has ${fewest} corners at least` }]),
      { name: "corner", make: () => {
        const note = fieldNote(this.app.toast), only = "This corner alone moves";
        const node = section("Angle and lengths"), reach = [-1, 1].map((side, i) => this.outlineField(note, () => this.lay.name({ type: "wall", index: this.sidesOf(this.ref.index)[i] }), i ? "after" : "before", only,
          within((outline, k) => reachRange(outline, k, side)), (outline, k, value) => cornerReach(outline, k, side, value)));
        node.angle = this.outlineField(note, "Angle", "angle", "Inside the room. The wall that starts here turns, as long as it is", () => [angle, 360 - angle], cornerTurned, ANGLE);
        node.across = this.outlineField(note, "Across", "across", "Between the far ends of its two walls, the diagonal a tape measures of a corner out of square. The wall that starts here turns", within(acrossRange), cornerAcross);
        node.reach = reach;
        node.append(el("div", { className: "two" }, node.angle, node.across), el("div", { className: "two" }, reach), note);
        return node;
      }, show: (node) => {
        const { lay: { outline, walls }, ref: { index } } = this;
        node.angle.show(angleAt(outline, index));
        node.across.show(acrossAt(outline, index));
        this.sidesOf(index).forEach((wall, i) => node.reach[i].show(walls[wall].length));
      } },
      { name: "place", make: () => {
        const note = fieldNote(this.app.toast), { free } = this.lay, fields = Object.entries({ x: "X, to the right", y: "Y, up" }).map(([axis, label]) => this.outlineField(note, label, axis, "From the plan's zero, where the two arrows on the plan start. This corner alone moves",
          (outline, k) => placeRange(outline, k, axis, free), (outline, k, value) => cornerTo(outline, k, { ...outline[k], [axis]: value })));
        return Object.assign(section("Place on the plan", el("div", { className: "two" }, fields), note), { fields });
      }, show: ({ fields: [x, y] }) => { const at = this.lay.outline[this.ref.index]; x.show(at.x); y.show(at.y); } },
    ];
  }

  // ---- What stands in a wall -----------------------------------------------------------------------------------

  openingParts() {
    const { kind } = this.opening;
    return [this.actions([remove()]), { name: "opening", make: () => {
      // Where it is in its wall, along it and up from the floor, apart from how large it is.
      const fields = openingFields(this.app, kind, () => this.ref), { offset, sill, ...sizes } = fields.sizes;
      const form = fields.form && section(fields.form.label, fields.form), leads = fields.form?.leads; // a frame's comes first: its size goes by it
      const node = el("div", {}, leads && form, section("Size", el("div", { className: "three" }, Object.values(sizes)), fields.note), section("At the wall", el("div", { className: sill ? "three" : "two" }, fields.wall, offset, sill)), !leads && form);
      return Object.assign(node, { fields });
    }, show: ({ fields }) => fields.show(this.opening) }];
  }
}
