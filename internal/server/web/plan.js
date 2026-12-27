// The plan as a working surface: the sheet panned and zoomed, the pointer turned into a point of the floor, what is
// being moved shown where it would go. A press on a thing of the plan is the app's (hands.js). One level of units
// takes the pointer at a time: the floor units, or the wall units above them. The drawing itself is the server's,
// redrawn after each change.
import { Kept, MAJOR, angleOf, direction, dragged, keyOf, local, middle, partOf, refOf, track, turnOf, turned } from "./edit.js";
import { mm } from "./dom.js";
import { MOVE_GLYPH, MOVE_TITLE, PLUS_GLYPH } from "./glyphs.js";
import { wallNear } from "./outline.js";

const NS = "http://www.w3.org/2000/svg";
const THINGS = "[data-run], [data-chair], [data-item], [data-opening]"; // the groups of a drawing that are things of the plan
const LABEL_OFF = 0.16; // m a measure stands off what it measures
const WIDTH_HIT = 20, ISLAND_HIT = 22; // px, how far from their middles a unit's width grip and an island's take the pointer
const GRIP_RING = 12; // the width grip's ring, on the sheet (mm)
const CORNER_HIT = 14, SPLIT_LEAST = 96; // px, how far from its middle a corner's grip takes the pointer, and how long a wall is on screen to have one for one more corner
const ADD_REACH = 24; // px, how near a wall the pointer is to put a corner on it, while corners are added
const CELL_LEAST = 6; // px, cells smaller than this would be a smear: every MAJOR line of the grid is drawn alone then
const RULED = 100000; // mm, how far to every side of the sheet the outline's grid is drawn
const PLUS_DISC = `<circle class="disc" r="8"/>${PLUS_GLYPH}`;
const RESIZE = ["ew-resize", "nwse-resize", "ns-resize", "nesw-resize"]; // the cursor for a way on the sheet, every 45° round from across
const resizing = (across) => `cursor: ${RESIZE[Math.round(turned(across) / 45) % 4]}`;

// drawn are the groups of a drawing (the plan, the elevations) that show a thing: an island's are its units'.
export function drawn(root, ref) {
  if (!ref) return [];
  const own = ref.type === "run" ? (of) => partOf(of, ref) : (of) => keyOf(of) === keyOf(ref);
  return [...root.querySelectorAll(THINGS)].filter((node) => own(refOf(node.dataset)));
}

// thingAt is the thing of the plan an element of a drawing belongs to, null for none.
export function thingAt(node) { return refOf(node.closest(THINGS)?.dataset); }

// markDrawn marks the selected thing in a drawing.
export function markDrawn(root, ref) {
  for (const node of root.querySelectorAll(".selected")) node.classList.remove("selected");
  for (const node of drawn(root, ref)) node.classList.add("selected");
}

// Match the exact piece. A table does not colour its chairs, or a chair its table.
export function markBlocked(root, keys) {
  for (const node of root.querySelectorAll(THINGS)) node.classList.toggle("blocked", keys.has(keyOf(refOf(node.dataset))));
  for (const svg of root.querySelectorAll("svg[data-wall]")) svg.classList.toggle("wall-hit", keys.has(keyOf({ type: "wall", index: Number(svg.dataset.wall) })));
}

// clearOf is a point moved along a way (a unit vector) as little as takes it so far from another, away from that.
function clearOf(point, other, way, far) {
  const rel = { x: point.x - other.x, y: point.y - other.y }, along = rel.x * way.x + rel.y * way.y, across = rel.x * way.y - rel.y * way.x;
  if (Math.hypot(rel.x, rel.y) >= far) return point;
  const by = Math.sign(along || 1) * Math.sqrt(far * far - across * across) - along;
  return { x: point.x + way.x * by, y: point.y + way.y * by };
}

function shape(tag, className, attributes) {
  const node = document.createElementNS(NS, tag);
  node.setAttribute("class", className);
  for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
  return node;
}

// The plan and elevations move the same drawing groups, in their own coordinates.
function moveDrawn(svg, ref, transform, refused) {
  for (const node of drawn(svg, ref)) {
    node.setAttribute("transform", transform);
    node.classList.add("moved");
    node.classList.toggle("refused", refused);
  }
}

function clearDrawing(root) {
  for (const node of root.querySelectorAll(".moved")) { node.classList.remove("moved", "refused"); node.removeAttribute("transform"); }
  for (const node of root.querySelectorAll(".ghost, .measure-label")) node.remove();
}

// Elevations show the wall from the room, with its start at the right (export.Elevation).
// Show displaced neighbours on their own sheets and the outline where the selection appears.
export function elevationView(root, layout) {
  return {
    preview({ shapes, moves, ok }) {
      for (const svg of root.querySelectorAll("svg[data-wall]")) {
        const wall = layout.walls[svg.dataset.wall], across = (p) => mm(wall.length - local(wall, p).s);
        for (const { ref, from, to } of moves) {
          const dx = across(to) - across(from), dy = mm((from.z ?? 0) - (to.z ?? 0));
          if (dx || dy) moveDrawn(svg, ref, `translate(${dx} ${dy})`, !ok);
        }
        if (!svg.querySelector(".face-group.selected")) continue;
        for (const { corners, z0, z1, only } of shapes) {
          if (only === "plan") continue;
          const xs = corners.map(across), x = Math.min(...xs);
          svg.append(shape("rect", ok ? "ghost" : "ghost refused", {
            x, y: mm(layout.spec.room.height - z1), width: Math.max(...xs) - x, height: mm(z1 - z0),
          }));
        }
      }
    },
    clearPreview() { clearDrawing(root); },
  };
}

export class PlanView {
  // onPress(e, ref, point) is told of a press on a thing of the plan, {type: "width"} for the grip of a unit's width,
  // onCheck(i) of one on the mark of an issue, onClear of a click on the bare sheet. grips(ref, level) are the handles
  // the thing selected has on the level shown: {width: a point, edge: the way along the unit's end, island: a point},
  // none of them when it has none. onPick(ref) is told of a click on a wall, form() is the room as it is to be changed by
  // hand (app.js), null where it is not; cornerSpot(point, reach, loose) is where a press puts one more corner (hands.js).
  constructor(wrap, { onPress, onCheck, onClear, onPick, grips, form, cornerSpot }) {
    Object.assign(this, { wrap, onPress, onCheck, onClear, onPick, grips, form, cornerSpot, shaping: false, adding: false, ruled: 0, flat: true, selected: null, shown: null, view: null, fitted: null, running: false, level: "floor" });
    this.kept = new Kept(); // what drops not answered yet move (Hands.land)
    wrap.classList.add("level-floor");
    new ResizeObserver(() => this.rescaled()).observe(wrap);
    wrap.addEventListener("wheel", (e) => this.zoom(e), { passive: false });
    wrap.addEventListener("pointerdown", (e) => this.press(e));
    wrap.addEventListener("pointermove", (e) => this.offer(e.buttons || e.target.closest(".corner-grip") ? null : e));
    wrap.addEventListener("pointerleave", () => this.offer(null));
    // Alt lets go of the grid where the pointer stands, too: what is offered there is what a press puts.
    for (const type of ["keydown", "keyup"]) window.addEventListener(type, ({ key, altKey }) => { if (key === "Alt" && this.near) this.offer({ ...this.near, altKey }); });
  }

  // setResult draws a plan the server made, nothing of it selected. A zoom or a pan stays while the room keeps its
  // shape and sizes, whatever else makes the sheet bigger or smaller (a door opening out moves its wall's measures off),
  // and in a room of a shape of its own while its corners are moved, the project the same: the sheet's top is the room's,
  // which the view follows; else, or with none, the whole sheet is shown (whole).
  setResult({ plan, plan_top: top, spec: { room: { shape: form, sizes, outline } } }, { grid }, project) {
    const [x, y, ...size] = (this.view || "0 0").split(" "), view = [x, Number(y) + (top - (this.top ?? top)) * 1000, ...size].join(" ");
    Object.assign(this, { top, grid });
    this.wrap.innerHTML = plan;
    this.svg = this.wrap.querySelector("svg");
    this.svg.removeAttribute("width");
    this.svg.removeAttribute("height");
    const room = JSON.stringify([form, sizes, outline ? project : 0]), zoomed = this.view && this.view !== this.fitted && room === this.room;
    Object.assign(this, { sheet: this.svg.getAttribute("viewBox"), asked: this.svg.dataset.asked, room });
    if (zoomed) this.look(view);
    else this.look(this.fitted = this.whole());
    this.addGrids();
    this.addSides();
    this.overlay = this.svg.appendChild(shape("g", "overlay", {}));
    this.offered = this.svg.appendChild(shape("g", "split-grip offered", {}));
    this.offer(null);
    this.showTriangle(this.triangle);
    this.svg.classList.toggle("show-running", this.running);
    this.selected = null;
    this.preview(this.shown);
  }

  // follow gives what drops not answered yet move the references and frames their things have in a new plan (Kept).
  follow(moved, frameAt) { this.kept.follow(moved, frameAt); }

  // addGrids lays two grids of cells under the drawing: the room's, which things go by, over its floor and shown while one is
  // dragged; and the one its corners and walls go by (setRuled), round the room as well and shown while they are changed.
  addGrids() {
    const floor = this.svg.querySelector(".floor"), [x, y, width, height] = this.sheet.split(" ").map(Number);
    this.svg.prepend(this.patterns = document.createElementNS(NS, "defs"));
    floor.after(shape("polygon", "grid", { points: floor.getAttribute("points"), fill: "url(#cells)" }),
      shape("rect", "ruling", { x: x - RULED, y: y - RULED, width: width + 2 * RULED, height: height + 2 * RULED, fill: "url(#ruling)" }));
  }

  // rule draws the cells of both as the sheet is shown now: their lines from the plan's zero, every MAJOR one darker. That
  // one is along the edges of the pattern, half of it in this one and half in the next.
  rule() {
    const pattern = (id, step, thin, thick) => {
      let cell = step * 1000;
      while (cell / this.perPixel() < CELL_LEAST) cell *= MAJOR;
      const size = cell * MAJOR, inner = Array.from({ length: MAJOR - 1 }, (_, i) => `M${(i + 1) * cell} 0V${size}M0 ${(i + 1) * cell}H${size}`).join("");
      const lines = (d, opacity, stroke) => `<path d="${d}" fill="none" style="stroke:var(--copper)" stroke-opacity="${opacity}" stroke-width="${stroke}"/>`;
      return `<pattern id="${id}" width="${size}" height="${size}" patternUnits="userSpaceOnUse" x="0" y="${(this.top * 1000) % size}">${lines(inner, 0.16, thin)}${lines(`M0 0H${size}V${size}H0Z`, 0.32, thick)}</pattern>`;
    };
    const ruled = this.reshapes && this.ruled, pixel = this.perPixel();
    this.patterns.innerHTML = pattern("cells", this.grid, 2, 4) + (ruled ? pattern("ruling", ruled, pixel, 1.5 * pixel) : "");
    this.svg.classList.toggle("ruled", !!ruled);
  }

  // setRuled gives the outline a grid to go by, its step in metres, 0 for none: the places for one more corner go by it too.
  setRuled(step) {
    this.ruled = step;
    if (this.outlined) this.outlined = this.form();
    this.mark();
  }

  // setAdding has a press by a wall put a corner on it, where the pointer has it shown (offer).
  setAdding(on) {
    this.adding = on;
    this.offer(null);
    this.mark();
  }

  // spot is where a press (e) puts a corner on a wall, null where it does not.
  spot(e) { return this.adding && this.reshapes ? this.cornerSpot(this.planPoint(e.clientX, e.clientY), ADD_REACH * this.metresPerPixel(), e.altKey) : null; }

  // offer shows the corner a press there (e) would put on a wall, with the lengths either side of it; null for none.
  offer(e) {
    this.near = e && { clientX: e.clientX, clientY: e.clientY };
    if (!this.svg) return;
    const spot = e && this.spot(e);
    this.wrap.classList.toggle("offers", !!spot);
    this.offered.replaceChildren();
    if (!spot) return;
    const { x, y } = this.paper(spot.at), disc = shape("g", "", { transform: `translate(${x} ${y}) scale(${this.perPixel()})` });
    disc.innerHTML = PLUS_DISC;
    this.offered.append(...spot.labels.map((label) => this.label(label)), disc);
  }

  // addSides makes the walls take the pointer, under what is in them.
  addSides() {
    this.outlined = this.form();
    this.svg.querySelector(".wall").after(...(this.outlined?.walls || []).map(({ name, corners }, i) => {
      const side = this.outline(corners, false, "side");
      side.dataset.side = i;
      side.innerHTML = `<title>${name}</title>`;
      return side;
    }));
  }

  // setShaping has the grips of the room's corners shown, whatever is selected, and its walls dragged; reshapes says whether
  // they are: they are while a wall or a corner is selected too.
  setShaping(on) {
    this.shaping = on;
    this.mark();
  }
  get reshapes() { return !!this.outlined && (this.shaping || ["wall", "corner"].includes(this.selected?.type)); }

  // whole is the sheet the plan is fitted to: the drawing's, with the running rows shown the one that takes them in too.
  whole() { return (this.running && this.asked) || this.sheet; }

  fit() {
    if (!this.svg) return;
    this.look(this.fitted = this.whole());
    this.mark();
  }

  look(view) {
    this.view = view;
    this.svg.setAttribute("viewBox", view);
  }

  showTriangle(on) {
    this.triangle = on;
    this.svg?.classList.toggle("hide-triangle", !on);
  }

  // showRunning shows the running rows outside the walls, how far each edge along a wall is from the corner sizes are
  // measured from, or hides them: a plan shown whole is fitted to them.
  showRunning(on) {
    const whole = this.view === this.fitted;
    this.running = on;
    this.svg?.classList.toggle("show-running", on);
    if (whole) this.fit();
  }

  // setLevel gives the pointer to the floor units or to the wall units.
  setLevel(level) {
    this.level = level;
    this.wrap.classList.toggle("level-floor", level === "floor");
    this.wrap.classList.toggle("level-wall", level === "wall");
    this.mark();
  }

  select(ref) {
    this.selected = ref;
    this.mark();
  }

  // mark highlights what is selected, with a unit's distances to its wall's ends, and gives it its handles, sized in
  // pixels: only on a plan on screen.
  mark() {
    if (!this.svg) return;
    markDrawn(this.svg, this.selected);
    // What hangs over one another on the plan: the selected one is drawn over the others, and takes the pointer first.
    const over = [...this.svg.querySelectorAll(".upper-group, .hung")];
    for (const node of over) if (node.classList.contains("selected") && node !== over.at(-1)) over.at(-1).after(node);
    const { type, run, index, item } = this.selected || {}, own = { module: `${run}:${index}`, item: `item:${item}` }[type];
    if (own) for (const dims of this.svg.querySelectorAll(`.unit-dims[data-dims="${own}"]`)) dims.classList.add("selected"); // a corner unit's at both its walls
    this.overlay.replaceChildren();
    for (const [i, side] of this.svg.querySelectorAll(".side").entries()) {
      side.classList.toggle("selected", type === "wall" && index === i);
      side.setAttribute("style", this.reshapes ? resizing(-angleOf(this.outlined.walls[i].normal)) : "");
    }
    if (!this.svg.getBoundingClientRect().width) return;
    this.rule();
    if (this.reshapes) this.overlay.append(...this.bearings(), ...this.cornerGrips());
    if (!this.selected) return;
    const { width, edge, island } = this.grips(this.selected, this.level), middle = island && this.paper(island);
    if (width) {
      // Along the unit's end, as far as takes it, drawn or taking the pointer, clear of the island's grip at this zoom.
      const pp = this.perPixel(), r = Math.max(9 * pp, 40), hit = WIDTH_HIT * pp, own = this.paper(width);
      const { x, y } = middle ? clearOf(own, middle, { x: edge.x, y: -edge.y }, Math.max(hit, r + GRIP_RING / 2) + ISLAND_HIT * pp) : own;
      const grip = shape("g", "grip", { "data-grip": "width", style: resizing(90 - angleOf(edge)) });
      grip.append(shape("circle", "hit", { cx: x, cy: y, r: hit }), shape("circle", "", { cx: x, cy: y, r, "stroke-width": GRIP_RING }));
      this.overlay.append(grip);
    }
    if (island) this.overlay.append(this.islandGrip(middle));
  }

  // islandGrip is the handle that moves a whole island: a disc of 32 px with four arrows at its middle.
  islandGrip({ x, y }) {
    const group = shape("g", "island-grip", { "data-grip": "run", transform: `translate(${x} ${y}) scale(${this.perPixel()})` });
    group.innerHTML = `<title>${MOVE_TITLE}</title><circle class="hit" r="${ISLAND_HIT}"/><circle class="disc" r="16"/><g transform="translate(-10 -10)">${MOVE_GLYPH}</g>`;
    return group;
  }

  // bearings are where what is typed of the outline is measured from: of a wall selected its corner the plan measures from,
  // an arrow along it; of a corner, or with the grid shown, the plan's zero with its two axes.
  bearings() {
    const { type, index } = this.selected || {}, scale = this.perPixel(), arrow = (from, way, text, spot) => {
      const { x, y } = this.paper(from), angle = -angleOf(way), node = shape("g", "bearing", { transform: `translate(${x} ${y}) scale(${scale})` }), at = direction(angle), [along, off] = spot;
      node.innerHTML = `<path transform="rotate(${angle})" d="M0 0H30M26-3.5 30 0l-4 3.5"/><text x="${at.x * along - at.y * off}" y="${at.y * along + at.x * off}">${text}</text>`;
      return node;
    };
    const wall = type === "wall" && this.outlined.walls[index], zero = { x: 0, y: 0 };
    if (wall) {
      const { from, way, normal } = wall, inside = 0.01 * scale; // 10 px off the wall, in metres
      return [arrow({ x: from.x + normal.x * inside, y: from.y + normal.y * inside }, way, "0", [6, Math.sign(way.x * normal.y - way.y * normal.x) * -11])];
    }
    return type === "corner" || this.ruled ? [arrow(zero, { x: 1, y: 0 }, "X", [38, 0]), arrow(zero, { x: 0, y: 1 }, "Y", [38, 0])] : [];
  }

  // cornerGrips are the handles of the room's outline: a square at each corner, and on each wall long enough on screen a disc
  // with a plus, for one more corner there, but while a press anywhere on a wall puts one. The corners take the pointer first.
  cornerGrips() {
    const scale = this.perPixel(), put = (type, index, point, title, glyph) => {
      const { x, y } = this.paper(point), grip = shape("g", `${type}-grip`, { "data-grip": type, "data-index": index, transform: `translate(${x} ${y}) scale(${scale})` });
      grip.innerHTML = `<title>${title}</title><circle class="hit" r="${CORNER_HIT}"/>${glyph}`;
      return Object.assign(grip, { at: point }); // where it is pressed, whatever the press itself changes (a field left)
    };
    const { walls, corners } = this.outlined, { type, index } = this.selected || {};
    return [
      ...walls.flatMap(({ name, length, split }, i) => (split && !this.adding && length * 1000 / scale >= SPLIT_LEAST ? [put("split", i, split, `One more corner on ${name.toLowerCase()}: drag it, or click`, PLUS_DISC)] : [])),
      ...corners.map(({ name, at }, i) => {
        const grip = put("corner", i, at, `${name}: drag it`, '<rect class="disc" x="-5" y="-5" width="10" height="10" rx="1.5"/>');
        grip.classList.toggle("selected", type === "corner" && index === i);
        return grip;
      }),
    ];
  }

  // ---- Between the screen, the sheet and the room --------------------------------------------------------------

  // paper is a point of the room on the sheet, perPixel how much of the sheet a pixel covers.
  paper({ x, y }) { return { x: x * 1000, y: (this.top - y) * 1000 }; }
  perPixel() {
    const box = this.svg.viewBox.baseVal, rect = this.svg.getBoundingClientRect();
    return 1 / Math.min(rect.width / box.width, rect.height / box.height);
  }

  metresPerPixel() { return this.perPixel() / 1000; }

  // planPoint is where on the plan a pointer is, at any height, and linePoint the same for what slides along a line:
  // seen from above, there is no other way to read it here.
  planPoint(clientX, clientY) {
    const { x, y } = this.paperPoint(clientX, clientY);
    return { x: x / 1000, y: this.top - y / 1000 };
  }
  linePoint(clientX, clientY) { return this.planPoint(clientX, clientY); }
  // cornerUnder is the corner of an outline whose grip would take the pointer at a point of the plan, -1 for none.
  cornerUnder(outline, at) {
    const off = outline.map((p) => Math.hypot(p.x - at.x, p.y - at.y)), least = Math.min(...off);
    return least <= CORNER_HIT * this.metresPerPixel() ? off.indexOf(least) : -1;
  }
  // wallUnder is the wall of a layout nearest the pointer, held so far (off) from the point asked about, and that point of
  // the plan ({line, point}).
  wallUnder(clientX, clientY, { walls }, off = { x: 0, y: 0 }) {
    const under = this.planPoint(clientX, clientY), point = { x: under.x - off.x, y: under.y - off.y };
    return { line: wallNear(walls, point).line, point };
  }
  paperPoint(clientX, clientY) { return new DOMPoint(clientX, clientY).matrixTransform(this.svg.getScreenCTM().inverse()); }

  // ---- What is being moved --------------------------------------------------------------------------------------

  // preview shows something being moved or put down, as the 3D view does (viewer.js, preview): what it moves where it
  // would stand, the outline of what is moved itself, the measures beside it, the grid; null to show nothing. What
  // drops not answered yet move is shown moved either way (Hands.land).
  preview(p) {
    this.shown = p;
    if (!this.svg) return;
    clearDrawing(this.svg);
    this.svg.classList.toggle("show-grid", !!p && !p.outline); // the room's outline goes by a grid of its own
    this.overlay.classList.toggle("busy", !!p);
    if (p) this.offer(null);
    const move = ({ ref, from, to }, refused) => {
      const a = this.paper(from), b = this.paper(to);
      moveDrawn(this.svg, ref, `translate(${b.x} ${b.y}) rotate(${-turnOf(from, to)}) translate(${-a.x} ${-a.y})`, refused);
    };
    for (const kept of this.kept.moves) move(kept, false);
    if (!p) return;
    for (const moved of p.moves) move(moved, !p.ok);
    for (const { corners, oval, only } of p.shapes) if (only !== "scene") this.overlay.append(this.outline(corners, oval, p.ok ? "ghost" : "ghost refused"));
    this.overlay.append(...p.labels.filter(({ only }) => only !== "scene").map((label) => this.label(label)));
  }

  // label is a measure on the sheet, a little off what it is of (at) to one side (out).
  label({ at, out, text }) {
    const { x, y } = this.paper({ x: at.x + out.x * LABEL_OFF, y: at.y + out.y * LABEL_OFF }), node = shape("text", "measure-label", { x, y });
    node.textContent = text;
    return node;
  }

  // outline is the box of something on the floor given by its corners, with oval the ellipse in it.
  outline(corners, oval, className) {
    const points = corners.map((p) => this.paper(p)), [a, b, , d] = points;
    if (!oval) return shape("polygon", className, { points: points.map(({ x, y }) => `${x},${y}`).join(" ") });
    const { x, y } = middle(points), angle = angleOf({ x: b.x - a.x, y: b.y - a.y });
    return shape("ellipse", className, { cx: x, cy: y, rx: Math.hypot(b.x - a.x, b.y - a.y) / 2, ry: Math.hypot(d.x - a.x, d.y - a.y) / 2, transform: `rotate(${angle} ${x} ${y})` });
  }

  clearPreview() { this.preview(null); }

  block(keys, { passages, walls }) {
    if (!this.svg) return;
    markBlocked(this.svg, keys);
    for (const node of this.svg.querySelectorAll(".passage, .blocked-wall")) node.remove();
    for (const { corners } of walls) this.overlay.before(this.outline(corners, false, "blocked-wall"));
    for (const corners of passages) this.overlay.before(this.outline(corners, false, "passage"));
  }


  // ---- The pointer ---------------------------------------------------------------------------------------------

  zoom(e) {
    if (!this.svg) return;
    e.preventDefault();
    const box = this.svg.viewBox.baseVal, factor = Math.exp(e.deltaY * 0.0015), at = this.paperPoint(e.clientX, e.clientY);
    this.look(`${at.x - (at.x - box.x) * factor} ${at.y - (at.y - box.y) * factor} ${box.width * factor} ${box.height * factor}`);
    this.rescaled();
  }

  // rescaled draws again what is sized in pixels when a pixel covers another part of the sheet: the handles, and what
  // is being moved with them.
  rescaled() {
    this.offer(null);
    this.mark();
    if (this.shown) this.preview(this.shown);
  }

  press(e) {
    if (!this.svg || e.button !== 0) return;
    this.wrap.focus({ preventScroll: true });
    const point = this.planPoint(e.clientX, e.clientY), grip = e.target.closest("[data-grip]"), check = e.target.closest("[data-check]");
    if (grip) {
      const { grip: type, index } = grip.dataset;
      if (index !== undefined) return this.onPress(e, { type, index: Number(index), at: grip.at }, point);
      const { run, index: own } = this.selected;
      return this.onPress(e, type === "run" ? { type, run } : { type, run, index: own }, point);
    }
    const spot = this.spot(e);
    if (spot) return this.onPress(e, spot.ref, point);
    if (check) return this.onCheck(Number(check.dataset.check));
    const ref = thingAt(e.target);
    if (ref) return this.onPress(e, ref, point);
    const side = e.target.closest("[data-side]"), wall = side && { type: "wall", index: Number(side.dataset.side) };
    if (wall && this.reshapes) return this.onPress(e, wall, point);
    return this.pan(e, wall ? () => this.onPick(wall) : this.onClear);
  }

  // next is what a click on a unit or a piece of furniture selected already (ref) goes on to: the next of those over one
  // another there, all of them in turn, so long as the clicks are in one place; null where there is no other, or it was
  // not selected.
  next(e, ref) {
    const { clientX, clientY } = e, again = this.clicked && !dragged(this.clicked, e);
    this.clicked = { clientX, clientY };
    if (!this.selected || !again && keyOf(this.selected) !== keyOf(ref)) return null;
    const under = new Map(document.elementsFromPoint(clientX, clientY).filter((node) => this.svg.contains(node)).map(thingAt).filter((of) => of?.type === "module" || of?.type === "item").map((of) => [keyOf(of), of]));
    const all = [...under.values()].sort((a, b) => a.type.localeCompare(b.type) || a.run - b.run || a.index - b.index || a.item - b.item), at = all.findIndex((of) => keyOf(of) === keyOf(this.selected));
    return all.length > 1 && at >= 0 ? all[(at + 1) % all.length] : null;
  }

  // pan moves the sheet with the pointer; a press that does not move is a click.
  pan(e, click) {
    const { x, y, width, height } = this.svg.viewBox.baseVal, scale = this.perPixel();
    const rest = () => this.wrap.classList.remove("panning");
    track(e, {
      move: (ev) => {
        this.wrap.classList.add("panning");
        this.look(`${x - (ev.clientX - e.clientX) * scale} ${y - (ev.clientY - e.clientY) * scale} ${width} ${height}`);
      },
      end: (_, moved) => {
        rest();
        if (moved) this.mark();
        else click();
      },
      cancel: rest,
    });
  }
}
