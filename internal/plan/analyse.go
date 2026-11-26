package plan

import (
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Line is a run's back line: modules stand from it towards Normal, along Dir from Origin.
type Line struct {
	Origin geom.Vec2 `json:"origin"`
	Dir    geom.Vec2 `json:"dir"`
	Normal geom.Vec2 `json:"normal"`
	Wall   int       `json:"wall"`
}

// At is the point at s along the line and t in front of it.
func (l Line) At(s, t float64) geom.Vec2 { return l.Origin.Add(l.Dir.Scale(s)).Add(l.Normal.Scale(t)) }

// Placed is a module where it stands, or a wall module where it hangs.
type Placed struct {
	Run    int            `json:"run"`
	Index  int            `json:"index"`
	Kind   catalog.Module `json:"-"`
	Module Module         `json:"module"`
	S0     float64        `json:"s0"` // along the run's line
	S1     float64        `json:"s1"`
	Depth  float64        `json:"depth"` // from the back line to the front, worktop included
	Line   Line           `json:"-"`
	Name   string         `json:"name"`
}

// Footprint is the floor the module takes.
func (p Placed) Footprint() geom.Rect {
	return geom.Rect{Origin: p.Line.At(p.S0, 0), Dir: p.Line.Dir, Length: p.S1 - p.S0, Depth: p.Depth}
}

// FrontCentre is the middle of the module's front, where the planning rules measure from.
func (p Placed) FrontCentre() geom.Vec2 { return p.Line.At((p.S0+p.S1)/2, p.Depth) }

// Holds is the appliance kind the module takes ("" for storage).
func (p Placed) Holds() string { return p.Kind.Holds }

// Check is a planning rule the plan breaks, or a reason it cannot be built as it is.
type Check struct {
	Severity string     `json:"severity"` // Error or Warning
	Rule     string     `json:"rule"`
	Message  string     `json:"message"`
	Run      int        `json:"run"` // the module it is about, -1 for none
	Index    int        `json:"index"`
	Item     int        `json:"item"`  // the table it is about, -1 for none
	Chair    int        `json:"chair"` // the chair of that table it is about, -1 for none
	At       *geom.Vec2 `json:"at,omitempty"`
	excess   float64    // how far the rule is broken, metres: the arrangement weighs candidates by it
}

// Severities of a Check.
const (
	Error   = "error"
	Warning = "warning"
)

// Triangle is the work triangle between the sink, the hob and the fridge.
type Triangle struct {
	Sink   geom.Vec2  `json:"sink"`
	Hob    geom.Vec2  `json:"hob"`
	Fridge geom.Vec2  `json:"fridge"`
	Legs   [3]float64 `json:"legs"` // sink–hob, hob–fridge, fridge–sink
	Total  float64    `json:"total"`
}

// Dining is the table with its chairs where it stands.
type Dining struct {
	Table  geom.Rect   `json:"table"`
	Round  bool        `json:"round"`
	Chairs []geom.Rect `json:"chairs"` // each from its back (Depth 0) to its front: see SeatRect
	Item   int         `json:"item"`
}

// Summary is the plan in figures.
type Summary struct {
	Area     float64 `json:"area"`
	Worktop  float64 `json:"worktop"`  // length of worktop, metres
	Base     int     `json:"base"`     // base modules
	Upper    int     `json:"upper"`    // wall cabinets and shelves, hood cabinets among them
	Tall     int     `json:"tall"`     // tall units and freestanding appliances
	Triangle float64 `json:"triangle"` // its legs together, 0 without one
}

// Analysis is where everything of a plan stands and what of the planning rules it breaks.
type Analysis struct {
	Outline  geom.Polygon `json:"outline"`
	Walls    []Wall       `json:"walls"`
	Lines    []Line       `json:"lines"`
	Placed   []Placed     `json:"placed"` // the modules on the floor
	Uppers   []Placed     `json:"uppers"` // the wall modules
	Triangle *Triangle    `json:"triangle,omitempty"`
	Dining   []Dining     `json:"dining"`
	Checks   []Check      `json:"checks"`
	Summary  Summary      `json:"summary"`
	Blocked  [][]Blocking `json:"blocked"` // wall by wall, the stretches doors, windows and radiators keep clear
}

// Blocking is a stretch of a wall where something may not stand: the rows it keeps clear, and why.
type Blocking struct {
	Lo   float64  `json:"lo"`
	Hi   float64  `json:"hi"`
	Rows []string `json:"rows"` // catalog.RowBase, RowTall, RowWall
	What string   `json:"what"`
}

// Analyse places the plan's modules and checks the plan against the planning rules.
func Analyse(cat *catalog.Catalog, spec *Spec) *Analysis {
	walls := Walls(spec.Room)
	// Lists stay lists when empty: the page reads them as such.
	a := &Analysis{Outline: Outline(spec.Room), Walls: walls, Blocked: blockings(cat, spec, walls),
		Lines: []Line{}, Placed: []Placed{}, Uppers: []Placed{}, Dining: []Dining{}, Checks: []Check{}}
	for r, run := range spec.Runs {
		line := runLine(walls, run)
		a.Lines = append(a.Lines, line)
		for i, module := range run.Modules {
			kind, _ := cat.Module(module.Kind)
			placed := Placed{Run: r, Index: i, Kind: kind, Module: module, S0: module.At, S1: module.At + module.Width, Line: line, Name: kind.Name}
			placed.Depth = moduleDepth(cat, kind, module)
			if catalog.OnFloor(kind.Row) {
				a.Placed = append(a.Placed, placed)
			} else {
				a.Uppers = append(a.Uppers, placed)
			}
		}
	}
	a.Dining = dining(cat, spec)
	a.checkFit(cat, spec)
	a.checkUppers()
	a.checkAppliances(cat, spec)
	a.checkTriangle(cat)
	a.checkLandings(cat)
	a.checkAisles(cat, spec)
	a.checkDining(cat)
	area := a.Outline.Area()
	a.Summary.Area = area
	for _, placed := range a.Placed {
		switch placed.Kind.Row {
		case catalog.RowBase:
			a.Summary.Base++
			a.Summary.Worktop += placed.S1 - placed.S0
		default:
			a.Summary.Tall++
		}
	}
	for _, unit := range a.Uppers {
		if unit.Kind.Class == "wall_cabinet" {
			a.Summary.Upper++
		}
	}
	if a.Triangle != nil {
		a.Summary.Triangle = a.Triangle.Total
	}
	return a
}

func runLine(walls []Wall, run Run) Line {
	if run.Wall == Island {
		dir := geom.FromAngle(run.Angle)
		origin := geom.Vec2{}
		if run.Origin != nil {
			origin = geom.Vec2{X: run.Origin.X, Y: run.Origin.Y}
		}
		return Line{Origin: origin, Dir: dir, Normal: dir.Left(), Wall: Island}
	}
	wall := walls[run.Wall]
	return Line{Origin: wall.A, Dir: wall.Dir, Normal: wall.Normal, Wall: run.Wall}
}

// moduleDepth is how far a module reaches from its run's back line, worktop included.
func moduleDepth(cat *catalog.Catalog, kind catalog.Module, module Module) float64 {
	switch kind.Row {
	case catalog.RowTall:
		return cat.Kitchen.Tall.Depth
	case catalog.RowFree:
		return Model(cat, module).Depth
	case catalog.RowWall:
		if kind.Holds == "hood" && kind.Front == "none" {
			return cat.Kitchen.Hood.Depth
		}
		return cat.Kitchen.WallCabinet.Depth
	default:
		return cat.Kitchen.Worktop.Depth
	}
}

// IslandBack is how far an island's worktop reaches behind its back line: the seating overhang.
func IslandBack(cat *catalog.Catalog) float64 {
	return cat.Kitchen.Worktop.IslandDepth - cat.Kitchen.Worktop.Depth
}

// blockings are, wall by wall, the stretches doors, windows and radiators keep clear.
func blockings(cat *catalog.Catalog, spec *Spec, walls []Wall) [][]Blocking {
	out := make([][]Blocking, len(walls))
	clearance := cat.Kitchen.Rules.DoorClearance
	depth := cat.Kitchen.Worktop.Depth
	for _, opening := range spec.Room.Openings {
		kind := cat.Openings[opening.Kind]
		span := geom.Interval{Lo: opening.Offset - clearance, Hi: opening.Offset + opening.Width + clearance}
		var rows []string
		switch kind.Blocks {
		case catalog.BlocksAll:
			rows = []string{catalog.RowBase, catalog.RowTall, catalog.RowWall}
		case catalog.BlocksBase:
			rows = []string{catalog.RowBase, catalog.RowTall}
		case catalog.BlocksTall:
			rows = []string{catalog.RowTall}
		case catalog.BlocksWall:
			rows = []string{catalog.RowTall, catalog.RowWall}
			if opening.Sill < cat.Kitchen.WorktopTop()+cat.Kitchen.Rules.WindowSillOverWorktop {
				rows = append(rows, catalog.RowBase)
			}
		}
		if len(rows) == 0 {
			continue
		}
		name := cat.Openings[opening.Kind].Name
		out[opening.Wall] = append(out[opening.Wall], Blocking{Lo: span.Lo, Hi: span.Hi, Rows: rows, What: name})
		if opening.Kind == "door" {
			swingBlocks(walls, opening, depth, clearance, name, rows, out)
		}
	}
	return out
}

// swingStep is the spacing of the points a door's swing is sampled at.
const swingStep = 0.05

// swingBlocks keeps clear, on the other walls, the stretch whose row of cabinets the door's leaf would
// sweep: the floor in front of the door as deep as the door is wide.
func swingBlocks(walls []Wall, door Opening, depth, clearance float64, name string, rows []string, out [][]Blocking) {
	wall := walls[door.Wall]
	for other := range walls {
		if other == door.Wall {
			continue
		}
		w := walls[other]
		low, high := math.Inf(1), math.Inf(-1)
		for s := 0.0; s <= door.Width+1e-9; s += swingStep {
			for t := 0.0; t <= door.Width+1e-9; t += swingStep {
				local := wall.At(door.Offset+s, t).Sub(w.A)
				along, into := local.Dot(w.Dir), local.Dot(w.Normal)
				if into >= -1e-9 && into <= depth+clearance && along >= 0 && along <= w.Length {
					low, high = math.Min(low, along), math.Max(high, along)
				}
			}
		}
		if low <= high {
			out[other] = append(out[other], Blocking{Lo: low - clearance, Hi: high + clearance, Rows: rows, What: name})
		}
	}
}

// Free is what of a wall a row may use, in order.
func (a *Analysis) Free(wall int, row string) []geom.Interval {
	var cuts []geom.Interval
	for _, block := range a.Blocked[wall] {
		if slices.Contains(block.Rows, row) {
			cuts = append(cuts, geom.Interval{Lo: block.Lo, Hi: block.Hi})
		}
	}
	return geom.Subtract(geom.Interval{Lo: 0, Hi: a.Walls[wall].Length}, cuts)
}

// blockedFor is what keeps a stretch of a wall's row clear, "" when nothing does.
func (a *Analysis) blockedFor(wall int, row string, span geom.Interval) string {
	if wall == Island {
		return ""
	}
	for _, block := range a.Blocked[wall] {
		if slices.Contains(block.Rows, row) && span.Hi > block.Lo+1e-6 && span.Lo < block.Hi-1e-6 {
			return block.What
		}
	}
	return ""
}

func (a *Analysis) add(severity, rule string, excess float64, placed *Placed, format string, args ...any) {
	check := Check{Severity: severity, Rule: rule, Message: fmt.Sprintf(format, args...), Run: -1, Index: -1, Item: -1, Chair: -1, excess: excess}
	if placed != nil {
		check.Run, check.Index = placed.Run, placed.Index
		at := placed.FrontCentre()
		check.At = &at
	}
	a.Checks = append(a.Checks, check)
}

// checkFit: every module on the floor inside the room, clear of the others, of doors, windows and radiators.
func (a *Analysis) checkFit(cat *catalog.Catalog, spec *Spec) {
	for i := range a.Placed {
		placed := &a.Placed[i]
		footprint := placed.Footprint()
		if placed.Line.Wall == Island {
			footprint = islandFootprint(cat, *placed)
		}
		if !a.Outline.ContainsRect(footprint, 0.002) {
			a.add(Error, "fit", 0.5, placed, "%s stands outside the room", placed.Name)
			continue
		}
		row := placed.Kind.Row
		if row == catalog.RowFree {
			row = catalog.RowTall
		}
		if what := a.blockedFor(placed.Line.Wall, row, geom.Interval{Lo: placed.S0, Hi: placed.S1}); what != "" {
			a.add(Error, "blocked", 0.5, placed, "%s stands in front of the %s", placed.Name, lower(what))
		}
		for j := range a.Placed[:i] {
			other := &a.Placed[j]
			if other.Run == placed.Run {
				if share := overlap(placed, other); share > 0 {
					a.add(Error, "overlap", share, placed, "%s stands %s into %s", placed.Name, mm(share), lower(other.Name))
				}
				continue
			}
			if geom.RectsOverlap(footprint, other.Footprint()) {
				a.add(Error, "overlap", 0.5, placed, "%s runs into %s of run %d", placed.Name, lower(other.Name), other.Run+1)
			}
		}
	}
	for _, opening := range spec.Room.Openings {
		if opening.Kind != "door" {
			continue
		}
		wall := a.Walls[opening.Wall]
		swing := geom.Rect{Origin: wall.At(opening.Offset, 0), Dir: wall.Dir, Length: opening.Width, Depth: opening.Width}
		for i := range a.Placed {
			if geom.RectsOverlap(swing, a.Placed[i].Footprint()) {
				a.add(Warning, "door", 0.3, &a.Placed[i], "the door in wall %s hits %s when it opens", WallName(opening.Wall), lower(a.Placed[i].Name))
			}
		}
	}
}

// overlap is how far two modules of a run take the same stretch of it, 0 when they do not.
func overlap(one, other *Placed) float64 {
	return math.Max(0, math.Min(one.S1, other.S1)-math.Max(one.S0, other.S0)-1e-6)
}

// checkUppers: every wall module on a wall, within it, clear of windows, doors, the tall units and the
// other wall modules.
func (a *Analysis) checkUppers() {
	for i := range a.Uppers {
		unit := &a.Uppers[i]
		if unit.Line.Wall == Island {
			a.add(Error, "fit", 0.5, unit, "%s hangs on a wall, not over an island", unit.Name)
			continue
		}
		if length := a.Walls[unit.Line.Wall].Length; unit.S0 < -1e-6 || unit.S1 > length+1e-6 {
			a.add(Error, "fit", 0.5, unit, "%s hangs past the end of wall %s", unit.Name, WallName(unit.Line.Wall))
			continue
		}
		if what := a.blockedFor(unit.Line.Wall, catalog.RowWall, geom.Interval{Lo: unit.S0, Hi: unit.S1}); what != "" {
			a.add(Error, "blocked", 0.5, unit, "%s hangs in front of the %s", unit.Name, lower(what))
		}
		for j := range a.Uppers[:i] {
			other := &a.Uppers[j]
			if other.Run == unit.Run {
				if share := overlap(unit, other); share > 0 {
					a.add(Error, "overlap", share, unit, "%s hangs %s into %s", unit.Name, mm(share), lower(other.Name))
				}
			} else if geom.RectsOverlap(unit.Footprint(), other.Footprint()) {
				a.add(Error, "overlap", 0.5, unit, "%s runs into %s on wall %s in the corner", unit.Name, lower(other.Name), WallName(other.Line.Wall))
			}
		}
		for j := range a.Placed {
			tall := &a.Placed[j]
			if tall.Run == unit.Run && tall.Kind.Row == catalog.RowTall {
				if share := overlap(unit, tall); share > 0 {
					a.add(Error, "overlap", share, unit, "%s hangs %s into %s", unit.Name, mm(share), lower(tall.Name))
				}
			}
		}
	}
}

// BlindAtStart says which end of a corner unit is its blind part, behind the run round the corner: the
// end nearer its wall's end.
func (a *Analysis) BlindAtStart(p Placed) bool {
	if p.Line.Wall == Island {
		return false
	}
	return p.S0 < a.Walls[p.Line.Wall].Length-p.S1
}

// islandFootprint is an island module with the seating overhang behind it.
func islandFootprint(cat *catalog.Catalog, placed Placed) geom.Rect {
	back := IslandBack(cat)
	return geom.Rect{Origin: placed.Line.At(placed.S0, -back), Dir: placed.Line.Dir, Length: placed.S1 - placed.S0, Depth: placed.Depth + back}
}

// find is the first module on the floor holding an appliance kind, nil when none does.
func (a *Analysis) find(holds string) *Placed {
	for i := range a.Placed {
		if a.Placed[i].Holds() == holds {
			return &a.Placed[i]
		}
	}
	return nil
}

// findUpper is the first wall module holding an appliance kind, nil when none does.
func (a *Analysis) findUpper(holds string) *Placed {
	for i := range a.Uppers {
		if a.Uppers[i].Holds() == holds {
			return &a.Uppers[i]
		}
	}
	return nil
}

// checkAppliances: the kitchen has a sink, a hob and a fridge, and each appliance's unit is as wide as
// the appliance needs.
func (a *Analysis) checkAppliances(cat *catalog.Catalog, spec *Spec) {
	for _, kind := range []string{"sink", "hob", "fridge"} {
		if a.find(kind) == nil {
			a.add(Warning, "missing", 1, nil, "The kitchen has no %s yet", kind)
		}
	}
	for i := range a.Placed {
		placed := &a.Placed[i]
		if placed.Holds() == "" || placed.Kind.Row != catalog.RowBase {
			continue
		}
		if model := Model(cat, placed.Module); model.Module > placed.S1-placed.S0+1e-6 {
			a.add(Warning, "fit", model.Module-(placed.S1-placed.S0), placed, "The %s needs a %s unit, this one is %s", lower(model.Name), mm(model.Module), mm(placed.S1-placed.S0))
		}
	}
	a.checkHood()
	if sink := a.find("sink"); sink != nil {
		for _, opening := range spec.Room.Openings {
			if opening.Kind != "riser" {
				continue
			}
			riser := a.Walls[opening.Wall].At(opening.Offset+opening.Width/2, 0)
			if d := riser.Dist(sink.Line.At((sink.S0+sink.S1)/2, 0)); d > cat.Kitchen.Rules.SinkToRiser {
				a.add(Warning, "riser", d-cat.Kitchen.Rules.SinkToRiser, sink, "The sink is %s from the water riser: more than %s makes a long drain", mm(d), mm(cat.Kitchen.Rules.SinkToRiser))
			}
		}
	}
	if hob := a.find("hob"); hob != nil && hob.Line.Wall != Island {
		for _, opening := range spec.Room.Openings {
			if opening.Kind == "window" && opening.Wall == hob.Line.Wall && hob.S1 > opening.Offset && hob.S0 < opening.Offset+opening.Width {
				a.add(Warning, "hob_window", 0.3, hob, "The hob is under the window: curtains and draughts by the flame or the pans")
			}
		}
	}
	if dw, sink := a.find("dishwasher"), a.find("sink"); dw != nil && sink != nil {
		gap := math.Max(dw.S0-sink.S1, sink.S0-dw.S1)
		if dw.Run != sink.Run {
			gap = dw.FrontCentre().Dist(sink.FrontCentre())
		}
		if limit := cat.Kitchen.Rules.DishwasherToSink; gap > limit {
			a.add(Warning, "dishwasher", gap-limit, dw, "The dishwasher is %s from the sink: within %s keeps the drain and the dishes short", mm(gap), mm(limit))
		}
	}
}

// checkHood: a hood over every hob along a wall, and every hood over a hob.
func (a *Analysis) checkHood() {
	over := func(hood, hob *Placed) bool {
		return hood.Run == hob.Run && overlap(hood, hob) >= math.Min(hob.S1-hob.S0, hood.S1-hood.S0)/2
	}
	for i := range a.Placed {
		hob := &a.Placed[i]
		if hob.Holds() != "hob" || hob.Line.Wall == Island {
			continue
		}
		if !slices.ContainsFunc(a.Uppers, func(u Placed) bool { return u.Holds() == "hood" && over(&u, hob) }) {
			a.add(Warning, "hood", 0.5, hob, "No hood above the %s: steam and smells go into the room", lower(hob.Name))
		}
	}
	for i := range a.Uppers {
		hood := &a.Uppers[i]
		if hood.Holds() == "hood" && !slices.ContainsFunc(a.Placed, func(p Placed) bool { return p.Holds() == "hob" && over(hood, &p) }) {
			a.add(Warning, "hood", 0.5, hood, "%s hangs over no hob", hood.Name)
		}
	}
}

// checkTriangle measures the sink–hob–fridge triangle.
func (a *Analysis) checkTriangle(cat *catalog.Catalog) {
	sink, hob, fridge := a.find("sink"), a.find("hob"), a.find("fridge")
	if sink == nil || hob == nil || fridge == nil {
		return
	}
	t := &Triangle{Sink: sink.FrontCentre(), Hob: hob.FrontCentre(), Fridge: fridge.FrontCentre()}
	t.Legs = [3]float64{t.Sink.Dist(t.Hob), t.Hob.Dist(t.Fridge), t.Fridge.Dist(t.Sink)}
	t.Total = t.Legs[0] + t.Legs[1] + t.Legs[2]
	a.Triangle = t
	rules := cat.Kitchen.Rules
	names := [3]string{"sink to hob", "hob to fridge", "fridge to sink"}
	for i, leg := range t.Legs {
		switch {
		case leg < rules.TriangleLeg[0]:
			a.add(Warning, "triangle", rules.TriangleLeg[0]-leg, nil, "Work triangle: %s is %s, less than %s: the cook gets in their own way", names[i], mm(leg), mm(rules.TriangleLeg[0]))
		case leg > rules.TriangleLeg[1]:
			a.add(Warning, "triangle", leg-rules.TriangleLeg[1], nil, "Work triangle: %s is %s, more than %s: too many steps", names[i], mm(leg), mm(rules.TriangleLeg[1]))
		}
	}
	if t.Total > rules.TriangleTotal {
		a.add(Warning, "triangle", t.Total-rules.TriangleTotal, nil, "Work triangle: %s in all, more than %s", mm(t.Total), mm(rules.TriangleTotal))
	}
}

// landing is the free worktop beside a module on one side: the base modules standing against it in a row,
// up to the first that holds a sink or a hob or is not under the worktop, and past the row's end the
// corner of worktop a run round the corner has there. A gap between modules ends the row.
func (a *Analysis) landing(placed *Placed, side int) float64 {
	row := a.runModules(placed.Run)
	slices.SortFunc(row, func(x, y Placed) int { return cmpFloat(x.S0, y.S0) })
	at := slices.IndexFunc(row, func(p Placed) bool { return p.Index == placed.Index })
	length, end := 0.0, placed.S0
	if side > 0 {
		end = placed.S1
	}
	for i := at + side; i >= 0 && i < len(row); i += side {
		next := row[i]
		edge := next.S1
		if side > 0 {
			edge = next.S0
		}
		if math.Abs(edge-end) > Touching {
			break
		}
		if next.Kind.Row != catalog.RowBase || next.Holds() == "sink" || next.Holds() == "hob" {
			return length
		}
		length += next.S1 - next.S0
		end = next.S0
		if side > 0 {
			end = next.S1
		}
	}
	depth := placed.Depth
	probe := placed.Line.At(end+float64(side)*depth/2, depth/2)
	for _, other := range a.Placed {
		if other.Run != placed.Run && other.Kind.Row == catalog.RowBase && other.Holds() == "" && geom.RectContainsPoint(other.Footprint(), probe) {
			return length + depth
		}
	}
	return length
}

// Touching is how far apart two modules may stand and still be neighbours: one worktop over both.
const Touching = 0.001

func cmpFloat(x, y float64) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

func (a *Analysis) runModules(run int) []Placed {
	var out []Placed
	for _, placed := range a.Placed {
		if placed.Run == run {
			out = append(out, placed)
		}
	}
	return out
}

// checkLandings: worktop beside the sink, the hob and the fridge, and room to prepare food.
func (a *Analysis) checkLandings(cat *catalog.Catalog) {
	rules := cat.Kitchen.Rules
	twoSided := func(placed *Placed, need [2]float64, what string) {
		left, right := a.landing(placed, -1), a.landing(placed, 1)
		long, short := math.Max(left, right), math.Min(left, right)
		if long < need[0] {
			a.add(Warning, "landing", need[0]-long, placed, "Beside the %s: %s of worktop at most, %s wanted on one side", what, mm(long), mm(need[0]))
		}
		if short < need[1] {
			a.add(Warning, "landing", need[1]-short, placed, "Beside the %s: %s of worktop on one side, %s wanted", what, mm(short), mm(need[1]))
		}
	}
	if sink := a.find("sink"); sink != nil {
		twoSided(sink, rules.LandingSink, "sink")
		if prep := math.Max(a.landing(sink, -1), a.landing(sink, 1)); prep < rules.Prep {
			a.add(Warning, "prep", rules.Prep-prep, sink, "No %s of worktop beside the sink to prepare food on (%s)", mm(rules.Prep), mm(prep))
		}
	}
	if hob := a.find("hob"); hob != nil && hob.Kind.Row == catalog.RowBase {
		twoSided(hob, rules.LandingHob, "hob")
	} else if hob != nil {
		twoSided(hob, rules.LandingHob, "cooker")
	}
	if fridge := a.find("fridge"); fridge != nil {
		if beside := math.Max(a.landing(fridge, -1), a.landing(fridge, 1)); beside < rules.LandingFridge {
			a.add(Warning, "landing", rules.LandingFridge-beside, fridge, "Beside the fridge: %s of worktop, %s wanted to put things down", mm(beside), mm(rules.LandingFridge))
		}
	}
}

// checkAisles: the floor in front of every run up to the next run or wall.
func (a *Analysis) checkAisles(cat *catalog.Catalog, spec *Spec) {
	rules := cat.Kitchen.Rules
	worst := map[int]float64{}
	worstAt := map[int]*Placed{}
	againstRun := map[int]bool{}
	for i := range a.Placed {
		placed := &a.Placed[i]
		if placed.Kind.Corner {
			continue // its front is the blind part, behind the run round the corner
		}
		front := placed.FrontCentre()
		distance, hitRun := a.ray(cat, front, placed.Line.Normal, placed.Run)
		need := rules.Walkway
		if hitRun {
			need = rules.Aisle
		}
		if short := need - distance; short > 0 && (worstAt[placed.Run] == nil || short > worst[placed.Run]) {
			worst[placed.Run], worstAt[placed.Run], againstRun[placed.Run] = short, placed, hitRun
		}
		if placed.Line.Wall == Island {
			back := placed.Line.At((placed.S0+placed.S1)/2, -IslandBack(cat))
			if distance, _ := a.ray(cat, back, placed.Line.Normal.Scale(-1), placed.Run); distance < rules.Seating {
				a.add(Warning, "aisle", rules.Seating-distance, placed, "Behind the island: %s to sit and pass, %s wanted", mm(distance), mm(rules.Seating))
			}
		}
	}
	for run := range spec.Runs {
		if placed := worstAt[run]; placed != nil {
			need, what := rules.Walkway, "a walkway"
			if againstRun[run] {
				need, what = rules.Aisle, "a work aisle"
			}
			a.add(Warning, "aisle", worst[run], placed, "In front of run %d: %s of floor, %s wanted for %s", run+1, mm(need-worst[run]), mm(need), what)
		}
	}
}

// ray is how far from a point along a direction the first wall or module of another run is, and whether
// it is a module.
func (a *Analysis) ray(cat *catalog.Catalog, from, dir geom.Vec2, ownRun int) (float64, bool) {
	best, hitRun := math.Inf(1), false
	cross := func(p, q geom.Vec2) (float64, bool) {
		edge := q.Sub(p)
		denominator := dir.Cross(edge)
		if math.Abs(denominator) < 1e-12 {
			return 0, false
		}
		t := p.Sub(from).Cross(edge) / denominator
		u := p.Sub(from).Cross(dir) / denominator
		return t, t > 1e-6 && u >= -1e-9 && u <= 1+1e-9
	}
	for i := range a.Outline {
		if t, ok := cross(a.Outline[i], a.Outline[(i+1)%len(a.Outline)]); ok && t < best {
			best, hitRun = t, false
		}
	}
	for _, placed := range a.Placed {
		if placed.Run == ownRun {
			continue
		}
		footprint := placed.Footprint()
		if placed.Line.Wall == Island {
			footprint = islandFootprint(cat, placed)
		}
		corners := footprint.Corners()
		for k := range 4 {
			if t, ok := cross(corners[k], corners[(k+1)%4]); ok && t < best {
				best, hitRun = t, true
			}
		}
	}
	return best, hitRun
}

// dining places the table and the chairs of the plan's dining items.
func dining(cat *catalog.Catalog, spec *Spec) []Dining {
	out := []Dining{}
	for i, item := range spec.Items {
		option := Table(cat, item)
		if item.Kind != ItemDining || option.ID == "" {
			continue
		}
		dir := geom.FromAngle(item.Angle)
		centre := geom.Vec2{X: item.X, Y: item.Y}
		table := geom.Rect{Origin: centre.Sub(dir.Scale(option.Width / 2)).Sub(dir.Left().Scale(option.Depth / 2)), Dir: dir, Length: option.Width, Depth: option.Depth}
		seats := item.Chairs
		if seats == nil {
			seats = DefaultSeats(cat, option)
		}
		rects := make([]geom.Rect, len(seats))
		for c, seat := range seats {
			rects[c] = SeatRect(cat, table, seat)
		}
		out = append(out, Dining{Table: table, Round: option.Round, Chairs: rects, Item: i})
	}
	return out
}

// SeatRect is the floor a chair takes where a seat puts it at a table, from its back (Depth 0) to its front.
func SeatRect(cat *catalog.Catalog, table geom.Rect, seat Seat) geom.Rect {
	chair := cat.Kitchen.Chair
	along, side := table.Dir, table.Dir.Left()
	centre := table.Centre().Add(along.Scale(seat.X)).Add(side.Scale(seat.Y))
	turn := geom.FromAngle(seat.Facing)
	facing := along.Scale(turn.X).Add(side.Scale(turn.Y))
	dir := facing.Left().Scale(-1)
	back := centre.Sub(facing.Scale(chair.Depth / 2))
	return geom.Rect{Origin: back.Sub(dir.Scale(chair.Width / 2)), Dir: dir, Length: chair.Width, Depth: chair.Depth}
}

// DefaultSeats are the chairs a table comes with: round one evenly, a long one along its long sides, an
// odd one at an end and, past four seats, one at each end; each pushed in under the table (kitchen.yaml, chair.tuck).
func DefaultSeats(cat *catalog.Catalog, option catalog.Appliance) []Seat {
	chair := cat.Kitchen.Chair
	tuck := chair.Depth * chair.Tuck
	var out []Seat
	// place puts a chair with its front at (x, y) of the table's frame, facing the table along facing.
	place := func(x, y, facing float64) {
		back := geom.FromAngle(facing + 180).Scale(chair.Depth / 2)
		out = append(out, Seat{X: x + back.X, Y: y + back.Y, Facing: facing})
	}
	if option.Round {
		for k := range option.Seats {
			outward := 360 * (float64(k) + 0.5) / float64(option.Seats)
			front := geom.FromAngle(outward).Scale(option.Width/2 - tuck)
			place(front.X, front.Y, outward+180)
		}
		return out
	}
	ends := option.Seats % 2
	if option.Seats > 4 && ends == 0 {
		ends = 2
	}
	perSide := (option.Seats - ends) / 2
	for _, sign := range []float64{-1, 1} {
		for k := range perSide {
			offset := (float64(k) + 0.5 - float64(perSide)/2) * option.Width / float64(perSide)
			place(offset, sign*(option.Depth/2-tuck), -sign*90)
		}
	}
	for k := range ends {
		sign := []float64{1, -1}[k%2]
		place(sign*(option.Width/2-tuck), 0, 90+sign*90)
	}
	return out
}

// checkDining: the table in the room, clear of the cabinets, with room for the chairs.
func (a *Analysis) checkDining(cat *catalog.Catalog) {
	for _, d := range a.Dining {
		// The mark of a table's check goes on a corner of it: its middle is where the table is picked up.
		corner := d.Table.Corners()[2]
		if !a.Outline.ContainsRect(d.Table, 0.001) {
			a.Checks = append(a.Checks, Check{Severity: Error, Rule: "dining", Run: -1, Index: -1, Item: d.Item, Chair: -1, At: &corner, excess: 1, Message: "The table stands outside the room"})
			continue
		}
		footprints := make([]geom.Rect, len(a.Placed))
		for i, placed := range a.Placed {
			footprints[i] = placed.Footprint()
			if placed.Line.Wall == Island {
				footprints[i] = islandFootprint(cat, placed)
			}
		}
		for c, chair := range d.Chairs {
			at := chair.Centre()
			check := Check{Severity: Error, Rule: "dining", Run: -1, Index: -1, Item: d.Item, Chair: c, At: &at, excess: 1}
			switch {
			case !a.Outline.ContainsRect(chair, 0.001):
				check.Message = "A chair stands outside the room"
			case slices.ContainsFunc(footprints, func(f geom.Rect) bool { return geom.RectsOverlap(chair, f) }):
				check.Message = "A chair stands on the units"
			default:
				continue
			}
			a.Checks = append(a.Checks, check)
		}
		clear := math.Inf(1)
		for _, footprint := range footprints {
			clear = math.Min(clear, geom.RectDist(d.Table, footprint))
		}
		clear = math.Min(clear, geom.RectToPolygon(d.Table, a.Outline))
		if need := cat.Kitchen.Rules.Seating; clear < need {
			severity := Warning
			if clear == 0 {
				severity = Error
			}
			a.Checks = append(a.Checks, Check{Severity: severity, Rule: "dining", Run: -1, Index: -1, Item: d.Item, Chair: -1, At: &corner, excess: need - clear,
				Message: fmt.Sprintf("The table is %s from a wall or a cabinet: %s wanted to pull a chair out and sit", mm(clear), mm(need))})
		}
	}
}

// Score is how badly the plan breaks the rules: what the arrangement keeps low.
func (a *Analysis) Score() float64 {
	score := 0.0
	for _, check := range a.Checks {
		weight := 10.0
		if check.Severity == Error {
			weight = 1000
		}
		score += weight * (1 + 4*check.excess)
	}
	return score
}

func mm(metres float64) string { return fmt.Sprintf("%d mm", int(math.Round(metres*1000))) }

func lower(text string) string {
	if text == "" {
		return text
	}
	runes := []rune(text)
	if runes[0] >= 'A' && runes[0] <= 'Z' && (len(runes) < 2 || !(runes[1] >= 'A' && runes[1] <= 'Z')) {
		runes[0] += 'a' - 'A'
	}
	return string(runes)
}

func paren(text string) string { return "(" + text + ")" }
