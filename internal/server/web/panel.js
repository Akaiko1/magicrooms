// The panel on the left: the room and what stands in its walls, the layouts and the tray of units and furniture, the
// finishes. Its fields stay the same elements whatever the plan does and whichever tab is open, so that nothing
// typed in them is lost.
import { $, check, el, entry, fieldNote, group, keyed, measure, mm, svgIcon } from "./dom.js";
import { className, offeredOf, optionOf, optionsOf, partOf } from "./edit.js";
import { SEATS } from "./edits.js";
import { LAYOUT_GLYPHS, OPENING_ICONS, SHAPE_GLYPHS, SPACE_GLYPHS, UNIT_GLYPHS, blockGlyph, inTray, pieceGlyph, smallGlyph, unitGlyph } from "./glyphs.js";
import { openingFields, openingIcon } from "./openings.js";
import { full, same, wallLong } from "./outline.js";

// WORDS are what the panel says of a room by how it is planned (spaces.yaml, planner): what Arrange and Empty do, what is
// left when it is emptied, and what an edited plan keeps.
const WORDS = {
  kitchen: { arrange: "Lay the kitchen out anew for the room and the layout", clear: "Take every unit away, to put the kitchen together unit by unit. Tables, chairs and benches stay", cleared: "Every unit taken away",
    edited: "Put together by hand: your units stay as you change the sizes, the walls and the openings. Another ready shape starts anew." },
  furniture: { arrange: "Furnish the room anew", clear: "Take everything out of the room, to furnish it piece by piece", cleared: "The room is empty",
    edited: "Put together by hand: your furniture goes with the walls as you change them. Another ready shape starts anew." },
};
const LAYOUT_NAMES = { straight: "Straight", l: "L", u: "U", galley: "Galley", island: "Island" };
// The tray's groups of units, by what a unit is: storage on the floor, tall storage, appliances (wherever they
// stand or hang, by the kitchen's work zone), storage on the wall. The small appliances follow them where the catalog has
// any, then the furniture and the bar counters, those too where there are any; last the sockets and the switches, which
// the Room tab lists with the rest of what is in the walls. Another room has the things of furniture.yaml in its groups.
const TRAY_GROUPS = [
  ["Base units", (k) => k.row === "base" && !k.holds],
  ["Tall units", (k) => k.row === "tall" && !k.holds],
  ["Appliances", (k) => !!k.holds],
  ["Wall units", (k) => k.row === "wall" && !k.holds],
];

export class Panel {
  constructor(app) {
    this.app = app;
    // The own number of each opening and each wall, by its place in the plan: its fields go with it when others come or go
    // before it.
    Object.assign(this, { openings: [], walls: [], made: 0 });
    this.sizeNote = fieldNote(app.toast);
    $("sizes").after(this.sizeNote);
    this.build();
  }

  ask(change) { return this.app.tell(change(this.app.edits)); }

  // build makes what the catalog alone decides: the choices. The tray and the finishes go by the kind of room (show).
  build() {
    const { app } = this, { catalog } = app, radio = (className, data, title, glyph, name, act) => el("button", { type: "button", className, role: "radio", title, ...data, onclick: act }, glyph, el("span", { textContent: name }));
    $("spaces").replaceChildren(...catalog.spaces.map(({ id, name, ready }) => {
      const button = radio("space", { "data-value": id, disabled: !ready }, ready ? `Plan the ${name.toLowerCase()}` : `${name}: coming next`, svgIcon(SPACE_GLYPHS[id] || SPACE_GLYPHS.other, "0 0 20 20"), name, () => app.goTo(id));
      button.setAttribute("aria-label", name);
      if (!ready) button.append(el("span", { className: "soon", textContent: "next" }));
      return button;
    }));
    $("shapes").replaceChildren(...catalog.shapes.map((shape) => radio("glyph", { "data-value": shape.id }, shape.name, svgIcon(SHAPE_GLYPHS[shape.id]), shape.name, () => this.shape(shape.id))));
    $("layouts").replaceChildren(...app.served.layouts.map((name) => radio("glyph", { "data-value": name }, `${LAYOUT_NAMES[name]} layout`, svgIcon(LAYOUT_GLYPHS[name]), LAYOUT_NAMES[name], () => this.arrange((spec) => { spec.layout = name; }))));
    this.chosen = Object.fromEntries(["spaces", "shapes", "layouts"].map((id) => [id, group($(id), "aria-checked")]));
    $("addOpening").replaceChildren(...app.served.openings.map((kind) => el("button", { type: "button", textContent: `+ ${catalog.openings[kind].name}`, title: `Add one where a wall has room for it`, onclick: () => app.addOpening(kind) })));
    $("arrange").addEventListener("click", () => this.arrange(() => {}));
    $("clear").addEventListener("click", () => {
      const { furnished } = app.session.layout;
      this.ask((edits) => edits.room((spec) => { spec[furnished ? "items" : "runs"] = []; }, { arrange: false, edited: true, done: this.words.cleared }));
    });
    const named = (text) => ({ value: text.trim() || app.served.names[app.session.spec.space] });
    this.name = entry($("planName"), { read: named, commit: (name) => this.ask((edits) => edits.rename(name)) });
    // typedName is the name the plan is to have: what its field holds, the plan's own unless a name is being typed there,
    // which the plan takes when the field is left.
    this.typedName = () => named($("planName").value).value;
    this.buildGrid(catalog.shapes.find((shape) => shape.free)?.free.grid);
  }

  // buildGrid makes the switch and the step of the grid the room's corners and walls go by (rooms.yaml, free.grid), of a
  // catalog with such rooms: a step typed switches it on, but where its field is left by a press on the switch, which says itself.
  buildGrid(grid) {
    if (!grid) return;
    const { app } = this, note = fieldNote(app.toast);
    let pressed = false; // the switch is, as the field loses the keys to it
    this.grid = check({ label: "Grid", title: "Corners and walls go by the lines of a grid. Off, they go where you put them", pick: (on) => app.setGrid({ on }) });
    this.grid.addEventListener("mousedown", () => { pressed = true; setTimeout(() => { pressed = false; }); });
    this.step = measure({ label: grid.label, name: "gridStep", title: "How far apart the lines of the grid are", note, range: () => [grid.min, grid.max], commit: async (step) => { app.setGrid({ on: app.grid.on || !pressed, step }); return null; } });
    $("outlineTools").append(this.grid, this.step);
    $("outlineTools").after(note);
  }
  showGrid() {
    const { grid: { on, step }, session: { layout } } = this.app, why = layout.free ? full(layout) : "";
    $("outlineTools").hidden = $("shapeHint").hidden = !layout.free;
    if (!layout.free) return;
    this.grid.show(on);
    this.step.show(step);
    Object.assign($("addCorners"), { disabled: !!why, title: why || "Put corners on the walls of the plan by the pointer, one after another" });
  }

  get space() { return this.app.session.layout.space; }
  get words() { return WORDS[this.space.planner]; }

  // shape makes the room another shape (Edits.shape). A shape of its own takes the room as it is, nothing in it moved, its
  // corners and walls to be dragged on the plan, which is shown.
  shape(id) {
    if (!this.space.shapes.find((shape) => shape.id === id).free) return this.ask((edits) => edits.shape(id));
    this.ask((edits) => edits.reshape(null, ({ outline }) => same(outline)));
    this.app.showTab("plan");
  }

  // arrange lays the room out anew, whatever was edited.
  arrange(change) { this.ask((edits) => edits.room((spec) => { change(spec); spec.edited = false; }, { force: true })); }

  // ---- The tray ------------------------------------------------------------------------------------------------

  // tile is something to add: what as hands.js (take) has it, dragged to its place or, clicked, put by add.
  tile(glyph, size, what, title, add) {
    return el("button", { type: "button", className: "unit", title, onpointerdown: (e) => this.app.hands.take(e, what, add),
      onclick: (e) => { if (!e.detail) add(); } }, // by the keyboard: the pointer's click is hands.js's
    svgIcon(glyph, "0 0 30 22"), el("span", { className: "name", textContent: what.name }), el("span", { className: "size", textContent: size }));
  }

  // tray lists what a kind of room has to add: a kitchen's units, each in the sizes it comes in, and its furniture, where a
  // chair goes to a table, a stool to a bar counter (hands.js, chair: what it goes with); another room's things of
  // furniture.yaml. What of each kind it offers is the server's to say (space.models).
  tray({ planner, models }) {
    const { app } = this, { catalog, edits } = app, offered = (kind) => offeredOf(catalog, { models }, kind);
    const titled = (name, ...parts) => el("div", { className: "tray-group" }, el("h3", { textContent: name }), parts), grid = (tiles) => el("div", { className: "tray" }, tiles);
    const zone = (kind) => catalog.appliances.find((a) => a.key === kind).value.zone;
    const unit = (kind) => {
      const { width, depth } = kind.sizes[kind.model], module = { kind: kind.id, width };
      const click = kind.holds === "hood" ? "hang it over the hob" : kind.floor ? "add it beside the unit selected" : "hang it over the unit selected, or beside it"; // Layout.spot
      return this.tile(unitGlyph(kind), mm(width), { name: kind.name, module }, `${kind.name}, ${mm(width)} × ${mm(depth)} mm: drag it onto a wall${kind.floor ? " or the floor" : ""}, or click to ${click}. Any size after that`,
        () => app.tell(edits.add(module, app.selection)));
    };
    const item = (name, glyph, kind, model, table) => {
      const { width, depth } = optionOf(catalog, kind, model), what = { name, kind, model, table };
      return this.tile(glyph, `${mm(width)}×${mm(depth)}`, what, `${name}: drag it onto the floor, or click to put it where there is room`, () => app.tell(edits.addItems(what)));
    };
    const smalls = offered("small").map((option) => {
      const { id: model, name, width, depth, height } = option, what = { name, kind: "small", model };
      return this.tile(smallGlyph(option), `${mm(width)}×${mm(depth)}`, what, `${name}, ${mm(width)} × ${mm(depth)} × ${mm(height)} mm: drag it onto a worktop, a table or a shelf, or click to put it where there is room`,
        () => app.tell(edits.addItems({ kind: "small", model }, null, false, app.selection)));
    });
    // A thing of furniture.yaml: a click puts it where the planner finds the best place for it (Edits.addThing).
    const thing = (option) => {
      const { id: model, name, width, depth, height, stand } = option, hangs = stand === "wall", what = { name, kind: "piece", model };
      return this.tile(pieceGlyph(option), `${mm(width)}×${mm(hangs ? height : depth)}`, what, `${name}, ${mm(width)} × ${mm(depth)} × ${mm(height)} mm: drag it ${hangs ? "onto a wall" : "into the room"}, or click to put it where there is room`,
        () => app.tell(edits.addThing(() => ({ kind: "piece", model }), app.selection)));
    };
    const [{ id: bench }] = optionsOf(catalog, "bench"), { chair, bar } = catalog.kitchen, named = (key) => className(catalog, key);
    const seat = (glyph, size, kind, text) => this.tile(glyph, size, { name: named(SEATS[kind].seat), chair: kind }, text, () => app.tell(edits.addChair(edits.tableNear(app.selection, kind), null, kind)));
    // The sockets and switches, single ones, then the blocks of them the catalog has (rooms.yaml).
    const plate = (name, glyph, kind, width, gangs = null) => this.tile(glyph, `${mm(width)}×${mm(catalog.openings[kind].height)}`, { name, plate: kind, gangs },
      `${name}: drag it onto a wall, or click to put it ${kind === "switch" ? "by the door" : planner === "kitchen" ? "over the worktop" : "where there is room"}${app.served.frames[kind] ? ". What is in its frame is yours to change after" : ""}`, () => app.addOpening(kind, gangs));
    const plates = [...app.served.openings.filter((kind) => catalog.openings[kind].clear === "plate").map((kind) => plate(catalog.openings[kind].name, inTray(OPENING_ICONS[kind], 18, 18), kind, catalog.openings[kind].width)),
      ...(catalog.blocks?.sets ?? []).map(({ name, gangs }) => plate(name, blockGlyph(gangs), gangs[0], app.served.frames[gangs[0]][gangs.length - 1], gangs))];
    const sockets = plates.length ? [titled("Sockets and switches", grid(plates))] : [];
    const tables = () => app.served.tables.map(({ shape, name, model }) => item(name, UNIT_GLYPHS[`table_${shape}`], "dining", model));
    const seated = () => seat(UNIT_GLYPHS.chair, `${mm(chair.width)}×${mm(chair.depth)}`, "dining", "A chair: drag it beside a table, or click to put one more at the table selected");
    if (planner !== "kitchen") {
      const things = offered("piece");
      return $("tray").replaceChildren(...catalog.groups.flatMap(({ key, value }) => {
        const own = things.filter(({ group }) => group === key);
        return own.length ? [titled(value, grid(own.map(thing)))] : [];
      }), ...(models.dining?.length ? [titled("Dining", grid([...tables(), seated()]))] : []), ...(smalls.length ? [titled("On a table or a shelf", grid(smalls))] : []), ...sockets);
    }
    $("tray").replaceChildren(...TRAY_GROUPS.map(([name, test]) => {
      const kinds = catalog.modules.filter(test);
      if (name !== "Appliances") return titled(name, grid(kinds.map(unit)));
      return titled(name, ...catalog.zones.map(({ key, value }) => el("div", { className: "tray-zone" }, el("span", { className: "caption", textContent: value }), grid(kinds.filter((k) => zone(k.holds) === key).map(unit)))));
    }), ...(smalls.length ? [titled("Small appliances", grid(smalls))] : []), titled("Furniture", grid([
      ...tables(),
      item(named("bench"), UNIT_GLYPHS.bench, "bench", bench),
      item("Bench and table", UNIT_GLYPHS.nook, "bench", bench, catalog.kitchen.bench.table),
      seated(),
    ])), ...(app.served.bars.length ? [titled("Bar counters", grid([
      ...app.served.bars.map(({ shape, name, model }) => item(name, UNIT_GLYPHS[`bar_${shape}`], "bar", model)),
      seat(UNIT_GLYPHS.stool, `Ø ${mm(bar.stool.width)}`, "bar", "A bar stool: drag it beside a bar counter, or click to put one more at the counter selected"),
    ]))] : []), ...sockets);
  }

  // ---- The plan's own ------------------------------------------------------------------------------------------

  // follow keeps the fields of each opening and of each wall with it in a new plan (its layout; moved).
  follow(moved, { spec, walls }) {
    const numbered = (type, was, all) => {
      const now = all.map(() => ++this.made);
      was.forEach((own, index) => { const to = moved({ type, index }); if (to) now[to.index] = own; });
      return now;
    };
    this.openings = numbered("opening", this.openings, spec.room.openings);
    this.walls = numbered("wall", this.walls, walls);
  }

  // show brings the panel to the plan.
  show() {
    const { app, space, words } = this, { session } = app, { spec, result } = session, { room } = spec;
    for (const [id, value] of Object.entries({ spaces: spec.space, shapes: room.shape, layouts: spec.layout })) this.chosen[id].show(value);
    this.name.show(spec.name);
    if (this.project !== session.project) this.name.reset(); // what was refused of another plan's is not this one's
    this.project = session.project;
    $("unitsTab").textContent = space.name;
    if (this.shown !== space) this.tray(this.shown = space);
    keyed($("finishes"), space.surfaces.map((key) => ({ key, make: () => app.finishes.chip(key, "finish-row", ({ right, top }) => ({ x: right + 8, y: top - 8 })) })));
    $("arrange").title = words.arrange;
    $("clear").title = words.clear;
    this.showSizes(room);
    this.showOpenings();
    $("arrangeHint").textContent = spec.edited ? words.edited : "Arranged by the planner, anew when the room changes, until you move or change something in it.";
    $("notes").replaceChildren(...(result.notes || []).map((note) => el("p", { textContent: note })));
  }

  // showSizes are the sizes of the room's shape, of one of its own the lengths of its walls, and its ceiling, each project's
  // fields its own.
  showSizes({ shape, sizes, height }) {
    const { app } = this, { catalog, edits, session: { project, layout } } = app, { params, free } = this.space.shapes.find((s) => s.id === shape);
    const size = (key, { label, min, max, title }, has, commit) => ({ key: `${project}:${shape}:${key}`, show: (field) => field.show(has),
      make: () => measure({ label, title, name: key, note: this.sizeNote, range: () => [min, max], commit }) });
    const set = (change) => (value) => edits.room((spec) => change(spec.room, value));
    const walls = !free ? [] : layout.walls.map(({ length }, i) => {
      const own = this.walls[i], ref = () => ({ type: "wall", index: this.walls.indexOf(own) });
      return size(`wall:${own}`, { label: () => app.session.layout.name(ref()), min: free.wall, max: layout.free.longest, title: "The wall after it goes along as it is turned" },
        length, (value) => edits.reshape(ref(), (lay, { index }) => wallLong(lay.outline, index, value)));
    });
    keyed($("sizes"), [...walls, ...params.map(({ key, value }) => size(key, value, sizes[key], set((room, to) => { room.sizes[key] = to; }))), size("height", catalog.height, height, set((room, to) => { room.height = to; }))]);
    this.showGrid();
    this.sizeNote.show();
  }

  // showOpenings lists what stands in the walls, each with its fields.
  showOpenings() {
    const { app } = this, { openings } = app.session.spec.room;
    keyed($("openings"), openings.map((opening, index) => ({ key: this.openings[index], make: () => this.openingRow(opening, this.openings[index]), show: (row) => {
      const selected = partOf({ type: "opening", index }, app.selection);
      row.classList.toggle("selected", selected);
      row.pick.setAttribute("aria-pressed", String(selected));
      row.called(app.session.layout.name({ type: "opening", index }), app.session.layout.walls[opening.wall].name, opening.kind);
      row.fields.show(opening);
    } })));
  }

  openingRow({ kind }, own) {
    const { app } = this, ref = () => ({ type: "opening", index: this.openings.indexOf(own) });
    const fields = openingFields(app, kind, ref), { offset, sill, width, height, ...last } = fields.sizes; // where it is, then how large
    const pick = el("button", { type: "button", className: "kind", onclick: () => app.select(ref()) });
    const remove = el("button", { type: "button", className: "remove icon", textContent: "×", onclick: () => this.ask((edits) => edits.remove(ref())) });
    const row = el("div", { className: "opening-row" }, openingIcon(kind), pick, remove,
      el("div", { className: "fields three" }, fields.wall, offset, sill, width, height, Object.values(last),
        fields.form && el("div", { className: "field form" }, el("span", { textContent: fields.form.label }), fields.form)), fields.note);
    // called names the row and draws its kind: a socket becomes a switch, or a block of both, in its frame.
    let drawn = kind;
    return Object.assign(row, { fields, pick, called(name, wall, now) {
      if (now !== drawn) row.querySelector(".kind-icon").replaceWith(openingIcon(drawn = now));
      pick.textContent = `${name} · wall ${wall}`;
      pick.title = `Show the ${name.toLowerCase()} in the room`;
      remove.title = `Delete the ${name.toLowerCase()}`;
      remove.setAttribute("aria-label", remove.title);
    } });
  }
}
