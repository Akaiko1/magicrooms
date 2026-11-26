// The plan as a working surface: modules pressed are the app's to drag (the plan turns the pointer into a
// point of the floor and shows where a placement puts things), widths dragged to the sizes a module comes
// in, the table and the openings moved, the sheet panned and zoomed. One level of modules takes the
// pointer at a time: the floor units, or the wall units above them. The drawing itself is the server's,
// redrawn after each change.
import { track } from "./edit.js";

const NS = "http://www.w3.org/2000/svg";

export class PlanView {
  constructor(wrap, callbacks) {
    this.wrap = wrap;
    this.on = callbacks;
    this.selection = null;
    this.view = null;
    this.level = "floor";
    wrap.classList.add("level-floor");
    wrap.addEventListener("wheel", (e) => this.zoom(e), { passive: false });
    wrap.addEventListener("pointerdown", (e) => this.press(e));
  }

  // setResult draws a plan the server made; the zoom stays unless the room changed size.
  setResult(result, catalog) {
    this.result = result;
    this.catalog = catalog;
    const old = this.svg?.getAttribute("viewBox");
    this.wrap.innerHTML = result.plan;
    this.svg = this.wrap.querySelector("svg");
    this.svg.removeAttribute("width");
    this.svg.removeAttribute("height");
    this.sheetBox = this.svg.getAttribute("viewBox");
    if (this.view && old === this.lastSheet) this.svg.setAttribute("viewBox", this.view);
    else this.view = this.sheetBox;
    this.lastSheet = this.sheetBox;
    this.addGrid();
    this.overlay = document.createElementNS(NS, "g");
    this.svg.appendChild(this.overlay);
    this.svg.classList.toggle("hide-triangle", !this.triangle);
    this.markSelection();
  }

  // addGrid lays the room's grid of cells under the drawing, shown while something is dragged.
  addGrid() {
    const edit = this.catalog.kitchen.edit;
    const cell = edit.grid * 1000, major = cell * 10;
    const top = this.result.plan_top * 1000;
    const pattern = (id, size, stroke, width, inner) => `<pattern id="${id}" width="${size}" height="${size}" patternUnits="userSpaceOnUse" x="0" y="${top % size}">${inner || ""}<path d="M${size} 0H0V${size}" fill="none" stroke="${stroke}" stroke-width="${width}"/></pattern>`;
    const defs = document.createElementNS(NS, "defs");
    defs.innerHTML = pattern("cells", cell, "rgba(181,98,54,0.16)", 2) + pattern("cells-major", major, "rgba(181,98,54,0.32)", 4, `<rect width="${major}" height="${major}" fill="url(#cells)"/>`) +
      pattern("cells-coarse", major, "rgba(181,98,54,0.32)", 4);
    const floor = this.svg.querySelector(".floor");
    const grid = document.createElementNS(NS, "polygon");
    grid.setAttribute("class", "grid");
    grid.setAttribute("points", floor.getAttribute("points"));
    grid.setAttribute("fill", "url(#cells-major)");
    this.svg.prepend(defs);
    floor.after(grid);
  }

  fit() {
    if (!this.svg) return;
    this.view = this.sheetBox;
    this.svg.setAttribute("viewBox", this.view);
    this.markSelection();
  }

  showTriangle(on) {
    this.triangle = on;
    this.svg?.classList.toggle("hide-triangle", !on);
  }

  // setLevel gives the pointer to the floor units or to the wall units.
  setLevel(level) {
    this.level = level;
    this.wrap.classList.toggle("level-floor", level === "floor");
    this.wrap.classList.toggle("level-wall", level === "wall");
    this.markSelection();
  }

  setSelection(selection) {
    this.selection = selection;
    this.markSelection();
  }

  // markSelection highlights the selected module, item or opening, and gives a module its width grip.
  markSelection() {
    if (!this.svg) return;
    for (const el of this.svg.querySelectorAll(".selected")) el.classList.remove("selected");
    this.overlay.replaceChildren();
    const s = this.selection;
    if (!s) return;
    if (s.type === "module") {
      const group = this.svg.querySelector(`.module-group[data-run="${s.run}"][data-index="${s.index}"]`);
      group?.classList.add("selected");
      const placed = this.placed(s.run, s.index);
      // The grips are sized in pixels: only on a plan on screen.
      const onScreen = this.svg.getBoundingClientRect().width > 0;
      if (placed && group?.dataset.level === this.level && !this.kind(placed.module.kind)?.filler && onScreen) this.grip(placed);
      const island = onScreen && this.on.island(s.run);
      if (island) this.islandGrip(s.run, island);
    } else if (s.type === "item") {
      this.svg.querySelector(`.item[data-item="${s.item}"]`)?.classList.add("selected");
    } else if (s.type === "chair") {
      this.svg.querySelector(`.item[data-item="${s.item}"] .chair-group[data-chair="${s.chair}"]`)?.classList.add("selected");
    } else if (s.type === "opening") {
      this.svg.querySelector(`.opening[data-opening="${s.index}"]`)?.classList.add("selected");
    }
  }

  // Plan geometry, as the analysis has it.
  placed(run, index) {
    const a = this.result.analysis;
    return [...a.placed, ...(a.uppers || [])].find((p) => p.run === run && p.index === index);
  }
  line(run) { return this.result.analysis.lines[run]; }
  kind(id) { return this.catalog.modules.find((m) => m.id === id); }
  at(line, s, t) { return { x: line.origin.x + line.dir.x * s + line.normal.x * t, y: line.origin.y + line.dir.y * s + line.normal.y * t }; }
  sheet(p) { return { x: p.x * 1000, y: (this.result.plan_top - p.y) * 1000 }; }

  // planPoint is where on the plan (metres) a pointer is.
  planPoint(clientX, clientY) {
    if (!this.svg) return null;
    const point = this.svg.createSVGPoint();
    point.x = clientX;
    point.y = clientY;
    const local = point.matrixTransform(this.svg.getScreenCTM().inverse());
    return { x: local.x / 1000, y: this.result.plan_top - local.y / 1000 };
  }

  metresPerPixel() { return 1 / this.pxPerMetre(); }

  pxPerMetre() {
    const box = this.svg.viewBox.baseVal;
    const rect = this.svg.getBoundingClientRect();
    return Math.min(rect.width / box.width, rect.height / box.height) * 1000;
  }

  polygon(line, s0, s1, t0, t1, className) {
    const corners = [this.at(line, s0, t0), this.at(line, s1, t0), this.at(line, s1, t1), this.at(line, s0, t1)].map((p) => this.sheet(p));
    const shape = document.createElementNS(NS, "polygon");
    shape.setAttribute("class", className);
    shape.setAttribute("points", corners.map((p) => `${p.x},${p.y}`).join(" "));
    return shape;
  }

  text(point, content, className) {
    const at = this.sheet(point);
    const node = document.createElementNS(NS, "text");
    node.setAttribute("class", className);
    node.setAttribute("x", at.x);
    node.setAttribute("y", at.y);
    node.textContent = content;
    return node;
  }

  grip(placed) {
    const line = this.line(placed.run);
    const centre = this.sheet(this.at(line, placed.s1, placed.depth * 0.5));
    const circle = document.createElementNS(NS, "circle");
    circle.setAttribute("class", "grip");
    circle.setAttribute("cx", centre.x);
    circle.setAttribute("cy", centre.y);
    circle.setAttribute("r", Math.max(9 / this.pxPerMetre() * 1000, 40));
    circle.dataset.grip = "1";
    this.overlay.appendChild(circle);
  }

  // islandGrip is the handle that moves a whole island: a disc with four arrows at its middle.
  islandGrip(run, centre) {
    const at = this.sheet(centre);
    const r = 16 / this.pxPerMetre() * 1000, a = r * 0.55, h = r * 0.22;
    const group = document.createElementNS(NS, "g");
    group.setAttribute("class", "island-grip");
    group.dataset.islandGrip = String(run);
    group.innerHTML = `<title>Drag to move the island</title><circle cx="${at.x}" cy="${at.y}" r="${r}"/>` +
      `<path d="M${at.x - a} ${at.y}H${at.x + a}M${at.x} ${at.y - a}V${at.y + a}M${at.x - a + h} ${at.y - h}L${at.x - a} ${at.y}L${at.x - a + h} ${at.y + h}M${at.x + a - h} ${at.y - h}L${at.x + a} ${at.y}L${at.x + a - h} ${at.y + h}M${at.x - h} ${at.y - a + h}L${at.x} ${at.y - a}L${at.x + h} ${at.y - a + h}M${at.x - h} ${at.y + a - h}L${at.x} ${at.y + a}L${at.x + h} ${at.y + a - h}"/>`;
    this.overlay.appendChild(group);
  }

  // shiftRun shows a whole island moved by delta on the floor (null: back where it stands), chili when it
  // would not fit there.
  shiftRun(run, delta, ok = true) {
    if (!this.svg) return;
    if (delta) this.showGrid();
    else this.svg.classList.remove("show-grid");
    for (const el of this.svg.querySelectorAll(`.module-group[data-run="${run}"], .island-grip`)) {
      if (delta) el.setAttribute("transform", `translate(${delta.x * 1000} ${-delta.y * 1000})`);
      else el.removeAttribute("transform");
      el.classList.toggle("refused", !!delta && !ok);
    }
  }

  // preview draws a placement: an outline where the module lands (chili when it does not fit), the
  // modules it moves where they would go, the free stretches either side, the grid; null for none.
  preview(p) {
    this.clearPreview();
    if (!p) return;
    this.showGrid();
    for (const move of p.moves) {
      this.svg.querySelector(`.module-group[data-run="${move.run}"][data-index="${move.index}"]`)?.classList.add("dragging");
      if (move.self) continue;
      this.overlay.appendChild(this.polygon(move.to, move.to.s, move.to.s + move.width, 0, move.depth, "ghost pushed"));
    }
    this.overlay.appendChild(this.polygon(p.line, p.at, p.at + p.width, 0, p.depth, p.ok ? "ghost" : "ghost refused"));
    for (const label of p.labels) {
      this.overlay.appendChild(this.text(this.at(p.line, label.s, p.depth + 0.16), Math.round(label.length * 1000), "measure-label"));
    }
  }

  // showGrid shows the room's grid; cells under 6 pixels would be a smear to paint, so then only every
  // tenth line.
  showGrid() {
    const fine = this.catalog.kitchen.edit.grid * this.pxPerMetre() >= 6;
    this.svg.querySelector(".grid")?.setAttribute("fill", fine ? "url(#cells-major)" : "url(#cells-coarse)");
    this.svg.classList.add("show-grid");
  }

  clearPreview() {
    if (!this.svg) return;
    this.svg.classList.remove("show-grid");
    for (const el of this.svg.querySelectorAll(".dragging")) el.classList.remove("dragging");
    for (const el of this.overlay.querySelectorAll(".ghost, .measure-label")) el.remove();
  }

  // settle keeps a preview whose placement is being applied until the new plan is drawn.
  settle() {}

  zoom(e) {
    if (!this.svg) return;
    e.preventDefault();
    const box = this.svg.viewBox.baseVal;
    const factor = Math.exp(e.deltaY * 0.0015);
    const point = this.svg.createSVGPoint();
    point.x = e.clientX;
    point.y = e.clientY;
    const at = point.matrixTransform(this.svg.getScreenCTM().inverse());
    const w = box.width * factor, h = box.height * factor;
    this.view = `${at.x - (at.x - box.x) * factor} ${at.y - (at.y - box.y) * factor} ${w} ${h}`;
    this.svg.setAttribute("viewBox", this.view);
    this.markSelection();
  }

  press(e) {
    if (!this.svg || e.button !== 0) return;
    this.wrap.focus({ preventScroll: true });
    const el = e.target;
    const start = { x: e.clientX, y: e.clientY, point: this.planPoint(e.clientX, e.clientY) };
    const group = el.closest(".module-group"), item = el.closest(".item"), chair = el.closest(".chair-group"), opening = el.closest(".opening[data-opening]"), check = el.closest(".issue");
    const islandGrip = el.closest("[data-island-grip]");
    if (islandGrip) return this.on.moveIsland(e, Number(islandGrip.dataset.islandGrip), this);
    if (el.dataset.grip) return this.dragWidth(start);
    if (check) return this.on.check(Number(check.dataset.check));
    if (group && group.dataset.level === this.level) return this.on.press(e, { run: Number(group.dataset.run), index: Number(group.dataset.index) }, start.point);
    if (chair && item) return this.dragChair(start, Number(item.dataset.item), Number(chair.dataset.chair), chair);
    if (item) return this.dragItem(start, Number(item.dataset.item), item);
    if (opening) return this.dragOpening(start, Number(opening.dataset.opening), opening);
    return this.pan(start);
  }

  pan(start) {
    const box = this.svg.viewBox.baseVal;
    const origin = { x: box.x, y: box.y };
    const scale = 1000 / this.pxPerMetre();
    track(start, {
      move: (ev) => {
        this.wrap.classList.add("panning");
        this.view = `${origin.x - (ev.clientX - start.x) * scale} ${origin.y - (ev.clientY - start.y) * scale} ${box.width} ${box.height}`;
        this.svg.setAttribute("viewBox", this.view);
      },
      end: (_, moved) => {
        this.wrap.classList.remove("panning");
        if (!moved) this.on.select(null);
        else this.markSelection();
      },
      cancel: () => this.wrap.classList.remove("panning"),
    });
  }

  dragWidth(start) {
    const s = this.selection;
    const placed = this.placed(s.run, s.index);
    const kind = this.kind(placed.module.kind);
    const widths = this.on.widths(kind) || [placed.s1 - placed.s0];
    const line = this.line(s.run);
    let width = placed.s1 - placed.s0;
    const label = this.text({ x: 0, y: 0 }, "", "grip-label");
    let outline = null;
    track(start, {
      move: (ev) => {
        const point = this.planPoint(ev.clientX, ev.clientY);
        const rel = { x: point.x - line.origin.x, y: point.y - line.origin.y };
        const want = rel.x * line.dir.x + rel.y * line.dir.y - placed.s0;
        width = widths.reduce((a, b) => (Math.abs(b - want) < Math.abs(a - want) ? b : a));
        outline?.remove();
        outline = this.polygon(line, placed.s0, placed.s0 + width, 0, placed.depth, "ghost");
        const at = this.sheet(this.at(line, placed.s0 + width / 2, placed.depth + 0.22));
        label.setAttribute("x", at.x);
        label.setAttribute("y", at.y);
        label.textContent = Math.round(width * 1000);
        this.overlay.append(outline, label);
      },
      end: (_, moved) => {
        outline?.remove();
        label.remove();
        if (moved && Math.abs(width - (placed.s1 - placed.s0)) > 1e-6) this.on.resize(s, width);
      },
      cancel: () => { outline?.remove(); label.remove(); },
    });
  }

  dragItem(start, item, group) {
    const spec = this.result.spec.items[item];
    const cell = this.catalog.kitchen.edit.grid;
    let delta = { x: 0, y: 0 }, dragging = false;
    track(start, {
      move: (ev) => {
        const point = this.planPoint(ev.clientX, ev.clientY);
        const step = ev.altKey ? this.catalog.kitchen.edit.fine : cell;
        if (!dragging) { dragging = true; this.on.select({ type: "item", item }); }
        delta = { x: Math.round((point.x - start.point.x) / step) * step, y: Math.round((point.y - start.point.y) / step) * step };
        this.showGrid();
        group.setAttribute("transform", `translate(${delta.x * 1000} ${-delta.y * 1000})`);
        group.classList.toggle("refused", !this.on.tableFits(item, delta));
      },
      end: (_, moved) => {
        this.svg.classList.remove("show-grid");
        group.classList.remove("refused");
        if (!moved) return this.on.select({ type: "item", item });
        if ((delta.x || delta.y) && this.on.tableFits(item, delta)) return this.on.moveItem(item, { x: spec.x + delta.x, y: spec.y + delta.y });
        group.removeAttribute("transform");
        if (delta.x || delta.y) this.on.refused("table");
      },
      cancel: () => { this.svg.classList.remove("show-grid"); group.classList.remove("refused"); group.removeAttribute("transform"); },
    });
  }

  // dragChair moves one chair of a table over the floor in cells of the room's grid (Alt: the fine grid).
  dragChair(start, item, chair, group) {
    const cell = this.catalog.kitchen.edit.grid;
    let delta = { x: 0, y: 0 }, placed = null;
    track(start, {
      move: (ev) => {
        const point = this.planPoint(ev.clientX, ev.clientY);
        const step = ev.altKey ? this.catalog.kitchen.edit.fine : cell;
        if (!placed) this.on.select({ type: "chair", item, chair });
        delta = { x: Math.round((point.x - start.point.x) / step) * step, y: Math.round((point.y - start.point.y) / step) * step };
        placed = this.on.chairMove(item, chair, delta);
        this.showGrid();
        group.setAttribute("transform", `translate(${delta.x * 1000} ${-delta.y * 1000})`);
        group.classList.toggle("refused", !placed.ok);
      },
      end: (_, moved) => {
        this.svg.classList.remove("show-grid");
        group.classList.remove("refused");
        if (!moved) return this.on.select({ type: "chair", item, chair });
        if ((delta.x || delta.y) && placed?.ok) return this.on.moveChair(item, chair, placed.seat);
        group.removeAttribute("transform");
        if (delta.x || delta.y) this.on.refused("chair");
      },
      cancel: () => { this.svg.classList.remove("show-grid"); group.classList.remove("refused"); group.removeAttribute("transform"); },
    });
  }

  // dragOpening slides a door, a window, a radiator or the riser along its wall by the placing rule.
  dragOpening(start, index, group) {
    const opening = this.result.spec.room.openings[index];
    const dir = this.on.wallLine(opening.wall).dir;
    let offset = opening.offset;
    track(start, {
      move: (ev) => {
        const point = this.planPoint(ev.clientX, ev.clientY);
        const along = (point.x - start.point.x) * dir.x + (point.y - start.point.y) * dir.y;
        offset = this.on.slideOpening(index, opening.offset + along, this.metresPerPixel(), ev.altKey).at;
        const shift = offset - opening.offset;
        group.setAttribute("transform", `translate(${dir.x * shift * 1000} ${-dir.y * shift * 1000})`);
      },
      end: (_, moved) => {
        if (!moved) return this.on.select({ type: "opening", index });
        if (Math.abs(offset - opening.offset) > 1e-6) this.on.moveOpening(index, offset);
        else group.removeAttribute("transform");
      },
      cancel: () => group.removeAttribute("transform"),
    });
  }
}
