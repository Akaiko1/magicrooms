// The inspector: what is selected, its sizes, its place, its model and finish, what can be done with it. Its parts
// stay the same elements while the same thing is selected, whatever the plan does: what is being typed is kept.
import { $, check, choice, el, fieldNote, keyed, measure, mm, seg, svgIcon } from "./dom.js";
import { IN_CORNER, SHOWN, keyOf, ownerIn, partOf, refsOf, stays } from "./edit.js";
import { SEATS } from "./edits.js";
import { BAR_GLYPHS, CORNER_GLYPHS, TABLE_GLYPHS, legGlyph } from "./glyphs.js";
import { fromCorner, openingFields } from "./openings.js";

const FREE = "It stands free: drag it, or move it with the arrow keys";
const PLACED = "It stands where you put it, lined up with no wall and no other unit: drag it, or move it with the arrow keys";
const PLACING = "Off the walls where you put it, lined up with nothing, its worktop no deeper than the unit: by a radiator or a window";
const SHAPE_NAMES = { rectangle: "With sides", oval: "Oval", round: "Round" };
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
    const own = { module: () => this.unitParts(), item: () => this.itemParts(), chair: () => this.chairParts(), opening: () => this.openingParts() };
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
    if (ref.type === "chair") return `${ref.chair + 1} of ${lay.seats(ref.item).length} at the ${SEATS[this.item.kind].at}`;
    if (lay.small(ref)) {
      const { on, base } = lay.smalls.find((s) => s.item === ref.item);
      return on ? `On the ${this.topName({ ref: on, z: base }).toLowerCase()}` : "On nothing";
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

  // actions are the buttons of what can be done with the thing: {label, title, act(edits, ref, blocked), danger, off: why not}.
  actions(list, name = "actions") {
    return { name, make: () => el("div", { className: "actions" }, list.map(({ label, act, danger }) => el("button", { type: "button", className: danger ? "danger" : "", textContent: label, onclick: () => this.ask(act) }))),
      show: (node) => list.forEach(({ title, off }, i) => Object.assign(node.children[i], { disabled: !!off, title: off || title })) };
  }

  // finish is the finishes of a thing's surfaces, each a button that opens the board: of this one, its own over the
  // kitchen's, or of every one, the plan's (Finishes.scope, the same for every thing); and a way back to the kitchen's
  // finishes for one that has its own.
  finish(surfaces) {
    const { finishes } = this.app, { scope } = finishes;
    return surfaces.length > 0 && { name: `finish ${surfaces} ${scope} ${keyOf(this.ref)}`, make: () => {
      const whose = seg({ label: "Whose finish", pick: (to) => { finishes.close(); finishes.scope = to; this.show(); }, options: [
        { value: "one", name: "This one", title: "Its own finish: the others stay as they are" },
        { value: "all", name: "All", title: "The kitchen's finish, for every one: their own ones go" },
      ] });
      const chips = surfaces.map((surface) => finishes.chip(finishes.target(surface, this.ref), "finish-chip", ({ left, top }) => ({ before: left, y: top - 8 })));
      const plain = el("div", { className: "add-row" }, el("button", { type: "button", textContent: "Use the kitchen's finishes", title: "Take its own finishes away", onclick: () => this.ask((edits, ref) => edits.plain(ref)) }));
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
    const { grid, fine } = this.app.catalog.kitchen.edit, { ref, app } = this, line = "<kbd>←</kbd><kbd>→</kbd>", floor = "<kbd>←</kbd><kbd>↑</kbd><kbd>→</kbd><kbd>↓</kbd>";
    const [text, arrows, more] = {
      module: () => (this.lay.kind(this.unit.kind).two_walls ? ["Drag it into another corner of the room", "", `<kbd>⇧</kbd>${line} width`]
        : [this.lay.placedFreely(ref.run) ? "Drag it over the floor" : this.lay.kind(this.unit.kind).floor ? "Drag it along the walls or onto the floor" : `Drag it along the walls${this.lay.kind(this.unit.kind).lowest && app.tab === "3d" ? ", up or down" : ""}`,
          this.lay.alone(ref.run) ? floor : line, ` · <kbd>⇧</kbd>${line} width${this.lay.kind(this.unit.kind).lowest ? RAISES : ""}`]),
      item: () => (this.lay.small(ref) ? ["Drag it over the worktops, the tables and the shelves", app.tab === "elevations" ? line : floor, ""] : ["Drag it over the floor", floor, ""]),
      chair: () => [`Beside the ${SEATS[this.item.kind].at} it turns to face it`, floor, ""],
      opening: () => (this.lay.plate(this.opening) ? [app.tab === "3d" ? "Drag it over the walls" : "Drag it along its wall", line, RAISES] : ["Drag it along its wall", line, ""]),
    }[ref.type]();
    return { name: "keys", make: () => el("p", { className: "keys" }), show: (node) => {
      const steps = arrows ? `${arrows} ${mm(grid)} mm, with <kbd>Alt</kbd> ${mm(fine)}` : ""; // none for what the keys do not move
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

  // A size previews and commits the same change, including both axes of a diameter.
  sizeField(note, label, key, range, title = "", change = (value) => ({ [key]: value })) {
    const { app } = this;
    return measure({ label, name: key, title, note, range,
      preview: (value) => { this.hideRefusal?.(); return app.hands.size(app.sizeView(), this.ref, change(value)); },
      commit: (value) => app.edits.size(this.ref, change(value)),
      rejected: (why) => { this.hideRefusal = app.toast(why); } });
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
    return { name: "shape", make: () => {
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

  itemModel() {
    return { name: "model", make: () => {
      const model = choice({ label: "Model", pick: (id) => this.ask((edits, ref, blocked) => edits.itemModel(ref, id, blocked)) });
      return Object.assign(section(model.label, model), { model });
    }, show: ({ model }) => model.show(named(this.lay.options(this.item.kind)), this.item.model) };
  }

  chairParts() { return [this.actions([rotate("Turn it a quarter"), addSeat(SEATS[this.item.kind]), remove()])]; }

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
