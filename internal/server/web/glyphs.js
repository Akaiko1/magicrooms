// The page's pictograms, each the inside of an SVG: the room's shapes, the layouts, what stands in the walls, the
// spaces, the units and the furniture of the tray.
export const SHAPE_GLYPHS = {
  rectangle: '<rect x="4" y="4" width="26" height="20"/>',
  l_shape: '<path d="M4 4h16v8h10v12H4z"/>',
  niche: '<path d="M4 8h8V3h10v5h8v16H4z"/>',
  chamfer: '<path d="M4 4h18l8 8v12H4z"/>',
};
// laid is a room with runs of units in it: along its back wall, and what else.
const run = (x, y, width, height) => `<rect class="run" x="${x}" y="${y}" width="${width}" height="${height}"/>`;
const laid = (...more) => `<rect x="3" y="3" width="28" height="22"/>${run(3, 3, 28, 5)}${more.join("")}`;
const SIDE = run(3, 3, 5, 22);
export const LAYOUT_GLYPHS = {
  straight: laid(),
  l: laid(SIDE),
  u: laid(SIDE, run(26, 3, 5, 22)),
  galley: laid(run(3, 20, 28, 5)),
  island: laid(SIDE, run(13, 14, 12, 5)),
};
// The handle of an island: four arrows, in a box of 20 by 20, and what it says it does.
export const MOVE_TITLE = "Drag to move the island";
export const MOVE_GLYPH = '<path d="M3 10h14M10 3v14M5.5 7.5 3 10l2.5 2.5M14.5 7.5 17 10l-2.5 2.5M7.5 5.5 10 3l2.5 2.5M7.5 14.5 10 17l2.5-2.5"/>';
export const OPENING_ICONS = {
  door: '<path d="M4 16V3h10v13M4 16h12"/><path d="M14 3a11 11 0 0 1 0 13" stroke-dasharray="2 2"/>',
  arch: '<path d="M4 16V8a5 5 0 0 1 10 0v8M1.5 16H4M14 16h2.5"/>',
  window: '<rect x="3" y="4" width="12" height="10"/><path d="M9 4v10M3 9h12"/>',
  radiator: '<path d="M3 6h12v8H3zM6 6v8M9 6v8M12 6v8"/>',
  riser: '<circle cx="9" cy="9" r="4"/><path d="M9 2v3M9 13v3"/>',
  // A recess as seen from the room: the wall's opening, its back deeper in, its sides going in to it.
  niche: '<rect x="3" y="3" width="12" height="13"/><path d="M3 3l2.5 2.5h7L15 3M5.5 5.5V16M12.5 5.5V16"/>',
  // A socket's plate with its round insert and two pins; a switch's with its rocker.
  socket: '<rect x="3" y="3" width="12" height="12" rx="2.5"/><circle cx="9" cy="9" r="3.5"/><path d="M7.6 9h0M10.4 9h0"/>',
  switch: '<rect x="3" y="3" width="12" height="12" rx="2.5"/><rect x="6.25" y="5.5" width="5.5" height="7" rx="1"/><path d="M6.25 9h5.5"/>',
};
// An arch's top, in a box of 24 by 24 as the door's ways are drawn: round (it rises) and flat.
export const ARCH_TOPS = {
  round: '<path class="line" d="M6 21V11a6 6 0 0 1 12 0v10M2 21h4M18 21h4"/>',
  flat: '<path class="line" d="M6 21V5h12v16M2 21h4M18 21h4"/>',
};
export const SPACE_GLYPHS = {
  kitchen: '<path d="M2 9h16M3 9v8h14V9M5 6.5h3M12 6.5h3"/><path d="M8 12h4"/>',
  bathroom: '<path d="M2 10h16v2a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4zM5 10V4a2 2 0 0 1 4 0M6 16l-1 2M14 16l1 2"/>',
  living_room: '<path d="M3 10V7a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v3M2 10h16v5H2zM4 15v2M16 15v2"/>',
  bedroom: '<path d="M2 16V5M2 11h16v5M18 16v-5M2 13h16M5 11V8h5v3"/>',
};
// hung is a unit on the wall: the floor's line under it, dashed.
const hung = (path) => `${path}<path d="M2 21h26" stroke-dasharray="2 2"/>`;
// hob is a worktop unit with a hob on it, over what is under the hob.
const hob = (under) => `<rect x="3" y="5" width="24" height="15"/><circle cx="10" cy="3" r="1.6"/><circle cx="20" cy="3" r="1.6"/>${under}`;
const BENCH = '<path d="M4 2h5v12h17v6H4z"/>';
// A corner unit's shape on the plan, in a box of 24 by 18, the corner of the room at its top left: so deep (a cabinet's
// shallower), blind (along one wall, the run round the corner, dashed, before its end), L-shaped or diagonal (along both).
const cornerShapes = (deep) => ({
  blind: `<path d="M3 3h18v${deep}H3z"/><path d="M3 ${3 + deep}v6h${deep}v-6" stroke-dasharray="2 2"/>`,
  l: `<path d="M3 3h18v${deep}H${3 + deep}v${12 - deep}H3z"/>`,
  diagonal: `<path d="M21 3H3v12h${deep}L21 ${3 + deep}z"/>`,
});
export const CORNER_GLYPHS = cornerShapes(6);
// inTray is a drawing of 24 by 18 in the middle of a tray's box; hangsOver one of what hangs, dashed as the plan draws it.
const inTray = (shape) => `<g transform="translate(3 2)">${shape}</g>`;
// A bar counter's shapes on the plan, in a box of 24 by 18, its back at the top: straight, its right end round, L-shaped
// (its other arm coming to the front at its right end) and a half-moon one; in the tray with its stools before it.
export const BAR_GLYPHS = {
  straight: '<rect x="2" y="3" width="20" height="6"/>',
  rounded: '<path d="M2 3h17a3 3 0 0 1 0 6H2z"/>',
  l: '<path d="M2 3h20v13h-6V9H2z"/>',
  arc: '<path d="M2 3a10 10 0 0 0 20 0h-5a5 5 0 0 1-10 0z"/>',
};
const STOOLS = { straight: [[7, 13.5], [17, 13.5]], rounded: [[6, 13.5], [14, 13.5]], l: [[5, 13.5], [11, 13.5]], arc: [[3.5, 10.5], [12, 15.5], [20.5, 10.5]] };
const barTile = (shape) => inTray(BAR_GLYPHS[shape] + STOOLS[shape].map(([x, y]) => `<circle cx="${x}" cy="${y}" r="1.8"/>`).join(""));
// A leg's kind seen from the counter's front, in a box of 24 by 18: the top a line across and under it from the floor a
// pipe with its foot, a post, or a panel at the end; one to the ceiling goes up through the top.
export function legGlyph({ shape, ceiling }) {
  const top = ceiling ? 7 : 3, from = ceiling ? 1 : top;
  const leg = { round: `<path d="M12 ${from}V16M9.5 16h5"/>`, square: `<rect x="10" y="${from}" width="4" height="${16 - from}"/>`, panel: `<rect x="17" y="${from}" width="3" height="${16 - from}"/>` }[shape];
  return `<path d="M3 ${top}h18"/>${leg}`;
}
const hangsOver = (shape) => `<g transform="translate(3 2)" stroke-dasharray="2 2">${shape}</g>`;
export const UNIT_GLYPHS = {
  drawers: '<rect x="4" y="2" width="22" height="18"/><path d="M4 7h22M4 13h22M12 4.5h6M12 10h6M12 16h6"/>',
  doors: '<rect x="4" y="2" width="22" height="18"/><path d="M15 2v18M11 5v4M19 5v4"/>',
  corner: '<path d="M3 2h24v18H3z"/><path d="M17 2v18" stroke-dasharray="2 2"/><path d="M9 5v4"/>',
  corner_l: inTray(CORNER_GLYPHS.l),
  corner_diagonal: inTray(CORNER_GLYPHS.diagonal),
  wall_corner: hangsOver(cornerShapes(4).blind),
  wall_corner_l: hangsOver(cornerShapes(4).l),
  wall_corner_diagonal: hangsOver(cornerShapes(4).diagonal),
  filler: '<rect x="13" y="2" width="4" height="18"/>',
  sink: '<rect x="3" y="5" width="24" height="15"/><path d="M9 5v3h12V5M15 5V2h3"/><path d="M11 12v4"/>',
  cooking: hob('<path d="M3 11h24M12 15.5h6"/>'),
  dishwasher: '<rect x="4" y="2" width="22" height="18"/><path d="M4 6h22M12 4h6"/>',
  washer: '<rect x="4" y="2" width="22" height="18"/><circle cx="15" cy="12" r="5"/><path d="M7 5h4"/>',
  pantry: '<rect x="9" y="1" width="12" height="20"/><path d="M9 12h12M18 6v4M18 14v4"/>',
  oven_column: '<rect x="9" y="1" width="12" height="20"/><rect x="10.5" y="9" width="9" height="6"/><path d="M18 3v4"/>',
  fridge_column: '<rect x="9" y="1" width="12" height="20"/><path d="M9 9h12M18 4v3M18 11v4"/>',
  fridge: '<rect x="8" y="1" width="14" height="20" rx="1"/><path d="M8 8h14M19 3.5v3M19 10v4"/>',
  cooker: '<rect x="5" y="4" width="20" height="17"/><path d="M5 8h20"/><rect x="8" y="11" width="14" height="7"/><circle cx="10" cy="2.5" r="1.2"/><circle cx="20" cy="2.5" r="1.2"/>',
  wall_cabinet: hung('<rect x="4" y="1" width="22" height="12"/><path d="M15 1v12M12 10V7M18 10V7"/>'),
  wall_shelf: hung('<path d="M4 9h22M6 9v3M24 9v3"/>'),
  hood_cabinet: hung('<rect x="4" y="1" width="22" height="12"/><path d="M4 10h22M15 1v9"/>'),
  chimney_hood: hung('<path d="M12 1h6v7h-6zM6 12l6-4h6l6 4z"/>'),
  cooking_oven: hob('<rect x="7" y="9" width="16" height="8"/>'),
  oven_microwave_column: '<rect x="9" y="1" width="12" height="20"/><rect x="10.5" y="4" width="9" height="4"/><rect x="10.5" y="10" width="9" height="6"/>',
  microwave_cabinet: hung('<rect x="4" y="1" width="22" height="12"/><rect x="6" y="6" width="13" height="5"/><path d="M4 4h22"/>'),
  boiler: '<rect x="8" y="3" width="14" height="13" rx="1"/><circle cx="15" cy="11.5" r="1.6"/><path d="M15 3V0.5h5M11.5 16v4.5M15 16v4.5M18.5 16v4.5"/>',
  table_rectangle: '<rect x="5" y="7" width="20" height="8"/><path d="M9 3.5h4M17 3.5h4M9 18.5h4M17 18.5h4"/>',
  table_oval: '<ellipse cx="15" cy="11" rx="11" ry="5"/><path d="M9 2.5h4M17 2.5h4M9 19.5h4M17 19.5h4"/>',
  table_round: '<circle cx="15" cy="11" r="6"/><path d="M13 1.5h4M13 20.5h4M5.5 9v4M24.5 9v4"/>',
  bench: `${BENCH}<path d="M4 14h5v6"/>`,
  nook: `${BENCH}<rect x="12" y="4" width="11" height="7"/>`,
  chair: '<rect x="9" y="9" width="12" height="10" rx="1"/><path d="M9 6h12M10 19v3M20 19v3"/>',
  stool: '<rect x="9" y="2" width="12" height="3" rx="1.5"/><path d="M15 5v15M10.5 20h9M11.5 14h7"/>',
  bar_straight: barTile("straight"),
  bar_rounded: barTile("rounded"),
  bar_l: barTile("l"),
  bar_arc: barTile("arc"),
};
// A unit's pictogram: its own, or the one of its row.
const ROW_GLYPHS = { base: UNIT_GLYPHS.doors, tall: UNIT_GLYPHS.pantry, free: UNIT_GLYPHS.fridge, wall: UNIT_GLYPHS.wall_cabinet };
export const unitGlyph = (kind) => UNIT_GLYPHS[kind.id] || ROW_GLYPHS[kind.row];

// The table's shapes, in a box of 24 by 18, as the plan draws them.
export const TABLE_GLYPHS = {
  rectangle: '<rect x="3" y="4" width="18" height="10"/>',
  oval: '<ellipse cx="12" cy="9" rx="10" ry="6"/>',
  round: '<circle cx="12" cy="9" r="6.5"/>',
};
