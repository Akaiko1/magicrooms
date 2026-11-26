// The planner's page: the form, the plan's history, the requests, and what ties the views together:
// placing units by hand (dragged in 3D or on the plan, from the units tray, by keys), the inspector.
import { Viewer, itemOf, chairOf, openingOf } from "./viewer.js";
import { PlanView } from "./plan.js";
import { Layout, apply, tidy, track, levels } from "./edit.js";

const $ = (id) => document.getElementById(id);
const mm = (metres) => Math.round(metres * 1000);
const letter = (wall) => String.fromCharCode(65 + wall);
// el makes an element: ARIA states and the role go in as attributes (as properties they would not
// reach assistive technology or the [aria-pressed] styles), the rest as properties.
const el = (tag, props = {}, ...children) => {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key.startsWith("aria-") || key === "role") node.setAttribute(key, value);
    else node[key] = value;
  }
  for (const child of children.flat()) if (child != null) node.append(child);
  return node;
};
const svgIcon = (path, viewBox = "0 0 34 28") => {
  const span = document.createElement("span");
  span.innerHTML = `<svg viewBox="${viewBox}" aria-hidden="true">${path}</svg>`;
  return span.firstChild;
};
// remember keeps a per-viewer convenience (the panel's tab); the page works without it.
const remember = (key, value) => {
  try {
    if (value === undefined) return localStorage.getItem(key);
    localStorage.setItem(key, value);
  } catch { /* no storage: nothing remembered */ }
  return null;
};

const HISTORY = 100;
const state = {
  catalog: null, spec: null, result: null, selection: null, history: [], future: [], seq: 0,
  tab: "3d", modelStale: true, cloudStale: true, checksOpen: false,
  view: { display: "model", colour: "finishes", cel: false, cutaway: true, pointSize: 2.5, spacing: 0.01 },
};

async function api(path, body, binary = false) {
  const response = await fetch(path, { method: body === undefined ? "GET" : "POST", headers: { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (!response.ok) {
    const text = await response.text();
    let message = text;
    try { message = JSON.parse(text).error; } catch { /* plain text */ }
    throw new Error(message || response.statusText);
  }
  return binary ? response.arrayBuffer() : response.json();
}

// Pictograms: shapes, layouts, openings, spaces, and the units of the tray (by module, else by row).
const SHAPE_GLYPHS = {
  rectangle: '<rect x="4" y="4" width="26" height="20"/>',
  l_shape: '<path d="M4 4h26v12h-10v8H4z"/>',
  niche: '<path d="M4 8h8V3h10v5h8v16H4z"/>',
  chamfer: '<path d="M4 4h18l8 8v12H4z"/>',
};
const LAYOUT_GLYPHS = {
  straight: '<rect x="3" y="3" width="28" height="22"/><rect class="run" x="3" y="3" width="28" height="5"/>',
  l: '<rect x="3" y="3" width="28" height="22"/><rect class="run" x="3" y="3" width="28" height="5"/><rect class="run" x="3" y="3" width="5" height="22"/>',
  u: '<rect x="3" y="3" width="28" height="22"/><rect class="run" x="3" y="3" width="28" height="5"/><rect class="run" x="3" y="3" width="5" height="22"/><rect class="run" x="26" y="3" width="5" height="22"/>',
  galley: '<rect x="3" y="3" width="28" height="22"/><rect class="run" x="3" y="3" width="28" height="5"/><rect class="run" x="3" y="20" width="28" height="5"/>',
  island: '<rect x="3" y="3" width="28" height="22"/><rect class="run" x="3" y="3" width="28" height="5"/><rect class="run" x="3" y="3" width="5" height="22"/><rect class="run" x="13" y="14" width="12" height="5"/>',
};
const LAYOUT_NAMES = { straight: "Straight", l: "L", u: "U", galley: "Galley", island: "Island" };
const OPENING_ICONS = {
  door: '<path d="M4 16V3h10v13M4 16h12"/><path d="M14 3a11 11 0 0 1 0 13" stroke-dasharray="2 2"/>',
  window: '<rect x="3" y="4" width="12" height="10"/><path d="M9 4v10M3 9h12"/>',
  radiator: '<path d="M3 6h12v8H3zM6 6v8M9 6v8M12 6v8"/>',
  riser: '<circle cx="9" cy="9" r="4"/><path d="M9 2v3M9 13v3"/>',
};
const SPACE_GLYPHS = {
  kitchen: '<path d="M2 9h16M3 9v8h14V9M5 6.5h3M12 6.5h3"/><path d="M8 12h4"/>',
  bathroom: '<path d="M2 10h16v2a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4zM5 10V4a2 2 0 0 1 4 0M6 16l-1 2M14 16l1 2"/>',
  living_room: '<path d="M3 10V7a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v3M2 10h16v5H2zM4 15v2M16 15v2"/>',
  bedroom: '<path d="M2 16V5M2 11h16v5M18 16v-5M2 13h16M5 11V8h5v3"/>',
};
const UNIT_GLYPHS = {
  drawers: '<rect x="4" y="2" width="22" height="18"/><path d="M4 7h22M4 13h22M12 4.5h6M12 10h6M12 16h6"/>',
  doors: '<rect x="4" y="2" width="22" height="18"/><path d="M15 2v18M11 5v4M19 5v4"/>',
  corner: '<path d="M3 2h24v18H3z"/><path d="M17 2v18" stroke-dasharray="2 2"/><path d="M9 5v4"/>',
  filler: '<rect x="13" y="2" width="4" height="18"/>',
  sink: '<rect x="3" y="5" width="24" height="15"/><path d="M9 5v3h12V5M15 5V2h3"/><path d="M11 12v4"/>',
  cooking: '<rect x="3" y="5" width="24" height="15"/><circle cx="10" cy="3" r="1.6"/><circle cx="20" cy="3" r="1.6"/><path d="M3 11h24M12 15.5h6"/>',
  dishwasher: '<rect x="4" y="2" width="22" height="18"/><path d="M4 6h22M12 4h6"/>',
  washer: '<rect x="4" y="2" width="22" height="18"/><circle cx="15" cy="12" r="5"/><path d="M7 5h4"/>',
  pantry: '<rect x="9" y="1" width="12" height="20"/><path d="M9 12h12M18 6v4M18 14v4"/>',
  oven_column: '<rect x="9" y="1" width="12" height="20"/><rect x="10.5" y="9" width="9" height="6"/><path d="M18 3v4"/>',
  fridge_column: '<rect x="9" y="1" width="12" height="20"/><path d="M9 9h12M18 4v3M18 11v4"/>',
  fridge: '<rect x="8" y="1" width="14" height="20" rx="1"/><path d="M8 8h14M19 3.5v3M19 10v4"/>',
  cooker: '<rect x="5" y="4" width="20" height="17"/><path d="M5 8h20"/><rect x="8" y="11" width="14" height="7"/><circle cx="10" cy="2.5" r="1.2"/><circle cx="20" cy="2.5" r="1.2"/>',
  wall_cabinet: '<rect x="4" y="1" width="22" height="12"/><path d="M15 1v12M12 10v-3M18 10v-3M2 21h26" stroke-dasharray="2 2"/>',
  wall_shelf: '<path d="M4 9h22M6 9v3M24 9v3M2 21h26" /><path d="M2 21h26" stroke-dasharray="2 2"/>',
  hood_cabinet: '<rect x="4" y="1" width="22" height="12"/><path d="M4 10h22M15 1v9"/><path d="M2 21h26" stroke-dasharray="2 2"/>',
  chimney_hood: '<path d="M12 1h6v7h-6zM6 12l6-4h6l6 4z"/><path d="M2 21h26" stroke-dasharray="2 2"/>',
  cooking_oven: '<rect x="3" y="5" width="24" height="15"/><circle cx="10" cy="3" r="1.6"/><circle cx="20" cy="3" r="1.6"/><rect x="7" y="9" width="16" height="8"/>',
  oven_microwave_column: '<rect x="9" y="1" width="12" height="20"/><rect x="10.5" y="4" width="9" height="4"/><rect x="10.5" y="10" width="9" height="6"/>',
  microwave_cabinet: '<rect x="4" y="1" width="22" height="12"/><rect x="6" y="6" width="13" height="5"/><path d="M4 5h22M2 21h26" stroke-dasharray="2 2"/>',
  table: '<rect x="4" y="7" width="22" height="9" rx="1"/><path d="M8 3v4M22 3v4M8 16v4M22 16v4"/>',
  chair: '<rect x="9" y="9" width="12" height="10" rx="1"/><path d="M9 6h12M10 19v3M20 19v3"/>',
};
const ROW_GLYPHS = {
  base: UNIT_GLYPHS.doors, tall: UNIT_GLYPHS.pantry, free: UNIT_GLYPHS.fridge, wall: UNIT_GLYPHS.wall_cabinet,
};
// The tray's groups of units, by what a unit is: storage on the floor, tall storage, appliances (wherever
// they stand or hang, by the kitchen's work zone their kind belongs to), storage on the wall. Furniture
// follows them.
const TRAY_GROUPS = [
  ["Base units", (k) => k.row === "base" && !k.holds],
  ["Tall units", (k) => k.row === "tall" && !k.holds],
  ["Appliances", (k) => !!k.holds],
  ["Wall units", (k) => k.row === "wall" && !k.holds],
];
const ZONE_NAMES = { cooking: "Cooking", washing: "Washing", cooling: "Cooling" };

// ---- History -------------------------------------------------------------------------------------------

function snapshot() { return JSON.stringify(state.spec); }

// commit changes the plan: arrange says the change is of the room or the layout, which
// lays the kitchen out anew unless it was edited by hand; edited marks a hand edit of the runs or items.
function commit(change, { arrange = false, edited = false, forceArrange = false, toast = null } = {}) {
  const before = snapshot();
  const next = structuredClone(state.spec);
  change(next);
  if (edited) next.edited = true;
  if (JSON.stringify(next) === before) return;
  state.history.push(before);
  if (state.history.length > HISTORY) state.history.shift();
  state.future = [];
  state.spec = next;
  const kind = forceArrange || (arrange && !next.edited) ? "arrange" : "build";
  request(kind);
  if (toast) showToast(toast, true);
  renderForm();
}

function undo() {
  if (!state.history.length) return;
  state.future.push(snapshot());
  state.spec = JSON.parse(state.history.pop());
  state.selection = null;
  request("build");
  renderForm();
}

function redo() {
  if (!state.future.length) return;
  state.history.push(snapshot());
  state.spec = JSON.parse(state.future.pop());
  state.selection = null;
  request("build");
  renderForm();
}

// ---- Requests ------------------------------------------------------------------------------------------

let progressTimer = 0;
async function request(kind) {
  const seq = ++state.seq;
  clearTimeout(progressTimer);
  progressTimer = setTimeout(() => { $("progress").hidden = false; }, 200);
  try {
    const result = await api(`/api/${kind}`, state.spec);
    if (seq !== state.seq) return;
    state.result = result;
    state.spec = result.spec;
    state.error = null;
    state.modelStale = state.cloudStale = true;
    keepSelection();
    renderAll();
    refresh3D();
  } catch (error) {
    if (seq !== state.seq) return;
    state.error = error.message;
    renderBanner();
  } finally {
    if (seq === state.seq) {
      clearTimeout(progressTimer);
      $("progress").hidden = true;
    }
  }
}

let refreshTimer = 0;
function refresh3D() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(load3D, 60);
}

async function load3D() {
  if (state.tab !== "3d" || !state.result) return;
  const spec = state.result.spec;
  const seq = state.seq;
  try {
    if (state.view.display === "model" && state.modelStale) {
      const model = await api("/api/model", spec);
      if (seq !== state.seq) return;
      showRoom(spec);
      viewer.setModel(model);
      renderLegend();
      state.modelStale = false;
      $("empty3d").hidden = true;
    } else if (state.view.display === "points" && state.cloudStale) {
      $("progress").hidden = false;
      const buffer = await api("/api/cloud", { spec, spacing: state.view.spacing }, true);
      if (seq !== state.seq) return;
      showRoom(spec);
      viewer.setCloud(buffer, state.view.spacing);
      state.cloudStale = false;
      state.cloudCount = new DataView(buffer).getUint32(0, true);
      state.cloudSpacing = state.view.spacing;
    }
    markViewerSelection();
  } catch (error) {
    state.error = error.message;
    renderBanner();
  } finally {
    $("progress").hidden = true;
  }
}

function showRoom(spec) {
  viewer.setOutline(state.result.analysis.outline, spec.room.height);
  viewer.setGrid(state.catalog.kitchen.edit.grid, state.catalog.kitchen.edit.grid * 10);
}

// keepSelection drops a selection the new plan no longer has.
function keepSelection() {
  const s = state.selection;
  if (!s) return;
  const spec = state.spec;
  const gone = s.type === "module" ? !spec.runs?.[s.run]?.modules?.[s.index]
    : s.type === "item" ? !spec.items?.[s.item]
    : s.type === "chair" ? !spec.items?.[s.item] || s.chair >= layout().seats(s.item).length
    : !spec.room.openings[s.index];
  if (gone) state.selection = null;
}

// ---- Rendering -----------------------------------------------------------------------------------------

function renderAll() {
  renderForm();
  renderStats();
  renderChecks();
  renderBanner();
  plan.setResult(state.result, state.catalog);
  plan.setSelection(state.selection);
  state.elevationsStale = true;
  if (state.tab === "elevations") renderElevations();
  renderInspector();
}

function renderBanner() {
  $("banner").hidden = !state.error;
  $("banner").textContent = state.error ? `Not applied: ${state.error}` : "";
}

function renderStats() {
  const s = state.result.analysis.summary;
  const stat = (key, label, value, title) => {
    const node = el("span", { title }, el("span", { className: "label", textContent: label }), el("b", { textContent: value }));
    node.dataset.stat = key;
    return node;
  };
  $("stats").replaceChildren(...[
    stat("room", "Room", `${s.area.toFixed(1)} m²`, "Floor area"),
    stat("worktop", "Worktop", `${s.worktop.toFixed(2)} m`, "Length of worktop"),
    stat("units", "Units", `${s.base} · ${s.upper} · ${s.tall}`, "Base units · wall cabinets and shelves · tall units and freestanding appliances"),
    s.triangle ? stat("triangle", "Triangle", `${s.triangle.toFixed(2)} m`, "Sink, hob and fridge: the work triangle's legs together") : null,
  ].filter(Boolean));
}

function renderChecks() {
  const checks = state.result.analysis.checks;
  const errors = checks.filter((c) => c.severity === "error").length;
  const button = $("checksButton");
  button.classList.toggle("warning", checks.length > 0 && !errors);
  button.classList.toggle("error", errors > 0);
  $("checksCount").textContent = checks.length ? `${checks.length} ${checks.length === 1 ? "issue" : "issues"}` : "No issues";
  button.setAttribute("aria-expanded", String(state.checksOpen));
  const panel = $("checksPanel");
  panel.hidden = !state.checksOpen;
  if (!state.checksOpen) return;
  panel.replaceChildren(el("h3", { textContent: "Planning rules" }));
  if (!checks.length) panel.append(el("p", { textContent: "The layout keeps every rule: work triangle, landings, aisles, clearances." }));
  checks.forEach((check, i) => {
    const row = el("button", { className: check.severity, onclick: () => focusCheck(i) }, el("span", { className: "dot" }), el("span", { textContent: check.message }));
    panel.append(row);
  });
}

function focusCheck(i) {
  const check = state.result.analysis.checks[i];
  if (check.run >= 0) select({ type: "module", run: check.run, index: check.index });
  else if (check.item >= 0 && check.chair >= 0) select({ type: "chair", item: check.item, chair: check.chair });
  else if (check.item >= 0) select({ type: "item", item: check.item });
  if (state.tab === "elevations") showTab("plan");
}

function renderForm() {
  const cat = state.catalog, spec = state.spec;
  $("planName").value = document.activeElement === $("planName") ? $("planName").value : spec.name;
  for (const button of $("spaces").children) button.setAttribute("aria-checked", String(button.dataset.space === spec.space));
  $("unitsTab").textContent = cat.spaces.find((s) => s.id === spec.space)?.name || "Units";
  for (const button of $("shapes").children) button.setAttribute("aria-checked", String(button.dataset.shape === spec.room.shape));
  for (const button of $("layouts").children) button.setAttribute("aria-checked", String(button.dataset.layout === spec.layout));
  // Sizes of the shape, then the ceiling.
  const shape = cat.shapes.find((s) => s.id === spec.room.shape);
  const sizes = $("sizes");
  const fields = [...shape.params.map((p) => ({ key: p.key, label: p.value.label, value: spec.room.sizes[p.key], min: p.value.min, max: p.value.max })),
    { key: "height", label: cat.height.label, value: spec.room.height, min: cat.height.min, max: cat.height.max }];
  if (sizes.dataset.shape !== spec.room.shape) {
    sizes.dataset.shape = spec.room.shape;
    sizes.replaceChildren(...fields.map((f) => measure(f.label, f.key, f.min, f.max, (value) => commit((next) => {
      if (f.key === "height") next.room.height = value;
      else next.room.sizes[f.key] = value;
    }, { arrange: true }))));
  }
  for (const f of fields) setMeasure(sizes, f.key, f.value);
  renderOpenings();
  const edited = spec.edited;
  $("arrange").closest(".arrange-row").classList.toggle("edited", edited);
  $("arrangeHint").textContent = edited ? "Put together by hand: room changes wait for Arrange." : "Arranged by the planner: move, add or delete any unit.";
  $("notes").replaceChildren(...(state.result?.notes || []).map((note) => el("p", { textContent: note })));
  renderFinishRows();
  renderTray();
  $("undo").disabled = !state.history.length;
  $("redo").disabled = !state.future.length;
}

// measure is a millimetre field that commits metres on change; a compact one names mm in its label.
function measure(label, key, min, max, onCommit, compact = false) {
  const input = el("input", { type: "number", inputMode: "numeric", step: 10, min: mm(min), max: mm(max), name: key });
  input.addEventListener("change", () => {
    const value = Number(input.value) / 1000;
    const bad = !(value >= min - 1e-9 && value <= max + 1e-9);
    input.setAttribute("aria-invalid", String(bad));
    input.title = bad ? `From ${mm(min)} to ${mm(max)} mm` : "";
    if (!bad) onCommit(value);
  });
  const caption = label ? el("span", { textContent: compact ? `${label}, mm` : label }) : null;
  return el("label", { className: "field" }, caption, el("span", { className: compact ? "measure compact" : "measure" }, input));
}

function setMeasure(scope, key, metres) {
  const input = scope.querySelector(`input[name="${key}"]`);
  if (input && document.activeElement !== input) {
    input.value = mm(metres);
    input.removeAttribute("aria-invalid");
  }
}

function wallOptions(selected) {
  return state.result?.analysis.walls.map((w, i) => el("option", { value: i, textContent: letter(i), selected: i === selected })) || [];
}

function renderOpenings() {
  const spec = state.spec, cat = state.catalog;
  const list = $("openings");
  const focused = document.activeElement && list.contains(document.activeElement) ? document.activeElement : null;
  if (focused && list.dataset.version === snapshot()) return;
  list.dataset.version = snapshot();
  list.replaceChildren(...spec.room.openings.map((opening, i) => {
    const kind = cat.openings[opening.kind];
    const fields = [el("label", { className: "field" }, el("span", { textContent: "Wall" }), openingWallSelect(i))];
    const sizes = openingSizes(opening.kind).map(([key, label]) => openingMeasure(i, key, label, true));
    fields.push(...sizes.slice(0, 3));
    const row = el("div", { className: "opening-row" + (state.selection?.type === "opening" && state.selection.index === i ? " selected" : "") },
      svgIcon(OPENING_ICONS[opening.kind], "0 0 18 18"),
      el("span", { className: "kind", textContent: `${kind.name} · wall ${letter(opening.wall)}` }),
      el("button", { className: "remove icon", title: `Delete the ${kind.name.toLowerCase()}`, "aria-label": `Delete the ${kind.name.toLowerCase()}`, innerHTML: "×",
        onclick: () => removeOpening(i) }),
      el("div", { className: "fields" }, fields));
    row.querySelector("svg").classList.add("kind-icon");
    if (sizes.length > 3) row.querySelector(".fields").append(el("span"), sizes[3]); // a fourth size goes on the row below, under the offset
    return row;
  }));
}

// openingSizes are the sizes of an opening of a kind: its key, a short label (the Room tab) and, where it
// is measured from somewhere, from where (the inspector).
function openingSizes(kind) {
  const sizes = [["offset", "Offset", "From the wall's start"], ["width", "Width", ""]];
  if (kind === "door" || kind === "window") sizes.push(["height", "Height", ""]);
  if (kind === "window") sizes.push(["sill", "Sill", "Above the floor"]);
  if (kind === "radiator") sizes.push(["sill", "From floor", "Its bottom, above the floor"]);
  return sizes;
}

// openingMeasure is the field of one size of an opening, taking the values its wall and the ceiling leave.
function openingMeasure(index, key, label, compact) {
  const opening = state.spec.room.openings[index];
  const length = state.result.analysis.walls[opening.wall].length, height = state.spec.room.height;
  const max = { offset: length - opening.width, width: length - opening.offset, height: height - opening.sill, sill: height - opening.height }[key];
  const field = measure(label, key, 0, Math.max(0, max), (value) => changeOpening(index, (o) => { o[key] = value; }), compact);
  field.querySelector("input").value = mm(opening[key]);
  return field;
}

// openingWallSelect moves an opening to another wall, near that wall's start.
function openingWallSelect(index) {
  const opening = state.spec.room.openings[index];
  const wall = el("select", { className: "input", title: "Wall", "aria-label": "Wall" }, wallOptions(opening.wall));
  wall.addEventListener("change", () => changeOpening(index, (o) => { o.wall = Number(wall.value); o.offset = 0.1; }));
  return wall;
}

function finishName(finish) {
  if (finish.texture) return state.catalog.textures.find((t) => t.id === finish.texture)?.name || finish.texture;
  return state.catalog.colours.find((c) => c.colour.toLowerCase() === finish.colour.toLowerCase())?.name || finish.colour.toUpperCase();
}

function chipStyle(finish) {
  if (finish.texture) {
    const texture = state.catalog.textures.find((t) => t.id === finish.texture);
    return `background-image:url(/${texture.thumb});background-color:${texture.colour}`;
  }
  return `background:${finish.colour}`;
}

function renderFinishRows() {
  for (const row of $("finishes").children) {
    const finish = state.spec.finishes[row.dataset.surface];
    row.querySelector(".chip").style.cssText = chipStyle(finish);
    row.querySelector(".name").textContent = finishName(finish);
    row.setAttribute("aria-expanded", String(board.surface === row.dataset.surface));
  }
}

// renderTray lists the units to add, each at the width it comes in, and the furniture.
function renderTray() {
  const tray = $("tray");
  if (tray.childElementCount) return;
  const tile = (glyph, name, size, title, press, add) => {
    const button = el("button", { className: "unit", title }, svgIcon(glyph, "0 0 30 22"), el("span", { className: "name", textContent: name }), el("span", { className: "size", textContent: size }));
    button.addEventListener("pointerdown", press);
    button.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); add(); } });
    return button;
  };
  const group = (name, ...rows) => el("div", { className: "tray-group" }, el("h3", { textContent: name }), rows);
  const grid = (tiles) => el("div", { className: "tray" }, tiles);
  const unitTile = (kind) => tile(UNIT_GLYPHS[kind.id] || ROW_GLYPHS[kind.row], kind.name, mm(kind.unit_width), `${kind.name}, ${mm(kind.unit_width)} mm: drag it onto a wall, or click to add it beside the unit selected`,
    (e) => trayPress(e, kind.id), () => addModule(kind.id));
  const zoneOf = (kind) => state.catalog.appliances.find((a) => a.key === kind.holds)?.value.zone;
  const table = tableModel(null), chair = state.catalog.kitchen.chair;
  tray.replaceChildren(...TRAY_GROUPS.map(([name, test]) => {
    const kinds = state.catalog.modules.filter(test);
    if (name !== "Appliances") return group(name, grid(kinds.map(unitTile)));
    return group(name, ...Object.keys(ZONE_NAMES).map((zone) => el("div", { className: "tray-zone" },
      el("span", { className: "zone", textContent: ZONE_NAMES[zone] }), grid(kinds.filter((k) => zoneOf(k) === zone).map(unitTile)))));
  }),
  group("Furniture", grid([tile(UNIT_GLYPHS.table, "Dining table", `${mm(table.width)}×${mm(table.depth)}`, `${table.name}: drag it onto the floor, or click to put it where there is room`,
    (e) => tablePress(e, table.id), () => addTable(table.id)),
  tile(UNIT_GLYPHS.chair, "Chair", `${mm(chair.width)}×${mm(chair.depth)}`, "A chair: drag it beside a table, or click to put one more at the table selected",
    chairPress, () => { const item = tableOfSelection(); if (item < 0) showToast("A chair goes with a table: put a dining table first"); else addChair(item); })])));
}

// tableModel is a dining table of the catalog: one by its id, else the one a new table comes as (the
// arrangement's, else the first).
function tableModel(id) {
  const options = state.catalog.appliances.find((a) => a.key === "dining").value.options;
  return options.find((o) => o.id === (id || state.catalog.kitchen.arrange.table)) || options[0];
}

// renderElevations draws the walls' elevations; they are drawn when their tab is shown, not on every edit.
function renderElevations() {
  state.elevationsStale = false;
  const result = state.result;
  const sheets = [...result.elevations].sort((a, b) => Number(b.runs) - Number(a.runs) || a.wall - b.wall);
  $("elevations").replaceChildren(...sheets.map((e) => {
    const card = el("div", { className: "elevation" + (e.runs ? "" : " bare") });
    card.innerHTML = e.svg;
    const svg = card.querySelector("svg");
    svg.removeAttribute("width");
    svg.removeAttribute("height");
    card.addEventListener("click", (ev) => {
      const group = ev.target.closest(".face-group");
      if (!group) return;
      const run = Number(group.dataset.run), opening = openingOf(group.dataset);
      if (run >= 0) select({ type: "module", run, index: Number(group.dataset.index) });
      else if (opening >= 0) select({ type: "opening", index: opening });
    });
    return card;
  }));
  markElevationSelection();
}

function markElevationSelection() {
  for (const g of document.querySelectorAll(".face-group.selected")) g.classList.remove("selected");
  const s = state.selection;
  const groups = s?.type === "module" ? `.face-group[data-run="${s.run}"][data-index="${s.index}"]` : s?.type === "opening" ? `.face-group[data-id="opening:${s.index}"]` : null;
  if (groups) for (const g of document.querySelectorAll(groups)) g.classList.add("selected");
}

// ---- Selection and the inspector -----------------------------------------------------------------------

function select(selection) {
  state.selection = selection;
  if (selection?.type === "module") {
    const module = state.spec.runs[selection.run]?.modules[selection.index];
    if (module) setLevel(levels(moduleKind(module.kind).row)[0] === "wall" ? "wall" : "floor");
  }
  plan.setSelection(selection);
  markViewerSelection();
  markElevationSelection();
  renderInspector();
  renderOpenings();
}

function markViewerSelection() {
  const s = state.selection;
  viewer.select(s);
  const centre = islandOf(s);
  viewer.setHandle(centre ? { ...centre, z: worktopTop() + 0.03 } : null);
}

// islandOf is the middle of the island the selection is a unit of, null when it is none.
function islandOf(s) {
  if (s?.type !== "module" || state.spec.runs[s.run]?.wall !== -1 || !state.spec.runs[s.run].modules.length) return null;
  return layout().islandCentre(s.run);
}

function worktopTop() {
  const k = state.catalog.kitchen;
  return k.base.plinth + k.base.carcass + k.worktop.thickness;
}

function moduleKind(id) { return state.catalog.modules.find((m) => m.id === id); }
// layout answers placing questions about the plan as it is now, edits the server has not answered yet
// included.
function layout() { return new Layout(state.spec, state.result.analysis, state.catalog); }

function renderInspector() {
  const box = $("inspector");
  const s = state.selection;
  if (!s || !state.result) { box.hidden = true; return; }
  box.hidden = false;
  const close = el("button", { className: "icon", "aria-label": "Close", title: "Close (Esc)", innerHTML: "×", onclick: () => select(null) });
  const header = (title, where) => el("header", {}, el("div", {}, el("h3", { textContent: title }), el("div", { className: "where", textContent: where })), close);
  const action = (label, title, onclick, danger = false) => el("button", { className: danger ? "danger" : "", textContent: label, title, onclick });
  if (s.type === "module") {
    const lay = layout();
    const run = state.spec.runs[s.run];
    const module = run.modules[s.index];
    const kind = lay.kind(module.kind);
    const where = run.wall < 0 ? "Island" : `Wall ${letter(run.wall)} · ${mm(module.at)} mm from its start`;
    const rows = [];
    const unitOf = (width, model = module.model) => ({ kind: module.kind, width, model });
    if (kind.holds) {
      const models = kind.models.map((id) => lay.model(kind, id));
      const current = lay.model(kind, module.model);
      const control = models.length > 1
        ? el("select", { className: "input", "aria-label": "Model" }, models.map((m) => el("option", { value: m.id, textContent: m.name, selected: m.id === current.id })))
        : el("div", { className: "static", textContent: current.name });
      control.addEventListener?.("change", () => {
        const width = lay.widthFor(kind, control.value, module.width);
        placeOrSay(lay.resize(s, width, control.value), unitOf(width, control.value), s);
      });
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Model" }), control));
    }
    const widths = lay.widths(kind, module.model);
    if (!widths) {
      const filler = measure("Filler width", "fillerWidth", state.catalog.kitchen.filler.min, state.catalog.kitchen.filler.max, (value) => placeOrSay(lay.resize(s, value), unitOf(value), s));
      filler.querySelector("input").value = mm(module.width);
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Width, mm" }), filler));
    } else if (widths.length > 1) {
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Width, mm" }), el("div", { className: "widths", role: "group", "aria-label": "Width" }, widths.map((w) => el("button", {
        textContent: mm(w), "aria-pressed": String(Math.abs(w - module.width) < 1e-6), onclick: () => placeOrSay(lay.resize(s, w), unitOf(w), s),
      })))));
    }
    if (run.wall >= 0) {
      const position = measure("From the wall's start", "position", 0, lay.walls[run.wall].length, (value) => placeOrSay(lay.place(lay.lineOf(s.run), kind, module.width, value, s, module.model), unitOf(module.width), s));
      position.querySelector("input").value = mm(module.at);
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Position" }), position));
    }
    const kinds = state.catalog.modules.filter((m) => m.row === kind.row);
    if (kinds.length > 1) {
      const kindSelect = el("select", { className: "input", "aria-label": "Unit" }, kinds.map((m) => el("option", { value: m.id, textContent: m.name, selected: m.id === kind.id })));
      kindSelect.addEventListener("change", () => {
        const next = lay.kind(kindSelect.value);
        const model = next.models?.includes(module.model) ? module.model : undefined;
        const allowed = lay.widths(next, model);
        const width = allowed ? (allowed.some((w) => Math.abs(w - module.width) < 1e-6) ? module.width : nearest(allowed, module.width)) : Math.min(Math.max(module.width, state.catalog.kitchen.filler.min), state.catalog.kitchen.filler.max);
        placeOrSay(lay.place(lay.lineOf(s.run), next, width, module.at, s, model), { kind: next.id, width, model }, s);
      });
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Unit" }), kindSelect));
    }
    const surfaces = kind.row === "wall" ? (kind.front === "none" && kind.holds ? [] : ["wall_fronts"]) : kind.front === "none" ? [] : kind.row === "base" ? ["fronts", "worktop"] : ["fronts"];
    if (surfaces.length) {
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Finish" }), el("div", { className: "finish-chips" }, surfaces.map((surface) => {
        const finish = state.spec.finishes[surface];
        const name = state.catalog.finishes.find((f) => f.key === surface).value.name;
        const chip = el("button", { className: "finish-chip", title: `${name}: ${finishName(finish)}` }, el("span", { className: "chip" }), el("span", {}, el("span", { className: "surface", textContent: name }), el("span", { className: "name", textContent: finishName(finish) })));
        chip.querySelector(".chip").style.cssText = chipStyle(finish);
        chip.addEventListener("click", (e) => { const r = e.currentTarget.getBoundingClientRect(); openBoard(surface, { x: r.left - 356, y: r.top - 8 }); });
        return chip;
      }))));
    }
    if (run.wall < 0) {
      rows.push(el("div", { className: "row" }, el("span", { textContent: "Island" }),
        el("div", { className: "actions island-actions" },
          action("Turn 90°", "Turn the island a quarter round its middle (R)", () => turnIsland(s.run)),
          action("Delete island", "Delete the island with all its units", () => deleteIsland(s.run), true)),
        el("p", { className: "hint", textContent: "Drag the ✥ on the island to move it." })));
    }
    const issues = state.result.analysis.checks.filter((c) => c.run === s.run && c.index === s.index);
    box.replaceChildren(
      header(`${kind.name} · ${mm(module.width)}`, where),
      el("div", { className: "actions" },
        action("Duplicate", "Duplicate it beside itself (D)", () => duplicateModule(s)),
        action("Delete", "Delete it (⌫)", () => removeModule(s), true)),
      ...rows,
      ...issues.map((c) => el("div", { className: "issue " + c.severity, textContent: c.message })),
      el("p", { className: "keys", innerHTML: `Drag it anywhere along the walls · <kbd>←</kbd><kbd>→</kbd> ${mm(state.catalog.kitchen.edit.grid)} mm · <kbd>⇧</kbd>+<kbd>←</kbd><kbd>→</kbd> width · <kbd>Alt</kbd> while dragging: ${mm(state.catalog.kitchen.edit.fine)} mm steps` }),
    );
  } else if (s.type === "item") {
    const item = state.spec.items[s.item];
    const current = tableModel(item.model);
    const models = state.catalog.appliances.find((a) => a.key === "dining").value.options;
    const modelSelect = el("select", { className: "input", "aria-label": "Model" }, models.map((m) => el("option", { value: m.id, textContent: m.name, selected: m.id === current.id })));
    // Another model comes with its own chairs.
    modelSelect.addEventListener("change", () => commit((next) => { next.items[s.item].model = modelSelect.value; next.items[s.item].chairs = null; }, { edited: true }));
    const issues = state.result.analysis.checks.filter((c) => c.item === s.item && c.chair < 0);
    box.replaceChildren(
      header("Dining table", current.name),
      el("div", { className: "actions" },
        action("Turn 90°", "Turn it with its chairs (R)", () => rotateItem(s.item)),
        action("Add a chair", "One more chair where there is room at it", () => addChair(s.item)),
        action("Delete", "Delete it with its chairs (⌫)", () => removeItem(s.item), true)),
      el("div", { className: "row" }, el("span", { textContent: "Model" }), modelSelect),
      ...issues.map((c) => el("div", { className: "issue " + c.severity, textContent: c.message })),
      el("p", { className: "keys", innerHTML: `Drag it anywhere, its chairs with it · <kbd>←</kbd><kbd>↑</kbd><kbd>→</kbd><kbd>↓</kbd> ${mm(state.catalog.kitchen.edit.grid)} mm · <kbd>R</kbd> turn` }),
    );
  } else if (s.type === "chair") {
    const count = layout().seats(s.item).length;
    const issues = state.result.analysis.checks.filter((c) => c.item === s.item && c.chair === s.chair);
    box.replaceChildren(
      header("Chair", `${s.chair + 1} of ${count} at the table`),
      el("div", { className: "actions" },
        action("Turn 90°", "Turn it (R)", () => turnChair(s.item, s.chair)),
        action("One more", "One more chair where there is room at the table (D)", () => addChair(s.item)),
        action("Delete", "Delete it (⌫)", () => removeChair(s.item, s.chair), true)),
      ...issues.map((c) => el("div", { className: "issue " + c.severity, textContent: c.message })),
      el("p", { className: "keys", innerHTML: `Drag it anywhere: beside the table it turns to face it · <kbd>←</kbd><kbd>↑</kbd><kbd>→</kbd><kbd>↓</kbd> ${mm(state.catalog.kitchen.edit.grid)} mm · <kbd>R</kbd> turn` }),
    );
  } else {
    const opening = state.spec.room.openings[s.index];
    const rows = [el("div", { className: "row" }, el("span", { textContent: "Wall" }), openingWallSelect(s.index))];
    for (const [key, label, what] of openingSizes(opening.kind)) {
      rows.push(el("div", { className: "row" }, el("span", { textContent: key === "offset" ? "Position" : label }), openingMeasure(s.index, key, what, false)));
    }
    box.replaceChildren(
      header(state.catalog.openings[opening.kind].name, `Wall ${letter(opening.wall)} · ${mm(opening.offset)} mm from its start`),
      el("div", { className: "actions" }, action("Delete", "Delete it (⌫)", () => removeOpening(s.index), true)),
      ...rows,
      el("p", { className: "keys", innerHTML: `Drag it along its wall, in 3D or on the plan · <kbd>←</kbd><kbd>→</kbd> ${mm(state.catalog.kitchen.edit.grid)} mm · <kbd>Alt</kbd> while dragging: ${mm(state.catalog.kitchen.edit.fine)} mm steps` }),
    );
  }
}

function nearest(widths, want) { return widths.reduce((a, b) => (Math.abs(b - want) < Math.abs(a - want) ? b : a)); }

// ---- Placing units -------------------------------------------------------------------------------------

// heights are the bottom and top of a unit of a kind (with a model), for its outline in 3D.
function heights(lay, kind, model) {
  const k = state.catalog.kitchen;
  const worktop = k.base.plinth + k.base.carcass + k.worktop.thickness;
  const wallBottom = worktop + k.wall_cabinet.above_worktop, topLine = wallBottom + k.wall_cabinet.height;
  switch (kind.row) {
    case "tall": return [0, topLine];
    case "free": return [0, lay.model(kind, model).height];
    case "wall": return kind.holds === "hood" && kind.front === "none" ? [worktop + k.hood.above_electric, state.spec.room.height] : [wallBottom, topLine];
    default: return [0, worktop];
  }
}

// previewOf is what a view draws of a placement: where the unit lands, the units it moves (itself among
// them when it was placed already) from one line's place to another's, the measures either side.
function previewOf(lay, placed, { kind, width, model, from }) {
  const [z0, z1] = heights(lay, kind, model);
  const moves = placed.moves.map((m) => {
    const line = lay.lineOf(m.run);
    return { run: m.run, index: m.index, width: m.width, depth: lay.depth(m.kind, m.model), from: { ...line, s: m.s0 }, to: { ...line, s: m.at } };
  });
  if (from) {
    const module = state.spec.runs[from.run].modules[from.index];
    moves.push({ run: from.run, index: from.index, self: true, width, depth: lay.depth(kind, model), from: { ...lay.lineOf(from.run), s: module.at }, to: { ...placed.line, s: placed.at } });
  }
  return { ok: placed.ok, ghost: !from, line: placed.line, at: placed.at, width, depth: lay.depth(kind, model), z0, z1,
    labelZ: kind.row === "wall" ? z0 - 0.06 : Math.min(z1, worktopTop()) + 0.05, labels: placed.labels, moves };
}

// dragTo places a unit for the pointer over a view and shows it there. On the plan the unit goes to the
// wall nearest the pointer. In 3D, where a pointer moving across the screen also moves towards or away
// from the camera, it slides along the wall it is on (the pointer read on that wall's face) and goes to
// another wall only when the pointer is over that wall's row. In both, a floor unit over open floor
// starts an island there. drag.line is the wall or island it is on.
function dragTo(view, lay, args, ev, drag) {
  const floor = view.planPoint(ev.clientX, ev.clientY, args.height);
  let point = floor, line = null;
  const level = levels(args.kind.row)[0];
  // Over open floor (read where the pointer meets the floor itself) the unit starts an island.
  const ground = view === viewer ? view.planPoint(ev.clientX, ev.clientY, 0) : floor;
  const open = ground && lay.openFloor(ground, args.kind, args.model);
  if (open) point = ground;
  else if (view === viewer && drag.line) {
    const depth = lay.depth(args.kind, args.model);
    const other = floor && lay.target(floor, level, depth);
    const here = floor && lay.local(drag.line, floor);
    const onOwn = here && here.t >= (drag.line.wall < 0 ? -lay.islandBack() : 0) && here.t <= depth && here.s >= 0 && here.s <= drag.line.length;
    if (other && other.line.key !== drag.line.key && other.away === 0 && !onOwn) line = other.line; // a corner's square is both walls'
    else {
      line = drag.line;
      point = viewer.wallPoint(ev.clientX, ev.clientY, line, depth) || floor;
    }
  }
  if (!point) return null;
  const placed = lay.drag({ ...args, point, line, metresPerPixel: view.metresPerPixel(point, args.height), fine: ev.altKey });
  if (placed) drag.line = placed.island ? null : placed.line; // a new island's line is no run's yet
  view.preview(placed && previewOf(lay, placed, args));
  return placed;
}

// land ends a drag over a view: the unit goes where it was shown, or back with a word why.
function land(view, placed, module, from) {
  if (placed?.ok) {
    view.settle();
    place(placed, module, from);
    return;
  }
  view?.clearPreview();
  if (placed) showToast(`No room there for ${moduleKind(module.kind).name.toLowerCase()} ${mm(module.width)}`);
}

// pressModule follows a press on a placed unit in a view: a click selects it, a drag moves it.
function pressModule(e, from, point, view, height) {
  const lay = layout();
  const module = state.spec.runs[from.run]?.modules[from.index];
  if (!module) return false;
  const kind = lay.kind(module.kind);
  const grab = point ? lay.local(lay.lineOf(from.run), point).s - module.at : module.width / 2;
  const drag = { line: lay.lineOf(from.run) };
  let placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => { placed = dragTo(view, lay, { kind, width: module.width, model: module.model, from, grab, height }, ev, drag); },
    end: (_, moved) => {
      if (!moved) { view.clearPreview(); select({ type: "module", ...from }); return; }
      land(view, placed, { kind: module.kind, width: module.width, model: module.model }, from);
    },
    cancel: () => view.clearPreview(),
  });
  return true;
}

// trayPress follows a unit taken from the tray: dropped on a wall in 3D or on the plan it goes there, a
// click adds it beside the unit selected.
function trayPress(e, kindId) {
  if (e.button !== 0) return;
  e.preventDefault();
  const lay = layout();
  const kind = lay.kind(kindId), width = kind.unit_width;
  const [z0, z1] = heights(lay, kind);
  const chip = el("div", { className: "drag-chip", textContent: `${kind.name} · ${mm(width)}` });
  const drag = { line: null };
  let view = null, placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      if (!chip.isConnected) document.body.appendChild(chip);
      chip.style.left = `${ev.clientX}px`;
      chip.style.top = `${ev.clientY}px`;
      const over = document.elementFromPoint(ev.clientX, ev.clientY);
      const next = state.tab === "3d" && over?.closest("#view3d") ? viewer : state.tab === "plan" && over?.closest("#viewPlan") ? plan : null;
      if (view !== next) { view?.clearPreview(); drag.line = null; }
      view = next;
      if (view === plan) setLevel(levels(kind.row)[0] === "wall" ? "wall" : "floor");
      placed = view ? dragTo(view, lay, { kind, width, from: null, grab: width / 2, height: (z0 + z1) / 2 }, ev, drag) : null;
      chip.classList.toggle("over", !!view);
    },
    end: (_, moved) => {
      chip.remove();
      if (!moved) return addModule(kindId);
      if (view) land(view, placed, { kind: kindId, width }, null);
    },
    cancel: () => { chip.remove(); view?.clearPreview(); },
  });
}

// place applies a placement to the plan and selects the unit.
function place(placed, module, from) {
  let selection = null;
  commit((next) => { selection = apply(next, placed, module, from); }, { edited: true });
  if (selection) select(selection);
}

// placeOrSay applies a placement made from the inspector or a key, or says why not; the inspector then
// shows the unit as it still is, not the choice refused.
function placeOrSay(placed, module, from) {
  if (placed?.ok) return place(placed, module, from);
  showToast(`No room for ${moduleKind(module.kind).name.toLowerCase()} ${mm(module.width)} there`);
  renderInspector();
}

// addModule adds a unit of a kind where it fits: beside the unit selected, else along the walls.
function addModule(kindId) {
  const lay = layout();
  const kind = lay.kind(kindId), width = kind.unit_width;
  const placed = lay.spot(kind, width, state.selection);
  if (!placed) return showToast(`No free wall left for ${kind.name.toLowerCase()} ${mm(width)}`);
  place(placed, { kind: kindId, width }, null);
}

function removeModule(s) {
  const name = moduleKind(state.spec.runs[s.run].modules[s.index].kind).name;
  commit((next) => { next.runs[s.run].modules.splice(s.index, 1); tidy(next, null); }, { edited: true, toast: `${name} deleted` });
  select(null);
}

function duplicateModule(s) {
  const module = state.spec.runs[s.run].modules[s.index];
  const lay = layout();
  const placed = lay.spot(lay.kind(module.kind), module.width, s, module.model);
  if (!placed) return showToast("No room beside it for another");
  place(placed, { kind: module.kind, width: module.width, model: module.model }, null);
}

function nudgeModule(s, step) {
  const module = state.spec.runs[s.run].modules[s.index];
  placeOrSay(layout().nudge(s, step * state.catalog.kitchen.edit.grid), { kind: module.kind, width: module.width, model: module.model }, s);
}

function stepWidth(s, step) {
  const module = state.spec.runs[s.run].modules[s.index];
  const lay = layout();
  const widths = lay.widths(lay.kind(module.kind), module.model);
  if (!widths) return;
  const i = widths.findIndex((w) => Math.abs(w - module.width) < 1e-6);
  const width = widths[Math.min(widths.length - 1, Math.max(0, i + step))];
  if (width !== module.width) placeOrSay(lay.resize(s, width), { kind: module.kind, width, model: module.model }, s);
}

// rotateItem turns a table a quarter round its middle, its chairs with it, where they fit turned.
function rotateItem(item) {
  if (!layout().tableFits(item, { x: 0, y: 0 }, 90)) return showToast("No room to turn the table with its chairs there");
  commit((next) => { next.items[item].angle = (next.items[item].angle + 90) % 360; }, { edited: true });
}

function removeItem(item) {
  commit((next) => { next.items.splice(item, 1); }, { edited: true, toast: "Table deleted" });
  select(null);
}

// tablePress follows a dining table taken from the tray: dropped on the floor in 3D or on the plan it
// stands there (its middle on the room's grid) if it stands clear; a click puts it where there is room.
function tablePress(e, model) {
  if (e.button !== 0) return;
  e.preventDefault();
  const lay = layout();
  const table = tableModel(model);
  const chip = el("div", { className: "drag-chip", textContent: `${table.name}` });
  let view = null, placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      if (!chip.isConnected) document.body.appendChild(chip);
      chip.style.left = `${ev.clientX}px`;
      chip.style.top = `${ev.clientY}px`;
      const over = document.elementFromPoint(ev.clientX, ev.clientY);
      const next = state.tab === "3d" && over?.closest("#view3d") ? viewer : state.tab === "plan" && over?.closest("#viewPlan") ? plan : null;
      if (view !== next) view?.clearPreview();
      view = next;
      const point = view?.planPoint(ev.clientX, ev.clientY, 0);
      placed = point ? lay.newTable(table.id, point) : null;
      view?.preview(placed && { ok: placed.ok, ghost: true, line: placed.line, at: 0, width: table.width, depth: table.depth, z0: 0, z1: table.height, labelZ: table.height, labels: [], moves: [] });
      chip.classList.toggle("over", !!view);
    },
    end: (_, moved) => {
      chip.remove();
      if (!moved) return addTable(table.id);
      view?.clearPreview();
      if (placed?.ok) putTable(table.id, placed.centre);
      else if (placed) showToast(TABLE_REFUSED);
    },
    cancel: () => { chip.remove(); view?.clearPreview(); },
  });
}

// addTable puts a dining table of a model where there is room, nearest the room's middle.
function addTable(model) {
  const spot = layout().tableSpot(model);
  if (!spot) return showToast("No floor left for the table");
  putTable(model, spot.centre);
}

function putTable(model, centre) {
  let item = 0;
  commit((next) => { next.items.push({ kind: "dining", model, x: centre.x, y: centre.y, angle: 0 }); item = next.items.length - 1; }, { edited: true });
  select({ type: "item", item });
}

function moveItem(item, to) {
  commit((next) => { next.items[item].x = to.x; next.items[item].y = to.y; }, { edited: true });
}

// ---- Chairs: each stands at its table, in the table's frame, and moves on its own --------------------------

const TABLE_REFUSED = "The table and its chairs would stand on the units or outside the room there";
const CHAIR_REFUSED = "The chair would stand on the units, on another chair or outside the room there";

// changeSeats commits a change of a table's chairs: from then on the plan file lists them.
function changeSeats(item, change, toast = null) {
  const seats = layout().seats(item);
  change(seats);
  commit((next) => { next.items[item].chairs = seats; }, { edited: true, toast });
}

function moveChair(item, chair, seat) { changeSeats(item, (seats) => { seats[chair] = seat; }); }

function turnChair(item, chair) {
  const lay = layout();
  const seat = lay.seats(item)[chair];
  const turned = { ...seat, facing: (seat.facing + 90) % 360 };
  if (!lay.chairFits(item, chair, turned)) return showToast("No room to turn the chair there");
  moveChair(item, chair, turned);
}

// removeChair deletes a chair; a selected one after it at the same table keeps its selection.
function removeChair(item, chair) {
  const s = state.selection;
  changeSeats(item, (seats) => seats.splice(chair, 1), "Chair deleted");
  if (s?.type === "chair" && s.item === item) select(s.chair === chair ? null : { ...s, chair: s.chair - (s.chair > chair ? 1 : 0) });
}

// addChair puts one more chair at a table where there is room, pushed in and facing it.
function addChair(item) {
  const seat = layout().chairSpot(item);
  if (!seat) return showToast("No room for another chair at the table");
  putChair(item, seat);
}

function putChair(item, seat) {
  let chair = 0;
  changeSeats(item, (seats) => { chair = seats.push(seat) - 1; });
  select({ type: "chair", item, chair });
}

// tableOfSelection is the table a new chair goes to: the one selected or of the chair selected, else the
// first; -1 without one.
function tableOfSelection() {
  const s = state.selection;
  if ((s?.type === "item" || s?.type === "chair") && state.spec.items[s.item]) return s.item;
  return state.spec.items.length ? 0 : -1;
}

// pressChair follows a press on a chair in 3D: a click selects it, a drag moves it over the floor in cells
// of the room's grid (Alt: the fine grid), chili where it would not stand clear.
function pressChair(e, item, chair) {
  const lay = layout();
  if (!lay.seats(item)[chair]) return false;
  const start = viewer.planPoint(e.clientX, e.clientY, 0);
  if (!start) return false;
  let delta = { x: 0, y: 0 }, placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      const at = viewer.planPoint(ev.clientX, ev.clientY, 0);
      if (!at) return;
      if (!placed) select({ type: "chair", item, chair });
      const step = ev.altKey ? state.catalog.kitchen.edit.fine : state.catalog.kitchen.edit.grid;
      delta = { x: Math.round((at.x - start.x) / step) * step, y: Math.round((at.y - start.y) / step) * step };
      placed = lay.chairMove(item, chair, delta);
      viewer.shiftChair(item, chair, delta, placed.ok);
    },
    end: (_, moved) => {
      if (!moved) return select({ type: "chair", item, chair });
      if ((delta.x || delta.y) && placed?.ok) return moveChair(item, chair, placed.seat);
      viewer.shiftChair(item, chair, null);
      if (delta.x || delta.y) showToast(CHAIR_REFUSED);
    },
    cancel: () => viewer.shiftChair(item, chair, null),
  });
  return true;
}

// chairPreview is what a view draws of a chair taken from the tray: its outline where it would stand.
function chairPreview(placed) {
  const chair = state.catalog.kitchen.chair, [a, b, , d] = placed.corners;
  const dir = { x: (b.x - a.x) / chair.width, y: (b.y - a.y) / chair.width }, normal = { x: (d.x - a.x) / chair.depth, y: (d.y - a.y) / chair.depth };
  return { ok: placed.ok, ghost: true, line: { origin: a, dir, normal }, at: 0, width: chair.width, depth: chair.depth, z0: 0, z1: chair.back, labelZ: chair.back, labels: [], moves: [] };
}

// chairPress follows a chair taken from the tray: dropped on the floor in 3D or on the plan it joins the
// table nearest it there if it stands clear; a click puts one more at the table selected (or the first).
function chairPress(e) {
  if (e.button !== 0) return;
  e.preventDefault();
  const lay = layout();
  const chip = el("div", { className: "drag-chip", textContent: "Chair" });
  let view = null, placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      if (!chip.isConnected) document.body.appendChild(chip);
      chip.style.left = `${ev.clientX}px`;
      chip.style.top = `${ev.clientY}px`;
      const over = document.elementFromPoint(ev.clientX, ev.clientY);
      const next = state.tab === "3d" && over?.closest("#view3d") ? viewer : state.tab === "plan" && over?.closest("#viewPlan") ? plan : null;
      if (view !== next) view?.clearPreview();
      view = next;
      const point = view?.planPoint(ev.clientX, ev.clientY, 0);
      placed = point ? lay.chairAt(point) : null;
      view?.preview(placed && chairPreview(placed));
      chip.classList.toggle("over", !!view);
    },
    end: (_, moved) => {
      chip.remove();
      view?.clearPreview();
      const table = tableOfSelection();
      if (table < 0) return showToast("A chair goes with a table: put a dining table first");
      if (!moved) return addChair(table);
      if (placed?.ok) putChair(placed.item, placed.seat);
      else if (placed) showToast(CHAIR_REFUSED);
    },
    cancel: () => { chip.remove(); view?.clearPreview(); },
  });
}

// ---- Doors, windows, radiators and the riser ------------------------------------------------------------

// A flat opening's outline, in 3D, stands this far out of its wall while it is dragged.
const OPENING_OUTLINE_DEPTH = 0.05;

function changeOpening(index, change) {
  commit((next) => change(next.room.openings[index]), { arrange: true });
}

function moveOpening(index, offset) { changeOpening(index, (o) => { o.offset = offset; }); }

function nudgeOpening(index, step) {
  const placed = layout().nudgeOpening(index, step * state.catalog.kitchen.edit.grid);
  if (Math.abs(placed.at - state.spec.room.openings[index].offset) > 1e-6) moveOpening(index, placed.at);
}

// removeOpening deletes an opening; a selected one after it in the list keeps its selection.
function removeOpening(index) {
  const name = state.catalog.openings[state.spec.room.openings[index].kind].name;
  const s = state.selection;
  commit((next) => { next.room.openings.splice(index, 1); }, { arrange: true, toast: `${name} deleted` });
  if (s?.type === "opening") select(s.index === index ? null : { type: "opening", index: s.index - (s.index > index ? 1 : 0) });
}

// openingPreview is what the 3D view draws of an opening sliding along its wall: its outline where it
// lands and the measures from it to the wall's ends.
function openingPreview(placed) {
  const opening = state.spec.room.openings[placed.index];
  const [z0, z1] = opening.kind === "riser" ? [0, state.spec.room.height] : [opening.sill, opening.sill + opening.height];
  const depth = opening.kind === "riser" ? opening.width : opening.kind === "radiator" ? state.catalog.openings.radiator.depth : OPENING_OUTLINE_DEPTH;
  return { ...placed, ghost: true, depth, z0, z1, labelZ: (z0 + z1) / 2, moves: [] };
}

// pressOpening follows a press on a door, a window, a radiator or the riser in 3D: a click selects it, a
// drag slides it along its wall (the pointer read on the wall's face), by the same rule as on the plan.
function pressOpening(e, index, point) {
  const lay = layout();
  const opening = state.spec.room.openings[index];
  if (!opening) return false;
  const line = lay.walls[opening.wall];
  const grab = lay.local(line, point).s - opening.offset;
  let placed = null;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      const at = viewer.wallPoint(ev.clientX, ev.clientY, line, 0);
      if (!at) return;
      placed = lay.slideOpening(index, lay.local(line, at).s - grab, viewer.metresPerPixel(at, point.z), ev.altKey);
      viewer.preview(openingPreview(placed));
    },
    end: (_, moved) => {
      if (!moved) return select({ type: "opening", index });
      if (placed && Math.abs(placed.at - opening.offset) > 1e-6) {
        viewer.settle();
        moveOpening(index, placed.at);
      } else viewer.clearPreview();
    },
    cancel: () => viewer.clearPreview(),
  });
  return true;
}

// moveIsland follows a drag of an island's handle: the whole island moves over the floor in cells of the
// room's grid (Alt: the fine grid), chili where it would not stand clear in the room.
function moveIsland(e, run, view) {
  const lay = layout();
  const height = view === viewer ? worktopTop() : 0;
  const start = view.planPoint(e.clientX, e.clientY, height);
  const origin = state.spec.runs[run].origin, angle = state.spec.runs[run].angle;
  if (!start) return;
  let delta = { x: 0, y: 0 }, fits = true;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      const at = view.planPoint(ev.clientX, ev.clientY, height);
      if (!at) return;
      const step = ev.altKey ? state.catalog.kitchen.edit.fine : state.catalog.kitchen.edit.grid;
      delta = { x: Math.round((at.x - start.x) / step) * step, y: Math.round((at.y - start.y) / step) * step };
      fits = lay.islandFits(run, { origin: { x: origin.x + delta.x, y: origin.y + delta.y }, angle });
      view.shiftRun(run, delta, fits);
    },
    end: (_, moved) => {
      if (!moved || !delta.x && !delta.y) { view.shiftRun(run, null); return; }
      if (!fits) {
        view.shiftRun(run, null);
        showToast("The island would not stand clear there: inside the room, off the other units");
        return;
      }
      commit((next) => { next.runs[run].origin = { x: origin.x + delta.x, y: origin.y + delta.y }; }, { edited: true });
    },
    cancel: () => view.shiftRun(run, null),
  });
}

function turnIsland(run) {
  const lay = layout();
  const turned = lay.turned(run);
  if (!lay.islandFits(run, turned)) return showToast("No room to turn the island where it stands");
  commit((next) => Object.assign(next.runs[run], turned), { edited: true });
}

function deleteIsland(run) {
  commit((next) => { next.runs.splice(run, 1); }, { edited: true, toast: "Island deleted" });
  select(null);
}

// pressItem follows a press on a table or one of its chairs in 3D: a drag moves the table over the floor
// in cells of the room's grid.
function pressItem(e, item, point) {
  const lay = layout();
  const spec = state.spec.items[item];
  if (!spec) return false;
  const height = 0;
  const start = viewer.planPoint(e.clientX, e.clientY, height) || point;
  let delta = { x: 0, y: 0 }, dragging = false;
  track({ x: e.clientX, y: e.clientY }, {
    move: (ev) => {
      const at = viewer.planPoint(ev.clientX, ev.clientY, height);
      if (!at) return;
      if (!dragging) { dragging = true; select({ type: "item", item }); }
      const step = ev.altKey ? state.catalog.kitchen.edit.fine : state.catalog.kitchen.edit.grid;
      delta = { x: Math.round((at.x - start.x) / step) * step, y: Math.round((at.y - start.y) / step) * step };
      viewer.shiftItem(item, delta, lay.tableFits(item, delta));
    },
    end: (_, moved) => {
      if (!moved) return select({ type: "item", item });
      if ((delta.x || delta.y) && lay.tableFits(item, delta)) return moveItem(item, { x: spec.x + delta.x, y: spec.y + delta.y });
      viewer.shiftItem(item, null);
      if (delta.x || delta.y) showToast(TABLE_REFUSED);
    },
    cancel: () => viewer.shiftItem(item, null),
  });
  return true;
}

// ---- The finish board ----------------------------------------------------------------------------------

const board = { surface: null };

function openBoard(surface, anchor) {
  board.surface = surface;
  const cat = state.catalog;
  const info = cat.finishes.find((f) => f.key === surface).value;
  const current = state.spec.finishes[surface];
  const node = $("finishBoard");
  const hover = el("div", { className: "board-hover" });
  const describe = (text, credit) => hover.replaceChildren(el("span", { textContent: text }), credit ? el("span", { className: "credit", textContent: ` · ${credit}` }) : null);
  const preview = (finish) => {
    if (!finish) return viewer.previewFinish(surface, null);
    if (finish.texture) {
      const t = cat.textures.find((x) => x.id === finish.texture);
      viewer.previewFinish(surface, { colour: t.colour, file: t.file, size: t.size_m });
    } else viewer.previewFinish(surface, { colour: finish.colour });
  };
  const choose = (finish) => {
    viewer.previewFinish(surface, null);
    commit((next) => { next.finishes[surface] = finish; });
    closeBoard();
  };
  const tile = (finish, title, credit, style) => {
    const pressed = (finish.texture || null) === (current.texture || null) && (finish.colour || "").toLowerCase() === (current.colour || "").toLowerCase();
    const button = el("button", { className: "tile", title, "aria-label": title, "aria-pressed": String(pressed), onclick: () => choose(finish) });
    button.style.cssText = style;
    button.addEventListener("pointerenter", () => { preview(finish); describe(title, credit); });
    button.addEventListener("focus", () => { preview(finish); describe(title, credit); });
    return button;
  };
  const textures = cat.textures.filter((t) => t.use === info.use);
  const custom = el("input", { type: "color", value: current.colour || textures[0]?.colour || "#ffffff", "aria-label": "Any colour" });
  const hex = el("input", { type: "text", value: (current.colour || "").toUpperCase(), placeholder: "#RRGGBB", "aria-label": "Colour code", spellcheck: false });
  custom.addEventListener("input", () => { hex.value = custom.value.toUpperCase(); preview({ colour: custom.value }); });
  custom.addEventListener("change", () => choose({ colour: custom.value }));
  hex.addEventListener("change", () => { if (/^#[0-9a-f]{6}$/i.test(hex.value)) choose({ colour: hex.value.toLowerCase() }); });
  const tiles = el("div", { className: "tiles" }, textures.map((t) => tile({ texture: t.id }, t.name, `${t.licence} · ${new URL(t.source).hostname.replace("www.", "")}`, chipStyle({ texture: t.id }))));
  const colours = el("div", { className: "tiles colours" }, cat.colours.map((c) => tile({ colour: c.colour }, c.name, c.colour.toUpperCase(), `background:${c.colour}`)));
  for (const group of [tiles, colours]) group.addEventListener("pointerleave", () => { preview(null); describe(finishName(current)); });
  node.replaceChildren(...[
    el("header", {}, el("b", { textContent: info.name }), el("span", { textContent: finishName(current) })),
    textures.length ? el("div", { className: "board-label", textContent: "Textures" }) : null,
    textures.length ? tiles : null,
    el("div", { className: "board-label", textContent: "Plain colour" }),
    colours,
    el("div", { className: "custom-colour" }, custom, hex, el("span", { className: "hint", textContent: "any colour" })),
    hover,
  ].filter(Boolean));
  describe(finishName(current));
  node.hidden = false;
  const rect = node.getBoundingClientRect();
  const x = Math.min(anchor.x, window.innerWidth - rect.width - 12), y = Math.min(anchor.y, window.innerHeight - rect.height - 12);
  node.style.left = `${Math.max(12, x)}px`;
  node.style.top = `${Math.max(12, y)}px`;
  renderFinishRows();
  (node.querySelector('.tile[aria-pressed="true"]') || node.querySelector(".tile"))?.focus({ preventScroll: true });
}

function closeBoard() {
  if (!board.surface) return;
  viewer.previewFinish(board.surface, null);
  board.surface = null;
  $("finishBoard").hidden = true;
  renderFinishRows();
}

// ---- Toast ---------------------------------------------------------------------------------------------

let toastTimer = 0;
function showToast(message, withUndo) {
  const toast = $("toast");
  toast.replaceChildren(...[el("span", { textContent: message }), withUndo ? el("button", { textContent: "Undo", onclick: () => { undo(); toast.hidden = true; } }) : null].filter(Boolean));
  toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { toast.hidden = true; }, 5000);
}

// ---- Tabs ----------------------------------------------------------------------------------------------

const TAB_HINTS = {
  "3d": "Drag a unit to move it · drag the room to turn · double-click a surface for its finish",
  plan: "Drag units along the walls · the grid shows while you drag · Alt for 10 mm steps",
  elevations: "Each wall as seen from the room · click a unit to select it",
};

function showTab(tab) {
  state.tab = tab;
  for (const button of document.querySelectorAll('[role="tab"][data-tab]')) button.setAttribute("aria-selected", String(button.dataset.tab === tab));
  $("view3d").hidden = tab !== "3d";
  $("viewPlan").hidden = tab !== "plan";
  $("viewElevations").hidden = tab !== "elevations";
  $("tabHint").textContent = TAB_HINTS[tab];
  if (tab === "3d") { viewer.resize(); load3D(); }
  if (tab === "plan") plan.fit();
  if (tab === "elevations" && state.elevationsStale && state.result) renderElevations();
}

function showPanel(panel) {
  for (const button of document.querySelectorAll(".panel-tabs [data-panel]")) button.setAttribute("aria-selected", String(button.dataset.panel === panel));
  for (const body of document.querySelectorAll(".panel-body")) body.hidden = body.dataset.panel !== panel;
  remember("panel", panel);
}

function setLevel(level) {
  plan.setLevel(level);
  for (const button of document.querySelectorAll("button[data-level]")) button.setAttribute("aria-pressed", String(button.dataset.level === level));
}

// ---- Setup ---------------------------------------------------------------------------------------------

const viewer = new Viewer($("gl"), {
  onPress: (e, info, point) => {
    if (info.run >= 0) return pressModule(e, { run: info.run, index: info.index }, point, viewer, Math.max(0.05, point.z));
    if (chairOf(info)) {
      const [item, chair] = chairOf(info).split(":").map(Number);
      return pressChair(e, item, chair);
    }
    if (itemOf(info) >= 0) return pressItem(e, itemOf(info), point);
    if (openingOf(info) >= 0) return pressOpening(e, openingOf(info), point);
    return false;
  },
  onPick: (pick) => {
    closeBoard();
    select(null);
    if (pick?.surface && pick.run < 0) openBoard(pick.surface, { x: pick.clientX + 12, y: pick.clientY + 12 });
  },
  onFinish: (pick) => { if (pick.surface) openBoard(pick.surface, { x: pick.clientX + 12, y: pick.clientY + 12 }); },
  onHandle: (e) => { if (state.selection?.type === "module") moveIsland(e, state.selection.run, viewer); },
  onHover: (hover) => {
    const tip = $("pick");
    if (!hover) { tip.hidden = true; return; }
    const rect = $("view3d").getBoundingClientRect();
    tip.hidden = false;
    const movable = hover.run >= 0 || itemOf(hover) >= 0 || openingOf(hover) >= 0;
    tip.textContent = movable ? `${hover.label} · drag to move` : hover.surface ? `${hover.label} · click to change the finish` : hover.label;
    tip.style.left = `${hover.clientX - rect.left}px`;
    tip.style.top = `${hover.clientY - rect.top}px`;
  },
});

const plan = new PlanView($("planWrap"), {
  select,
  check: focusCheck,
  press: (e, from, point) => pressModule(e, from, point, plan, 0),
  widths: (kind) => layout().widths(kind),
  resize: (s, width) => placeOrSay(layout().resize(s, width), { kind: state.spec.runs[s.run].modules[s.index].kind, width }, s),
  moveItem,
  island: (run) => islandOf({ type: "module", run }),
  tableFits: (item, delta) => layout().tableFits(item, delta),
  chairMove: (item, chair, delta) => layout().chairMove(item, chair, delta),
  moveChair,
  refused: (what) => showToast(what === "chair" ? CHAIR_REFUSED : TABLE_REFUSED),
  moveIsland,
  moveOpening,
  slideOpening: (index, x, metresPerPixel, fine) => layout().slideOpening(index, x, metresPerPixel, fine),
  wallLine: (wall) => layout().walls[wall],
});

function buildForm() {
  const cat = state.catalog;
  $("spaces").replaceChildren(...cat.spaces.map((space) => {
    const button = el("button", { className: "space", role: "radio", disabled: !space.ready,
      title: space.ready ? `Plan a ${space.name.toLowerCase()}` : `${space.name}: next, after the kitchen`,
      onclick: () => { if (space.ready && state.spec.space !== space.id) commit((next) => { next.space = space.id; }, { forceArrange: true }); } },
    svgIcon(SPACE_GLYPHS[space.id] || SPACE_GLYPHS.kitchen, "0 0 20 20"), el("span", { textContent: space.name }), space.ready ? null : el("span", { className: "soon", textContent: "next" }));
    button.dataset.space = space.id;
    return button;
  }));
  $("shapes").replaceChildren(...cat.shapes.map((shape) => {
    const button = el("button", { className: "glyph", role: "radio", title: shape.name, onclick: () => {
      if (state.spec.room.shape === shape.id) return;
      commit((next) => {
        next.room.shape = shape.id;
        next.room.sizes = Object.fromEntries(shape.params.map((p) => [p.key, p.value.default]));
        next.room.openings = shape.openings.map((o) => ({ ...defaultOpening(o.kind), wall: o.wall, offset: o.offset }));
        next.runs = [];
        next.items = [];
        next.edited = false;
      }, { forceArrange: true });
    } }, svgIcon(SHAPE_GLYPHS[shape.id]), el("span", { textContent: shape.name }));
    button.dataset.shape = shape.id;
    return button;
  }));
  $("layouts").replaceChildren(...state.layouts.map((name) => {
    const button = el("button", { className: "glyph", role: "radio", title: `${LAYOUT_NAMES[name]} layout`, onclick: () => {
      const edited = state.spec.edited;
      commit((next) => { next.layout = name; next.edited = false; }, { forceArrange: true, toast: edited ? "Laid out anew: your edits were replaced" : null });
    } }, svgIcon(LAYOUT_GLYPHS[name]), el("span", { textContent: LAYOUT_NAMES[name] }));
    button.dataset.layout = name;
    return button;
  }));
  $("addOpening").replaceChildren(...Object.keys(OPENING_ICONS).map((kind) => el("button", {
    textContent: `+ ${cat.openings[kind].name}`, onclick: () => commit((next) => next.room.openings.push({ ...defaultOpening(kind), wall: 0, offset: 0.1 }), { arrange: true }),
  })));
  $("finishes").replaceChildren(...cat.finishes.map(({ key, value }) => {
    const row = el("button", { className: "finish-row", "aria-haspopup": "dialog", "aria-expanded": "false", onclick: (e) => {
      if (board.surface === key) return closeBoard();
      const rect = e.currentTarget.getBoundingClientRect();
      openBoard(key, { x: rect.right + 8, y: rect.top - 8 });
    } }, el("span", { className: "chip" }), el("span", {}, el("span", { className: "surface", textContent: value.name }), el("span", { className: "name" })));
    row.dataset.surface = key;
    return row;
  }));
}

function defaultOpening(kind) {
  const k = state.catalog.openings[kind];
  return { kind, wall: 0, offset: 0, width: k.width, height: k.height, sill: k.sill };
}

// key handles the keys of the selection, in 3D and on the plan alike.
function key(e) {
  const s = state.selection;
  if (!s || state.tab === "elevations") return false;
  const arrow = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: 1, ArrowDown: -1 }[e.key];
  if (s.type === "module") {
    if (arrow && e.shiftKey) stepWidth(s, arrow);
    else if (e.key === "ArrowLeft" || e.key === "ArrowRight") nudgeModule(s, arrow);
    else if (e.key === "Delete" || e.key === "Backspace") removeModule(s);
    else if (e.key.toLowerCase() === "d") duplicateModule(s);
    else if (e.key.toLowerCase() === "r" && state.spec.runs[s.run].wall === -1) turnIsland(s.run);
    else return false;
  } else if (s.type === "item") {
    const nudge = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[e.key];
    const item = state.spec.items[s.item];
    const step = state.catalog.kitchen.edit.grid;
    if (nudge) {
      const delta = { x: nudge[0] * step, y: nudge[1] * step };
      if (layout().tableFits(s.item, delta)) moveItem(s.item, { x: item.x + delta.x, y: item.y + delta.y });
      else showToast(TABLE_REFUSED);
    } else if (e.key.toLowerCase() === "r") rotateItem(s.item);
    else if (e.key === "Delete" || e.key === "Backspace") removeItem(s.item);
    else return false;
  } else if (s.type === "chair") {
    const nudge = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[e.key];
    const step = state.catalog.kitchen.edit.grid;
    if (nudge) {
      const placed = layout().chairMove(s.item, s.chair, { x: nudge[0] * step, y: nudge[1] * step });
      if (placed.ok) moveChair(s.item, s.chair, placed.seat);
      else showToast(CHAIR_REFUSED);
    } else if (e.key.toLowerCase() === "r") turnChair(s.item, s.chair);
    else if (e.key.toLowerCase() === "d") addChair(s.item);
    else if (e.key === "Delete" || e.key === "Backspace") removeChair(s.item, s.chair);
    else return false;
  } else if (s.type === "opening") {
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") nudgeOpening(s.index, arrow);
    else if (e.key === "Delete" || e.key === "Backspace") removeOpening(s.index);
    else return false;
  } else return false;
  return true;
}

function wire() {
  for (const button of document.querySelectorAll('[role="tab"][data-tab]')) button.addEventListener("click", () => showTab(button.dataset.tab));
  for (const button of document.querySelectorAll(".panel-tabs [data-panel]")) button.addEventListener("click", () => showPanel(button.dataset.panel));
  for (const button of document.querySelectorAll("button[data-level]")) button.addEventListener("click", () => setLevel(button.dataset.level));
  $("arrange").addEventListener("click", () => {
    const edited = state.spec.edited;
    commit((next) => { next.edited = false; next.runs = []; }, { forceArrange: true, toast: edited ? "Laid out anew: your edits were replaced" : null });
  });
  $("clear").addEventListener("click", () => commit((next) => { next.runs = []; }, { edited: true, toast: "Every unit taken off the walls" }));
  $("planName").addEventListener("change", () => commit((next) => { next.name = $("planName").value.trim() || "kitchen"; }));
  $("undo").addEventListener("click", undo);
  $("redo").addEventListener("click", redo);
  $("checksButton").addEventListener("click", () => { state.checksOpen = !state.checksOpen; renderChecks(); });
  for (const button of document.querySelectorAll("[data-display]")) button.addEventListener("click", () => setView({ display: button.dataset.display }));
  for (const button of document.querySelectorAll("[data-colour]")) button.addEventListener("click", () => setView({ colour: button.dataset.colour }));
  $("cel").addEventListener("change", () => setView({ cel: $("cel").checked }));
  $("cutaway").addEventListener("change", () => setView({ cutaway: $("cutaway").checked }));
  $("pointSize").addEventListener("input", () => setView({ pointSize: Number($("pointSize").value) }));
  $("spacing").addEventListener("change", () => { state.cloudStale = true; setView({ spacing: Number($("spacing").value) }); });
  $("topView").addEventListener("click", () => viewer.topView());
  $("resetView").addEventListener("click", () => viewer.resetView());
  $("planFit").addEventListener("click", () => plan.fit());
  $("showTriangle").addEventListener("change", () => plan.showTriangle($("showTriangle").checked));
  plan.showTriangle(true);
  $("openFile").addEventListener("change", openFile);
  $("exportButton").addEventListener("click", openExport);
  $("exportForm").addEventListener("submit", saveFiles);
  document.addEventListener("pointerdown", (e) => {
    if (board.surface && !e.target.closest("#finishBoard, .finish-row, .finish-chip, #gl")) closeBoard();
    if (state.checksOpen && !e.target.closest("#checksPanel, #checksButton")) { state.checksOpen = false; renderChecks(); }
  });
  document.addEventListener("keydown", (e) => {
    const typing = e.target.closest("input, select, textarea");
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z" && !typing) { e.preventDefault(); e.shiftKey ? redo() : undo(); return; }
    if (e.key === "Escape") { if (board.surface) closeBoard(); else if (state.selection) select(null); return; }
    if (typing || e.metaKey || e.ctrlKey || e.target.closest("button, [role=tab]") && (e.key === " " || e.key === "Enter")) return;
    if (key(e)) e.preventDefault();
  });
}

function setView(change) {
  Object.assign(state.view, change);
  for (const button of document.querySelectorAll("[data-display]")) button.setAttribute("aria-pressed", String(button.dataset.display === state.view.display));
  for (const button of document.querySelectorAll("[data-colour]")) button.setAttribute("aria-pressed", String(button.dataset.colour === state.view.colour));
  for (const tool of document.querySelectorAll(".points-only")) tool.hidden = state.view.display !== "points";
  viewer.set(state.view);
  renderLegend();
  load3D();
}

// renderLegend lists the classes the kitchen has, in the class colour view.
function renderLegend() {
  const legend = $("legend");
  const present = new Set((viewer.model?.objects || []).map((o) => o.class));
  legend.hidden = state.view.colour !== "classes" || !present.size;
  legend.replaceChildren(...state.catalog.classes.filter((c) => present.has(c.key)).map((c) => el("span", {}, el("i", { style: `background:${c.colour}` }), c.name)));
}

async function openFile(e) {
  const file = e.target.files[0];
  e.target.value = "";
  if (!file) return;
  try {
    const spec = upgrade(JSON.parse(await file.text()));
    const result = await api("/api/build", spec);
    state.history.push(snapshot());
    state.future = [];
    state.spec = result.spec;
    state.result = result;
    state.selection = null;
    state.modelStale = state.cloudStale = true;
    state.error = null;
    renderAll();
    refresh3D();
    showToast(`Opened ${file.name}`, true);
  } catch (error) {
    state.error = `${file.name}: ${error.message}`;
    renderBanner();
  }
}

// upgrade brings a plan file of an earlier planner to this one: units side by side from where their run
// started, the appliance models the plan chose for the whole kitchen given to its units and its table.
// Wall cabinets that earlier plans only implied are not made up: Arrange or the tray adds them.
function upgrade(spec) {
  const chosen = spec.appliances || {};
  for (const run of spec.runs || []) {
    let at = run.from ?? 0;
    for (const module of run.modules || []) {
      if (module.at === undefined) { module.at = at; at += module.width; }
      const kind = moduleKind(module.kind);
      if (kind?.holds && !module.model && kind.models.includes(chosen[kind.holds])) module.model = chosen[kind.holds];
      delete module.upper;
    }
    delete run.from;
    delete run.to;
  }
  for (const item of spec.items || []) if (!item.model) item.model = chosen.dining && chosen.dining !== "none" ? chosen.dining : tableModel(null).id;
  spec.space ??= "kitchen";
  delete spec.appliances;
  return spec;
}

function openExport() {
  $("savedFiles").hidden = true;
  updateEstimate();
  $("exportDialog").showModal();
}

function updateEstimate() {
  const form = $("exportForm");
  const spacing = Number(form.elements.spacing.value);
  const estimate = state.cloudCount ? Math.round(state.cloudCount * (state.cloudSpacing / spacing) ** 2) : null;
  $("cloudEstimate").textContent = estimate ? `about ${(estimate / 1e6).toFixed(1)} million points` : "";
}

async function saveFiles(e) {
  if (e.submitter?.value === "cancel") return;
  e.preventDefault();
  const form = $("exportForm");
  const formats = [...form.querySelectorAll('input[name="format"]:checked')].map((input) => input.value);
  const box = $("savedFiles");
  const button = $("saveButton");
  button.disabled = true;
  button.textContent = "Saving…";
  try {
    const saved = await api("/api/save", { spec: state.spec, formats, spacing: Number(form.elements.spacing.value) });
    box.className = "saved";
    box.replaceChildren(el("div", { textContent: `${saved.files.length} files saved` }), el("div", { className: "folder", textContent: saved.folder }),
      ...saved.files.map((f) => el("div", {}, el("a", { href: f.url, download: f.name, textContent: f.name }), ` · ${(f.size / 1024 / 1024).toFixed(f.size > 1e6 ? 1 : 2)} MB`)));
  } catch (error) {
    box.className = "saved failed";
    box.textContent = error.message;
  } finally {
    box.hidden = false;
    button.disabled = false;
    button.textContent = "Save files";
  }
}

async function start() {
  const { catalog, layouts } = await api("/api/catalog");
  state.catalog = catalog;
  state.layouts = layouts;
  viewer.setClasses(catalog.classes);
  buildForm();
  wire();
  $("exportForm").elements.spacing.addEventListener("change", updateEstimate);
  // A link may open a view: #plan (&wall: the wall units), #elevations, #3d with &cel, &points, &classes;
  // and a panel: &room, &units, &finishes.
  const link = new Set(location.hash.slice(1).split("&").filter(Boolean));
  showPanel(["room", "units", "finishes"].find((p) => link.has(p)) || remember("panel") || "units");
  showTab(["plan", "elevations"].find((tab) => link.has(tab)) || "3d");
  if (link.has("wall")) setLevel("wall");
  if (link.has("cel")) $("cel").checked = true;
  setView({ cel: link.has("cel"), display: link.has("points") ? "points" : "model", colour: link.has("classes") ? "classes" : "finishes" });
  const result = await api("/api/new", { shape: catalog.shapes[0].id });
  state.spec = result.spec;
  state.result = result;
  renderAll();
  refresh3D();
}

start().catch((error) => {
  state.error = error.message;
  renderBanner();
});
