package plan

import (
	"maps"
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
	// Overhang is how far the worktop of an island's base units reaches behind the line, over the seats (IslandBack):
	// none at a wall, nor on an island set free (Run.Free).
	Overhang float64 `json:"overhang"`
	niches   []Niche // its wall's, which a unit may stand in (setback)
}

// At is the point at s along the line and t in front of it.
func (l Line) At(s, t float64) geom.Vec2 { return l.Origin.Add(l.Dir.Scale(s)).Add(l.Normal.Scale(t)) }

// across is the stretch of the line, t in front of it, that a convex outline lies on; false for none.
func (l Line) across(outline []geom.Vec2, t float64) (geom.Interval, bool) {
	return l.within(outline, t, t)
}

// within is the stretch of the line that the part of a convex outline between two distances in front of it lies
// along; false for none.
func (l Line) within(outline []geom.Vec2, near, far float64) (geom.Interval, bool) {
	on := geom.Clip(geom.Clip(outline, l.At(0, near), l.Normal), l.At(0, far), l.Normal.Scale(-1))
	if len(on) == 0 {
		return geom.Interval{}, false
	}
	low, high := geom.Extent(on, l.Dir)
	start := l.Origin.Dot(l.Dir)
	return geom.Interval{Lo: low - start, Hi: high - start}, true
}

// Rect is the floor along a stretch of the line between two distances from it.
func (l Line) Rect(s0, s1, back, front float64) geom.Rect {
	return geom.Rect{Origin: l.At(s0, back), Dir: l.Dir, Length: s1 - s0, Depth: front - back}
}

// Placed is a module where it stands, or a wall module where it hangs, with all its sizes settled: its own
// where the plan gives them, else those its kind comes with.
type Placed struct {
	Run    int            `json:"run"`
	Index  int            `json:"index"`
	Kind   catalog.Module `json:"-"`
	Module Module         `json:"module"`
	S0     float64        `json:"s0"` // along the run's line
	S1     float64        `json:"s1"`
	// From the run's line: where the floor it takes starts (its worktop goes back to the wall, and on an
	// island past the line over the seats), where its body does, and its front.
	Back  float64 `json:"back"`
	Gap   float64 `json:"gap"`
	Depth float64 `json:"depth"`
	// Setback is how far it stands behind its line in a niche of its wall (setback), all three above less that.
	Setback float64 `json:"setback"`
	Z0      float64 `json:"z0"`
	Z1      float64 `json:"z1"`
	Line    Line    `json:"-"`
	Name    string  `json:"name"`
	slab    Volume  // a base unit's worktop
	bend    *Bend   // a corner unit of two walls in its corner: where it goes round it (Analysis.cornered); nil for any other
	end     int     // an arm of one (Arms): +1 where the corner is at the arm's end along its wall, -1 at its start
	round   int     // and the wall round that corner, the other arm's
}

// Bend is where a corner unit of two walls (catalog.Module.TwoWalls) goes round the square corner it stands in: the
// line of the wall round it (Round, Length long), and whether the corner is at its own wall's end (Hi), else at its
// start.
type Bend struct {
	Round  Line
	Length float64
	Hi     bool
}

// Bend is where a corner unit of two walls goes round its corner: nil for any other unit, and for one standing in
// no square corner of the room.
func (p Placed) Bend() *Bend { return p.bend }

// Arms are a unit as it stands at each wall it stands at, as long as the stretch it takes there: itself at its wall; a
// corner unit of two walls in its corner also as a unit of the wall round it, from the corner as far as it is wide. None
// for a unit standing free. What a wall's rules ask of the units along it (an opening's clearance, a window's sill, the
// elevations and their sizes) they ask of these.
func (p Placed) Arms() []Placed {
	switch {
	case p.Line.Wall == Island:
		return nil
	case p.bend == nil:
		return []Placed{p}
	}
	own, round, width := p, p, p.S1-p.S0
	own.bend, round.bend, own.round, round.round = nil, nil, p.bend.Round.Wall, p.Line.Wall
	round.Line, round.S0, round.S1, own.end, round.end = p.bend.Round, 0, width, 1, -1
	if !p.bend.Hi {
		round.S0, round.S1, own.end, round.end = p.bend.Length-width, p.bend.Length, -1, 1
	}
	return []Placed{own, round}
}

// Against are a unit as it stands at each wall it stands at: its arms (Arms); and a unit standing free with its back
// along a wall, no further off it than a unit of the wall's run may stand (sizes.wall_gap), as a unit of that wall as far
// off it: the nearest such wall behind it (or with its back in it by less than half its depth) along which its middle
// is. None for a unit standing free elsewhere. What is drawn, listed and advised along a wall (its elevation and the
// sizes on it and on the plan, the backsplash, the specification, a window's sill, a window over a hob, a hood wanted
// over one) asks it of these; where a unit may stand asks it of the arms, as a unit standing free keeps clear of a wall's
// keepouts by its body alone (inWayOf), but before a window at the wall it stands at, as one of that wall's run (lets).
// The page has the same wall (edit.js wallAt).
func (a *Analysis) Against(p Placed) []Placed {
	if p.Line.Wall != Island {
		return p.Arms()
	}
	width := p.S1 - p.S0
	w, s, t, ok := a.Behind(p.Line.At(p.S0, 0), p.Line.Dir, width, p.Depth, a.wallGap)
	if !ok {
		return nil
	}
	at := p
	at.Line, at.S0, at.S1 = wallLine(w), s, s+width
	at.Back, at.Gap, at.Depth = p.Back+t, p.Gap+t, p.Depth+t
	if p.Kind.Row == catalog.RowBase {
		at.slab.Back, at.slab.Front = p.slab.Back+t, p.slab.Front+t
	}
	return []Placed{at}
}

// alongside is how far another unit is from this one along a line both stand on, from the end of the one to the start
// of the other (less than nothing where they overlap); false when their lines are not one.
func (p Placed) alongside(q Placed) (float64, bool) {
	off := q.Line.Origin.Sub(p.Line.Origin)
	if p.Line.Dir.Dot(q.Line.Dir) < 1-1e-6 || math.Abs(off.Dot(p.Line.Normal)) > Touching {
		return 0, false
	}
	shift := off.Dot(p.Line.Dir)
	return math.Max(p.S0-(q.S1+shift), q.S0+shift-p.S1), true
}

// walls are the walls a unit stands at: its own; of a corner unit of two walls in its corner, and of either of its arms
// (Arms), the wall round the corner too. None for a unit standing free.
func (p Placed) walls() []int {
	switch {
	case p.Line.Wall == Island:
		return nil
	case p.bend != nil:
		return []int{p.Line.Wall, p.bend.Round.Wall}
	case p.end != 0:
		return []int{p.Line.Wall, p.round}
	}
	return []int{p.Line.Wall}
}

// Short is an arm's stretch of its wall (Arms) without so much of it at the corner: what the other arm leaves of it.
func (p Placed) Short(by float64) (s0, s1 float64) {
	if p.end > 0 {
		return p.S0, p.S1 - by
	}
	return p.S0 + by, p.S1
}

// cornerAt is a point of a corner unit of two walls in its corner, from the corner: u along its own wall, t out from it.
func (p Placed) cornerAt(u, t float64) geom.Vec2 {
	if p.bend.Hi {
		return p.Line.At(p.S1-u, t)
	}
	return p.Line.At(p.S0+u, t)
}

// Shape is the floor a unit takes between two distances from its line (and, in its corner, from both its walls), as its
// corners counter-clockwise: a rectangle; of a corner unit of two walls an L of two arms, or the arms with the slant of
// its door across them (catalog.CornerDiagonal). Parts are the same as convex outlines, what collisions are judged by.
func (p Placed) Shape(back, front float64) []geom.Vec2 {
	outline, _ := p.shape(back, front)
	return outline
}
func (p Placed) Parts(back, front float64) [][]geom.Vec2 {
	_, parts := p.shape(back, front)
	return parts
}

func (p Placed) shape(back, front float64) ([]geom.Vec2, [][]geom.Vec2) {
	if p.bend == nil {
		c := p.Rect(back, front).Corners()
		return c[:], [][]geom.Vec2{c[:]}
	}
	points := func(ut ...[2]float64) []geom.Vec2 {
		out := make([]geom.Vec2, len(ut))
		for i, q := range ut {
			out[i] = p.cornerAt(q[0], q[1])
		}
		if geom.Polygon(out).Area() < 0 {
			slices.Reverse(out)
		}
		return out
	}
	w := p.S1 - p.S0
	if p.Kind.Corner == catalog.CornerDiagonal {
		slant := points([2]float64{w, back}, [2]float64{back, back}, [2]float64{back, w}, [2]float64{front, w}, [2]float64{w, front})
		return slant, [][]geom.Vec2{slant}
	}
	return points([2]float64{w, back}, [2]float64{back, back}, [2]float64{back, w}, [2]float64{front, w}, [2]float64{front, front}, [2]float64{w, front}),
		[][]geom.Vec2{points([2]float64{back, back}, [2]float64{w, back}, [2]float64{w, front}, [2]float64{back, front}),
			points([2]float64{back, back}, [2]float64{front, back}, [2]float64{front, w}, [2]float64{back, w})}
}

// Front is a part of a unit's front: its middle, and the way it faces.
type Front struct{ At, Out geom.Vec2 }

// Fronts are the parts of a unit's front: of a corner unit of two walls in its corner each leaf of its L, or the slant
// between its arms; else the whole of its front.
func (p Placed) Fronts() []Front {
	if p.bend == nil {
		return []Front{{p.Line.At((p.S0+p.S1)/2, p.Depth), p.Line.Normal}}
	}
	w, d := p.S1-p.S0, p.Depth
	way := func(du, dt float64) geom.Vec2 { return p.cornerAt(du, dt).Sub(p.cornerAt(0, 0)).Unit() }
	if p.Kind.Corner == catalog.CornerDiagonal {
		return []Front{{p.cornerAt((w+d)/2, (w+d)/2), way(1, 1)}}
	}
	return []Front{{p.cornerAt((w+d)/2, d), way(0, 1)}, {p.cornerAt(d, (w+d)/2), way(1, 0)}}
}

// place settles a module's sizes on its line, under a ceiling.
func place(cat *catalog.Catalog, line Line, run, index int, module Module, ceiling float64) Placed {
	kind, _ := cat.Module(module.Kind)
	size := Sized(kind, module)
	p := Placed{Run: run, Index: index, Kind: kind, Module: module, S0: module.At, S1: module.At + module.Width,
		Back: module.Gap, Gap: module.Gap, Depth: module.Gap + size.Depth, Z0: size.Bottom, Z1: size.Bottom + size.Height, Line: line, Name: kind.Name}
	if back := setback(line.niches, kind, p.S0, p.S1, p.Z1, p.Depth); back > 0 {
		p.Setback, p.Back, p.Gap, p.Depth = back, p.Back-back, p.Gap-back, p.Depth-back
	}
	switch {
	case kind.Chimney():
		p.Z1 = ceiling
	case kind.Shelf():
		// The room over its board for what stands on it ends at the ceiling; the board does not.
		p.Z1 = math.Max(math.Min(p.Z1, ceiling), cat.Kitchen.BoardTop(p.Z0))
	case kind.Row == catalog.RowBase:
		p.slab = Volume{cat.Kitchen.Worktop.WallGap, p.Depth, p.Z1 - cat.Kitchen.Worktop.Thickness, p.Z1}
		if line.Wall == Island {
			p.slab.Back = -line.Overhang
		}
		p.Back = math.Min(p.Gap, p.slab.Back)
	}
	return p
}

// Sized is a unit's size: its model's, with the depth, the height and the bottom it has of its own where its kind lets
// it have them.
func Sized(kind catalog.Module, module Module) catalog.Size {
	size := kind.Size(module.Model)
	if module.Depth > 0 {
		size.Depth = module.Depth
	}
	if module.Height > 0 && kind.HeightBy == "" {
		size.Height = module.Height
	}
	if module.Bottom > 0 && kind.Lowest > 0 {
		size.Bottom = module.Bottom
	}
	return size
}

// UnitShows are the finished surfaces a unit shows as it is now (catalog.Module.Shows).
func UnitShows(cat *catalog.Catalog, module Module) []string {
	kind, _ := cat.Module(module.Kind)
	return kind.Shows(module.Model, Sized(kind, module).Height)
}

// IslandBack is how far an island's worktop reaches behind its back line: the seating overhang.
func IslandBack(cat *catalog.Catalog) float64 {
	return cat.Kitchen.Worktop.IslandDepth - cat.Kitchen.Worktop.Depth
}

// Top is how high a unit is built: an open shelf's board, under the room kept over it for what stands on it
// (Kitchen.BoardTop); anything else's top.
func (p Placed) Top(cat *catalog.Catalog) float64 {
	if p.Kind.Shelf() {
		return cat.Kitchen.BoardTop(p.Z0)
	}
	return p.Z1
}

// Footprint is the floor the module takes, its worktop's overhang included.
func (p Placed) Footprint() geom.Rect { return p.Rect(p.Back, p.Depth) }

// Rect is the module's stretch between two distances from its line.
func (p Placed) Rect(back, front float64) geom.Rect { return p.Line.Rect(p.S0, p.S1, back, front) }

// FrontCentre is the middle of the module's front, where the planning rules measure from: of a corner unit of two walls
// in its corner the middle of its first leaf, or of its slant.
func (p Placed) FrontCentre() geom.Vec2 { return p.Fronts()[0].At }

// Holds is the appliance kind the module takes ("" for storage).
func (p Placed) Holds() string { return p.Kind.Holds }

// Seats says whether one can sit behind the module: an island's worktop reaches over there.
func (p Placed) Seats() bool { return p.Line.Wall == Island && p.Back < 0 }

// Volume is a part of the room a module takes: from back to front of its line, from bottom to top.
type Volume struct{ Back, Front, Z0, Z1 float64 }

// Slab is a base unit's worktop: it reaches back to the wall over the space a unit standing off it leaves.
func (p Placed) Slab() Volume { return p.slab }

// SameWorktopHeight reports whether two worktops can continue at one level.
func (p Placed) SameWorktopHeight(other Placed) bool {
	return p.Kind.Row == catalog.RowBase && other.Kind.Row == catalog.RowBase && math.Abs(p.slab.Z1-other.slab.Z1) < Touching
}

// volumes are what a module takes: its body, and a base unit's worktop; a boiler's pipes and flue go to the
// wall behind it. An open shelf takes its board and the room over it, for what stands on it.
func (p Placed) volumes() []Volume {
	switch {
	case p.Kind.Row == catalog.RowBase:
		return []Volume{{p.Gap, p.Depth, p.Z0, p.slab.Z0}, p.slab}
	case p.Kind.Below+p.Kind.Above > 0:
		return []Volume{{0, p.Depth, p.Z0 - p.Kind.Below, p.Z1 + p.Kind.Above}}
	}
	return []Volume{{p.Gap, p.Depth, p.Z0, p.Z1}}
}

// body is a part of the room something takes: a convex outline on the floor between two heights.
type body struct {
	outline []geom.Vec2
	z0, z1  float64
}

func rectBody(r geom.Rect, z0, z1 float64) body {
	corners := r.Corners()
	return body{corners[:], z0, z1}
}

// bodies are a module's volumes where they stand, each of its parts (Parts).
func (p Placed) bodies() []body {
	var out []body
	for _, v := range p.volumes() {
		for _, part := range p.Parts(v.Back, v.Front) {
			out = append(out, body{part, v.Z0, v.Z1})
		}
	}
	return out
}

// collide says whether two things take the same room somewhere.
func collide(one, other []body) bool {
	for _, b := range one {
		for _, c := range other {
			if geom.Shares(b.z0, b.z1, c.z0, c.z1) && geom.Overlap(b.outline, c.outline) {
				return true
			}
		}
	}
	return false
}

// shared is how much of the same stretch two modules of a run take, 0 when they do not.
func shared(one, other *Placed) float64 {
	return math.Max(0, math.Min(one.S1, other.S1)-math.Max(one.S0, other.S0)-1e-6)
}

// hangHood puts a chimney hood where it hangs: over the hobs it covers among the units on the floor, as high as
// each of them wants, with room for the hood itself under the ceiling. Any other unit stays as it is.
func hangHood(cat *catalog.Catalog, hood *Placed, floor []Placed) {
	if !hood.Kind.Chimney() {
		return
	}
	over := 0.0
	for i := range floor {
		if hob := &floor[i]; hob.Holds() == "hob" && covers(cat, hood, hob) {
			over = math.Max(over, hob.Z1+aboveHob(cat, hob))
		}
	}
	if over > 0 {
		hood.Z0 = math.Min(over, hood.Z1-cat.Kitchen.Hood.Height)
	}
}

// aboveHob is how high over a hob a chimney hood hangs.
func aboveHob(cat *catalog.Catalog, hob *Placed) float64 {
	if Model(cat, hob.Module).Fuel == "gas" {
		return cat.Kitchen.Hood.AboveGas
	}
	return cat.Kitchen.Hood.AboveElectric
}

// covers says whether a hood hangs over a hob: over its top, along half the narrower of the two or more.
func covers(cat *catalog.Catalog, hood, hob *Placed) bool {
	over, top := hood.Footprint().Corners(), Cooktop(cat, *hob)
	corners := top.Corners()
	common := geom.Common(over[:], corners[:])
	if len(common) < 3 {
		return false
	}
	low, high := geom.Extent(common, top.Dir)
	return high-low >= math.Min(top.Length, hood.S1-hood.S0)/2-1e-6
}

// Cut is a rectangle on a module: along its line and out from it.
type Cut struct{ S0, S1, T0, T1 float64 }

// BehindTap is how far in front of the middle of its worktop a sink or a hob sits: the tap stands behind it.
const BehindTap = 0.02

// Aside is how far a freestanding appliance's body keeps from its neighbours.
const Aside = 0.005

// SinkRim is how wide the rim round a sink's cut-out is.
const SinkRim = 0.02

// CutoutEdge is how much of the worktop stays round a sink or hob, both sides together.
func CutoutEdge(holds string) float64 {
	if holds == "sink" {
		return 2 * SinkRim
	}
	return 0.01
}

// OnTop is where a module's sink or hob sits on it: in the middle of a worktop, as large as the unit has
// room for, or the whole top of a cooker.
func OnTop(cat *catalog.Catalog, p Placed) Cut {
	model := Model(cat, p.Module)
	if p.Kind.AsModel() {
		return Cut{p.S0 + Aside, p.S1 - Aside, p.Gap, p.Depth}
	}
	centre, middle := (p.S0+p.S1)/2, (p.Gap+p.Depth)/2+BehindTap
	edge := CutoutEdge(p.Holds())
	width := math.Min(model.Width, p.S1-p.S0-edge)
	depth := math.Min(model.Depth, 2*(p.Depth-middle)-edge)
	return Cut{centre - width/2, centre + width/2, middle - depth/2, middle + depth/2}
}

// Cooktop is the floor under a hob's top.
func Cooktop(cat *catalog.Catalog, p Placed) geom.Rect {
	at := OnTop(cat, p)
	return p.Line.Rect(at.S0, at.S1, at.T0, at.T1)
}

// TapRadius is how thick a sink's tap is, from its middle; TapHeight how high over the worktop it rises, TapReach how far
// in front of its sink's cut-out's back its spout reaches.
const (
	TapRadius = 0.018
	TapHeight = 0.305
	TapReach  = 0.16
	TapBehind = 0.035 // centre of the tap behind the cut-out
)

// Tap is where a sink's tap stands: behind the middle of its cut-out, before the sill of a window over it.
func (c Cut) Tap() (s, t float64) {
	return (c.S0 + c.S1) / 2, math.Max(c.T0-TapBehind, Proud+TapRadius)
}

// taps are the room a unit's sink's tap takes over its worktop, from its stem to the end of its spout: none for a unit
// with no sink (onWorktop).
func (p Placed) taps(cat *catalog.Catalog) []body {
	if p.Holds() != "sink" {
		return nil
	}
	cut := OnTop(cat, p)
	s, t := cut.Tap()
	return []body{rectBody(p.Line.Rect(s-TapRadius, s+TapRadius, t-TapRadius, cut.T0+TapReach), p.slab.Z1, p.slab.Z1+TapHeight)}
}

// A hob's top: its glass, or a gas one's steel, CooktopThick thick on the worktop (on a cooker, in its top), and over a
// gas one's its grates, from GrateFrom over it GrateThick thick (scene: hob).
const (
	CooktopThick = 0.006
	GrateFrom    = 0.025
	GrateThick   = 0.01
)

// HobRise is how high a hob's top rises over the worktop: its glass, and a gas one's grates over it.
func HobRise(hob catalog.Appliance) float64 {
	if hob.Fuel == "gas" {
		return CooktopThick + GrateFrom + GrateThick
	}
	return CooktopThick
}

// hobTop is the room a unit's hob takes over its worktop (a cooker's over its top): none for a unit with no hob.
func (p Placed) hobTop(cat *catalog.Catalog) []body {
	if p.Holds() != "hob" {
		return nil
	}
	z := p.Z1
	if p.Kind.AsModel() {
		z -= CooktopThick
	}
	return []body{rectBody(Cooktop(cat, p), z, z+HobRise(Model(cat, p.Module)))}
}

// onWorktop is what stands on a unit's worktop, and the room it takes: a sink's tap (taps), a hob's top (hobTop). Nothing
// else may stand in it, and it is under the ceiling (Analysis.checkFit, Analysis.fixtures; the page's Layout.onWorktop).
func (p Placed) onWorktop(cat *catalog.Catalog) (string, []body) {
	if taps := p.taps(cat); len(taps) > 0 {
		return "tap", taps
	}
	return "top", p.hobTop(cat)
}

// divider is the width between two bowls of a sink.
const divider = 0.04

// Bowls are a sink's bowls in its cut-out, side by side.
func (c Cut) Bowls(n int) []Cut {
	width := (c.S1 - c.S0 - divider*float64(n-1)) / float64(n)
	out := make([]Cut, n)
	for i := range out {
		out[i] = c
		out[i].S0 = c.S0 + float64(i)*(width+divider)
		out[i].S1 = out[i].S0 + width
	}
	return out
}

// held is how high the appliances in a unit are, one on the other: an oven, and over it a microwave.
func held(cat *catalog.Catalog, p Placed) float64 {
	height := Model(cat, p.Module).Height
	if micro, ok := Also(cat, p.Module, "microwave"); ok {
		height += micro.Height
	}
	return height
}

// UnderHob is the built-in oven between the plinth and worktop, if any.
func (p Placed) UnderHob(cat *catalog.Catalog) (catalog.Appliance, bool) {
	oven, ok := Also(cat, p.Module, "oven")
	return oven, ok && oven.Place == "under_hob"
}

// OvenAt is how high a tall unit's oven stands: at the worktop's height, lower in a unit with no room for that.
func OvenAt(cat *catalog.Catalog, p Placed) float64 {
	k := cat.Kitchen
	return math.Max(k.Base.Plinth, math.Min(math.Max(k.Base.Plinth+0.6, k.WorktopTop()-0.1), p.Z1-held(cat, p)))
}

// CarcassFront is where a unit's fronts hang on its carcass: a base unit's worktop reaches a little over them.
func CarcassFront(cat *catalog.Catalog, p Placed) float64 {
	k := cat.Kitchen
	if p.Kind.Row == catalog.RowBase {
		return p.Depth - (k.Worktop.Depth - k.Base.Depth)
	}
	return p.Depth - k.Base.Front
}

// Covers says whether a module's side hides all of another's beside it.
func (p Placed) Covers(other Placed) bool {
	return p.Gap <= other.Gap+Touching && p.Depth >= other.Depth-Touching && p.Z0 <= other.Z0+Touching && p.Z1 >= other.Z1-Touching
}

// Leaf is how a door's leaf turns, along its wall (X) and off it into the room (Y): about its hinges, from
// where it stands open to where it is shut. One opening out of the room hangs on the wall's far side.
func (o Opening) Leaf(thick float64) (hinges, open, shut geom.Vec2) {
	hinges, shut = geom.Vec2{X: o.Offset}, geom.Vec2{X: o.Offset + o.Width}
	if o.Hinge == HingeEnd {
		hinges, shut = shut, hinges
	}
	if o.SwingsOut() {
		hinges.Y, shut.Y = -thick, -thick
		return hinges, hinges.Add(geom.Vec2{Y: -o.Width}), shut
	}
	return hinges, hinges.Add(geom.Vec2{Y: o.Width}), shut
}

// Middle is where an opening's middle is: so far along its wall, and so high. A socket or a switch is marked by it.
func (o Opening) Middle() (along, up float64) { return o.Offset + o.Width/2, o.Sill + o.Height/2 }

// SwingsOut says whether a door's leaf opens out of the room (a swing is a door's alone: Spec.Check), SwingsIn
// whether an opening is a door whose leaf opens into it.
func (o Opening) SwingsOut() bool { return o.Swing == SwingOut }
func (o Opening) SwingsIn() bool  { return o.Kind == "door" && !o.SwingsOut() }

// Sweep is the floor a door's leaf sweeps opening into the room, in its wall: its hinges, then the arc between where it
// is shut and where it stands open, counter-clockwise (from shut for hinges at its start, from open for hinges at its
// end), as finely as an ellipse is drawn. None for any other opening: one opening out of the room sweeps what is beyond
// its wall, which is not the plan's.
func (o Opening) Sweep(wall Wall) []geom.Vec2 {
	if !o.SwingsIn() {
		return nil
	}
	hinges, open, shut := o.Leaf(0)
	from, to := shut.Sub(hinges), open.Sub(hinges)
	if from.Cross(to) < 0 {
		from, to = to, from
	}
	steps := geom.EllipseCorners / 4
	out := []geom.Vec2{wall.At(hinges.X, hinges.Y)}
	for i := 0; i <= steps; i++ {
		turn := geom.FromAngle(90 * float64(i) / float64(steps))
		p := hinges.Add(from.Scale(turn.X)).Add(to.Scale(turn.Y))
		out = append(out, wall.At(p.X, p.Y))
	}
	return out
}

// ArchProfile is an arch's edge from the start of its opening to the end: along the wall and up. Its sides
// go up to the first point and down from the last.
func ArchProfile(o Opening) [][2]float64 {
	top, half := o.Sill+o.Height, o.Width/2
	if o.Rise <= 0 {
		return [][2]float64{{o.Offset, top}, {o.Offset + o.Width, top}}
	}
	const steps = 32
	out := make([][2]float64, steps+1)
	for i := range out {
		angle := math.Pi * float64(i) / steps
		out[i] = [2]float64{o.Offset + half - half*math.Cos(angle), top - o.Rise + o.Rise*math.Sin(angle)}
	}
	return out
}

// need is how big a unit must be for an appliance in it, 0 where any is enough.
type need struct {
	of   catalog.Appliance
	size float64
}

// needs are how wide, how deep and how high a unit must be for what it holds, each with the appliance that
// asks for the most.
func needs(cat *catalog.Catalog, p Placed) (wide, deep, high need) {
	own := Model(cat, p.Module)
	widest := cat.Widest(p.Kind, own)
	wide, deep, high = need{widest, widest.Module}, need{own, own.Depth}, need{of: own}
	k := cat.Kitchen
	switch p.Kind.Row {
	case catalog.RowBase:
		// A machine stands on the floor under the slab. A bowl or hob is
		// set into the worktop, with room down to the plinth.
		high.size = k.Worktop.Thickness + own.Height
		if p.Holds() == "sink" || p.Holds() == "hob" {
			deep.size += 2*BehindTap + CutoutEdge(p.Holds())
			high.size = k.Base.Plinth + own.Height
		}
		if oven, ok := p.UnderHob(cat); ok {
			if height := k.Base.Plinth + oven.Height + k.Worktop.Thickness; height > high.size {
				high = need{oven, height}
			}
		}
	case catalog.RowTall:
		high.size = k.Base.Plinth + held(cat, p)
	case catalog.RowWall:
		high.size = held(cat, p)
	}
	for _, kind := range slices.Sorted(maps.Keys(p.Kind.Also)) {
		also, _ := Also(cat, p.Module, kind)
		if also.Depth > deep.size {
			deep = need{also, also.Depth}
		}
	}
	return wide, deep, high
}

// Corner is a blind corner unit's front: the part behind the run round the corner, as far from the wall's end as the
// unit standing or hanging there at its height is deep (the deepest of those as near), and the part left for a door. With
// no unit there, or no square corner a run can turn at, the part is at its end nearer the corner, as wide as a worktop is
// deep, of a blind corner cabinet on the wall as a wall cabinet is. The unit and those round the corner are taken at the
// walls they stand at (Against), one placed freely too, and a wall as far as it goes straight on (straight); the parts are
// along the unit's own line.
func (a *Analysis) Corner(cat *catalog.Catalog, p Placed) (blind, door geom.Interval) {
	deep, atStart, end := cat.Kitchen.Worktop.Depth, false, 0.0 // end is how far the unit stands from the corner
	if p.Kind.Row == catalog.RowWall {
		deep = cat.Kitchen.WallCabinet.Depth
	}
	q := p // the unit at its wall
	if at := a.Against(p); len(at) > 0 {
		q = at[0]
		wall := a.straight(q.Line.Wall)
		// As near both ends, to a millimetre: its end. The ends compared to a nanometre, as the sums that put it there (a
		// distance typed from the other corner, a place on the wall a line of its own came from) leave them.
		fromStart, fromEnd := wall.before+q.S0, wall.after+a.Walls[q.Line.Wall].Length-q.S1
		atStart, end = math.Round((fromEnd-fromStart)*1e9)/1e9 > Touching, fromEnd
		round, square := (wall.last+1)%len(a.Walls), a.Walls[wall.last].NextConvex90
		if atStart {
			round, square, end = (wall.first+len(a.Walls)-1)%len(a.Walls), a.Walls[wall.first].PrevConvex90, fromStart
		}
		nearest, found := q.Depth, false // it stands before the front only when it starts before it
		for _, unit := range a.units() {
			for _, other := range a.Against(*unit) {
				at := a.straight(other.Line.Wall)
				corner, away := at.first, at.before+other.S0
				if atStart {
					corner, away = at.last, at.after+a.Walls[other.Line.Wall].Length-other.S1
				}
				if !square || corner != round || !geom.Shares(other.Z0, other.Z1, q.Z0, q.Z1) || away > nearest+Touching {
					continue
				}
				if reach := math.Max(0, other.Depth-end); !found || away < nearest-Touching {
					nearest, deep, found = away, reach, true
				} else {
					deep = math.Max(deep, reach) // as near as another: the deeper of the two
				}
			}
		}
	}
	deep = math.Min(deep, p.S1-p.S0)
	if atStart {
		return geom.Interval{Lo: p.S0, Hi: p.S0 + deep}, geom.Interval{Lo: p.S0 + deep, Hi: p.S1}
	}
	return geom.Interval{Lo: p.S1 - deep, Hi: p.S1}, geom.Interval{Lo: p.S0, Hi: p.S1 - deep}
}

// Keepout is a part of the room an opening keeps clear of the kitchen: over a zone of the floor, between two
// heights. Before a door it is the floor one walks through it on, as deep as a leaf opening into
// the room sweeps, else as a walkway or as the opening is wide (passage). A radiator keeps its own room. A window keeps
// its glass from its sill up, a zone of no depth: in its way are the units of its own wall, however far they
// stand off it, but for a base run (Analysis.lets); and its sill, proud of the wall, of what comes round the corner.
// A niche and an arch keep their mouth, a zone of no depth, from what would hang there: an arch is a hole in the wall,
// and what stands on the floor may stand before it (warned of where it leaves no way through: checkWays). In a niche a window's sill, a radiator and
// the riser stand back at its back (Recessed).
type Keepout struct {
	Zone geom.Rect `json:"zone"`
	Wall int       `json:"wall"`
	From float64   `json:"from"`
	To   float64   `json:"to"`
	What string    `json:"what"`
	// Clear is what its opening keeps clear (catalog.ClearPassage, ClearLight, ClearBody and the like), Clearance how far the
	// units along the walls keep from it (catalog.OpeningKind.Clearance), Opening the opening's place in the plan.
	Clear     string  `json:"clear"`
	Clearance float64 `json:"clearance"`
	Opening   int     `json:"opening"`
}

// body is the room a keepout takes.
func (k Keepout) body() body { return rectBody(k.Zone, k.From, k.To) }

// solid says whether a keepout is a thing standing there, not room kept for walking or for light.
func (k Keepout) solid() bool { return k.Clear == catalog.ClearBody }

func keepouts(cat *catalog.Catalog, spec *Spec, walls []Wall) []Keepout {
	out := []Keepout{}
	for i, opening := range spec.Room.Openings {
		kind := cat.Openings[opening.Kind]
		line := wallLine(walls[opening.Wall])
		before := func(back, front float64) geom.Rect {
			return line.Rect(opening.Offset, opening.Offset+opening.Width, back, front)
		}
		keep, back := Keepout{Wall: opening.Wall, What: kind.Name, From: opening.Sill, To: opening.Sill + opening.Height, Clear: kind.Clear, Clearance: kind.Clearance, Opening: i}, Recessed(cat, spec.Room, i)
		switch kind.Clear {
		case catalog.ClearPassage:
			keep = passage(cat, spec, walls, i)
		case catalog.ClearLight:
			// All the wall along it, however far a unit stands off (in a niche, its mouth); from round the corner, and in
			// the niche, the glass and its sill.
			keep.Zone = before(0, 0)
			out = append(out, keep)
			keep.Zone = before(-back, -back+Proud)
		case catalog.ClearBody:
			keep.Zone = Radiator(cat, walls[opening.Wall], opening, back)
		case catalog.ClearRecess, catalog.ClearOpen:
			// Its mouth: nothing hangs there with no wall behind it (lets).
			keep.Zone = before(0, 0)
		default:
			continue
		}
		out = append(out, keep)
	}
	return out
}

// passage is the floor one walks through a door or an arch on (its place in the plan's openings), up to the ceiling: as
// deep as a leaf opening into the room sweeps, else as a walkway or as it is wide.
func passage(cat *catalog.Catalog, spec *Spec, walls []Wall, i int) Keepout {
	opening := spec.Room.Openings[i]
	kind, deep := cat.Openings[opening.Kind], opening.Width
	if !opening.SwingsIn() {
		deep = math.Min(deep, cat.Kitchen.Rules.Walkway)
	}
	return Keepout{Zone: wallLine(walls[opening.Wall]).Rect(opening.Offset, opening.Offset+opening.Width, 0, deep), Wall: opening.Wall, To: spec.Room.Height,
		What: kind.Name, Clear: catalog.ClearPassage, Clearance: kind.Clearance, Opening: i}
}

// arches are the passages through the arches. Things may be put in them by hand; the arrangement keeps them clear, as it
// does a door's.
func arches(cat *catalog.Catalog, spec *Spec, walls []Wall) []Keepout {
	var out []Keepout
	for i, opening := range spec.Room.Openings {
		if cat.Openings[opening.Kind].Clear == catalog.ClearOpen {
			out = append(out, passage(cat, spec, walls, i))
		}
	}
	return out
}

// Proud is how far a window's sill and the boards round a door stand out from the wall: the tap of a
// sink under a window stands before its sill.
const Proud = 0.015

// Stands is how far a radiator or a water riser stands out from its wall, or from the back of a niche it stands in:
// from its standoff as deep as it is, a riser as it is wide.
func Stands(cat *catalog.Catalog, opening Opening) (from, to float64) {
	kind := cat.Openings[opening.Kind]
	if kind.Clear == catalog.ClearNone {
		return kind.Standoff, kind.Standoff + opening.Width
	}
	return kind.Standoff, kind.Standoff + kind.Depth
}

// Riser is the middle of a water riser on the floor and its radius, back behind its wall (Recessed) in a niche.
func Riser(cat *catalog.Catalog, wall Wall, opening Opening, back float64) (geom.Vec2, float64) {
	from, to := Stands(cat, opening)
	along, _ := opening.Middle()
	return wall.At(along, (from+to)/2-back), opening.Width / 2
}

// Radiator is the floor a radiator takes before its wall, back behind it (Recessed) in a niche.
func Radiator(cat *catalog.Catalog, wall Wall, opening Opening, back float64) geom.Rect {
	from, to := Stands(cat, opening)
	return wallLine(wall).Rect(opening.Offset, opening.Offset+opening.Width, from-back, to-back)
}

// lets says whether a keepout lets a module stand in it, and the clearance the module keeps round it if not: a
// window lets a base unit standing at its wall (walls: a corner unit of two walls by either arm; one standing free there:
// Against) stand before its glass and its sill, its worktop warned of instead (checkSills); a niche's or an arch's mouth lets what
// stands on the floor stand before it or in it, not what hangs (no wall behind it).
func (a *Analysis) lets(k Keepout, p Placed) (bool, float64) {
	clearance := k.Clearance
	switch k.Clear {
	case catalog.ClearRecess, catalog.ClearOpen:
		return catalog.OnFloor(p.Kind.Row), clearance
	case catalog.ClearLight:
		at := slices.Contains(p.walls(), k.Wall) || p.Line.Wall == Island && slices.ContainsFunc(a.Against(p), func(arm Placed) bool { return arm.Line.Wall == k.Wall })
		return p.Kind.Row == catalog.RowBase && at, clearance
	}
	return false, clearance
}

// takes is the stretch of a wall a keepout takes from a module as high and as deep as this one, with the
// clearance round it (lets); false when the two are nowhere in each other's way.
func (a *Analysis) takes(k Keepout, p Placed) (geom.Interval, bool) {
	lets, clearance := a.lets(k, p)
	if lets {
		return geom.Interval{}, false
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, v := range p.volumes() {
		if !geom.Shares(v.Z0, v.Z1, k.From, k.To) {
			continue
		}
		corners := k.Zone.Corners()
		part := corners[:]
		if k.Zone.Depth > 0 {
			part = geom.Clip(part, p.Line.At(0, v.Back+1e-6), p.Line.Normal)
			part = geom.Clip(part, p.Line.At(0, v.Front+clearance-1e-6), p.Line.Normal.Scale(-1))
		} else if k.Wall != p.Line.Wall {
			continue
		}
		if len(part) > 0 {
			from, to := geom.Extent(part, p.Line.Dir)
			low, high = math.Min(low, from), math.Max(high, to)
		}
	}
	start := p.Line.Origin.Dot(p.Line.Dir)
	return geom.Interval{Lo: low - start - clearance, Hi: high - start + clearance}, low <= high
}

// Free is what of its wall a module as high and as deep as this one may use, in order.
func (a *Analysis) Free(p Placed) []geom.Interval {
	var cuts []geom.Interval
	for _, keep := range a.Keepouts {
		if cut, ok := a.takes(keep, p); ok {
			cuts = append(cuts, cut)
		}
	}
	return geom.Subtract(geom.Interval{Lo: 0, Hi: a.Walls[p.Line.Wall].Length}, append(cuts, a.wallsBefore(p.Line, p.Depth)...))
}

// wallsBefore are the stretches of a wall another wall of the room comes before, no further out than something stands: by a
// corner sharper than a right angle, or where the room is narrower than that.
func (a *Analysis) wallsBefore(on Line, front float64) []geom.Interval {
	var out []geom.Interval
	for _, wall := range a.Walls {
		if cut, ok := on.within([]geom.Vec2{wall.A, wall.B}, 1e-6, front-1e-6); ok && wall.Index != on.Wall && cut.Len() > 1e-6 {
			out = append(out, cut)
		}
	}
	return out
}

// inWayOf is the keepout a module is in the way of, nil when none: one at a wall with the clearance along it, one
// standing free where it stands.
func (a *Analysis) inWayOf(p Placed) *Keepout {
	if p.Line.Wall == Island { // in all it takes but what a window at its wall lets it (lets)
		return a.blocks(p.bodies(), func(k Keepout) bool { lets, _ := a.lets(k, p); return lets && k.Clear == catalog.ClearLight })
	}
	for _, arm := range p.Arms() {
		for i, keep := range a.Keepouts {
			if cut, ok := a.takes(keep, arm); ok && geom.Shares(arm.S0, arm.S1, cut.Lo, cut.Hi) {
				return &a.Keepouts[i]
			}
		}
	}
	return nil
}

// blocks is the keepout something stands in, nil when none; lets says which it may stand in (nil: none).
func (a *Analysis) blocks(bodies []body, lets func(Keepout) bool) *Keepout {
	for i, keep := range a.Keepouts {
		if (lets == nil || !lets(keep)) && collide(bodies, []body{keep.body()}) {
			return &a.Keepouts[i]
		}
	}
	return nil
}
