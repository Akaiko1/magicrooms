// The inspector: what is selected, its sizes, its place, its model and finish, what can be done with it. Its parts
// stay the same elements while the same thing is selected, whatever the plan does: what is being typed is kept.
import { $, check, choice, el, fieldNote, keyed, measure, mm, seg, svgIcon } from "./dom.js";
import { IN_CORNER, SHOWN, partOf, refsOf, stays } from "./edit.js";
import { CORNER_GLYPHS, TABLE_GLYPHS } from "./glyphs.js";
import { fromCorner, openingFields } from "./openings.js";

const FREE = "It stands free: drag it, or move it with the arrow keys";
const PLACED = "It stands where you put it, lined up with no wall and no other unit: drag it, or move it with the arrow keys";
const PLACING = "Off the walls where you put it, lined up with nothing, its worktop no deeper than the unit: by a radiator or a window";
const SHAPE_NAMES = { rectangle: "With sides", oval: "Oval", round: "Round" };

// What can be done with most things; what it does to one is in the title.
const rotate = (title, off) => ({ label: "Rotate", title: `${title} (R)`, off, act: (edits, ref) => edits.turn(ref) });
const remove = (title = "Delete it") => ({ label: "Delete", title: `${title} (⌫)`, danger: true, act: (edits, ref) => edits.remove(ref) });
const ADD_CHAIR = { label: "Add a chair", title: "One more chair where there is room at the table (D)", act: (edits, { item }) => edits.addChair(item) };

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
  ask(change) { return this.app.tell(change(this.app.edits, this.ref)); }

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
    if (ref.type === "chair") return `${ref.chair + 1} of ${lay.seats(ref.item).length} at the table`;
    if (ref.type === "item") {
      const { length } = this.item.kind === "dining" ? lay.seats(ref.item) : [];
      return length ? `${length} ${length === 1 ? "chair" : "chairs"}` : "";
    }
    const { wall, modules } = spec.runs[ref.run];
    if (wall >= 0) return `Wall ${lay.walls[wall].name}`;
    return lay.placedFreely(ref.run) ? "Placed freely" : lay.island(ref.run) ? `In an island of ${modules.length} units` : "Stands free";
  }

  // actions are the buttons of what can be done with the thing: {label, title, act(edits, ref), danger, off: why not}.
  actions(list, name = "actions") {
    return { name, make: () => el("div", { className: "actions" }, list.map(({ label, act, danger }) => el("button", { type: "button", className: danger ? "danger" : "", textContent: label, onclick: () => this.ask(act) }))),
      show: (node) => list.forEach(({ title, off }, i) => Object.assign(node.children[i], { disabled: !!off, title: off || title })) };
  }

  finish(surfaces) {
    return surfaces.length > 0 && { name: `finish ${surfaces}`, make: () => section("Finish", el("div", { className: "finish-chips" },
      surfaces.map((surface) => this.app.finishes.chip(surface, "finish-chip", ({ left, top }) => ({ before: left, y: top - 8 }))))) };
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
        : [this.lay.placedFreely(ref.run) ? "Drag it over the floor" : this.lay.kind(this.unit.kind).floor ? "Drag it along the walls or onto the floor" : "Drag it along the walls",
          this.lay.alone(ref.run) ? floor : line, ` · <kbd>⇧</kbd>${line} width`]),
      item: () => ["Drag it over the floor", floor, ""],
      chair: () => ["Beside the table it turns to face it", floor, ""],
      opening: () => ["Drag it along its wall", line, ""],
    }[ref.type]();
    return { name: "keys", make: () => el("p", { className: "keys" }), show: (node) => {
      const steps = arrows ? `${arrows} ${mm(grid)} mm, with <kbd>Alt</kbd> ${mm(fine)}` : ""; // none for what the keys do not move
      node.innerHTML = app.still()?.why || `${app.tab === "elevations" ? "" : `${text} · `}${steps}${more}`;
    } };
  }

  // ---- A unit --------------------------------------------------------------------------------------------------

  unitParts() {
    const { lay, unit, ref } = this, kind = lay.kind(unit.kind);
    const fronts = kind.front !== "none", surfaces = { base: [...(fronts ? ["fronts"] : []), "worktop"], wall: fronts || !kind.holds ? ["wall_fronts"] : [] }[kind.row] || (fronts ? ["fronts"] : []);
    const island = lay.island(ref.run);
    return [
      this.actions([
        rotate(island ? "Turn the whole island a quarter" : "Turn it a quarter round its middle", stays(kind)),
        { label: "Duplicate", title: "Another beside it (D)", act: (edits, at) => edits.duplicate(at) },
        remove(),
      ]),
      this.unitSize(),
      this.unitPlace(),
      kind.corner && this.unitCorner(),
      this.unitKind(),
      this.finish(surfaces),
      island && this.actions([{ label: "Delete the island", title: "Delete the island with all its units", danger: true, act: (edits, { run }) => edits.remove({ type: "run", run }) }], "island"),
    ];
  }

  // unitSize is a unit's width, depth and height, any within its limits, and the widths it comes in.
  unitSize() {
    const limits = () => this.lay.limits(this.unit);
    return { name: "size", make: () => {
      const note = fieldNote(this.app.toast), size = (label, key, title = "") => measure({ label, name: key, title, note, range: () => limits()[key] || [0, 0],
        commit: (value) => this.app.edits.unit(this.ref, (module) => ({ ...module, [key]: value })) });
      const node = section("Size"), picks = el("div", { className: "widths", role: "group", "aria-label": "Widths it comes in" });
      node.fields = { width: size("Width", "width"), depth: size("Depth", "depth"), height: size("Height", "height") };
      node.picks = picks;
      node.append(el("div", { className: "three" }, Object.values(node.fields)), note, picks);
      return node;
    }, show: ({ fields, picks }) => {
      const { lay, unit } = this, { kind, gap, front, z0, z1 } = lay.placedAt(this.ref).unit, widths = lay.widths(unit);
      fields.width.show(unit.width);
      fields.depth.show(front - gap);
      const own = kind.shelf ? "Its board and the room kept over it for what stands on it, set" : "Set";
      fields.height.show(z1 - z0, limits().height ? "" : `${own} by ${kind.height_by}`);
      picks.hidden = widths.length < 2;
      keyed(picks, widths.map((width) => ({ key: mm(width), make: () => el("button", { type: "button", textContent: mm(width), title: `${mm(width)} mm wide`, onclick: () => this.ask((edits, ref) => edits.unit(ref, (module) => ({ ...module, width }))) }),
        show: (button) => button.setAttribute("aria-pressed", String(Math.abs(width - unit.width) < SHOWN)) })));
    } };
  }

  // unitPlace is where a unit stands: at its wall, how far from the corner the plan measures from and how far off the
  // wall; for one that may hang at a height of its own (an open shelf), how far its board's top is from the ceiling;
  // for one of the floor, whether it is placed freely (Layout.detach), which the box says when nothing else can.
  unitPlace() {
    const line = () => this.lay.lineOf(this.ref.run), limits = () => this.lay.limits(this.unit, line()), ceiling = () => this.spec.room.height;
    return { name: "place", make: () => {
      const note = fieldNote(this.app.toast), node = section(null);
      node.fields = [
        measure({ label: () => fromCorner(this.lay).label, name: "at", title: () => fromCorner(this.lay).title, note,
          range: () => this.lay.nearLimits(line(), this.lay.startLimits(line(), this.unit.width, this.ref), this.unit.width), commit: (value) => this.app.edits.unitAt(this.ref, value) }),
        measure({ label: "Off the wall", name: "gap", title: "Between its back and the wall: for a radiator, a pipe or a socket behind it", note,
          range: () => limits().gap || [0, 0], commit: (gap) => this.app.edits.unit(this.ref, (module) => ({ ...module, gap })) }),
      ];
      // From the ceiling to its board's top, as far as its board may hang: from its top at the ceiling to as low as it may.
      node.high = measure({ label: "From the ceiling", name: "bottom", title: "From the ceiling down to the top of its board", note,
        range: () => { const [low, high] = limits().bottom; return [ceiling() - this.lay.boardTop(high), ceiling() - this.lay.boardTop(low)]; },
        commit: (value) => this.app.edits.unit(this.ref, (module, lay) => ({ ...module, bottom: ceiling() - value - lay.boardTop(0) })) });
      node.row = el("div", { className: "two" }, node.high);
      node.wall = el("div", { className: "two" }, node.fields);
      node.loose = check({ label: "Placed freely", title: PLACING, pick: (on) => this.ask((edits, ref) => edits.free(ref, on)) });
      node.free = el("p", { className: "hint" });
      node.append(node.wall, node.row, node.loose, node.free, note);
      return node;
    }, show: (node) => {
      const { fields: [at, gap], high, row, wall, loose, free } = node, { lay, ref } = this, { kind } = lay.placedAt(ref).unit, walled = line().wall >= 0;
      node.heading(walled ? "At the wall" : "On the floor");
      wall.hidden = !walled;
      if (walled) {
        at.show(lay.near(line(), this.unit.at, this.unit.at + this.unit.width), kind.two_walls ? IN_CORNER : "");
        gap.show(this.unit.gap || 0, kind.two_walls ? IN_CORNER : "");
      }
      loose.show(lay.placedFreely(ref.run), stays(kind));
      free.hidden = walled;
      free.textContent = lay.placedFreely(ref.run) ? PLACED : FREE;
      row.hidden = !limits().bottom;
      if (!row.hidden) high.show(ceiling() - lay.boardTop(lay.placedAt(ref).unit.z0));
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
      const shapes = seg({ label: "Corner", className: "wide shapes-seg", options: kinds, pick: (id) => this.ask((edits, ref) => edits.unit(ref, (module, lay) => lay.ofKind(module, id))) });
      return Object.assign(section(shapes.label, shapes), { shapes });
    }, show: ({ shapes }) => shapes.show(this.unit.kind) };
  }

  // unitKind is what the unit is, another of its row to put in its place, and the model of what it holds.
  unitKind() {
    return { name: "kind", make: () => {
      const model = choice({ label: "Model", pick: (id) => this.ask((edits, ref) => edits.unit(ref, (module, lay) => lay.withModel(module, id))) });
      const kind = choice({ label: "Unit", pick: (id) => this.ask((edits, ref) => edits.unit(ref, (module, lay) => lay.ofKind(module, id))) });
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
    const { item } = this, bench = item.kind === "bench", { table } = this.app.catalog.kitchen.bench;
    return [
      this.actions([
        rotate(bench ? "Turn it a quarter" : "Turn it with its chairs a quarter"),
        bench ? { label: "Add its table", title: `${this.lay.option("dining", table).name}, in the bench's corner`, act: (edits, at) => edits.tableTo(at, table) }
          : ADD_CHAIR,
        remove(bench ? undefined : "Delete it with its chairs"),
      ]),
      !bench && this.tableShape(),
      this.itemSize(bench ? "bench" : this.lay.furniture(item).shape === "round" ? "round" : "table"),
      this.itemModel(),
      this.finish(["table"]),
    ];
  }

  tableShape() {
    return { name: "shape", make: () => {
      const shapes = seg({ label: "Shape", className: "wide shapes-seg", options: this.app.served.tables.map(({ shape: value }) => ({ value, name: SHAPE_NAMES[value], icon: [svgIcon(TABLE_GLYPHS[value], "0 0 24 18"), SHAPE_NAMES[value]] })),
        pick: (shape) => this.ask((edits, ref) => edits.item(ref, (lay, index) => lay.reshaped(index, shape))) });
      return Object.assign(section(shapes.label, shapes), { shapes });
    }, show: ({ shapes }) => shapes.show(this.lay.furniture(this.item).shape) };
  }

  // itemSize is a table's or a bench's width and depth (the height is its model's), one size for a round table.
  itemSize(of) {
    const limits = () => this.app.catalog.kitchen.sizes[of === "bench" ? "bench" : "table"], round = of === "round";
    const both = ([a, b], [c, d]) => [Math.max(a, c), Math.min(b, d)];
    return { name: `size ${of}`, make: () => {
      const note = fieldNote(this.app.toast), size = (label, key, title = "") => measure({ label, name: key, title, note,
        range: () => (round ? both(limits().width, limits().depth) : limits()[key]), commit: (value) => this.app.edits.item(this.ref, round ? { width: value, depth: value } : { [key]: value }) });
      const node = section("Size");
      node.fields = round ? [size("Diameter", "width")] : of === "bench" ? [size("One side", "width", "Seen from its corner, the one to the right"), size("Other side", "depth", "Seen from its corner, the one to the left")] : [size("Width", "width"), size("Depth", "depth")];
      node.append(el("div", { className: "two" }, node.fields), note);
      return node;
    }, show: ({ fields: [width, depth] }) => {
      const size = this.lay.furniture(this.item);
      width.show(size.width);
      depth?.show(size.depth);
    } };
  }

  itemModel() {
    return { name: "model", make: () => {
      const model = choice({ label: "Model", pick: (id) => this.ask((edits, ref) => edits.itemModel(ref, id)) });
      return Object.assign(section(model.label, model), { model });
    }, show: ({ model }) => model.show(named(this.lay.options(this.item.kind)), this.item.model) };
  }

  chairParts() { return [this.actions([rotate("Turn it a quarter"), ADD_CHAIR, remove()])]; }

  // ---- What stands in a wall -----------------------------------------------------------------------------------

  openingParts() {
    const { kind } = this.opening;
    return [this.actions([remove()]), { name: "opening", make: () => {
      const fields = openingFields(this.app, kind, () => this.ref), { offset, ...sizes } = fields.sizes;
      const node = el("div", {}, section("Size", el("div", { className: "three" }, Object.values(sizes)), fields.note), section("At the wall", el("div", { className: "two" }, fields.wall, offset)), fields.form && section(fields.form.label, fields.form));
      return Object.assign(node, { fields });
    }, show: ({ fields }) => fields.show(this.opening) }];
  }
}
