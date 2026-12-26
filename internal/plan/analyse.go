package plan

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Check is a planning rule the plan breaks, or a reason it cannot be built as it is.
type Check struct {
	Severity string     `json:"severity"` // Error or Warning
	Rule     string     `json:"rule"`
	Message  string     `json:"message"`
	Run      int        `json:"run"` // the module it is about, -1 for none
	Index    int        `json:"index"`
	Item     int        `json:"item"`  // the table or the bench it is about, -1 for none
	Chair    int        `json:"chair"` // the chair of that table it is about, -1 for none
	Opening  int        `json:"opening"`
	With     *Ref       `json:"with,omitempty"` // the other of two in one place: a module, or the opening one stands in front of
	Count    int        `json:"count"`          // how many things are wrong there, when one message names the first of them
	At       *geom.Vec2 `json:"at,omitempty"`
	excess   float64    // how far the rule is broken, metres: the arrangement weighs candidates by it
}

// Ref is the other thing a check is about: a module by its run and its place in it, an opening or a piece of furniture
// (item); -1 for not that.
type Ref struct {
	Run     int `json:"run"`
	Index   int `json:"index"`
	Opening int `json:"opening"`
	Item    int `json:"item"`
}

// refUnit is a module as the other thing a check is about, refOpening an opening by its place in the plan, refItem a
// piece of furniture.
func refUnit(p *Placed) *Ref { return &Ref{Run: p.Run, Index: p.Index, Opening: -1, Item: -1} }
func refOpening(i int) *Ref  { return &Ref{Run: -1, Index: -1, Opening: i, Item: -1} }
func refItem(i int) *Ref     { return &Ref{Run: -1, Index: -1, Opening: -1, Item: i} }

// Severities of a Check.
const (
	Error   = "error"
	Warning = "warning"
)

// Triangle is the work triangle between the sink, the hob and the fridge.
type Triangle struct {
	Legs   [3]Leg    `json:"legs"` // from the sink round to it, each from where the last ends
	Total  float64   `json:"total"`
	Facing geom.Vec2 `json:"-"` // the way the sink faces
}

// Leg is a side of a work triangle, named by the two it joins.
type Leg struct {
	Name   string    `json:"name"`
	From   geom.Vec2 `json:"from"`
	To     geom.Vec2 `json:"to"`
	Length float64   `json:"length"`
}

// Summary is the plan in figures.
type Summary struct {
	Area     float64 `json:"area"`     // of the floor, 0 for a room whose walls run into each other
	Worktop  float64 `json:"worktop"`  // length of worktop, metres
	Base     int     `json:"base"`     // base modules
	Upper    int     `json:"upper"`    // wall cabinets and shelves, hood cabinets among them
	Tall     int     `json:"tall"`     // tall units and freestanding appliances
	Triangle float64 `json:"triangle"` // its legs together, 0 without one
	Free     float64 `json:"free"`     // the floor nothing of the furniture or the units stands on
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
	Benches  []Bench      `json:"benches"`
	Bars     []Bar        `json:"bars"`
	Smalls   []Small      `json:"smalls"`
	Pieces   []Stood      `json:"pieces"` // the things of furniture.yaml
	Checks   []Check      `json:"checks"`
	Summary  Summary      `json:"summary"`
	Keepouts []Keepout    `json:"keepouts"` // what the doors, arches, windows and radiators keep clear
	Names    []string     `json:"names"`    // what each opening is called (Opening.Named), in the order of the plan's
	Fixtures []Fixture    `json:"fixtures"` // what a bar counter keeps clear besides: the risers, the taps, the hobs' tops
	Surfaces []Surface    `json:"surfaces"` // the tops a small appliance may stand on
	Solids   []Fixture    `json:"solids"`   // what it may not stand in

	ceiling   float64 // how high it is
	wallGap   float64 // the farthest a unit's back stands off its wall (sizes.wall_gap): of one standing free, too (Against)
	toWall    float64 // the farthest a thing of furniture.yaml does (its rules.to_wall: StandsAt)
	furniture []piece // the tables, the chairs, the benches, the bar counters and the stools where they stand, by item
}

// Analyse places the plan's modules and checks the plan against the planning rules.
func Analyse(cat *catalog.Catalog, spec *Spec) *Analysis {
	walls := Walls(spec.Room)
	// Lists stay lists when empty: the page reads them as such.
	a := &Analysis{Outline: Outline(spec.Room), Walls: walls, Keepouts: keepouts(cat, spec, walls),
		ceiling: spec.Room.Height, wallGap: cat.Kitchen.Sizes.WallGap, toWall: cat.Rules.ToWall,
		Lines: []Line{}, Placed: []Placed{}, Uppers: []Placed{}, Dining: []Dining{}, Benches: []Bench{}, Bars: []Bar{}, Smalls: []Small{}, Pieces: []Stood{}, Checks: []Check{}, Names: []string{}}
	for _, o := range spec.Room.Openings {
		a.Names = append(a.Names, o.Named(cat))
	}
	niches := Niches(cat, spec.Room)
	for r, run := range spec.Runs {
		line := runLine(cat, walls, run)
		for _, n := range niches {
			if n.Wall == run.Wall {
				line.niches = append(line.niches, n)
			}
		}
		a.Lines = append(a.Lines, line)
		for i, module := range run.Modules {
			placed := place(cat, line, r, i, module, a.ceiling)
			a.cornered(&placed)
			if catalog.OnFloor(placed.Kind.Row) {
				a.Placed = append(a.Placed, placed)
			} else {
				a.Uppers = append(a.Uppers, placed)
			}
		}
	}
	for i := range a.Uppers {
		hangHood(cat, &a.Uppers[i], a.Placed)
	}
	a.furnish(cat, spec)
	a.furniture = a.pieces(cat, spec)
	a.checkRoom(cat, spec)
	a.checkOpenings(cat, spec)
	a.checkFit(cat, spec)
	a.checkSills(cat, spec)
	if spec.kitchen() {
		a.checkAppliances(cat, spec)
	} else {
		a.checkWants(cat, spec)
	}
	a.checkTriangle(cat)
	a.checkLandings(cat)
	a.checkAisles(cat, spec)
	a.checkBoilers(cat)
	a.checkPlates(cat, spec)
	a.checkFurniture(cat, spec)
	a.appliances(cat, spec)
	a.checkWays(cat, spec)
	for _, placed := range a.Placed {
		switch placed.Kind.Row {
		case catalog.RowBase:
			a.Summary.Base++
			a.Summary.Worktop += placed.S1 - placed.S0
			if placed.bend != nil {
				a.Summary.Worktop += placed.S1 - placed.S0 - placed.Depth // its arm round the corner, past the first's depth
			}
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
	a.Summary.Free = a.bare(cat)
	return a
}

// runLine is the line a run stands along: its wall's, or an island's back line, with the seating overhang an island
// has unless it was set free by hand (Run.Free).
func runLine(cat *catalog.Catalog, walls []Wall, run Run) Line {
	if run.Wall == Island {
		dir := geom.FromAngle(run.Angle)
		origin := geom.Vec2{}
		if run.Origin != nil {
			origin = geom.Vec2{X: run.Origin.X, Y: run.Origin.Y}
		}
		line := Line{Origin: origin, Dir: dir, Normal: dir.Left(), Wall: Island}
		if !run.Free {
			line.Overhang = IslandBack(cat)
		}
		return line
	}
	return wallLine(walls[run.Wall])
}

// cornered gives a corner unit of two walls (catalog.Module.TwoWalls) the corner it stands in: at an end of its wall
// where that wall and the one round it meet square, inside the room (Wall.PrevConvex90, NextConvex90), its end; none
// where it stands in no such corner (checkFit says so).
func (a *Analysis) cornered(p *Placed) {
	if !p.Kind.TwoWalls() || p.Line.Wall == Island {
		return
	}
	n, wall := len(a.Walls), a.Walls[p.Line.Wall]
	switch {
	case wall.NextConvex90 && math.Abs(p.S1-wall.Length) < Touching:
		round := a.Walls[(wall.Index+1)%n]
		p.bend = &Bend{Round: wallLine(round), Length: round.Length, Hi: true}
	case wall.PrevConvex90 && math.Abs(p.S0) < Touching:
		round := a.Walls[(wall.Index+n-1)%n]
		p.bend = &Bend{Round: wallLine(round), Length: round.Length}
	}
}

func wallLine(wall Wall) Line {
	return Line{Origin: wall.A, Dir: wall.Dir, Normal: wall.Normal, Wall: wall.Index}
}

// note adds a check about nothing in particular and returns it to say what it is about.
func (a *Analysis) note(severity, rule string, excess float64, format string, args ...any) *Check {
	a.Checks = append(a.Checks, Check{Severity: severity, Rule: rule, Message: fmt.Sprintf(format, args...), Run: -1, Index: -1, Item: -1, Chair: -1, Opening: -1, Count: 1, excess: excess})
	return &a.Checks[len(a.Checks)-1]
}

// add adds a check about a unit, or about the kitchen when there is none, and returns it.
func (a *Analysis) add(severity, rule string, excess float64, placed *Placed, format string, args ...any) *Check {
	return a.of(placed, a.note(severity, rule, excess, format, args...))
}

// of says that a check is about a unit, when there is one, and returns it.
func (a *Analysis) of(placed *Placed, check *Check) *Check {
	if placed != nil {
		check.Run, check.Index = placed.Run, placed.Index
		at := placed.FrontCentre()
		check.At = &at
	}
	return check
}

// blocked adds the check that a thing (what it is and does: "Tall unit stands") is in front of what an opening keeps
// clear, and returns it for the caller to say what it is about.
func (a *Analysis) blocked(cat *catalog.Catalog, spec *Spec, thing string, keep Keepout) *Check {
	return a.note(Error, "blocked", 0.5, "%s in front of %s", thing, a.theOpening(cat, spec, keep.Opening))
}

// openingNamed is an opening of the plan by its place there in the words of a message, what it is and where, to tell it
// from another of its kind: "Door 400 mm from the left of wall A", from the corner the plan measures from; theOpening
// the same after a verb.
func (a *Analysis) openingNamed(cat *catalog.Catalog, spec *Spec, i int) string {
	o := spec.Room.Openings[i]
	return fmt.Sprintf("%s %s from the %s of wall %s", o.Named(cat), mm(spec.Near(a.Walls[o.Wall].Length, o.Offset, o.Offset+o.Width)), spec.Corner(), WallName(o.Wall))
}

func (a *Analysis) theOpening(cat *catalog.Catalog, spec *Spec, i int) string {
	return "the " + lower(a.openingNamed(cat, spec, i))
}

// checkRoom: the walls go round a room, and what is in them has a height and, walked through, stands on the floor.
func (a *Analysis) checkRoom(cat *catalog.Catalog, spec *Spec) {
	if area := a.Outline.Area(); closed(a.Walls) && area > 0 {
		a.Summary.Area = area
	} else {
		what := "The cut-out does not fit the room: its walls run into others"
		if spec.Room.Shape == catalog.ShapeCustom {
			what = "The walls of the room run into one another"
		}
		a.note(Error, "room", 0.5, "%s", what)
	}
	for i, opening := range spec.Room.Openings {
		if wrong := cat.Openings[opening.Kind].Wrong(opening.Sill, opening.Height); wrong != "" {
			a.about(i, opening, a.note(Error, "room", 0.5, "%s %s", a.openingNamed(cat, spec, i), wrong))
		}
	}
}

// about says that a check is about an opening, and returns it.
func (a *Analysis) about(i int, opening Opening, check *Check) *Check {
	along, _ := opening.Middle()
	at := a.Walls[opening.Wall].At(along, 0)
	check.Opening, check.At = i, &at
	return check
}

// checkOpenings: a stretch of a wall takes one opening through it, a window over a door being two; a door opening
// into the room has room to, its leaf within the walls; a niche goes into no other, and what shares
// its stretch at its heights stands in it whole, a window, a radiator, the riser, a socket or a switch, at its back; a
// socket or a switch shares its stretch at its heights with nothing else; no radiator hangs on an arch, a hole in the
// wall; and none stands in the way through a door, on any wall. A check of two openings is about both, one check a pair.
func (a *Analysis) checkOpenings(cat *catalog.Catalog, spec *Spec) {
	niches := Niches(cat, spec.Room)
	for i, one := range spec.Room.Openings {
		if sweep := one.Sweep(a.Walls[one.Wall]); sweep != nil && !a.Outline.ContainsOutline(sweep) {
			a.about(i, one, a.note(Error, "openings", 0.5, "%s opens into another wall", a.openingNamed(cat, spec, i)))
		}
		for j, other := range spec.Room.Openings[:i] {
			if one.Wall != other.Wall || !geom.Shares(one.Offset, one.Offset+one.Width, other.Offset, other.Offset+other.Width) {
				continue
			}
			kind, otherKind := cat.Openings[one.Kind], cat.Openings[other.Kind]
			recess, otherRecess := kind.Clear == catalog.ClearRecess, otherKind.Clear == catalog.ClearRecess
			z0, z1 := heights(cat, one, spec.Room.Height)
			oz0, oz1 := heights(cat, other, spec.Room.Height)
			switch {
			case kind.Through() && otherKind.Through(), (recess || otherRecess) && geom.Shares(z0, z1, oz0, oz1) &&
				(recess && otherRecess || kind.Walked() || otherKind.Walked()):
				a.about(i, one, a.note(Error, "openings", 0.5, "%s shares a stretch of its wall with %s", a.openingNamed(cat, spec, i), a.theOpening(cat, spec, j))).With = refOpening(j)
			case (kind.Clear == catalog.ClearPlate || otherKind.Clear == catalog.ClearPlate) && !recess && !otherRecess && geom.Shares(z0, z1, oz0, oz1):
				a.about(i, one, a.note(Error, "openings", 0.5, "%s overlaps %s", a.openingNamed(cat, spec, i), a.theOpening(cat, spec, j))).With = refOpening(j)
			case (kind.Clear == catalog.ClearOpen && otherKind.Clear == catalog.ClearBody || kind.Clear == catalog.ClearBody && otherKind.Clear == catalog.ClearOpen) && geom.Shares(z0, z1, oz0, oz1):
				hung, arch := i, j
				if kind.Clear == catalog.ClearOpen {
					hung, arch = j, i
				}
				a.about(hung, spec.Room.Openings[hung], a.note(Error, "openings", 0.5, "%s hangs on %s, where there is no wall", a.openingNamed(cat, spec, hung), a.theOpening(cat, spec, arch))).With = refOpening(arch)
			case recess != otherRecess && geom.Shares(z0, z1, oz0, oz1) && NicheOf(cat, spec.Room, i) != j && NicheOf(cat, spec.Room, j) != i:
				half, niche := i, j
				if recess {
					half, niche = j, i
				}
				a.about(half, spec.Room.Openings[half], a.note(Error, "openings", 0.5, "%s stands half in %s: in it whole, at its back, or out of it", a.openingNamed(cat, spec, half), a.theOpening(cat, spec, niche))).With = refOpening(niche)
			}
		}
	}
	// Behind an inside corner two niches may meet at the same heights, and behind a wall with another part of the room on
	// its other side one may come out there.
	for k, n := range niches {
		if hole := n.recess(a.Walls).Grow(-Touching).Corners(); a.Outline.Meets(hole[:]) {
			a.about(n.Opening, spec.Room.Openings[n.Opening], a.note(Error, "openings", 0.5, "%s goes through its wall into the room behind it", a.openingNamed(cat, spec, n.Opening)))
		}
		for _, other := range niches[:k] {
			if other.Wall != n.Wall && geom.Shares(n.Z0, n.Z1, other.Z0, other.Z1) && geom.RectsOverlap(n.recess(a.Walls).Grow(-Touching), other.recess(a.Walls).Grow(-Touching)) {
				a.about(n.Opening, spec.Room.Openings[n.Opening], a.note(Error, "openings", 0.5, "%s goes into %s behind the corner", a.openingNamed(cat, spec, n.Opening), a.theOpening(cat, spec, other.Opening))).With = refOpening(other.Opening)
			}
		}
	}
	for _, way := range a.Keepouts {
		if way.Clear != catalog.ClearPassage {
			continue
		}
		for _, thing := range a.Keepouts {
			if thing.solid() && collide([]body{thing.body()}, []body{way.body()}) {
				a.about(thing.Opening, spec.Room.Openings[thing.Opening], a.blocked(cat, spec, a.openingNamed(cat, spec, thing.Opening)+" stands", way)).With = refOpening(way.Opening)
			}
		}
	}
}

// Where is a run's place in the words of a message.
func Where(p *Placed) string {
	if p.Line.Wall == Island {
		return "standing free"
	}
	return "on wall " + WallName(p.Line.Wall)
}

// UnitAt is the unit a reference is to, nil for none.
func (a *Analysis) UnitAt(ref *Ref) *Placed {
	for _, p := range a.units() {
		if ref != nil && p.Run == ref.Run && p.Index == ref.Index {
			return p
		}
	}
	return nil
}

// units are all the units of the plan: those on the floor, then those on the walls.
func (a *Analysis) units() []*Placed {
	units := make([]*Placed, 0, len(a.Placed)+len(a.Uppers))
	for i := range a.Placed {
		units = append(units, &a.Placed[i])
	}
	for i := range a.Uppers {
		units = append(units, &a.Uppers[i])
	}
	return units
}

// checkFit: every module inside the room and under its ceiling, what stands on its worktop too (a sink's tap, a hob's
// top: onWorktop), clear of the doors, the windows and the radiators, and no two in one place, on the floor or on the walls,
// nor one in what stands on another's worktop.
func (a *Analysis) checkFit(cat *catalog.Catalog, spec *Spec) {
	units := a.units()
	bodies, tops, what := make([][]body, len(units)), make([][]body, len(units)), make([]string, len(units))
	for i, unit := range units {
		bodies[i] = unit.bodies()
		what[i], tops[i] = unit.onWorktop(cat)
		stands := "stands"
		if !catalog.OnFloor(unit.Kind.Row) {
			stands = "hangs"
		}
		switch {
		case stands == "hangs" && unit.Line.Wall == Island:
			a.add(Error, "fit", 0.5, unit, "%s hangs on a wall, not over an island", unit.Name)
			continue
		case !a.within(unit):
			a.add(Error, "fit", 0.5, unit, "%s %s outside the room", unit.Name, stands)
		}
		if unit.Kind.TwoWalls() {
			if unit.bend == nil {
				a.add(Error, "fit", 0.5, unit, "%s %s in no corner: it goes into a square corner of the room, at the end of a wall", unit.Name, stands)
			}
			if short := unit.Depth + cat.Kitchen.Sizes.CornerFront - (unit.S1 - unit.S0); short > 1e-6 {
				a.add(Error, "fit", short, unit, "%s %s deep has no room for its doors: %s along each wall is too little, %s or more wanted", unit.Name, mm(unit.Depth), mm(unit.S1-unit.S0), mm(unit.Depth+cat.Kitchen.Sizes.CornerFront))
			}
		}
		if over := unit.Z1 - a.ceiling; over > 1e-6 {
			a.add(Error, "fit", over, unit, "%s is %s too high for the ceiling", unit.Name, mm(over))
		} else if len(tops[i]) > 0 {
			if over := tops[i][0].z1 - a.ceiling; over > 1e-6 {
				a.add(Error, "fit", over, unit, "The %s of the %s is %s too high for the ceiling", what[i], lower(unit.Name), mm(over))
			}
		}
		if keep := a.inWayOf(*unit); keep != nil {
			check := a.of(unit, a.blocked(cat, spec, unit.Name+" "+stands, *keep))
			if gap, ok := a.clearOff(cat, spec, *unit, *keep); ok {
				check.Message += fmt.Sprintf(": %s off the wall it stands clear of it", mm(gap))
			}
		}
		for j, other := range units[:i] {
			if !collide(bodies[i], bodies[j]) {
				if on, in := j, i; collide(bodies[i], tops[j]) || collide(tops[i], bodies[j]) {
					if collide(tops[i], bodies[j]) {
						on, in = i, j
					}
					a.add(Error, "overlap", 0.5, units[in], "%s runs into the %s of the %s", units[in].Name, what[on], lower(units[on].Name)).With = refUnit(units[on])
				}
				continue
			}
			excess, into := 0.5, fmt.Sprintf("runs into %s %s", lower(other.Name), Where(other))
			if other.Run == unit.Run {
				excess = shared(unit, other)
				into = fmt.Sprintf("%s %s into %s", stands, mm(excess), lower(other.Name))
			}
			a.add(Error, "overlap", excess, unit, "%s %s", unit.Name, into).With = refUnit(other)
		}
	}
}

// within says whether a unit's floor is inside the room, up to InsideUnit: each convex part of it (Placed.Parts), its
// footprint, of a corner unit of two walls in its corner both arms, or the arms with the slant between them; of one in a
// niche (Placed.Setback) what is before its wall, the rest being in the niche.
func (a *Analysis) within(p *Placed) bool {
	back := p.Back
	if p.Setback > 0 { // behind its wall it stands in its niche (setback)
		back = math.Max(back, 0)
	}
	if p.Depth-back < 1e-9 {
		return true
	}
	for _, part := range p.Parts(back, p.Depth) {
		if !a.Outline.ContainsOutline(geom.Inset(part, InsideUnit)) {
			return false
		}
	}
	return true
}

// clearOff is how far off its wall a unit on the floor stands clear of a thing standing before the wall in its way
// (a radiator), false when no distance it may stand off does: a corner unit of two walls stands against both, one in a
// niche at its back.
func (a *Analysis) clearOff(cat *catalog.Catalog, spec *Spec, unit Placed, keep Keepout) (float64, bool) {
	if !keep.solid() || keep.Wall != unit.Line.Wall || !catalog.OnFloor(unit.Kind.Row) || unit.Kind.TwoWalls() || unit.Setback > 0 {
		return 0, false
	}
	module := spec.Runs[unit.Run].Modules[unit.Index]
	module.Gap = keep.Zone.Origin.Sub(unit.Line.Origin).Dot(unit.Line.Normal) + keep.Zone.Depth
	return module.Gap, module.Gap <= cat.Kitchen.Sizes.WallGap+1e-9 && a.inWayOf(place(cat, unit.Line, unit.Run, unit.Index, module, a.ceiling)) == nil
}

// checkSills: a base unit stands at the wall of a window before it (Analysis.lets) with its worktop under the window's
// sill, by rules.window_sill_over_worktop or more: said once for each unit and window. A corner unit of two walls stands
// at both, one standing free at the wall it stands against (Against); not of one in the way of that window (checkFit
// says so).
func (a *Analysis) checkSills(cat *catalog.Catalog, spec *Spec) {
	margin := cat.Kitchen.Rules.WindowSillOverWorktop
	for i := range a.Placed {
		unit := &a.Placed[i]
		if unit.Kind.Row != catalog.RowBase {
			continue
		}
		blocked := a.inWayOf(*unit)
		for j, opening := range spec.Room.Openings {
			before := func(arm Placed) bool {
				return opening.Wall == arm.Line.Wall && geom.Shares(arm.S0, arm.S1, opening.Offset, opening.Offset+opening.Width)
			}
			if cat.Openings[opening.Kind].Clear != catalog.ClearLight || !slices.ContainsFunc(a.Against(*unit), before) || blocked != nil && blocked.Opening == j {
				continue
			}
			switch under := opening.Sill - unit.slab.Z1; {
			case under < -1e-6:
				a.add(Warning, "sill", -under, unit, "%s rises %s over the sill of %s: its worktop runs into the window", unit.Name, mm(-under), a.theOpening(cat, spec, j)).With = refOpening(j)
			case under < margin-1e-6:
				a.add(Warning, "sill", margin-under, unit, "%s is %s under the sill of %s: %s or more is wanted", unit.Name, mm(under), a.theOpening(cat, spec, j), mm(margin)).With = refOpening(j)
			}
		}
	}
}

// find is the first module on the floor holding an appliance kind, nil when none does: for whether there is one. A check
// of such modules looks at them all (every), whatever order they come in.
func (a *Analysis) find(holds string) *Placed {
	if all := a.every(holds); len(all) > 0 {
		return all[0]
	}
	return nil
}

// placedBefore orders two units a check finds as good as each other by where they stand, not by the order of the plan:
// the least x of the middle of the front first, then the least y; false for one standing where the other does.
func placedBefore(p, q *Placed) bool {
	one, other := p.FrontCentre(), q.FrontCentre()
	return one.X < other.X-1e-9 || math.Abs(one.X-other.X) <= 1e-9 && one.Y < other.Y-1e-9
}

// every is each module on the floor holding an appliance kind.
func (a *Analysis) every(holds string) []*Placed {
	var out []*Placed
	for i := range a.Placed {
		if a.Placed[i].Holds() == holds {
			out = append(out, &a.Placed[i])
		}
	}
	return out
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

// checkAppliances: the kitchen has a sink, a hob and a fridge, and each unit has room for its appliance.
func (a *Analysis) checkAppliances(cat *catalog.Catalog, spec *Spec) {
	for _, kind := range []string{"sink", "hob", "fridge"} {
		if a.find(kind) == nil {
			a.add(Warning, "missing", 1, nil, "The kitchen has no %s yet", kind)
		}
	}
	for _, placed := range a.units() {
		if placed.Holds() == "" || placed.Kind.AsModel() || placed.Kind.Chimney() {
			continue
		}
		wide, deep, high := needs(cat, *placed)
		for _, size := range []struct {
			need
			has float64
			how string
		}{{wide, placed.S1 - placed.S0, "wide"}, {deep, placed.Depth - placed.Gap, "deep"}, {high, placed.Z1 - placed.Z0, "high"}} {
			if size.size > size.has+1e-6 {
				a.add(Warning, "fit", size.size-size.has, placed, "The %s needs a unit %s %s, this one is %s", lower(size.of.Name), mm(size.size), size.how, mm(size.has))
			}
		}
	}
	for _, placed := range a.units() {
		if least := placed.Kind.Limits.Width[0]; placed.Kind.Blind() {
			if _, door := a.Corner(cat, *placed); door.Len() < least-1e-6 {
				a.add(Warning, "fit", least-door.Len(), placed, "The corner unit keeps %s for a door beside the run round the corner, %s or more wanted", mm(door.Len()), mm(least))
			}
		}
	}
	a.checkHood(cat)
	sinks := a.every("sink")
	for _, sink := range sinks { // each to the nearest riser: from the middle of its back to the pipe's
		d := math.Inf(1)
		for i, opening := range spec.Room.Openings {
			if opening.Kind == "riser" {
				pipe, _ := Riser(cat, a.Walls[opening.Wall], opening, Recessed(cat, spec.Room, i))
				d = math.Min(d, pipe.Dist(sink.Line.At((sink.S0+sink.S1)/2, sink.Gap)))
			}
		}
		if limit := cat.Kitchen.Rules.SinkToRiser; d > limit+1e-6 && !math.IsInf(d, 1) {
			a.add(Warning, "riser", d-limit, sink, "The sink is %s from the water riser: more than %s makes a long drain", mm(d), mm(limit))
		}
	}
	for i := range a.Placed { // every hob, at its wall, standing free there too
		hob := &a.Placed[i]
		if hob.Holds() != "hob" {
			continue
		}
		for _, at := range a.Against(*hob) {
			for _, opening := range spec.Room.Openings {
				if opening.Kind == "window" && opening.Wall == at.Line.Wall && geom.Shares(at.S0, at.S1, opening.Offset, opening.Offset+opening.Width) {
					a.add(Warning, "hob_window", 0.3, hob, "The hob is under the window: curtains and draughts by the flame or the pans")
				}
			}
		}
	}
	for _, dw := range a.every("dishwasher") { // each to the nearest sink
		// Between their ends along a line both stand on: their own, of a run or one a unit was placed freely off, or the
		// wall they stand at (Against); else between the middles of their fronts.
		gap := math.Inf(1)
		for _, sink := range sinks {
			gap = math.Min(gap, dw.FrontCentre().Dist(sink.FrontCentre()))
			for _, d := range append(a.Against(*dw), *dw) {
				for _, s := range append(a.Against(*sink), *sink) {
					if apart, ok := d.alongside(s); ok {
						gap = math.Min(gap, apart)
					}
				}
			}
		}
		if limit := cat.Kitchen.Rules.DishwasherToSink; gap > limit+1e-6 && !math.IsInf(gap, 1) {
			a.add(Warning, "dishwasher", gap-limit, dw, "The dishwasher is %s from the sink: within %s keeps the drain and the dishes short", mm(gap), mm(limit))
		}
	}
}

// checkHood: a hood over every hob at a wall (Against), a chimney one high enough over it, one in a wall cabinet no nearer it
// than over the worktop, and every hood over a hob.
func (a *Analysis) checkHood(cat *catalog.Catalog) {
	used := make([]bool, len(a.Uppers))
	for i := range a.Placed {
		hob, covered := &a.Placed[i], false
		if hob.Holds() != "hob" {
			continue
		}
		for j := range a.Uppers {
			hood := &a.Uppers[j]
			if hood.Holds() != "hood" || !covers(cat, hood, hob) {
				continue
			}
			covered, used[j] = true, true
			if want, has := aboveHob(cat, hob), hood.Z0-hob.Z1; hood.Kind.Chimney() && has < want-1e-6 {
				a.add(Warning, "hood", want-has, hood, "%s is %s over the %s, %s wanted: the ceiling is too low for more", hood.Name, mm(has), lower(hob.Name), mm(want))
			} else if want := math.Min(want, cat.Kitchen.WallCabinet.AboveWorktop); !hood.Kind.Chimney() && has < want-1e-6 {
				// One in a wall cabinet hangs where those do: as far over the hob as over the worktop, so near at most.
				a.add(Warning, "hood", want-has, hood, "%s is %s over the %s, %s wanted: lower the hob, or hang the hood higher", hood.Name, mm(has), lower(hob.Name), mm(want))
			}
		}
		if !covered && len(a.Against(*hob)) > 0 { // at a wall: one standing free there too
			a.add(Warning, "hood", 0.5, hob, "No hood above the %s: steam and smells go into the room", lower(hob.Name))
		}
	}
	for j := range a.Uppers {
		if hood := &a.Uppers[j]; hood.Holds() == "hood" && !used[j] {
			a.add(Warning, "hood", 0.5, hood, "%s hangs over no hob", hood.Name)
		}
	}
}

// checkTriangle measures the sink–hob–fridge triangle: of two or more of a kind, the shortest one they make, of those as
// long the one whose sink, else hob, else fridge stands first (placedBefore).
func (a *Analysis) checkTriangle(cat *catalog.Catalog) {
	kinds := [3]string{"sink", "hob", "fridge"}
	var units [3]*Placed
	shortest := math.Inf(1)
	before := func(one, other [3]*Placed) bool {
		for i := range one {
			if placedBefore(one[i], other[i]) || placedBefore(other[i], one[i]) {
				return placedBefore(one[i], other[i])
			}
		}
		return false
	}
	var of [3][]*Placed // each kind's units, found once for all the triangles they make
	for i, kind := range kinds {
		of[i] = a.every(kind)
	}
	for _, sink := range of[0] {
		for _, hob := range of[1] {
			for _, fridge := range of[2] {
				one := [3]*Placed{sink, hob, fridge}
				total := 0.0
				for i := range one {
					total += one[i].FrontCentre().Dist(one[(i+1)%3].FrontCentre())
				}
				if total < shortest-1e-9 || total < shortest+1e-9 && before(one, units) {
					units, shortest = one, total
				}
			}
		}
	}
	if units[0] == nil {
		return
	}
	t, rules := &Triangle{Facing: units[0].Line.Normal}, cat.Kitchen.Rules
	for i, unit := range units {
		next := (i + 1) % len(units)
		leg := Leg{Name: kinds[i] + " to " + kinds[next], From: unit.FrontCentre(), To: units[next].FrontCentre()}
		leg.Length = leg.From.Dist(leg.To)
		t.Legs[i] = leg
		t.Total += leg.Length
		switch {
		case leg.Length < rules.TriangleLeg[0]:
			a.add(Warning, "triangle", rules.TriangleLeg[0]-leg.Length, nil, "Work triangle: %s is %s, less than %s: the cook gets in their own way", leg.Name, mm(leg.Length), mm(rules.TriangleLeg[0]))
		case leg.Length > rules.TriangleLeg[1]:
			a.add(Warning, "triangle", leg.Length-rules.TriangleLeg[1], nil, "Work triangle: %s is %s, more than %s: too many steps", leg.Name, mm(leg.Length), mm(rules.TriangleLeg[1]))
		}
	}
	a.Triangle = t
	if t.Total > rules.TriangleTotal {
		a.add(Warning, "triangle", t.Total-rules.TriangleTotal, nil, "Work triangle: %s in all, more than %s", mm(t.Total), mm(rules.TriangleTotal))
	}
}

// worktopFree says whether the worktop over a unit is free to put things on: there is one, with no sink and no hob.
func (p Placed) worktopFree() bool {
	return p.Kind.Row == catalog.RowBase && p.Holds() != "sink" && p.Holds() != "hob"
}

// landing is the free worktop beside a module on one side: the base modules standing against it in a row,
// up to the first that holds a sink or a hob or is not under the worktop, and past the row's end the worktop
// of the units standing against it, of other runs or, past one of them, of its own again. A gap or change of level ends it.
func (a *Analysis) landing(placed *Placed, side int) float64 {
	// Beside a fridge or freestanding cooker the first worktop sets the level.
	level := placed
	continues := func(p Placed) bool {
		return p.worktopFree() && (level.Kind.Row != catalog.RowBase || level.SameWorktopHeight(p))
	}
	extend := func(p Placed) {
		if level.Kind.Row != catalog.RowBase {
			level = &p
		}
	}
	row := a.runModules(placed.Run)
	slices.SortFunc(row, func(x, y Placed) int { return cmp.Compare(x.S0, y.S0) })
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
		if !continues(next) {
			return length
		}
		extend(next)
		length += next.S1 - next.S0
		end = next.S0
		if side > 0 {
			end = next.S1
		}
	}
	for further := true; further; {
		further = false
		for _, other := range a.Placed {
			if !continues(other) { // what is already counted reaches end at most, and adds nothing
				continue
			}
			for _, part := range other.Parts(other.Back, other.Depth) {
				top, ok := placed.Line.across(part, placed.Depth/2)
				if !ok || top.Lo > end+Touching || top.Hi < end-Touching {
					continue
				}
				edge := top.Lo
				if side > 0 {
					edge = top.Hi
				}
				if more := (edge - end) * float64(side); more > Touching {
					extend(other)
					length, end, further = length+more, edge, true
				}
			}
		}
	}
	return length
}

// Touching is how far apart two modules may stand and still be neighbours: one worktop over both.
const Touching = 0.001

// InsideUnit and InsideFurniture are how far the floor of a unit and of a piece of furniture may reach out of the
// room and still be in it: the sizes of both come rounded to the millimetre.
const (
	InsideUnit      = 0.002
	InsideFurniture = 0.001
)

func (a *Analysis) runModules(run int) []Placed {
	var out []Placed
	for _, placed := range a.Placed {
		if placed.Run == run {
			out = append(out, placed)
		}
	}
	return out
}

// checkLandings: worktop beside the sink, every hob and every fridge, and room to prepare food. NKBA asks it beside the
// primary sink: of two or more, the one it is least short of (of those, the one standing first: placedBefore), others
// being where it is not asked.
func (a *Analysis) checkLandings(cat *catalog.Catalog) {
	rules := cat.Kitchen.Rules
	beside := func(placed *Placed) (long, short float64) {
		left, right := a.landing(placed, -1), a.landing(placed, 1)
		return math.Max(left, right), math.Min(left, right)
	}
	sides := func(need [2]float64) (more, less float64) {
		return math.Max(need[0], need[1]), math.Min(need[0], need[1])
	} // the longer side's, whichever it is
	twoSided := func(placed *Placed, need [2]float64, what string) {
		long, short := beside(placed)
		more, less := sides(need)
		if long < more-1e-6 { // widths added up: as much, within a micrometre
			a.add(Warning, "landing", more-long, placed, "Beside the %s: %s of worktop at most, %s wanted on one side", what, mm(long), mm(more))
		}
		if short < less-1e-6 {
			a.add(Warning, "landing", less-short, placed, "Beside the %s: %s of worktop on one side, %s wanted", what, mm(short), mm(less))
		}
	}
	var sink *Placed
	least := math.Inf(1)
	for _, one := range a.every("sink") {
		long, short := beside(one)
		more, less := sides(rules.LandingSink)
		if lacks := max(more-long, 0) + max(less-short, 0) + max(rules.Prep-long, 0); lacks < least-1e-9 || lacks < least+1e-9 && placedBefore(one, sink) {
			sink, least = one, lacks
		}
	}
	if sink != nil {
		twoSided(sink, rules.LandingSink, "sink")
		if prep, _ := beside(sink); prep < rules.Prep-1e-6 {
			a.add(Warning, "prep", rules.Prep-prep, sink, "No %s of worktop beside the sink to prepare food on (%s)", mm(rules.Prep), mm(prep))
		}
	}
	for _, hob := range a.every("hob") {
		if hob.Kind.Row == catalog.RowBase {
			twoSided(hob, rules.LandingHob, "hob")
		} else {
			twoSided(hob, rules.LandingHob, "cooker")
		}
	}
	for _, fridge := range a.every("fridge") {
		if long, _ := beside(fridge); long < rules.LandingFridge-1e-6 {
			a.add(Warning, "landing", rules.LandingFridge-long, fridge, "Beside the fridge: %s of worktop, %s wanted to put things down", mm(long), mm(rules.LandingFridge))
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
		for _, front := range a.fronts(cat, *placed) {
			distance, hitRun := a.ray(front.At, front.Out, placed.Run)
			need := rules.Walkway
			if hitRun {
				need = rules.Aisle
			}
			if short := need - distance; short > 0 && (worstAt[placed.Run] == nil || short > worst[placed.Run]) {
				worst[placed.Run], worstAt[placed.Run], againstRun[placed.Run] = short, placed, hitRun
			}
		}
		if placed.Seats() {
			back := placed.Line.At((placed.S0+placed.S1)/2, placed.Back)
			if distance, _ := a.ray(back, placed.Line.Normal.Scale(-1), placed.Run); distance < rules.Seating {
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
			a.add(Warning, "aisle", worst[run], placed, "In front of the %s: %s of floor, %s wanted for %s", lower(placed.Name), mm(need-worst[run]), mm(need), what)
		}
	}
}

// fronts are the parts of a unit's front one stands before to use it (Placed.Fronts): of a blind corner unit only its
// door, none when all of it is behind the run round the corner.
func (a *Analysis) fronts(cat *catalog.Catalog, p Placed) []Front {
	if !p.Kind.Blind() {
		return p.Fronts()
	}
	_, door := a.Corner(cat, p)
	if door.Len() < Touching {
		return nil
	}
	return []Front{{p.Line.At((door.Lo+door.Hi)/2, p.Depth), p.Line.Normal}}
}

// ray is how far from a point along a direction the first wall or module of another run is, and whether
// it is a module.
func (a *Analysis) ray(from, dir geom.Vec2, ownRun int) (float64, bool) {
	best, hitRun := rayInside(from, dir, a.Outline), false
	for _, placed := range a.Placed {
		if placed.Run == ownRun {
			continue
		}
		if t := rayTo(from, dir, placed.Shape(placed.Back, placed.Depth)); t < best {
			best, hitRun = t, true
		}
	}
	return best, hitRun
}

// rayTo is how far from a point along a direction the first edge of an outline is, infinite when none is that way.
// rayInside is so of the room's outline, the floor inside it: an edge the point is on does not stop a ray that goes
// from it into the room (a unit's front in its wall's line, the unit set into a niche, faces the room).
func rayTo(from, dir geom.Vec2, outline []geom.Vec2) float64 { return cast(from, dir, outline, false) }
func rayInside(from, dir geom.Vec2, outline []geom.Vec2) float64 {
	return cast(from, dir, outline, true)
}

func cast(from, dir geom.Vec2, outline []geom.Vec2, inside bool) float64 {
	best, turn := math.Inf(1), math.Copysign(1, geom.Polygon(outline).Area())
	for i, p := range outline {
		edge := outline[(i+1)%len(outline)].Sub(p)
		denominator := dir.Cross(edge)
		if math.Abs(denominator) < 1e-12 {
			continue
		}
		t := p.Sub(from).Cross(edge) / denominator
		u := p.Sub(from).Cross(dir) / denominator
		if inside && t < 1e-6 && denominator*turn < 0 { // it starts on this edge and goes in from it
			continue
		}
		if t > -1e-6 && u >= -1e-9 && u <= 1+1e-9 {
			best = math.Min(best, math.Max(0, t))
		}
	}
	return best
}

// checkBoilers: a boiler away from the flames, with room before it to service it: no unit, furniture or radiator
// there. Planning distances: the boiler's manual decides.
func (a *Analysis) checkBoilers(cat *catalog.Catalog) {
	rules := cat.Kitchen.Rules
	for i := range a.Uppers {
		boiler := &a.Uppers[i]
		if boiler.Holds() != "boiler" || boiler.Line.Wall == Island {
			continue
		}
		for j := range a.Placed {
			hob := &a.Placed[j]
			if hob.Holds() != "hob" {
				continue
			}
			if d := geom.RectDist(boiler.Footprint(), Cooktop(cat, *hob)); d < rules.BoilerToHob-1e-6 {
				a.add(Warning, "boiler", rules.BoilerToHob-d, boiler, "%s is %s sideways from the %s, %s or more wanted; its manual decides", boiler.Name, mm(d), lower(hob.Name), mm(rules.BoilerToHob))
			}
		}
		before := boiler.Rect(boiler.Depth, boiler.Depth+rules.BoilerFront)
		service := []body{rectBody(before, boiler.Z0, boiler.Z1)}
		tight := !a.Outline.ContainsRect(before, InsideUnit)
		for _, unit := range a.units() {
			tight = tight || collide(service, unit.bodies())
		}
		for _, p := range a.furniture {
			tight = tight || collide(service, p.bodies(cat))
		}
		for _, keep := range a.Keepouts {
			tight = tight || keep.solid() && collide(service, []body{keep.body()})
		}
		if tight {
			a.add(Warning, "boiler", rules.BoilerFront/2, boiler, "%s has less than %s free in front to service it; its manual decides", boiler.Name, mm(rules.BoilerFront))
		}
	}
}

// checkWays warns of an arch with too little left to walk through it: of its width, what the units and the furniture (but
// the chairs, the stools and what else moves) and the radiators within as much of the wall as one wants (kitchen.yaml,
// rules.arch_way) leave, side by side. What stands further into the room one walks round.
func (a *Analysis) checkWays(cat *catalog.Catalog, spec *Spec) {
	way := cat.Kitchen.Rules.ArchWay
	type standing struct {
		ref    *Ref
		bodies []body
	}
	var there []standing
	for _, unit := range a.units() {
		there = append(there, standing{refUnit(unit), unit.bodies()})
	}
	for _, p := range a.furniture {
		if p.chair < 0 && (p.stood == nil || !p.stood.Made.Moves) {
			there = append(there, standing{refItem(p.item), p.bodies(cat)})
		}
	}
	for _, keep := range a.Keepouts {
		if keep.solid() {
			there = append(there, standing{refOpening(keep.Opening), []body{keep.body()}})
		}
	}
	for i, opening := range spec.Room.Openings {
		if cat.Openings[opening.Kind].Clear != catalog.ClearOpen || way == 0 {
			continue
		}
		line, whole := wallLine(a.Walls[opening.Wall]), geom.Interval{Lo: opening.Offset, Hi: opening.Offset + opening.Width}
		var cuts []geom.Interval
		var first *Ref
		for _, thing := range there {
			for _, b := range thing.bodies {
				if at, ok := line.within(b.outline, 1e-6, way-1e-6); ok && geom.Shares(b.z0, b.z1, opening.Sill, opening.Sill+opening.Height) && geom.Shares(at.Lo, at.Hi, whole.Lo, whole.Hi) {
					cuts = append(cuts, at)
					if first == nil {
						first = thing.ref
					}
				}
			}
		}
		left := 0.0
		for _, gap := range geom.Subtract(whole, cuts) {
			left = math.Max(left, gap.Len())
		}
		if want := math.Min(way, opening.Width); left < want-1e-6 {
			a.about(i, opening, a.note(Warning, "ways", want-left, "%s: %s left to walk through, %s wanted", a.openingNamed(cat, spec, i), mm(left), mm(want))).With = first
		}
	}
}

// wrong says whether the plan has an error in it.
func (a *Analysis) wrong() bool { return a.errors() > 0 }

// errors is how many things are wrong in the plan.
func (a *Analysis) errors() int {
	n := 0
	for _, check := range a.Checks {
		if check.Severity == Error {
			n += check.Count
		}
	}
	return n
}

// Score is how badly the plan breaks the rules: what the arrangement keeps low. The advice on sockets and switches
// (plateAdvice) is left out.
func (a *Analysis) Score() float64 {
	score := 0.0
	for _, check := range a.Checks {
		score += check.weight()
	}
	return score
}

// weight is how much of the score one check is.
func (check Check) weight() float64 {
	weight := 10.0
	switch {
	case check.Rule == plateAdvice:
		return 0
	case check.Severity == Error:
		weight = 1000
	}
	return weight * (1 + 4*check.excess)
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
