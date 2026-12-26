// The finishes: what one is called and looks like, the buttons that show a surface's, and the board to pick one
// from. A texture may be recoloured: it keeps its grain, joints and pattern.
import { $, el, entry, fieldNote, seg } from "./dom.js";
import { finishIn, ownerIn, ownerOf, ownerRef, owners, ownTarget, parseTarget } from "./edit.js";
import { finished } from "./edits.js";

// textureURL is where the image of a texture is: the catalog's own file, or it recoloured to a tint.
export const textureURL = ({ texture, file, tint }) => (tint ? `/tinted/${tint.slice(1)}/${encodeURIComponent(texture)}` : fileURL(file));
const fileURL = (file) => `/${file.split("/").map(encodeURIComponent).join("/")}`;

const CLEAR = 12; // px the board keeps clear round it
const PICK_WAIT = 120; // ms a colour stands still under the pointer before its recoloured image is asked for
const COLOUR = /^#[0-9a-f]{6}$/i;
const ORIGINAL = "The texture's own colour"; // the tile that takes a texture's tint off
const same = (a, b) => (a || "").toLowerCase() === (b || "").toLowerCase();
const alike = (a, b) => (a?.texture || "") === (b?.texture || "") && same(a?.colour, b?.colour); // two finishes

// The board, the buttons and the room work on a target: the plan's finish of a surface, or one a unit or a piece of
// furniture has of its own (edit.js, ownTarget); "surface" below is that target.
export class Finishes {
  // change(surface, how) gives a surface another finish, how(finish) of the one it has by then (Edits.finish), and
  // answers with a promise of null, or of why it did not; modelled() is the result the 3D view's model is of, null
  // before one.
  constructor({ catalog, session, viewer, toast, change, modelled }) {
    Object.assign(this, { catalog, session, viewer, toast, change, modelled });
    this.surface = null;
    // scope is what a button of a thing's surface and a double click on one in the room change: "one", that thing's own
    // finish; "all", the plan's, for every one (target).
    this.scope = "one";
    // asked are the choices made not answered yet, each a surface and what it does to its finish (how), in the order
    // made (choose); trying makes what is being tried on the board's surface (preview).
    this.asked = [];
    this.trying = null;
    this.chips = new Set();
    // The keys of the board are its own: Delete in it is not for what is selected in the room. Escape closes it, and undo
    // is the plan's everywhere.
    $("finishBoard").addEventListener("keydown", (e) => { if (e.key !== "Escape" && !e.metaKey && !e.ctrlKey) e.stopPropagation(); });
  }

  // planned is the plan with the choices not answered yet made on it in the order made, as the plan will make them
  // (finished): one for this thing alone, or one for all, which takes every thing's own finish of its surface away.
  // One of a thing gone is left out, as the plan leaves it. shown is a surface's finish as the room, its button and the
  // board show it: the planned one. A choice sets what it sets, so one taken and not yet answered shows the same.
  planned() {
    const { spec } = this.session;
    if (!this.asked.length) return spec;
    if (this.made?.spec !== spec || this.made.asked !== this.asked) {
      const out = structuredClone(spec);
      for (const { target, how } of this.asked) if (!parseTarget(target).owner || ownerIn(out, parseTarget(target).owner)) finished(out, target, how);
      this.made = { spec, asked: this.asked, out };
    }
    return this.made.out;
  }
  shown(surface) { return finishIn(this.planned(), surface); }
  // has says whether the plan has the surface of a target: another kind of room has others.
  has(target) { return parseTarget(target).surface in this.session.spec.finishes; }
  texture(id) { return this.catalog.textures.find((t) => t.id === id); }
  // colourOf is the colour a finish shows: its own, else its texture's (every one has one: catalog.go).
  colourOf({ texture, colour }) { return colour || this.texture(texture).colour; }
  surfaceName(target) { const { surface } = parseTarget(target); return this.catalog.finishes.find((f) => f.key === surface).value.name; }
  // target is what a surface of a thing of the plan (ref; none: the room's) changes, as scope says: that thing's own
  // finish where it shows the surface (Layout.ownTargetOf), or the plan's. For this one alone, none where the thing has
  // no such surface though others may (Layout.ownable): the plan's would undo theirs. The backsplash and the room's
  // surfaces are the plan's alone.
  target(surface, ref) {
    const lay = this.session.layout;
    if (this.scope !== "one" || !ownerOf(ref)) return surface;
    return lay.ownTargetOf(surface, ref) || (lay.ownable(surface) ? null : surface);
  }
  // owned says whether a target is a thing's own finish that it has, or is about to (planned).
  owned(target) {
    const { surface, owner } = parseTarget(target);
    return !!owner && !!ownerIn(this.planned(), owner)?.finishes?.[surface];
  }
  // title is what the board calls a target: its surface, and whose where it is one's own; label what its button does,
  // whose it shows.
  title(target) { return parseTarget(target).owner ? `${this.surfaceName(target)} · this one` : this.surfaceName(target); }
  label(target) { return parseTarget(target).owner ? `${this.surfaceName(target)} · ${this.owned(target) ? "its own" : "the room's"}` : this.surfaceName(target); }

  name({ texture, colour }) {
    const shade = colour && (this.catalog.colours.find((c) => same(c.colour, colour))?.name || colour.toUpperCase());
    return [texture && (this.texture(texture)?.name || texture), shade].filter(Boolean).join(" · ");
  }

  // look is a finish as the background of a tile.
  look({ texture, colour }) {
    if (!texture) return `background:${colour}`;
    const { file, thumb } = this.texture(texture);
    return `background-image:url("${colour ? textureURL({ texture, file, tint: colour }) : fileURL(thumb)}");background-color:${this.colourOf({ texture, colour })}`;
  }

  // chip is a button that shows a surface's finish and opens the board beside itself: place(rect) is where.
  chip(surface, className, place) {
    const button = el("button", { type: "button", className, "data-surface": surface, "aria-haspopup": "dialog", onclick: (e) => {
      if (this.surface === surface) this.close();
      else this.open(surface, place(e.currentTarget.getBoundingClientRect()));
    } }, el("span", { className: "chip" }), el("span", {}, el("span", { className: "surface", textContent: this.surfaceName(surface) }), el("span", { className: "name" })));
    this.chips.add(button);
    if (this.session.result) this.showChip(button); // else show does, with the first plan
    return button;
  }

  showChip(button) {
    const { surface } = button.dataset, finish = this.shown(surface), name = this.name(finish), label = this.label(surface);
    button.querySelector(".chip").style.cssText = this.look(finish);
    button.querySelector(".surface").textContent = label;
    button.querySelector(".name").textContent = name;
    button.title = `${label}: ${name}`;
    button.setAttribute("aria-expanded", String(this.surface === surface));
  }

  // show brings the buttons, the board and the room to the finishes as shown, on every change of them (of the plan, a
  // choice made or answered): what is being tried on is tried on what is shown now.
  show() {
    this.ahead();
    for (const button of this.chips) {
      if (!this.has(button.dataset.surface)) continue; // of the room before, about to go from the inspector
      if (button.isConnected || button.closest("#panel")) this.showChip(button);
      else this.chips.delete(button);
    }
    if (!this.surface) return;
    const { owner } = parseTarget(this.surface);
    if (owner && !ownerIn(this.session.spec, owner)) return this.close({ gone: true }); // what it was of is gone
    this.showBoard();
    this.showTrial();
    if (!this.trying) this.said();
  }

  // follow keeps the board and the choices not answered yet on the thing they are of, where it is in the plan now (moved:
  // where a thing is now, null for one gone): the board of one gone, or of a surface it no longer shows (a bar counter
  // back on posts has no end panels), or of the plan before another came in its place, closes, and a colour typed in it
  // goes with it (close).
  follow(moved) {
    const lay = this.session.layout;
    const now = (target) => {
      const { surface, owner } = parseTarget(target);
      return owner ? lay.ownTargetOf(surface, moved(ownerRef(owner))) : this.has(target) ? target : null;
    };
    this.asked = this.asked.flatMap(({ target, how }) => (now(target) ? [{ target: now(target), how }] : []));
    if (this.surface && (this.project !== this.session.project || !now(this.surface))) this.close({ gone: true });
    else if (this.surface) this.surface = now(this.surface);
  }

  // ahead shows the room in the plan's finishes, and in the choices made on them and not answered yet (planned), where
  // the room would show another (Viewer.tryOn: a thing's own surface as ahead has it, else as ahead has the surface for
  // all, else as its model is): the room does not go back meanwhile to a finish the plan no longer has, or is about to,
  // nor waits for a thing's first own one, nor shows one for all on a thing whose own it is not. The model, when it
  // comes, has the plan's.
  ahead() {
    const modelled = this.modelled()?.spec;
    if (modelled?.space !== this.session.spec.space) return; // none, or of a room with other surfaces: its own is coming
    const ahead = {}, own = (spec) => owners(spec).flatMap(([ref, thing]) => Object.keys(thing.finishes || {}).map((surface) => ownTarget(surface, ref)));
    const targets = [...new Set([...Object.keys(this.session.spec.finishes), ...own(this.planned()), ...own(modelled)])];
    for (const target of targets.sort((a, b) => !!parseTarget(a).owner - !!parseTarget(b).owner)) { // for all first
      const shown = this.shown(target), { surface, owner } = parseTarget(target);
      if (!shown) continue; // one kept of a surface nothing here shows, and what it was of is gone
      if (!alike(shown, owner && surface in ahead ? this.shown(surface) : finishIn(modelled, target))) ahead[target] = this.material(shown);
    }
    this.viewer.aheadFinishes(ahead);
  }

  // ---- The board -----------------------------------------------------------------------------------------------

  // open shows the board for a surface at a point of the window: anchor is {x or before (what it stands left of), y}.
  open(surface, anchor) {
    if (!this.has(surface)) return; // of a room there was, its model still on screen
    this.leave();
    this.surface = surface;
    this.project = this.session.project;
    this.trying = this.textured = null;
    const node = $("finishBoard"), { use, also = [] } = this.catalog.finishes.find((f) => f.key === parseTarget(surface).surface).value;
    const textures = this.catalog.textures.filter((t) => t.use === use || also.includes(t.use));
    this.name_ = el("span");
    this.hover = el("div", { className: "board-hover" });
    this.tiles = [];
    // how() is what a tile does to the finish a surface has (Edits.finish).
    const tile = (how, title, credit, plain) => {
      const button = el("button", { type: "button", className: "tile", title, "aria-label": title, onclick: () => this.choose(how()) });
      const over = () => { if (!button.disabled) { this.preview(how); this.describe(title, credit); } };
      button.addEventListener("pointerenter", over);
      button.addEventListener("focus", over);
      if (plain) button.style.cssText = plain;
      return button;
    };
    const own = textures.map((t) => {
      const button = tile(() => () => ({ texture: t.id }), t.name, `${t.licence} · ${new URL(t.source).hostname.replace("www.", "")}`, this.look({ texture: t.id }));
      this.tiles.push([button, (finish) => finish.texture === t.id]);
      return button;
    });
    this.original = tile(() => this.coloured(""), ORIGINAL, "");
    this.original.classList.add("original");
    const colours = this.catalog.colours.map(({ name, colour }) => {
      const button = tile(() => this.coloured(colour), name, colour.toUpperCase(), `background:${colour}`);
      this.tiles.push([button, (finish) => same(finish.colour, colour)]);
      return button;
    });
    this.tiles.push([this.original, (finish) => !!finish.texture && !finish.colour]);
    this.any = el("input", { type: "color", "aria-label": "Any colour" });
    this.any.addEventListener("input", () => this.preview(() => this.coloured(this.any.value)));
    this.any.addEventListener("change", () => this.choose(this.coloured(this.any.value)));
    this.any.addEventListener("blur", () => this.rest()); // what the picker was trying on goes when it is left
    const code = el("input", { type: "text", placeholder: "#RRGGBB", "aria-label": "Colour code", spellcheck: false, maxLength: 7 }), note = this.note = fieldNote(this.toast);
    this.code = entry(code, {
      read: (text) => (COLOUR.test(text) ? { value: text.toLowerCase() } : { why: "a colour is # and six of 0-9, A-F" }),
      commit: (colour) => this.choose(this.coloured(colour)), say: (why) => note.say(code, why && `${code.value || "Empty"}: ${why}`),
    });
    this.mode = seg({ label: "What a colour does", className: "wide", options: [
      { value: true, name: "Recolour the texture", title: "The texture in another colour: its grain, joints and pattern stay" },
      { value: false, name: "Plain colour", title: "A smooth surface of one colour, no texture" },
    ], pick: (value) => { this.recolours = value; this.showBoard(); } });
    const label = (text) => el("div", { className: "caption", textContent: text });
    const group = (className, tiles) => {
      const box = el("div", { className }, tiles);
      box.addEventListener("pointerleave", () => this.rest());
      box.addEventListener("focusout", (e) => { if (!box.contains(e.relatedTarget)) this.rest(); });
      return box;
    };
    node.setAttribute("aria-label", `Finish: ${this.title(surface)}`);
    node.replaceChildren(...[
      el("header", {}, el("b", { textContent: this.title(surface) }), this.name_),
      textures.length && label("Textures"),
      textures.length && group("tiles", own),
      label("Colour"),
      textures.length && this.mode,
      group("tiles colours", [textures.length ? this.original : null, ...colours]),
      el("div", { className: "custom-colour" }, this.any, code, el("span", { className: "hint", textContent: "any colour" })),
      note,
      this.hover,
    ].filter(Boolean));
    this.show();
    const { activeElement: from } = document;
    this.from = from === document.body ? $("gl") : from;
    node.hidden = false;
    const { width, height } = node.getBoundingClientRect();
    node.style.left = `${Math.max(CLEAR, Math.min(anchor.x ?? anchor.before - width - CLEAR, window.innerWidth - width - CLEAR))}px`;
    node.style.top = `${Math.max(CLEAR, Math.min(anchor.y, window.innerHeight - height - CLEAR))}px`;
    (node.querySelector('.tile[aria-pressed="true"]') || node.querySelector(".tile:not(:disabled)"))?.focus({ preventScroll: true });
    this.rest(); // in the finish it has: nothing is tried on yet
  }

  // showBoard marks what the surface has (shown): its texture and its colour, and what a colour does now.
  showBoard() {
    const finish = this.shown(this.surface), { texture, colour } = finish;
    if (!!texture !== this.textured) this.recolours = this.textured = !!texture; // on a texture a colour recolours it, until said otherwise
    this.name_.textContent = this.name(finish);
    for (const [button, has] of this.tiles) button.setAttribute("aria-pressed", String(has(finish)));
    this.mode.show(this.recolours, texture ? "" : { true: "Choose a texture first" });
    this.original.disabled = !this.recolours;
    this.original.title = this.recolours ? ORIGINAL : "For a texture: choose one first, or Recolour the texture";
    this.original.style.cssText = texture ? this.look({ texture }) : "";
    this.code.show((colour || "").toUpperCase());
    this.showPicker();
  }

  // showPicker gives the picker the surface's colour (shown): its own, or its texture's.
  showPicker() {
    this.any.value = this.colourOf(this.shown(this.surface));
  }

  // coloured is what a colour does to a finish, as the board's switch says now: its texture recoloured ("": in its own
  // colour), or plain; no colour leaves a finish without a texture as it is.
  coloured(colour) {
    const { recolours } = this;
    return (finish) => {
      if (recolours && finish.texture) return { texture: finish.texture, ...(colour ? { colour } : {}) };
      return colour ? { colour } : finish;
    };
  }

  describe(text, credit) { this.hover.replaceChildren(...[el("span", { textContent: text }), credit && el("span", { className: "credit", textContent: ` · ${credit}` })].filter(Boolean)); }

  // rest is the board with nothing pointed at: the room shows the surface's finish again (shown).
  rest() {
    if (!this.surface) return;
    this.preview(null);
    this.said();
  }

  // said says the surface's finish under the board (shown), where what is pointed at is said.
  said() { this.describe(this.name(this.shown(this.surface)), ""); }

  // preview tries on the surface in 3D what a tile or the picker does to its finish, until another; null for none.
  // make() makes what it does (how) as the board's switch says each time it is shown: a choice makes it once (choose).
  preview(make) {
    this.trying = make;
    this.showTrial();
  }

  // showTrial shows what is being tried on (trying) as it is done to the finish shown.
  showTrial() {
    clearTimeout(this.wait);
    const { surface } = this, finish = this.trying && this.trying()(this.shown(surface));
    const show = () => this.viewer.previewFinish(surface, finish && this.material(finish));
    if (finish?.texture && finish.colour) this.wait = setTimeout(show, PICK_WAIT);
    else show();
  }

  // material is a finish as the 3D view takes it (the fields of a scene material).
  material({ texture, colour }) {
    if (!texture) return { colour };
    const { file, size_m: size } = this.texture(texture);
    return { texture, file, size, tint: colour || "", colour: this.colourOf({ texture, colour }) };
  }

  // choose gives the surface a finish (how): it is shown from then on (shown), and what was being tried on there
  // ends. Its answer takes it out of what is asked, taken or not: not taken, what is shown is as the plan and the
  // other choices have it; what is typed stays in its field, with why (entry).
  async choose(how) {
    const { surface } = this;
    if (!surface) return null; // the board closed meanwhile (a colour picked as it closed)
    this.asked = [...this.asked, { target: surface, how }];
    this.trying = null;
    this.show();
    const why = await this.change(surface, how);
    this.asked = this.asked.filter((asked) => asked.how !== how); // wherever it is now (follow)
    this.show();
    return why;
  }

  // leave takes a colour being typed in the board, as it is taken when its field is left, and says what of it was refused.
  leave() {
    if (!this.surface) return;
    if ($("finishBoard").contains(document.activeElement)) document.activeElement.blur();
    this.note.left();
  }

  // close closes the board; the keys go back to where they were when it has them. A colour typed in it is taken, as when
  // its field is left, unless what the board was of is gone (gone): then it goes too, not to what stands in its place now.
  close({ gone = false } = {}) {
    if (!this.surface) return;
    const node = $("finishBoard"), within = node.contains(document.activeElement);
    if (gone) this.code.reset();
    this.leave();
    node.replaceChildren();
    this.preview(null);
    this.surface = null;
    node.hidden = true;
    this.show();
    if (within) this.from.focus({ preventScroll: true });
  }
}
