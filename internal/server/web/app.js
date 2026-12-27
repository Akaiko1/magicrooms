// The planner's page: what it asks the server, what is selected, the views and their tabs, the top bar, the keys.
// The plan and its changes are session.js and edits.js; what is done with the pointer, hands.js; the panel, the
// inspector, the finish board and the export have a module each.
import { $, download, el, group, mm, seg } from "./dom.js";
import { at, keyOf, ofRoom, refOf, spaceOf } from "./edit.js";
import { Edits, SEATS } from "./edits.js";
import { Exporter, PlanFile } from "./export.js";
import { Finishes } from "./finishes.js";
import { Hands, MoveFeedback } from "./hands.js";
import { Inspector } from "./inspector.js";
import { full, splitSpot } from "./outline.js";
import { Panel } from "./panel.js";
import { PlanView, drawn, elevationView, markBlocked, markDrawn, thingAt } from "./plan.js";
import { NO_ANSWER, Refusal, Session } from "./session.js";
import { Viewer } from "./viewer.js";

// remembered is what this browser kept of a convenience (the panel's tab, the lock, the plan being made), null for
// nothing; remember keeps it, and says whether it could: the page works without it.
function remembered(key) { try { return localStorage.getItem(key); } catch { return null; } }
function remember(key, value) { try { localStorage.setItem(key, value); return true; } catch { return false; } }

// The plans kept in this browser, one for each kind of room, the last it had here, in this tab or another: in the page
// itself only those the browser does not keep. The kitchen's is where it was before there were other rooms.
const drafts = new Map();
const draftKey = (space) => (space === KITCHEN ? "draft" : `draft:${space}`);
const drafted = (space) => drafts.get(space) ?? remembered(draftKey(space));
function keep(spec) {
  const { space } = spec, text = JSON.stringify(spec), kept = remember(draftKey(space), text);
  if (kept) drafts.delete(space);
  else drafts.set(space, text);
  return kept;
}

// post asks the server, a text as it is, and reads its answer as JSON, an arrayBuffer or text: a Refusal is what it will
// not take, another error that it does not answer.
async function post(path, body, as = "json") {
  const response = await fetch(path, body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: typeof body === "string" ? body : JSON.stringify(body) });
  if (!response.ok) {
    let message = await response.text();
    try { message = JSON.parse(message).error; } catch { /* plain text */ }
    throw response.status === 400 ? new Refusal(message) : new Error(message || response.statusText);
  }
  return response[as]();
}

// spacingOptions are the distances between the points of a cloud to choose from.
const spacingOptions = () => [0.005, 0.01, 0.02].map((spacing) => el("option", { value: spacing, textContent: `${mm(spacing)} mm` }));

const MESSAGE_MS = 5000;
const KITCHEN = "kitchen"; // the room there always is (catalog.SpaceKitchen)

// The page, as its modules see it. pickId is a number of its own for each thing selected, turn for each selection
// made; cloud is the point cloud shown ({of: its plan, count, spacing}), modelOf the plan whose model is.
const app = {
  post, tell, goTo, addOpening, toast, dragFeedback, select, setLevel, showTab, sizeView, viewAt, still, refuse, spacingOptions, gridStep, setGrid, setAdding,
  moves: new MoveFeedback(highlight, MESSAGE_MS),
  selection: null, pickId: 0, turn: 0, tab: "3d", opened: null, cloud: null, modelOf: null, checksOpen: false,
  refused: new Map(), // the plans kept of a kind of room that the planner does not take any more (lost), {kept, why} each
  grid: { on: remembered("grid") === "true", step: 0 }, // what the room's corners and walls go by (rooms.yaml, free.grid), this browser's own
  view: { display: "model", colour: "finishes", cel: false, cutaway: true, pointSize: 2.5, spacing: 0.01, locked: remembered("locked") === "true" },
};

// shown is the view on screen things are moved in, null for the elevations.
function shown() { return { "3d": app.viewer, plan: app.plan }[app.tab] || null; }
function sizeView() { return shown() || elevationView($("elevations"), app.session.layout); }

// ---- The plan ----------------------------------------------------------------------------------------------------

// accepted brings the page to a new plan. What was selected stays so, wherever it is in the plan now; what the change
// made is selected instead, unless something else has been meanwhile. Before the first one nothing can be done (inert).
function accepted({ moved, picked, change, anew, replaced }) {
  const { session, catalog: { kitchen: { edit } } } = app, was = app.selection && moved(app.selection);
  $("toast").hidden = true; // a word about the plan before this one, and its Undo, are out of date
  app.selection = was;
  if (picked && change.asked === app.turn && keyOf(picked) !== keyOf(was)) {
    app.inspector.leave();
    app.selection = picked;
    app.pickId++;
  }
  // A key or field may already be queued for this same thing on the new layout.
  if (anew || !was || app.selection !== was) app.moves.reset();
  else highlight([]);
  for (const part of document.querySelectorAll("[inert]")) part.inert = false;
  app.panel.follow(moved, session.layout);
  app.finishes.follow(moved);
  app.viewer.setRoom(session.layout, edit.grid);
  app.viewer.follow(moved, frameAt, anew);
  app.plan.follow(moved, frameAt);
  app.plan.setResult(session.result, edit, session.project);
  warn("");
  const { space } = session.spec;
  remember("space", space);
  // A plan the planner does not take stays kept, and offered, whatever plan of its kind of room comes in its place (a new
  // one, a file's, an undo to one), until something is done to that one, or until one is kept that it does take.
  if (!change.plan || change.draft) app.refused.delete(space);
  if (app.refused.has(space)) lost(space);
  else if (!keep(session.spec) && !app.forgetful) {
    app.forgetful = true;
    warn("This browser does not keep the plan for the next visit: export it to keep it");
  }
  showSpace();
  showStats();
  showChecks();
  showCorner();
  app.elevationsStale = true;
  if (app.tab === "elevations") showElevations();
  $("undo").disabled = !session.history.length;
  $("redo").disabled = !session.future.length;
  app.panel.show();
  if (app.plan.adding && full(session.layout)) setAdding(false);
  app.finishes.show();
  showSelection();
  const done = change.done || replaced && "Laid out anew: your edits were replaced";
  if (done) toast(done, { label: "Undo", act: () => session.undo() });
  refresh3D();
}

const frameAt = (ref) => app.session.layout.frameAt(ref);

// planner is how the room of the plan is planned (spaces.yaml): "kitchen", in units along the walls, or "furniture", in
// things placed freely. The page shows what is for that one alone ([data-planner]).
const planner = () => app.session.result ? app.session.layout.space.planner : KITCHEN;
function showSpace() {
  for (const node of document.querySelectorAll("[data-planner]")) node.hidden = node.dataset.planner !== planner();
  sayHints();
}

// tell says why a change was not made, when the server did say.
async function tell(asked) {
  const why = await asked;
  if (why && why !== NO_ANSWER) toast(why);
  return why;
}

// addOpening puts a new opening of a kind in a wall, a block of sockets and switches with these in it (gangs), and has it
// seen in 3D where that wall is cut away.
async function addOpening(kind, gangs = null) {
  const why = await tell(app.edits.addOpening(kind, null, gangs)), { selection: ref, session: { layout } } = app;
  if (!why && ref?.type === "opening") app.viewer.reveal(layout.walls[layout.spec.room.openings[ref.index].wall]);
}

// busy counts what is being worked on; the bar shows while anything is, once it takes a while.
let works = 0, busyTimer = 0;
function busy(on) {
  works += on ? 1 : -1;
  clearTimeout(busyTimer);
  if (!works) $("progress").hidden = true;
  else busyTimer = setTimeout(() => { $("progress").hidden = false; }, 200);
}

const SILENT = "The planner does not answer: is it still running?";
const AGAIN = "Try again";

// warn is the banner over the views, until it is closed or a change is made: "" for none. action is a way out of it.
function warn(text, action = null) {
  $("banner").hidden = !text;
  $("bannerText").textContent = text;
  $("bannerAct").hidden = !action;
  $("bannerAct").textContent = action?.label || "";
  $("bannerAct").onclick = action?.act || null;
}

// still is why nothing is moved or put down in a view (the one on screen), and the way out of it ({why, label, act});
// null when things are.
function still(view = shown()) {
  const { viewer, view: { display, locked } } = app;
  if (view !== viewer) return null;
  if (display === "points") return { why: "Points are only to look at", label: "Show the model", act: () => setView({ display: "model" }) };
  return locked ? { why: "Moving is locked in 3D", label: "Unlock", act: () => setLock(false) } : null;
}

// refuse says why a view takes nothing.
function refuse(view) {
  const { why, ...way } = still(view);
  toast(why, way);
}

// Only the current attempt owns these marks. Repaint when the set of obstacles changes.
let highlighted = "";
function highlight(refs) {
  const keys = new Set(refs.map(keyOf)), next = [...keys].join(" ");
  if (next === highlighted) return;
  highlighted = next;
  const shapes = app.session.layout.blockedShapes(refs);
  app.plan.block(keys, shapes);
  markBlocked($("elevations"), keys);
  app.viewer.block(keys, shapes);
}

// Keep the live reason separate from the last action's timed message and Undo button.
function dragFeedback(placed) {
  const node = $("moveReason"), why = placed?.why || "";
  if (node.textContent !== why) node.textContent = why;
  node.hidden = !why;
  app.moves.reset(placed?.blockers);
}

let toastTimer = 0;
function toast(message, action = null) {
  const node = $("toast");
  node.replaceChildren(el("span", { textContent: message[0].toUpperCase() + message.slice(1) }), ...(action ? [el("button", { type: "button", textContent: action.label, onclick: () => { node.hidden = true; action.act(); } })] : []));
  node.hidden = false;
  clearTimeout(toastTimer);
  const hide = () => { if (toastTimer === timer) node.hidden = true; };
  const timer = setTimeout(hide, action ? 8000 : MESSAGE_MS);
  toastTimer = timer;
  return hide;
}

// fresh is a new plan of the same kind of room in the same shape, the one before it an undo away; anew one of another kind.
const fresh = () => { const { space, room: { shape } } = app.session.spec; return { path: "/api/new", body: { space, shape } }; };
const anew = (space) => ({ path: "/api/new", body: { space, shape: spaceOf(app.catalog, space).shapes[0].id } });
const reopened = (text) => ({ path: "/api/open", body: text });
const isOf = (space) => !!app.session.result && app.session.spec.space === space;

// openFile opens a plan file in its turn: what is asked after it comes after it, however long it takes to read. One of
// another kind of room than the plan open takes the place of the plan kept of that kind: that one is opened first, for an
// undo to bring back, once the planner has taken the file; one it does not take any more is offered as a file (lost).
async function openFile(e) {
  const [file] = e.target.files, { session } = app;
  if (!file) return;
  e.target.value = "";
  const text = file.text(), space = async () => { try { return JSON.parse(await text).space || KITCHEN; } catch { return null; } };
  const asked = async () => reopened(await text);
  let of = null, kept = null;
  session.run({ draft: true, plan: async () => {
    of = await space();
    const own = !isOf(of) && drafted(of);
    if (!own) return null;
    const { path, body } = await asked();
    await post(path, body);
    return reopened(kept = own);
  } }).then((why) => refusedOf(of, kept, why));
  const why = await session.run({ done: `Opened ${file.name}`, plan: asked });
  if (why && why !== NO_ANSWER) warn(`${file.name} cannot be opened: ${why}`);
}

// refusedOf takes down that the planner does not take the plan kept of a kind of room any more, when it said why; lost
// offers that plan as a file while another is open in its place (accepted).
function refusedOf(space, kept, why) { if (kept && why && why !== NO_ANSWER) app.refused.set(space, { kept, why }); }
function lost(space) {
  const { kept, why } = app.refused.get(space);
  warn(`The plan made here last time cannot be opened: ${why}`, { label: "Save it as a file", act: () => download(`last${app.served.files[space]}`, kept) });
}

// goTo brings the plan kept of a kind of room, or else a new one, the one before it an undo away: a new one too in place of
// one kept that the planner does not take any more (refusedOf).
let going = null;
async function goTo(space) {
  const { session } = app, own = going = {}, to = (plan, draft = false) => session.run({ draft, plan: () => (own !== going || isOf(space) ? null : plan()) });
  let kept = null;
  const why = await to(() => { kept = drafted(space); return kept ? reopened(kept) : anew(space); }, true);
  if (!why || why === NO_ANSWER) return;
  refusedOf(space, kept, why);
  const none = kept ? await to(() => anew(space)) : why;
  if (!none || none === NO_ANSWER) return;
  if (session.result) toast(none);
  else unstarted(`A new plan cannot be made: ${none}`);
}

// ---- What is selected --------------------------------------------------------------------------------------------

// select selects a thing of the plan, null for none; a size being typed for the one before is taken first.
function select(ref) {
  app.inspector.leave();
  app.moves.reset();
  app.finishes.close();
  app.turn++;
  if (keyOf(ref) !== keyOf(app.selection)) app.pickId++;
  app.selection = ref;
  showSelection();
}

// showSelection marks what is selected in every view. The plan's level is brought to it once: it may be changed after.
function showSelection() {
  const { selection: ref, session: { layout }, viewer } = app;
  app.plan.select(ref);
  if (ref && !ofRoom(ref) && app.levelled !== app.pickId) setLevel(ref.type === "module" ? layout.levelOf(layout.moduleAt(ref)) : "floor");
  app.levelled = app.pickId;
  viewer.select(ref, ref?.type === "wall" ? layout.wallShape(ref.index) : ref?.type === "corner" ? layout.cornerShape(ref.index) : null);
  const island = islandOf(ref);
  viewer.setHandle(island && { type: "run", run: ref.run }, island && { ...island, z: layout.islandTop(ref.run) + 0.03 });
  markDrawn($("elevations"), ref);
  app.inspector.show();
  app.panel.showOpenings();
}

// islandOf is the middle of the island what is selected is a unit of, null when it is none of several.
function islandOf(ref) {
  const { layout, spec } = app.session;
  return ref?.type === "module" && layout.island(ref.run) ? layout.islandCentre(ref.run) : null;
}

// grips are the handles of what is selected on the plan, a unit of the level shown: its width at the end of it it grows
// at (Layout.grows; the way along that end: edge), on an island at its front, the island's own at its middle.
function grips(ref, level) {
  const { layout } = app.session;
  if (ref.type !== "module" || layout.levelOf(layout.moduleAt(ref)) !== level) return {};
  const { line, s0, s1, unit } = layout.placedAt(ref), island = islandOf(ref);
  return { width: at(line, layout.grows(ref) > 0 ? s1 : s0, island ? unit.front : (unit.gap + unit.front) / 2), edge: line.normal, island };
}

// form is the outline of the room as the plan has it to be changed by hand: each wall with its box, the place on it one
// more corner goes (split: its middle, by the grid; none where it takes none) and the corner sizes along it are measured from (from, and the way it
// goes from there), each corner; null in a catalog without such rooms (Layout.free).
function form() {
  const { layout } = app.session, { free, outline, walls } = layout;
  if (!free) return null;
  const way = layout.corner === "right" ? 1 : -1;
  return {
    corners: outline.map((at, index) => ({ at, name: layout.name({ type: "corner", index }) })),
    walls: walls.map((line, index) => {
      const s = full(layout) ? null : splitSpot(layout, index, line.length / 2, gridStep());
      return { name: layout.name({ type: "wall", index }), corners: layout.wallShape(index).corners, length: line.length, normal: line.normal, split: s === null ? null : at(line, s),
        from: at(line, layout.startAt(line, 0, 0)), way: { x: way * line.dir.x, y: way * line.dir.y } };
    }),
  };
}

// shapes says whether the room itself is what is worked on: the Room tab is open, and its walls and corners can be changed.
const shapes = () => app.opened === "room" && !!app.session.result && !!app.session.layout.free;

// gridStep is the step of the grid the room's corners and walls go by, 0 for none: it is off, or let go of (loose).
function gridStep(loose = false) { return app.grid.on && !loose ? app.grid.step : 0; }

// setGrid switches that grid on or off, or gives it another step ({on, step}).
function setGrid(change) {
  Object.assign(app.grid, change);
  remember("grid", String(app.grid.on));
  remember("gridStep", String(app.grid.step));
  app.plan.setRuled(gridStep());
  if (!app.session.result) return;
  app.panel.showGrid();
  app.inspector.show(); // what its keys do is the grid's
  sayHints();
}

// setAdding has a press by a wall on the plan put a corner there, until it is taken back: the plan is shown for it.
function setAdding(on) {
  if (on) showTab("plan");
  app.plan.setAdding(on);
  $("addCorners").setAttribute("aria-pressed", String(on));
  sayHints();
}

function setLevel(level) {
  if (app.plan.level !== level) app.plan.setLevel(level);
  for (const button of document.querySelectorAll("button[data-level]")) button.setAttribute("aria-pressed", String(button.dataset.level === level));
}

// ---- The top bar ------------------------------------------------------------------------------------------------

function showStats() {
  const { spec: { items }, result: { analysis: { summary: { area, free, worktop, base, upper, tall, triangle } } } } = app.session;
  const stat = (key, label, value, title) => el("span", { title, "data-stat": key }, el("span", { className: "label", textContent: label }), el("b", { textContent: value }));
  const floor = area ? [stat("room", "Room", `${area.toFixed(1)} m²`, "Floor area")] : [];
  if (planner() !== KITCHEN) {
    return $("stats").replaceChildren(...floor, ...(area ? [stat("free", "Free", `${free.toFixed(1)} m²`, "The floor nothing stands on")] : []),
      stat("things", "Furniture", String(items.length), "Everything in the room that is not in its walls"));
  }
  $("stats").replaceChildren(...floor, stat("worktop", "Worktop", `${worktop.toFixed(2)} m`, "Length of worktop"),
    stat("units", "Units", `${base} · ${upper} · ${tall}`, "Base units · wall cabinets and shelves · tall units and freestanding appliances"),
    ...(triangle ? [stat("triangle", "Triangle", `${triangle.toFixed(2)} m`, "Sink, hob and fridge: the work triangle's legs together")] : []));
}

function showChecks() {
  const { checks } = app.session.result.analysis, errors = checks.some((c) => c.severity === "error"), button = $("checksButton"), panel = $("checksPanel");
  button.classList.toggle("warning", checks.length > 0 && !errors);
  button.classList.toggle("error", errors);
  button.setAttribute("aria-expanded", String(app.checksOpen));
  $("checksCount").textContent = checks.length ? `${checks.length} ${checks.length === 1 ? "issue" : "issues"}` : "No issues";
  panel.hidden = !app.checksOpen;
  panel.replaceChildren(el("h3", { textContent: "Planning rules" }), ...(checks.length
    ? checks.map((check, i) => el(...(leads(check) ? ["button", { type: "button", className: `finding ${check.severity}`, onclick: () => showCheck(i) }] : ["div", { className: `finding ${check.severity}` }]),
      el("span", { className: "dot" }), el("span", { textContent: check.message })))
    : [el("p", { textContent: planner() === KITCHEN ? "The layout keeps every rule: work triangle, landings, aisles, clearances." : "The room keeps every rule: nothing in the way of anything, room to use each thing, doors and windows clear." })]));
}

// leads says whether an issue leads anywhere: to the thing it is about, or to the work triangle, drawn on the plan. One
// of what the room has not got yet does not.
const leads = (check) => !!refOf(check) || check.rule === "triangle";

// showCheck shows what an issue is about in the place of the list: a thing selected, with the issue in its inspector, or
// the work triangle.
function showCheck(i) {
  const ref = refOf(app.session.result.analysis.checks[i]);
  select(ref);
  if (!ref) showTriangle(true);
  if (!ref || app.tab === "elevations") showTab("plan");
  app.checksOpen = false;
  showChecks();
}

function showTriangle(on) {
  $("showTriangle").checked = on;
  app.plan.showTriangle(on);
}

// CORNERS are the corners of a wall sizes along it may be measured from, as seen from the room (Edits.measureFrom).
const CORNERS = ["left", "right"].map((value) => ({ value, name: value[0].toUpperCase() + value.slice(1), title: `Sizes along each wall from its ${value} corner, as seen from the room` }));

// cornerSwitch is the choice of the corner sizes are measured from, one in each view with sizes along the walls: put in
// the place of each [data-corners], all showing the plan's (showCorner).
function cornerSwitch() {
  app.corners = [...document.querySelectorAll("[data-corners]")].map((slot) => {
    const node = seg({ label: "Measured from", options: CORNERS, pick: (corner) => tell(app.edits.measureFrom(corner)) });
    slot.replaceWith(el("span", { className: "tool" }, node.label, node));
    return node;
  });
}

function showCorner() { for (const node of app.corners) node.show(app.session.layout.corner); }

// ---- The views --------------------------------------------------------------------------------------------------

const HINTS = {
  "3d": ({ display, locked }) => (display === "points" ? "As a scanner would see it · drag to turn it, scroll to zoom" :
    locked ? "Drag anywhere to turn the room · click to select" : `Drag ${planner() === KITCHEN ? "a unit" : "a thing"} to move it · drag the room to turn it · double-click a surface for its finish`),
  plan: () => shapes() ? shaping() : `Drag anything to move it · Alt for ${mm(app.catalog.kitchen.edit.fine)} mm steps · drag the sheet to pan, scroll to zoom`,
  elevations: () => "Each wall as seen from the room · click anything to select it",
};
// shaping is what the pointer does to the room on the plan.
function shaping() {
  if (app.plan.adding) return `Click a wall to put a corner there, or press and pull it out · ${gridStep() ? "Alt lets go of the grid · " : ""}Esc when done`;
  return gridStep() ? `Drag a wall or a corner: it goes by the ${mm(gridStep())} mm grid · Alt lets go of it` : "Drag a wall or a corner anywhere · Shift keeps a corner on the line of its wall";
}

// sayHints says what the pointer does in the view on screen.
function sayHints() {
  $("tabHint").textContent = HINTS[app.tab](app.view);
  $("gl").setAttribute("aria-label", `The room in 3D. ${HINTS["3d"](app.view)}`);
}

function showTab(tab) {
  if (tab !== app.tab) dragFeedback();
  app.tab = tab;
  if (tab !== "plan" && app.plan.adding) setAdding(false);
  app.tabs.show(tab);
  $("view3d").hidden = tab !== "3d";
  $("viewPlan").hidden = tab !== "plan";
  $("viewElevations").hidden = tab !== "elevations";
  sayHints();
  if (app.session.result) app.inspector.show(); // what its keys do is the view's
  if (tab === "3d") { app.viewer.resize(); load3D(); }
  if (tab === "plan") app.plan.mark(); // its handles are sized on screen
  if (tab !== "elevations") return;
  if (app.elevationsStale) showElevations();
  $("elevations").querySelector(".selected")?.scrollIntoView({ block: "nearest" });
}

function showPanel(panel) {
  app.panels.show(panel);
  for (const body of document.querySelectorAll(".panel-body")) body.hidden = body.dataset.panel !== panel;
  app.opened = panel;
  app.plan.setShaping(panel === "room");
  if (panel !== "room" && app.plan.adding) setAdding(false);
  sayHints();
  $("panel").scrollTop = 0; // where the tab before was scrolled to is nothing to this one
  remember("panel", panel);
}

// viewAt is the view at a point of the window that things can be put down in, null for none.
function viewAt(x, y) {
  const over = document.elementFromPoint(x, y);
  if (over?.closest("#view3d")) return app.viewer;
  return over?.closest("#viewPlan") ? app.plan : null;
}

// setView changes how the 3D view shows the room.
function setView(change) {
  const { view, viewer } = app, points = Object.assign(view, change).display === "points", lock = $("lock");
  for (const button of document.querySelectorAll("[data-display]")) button.setAttribute("aria-pressed", String(button.dataset.display === view.display));
  for (const button of document.querySelectorAll("[data-colour]")) button.setAttribute("aria-pressed", String(button.dataset.colour === view.colour));
  for (const tool of document.querySelectorAll(".points-only")) tool.hidden = !points;
  for (const key of ["cel", "cutaway"]) $(key).checked = view[key];
  for (const key of ["pointSize", "spacing"]) $(key).value = view[key];
  lock.disabled = points;
  lock.setAttribute("aria-pressed", String(view.locked));
  lock.title = points ? still(viewer).why : view.locked ? "Moving is locked: a drag only turns the room. Click to unlock" : "Lock moving, to turn the room without catching anything in it";
  sayHints();
  viewer.set(view);
  if (app.session.result) app.inspector.show();
  showLegend();
  load3D();
}

function setLock(locked) {
  remember("locked", String(locked));
  setView({ locked });
}

let refreshTimer = 0;
function refresh3D() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(load3D, 60);
}

// load3D shows the plan as it is in the 3D view, when that is open: its model, or its point cloud at the spacing asked
// for. loading is what the server is at; an answer to anything asked before it is not shown.
let loading = null;
async function load3D() {
  const { session: { result }, viewer, view: { display, spacing }, tab, cloud } = app, points = display === "points";
  if (tab !== "3d" || !result) return;
  const want = points ? spacing : display;
  if (points ? cloud?.of === result && cloud.spacing === spacing : app.modelOf === result) { loading = null; return; }
  if (loading?.of === result && loading.want === want) return;
  const own = loading = { of: result, want }, current = () => loading === own && app.session.result === result;
  busy(true);
  try {
    const got = await (points ? post("/api/cloud", { spec: result.spec, spacing }, "arrayBuffer") : post("/api/model", result.spec));
    if (!current()) return;
    if (points) app.cloud = { of: result, spacing, count: viewer.setCloud(got, spacing) };
    else {
      viewer.setModel(got, frameAt);
      app.modelOf = result;
      app.finishes.ahead(); // what it has and what is shown, choices not answered yet included
    }
    $("empty3d").hidden = true;
    showLegend();
  } catch (error) {
    console.error(error);
    if (current()) warn(`${SILENT} The 3D view is not of the plan as it is now.`, { label: AGAIN, act: () => { warn(""); load3D(); } });
    $("empty3d").hidden = true;
  } finally {
    busy(false);
    if (loading === own) loading = null;
  }
}

// showLegend lists the classes what is shown has, in the class colour view.
function showLegend() {
  const legend = $("legend"), present = app.viewer.classes();
  legend.hidden = app.view.colour !== "classes" || !present.size;
  legend.replaceChildren(...app.catalog.classes.filter((c) => present.has(c.key)).map((c) => el("span", {}, el("i", { style: `background:${c.colour}` }), c.name)));
}

// showElevations draws the walls' elevations, those with units or furniture first: when their tab is shown, not on every change.
function showElevations() {
  app.elevationsStale = false;
  const sheets = [...app.session.result.elevations].sort((a, b) => Number(b.runs) - Number(a.runs) || a.wall - b.wall);
  $("elevations").replaceChildren(...sheets.map(({ wall, runs, svg }) => {
    const card = el("div", { className: runs ? "elevation" : "elevation bare", innerHTML: svg }), drawing = card.querySelector("svg");
    drawing.dataset.wall = wall;
    for (const size of ["width", "height"]) drawing.removeAttribute(size);
    return card;
  }));
  markDrawn($("elevations"), app.selection);
}

// sheetOf is the wall whose elevation a thing is moved on: the one it was picked on last (app.sheet), while that draws
// it, else the first that does; undefined for none.
function sheetOf(ref) {
  const walls = [...$("elevations").querySelectorAll("svg[data-wall]")].filter((svg) => drawn(svg, ref).length).map((svg) => Number(svg.dataset.wall));
  return walls.includes(app.sheet) ? app.sheet : walls[0];
}

// ---- The keys ---------------------------------------------------------------------------------------------------

const ARROWS = { ArrowLeft: { x: -1, y: 0 }, ArrowRight: { x: 1, y: 0 }, ArrowUp: { x: 0, y: 1 }, ArrowDown: { x: 0, y: -1 } };

// along is which way an arrow pressed in a view (tab) goes along a line, 0 for neither: as it points on the plan, Left and
// Right along any line there; on an elevation, seen from the room, the wall runs from right to left.
function along({ dir }, { x, y }, tab) {
  if (tab === "elevations") return -x;
  const d = x * dir.x + y * dir.y;
  return Math.abs(d) > 0.5 ? Math.sign(d) : x;
}

// keyed is what a key asks for what is selected, null for nothing. Letters go by their place on the keyboard,
// whatever the language it types.
function keyed(e, ref) {
  const { edits, tab, session: { spec, layout } } = app, arrow = ARROWS[e.key], step = layout.cellSize(e.altKey);
  if (e.key === "Delete" || e.key === "Backspace") return () => edits.remove(ref);
  const thing = layout.thingOf(ref);
  if (e.code === "KeyR") return ofRoom(ref) ? null : (blocked) => edits.turn(ref, blocked, thing && e.shiftKey ? app.catalog.rules.turn : undefined);
  if (e.code === "KeyD") return ref.type === "module" || layout.small(ref) || thing ? () => edits.duplicate(ref) : ref.item >= 0 && spec.items[ref.item].kind in SEATS ? () => edits.addChair(ref.item) : null;
  if (!arrow || tab === "elevations" && (ref.type === "wall" || ref.type === "corner")) return null;
  const raised = ref.type === "module" ? layout.placedAt(ref).unit.kind.lowest : ref.type === "opening" ? layout.plate(spec.room.openings[ref.index]) : layout.hangs(ref);
  if (arrow.y && raised && (e.shiftKey || tab === "elevations")) return (blocked) => edits.raise(ref, arrow.y * step, blocked);
  if (ref.type === "module" && e.shiftKey) return (blocked) => edits.unit(ref, (module, lay) => ({ ...module, width: lay.nextWidth(module, arrow.x + arrow.y) }), blocked);
  // On an elevation what stands anywhere goes along the wall that is of.
  const wall = tab === "elevations" && (layout.small(ref) || thing) ? layout.walls[sheetOf(ref)] : null, by = wall && along(wall, arrow, tab) * step;
  const delta = wall ? { x: wall.dir.x * by, y: wall.dir.y * by } : { x: arrow.x * step, y: arrow.y * step };
  return (blocked) => edits.step(ref, delta, (line) => along(line, arrow, tab) * step, blocked, gridStep(e.altKey));
}

function onKey(e) {
  const typing = e.target.closest("input, select, textarea"), { session, selection, finishes } = app;
  if (document.querySelector("dialog[open]")) return;
  if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.code === "KeyS") {
    e.preventDefault();
    app.planFile.saveAs();
  } else if ((e.metaKey || e.ctrlKey) && e.code === "KeyZ" && !typing) {
    e.preventDefault();
    tell(e.shiftKey ? session.redo() : session.undo());
  } else if (e.key === "Escape") {
    if (finishes.surface) finishes.close();
    else if (app.checksOpen) { app.checksOpen = false; showChecks(); }
    else if (app.plan.adding) setAdding(false);
    else if (selection) select(null);
  } else if (selection && !typing && !e.metaKey && !e.ctrlKey) {
    const act = keyed(e, selection);
    if (!act) return;
    e.preventDefault();
    if (still()) refuse();
    else tell(act(app.hands.following ? undefined : app.moves.request(e.code)));
  }
}

// ---- Setup ------------------------------------------------------------------------------------------------------

function wire() {
  const each = (selector, act) => { for (const button of document.querySelectorAll(selector)) button.addEventListener("click", () => act(button)); };
  each("[data-tab]", ({ dataset }) => showTab(dataset.tab));
  each("button[data-panel]", ({ dataset }) => showPanel(dataset.panel));
  each("button[data-level]", ({ dataset }) => setLevel(dataset.level));
  each("[data-display]", ({ dataset }) => setView({ display: dataset.display }));
  each("[data-colour]", ({ dataset }) => setView({ colour: dataset.colour }));
  each("#undo", () => tell(app.session.undo()));
  each("#redo", () => tell(app.session.redo()));
  each("#lock", () => setLock(!app.view.locked));
  each("#topView", () => app.viewer.topView());
  each("#resetView", () => app.viewer.resetView());
  each("#planFit", () => app.plan.fit());
  each("#addCorners", () => setAdding(!app.plan.adding));
  each("#bannerClose", () => warn(""));
  each("#openPlan", () => $("openFile").click());
  each("#saveAs", () => app.planFile.saveAs());
  each("#newPlan", () => tell(app.session.run({ plan: fresh, done: "A new plan" })));
  each("#checksButton", () => { app.checksOpen = !app.checksOpen; showChecks(); });
  $("cel").addEventListener("change", () => setView({ cel: $("cel").checked }));
  $("cutaway").addEventListener("change", () => setView({ cutaway: $("cutaway").checked }));
  $("pointSize").addEventListener("input", () => setView({ pointSize: Number($("pointSize").value) }));
  $("spacing").addEventListener("change", () => setView({ spacing: Number($("spacing").value) }));
  $("showTriangle").addEventListener("change", () => showTriangle($("showTriangle").checked));
  $("showRunning").addEventListener("change", () => app.plan.showRunning($("showRunning").checked));
  $("openFile").addEventListener("change", openFile);
  $("elevations").addEventListener("click", (e) => {
    const ref = thingAt(e.target);
    if (!ref) return;
    app.sheet = Number(e.target.closest("svg[data-wall]").dataset.wall);
    select(ref);
  });
  document.addEventListener("pointerdown", (e) => {
    if (app.finishes.surface && !e.target.closest("#finishBoard, [data-surface], #gl")) app.finishes.close();
    if (app.checksOpen && !e.target.closest("#checksPanel, #checksButton")) { app.checksOpen = false; showChecks(); }
  });
  document.addEventListener("keydown", onKey);
  window.addEventListener("keyup", (e) => app.moves.release(e.code));
  window.addEventListener("blur", () => dragFeedback());
}

// tip is what the pointer is over in the 3D view, and what can be done with it.
function tip(over) {
  const node = $("pick");
  node.hidden = !over;
  if (!over) return;
  node.textContent = [over.label, over.ref ? (still() ? "click to select" : "drag to move") : wallOver(over) ? "click to change its length and corners" : over.surface && "click to change the finish"].filter(Boolean).join(" · ");
  // Beside the pointer, and all of it in the view.
  const { left, top, width, height } = $("view3d").getBoundingClientRect(), { x, y } = beside(over), { offsetWidth: w, offsetHeight: h } = node;
  Object.assign(node.style, { left: `${Math.max(8, Math.min(x - left, width - w - 8))}px`, top: `${y - top + h > height ? over.clientY - top - h - 8 : y - top}px` });
}

// wallOver is the wall of the room the pointer is over in 3D while the room itself is worked on, null for none.
const wallOver = (over) => (shapes() && !over.ref && over.class === "wall" && over.wall >= 0 ? { type: "wall", index: over.wall } : null);

const beside = ({ clientX, clientY }) => ({ x: clientX + 12, y: clientY + 12 });

async function start() {
  app.served = await post("/api/catalog");
  app.catalog = app.served.catalog;
  app.session = new Session({ post, served: app.served, accepted, busy, asking: () => app.turn, failed: () => (app.session.result ? warn(`${SILENT} The plan is as it was.`) : unstarted()) });
  app.edits = new Edits(app.session, app.catalog);
  app.hands = new Hands(app);
  app.viewer = new Viewer($("gl"), {
    onPress: (e, ref, point) => app.hands.press(e, app.viewer, ref, point),
    // A click on the room itself opens its finish, or selects the wall while the room is worked on; on a unit while moving
    // is locked it selects it.
    onPick: (over) => {
      const ref = over.ref || wallOver(over);
      select(ref);
      if (!ref && over.surface) app.finishes.open(over.surface, beside(over));
    },
    onFinish: (over) => { const target = over.surface && app.finishes.target(over.surface, over.ref); if (target) app.finishes.open(target, beside(over)); },
    onHover: tip,
    still: () => !!still(app.viewer),
  }, app.view);
  app.viewer.setClasses(app.catalog.classes);
  app.plan = new PlanView($("planWrap"), { onPress: (e, ref, point) => app.hands.press(e, app.plan, ref, point), onCheck: showCheck, onClear: () => select(null), onPick: select, grips, form, cornerSpot: (...where) => app.hands.cornerSpot(...where) });
  app.finishes = new Finishes({ catalog: app.catalog, session: app.session, viewer: app.viewer, toast, change: (surface, finish) => tell(app.edits.finish(surface, finish)), modelled: () => app.modelOf });
  $("spacing").replaceChildren(...spacingOptions());
  app.tabs = group(document.querySelector(".tabs"), "aria-selected", "tab");
  app.panels = group(document.querySelector(".panel-tabs"), "aria-selected", "panel");
  app.inspector = new Inspector(app);
  app.exporter = new Exporter(app);
  app.planFile = new PlanFile(app);
  app.panel = new Panel(app);
  showTriangle(true);
  cornerSwitch();
  const { grid } = app.catalog.shapes.find((shape) => shape.free)?.free ?? {}, kept = Number(remembered("gridStep"));
  if (grid) setGrid({ step: kept >= grid.min && kept <= grid.max ? kept : grid.default });
  wire();
  // A link may open a view: #plan (&wall: the wall units), #elevations, #3d with &cel, &points, &classes;
  // a panel: &room, &units, &finishes; and a kind of room, by its id in spaces.yaml: &bathroom.
  const link = new Set(location.hash.slice(1).split("&").filter(Boolean));
  showPanel(["room", "units", "finishes"].find((p) => link.has(p)) || remembered("panel") || "units");
  showTab(["plan", "elevations"].find((tab) => link.has(tab)) || "3d");
  if (link.has("wall")) setLevel("wall");
  setView({ cel: link.has("cel"), display: link.has("points") ? "points" : "model", colour: link.has("classes") ? "classes" : "finishes" });
  const planned = app.catalog.spaces.filter((space) => space.ready).map(({ id }) => id);
  await goTo(planned.find((id) => link.has(id)) || planned.find((id) => id === remembered("space")) || KITCHEN);
}

// unstarted says why there is no plan to show: the page is opened again to try once more.
function unstarted(why = SILENT) {
  $("empty3d").hidden = true;
  warn(why, { label: AGAIN, act: () => location.reload() });
}

start().catch((error) => {
  console.error(error);
  unstarted();
});
