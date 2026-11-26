// Placing modules by hand: where a module may go, what steps aside for it, and the plan edit that puts it
// there. The plan and the 3D view share it: they turn the pointer into a point of the floor plan and draw
// what comes back. Plan metres; a line's s runs along it from its start, t into the room.

const EPS = 1e-6;

// levels are the heights a module of a row takes the wall at: the floor row, the wall above the worktop,
// or both for a tall unit.
export function levels(row) {
  if (row === "wall") return ["wall"];
  if (row === "tall") return ["floor", "wall"];
  return ["floor"];
}

// Layout answers placing questions about a plan (spec) in its room as the server analysed it: its
// outline, and the stretches of each wall its doors, windows and radiators keep clear, row by row.
export class Layout {
  constructor(spec, analysis, catalog) {
    this.spec = spec;
    this.outline = analysis.outline;
    this.blocked = analysis.blocked || [];
    // The dining tables' tops and their chairs, as corners, by their item (and chair): furniture on the
    // floor a unit may not stand over.
    const dining = analysis.dining || [];
    this.tables = dining.map(({ table, item, round }) => ({ item, round, rect: table, corners: rectCorners(table) }));
    this.chairs = dining.flatMap(({ item, chairs }) => (chairs || []).map((rect, chair) => ({ item, chair, rect, corners: rectCorners(rect) })));
    this.catalog = catalog;
    this.kinds = new Map(catalog.modules.map((m) => [m.id, m]));
    const k = catalog.kitchen;
    this.edit = k.edit;
    this.walls = this.wallLines();
  }

  kind(id) { return this.kinds.get(id); }

  // wallLines are the room's walls as lines a module can stand along, with the run standing there.
  wallLines() {
    const outline = this.outline;
    return outline.map((a, i) => {
      const b = outline[(i + 1) % outline.length];
      const length = Math.hypot(b.x - a.x, b.y - a.y);
      const dir = { x: (b.x - a.x) / length, y: (b.y - a.y) / length };
      const run = this.spec.runs.findIndex((r) => r.wall === i);
      return { key: `wall:${i}`, wall: i, run: run >= 0 ? run : null, origin: a, dir, normal: { x: -dir.y, y: dir.x }, length };
    });
  }

  // lines are the lines a module of a level can go on: the walls, and for the floor the islands.
  lines(level) {
    const out = [...this.walls];
    if (level === "floor") {
      this.spec.runs.forEach((run, i) => {
        if (run.wall !== -1) return;
        const angle = (run.angle * Math.PI) / 180;
        const dir = { x: Math.cos(angle), y: Math.sin(angle) };
        out.push({ key: `run:${i}`, wall: -1, run: i, origin: run.origin, dir, normal: { x: -dir.y, y: dir.x }, length: Infinity });
      });
    }
    return out;
  }

  lineOf(run) { return run == null ? null : this.lines("floor").find((l) => l.run === run); }

  at(line, s, t = 0) { return { x: line.origin.x + line.dir.x * s + line.normal.x * t, y: line.origin.y + line.dir.y * s + line.normal.y * t }; }

  local(line, point) {
    const rel = { x: point.x - line.origin.x, y: point.y - line.origin.y };
    return { s: rel.x * line.dir.x + rel.y * line.dir.y, t: rel.x * line.normal.x + rel.y * line.normal.y };
  }

  // depth is how far a unit of a kind (with a model) reaches from its line.
  depth(kind, model) {
    const k = this.catalog.kitchen;
    switch (kind.row) {
      case "tall": return k.tall.depth;
      case "free": return this.model(kind, model).depth;
      case "wall": return kind.holds === "hood" && kind.front === "none" ? k.hood.depth : k.wall_cabinet.depth;
      default: return k.worktop.depth;
    }
  }

  // model is the appliance a unit of a kind holds: the model given, else the one it comes with; null for
  // a unit that holds none.
  model(kind, id) {
    if (!kind.holds) return null;
    const options = this.catalog.appliances.find((a) => a.key === kind.holds).value.options;
    return options.find((o) => o.id === (id || kind.models[0]));
  }

  // widths are the widths a unit of a kind with a model may take: its own at least as wide as the model
  // needs, a freestanding appliance its model's; null for a filler, which takes any.
  widths(kind, model) {
    if (kind.filler) return null;
    const appliance = this.model(kind, model);
    if (kind.row === "free") return [appliance.module || appliance.width];
    return appliance?.module ? kind.widths.filter((w) => w >= appliance.module - EPS) : kind.widths;
  }

  // widthFor is the width a unit becomes with another model: as it is if that still fits the model, else
  // the narrowest that does.
  widthFor(kind, model, width) {
    const widths = this.widths(kind, model);
    if (!widths) return width;
    return widths.find((w) => Math.abs(w - width) < EPS) ?? widths[0];
  }

  // occupants are the modules of a line's run that take a level, without the one excluded.
  occupants(line, level, exclude) {
    if (line.run == null) return [];
    return this.spec.runs[line.run].modules.flatMap((m, index) => {
      const kind = this.kind(m.kind);
      if (!levels(kind.row).includes(level) || exclude && exclude.run === line.run && exclude.index === index) return [];
      return [{ run: line.run, index, s0: m.at, s1: m.at + m.width, width: m.width, kind, model: m.model }];
    });
  }

  // row is the row of a wall's blocked stretches a module of a kind keeps out of, as the server checks
  // it: a freestanding appliance as a tall unit.
  row(kind) { return kind.row === "free" ? "tall" : kind.row; }

  // obstacles are the stretches of a line a module of a row may not take at a level: those the modules of
  // other runs take within depth of it (the corner unit of the run round the corner, a wall cabinet in the
  // corner), on the floor the dining table's, and those the wall's doors, windows and radiators keep clear
  // of that row.
  obstacles(line, level, depth, exclude, row) {
    const out = line.wall >= 0 ? (this.blocked[line.wall] || []).filter((b) => b.rows.includes(row)).map((b) => ({ lo: b.lo, hi: b.hi })) : [];
    // across is the stretch of the line a footprint takes within depth of it, null when none.
    const across = (corners) => {
      const local = corners.map((p) => this.local(line, p));
      const t0 = Math.min(...local.map((c) => c.t)), t1 = Math.max(...local.map((c) => c.t));
      if (t1 <= EPS || t0 >= depth - EPS) return null;
      return { lo: Math.min(...local.map((c) => c.s)), hi: Math.max(...local.map((c) => c.s)) };
    };
    this.spec.runs.forEach((run, r) => {
      if (r === line.run) return;
      const other = this.lineOf(r) || this.walls[run.wall];
      run.modules.forEach((m, index) => {
        if (exclude && exclude.run === r && exclude.index === index) return;
        const kind = this.kind(m.kind);
        if (!levels(kind.row).includes(level)) return;
        const stretch = across(this.footprint(other, m.at, m.width, 0, this.depth(kind, m.model)));
        if (stretch) out.push(stretch);
      });
    });
    if (level === "floor") for (const furniture of [...this.tables, ...this.chairs]) { const stretch = across(furniture.corners); if (stretch) out.push(stretch); }
    return out;
  }

  // openings are the doors and windows (and what else stands in the wall) of a line's wall, as stretches.
  openings(line) {
    if (line.wall < 0) return [];
    return this.spec.room.openings.filter((o) => o.wall === line.wall).map((o) => ({ lo: o.offset, hi: o.offset + o.width, kind: o.kind }));
  }

  // target is the line a module of a level would go on for a point of the floor, and where along it.
  target(point, level, depth) {
    let best = null;
    for (const line of this.lines(level)) {
      const { s, t } = this.local(line, point);
      const back = line.wall < 0 ? -this.islandBack() : 0;
      const across = t < back ? back - t : t > depth ? t - depth : 0;
      const along = s < 0 ? -s : s > line.length ? s - line.length : 0;
      const away = Math.hypot(across, along);
      if (!best || away + Math.abs(t - depth / 2) * 0.01 < best.away + Math.abs(best.t - depth / 2) * 0.01) best = { line, s, t, away };
    }
    return best;
  }

  islandBack() { return this.catalog.kitchen.worktop.island_depth - this.catalog.kitchen.worktop.depth; }

  // snap moves a wanted start x of a module to a neighbour's edge, a wall's end, an obstacle's or an
  // opening's edge within the magnet, or else to the grid from the line's start. fine: the fine grid,
  // no magnet.
  snap(line, level, width, x, others, obstacles, metresPerPixel, fine) {
    const edges = [];
    if (Number.isFinite(line.length)) edges.push(0, line.length);
    for (const o of others) edges.push(o.s0, o.s1);
    for (const o of obstacles) edges.push(o.lo, o.hi);
    for (const o of this.openings(line)) edges.push(o.lo, o.hi);
    return this.edgeOrGrid(edges, width, x, metresPerPixel, fine);
  }

  // edgeOrGrid is where a stretch of a width wanted from x starts: its start or its end at the nearest
  // edge within the magnet, else on the grid from the line's start. fine: the fine grid, no magnet.
  edgeOrGrid(edges, width, x, metresPerPixel, fine) {
    const grid = fine ? this.edit.fine : this.edit.grid;
    const magnet = fine ? 0 : this.edit.magnet * metresPerPixel;
    let best = null;
    for (const edge of edges) {
      for (const candidate of [edge, edge - width]) {
        const d = Math.abs(candidate - x);
        if (d <= magnet && (!best || d < best.d)) best = { x: candidate, d, edge };
      }
    }
    if (best) return { x: best.x, edge: best.edge };
    return { x: Math.round(x / grid) * grid, edge: null };
  }

  // slideOpening is where a door, a window, a radiator or the riser goes along its wall for a wanted start
  // x: lined up with the wall's ends and the other openings' edges within the magnet, else on the grid,
  // never past the wall's ends; with the measures from it to the ends. Units do not stop it: one it ends up
  // in front of is an issue of the plan, as when its offset is typed.
  slideOpening(index, x, metresPerPixel, fine) {
    const opening = this.spec.room.openings[index];
    const line = this.walls[opening.wall];
    const edges = [0, line.length];
    this.spec.room.openings.forEach((o, i) => { if (i !== index && o.wall === opening.wall) edges.push(o.offset, o.offset + o.width); });
    const at = Math.min(Math.max(this.edgeOrGrid(edges, opening.width, x, metresPerPixel, fine).x, 0), line.length - opening.width);
    const after = line.length - at - opening.width;
    const labels = [{ s: at / 2, length: at }, { s: line.length - after / 2, length: after }].filter((l) => l.length > EPS);
    return { ok: true, index, line, at, width: opening.width, labels };
  }

  // stretch is the free stretch of a line, between its ends and the obstacles, that a module centred at c
  // goes into.
  stretch(line, obstacles, c) {
    let lo = Number.isFinite(line.length) ? 0 : -Infinity, hi = Number.isFinite(line.length) ? line.length : Infinity;
    for (const o of obstacles) {
      if (o.hi <= c) lo = Math.max(lo, o.hi);
      else if (o.lo >= c) hi = Math.min(hi, o.lo);
      else if (c - o.lo < o.hi - c) hi = Math.min(hi, o.lo); // the centre on the obstacle: the nearer side
      else lo = Math.max(lo, o.hi);
    }
    return { lo, hi };
  }

  // solve puts a module of a width at x in a stretch of a line among others: the others on its left step
  // left, those on its right step right, as far as it needs; if a side runs out of room the module moves
  // over. Dropped onto a neighbour with no room on that side, the neighbour goes to the other side
  // instead: two units of a packed run swap. It says where everything goes, or that the stretch is too
  // short.
  solve(others, width, x, { lo, hi }) {
    const centre = (o) => (o.s0 + o.s1) / 2;
    const inside = others.filter((o) => o.s1 > lo + EPS && o.s0 < hi - EPS);
    const under = new Set(inside.filter((o) => o.s1 > x + EPS && o.s0 < x + width - EPS));
    // Which side a neighbour goes to is settled where the module was dropped: moving it over to fit
    // must not send a neighbour across.
    const pass = (start, flip) => {
      const isLeft = (o) => (centre(o) < x + width / 2) !== (flip && under.has(o));
      const left = inside.filter(isLeft).sort((p, q) => q.s0 - p.s0);
      const right = inside.filter((o) => !isLeft(o)).sort((p, q) => p.s0 - q.s0);
      const moves = [];
      let edge = start;
      for (const o of left) {
        const at = Math.min(o.s0, edge - o.width);
        if (Math.abs(at - o.s0) > EPS) moves.push({ ...o, at });
        edge = Math.min(edge, at);
      }
      const low = Math.min(edge, start);
      edge = start + width;
      for (const o of right) {
        const at = Math.max(o.s0, edge);
        if (Math.abs(at - o.s0) > EPS) moves.push({ ...o, at });
        edge = Math.max(edge, at + o.width);
      }
      return { at: start, moves, low, high: Math.max(edge, start + width) };
    };
    const fit = (flip) => {
      let result = pass(x, flip);
      if (result.low < lo - EPS) result = pass(x + (lo - result.low), flip);
      if (result.high > hi + EPS) result = pass(result.at - (result.high - hi), flip);
      return { ...result, ok: result.low >= lo - EPS && result.high <= hi + EPS };
    };
    const plain = fit(false);
    if (!under.size || plain.ok && Math.abs(plain.at - x) < width / 2) return plain;
    const swapped = fit(true);
    const better = swapped.ok && (!plain.ok || Math.abs(swapped.at - x) < Math.abs(plain.at - x) - EPS);
    return better ? swapped : plain;
  }

  // place is where a module goes, asked to start at x on a line: what steps aside for it on each level it
  // takes, and the distances to what stands either side. exclude: the module itself when it moves.
  place(line, kind, width, x, exclude, model) {
    const lv = levels(kind.row);
    const depth = this.depth(kind, model);
    let at = x, ok = true;
    const moves = [];
    // The floor first (a tall unit's own row), then the wall: a tall unit already moved stands fixed there.
    for (const level of lv) {
      const obstacles = this.obstacles(line, level, depth, exclude, this.row(kind));
      let others = this.occupants(line, level, exclude);
      if (level === "wall" && lv.length === 1) {
        // Tall units stand fixed under a wall module: it hangs beside them.
        obstacles.push(...others.filter((o) => o.kind.row === "tall").map((o) => ({ lo: o.s0, hi: o.s1 })));
        others = others.filter((o) => o.kind.row !== "tall");
      }
      if (level === "wall" && lv.length === 2) others = others.filter((o) => o.kind.row !== "tall"); // moved with the floor
      const free = this.stretch(line, obstacles, at + width / 2);
      const result = this.solve(others, width, at, free);
      if (level === lv[0]) at = result.at;
      ok = ok && result.ok && Math.abs(result.at - at) < EPS;
      for (const move of result.moves) if (!moves.some((m) => m.run === move.run && m.index === move.index)) moves.push(move);
    }
    return { line, at, width, kind, model, ok, moves, labels: this.labels(line, kind, at, width, moves, exclude, depth) };
  }

  // labels are the free stretches either side of a placed module: to its neighbours, the obstacles or the
  // wall's ends, at the module's own level.
  labels(line, kind, at, width, moves, exclude, depth) {
    const level = levels(kind.row)[0];
    const edges = { left: Number.isFinite(line.length) ? 0 : null, right: Number.isFinite(line.length) ? line.length : null };
    const consider = (lo, hi) => {
      if (hi <= at + EPS && (edges.left == null || hi > edges.left)) edges.left = hi;
      if (lo >= at + width - EPS && (edges.right == null || lo < edges.right)) edges.right = lo;
    };
    for (const o of this.occupants(line, level, exclude)) {
      const moved = moves.find((m) => m.run === o.run && m.index === o.index);
      const s0 = moved ? moved.at : o.s0;
      consider(s0, s0 + o.width);
    }
    for (const o of this.obstacles(line, level, depth, exclude, this.row(kind))) consider(o.lo, o.hi);
    const out = [];
    if (edges.left != null && at - edges.left > 0.0005) out.push({ s: (edges.left + at) / 2, length: at - edges.left });
    if (edges.right != null && edges.right - at - width > 0.0005) out.push({ s: (at + width + edges.right) / 2, length: edges.right - at - width });
    return out;
  }

  // drag is where a module goes for a pointer at a point of the floor: on the line given, else the
  // nearest, its grabbed point under the pointer, snapped, the others stepping aside; a floor unit over
  // the room's floor far from every wall's units and every island starts an island.
  drag({ kind, width, model, from, grab, point, metresPerPixel, fine, line: on = null }) {
    const level = levels(kind.row)[0];
    const depth = this.depth(kind, model);
    const target = on ? { line: on, s: this.local(on, point).s } : this.target(point, level, depth);
    if (!target) return null;
    if (!on && this.openFloor(point, kind, model)) return this.newIsland(point, kind, width, from, model);
    const line = target.line;
    const others = this.occupants(line, level, from);
    const obstacles = this.obstacles(line, level, depth, from, this.row(kind));
    const snapped = this.snap(line, level, width, target.s - grab, others, obstacles, metresPerPixel, fine);
    return { ...this.place(line, kind, width, snapped.x, from, model), edge: snapped.edge };
  }

  // openFloor says whether a point is where a floor unit dropped starts an island: on the room's floor,
  // far from every wall's units and every island.
  openFloor(point, kind, model) {
    const level = levels(kind.row)[0];
    return level === "floor" && inside(this.outline, point) && this.target(point, level, this.depth(kind, model)).away >= this.edit.island;
  }

  // newIsland is an island started under the pointer: the unit's middle at the point, its front facing
  // the nearest wall, the island's back line on the room's grid. It fits when it stands in the room clear
  // of the other runs.
  newIsland(point, kind, width, from, model) {
    let wall = null, nearest = Infinity;
    for (const line of this.walls) {
      const { s, t } = this.local(line, point);
      const along = s < 0 ? -s : s > line.length ? s - line.length : 0;
      const d = Math.hypot(Math.max(0, t), along);
      if (d < nearest) { nearest = d; wall = line; }
    }
    const dir = { x: -wall.dir.x, y: -wall.dir.y };
    const normal = { x: -dir.y, y: dir.x };
    const depth = this.depth(kind, model), grid = this.edit.grid;
    const origin = {
      x: Math.round((point.x - dir.x * width / 2 - normal.x * depth / 2) / grid) * grid,
      y: Math.round((point.y - dir.y * width / 2 - normal.y * depth / 2) / grid) * grid,
    };
    const angle = (Math.atan2(dir.y, dir.x) * 180) / Math.PI;
    const line = { key: "island:new", wall: -1, run: null, origin, dir, normal, length: Infinity, angle };
    const ok = this.standsClear(this.footprint(line, 0, width, -this.islandBack(), depth), from ? [from.run] : []);
    return { line, at: 0, width, kind, model, ok, moves: [], labels: [], island: true };
  }

  // footprint is the floor a stretch [s0, s0+width] x [t0, t1] of a line takes, as its four corners.
  footprint(line, s0, width, t0, t1) {
    return [[s0, t0], [s0 + width, t0], [s0 + width, t1], [s0, t1]].map(([s, t]) => this.at(line, s, t));
  }

  // standsClear says whether a footprint stands inside the room, clear of the dining tables and their
  // chairs (but those moving: skip picks them) and of every floor unit of the runs not ignored.
  standsClear(corners, ignore = [], skip = () => false) {
    if (!corners.every((p) => inside(this.outline, p))) return false;
    if ([...this.tables, ...this.chairs].some((furniture) => !skip(furniture) && overlap(corners, furniture.corners))) return false;
    return this.spec.runs.every((run, r) => ignore.includes(r) || run.modules.every((m) => {
      const kind = this.kind(m.kind);
      if (!levels(kind.row).includes("floor")) return true;
      const line = this.lineOf(r) || this.walls[run.wall];
      const t0 = run.wall < 0 ? -this.islandBack() : 0;
      return !overlap(corners, this.footprint(line, m.at, m.width, t0, this.depth(kind, m.model)));
    }));
  }

  // islandBox is the stretch of its line an island's units take, and how far before and behind the line
  // its worktop reaches.
  islandBox(run, line = this.lineOf(run)) {
    const modules = this.spec.runs[run].modules;
    return {
      line, s0: Math.min(...modules.map((m) => m.at)), s1: Math.max(...modules.map((m) => m.at + m.width)),
      t0: -this.islandBack(), t1: Math.max(...modules.map((m) => this.depth(this.kind(m.kind), m.model))),
    };
  }

  // islandCentre is the middle of an island's floor.
  islandCentre(run) {
    const b = this.islandBox(run);
    return this.at(b.line, (b.s0 + b.s1) / 2, (b.t0 + b.t1) / 2);
  }

  // turned is where an island stands turned a quarter round its middle: its origin and angle.
  turned(run) {
    const b = this.islandBox(run), centre = this.islandCentre(run);
    const angle = (this.spec.runs[run].angle + 90) % 360;
    const dir = { x: Math.cos((angle * Math.PI) / 180), y: Math.sin((angle * Math.PI) / 180) };
    const normal = { x: -dir.y, y: dir.x };
    const s = (b.s0 + b.s1) / 2, t = (b.t0 + b.t1) / 2;
    return { origin: { x: centre.x - dir.x * s - normal.x * t, y: centre.y - dir.y * s - normal.y * t }, angle };
  }

  // islandFits says whether an island stands in the room clear of the other runs at an origin and angle.
  islandFits(run, { origin, angle }) {
    const dir = { x: Math.cos((angle * Math.PI) / 180), y: Math.sin((angle * Math.PI) / 180) };
    const line = { origin, dir, normal: { x: -dir.y, y: dir.x } };
    const b = this.islandBox(run, line);
    return this.standsClear(this.footprint(line, b.s0, b.s1 - b.s0, b.t0, b.t1), [run]);
  }

  // tableFits says whether a dining table moved by delta (and turned by turn degrees round its middle)
  // stands with its chairs in the room, clear of the units and of other furniture.
  tableFits(item, delta, turn = 0) {
    const own = [...this.tables, ...this.chairs].filter((f) => f.item === item);
    const table = own.find((f) => f.chair === undefined);
    if (!table) return false;
    const centre = rectCentre(table.rect), cos = Math.cos((turn * Math.PI) / 180), sin = Math.sin((turn * Math.PI) / 180);
    const move = (p) => {
      const x = p.x - centre.x, y = p.y - centre.y;
      return { x: centre.x + x * cos - y * sin + delta.x, y: centre.y + x * sin + y * cos + delta.y };
    };
    return own.every((f) => this.standsClear(f.corners.map(move), [], (other) => other.item === item));
  }

  // ---- Chairs: each stands where its table's frame says (spec item.chairs), null for its model's own.

  // tableFrame is a dining table's own frame: its middle, its width's direction, across it, its size.
  tableFrame(item) {
    const { rect, round } = this.tables.find((t) => t.item === item);
    return { centre: rectCentre(rect), along: rect.Dir, side: { x: -rect.Dir.y, y: rect.Dir.x }, length: rect.Length, depth: rect.Depth, round };
  }

  // seats are where a table's chairs stand in its frame, as the plan file keeps them: the file's own, or
  // those of the model where the server put them.
  seats(item) {
    const own = this.spec.items[item]?.chairs;
    if (own) return own.map((seat) => ({ ...seat }));
    const frame = this.tableFrame(item);
    return this.chairs.filter((c) => c.item === item).map(({ rect }) => {
      const centre = rectCentre(rect), facing = { x: -rect.Dir.y, y: rect.Dir.x };
      const rel = { x: centre.x - frame.centre.x, y: centre.y - frame.centre.y };
      return { x: dot(rel, frame.along), y: dot(rel, frame.side), facing: degrees(Math.atan2(dot(facing, frame.side), dot(facing, frame.along))) };
    });
  }

  // chairCorners are the floor a chair takes where a seat puts it at a table (the server's SeatRect).
  chairCorners(item, seat) {
    const frame = this.tableFrame(item), chair = this.catalog.kitchen.chair;
    const turn = (seat.facing * Math.PI) / 180;
    const facing = { x: frame.along.x * Math.cos(turn) + frame.side.x * Math.sin(turn), y: frame.along.y * Math.cos(turn) + frame.side.y * Math.sin(turn) };
    const across = { x: facing.y, y: -facing.x };
    const centre = { x: frame.centre.x + frame.along.x * seat.x + frame.side.x * seat.y, y: frame.centre.y + frame.along.y * seat.x + frame.side.y * seat.y };
    const at = (a, f) => ({ x: centre.x + across.x * a * chair.width / 2 + facing.x * f * chair.depth / 2, y: centre.y + across.y * a * chair.width / 2 + facing.y * f * chair.depth / 2 });
    return [at(-1, -1), at(1, -1), at(1, 1), at(-1, 1)];
  }

  // chairFits says whether a chair stands where a seat puts it: in the room, clear of the units, the other
  // chairs and the other tables, and under its own table no further than its front (its middle off the top).
  chairFits(item, chair, seat) {
    const frame = this.tableFrame(item);
    const onTop = frame.round ? Math.hypot(seat.x, seat.y) < frame.length / 2 : Math.abs(seat.x) < frame.length / 2 && Math.abs(seat.y) < frame.depth / 2;
    return !onTop && this.standsClear(this.chairCorners(item, seat), [], (f) => f.item === item && (f.chair === undefined || f.chair === chair));
  }

  // facingTable is the way a chair at a point of its table's frame faces: the table when it stands within a
  // chair's depth of it (a long table: square to its nearest side), else the way it faced.
  facingTable(item, x, y, facing) {
    const frame = this.tableFrame(item), reach = this.catalog.kitchen.chair.depth;
    if (frame.round) return Math.hypot(x, y) <= frame.length / 2 + reach ? degrees(Math.atan2(-y, -x)) : facing;
    const beyond = { x: Math.abs(x) - frame.length / 2, y: Math.abs(y) - frame.depth / 2 };
    if (Math.hypot(Math.max(0, beyond.x), Math.max(0, beyond.y)) > reach) return facing;
    return beyond.x > beyond.y ? (x > 0 ? 180 : 0) : y > 0 ? -90 : 90;
  }

  // chairMove is where a chair dragged by delta on the floor goes (delta on the grid already): its seat,
  // facing the table when it ends up beside it, and whether it fits there.
  chairMove(item, chair, delta) {
    const frame = this.tableFrame(item), seat = this.seats(item)[chair];
    const x = seat.x + dot(delta, frame.along), y = seat.y + dot(delta, frame.side);
    const next = { x, y, facing: this.facingTable(item, x, y, seat.facing) };
    return { seat: next, ok: this.chairFits(item, chair, next) };
  }

  // chairAt is a new chair for a point of the floor at the table nearest it, facing that table when it is
  // beside it; null without a table.
  chairAt(point) {
    let best = null;
    for (const table of this.tables) {
      const centre = rectCentre(table.rect), d = Math.hypot(point.x - centre.x, point.y - centre.y);
      if (!best || d < best.d) best = { item: table.item, d };
    }
    if (!best) return null;
    const frame = this.tableFrame(best.item);
    const rel = { x: point.x - frame.centre.x, y: point.y - frame.centre.y };
    const x = dot(rel, frame.along), y = dot(rel, frame.side);
    const seat = { x, y, facing: this.facingTable(best.item, x, y, 90) };
    return { item: best.item, seat, corners: this.chairCorners(best.item, seat), ok: this.chairFits(best.item, -1, seat) };
  }

  // chairSpot is a place for one more chair at a table, pushed in and facing it: along its long sides
  // first, from their middles out, then at its ends (a round one: all round it); null when none is free.
  chairSpot(item) {
    const frame = this.tableFrame(item), chair = this.catalog.kitchen.chair;
    const out = chair.depth / 2 - chair.depth * chair.tuck, grid = this.edit.grid;
    const candidates = [];
    if (frame.round) {
      for (let k = 0; k < 24; k++) {
        const angle = (k * 360) / 24, r = frame.length / 2 + out;
        candidates.push({ x: r * Math.cos((angle * Math.PI) / 180), y: r * Math.sin((angle * Math.PI) / 180), facing: angle + 180 });
      }
    } else {
      const along = [0];
      for (let s = grid; s <= frame.length / 2; s += grid) along.push(s, -s);
      for (const sign of [-1, 1]) for (const s of along) candidates.push({ x: s, y: sign * (frame.depth / 2 + out), facing: -sign * 90 });
      for (const sign of [1, -1]) candidates.push({ x: sign * (frame.length / 2 + out), y: 0, facing: 90 + sign * 90 });
    }
    return candidates.find((seat) => this.chairFits(item, -1, seat)) || null;
  }

  // tableTop is the top of a dining table of a model standing with its middle at a point, square to the
  // room: its corners and its line (a placement the views can draw).
  tableTop(model, point) {
    const table = this.catalog.appliances.find((a) => a.key === "dining").value.options.find((o) => o.id === model);
    const origin = { x: point.x - table.width / 2, y: point.y - table.depth / 2 };
    const line = { key: "table", wall: -1, run: null, origin, dir: { x: 1, y: 0 }, normal: { x: 0, y: 1 }, length: Infinity };
    return { table, line, corners: this.footprint(line, 0, table.width, 0, table.depth) };
  }

  // newTable is where a dining table of a model goes with its middle near a point: on the room's grid, and
  // whether it stands clear of the units and the other tables there.
  newTable(model, point) {
    const grid = this.edit.grid;
    const top = this.tableTop(model, { x: Math.round(point.x / grid) * grid, y: Math.round(point.y / grid) * grid });
    return { ...top, centre: { x: top.line.origin.x + top.table.width / 2, y: top.line.origin.y + top.table.depth / 2 }, ok: this.standsClear(top.corners) };
  }

  // tableSpot is a place for a new dining table of a model: the clear place nearest the room's middle,
  // null when there is none.
  tableSpot(model) {
    const xs = this.outline.map((p) => p.x), ys = this.outline.map((p) => p.y);
    const middle = { x: (Math.min(...xs) + Math.max(...xs)) / 2, y: (Math.min(...ys) + Math.max(...ys)) / 2 };
    let best = null;
    for (let x = Math.min(...xs); x <= Math.max(...xs); x += this.edit.grid * 2) {
      for (let y = Math.min(...ys); y <= Math.max(...ys); y += this.edit.grid * 2) {
        const placed = this.newTable(model, { x, y });
        const d = Math.hypot(placed.centre.x - middle.x, placed.centre.y - middle.y);
        if (placed.ok && (!best || d < best.d)) best = { ...placed, d };
      }
    }
    return best;
  }

  // nudgeOpening moves an opening by a step along its wall, to the grid.
  nudgeOpening(index, step) { return this.slideOpening(index, this.spec.room.openings[index].offset + step, 0, false); }

  // nudge moves a placed module by a step along its line.
  nudge(from, step) {
    const module = this.spec.runs[from.run].modules[from.index];
    return this.place(this.lineOf(from.run), this.kind(module.kind), module.width, module.at + step, from, module.model);
  }

  // resize gives a placed module another width (and model), from where it starts; the others step aside.
  resize(from, width, model = this.spec.runs[from.run].modules[from.index].model) {
    const module = this.spec.runs[from.run].modules[from.index];
    return this.place(this.lineOf(from.run), this.kind(module.kind), width, module.at, from, model);
  }

  // spot is where a new module of a kind goes when added without dragging: a hood over the hob, else
  // beside the module selected, else in the first free stretch of the walls that fits it, the walls with
  // a run first; on the wall row over the base modules. Null when no wall has room.
  spot(kind, width, near, model) {
    const level = levels(kind.row)[0];
    const depth = this.depth(kind, model);
    if (kind.holds === "hood") {
      for (const [run, r] of this.spec.runs.entries()) {
        const line = this.lineOf(run);
        const hob = r.modules.find((m) => this.kind(m.kind).holds === "hob");
        if (!hob || line.wall < 0) continue;
        const placed = this.place(line, kind, width, hob.at + (hob.width - width) / 2, null, model);
        if (placed.ok && placed.moves.length === 0) return placed;
      }
    }
    if (near?.type === "module") {
      const line = this.lineOf(near.run);
      const module = this.spec.runs[near.run].modules[near.index];
      const above = level === "wall" && levels(this.kind(module.kind).row)[0] === "floor";
      if (line && (line.wall >= 0 || level === "floor")) {
        // Above the unit only where it is free there; beside it the others may step aside.
        if (above) {
          const placed = this.place(line, kind, width, module.at, null, model);
          if (placed.ok && !placed.moves.length && Math.abs(placed.at - module.at) < EPS) return placed;
        }
        for (const x of [module.at + module.width, module.at - width]) {
          const placed = this.place(line, kind, width, x, null, model);
          if (placed.ok) return placed;
        }
      }
    }
    const walls = [...this.walls].sort((p, q) => (p.run == null) - (q.run == null) || p.wall - q.wall);
    for (const line of walls) {
      const taken = [...this.occupants(line, level, null).map((o) => ({ lo: o.s0, hi: o.s1 })), ...this.obstacles(line, level, depth, null, this.row(kind))];
      const starts = level === "wall" ? this.occupants(line, "floor", null).filter((o) => o.kind.row === "base").map((o) => o.s0) : [];
      starts.push(0, ...taken.map((o) => o.hi));
      for (const x of starts.sort((p, q) => p - q)) {
        if (x < -EPS || x + width > line.length + EPS) continue;
        if (taken.every((o) => o.hi <= x + EPS || o.lo >= x + width - EPS)) return this.place(line, kind, width, x, null, model);
      }
    }
    return null;
  }
}

// apply makes a placement in a plan: the others stepped aside, the module moved there (from its place, or
// new when from is null). It returns the module's place in the plan afterwards; runs left empty go.
export function apply(spec, placed, module, from) {
  for (const move of placed.moves) spec.runs[move.run].modules[move.index].at = move.at;
  let run = placed.line.run;
  if (run == null) run = placed.line.wall >= 0 ? spec.runs.findIndex((r) => r.wall === placed.line.wall) : -1;
  if (run < 0) {
    const { wall, origin, angle } = placed.line;
    spec.runs.push(wall >= 0 ? { wall, modules: [] } : { wall, origin: { ...origin }, angle, modules: [] });
    run = spec.runs.length - 1;
  }
  let selection;
  if (from && from.run === run) {
    Object.assign(spec.runs[run].modules[from.index], { ...module, at: placed.at });
    selection = { type: "module", run, index: from.index };
  } else {
    if (from) spec.runs[from.run].modules.splice(from.index, 1);
    spec.runs[run].modules.push({ ...module, at: placed.at });
    selection = { type: "module", run, index: spec.runs[run].modules.length - 1 };
  }
  return tidy(spec, selection);
}

// inside says whether a point is inside a polygon (on its edge counts).
// rectCorners are a rectangle of the server's (Origin, Dir, Length, Depth to Dir's left) as its corners.
function rectCorners(r) {
  const left = { x: -r.Dir.y, y: r.Dir.x };
  const at = (l, d) => ({ x: r.Origin.x + r.Dir.x * l + left.x * d, y: r.Origin.y + r.Dir.y * l + left.y * d });
  return [at(0, 0), at(r.Length, 0), at(r.Length, r.Depth), at(0, r.Depth)];
}

function rectCentre(r) {
  return { x: r.Origin.x + r.Dir.x * r.Length / 2 - r.Dir.y * r.Depth / 2, y: r.Origin.y + r.Dir.y * r.Length / 2 + r.Dir.x * r.Depth / 2 };
}

function dot(a, b) { return a.x * b.x + a.y * b.y; }

function degrees(radians) { return (radians * 180) / Math.PI; }

function inside(polygon, p) {
  let into = false;
  for (let i = 0, j = polygon.length - 1; i < polygon.length; j = i++) {
    const a = polygon[i], b = polygon[j];
    const cross = (b.x - a.x) * (p.y - a.y) - (b.y - a.y) * (p.x - a.x);
    if (Math.abs(cross) < 1e-9 && Math.min(a.x, b.x) - 1e-9 <= p.x && p.x <= Math.max(a.x, b.x) + 1e-9 && Math.min(a.y, b.y) - 1e-9 <= p.y && p.y <= Math.max(a.y, b.y) + 1e-9) return true;
    if ((a.y > p.y) !== (b.y > p.y) && p.x < ((b.x - a.x) * (p.y - a.y)) / (b.y - a.y) + a.x) into = !into;
  }
  return into;
}

// overlap says whether two convex footprints overlap; touching is not overlapping.
function overlap(a, b) {
  for (const shape of [a, b]) {
    for (let i = 0; i < shape.length; i++) {
      const p = shape[i], q = shape[(i + 1) % shape.length];
      const axis = { x: p.y - q.y, y: q.x - p.x };
      const along = (points) => points.map((pt) => pt.x * axis.x + pt.y * axis.y);
      const pa = along(a), pb = along(b);
      if (Math.max(...pa) <= Math.min(...pb) + 1e-9 || Math.max(...pb) <= Math.min(...pa) + 1e-9) return false;
    }
  }
  return true;
}

// tidy drops the runs left without modules, keeping a selection pointing at its module.
export function tidy(spec, selection) {
  let removed = 0;
  spec.runs = spec.runs.filter((run, i) => {
    if (run.modules.length) return true;
    if (selection?.type === "module" && i < selection.run) removed++;
    return false;
  });
  return selection?.type === "module" ? { ...selection, run: selection.run - removed } : selection;
}

// track follows a press until release: move gets the pointer, once it has gone past drag pixels, at most
// once a frame (the latest move of the frame: pointers report faster than a placement needs working
// out), end the release (moved says whether it did; the last move is worked out first), Escape cancels.
export function track(start, { move, end, cancel }, drag = 4) {
  let moved = false, pending = null, frame = 0;
  const flush = () => {
    frame = 0;
    if (!pending) return;
    const ev = pending;
    pending = null;
    move(ev);
  };
  const onMove = (ev) => {
    if (!moved && Math.hypot(ev.clientX - start.x, ev.clientY - start.y) < drag) return;
    moved = true;
    pending = ev;
    if (!frame) frame = requestAnimationFrame(flush);
  };
  const finish = (ev, cancelled) => {
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("keydown", onKey, true);
    cancelAnimationFrame(frame);
    if (cancelled) { pending = null; cancel?.(); return; }
    flush();
    end(ev, moved);
  };
  const onUp = (ev) => finish(ev, false);
  const onKey = (ev) => { if (ev.key === "Escape") { ev.stopPropagation(); finish(ev, true); } };
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
  window.addEventListener("keydown", onKey, true);
}
