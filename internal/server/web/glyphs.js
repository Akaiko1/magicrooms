// The page's pictograms, each the inside of an SVG: the room's shapes, the layouts, what stands in the walls, the
// spaces, the units and the furniture of the tray.
export const SHAPE_GLYPHS = {
  rectangle: '<rect x="4" y="4" width="26" height="20"/>',
  l_shape: '<path d="M4 4h16v8h10v12H4z"/>',
  niche: '<path d="M4 8h8V3h10v5h8v16H4z"/>',
  chamfer: '<path d="M4 4h18l8 8v12H4z"/>',
  custom: `<path d="M5 8 18 4l11 8-4 12H5z"/>${[[5, 8], [18, 4], [29, 12], [25, 24], [5, 24]].map(([x, y]) => `<rect class="run" x="${x - 1.75}" y="${y - 1.75}" width="3.5" height="3.5"/>`).join("")}`,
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
export const PLUS_GLYPH = '<path d="M-3.5 0h7M0-3.5v7"/>'; // round 0, 0
export const MOVE_GLYPH = '<path d="M3 10h14M10 3v14M5.5 7.5 3 10l2.5 2.5M14.5 7.5 17 10l-2.5 2.5M7.5 5.5 10 3l2.5 2.5M7.5 14.5 10 17l2.5-2.5"/>';
// A socket's round insert with its two pins and a switch's rocker, in a box of 18 by 18, and the plate they are on.
export const GANG_ICONS = {
  socket: '<circle cx="9" cy="9" r="3.5"/><path d="M7.6 9h0M10.4 9h0"/>',
  switch: '<rect x="6.25" y="5.5" width="5.5" height="7" rx="1"/><path d="M6.25 9h5.5"/>',
};
const PLATE = '<rect x="3" y="3" width="12" height="12" rx="2.5"/>';
export const OPENING_ICONS = {
  door: '<path d="M4 16V3h10v13M4 16h12"/><path d="M14 3a11 11 0 0 1 0 13" stroke-dasharray="2 2"/>',
  arch: '<path d="M4 16V8a5 5 0 0 1 10 0v8M1.5 16H4M14 16h2.5"/>',
  window: '<rect x="3" y="4" width="12" height="10"/><path d="M9 4v10M3 9h12"/>',
  radiator: '<path d="M3 6h12v8H3zM6 6v8M9 6v8M12 6v8"/>',
  riser: '<circle cx="9" cy="9" r="4"/><path d="M9 2v3M9 13v3"/>',
  // A recess as seen from the room: the wall's opening, its back deeper in, its sides going in to it.
  niche: '<rect x="3" y="3" width="12" height="13"/><path d="M3 3l2.5 2.5h7L15 3M5.5 5.5V16M12.5 5.5V16"/>',
  socket: `${PLATE}${GANG_ICONS.socket}`,
  switch: `${PLATE}${GANG_ICONS.switch}`,
};
// blockGlyph is a block of sockets and switches in the tray, its frame as long as what is in it (gangs), from the left.
export function blockGlyph(gangs) {
  const cell = Math.min(10, 28 / gangs.length), r = cell * 0.28, left = 15 - (cell * gangs.length) / 2;
  const inner = gangs.map((kind, k) => {
    const x = left + cell * (k + 0.5);
    return kind === "socket" ? `<circle cx="${x}" cy="11" r="${r}"/>` : `<rect x="${x - r * 0.85}" y="${11 - r * 1.15}" width="${r * 1.7}" height="${r * 2.3}" rx="0.5"/>`;
  });
  return `<rect x="${left}" y="${11 - cell / 2}" width="${cell * gangs.length}" height="${cell}" rx="1.5"/>${inner.join("")}`;
}
// Which way a block's frame goes, in a box of 18 by 18.
export const FRAME_WAYS = {
  row: '<rect x="1.5" y="6" width="15" height="6" rx="1.5"/><path d="M6.5 6v6M11.5 6v6"/>',
  column: '<rect x="6" y="1.5" width="6" height="15" rx="1.5"/><path d="M6 6.5h6M6 11.5h6"/>',
};
// An arch's top, in a box of 24 by 24 as the door's ways are drawn: round (it rises) and flat.
export const ARCH_TOPS = {
  round: '<path class="line" d="M6 21V11a6 6 0 0 1 12 0v10M2 21h4M18 21h4"/>',
  flat: '<path class="line" d="M6 21V5h12v16M2 21h4M18 21h4"/>',
};
export const SPACE_GLYPHS = {
  other: '<rect x="3" y="4" width="14" height="13"/><path d="M8 17v-6h4v6"/>',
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
// inTray is a drawing of 24 by 18, or of another size, in the middle of a tray's box; hangsOver one of what hangs, dashed as the plan draws it.
export const inTray = (shape, width = 24, height = 18) => `<g transform="translate(${(30 - width) / 2} ${(22 - height) / 2})">${shape}</g>`;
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
  rail: hung('<path d="M4 3h22M8 3v7h2M13 3v9h2M18 3v7h2M23 3v9h2"/>'),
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
// A small appliance seen from its front, by its shape (catalog.SmallShapes), one with two baskets apart.
const SMALL_GLYPHS = {
  basket: '<path d="M8 6a4 4 0 0 1 4-4h6a4 4 0 0 1 4 4v12a2 2 0 0 1-2 2H10a2 2 0 0 1-2-2z"/><path d="M8 9.5h14M12.5 13h5M12.5 6h5"/>',
  baskets: '<rect x="4" y="3" width="22" height="17" rx="3"/><path d="M4 9h22M15 9v11M8 13h3.5M18.5 13H22M12 6h6"/>',
  oven: '<rect x="4" y="4" width="22" height="15" rx="1"/><rect x="6.5" y="6.5" width="13" height="10"/><path d="M22.8 8h0M22.8 11.5h0M22.8 15h0M7 19v1.5M23 19v1.5"/>',
  lid: '<path d="M5 9h20v11H5zM5 9l2-6h16l2 6"/><path d="M11 6h8M21.5 13v3"/>',
  pot: '<path d="M6 9h18v8a3 3 0 0 1-3 3H9a3 3 0 0 1-3-3z"/><path d="M6 9a9 5.5 0 0 1 18 0M13 3h4M12 14.5h6"/>',
  jug: '<path d="M10 5h9l2 15H8z"/><path d="M9.8 6.5 6.5 9l2.9 1M19.2 7H23a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2h-2.4M12.5 5a2 2 0 0 1 4 0"/>',
  blender: '<path d="M9.5 1.5h11L19 12.5h-8zM11 12.5h8l1.5 8h-11z"/><path d="M20 4h3v5.5h-3.6M14 17h2"/>',
  toaster: '<path d="M4 19V10a4 4 0 0 1 4-4h14a4 4 0 0 1 4 4v9z"/><path d="M9 6V3h5v3M16 6V3h5v3M23 11v4M7 19v1.5M23 19v1.5"/>',
  coffee: '<path d="M6 2h18v5H13v9h11v4H6z"/><path d="M18 7v2.5M15.5 12h5v4h-5z"/>',
  lamp: '<path d="M10 2h10l3 8H7zM15 10v8M10.5 20.5h9M12 18.5h6"/>',
  vase: '<path d="M12 9c-4 3-4 8-1.5 11.5h9C22 17 22 12 18 9zM12 9h6M15 9V5M15 6c-2.5-.5-3.5-2-3.5-4M15 5.500c2-.5 3-1.5 3.5-3.5"/>',
  mixer: '<path d="M5 20h20M7.5 20V9.5M12 20V10"/><path d="M7 3h15a3.5 3.5 0 0 1 0 7H8.5a3.5 3.5 0 0 1-1.5-7zM14.5 13.5H25L23.5 18H16zM19.5 10v3.5"/>',
};
export const smallGlyph = ({ shape, doors }) => SMALL_GLYPHS[shape === "basket" && doors > 1 ? "baskets" : shape];

// The things of furniture.yaml in the tray, by how each is drawn there (form), some by their own id: as it is known best, a
// bath, a bed or a sofa from above, the rest from the front. What hangs has the floor's line under it.
const DOOR_ROUND = (y) => `<circle cx="15" cy="${y}" r="3.6"/>`;
const PIECE_GLYPHS = {
  bath: '<rect x="2" y="4" width="26" height="14" rx="1"/><rect x="4.5" y="6.5" width="21" height="9" rx="4"/><path d="M8 11h0"/>',
  bathtub_freestanding: '<rect x="2" y="4" width="26" height="14" rx="7"/><rect x="4.5" y="6.5" width="21" height="9" rx="4.5"/><path d="M15 4v-2"/>',
  shower: '<path d="M6 21V4.500a2.5 2.5 0 0 1 5 0V6M8 8.500a3 3 0 0 1 6 0z"/><path d="M9 11.500v2M11 11.500v2M13 11.500v2M9 16v2M11 16v2M13 16v2"/><path d="M4 21h22M22 2v19"/>',
  vanity: '<path d="M9.5 6.500a5.5 3.2 0 0 0 11 0"/><path d="M4 6.500h22v13.500H4zM15 6.500V3h2.500M15 10v10M12.5 13v3M17.5 13v3"/>',
  vanity_wall: hung('<path d="M10 5h10M4 5h22v10H4zM4 10h22M12.5 7.500h5M12.5 12.500h5M15 5V2h2.5"/>'),
  basin: '<path d="M5 6h20v2.500a6 6 0 0 1-6 6h-8a6 6 0 0 1-6-6zM12.5 14.500l1 6h3l1-6M15 6V2.500h3"/>',
  toilet: '<rect x="9" y="1.5" width="12" height="5" rx="1"/><path d="M10 6.500h10v6.500a5 6 0 0 1-10 0z"/><ellipse cx="15" cy="12.5" rx="2.6" ry="3.6"/>',
  toilet_wall: '<path d="M4 2.500h22"/><path d="M10 2.500h10V11a5 7 0 0 1-10 0z"/><ellipse cx="15" cy="10.5" rx="2.6" ry="4.2"/>',
  bidet: '<path d="M10 2.500h10V12a5 7 0 0 1-10 0z"/><ellipse cx="15" cy="12" rx="2.6" ry="4"/><path d="M13.5 5h3"/>',
  washer: `<rect x="4" y="2" width="22" height="18"/>${'<circle cx="15" cy="12" r="5"/>'}<path d="M7 5h4"/>`,
  dryer: '<rect x="4" y="2" width="22" height="18"/><circle cx="15" cy="12" r="5"/><path d="M7 5h4M20 5h2M12.5 13c1-1.5 1.5-1.5 2.5-.5s1.5 1 2.5-.5"/>',
  laundry_tower: `<rect x="8.5" y="1" width="13" height="20"/><path d="M8.5 11h13"/>${DOOR_ROUND(6)}${DOOR_ROUND(16)}`,
  basket: '<path d="M7 7h16l-2 13H9zM5.5 7h19M9 11.500h12M9.5 15.500h11"/><path d="M11 7a4 4 0 0 1 8 0"/>',
  heater: hung('<rect x="10" y="1" width="10" height="13" rx="3"/><path d="M13 14v3M17 14v3M13.5 10.500h3"/>'),
  towel_rail: hung('<path d="M10 1v15M20 1v15M10 3h10M10 6h10M10 9.500h10M10 12.500h10"/>'),
  cabinet: '<rect x="4" y="2" width="22" height="18"/><path d="M15 2v18M12 9v3M18 9v3"/>',
  mirror_cabinet: hung('<rect x="4" y="1.5" width="22" height="12"/><path d="M15 1.500v12M7 7.500l3-3M7.5 10.500l4-4M18 7.500l3-3M18.5 10.500l4-4"/>'),
  tall_cabinet: '<rect x="10" y="1" width="10" height="20"/><path d="M10 12h10M17.5 6v3M17.5 14v3"/>',
  wall_cupboard: hung('<rect x="6" y="1.5" width="18" height="12"/><path d="M15 1.500v12M12.5 10.500v-2.500M17.5 10.500v-2.5"/>'),
  bed: '<rect x="6" y="1.5" width="18" height="19" rx="1"/><rect x="8" y="3.5" width="6" height="4" rx="1"/><rect x="16" y="3.5" width="6" height="4" rx="1"/><path d="M6 10h18"/>',
  single_bed: '<rect x="9.5" y="1.5" width="11" height="19" rx="1"/><rect x="11.5" y="3.5" width="7" height="4" rx="1"/><path d="M9.5 10h11"/>',
  cot: '<path d="M5 3v18M25 3v18M5 6h20M5 17h20M9 6v11M13 6v11M17 6v11M21 6v11"/>',
  bedside_table: '<path d="M8 5h14v14H8zM8 12h14M13.5 8.500h3M13.5 15.500h3M9.5 19v2M20.5 19v2"/>',
  sofa: '<path d="M3 10a2 2 0 0 1 4 0v3h16v-3a2 2 0 0 1 4 0v8H3zM6 8.500V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v3.500M15 3v10M5.5 18v2M24.5 18v2"/>',
  corner_sofa: '<path d="M3 3h24v17h-8v-9H3z"/><path d="M3 5.500h21.500V20M11 5.500V11M19 11h5.5"/>',
  armchair: '<path d="M7 10a2 2 0 0 1 4 0v3h8v-3a2 2 0 0 1 4 0v8H7zM10 8.500V5a2 2 0 0 1 2-2h6a2 2 0 0 1 2 2v3.500M9.5 18v2M20.5 18v2"/>',
  pouf: '<ellipse cx="15" cy="8" rx="8" ry="3.5"/><path d="M7 8v8c0 2 3.5 3.5 8 3.500s8-1.5 8-3.500V8"/>',
  bed_bench: '<rect x="3" y="8" width="24" height="5" rx="2"/><path d="M6 13v6M24 13v6M11 8v5M19 8v5"/>',
  chair: '<path d="M10 2h10v8H10zM8.5 12h13M15 12v4M10 20l5-4 5 4M15 16v4.5"/>',
  table: '<path d="M4 8h22v2.500H4zM6 10.500V18M24 10.500V18"/>',
  side_table: '<path d="M8 6h14v2H8zM15 8v11M11 19.500h8"/>',
  desk: '<path d="M3 6h24v2.500H3zM5 8.500V20M25 8.500V20M17 8.500V13h8M20 10.700h2"/>',
  dressing_table: '<path d="M4 11h22v3.500H4zM6 14.500V21M24 14.500V21M13.5 12.700h3"/><ellipse cx="15" cy="5" rx="4" ry="4.2"/>',
  tv_stand: '<rect x="2" y="9" width="26" height="8"/><path d="M10.7 9v8M19.3 9v8M5 17v2.500M25 17v2.500M5.5 13h2M14 13h2M22.5 13h2"/>',
  tv: hung('<rect x="4" y="2" width="22" height="12.5" rx="1"/><path d="M12 17h6"/>'),
  wardrobe: '<rect x="4" y="1" width="22" height="20"/><path d="M11.3 1v20M18.7 1v20M9.5 9.500v3M13 9.500v3M20.5 9.500v3"/>',
  sliding_wardrobe: '<rect x="3" y="1" width="24" height="20"/><path d="M14 1v20M16 1v20M6 11h4.500M8.5 9l2 2-2 2M24 11h-4.500M21.5 9l-2 2 2 2"/>',
  chest: '<rect x="5" y="3" width="20" height="16"/><path d="M5 7h20M5 11h20M5 15h20M13 5h4M13 9h4M13 13h4M13 17h4M7 19v2M23 19v2"/>',
  sideboard: '<rect x="2" y="6" width="26" height="11"/><path d="M10.7 6v11M19.3 6v11M9 10.500v2M12.5 10.500v2M21 10.500v2M5 17v3M25 17v3"/>',
  shelves: '<rect x="7" y="1" width="16" height="20"/><path d="M7 7.500h16M7 14h16M10 7.500v-4M12.5 7.500V3M15 7.500v-4M20 14l-2-4M12 14v-4"/>',
  mirror: hung('<rect x="9" y="1" width="12" height="16" rx="1"/><path d="M12 8l4-4M12.5 12l5.5-5.5"/>'),
  shelf: hung('<path d="M4 9.500h22v2H4zM8 11.500v2.500M22 11.500v2.500M9 9.500V5M11.5 9.500V4M14 9.500V6"/>'),
  picture: hung('<rect x="5" y="1.5" width="20" height="14"/><path d="M7.5 13l5-6 3.5 4 2-2 4.5 4"/><circle cx="20" cy="5.5" r="1.2"/>'),
  lamp: '<path d="M10.5 1.500h9l2.5 6.500H8zM15 8v12M11 20.500h8"/>',
  rug: '<rect x="5" y="4" width="20" height="14"/><rect x="8" y="7" width="14" height="8"/><path d="M5 5.500H3M5 9H3M5 13H3M5 16.500H3M25 5.500h2M25 9h2M25 13h2M25 16.500h2"/>',
  plant: '<path d="M11 14h8l-1.2 7h-5.600zM15 14V7M15 10c-4 .5-6-1.5-6.5-5 3.5 0 6 1 6.5 5zM15 8c0-3.5 2-6 6-6.5.5 4-2 6.5-6 6.500z"/>',
};
export const pieceGlyph = ({ id, form }) => PIECE_GLYPHS[id] || PIECE_GLYPHS[form];

// A unit's pictogram: its own, or the one of its row.
const ROW_GLYPHS = { base: UNIT_GLYPHS.doors, tall: UNIT_GLYPHS.pantry, free: UNIT_GLYPHS.fridge, wall: UNIT_GLYPHS.wall_cabinet };
export const unitGlyph = (kind) => UNIT_GLYPHS[kind.id] || ROW_GLYPHS[kind.row];

// The table's shapes, in a box of 24 by 18, as the plan draws them.
export const TABLE_GLYPHS = {
  rectangle: '<rect x="3" y="4" width="18" height="10"/>',
  oval: '<ellipse cx="12" cy="9" rx="10" ry="6"/>',
  round: '<circle cx="12" cy="9" r="6.5"/>',
};
// The shapes a thing of furniture.yaml can be given, seen from above, its back at the top.
export const PIECE_SHAPES = { ...TABLE_GLYPHS, quadrant: '<path d="M4 2h14v4a10 10 0 0 1-10 10H4z"/>' };
