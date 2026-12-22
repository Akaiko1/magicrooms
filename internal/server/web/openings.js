// The fields of a door, an arch, a window, a radiator, the water riser, a recess (a niche), a socket or a switch, one set
// for the Room tab and for the inspector.
import { choice, el, fieldNote, keyed, measure, seg, svgIcon } from "./dom.js";
import { angleOf, clamp } from "./edit.js";
import { ARCH_TOPS, FRAME_WAYS, GANG_ICONS, OPENING_ICONS } from "./glyphs.js";

// fromCorner is how far along its wall a thing is, as a field says: from the corner the plan measures from (Layout.corner)
// to its nearer side.
export const fromCorner = (lay) => ({ label: `From the ${lay.corner}`, title: `From the wall's ${lay.corner} corner, as seen from the room, to its nearer side` });

// SIZES are what an opening has, of those its kind has: a short label, from where it is measured (each a function of the
// layout, and of the kind, where that is the plan's to say), and why one is not shown, "" for one that is (as all are
// with no off). The offset is shown and typed from the corner the plan measures from, its nearer edge (read, write); a
// recess's depth is its kind's until it is given one.
const SIZES = [
  { key: "offset", label: (lay) => fromCorner(lay).label, title: (lay) => fromCorner(lay).title, of: () => true,
    read: ({ wall, offset, width }, lay) => lay.near(lay.walls[wall], offset, offset + width),
    write: (opening, value, lay) => { opening.offset = lay.startAt(lay.walls[opening.wall], value, opening.width); } },
  { key: "width", label: "Width", of: () => true, write: (opening, width, lay) => { opening.width = width; opening.offset = clamp(opening.offset, lay.offsets(opening)); } }, // past the wall's end it grows the other way
  { key: "height", label: "Height", of: (kind, { height }) => height > 0 },
  { key: "sill", label: "From the floor", title: "Its bottom, above the floor", of: (kind, { height }) => height > 0, off: ({ sill }, { walked }) => (!walked || sill > 0 ? "" : "It stands on the floor") }, // one that does not can be put there
  { key: "depth", label: "Depth", title: "How deep it goes into the wall", of: (kind, { clear }) => clear === "recess", read: (opening, lay) => lay.nicheDepth(opening) },
  { key: "rise", label: "Rise", title: "How high its curve rises over its straight sides: half its width for a half circle", of: (kind) => kind === "arch", off: ({ rise }) => (rise > 0 ? "" : "Its top is flat") },
];

// range is what a size of an opening may be in its wall and under the ceiling, the others as they are.
function range(key, opening, lay) {
  const { wall, width, height, sill, rise = 0 } = opening, { hi } = lay.ends(lay.walls[wall]), ceiling = lay.spec.room.height, least = lay.edit.fine;
  return { offset: lay.nearLimits(lay.walls[wall], lay.offsets(opening), width), width: [least, hi], height: [Math.max(least, rise), ceiling - sill], sill: [0, ceiling - height], rise: [0, height],
    depth: [least, lay.catalog.openings[opening.kind].deepest] }[key];
}

// openingFields are those of an opening of a kind, ref() its place in the plan now: wall, sizes by key, the form its kind
// has to choose (how a door opens, an arch's top, what is in the frame of a socket or a switch), the note of what was refused, and show(opening), which brings them to
// the plan.
export function openingFields({ session, edits, catalog, served, tell, toast }, kind, ref) {
  const note = fieldNote(toast), own = () => session.spec.room.openings[ref().index];
  const list = choice({ label: "Wall", pick: (to) => tell(edits.openingTo(ref(), Number(to))) }), wall = el("label", { className: "field" }, el("span", { textContent: list.label }), list);
  const laid = (text) => (typeof text === "function" ? () => text(session.layout, catalog.openings[kind]) : text);
  const sizes = Object.fromEntries(SIZES.filter(({ of }) => of(kind, catalog.openings[kind])).map(({ key, label, title, write = (opening, value) => { opening[key] = value; } }) => [key, measure({
    label: laid(label), title: laid(title), note, name: key, range: () => range(key, own(), session.layout),
    commit: (value) => edits.opening(ref(), (opening, spec, at, lay) => write(opening, value, lay)),
  })]));
  const change = (to) => tell(edits.opening(ref(), (opening) => Object.assign(opening, to(opening))));
  const frame = () => served.frames[kind] && frameForm(catalog, (how) => tell(edits.reframe(ref(), how)));
  const form = { socket: frame, switch: frame, door: () => opensSeg(served.doors, (way) => change(() => way)), arch: () => topSeg((top) => change((opening) => ({ rise: top === "flat" ? 0 : opening.rise || Math.min(opening.width / 2, range("rise", opening, session.layout)[1]) }))) }[kind]?.() || null;
  return { note, wall, sizes, form, show(opening) {
    const { walls } = session.layout;
    list.show(walls.map((line) => ({ value: line.wall, name: line.name })), opening.wall);
    for (const { key, off, read = () => opening[key] || 0 } of SIZES.filter(({ key }) => sizes[key])) {
      const why = off?.(opening, catalog.openings[kind]) || "";
      sizes[key].show(read(opening, session.layout), why);
      sizes[key].hidden = !!why;
    }
    form?.show(opening, walls[opening.wall]);
  } };
}

// opensSeg is the choice of how a door opens: each way as the plan draws it (the server's symbols), the wall turned
// as it is on the plan.
function opensSeg(doors, pick) {
  const key = ({ hinge = "", swing = "" }) => `${hinge}/${swing}`;
  const ways = new Map(doors.map(({ hinge, swing, symbol }) => [key({ hinge, swing }), { hinge, swing, icon: svgIcon(symbol, "0 0 24 24") }]));
  const node = seg({ label: "Opens", className: "ways", pick: (way) => { const { hinge, swing } = ways.get(way); return pick({ hinge, swing }); }, options: [...ways].map(([value, { hinge, swing, icon }]) => ({
    value, icon, name: `Opens ${swing ? "out of" : "into"} the room, hinges on the ${hinge ? "left" : "right"} as seen from the room`,
  })) });
  const { show } = node;
  node.show = (door, { dir }) => {
    for (const { icon } of ways.values()) icon.style.rotate = `${-Math.round(angleOf(dir))}deg`;
    show(key(door));
  };
  return node;
}

// topSeg is the choice of an arch's top, pick(top): "round", which rises (a half circle when it was flat; a round one
// keeps its rise), or "flat", a rectangular opening, which does not.
function topSeg(pick) {
  const node = seg({ label: "Shape", className: "ways", pick, options: [
    { value: "round", icon: svgIcon(ARCH_TOPS.round, "0 0 24 24"), name: "A round top" },
    { value: "flat", icon: svgIcon(ARCH_TOPS.flat, "0 0 24 24"), name: "A flat top: a rectangular opening" },
  ] });
  const { show } = node;
  node.show = ({ rise = 0 }) => show(rise > 0 ? "round" : "flat");
  return node;
}

// frameForm is what is in the frame of a socket or a switch, drawn as the frame is: a click on one makes it the next kind
// (a socket, a switch), + and − put one more like the last at the end and take the last out, up to so many
// (rooms.yaml, blocks.most), and several go in a row or in a column. pick(how) has the plan's changed so (Edits.reframe).
function frameForm(catalog, pick) {
  const { most } = catalog.blocks, kinds = Object.keys(GANG_ICONS).filter((kind) => catalog.openings[kind]), named = (kind) => catalog.openings[kind].name;
  const next = (kind) => kinds[(kinds.indexOf(kind) + 1) % kinds.length];
  const plate = el("div", { className: "frame-plate", role: "group", "aria-label": "In the frame" });
  const step = (text, title, how) => el("button", { type: "button", className: "step", textContent: text, title, "aria-label": title, onclick: () => pick(how) });
  const less = step("−", "Take the last one out", ({ gangs }) => ({ gangs: gangs.length > 1 ? gangs.slice(0, -1) : gangs }));
  const more = step("+", "One more like the last", ({ gangs }) => ({ gangs: gangs.length < most ? [...gangs, gangs.at(-1)] : gangs }));
  const way = seg({ label: "Way", className: "ways", pick: (value) => pick(() => ({ upright: value === "column" })), options: [
    { value: "row", icon: svgIcon(FRAME_WAYS.row, "0 0 18 18"), name: "Side by side, in a row" },
    { value: "column", icon: svgIcon(FRAME_WAYS.column, "0 0 18 18"), name: "One under another, in a column" },
  ] });
  const node = Object.assign(el("div", { className: "frame" }, plate, less, more, way), { label: "In the frame", leads: true });
  node.show = ({ gangs, upright = false }) => {
    keyed(plate, gangs.map((kind, k) => ({ key: k, make: () => el("button", { type: "button", onclick: () => pick(({ gangs: now }) => ({ gangs: now.map((own, i) => (i === k ? next(own) : own)) })) }), show: (button) => {
      if (button.dataset.kind !== kind) button.replaceChildren(svgIcon(GANG_ICONS[kind], "4 4 10 10"));
      button.dataset.kind = kind;
      button.title = `${named(kind)}, ${k + 1} of ${gangs.length} from the ${upright ? "top" : "left"}: click for a ${named(next(kind)).toLowerCase()}`;
      button.setAttribute("aria-label", button.title);
    } })));
    less.disabled = gangs.length < 2;
    more.disabled = gangs.length >= most;
    way.show(upright ? "column" : "row");
    way.hidden = gangs.length < 2;
  };
  return node;
}

// openingIcon is the pictogram of a kind of opening.
export function openingIcon(kind) {
  const icon = svgIcon(OPENING_ICONS[kind], "0 0 18 18");
  icon.classList.add("kind-icon");
  return icon;
}
