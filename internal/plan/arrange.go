package plan

import (
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// stretch is a run the arrangement lays out: a stretch of a wall, or an island.
type stretch struct {
	wall   int
	lo, hi float64
	// A run turns a corner at an end: the corner is ownLo/ownHi's (a corner unit stands there) or the other
	// run's (this one starts in front of its corner unit, cornerLo/cornerHi without own).
	cornerLo, cornerHi bool
	ownLo, ownHi       bool
	island             *Run // an island, already placed, its modules to fill
}

// slot is a stretch of storage between the fixed modules of a run: at least min long, filled with prefer.
type slot struct {
	min, want float64
	prefer    string
	length    float64
}

// part of a run as the arrangement lays it out: fixed modules, or a slot.
type part struct {
	modules []Module
	slot    *slot
}

// candidate is where the arrangement puts the appliances among the stretches.
type candidate struct {
	sinkRun, hobRun int
	tallRun         int  // -1: no tall units
	tallHi          bool // the tall units stand at the run's hi end
	sinkFirst       bool // from lo, the sink comes before the hob
	drop            []string
}

// arranged is a plan the arrangement made: its runs, how badly they break the rules, and what they go without.
type arranged struct {
	runs    []Run
	score   float64
	drop    []string
	without string
}

// Arrange lays the plan's runs and dining table out anew for its room and layout with the units the
// catalog names (kitchen.yaml, arrange.units), keeping the arrangement that breaks the planning rules
// least: without an error where there is a way, else the fullest one. It returns what it could not do. A room that is no
// kitchen it furnishes (furnishRoom).
func Arrange(cat *catalog.Catalog, spec *Spec) []string {
	if !spec.kitchen() {
		return furnishRoom(cat, spec)
	}
	empty := spec.Clone()
	empty.Runs, empty.Items = nil, nil
	a := Analyse(cat, empty)
	a.Keepouts = append(a.Keepouts, arches(cat, spec, a.Walls)...)
	sets, fallback, notes := stretchSets(cat, spec, a)
	// spare is the best plan with an error in it, of the first try that made one: for a room where all have some.
	var best, spare arranged
	without := "" // what the sets go without
	try := func(drop ...string) {
		fullest := spare.runs == nil
		for _, set := range sets {
			for _, cand := range candidates(set, spec, cat) {
				cand.drop = drop
				runs, ok := layOut(cat, spec, a, set, cand)
				if !ok {
					continue
				}
				trial := spec.Clone()
				trial.Runs, trial.Items = runs, nil
				analysis := Analyse(cat, trial)
				into, score := &best, analysis.Score()+0.01*analysis.Summary.Triangle
				if analysis.wrong() {
					into = &spare
				}
				if (into == &best || fullest) && (into.runs == nil || score < into.score) {
					*into = arranged{runs, score, drop, without}
				}
			}
		}
	}
	try()
	if best.runs == nil && fallback != nil {
		// The island takes the room the appliances need: they come first.
		sets, without = fallback, "No room for an island beside all the appliances: laid out without one"
		try()
	}
	// What does not fit is left out, the least needed first.
	names := map[string]string{"washer": "washing machine", "dishwasher": "dishwasher", "oven_column": "oven column"}
	units := cat.Kitchen.Arrange.Units
	placed := map[string]bool{"washer": units.Washer != catalog.None, "dishwasher": units.Dishwasher != catalog.None, "oven_column": units.OvenColumn != catalog.None}
	for _, drop := range [][]string{{"washer"}, {"washer", "dishwasher"}, {"washer", "dishwasher", "oven_column"}} {
		if best.runs != nil {
			break
		}
		try(drop...)
	}
	if best.runs == nil {
		best = spare
	}
	switch {
	case best.runs == nil:
		if len(sets) > 0 {
			notes = nil // it is not laid out so either
		}
		notes = append(notes, "The kitchen does not fit this room and layout: the runs are left empty")
	case best.without != "":
		notes = append(notes, best.without)
	}
	for _, kind := range best.drop {
		if placed[kind] {
			notes = append(notes, fmt.Sprintf("No room for the %s: left out", names[kind]))
		}
	}
	spec.Runs, spec.Items, spec.Edited = best.runs, nil, false
	if cat.Kitchen.Arrange.Table != catalog.None {
		if item, ok := placeDining(cat, spec); ok {
			spec.Items = []Item{item}
		} else {
			notes = append(notes, "No floor left for the table")
		}
	}
	return notes
}

// stretchSets are the sets of stretches a layout can have in the room, and for an island the sets without
// it, should the island leave the appliances no room.
func stretchSets(cat *catalog.Catalog, spec *Spec, a *Analysis) ([][]stretch, [][]stretch, []string) {
	depth := cat.Kitchen.Worktop.Depth
	minRun := cat.Kitchen.Arrange.PreferredWidth
	var straight, corners, us, galleys [][]stretch
	free := make([][]geom.Interval, len(a.Walls))
	tall := tallModules(cat, nil)[0]
	for i := range a.Walls {
		stands := a.Free(a.stand(cat, i, tall))
		for _, interval := range a.Free(a.stand(cat, i, unit(cat, "doors"))) {
			for _, s := range tallEnds(interval, stands, tall.Width) {
				if s.Len() >= minRun {
					free[i] = append(free[i], s)
				}
			}
		}
	}
	// endingAt are the stretches of a wall that end at a corner of it, the whole one first.
	endingAt := func(wall int, at float64) []geom.Interval {
		var out []geom.Interval
		for _, interval := range free[wall] {
			if math.Abs(interval.Hi-at) < 1e-6 && at > 0 || at == 0 && interval.Lo < 1e-6 {
				out = append(out, interval)
			}
		}
		return out
	}
	for i, wall := range a.Walls {
		for _, interval := range free[i] {
			straight = append(straight, []stretch{{wall: i, lo: interval.Lo, hi: interval.Hi}})
		}
		if !wall.NextConvex90 {
			continue
		}
		j := (i + 1) % len(a.Walls)
		k := (j + 1) % len(a.Walls)
		wholes := endingAt(j, 0)
		for _, first := range endingAt(i, wall.Length) {
			for _, second := range wholes {
				if first.Len() < depth+minRun || second.Len() < depth+minRun {
					continue
				}
				corners = append(corners,
					[]stretch{{wall: i, lo: first.Lo, hi: first.Hi, cornerHi: true, ownHi: true}, {wall: j, lo: depth, hi: second.Hi, cornerLo: true}},
					[]stretch{{wall: i, lo: first.Lo, hi: first.Hi - depth, cornerHi: true}, {wall: j, lo: 0, hi: second.Hi, cornerLo: true, ownLo: true}})
			}
			if len(wholes) == 0 || !a.Walls[j].NextConvex90 || math.Abs(wholes[0].Hi-a.Walls[j].Length) > 1e-6 || first.Len() < depth+minRun {
				continue
			}
			whole := wholes[0]
			if whole.Len() < depth+minRun {
				continue
			}
			for _, third := range endingAt(k, 0) {
				if third.Len() < depth+minRun {
					continue
				}
				us = append(us,
					[]stretch{{wall: i, lo: first.Lo, hi: first.Hi - depth, cornerHi: true},
						{wall: j, lo: 0, hi: whole.Hi, cornerLo: true, ownLo: true, cornerHi: true, ownHi: true},
						{wall: k, lo: depth, hi: third.Hi, cornerLo: true}},
					[]stretch{{wall: i, lo: first.Lo, hi: first.Hi, cornerHi: true, ownHi: true},
						{wall: j, lo: depth, hi: whole.Hi - depth, cornerLo: true, cornerHi: true},
						{wall: k, lo: 0, hi: third.Hi, cornerLo: true, ownLo: true}})
			}
		}
	}
	for i, wall := range a.Walls {
		for k := i + 1; k < len(a.Walls); k++ {
			other := a.Walls[k]
			gap := other.A.Sub(wall.A).Dot(wall.Normal)
			if wall.Dir.Dot(other.Dir) > -0.999 || gap < 2*depth+cat.Kitchen.Rules.Aisle*0.8 || !a.seen(wall, other) {
				continue
			}
			for _, one := range free[i] {
				for _, two := range free[k] {
					galleys = append(galleys, []stretch{{wall: i, lo: one.Lo, hi: one.Hi}, {wall: k, lo: two.Lo, hi: two.Hi}})
				}
			}
		}
	}
	var notes []string
	type other struct {
		sets [][]stretch
		as   string
	}
	// pick is the sets wanted, or the first of the others there is room for, with a note saying why and as what.
	pick := func(want [][]stretch, why string, others ...other) [][]stretch {
		if len(want) > 0 {
			return want
		}
		for _, o := range others {
			if len(o.sets) > 0 {
				notes = append(notes, why+": laid out "+o.as)
				return o.sets
			}
		}
		notes = append(notes, "No free wall long enough for a kitchen")
		return nil
	}
	asL, alongWall := other{corners, "as an L-shaped kitchen"}, other{straight, "along one wall"}
	cornered := func() [][]stretch { return pick(corners, "No free corner", alongWall) } // an L, and what an island stands by
	switch spec.Layout {
	case LayoutStraight:
		return pick(straight, ""), nil, notes
	case LayoutU:
		return pick(us, "No three free walls round two corners", asL, alongWall), nil, notes
	case LayoutGalley:
		return pick(galleys, "No two facing walls with a work aisle between them", alongWall), nil, notes
	case LayoutIsland:
		base := cornered()
		var withIsland [][]stretch
		for _, set := range base {
			if island := placeIsland(cat, a, set); island != nil {
				withIsland = append(withIsland, append(slices.Clone(set), *island))
			}
		}
		if len(withIsland) > 0 {
			return withIsland, base, notes
		}
		if len(base) > 0 {
			notes = append(notes, "No floor for an island with aisles round it: laid out without one")
		}
		return base, nil, notes
	default:
		return cornered(), nil, notes
	}
}

// placeIsland is an island facing the longest stretch of a set across a work aisle, with room to sit
// behind it and to pass at its ends: the longest of the catalog's lengths that fits, as near the middle
// of the stretch as it fits; nil when none does.
func placeIsland(cat *catalog.Catalog, a *Analysis, set []stretch) *stretch {
	k := cat.Kitchen
	main := set[0]
	for _, s := range set {
		if s.hi-s.lo > main.hi-main.lo {
			main = s
		}
	}
	wall := a.Walls[main.wall]
	front := k.Worktop.Depth + k.Rules.Aisle
	dir := wall.Dir.Scale(-1) // the island's fronts face the main run
	angle := dir.Angle()
	// The other runs keep a work aisle from the island on every side; the main run already does, in front.
	var others []geom.Rect
	for _, s := range set {
		if s == main {
			continue
		}
		w := a.Walls[s.wall]
		others = append(others, geom.Rect{Origin: w.At(s.lo, 0), Dir: w.Dir, Length: s.hi - s.lo, Depth: k.Worktop.Depth}.Grow(k.Rules.Aisle))
	}
	middle := (main.lo + main.hi) / 2
	for _, length := range k.Arrange.IslandLengths {
		for shift := 0.0; shift <= (main.hi-main.lo)/2; shift += k.Arrange.Grid {
			for _, centre := range []float64{middle - shift, middle + shift} {
				origin := wall.At(centre+length/2, front+k.Worktop.Depth)
				run := Run{Wall: Island, Origin: &Point{X: origin.X, Y: origin.Y}, Angle: angle}
				island := place(cat, runLine(cat, a.Walls, run), -1, -1, Module{Kind: "doors", Width: length}, a.ceiling)
				// Room to sit behind it and to pass at its ends.
				clearance := island.Line.Rect(-k.Rules.Walkway, length+k.Rules.Walkway, island.Back-k.Rules.Seating, island.Depth)
				if !a.Outline.ContainsRect(clearance, 0) || a.inWayOf(island) != nil || slices.ContainsFunc(others, func(r geom.Rect) bool { return geom.RectsOverlap(r, island.Footprint()) }) {
					continue
				}
				return &stretch{wall: Island, hi: length, island: &run}
			}
		}
	}
	return nil
}

// tallEnds is a stretch a base run may take and, for an end of it where a tall unit as wide may not stand (before a
// window's glass), the stretch cut back to where one may: the arrangement stands its tall units at an end.
func tallEnds(stretch geom.Interval, stands []geom.Interval, width float64) []geom.Interval {
	takes := func(lo, hi float64) bool {
		return slices.ContainsFunc(stands, func(s geom.Interval) bool { return s.Lo <= lo+1e-6 && hi <= s.Hi+1e-6 })
	}
	out := []geom.Interval{stretch}
	for _, s := range stands {
		lo, hi := math.Max(stretch.Lo, s.Lo), math.Min(stretch.Hi, s.Hi)
		if hi-lo < width-1e-6 {
			continue
		}
		if lo > stretch.Lo+1e-6 && !takes(stretch.Lo, stretch.Lo+width) {
			out = append(out, geom.Interval{Lo: lo, Hi: stretch.Hi})
		}
		if hi < stretch.Hi-1e-6 && !takes(stretch.Hi-width, stretch.Hi) {
			out = append(out, geom.Interval{Lo: stretch.Lo, Hi: hi})
		}
	}
	return out
}

// candidates are the ways to share the appliances among a set's wall stretches.
func candidates(set []stretch, spec *Spec, cat *catalog.Catalog) []candidate {
	var walls []int
	for i, s := range set {
		if s.island == nil {
			walls = append(walls, i)
		}
	}
	hasTall := len(tallModules(cat, nil)) > 0
	var out []candidate
	for _, sinkRun := range walls {
		for _, hobRun := range walls {
			for _, sinkFirst := range []bool{true, false} {
				if !hasTall {
					out = append(out, candidate{sinkRun: sinkRun, hobRun: hobRun, tallRun: -1, sinkFirst: sinkFirst})
					continue
				}
				for _, tallRun := range walls {
					for _, hi := range []bool{false, true} {
						s := set[tallRun]
						if hi && s.cornerHi || !hi && s.cornerLo {
							continue // tall units stand at a free end, not in a corner
						}
						out = append(out, candidate{sinkRun: sinkRun, hobRun: hobRun, tallRun: tallRun, tallHi: hi, sinkFirst: sinkFirst})
					}
				}
			}
		}
	}
	return out
}

// unit is a unit of a module as it comes: its first model, at the width that takes.
func unit(cat *catalog.Catalog, id string) Module {
	kind, _ := cat.Module(id)
	return Module{Kind: id, Width: kind.Size("").Width}
}

// stand is a module put on a wall before it is in the plan.
func (a *Analysis) stand(cat *catalog.Catalog, wall int, module Module) Placed {
	return place(cat, wallLine(a.Walls[wall]), -1, -1, module, a.ceiling)
}

// tallModules are the fridge and the oven column the arrangement places, the fridge first: it stands at
// the end.
func tallModules(cat *catalog.Catalog, drop []string) []Module {
	units := cat.Kitchen.Arrange.Units
	out := []Module{unit(cat, units.Fridge)}
	if units.OvenColumn != catalog.None && !slices.Contains(drop, "oven_column") {
		out = append(out, unit(cat, units.OvenColumn))
	}
	return out
}

// layOut makes the runs of a candidate: fixed modules where it puts them, storage between them, and
// above the base modules of the walls what hangs there.
func layOut(cat *catalog.Catalog, spec *Spec, a *Analysis, set []stretch, cand candidate) ([]Run, bool) {
	k := cat.Kitchen
	var runs []Run
	for i, s := range set {
		if s.island != nil {
			island := *s.island
			island.Modules = placeFrom(fill(cat, "drawers", s.hi-s.lo, false), s.lo)
			runs = append(runs, island)
			continue
		}
		var parts []part
		landing := k.Rules.LandingFridge
		addSlot := func(min, want float64, prefer string) {
			parts = append(parts, part{slot: &slot{min: min, want: math.Max(min, want), prefer: prefer}})
		}
		fixed := func(modules ...Module) { parts = append(parts, part{modules: modules}) }
		corner := cornerModule(cat)
		talls := tallModules(cat, cand.drop)
		tallsHere := cand.tallRun == i && len(talls) > 0
		if s.ownLo {
			fixed(corner)
		}
		if tallsHere && !cand.tallHi {
			fixed(talls...)
			addSlot(landing, k.Arrange.Landing, "doors")
		} else {
			addSlot(0, 0, "doors")
		}
		units := cat.Kitchen.Arrange.Units
		sinkGroup := func(hobAfter bool) []Module {
			group := []Module{unit(cat, units.Sink)}
			for _, job := range []struct{ kind, id string }{{"dishwasher", units.Dishwasher}, {"washer", units.Washer}} {
				if job.id == catalog.None || slices.Contains(cand.drop, job.kind) {
					continue
				}
				module := unit(cat, job.id)
				if hobAfter {
					group = append([]Module{module}, group...) // away from the hob
				} else {
					group = append(group, module)
				}
			}
			return group
		}
		hobModule := unit(cat, units.Hob)
		hasSink, hasHob := cand.sinkRun == i, cand.hobRun == i
		switch {
		case hasSink && hasHob && cand.sinkFirst:
			fixed(sinkGroup(true)...)
			addSlot(k.Rules.LandingHob[0], k.Arrange.Prep, "doors")
			fixed(hobModule)
			addSlot(k.Rules.LandingHob[1], k.Arrange.Landing, "drawers")
		case hasSink && hasHob:
			fixed(hobModule)
			addSlot(k.Rules.LandingHob[0], k.Arrange.Prep, "drawers")
			fixed(sinkGroup(false)...)
			addSlot(k.Rules.LandingSink[1], k.Arrange.Landing, "doors")
		case hasSink:
			fixed(sinkGroup(!cand.sinkFirst)...)
			addSlot(k.Rules.LandingSink[1], k.Arrange.Landing, "doors")
		case hasHob:
			fixed(hobModule)
			addSlot(k.Rules.LandingHob[1], k.Arrange.Landing, "drawers")
		}
		if tallsHere && cand.tallHi {
			if last := parts[len(parts)-1]; last.slot != nil {
				last.slot.min, last.slot.want = math.Max(last.slot.min, landing), math.Max(last.slot.want, k.Arrange.Landing)
			}
			fixed(reversed(talls)...)
		}
		if s.ownHi {
			fixed(corner)
		}
		modules, ok := share(cat, parts, s.hi-s.lo)
		if !ok {
			return nil, false
		}
		modules = placeFrom(modules, s.lo)
		runs = append(runs, Run{Wall: s.wall, Modules: append(modules, hang(cat, a, s.wall, modules)...)})
	}
	// Every appliance has its place: a candidate that puts the sink or the hob on no stretch is no good.
	return runs, true
}

// placeFrom stands modules side by side from a point of their run.
func placeFrom(modules []Module, from float64) []Module {
	for i := range modules {
		modules[i].At = from
		from += modules[i].Width
	}
	return modules
}

// hang is what the arrangement hangs above a wall's base modules: each one's wall module, its hood over
// the hob, nothing in front of a window or a door.
func hang(cat *catalog.Catalog, a *Analysis, wall int, modules []Module) []Module {
	var out []Module
	for _, module := range modules {
		kind, _ := cat.Module(module.Kind)
		if kind.Row != catalog.RowBase && kind.Holds != "hob" {
			continue // over a tall unit or a fridge nothing; over a cooker its hood
		}
		upper := kind.Upper
		if hood := cat.Kitchen.Arrange.Units.Hood; kind.Holds == "hob" && hood != catalog.None {
			upper = hood
		}
		wallKind, ok := cat.Module(upper)
		hung := Module{Kind: upper, Width: module.Width, At: module.At}
		if !ok {
			continue
		}
		stands := a.stand(cat, wall, hung)
		if hangHood(cat, &stands, []Placed{a.stand(cat, wall, module)}); a.inWayOf(stands) != nil {
			continue
		}
		if !slices.ContainsFunc(wallKind.Widths, func(w float64) bool { return math.Abs(w-hung.Width) < 1e-6 }) {
			continue // no wall module of the base module's width
		}
		out = append(out, hung)
	}
	return out
}

func reversed(modules []Module) []Module {
	out := slices.Clone(modules)
	slices.Reverse(out)
	return out
}

// cornerModule is the blind corner unit: its usable door and the worktop depth.
func cornerModule(cat *catalog.Catalog) Module {
	kind, _ := cat.Module("corner")
	need := cat.Kitchen.Worktop.Depth + cat.Kitchen.Arrange.CornerDoor
	for _, width := range kind.Widths {
		if width >= need-1e-6 {
			return Module{Kind: "corner", Width: width}
		}
	}
	return Module{Kind: "corner", Width: kind.Widths[len(kind.Widths)-1]}
}

// share gives the storage slots of a run their lengths and fills them: each slot its minimum first, then
// up to what it wants, then the rest to the slots at the run's ends. False when the fixed modules alone
// do not fit.
func share(cat *catalog.Catalog, parts []part, length float64) ([]Module, bool) {
	fixed, minimum := 0.0, 0.0
	var slots []*slot
	for _, p := range parts {
		for _, module := range p.modules {
			fixed += module.Width
		}
		if p.slot != nil {
			slots = append(slots, p.slot)
			minimum += p.slot.min
		}
	}
	storage := length - fixed
	if storage < -1e-9 {
		return nil, false
	}
	scale := 1.0
	if minimum > storage {
		scale = storage / minimum
	}
	left := storage
	for _, s := range slots {
		s.length = s.min * scale
		left -= s.length
	}
	for _, s := range slots {
		more := math.Min(left, s.want-s.length)
		if more > 0 {
			s.length += more
			left -= more
		}
	}
	if left > 0 && len(slots) > 0 {
		ends := []*slot{slots[0], slots[len(slots)-1]}
		if ends[0] == ends[1] {
			ends = ends[:1]
		}
		for _, s := range ends {
			s.length += left / float64(len(ends))
		}
	}
	var modules []Module
	carry := 0.0
	for i, p := range parts {
		modules = append(modules, p.modules...)
		if p.slot == nil {
			continue
		}
		want := p.slot.length + carry
		last := i == len(parts)-1 || !slices.ContainsFunc(parts[i+1:], func(next part) bool { return next.slot != nil })
		filled := fill(cat, p.slot.prefer, want, last)
		got := 0.0
		for _, module := range filled {
			got += module.Width
		}
		carry = want - got
		modules = append(modules, filled...)
	}
	return modules, true
}

// fill makes a stretch of storage from modules of a kind (doors where the kind has no fit) and at most
// one filler, as near the preferred width as the stretch allows; what it cannot make is left over. A
// filler goes at the stretch's start, or at its end when atEnd.
func fill(cat *catalog.Catalog, prefer string, length float64, atEnd bool) []Module {
	k := cat.Kitchen
	target := int(math.Round(length * 1000))
	if target <= 0 {
		return nil
	}
	fillers, _ := cat.Module("filler") // the widths it may take, as a unit of it is checked (kitchen.yaml filler)
	fillerMin, fillerMax := int(math.Round(fillers.Limits.Width[0]*1000)), int(math.Round(fillers.Limits.Width[1]*1000))
	for _, kindID := range []string{prefer, "doors"} {
		kind, _ := cat.Module(kindID)
		widths := make([]int, len(kind.Widths))
		for i, width := range kind.Widths {
			widths[i] = int(math.Round(width * 1000))
		}
		cost, last := compose(widths, target, k.Arrange.PreferredWidth)
		bestLength, bestFiller, bestCost := -1, 0, math.Inf(1)
		const fillerCost = 1.5
		for total := target; total >= max(0, target-fillerMin+1) && bestLength < 0; total-- {
			if !math.IsInf(cost[total], 1) && cost[total] < bestCost {
				bestLength, bestFiller, bestCost = total, 0, cost[total]
			}
			for filler := fillerMin; filler <= fillerMax && filler <= total; filler++ {
				if c := cost[total-filler] + fillerCost; c < bestCost {
					bestLength, bestFiller, bestCost = total, filler, c
				}
			}
		}
		if bestLength < 0 {
			continue
		}
		var modules []Module
		for rest := bestLength - bestFiller; rest > 0; rest -= last[rest] {
			modules = append(modules, Module{Kind: kindID, Width: float64(last[rest]) / 1000})
		}
		slices.SortFunc(modules, func(x, y Module) int { return int(1000*y.Width) - int(1000*x.Width) })
		if bestFiller > 0 {
			filler := Module{Kind: "filler", Width: float64(bestFiller) / 1000}
			if atEnd {
				modules = append(modules, filler)
			} else {
				modules = append([]Module{filler}, modules...)
			}
		}
		return modules
	}
	return nil
}

// compose finds, for every length up to target (mm), the cheapest set of widths making it exactly: one
// for each module, and more the further a width is from the preferred one.
func compose(widths []int, target int, preferred float64) ([]float64, []int) {
	cost := make([]float64, target+1)
	last := make([]int, target+1)
	for i := 1; i <= target; i++ {
		cost[i] = math.Inf(1)
		for _, width := range widths {
			if width > i || math.IsInf(cost[i-width], 1) {
				continue
			}
			c := cost[i-width] + 1 + math.Abs(float64(width)/1000-preferred)
			if c < cost[i] {
				cost[i], last[i] = c, width
			}
		}
	}
	return cost, last
}

// placeDining finds the table's place: the floor farthest from the walls and the cabinets where the
// table and its chairs fit, clear of the walkway in front of the runs; in a small kitchen, clear of the
// runs alone (the plan then warns about the tight table).
func placeDining(cat *catalog.Catalog, spec *Spec) (Item, bool) {
	for _, walkway := range []float64{cat.Kitchen.Rules.Walkway, 0} {
		if item, ok := placeTable(cat, spec, walkway); ok {
			return item, true
		}
	}
	return Item{}, false
}

func placeTable(cat *catalog.Catalog, spec *Spec, walkway float64) (Item, bool) {
	k := cat.Kitchen
	option, _ := cat.Appliance("dining", k.Arrange.Table)
	a := Analyse(cat, spec)
	var obstacles, footprints []geom.Rect
	for _, keep := range append(a.Keepouts, arches(cat, spec, a.Walls)...) {
		obstacles = append(obstacles, keep.Zone)
	}
	for _, placed := range a.Placed {
		footprint := placed.Footprint()
		footprints = append(footprints, footprint)
		walk := footprint
		walk.Depth += walkway
		obstacles = append(obstacles, walk)
	}
	low, high := geom.Vec2{X: math.Inf(1), Y: math.Inf(1)}, geom.Vec2{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, vertex := range a.Outline {
		low = geom.Vec2{X: math.Min(low.X, vertex.X), Y: math.Min(low.Y, vertex.Y)}
		high = geom.Vec2{X: math.Max(high.X, vertex.X), Y: math.Max(high.Y, vertex.Y)}
	}
	chairs := 0.0 // how far they stand out round it
	if option.Seats > 0 {
		chairs = k.Chair.Depth * (1 - k.Chair.Tuck)
	}
	best, bestClear := Item{}, -1.0
	step, turns := k.Arrange.Grid, a.turns()
	for x := low.X; x <= high.X; x += step {
		for y := low.Y; y <= high.Y; y += step {
			for _, angle := range turns {
				item := Item{Kind: ItemDining, Model: option.ID, X: x, Y: y, Angle: angle}
				table := itemRect(option, item)
				zone := table.Grow(chairs)
				if !a.Outline.ContainsRect(zone, 0) || slices.ContainsFunc(obstacles, func(r geom.Rect) bool { return geom.RectsOverlap(r, zone) }) {
					continue
				}
				clear := geom.RectToPolygon(table, a.Outline)
				for _, footprint := range footprints {
					clear = math.Min(clear, geom.RectDist(table, footprint))
				}
				clear = math.Min(clear, 1.5) // past this, any place is as good
				if clear > bestClear+1e-9 {
					best, bestClear = item, clear
				}
			}
		}
	}
	return best, bestClear >= 0
}
