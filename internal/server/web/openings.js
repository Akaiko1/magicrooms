// The fields of a door, an arch, a window, a radiator or the water riser, one set for the Room tab and for the
// inspector.
import { choice, el, fieldNote, measure, seg, svgIcon } from "./dom.js";
import { angleOf } from "./edit.js";
import { OPENING_ICONS } from "./glyphs.js";

// SIZES are what an opening has, of those its kind has: a short label, from where it is measured, and why one is
// not shown, "" for one that is (as all are with no off).
const SIZES = [
  { key: "offset", label: "Offset", title: "From the wall's start to its near edge", of: () => true },
  { key: "width", label: "Width", of: () => true },
  { key: "height", label: "Height", of: (kind, { height }) => height > 0 },
  { key: "sill", label: "Sill", title: "Its bottom, above the floor", of: (kind, { height }) => height > 0, off: ({ sill }, { clear }) => (clear !== "passage" || sill > 0 ? "" : "It stands on the floor") }, // one that does not can be put there
  { key: "rise", label: "Rise", title: "How high its curve rises over its straight sides: 0 for a flat arch, half its width for a round one", of: (kind) => kind === "arch" },
];

// range is what a size of an opening may be in its wall and under the ceiling, the others as they are.
function range(key, opening, lay) {
  const { wall, offset, width, height, sill, rise = 0 } = opening, { hi } = lay.ends(lay.walls[wall]), ceiling = lay.spec.room.height, least = lay.edit.fine;
  return { offset: lay.offsets(opening), width: [least, hi - offset], height: [Math.max(least, rise), ceiling - sill], sill: [0, ceiling - height], rise: [0, height] }[key];
}

// openingFields are those of an opening of a kind, ref() its place in the plan now: wall, sizes by key, opens for a
// door, the note of what was refused, and show(opening), which brings them to the plan.
export function openingFields({ session, edits, catalog, served, tell, toast }, kind, ref) {
  const note = fieldNote(toast), own = () => session.spec.room.openings[ref().index];
  const list = choice({ label: "Wall", pick: (to) => tell(edits.openingTo(ref(), Number(to))) }), wall = el("label", { className: "field" }, el("span", { textContent: list.label }), list);
  const sizes = Object.fromEntries(SIZES.filter(({ of }) => of(kind, catalog.openings[kind])).map(({ key, label, title }) => [key, measure({
    label, title, note, name: key, range: () => range(key, own(), session.layout),
    commit: (value) => edits.opening(ref(), (opening) => { opening[key] = value; }),
  })]));
  const opens = kind === "door" && opensSeg(served.doors, (way) => tell(edits.opening(ref(), (opening) => Object.assign(opening, way))));
  return { note, wall, sizes, opens, show(opening) {
    const { walls } = session.layout;
    list.show(walls.map((line) => ({ value: line.wall, name: line.name })), opening.wall);
    for (const { key, off } of SIZES.filter(({ key }) => sizes[key])) {
      const why = off?.(opening, catalog.openings[kind]) || "";
      sizes[key].show(opening[key] || 0, why);
      sizes[key].hidden = !!why;
    }
    opens?.show?.(opening, walls[opening.wall]);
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

// openingIcon is the pictogram of a kind of opening.
export function openingIcon(kind) {
  const icon = svgIcon(OPENING_ICONS[kind], "0 0 18 18");
  icon.classList.add("kind-icon");
  return icon;
}
