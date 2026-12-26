package plan

import (
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// Gangs is what a socket's or a switch's plate has in its frame, each by its kind: from the left as seen from the room,
// from the top down in an upright one. A plan of an earlier version lists none: its plate has as many of its own kind in
// a row as squares of its height go into its width (catalog.MostGangs at most, whatever its height).
func Gangs(o Opening) []string {
	if len(o.Gangs) > 0 {
		return o.Gangs
	}
	n := math.Round(o.Width/o.Height + 1e-9)
	if !(n >= 1) { // narrower than high, or no size at all
		n = 1
	}
	return slices.Repeat([]string{o.Kind}, int(math.Min(n, catalog.MostGangs)))
}

// Gang is one socket or switch of a plate: its kind, and the piece of the frame that is its own, along its wall and up,
// with its middle.
type Gang struct {
	Kind           string
	S0, S1, Z0, Z1 float64
	S, Z           float64
}

// InFrame are the gangs of a plate (Gangs) where they are: in a frame as long as they are made (catalog.Frame) a pitch
// apart, in one of another size evenly.
func InFrame(cat *catalog.Catalog, o Opening) []Gang {
	gangs, long := Gangs(o), o.Width
	if o.Upright {
		long = o.Height
	}
	n := len(gangs)
	pitch := long / float64(n)
	first := pitch / 2
	if cat.Blocks != nil && math.Abs(long-cat.Frame(o.Kind, n)) < 1e-6 {
		first, pitch = cat.Openings[o.Kind].Width/2, cat.Blocks.Pitch
	}
	mid, up := o.Middle()
	out := make([]Gang, n)
	for k, kind := range gangs {
		at := first + float64(k)*pitch // from the frame's end at the left, or its top
		lo, hi := at-pitch/2, at+pitch/2
		if k == 0 {
			lo = 0
		}
		if k == n-1 {
			hi = long
		}
		// Seen from the room a wall runs from the right to the left.
		s1, z1 := o.Offset+o.Width, o.Sill+o.Height
		if o.Upright {
			out[k] = Gang{kind, o.Offset, s1, z1 - hi, z1 - lo, mid, z1 - at}
		} else {
			out[k] = Gang{kind, s1 - hi, s1 - lo, o.Sill, z1, s1 - at, up}
		}
	}
	return out
}

// Named is what an opening is called: by its kind; several sockets, or several switches, in one frame a block, and one of
// both by both, the first in it first.
func (o Opening) Named(cat *catalog.Catalog) string {
	name := cat.Openings[o.Kind].Name
	if cat.Openings[o.Kind].Clear != catalog.ClearPlate {
		return name
	}
	gangs := Gangs(o)
	if len(gangs) == 1 {
		return name
	}
	for _, kind := range gangs {
		if kind != gangs[0] {
			return cat.Openings[gangs[0]].Name + " and " + lower(cat.Openings[kind].Name)
		}
	}
	return name + " block"
}

// plateAdvice is the rule of sockets and switches: advice the arrangement does not go by (Score), as they are moved to
// suit a kitchen rather than it to suit them.
const plateAdvice = "plates"

// checkPlates: a socket or a switch stays within reach: nothing fixed stands before a switch (what of a unit a hand does
// not reach past, solid, or of a bar counter or a corner bench, in front of it nearer the wall than a unit's back stands
// off one, sizes.wall_gap, or in the recess it is in), nor before a socket but a unit where a plug goes behind it
// (plugged; a block with a switch in it is held to be a switch); nor is a switch where a door's leaf opening into the room stands before it (behindLeaf). One that nothing
// covers whole (all the parts of one thing before it together: whole), in the open over a sink's or a hob's worktop,
// keeps its distance along their wall from the cut-out (rules.socket_to_sink, socket_to_hob). A unit of the wall round a
// corner stands before one by its side too. One near a bath or a shower keeps its distance from it (wetNear).
func (a *Analysis) checkPlates(cat *catalog.Catalog, spec *Spec) {
	rules := cat.Kitchen.Rules
	for i, o := range spec.Room.Openings {
		if cat.Openings[o.Kind].Clear != catalog.ClearPlate {
			continue
		}
		switched := slices.Contains(Gangs(o), "switch")
		s0, s1, z0, z1 := o.Offset, o.Offset+o.Width, o.Sill, o.Sill+o.Height
		line, face := wallLine(a.Walls[o.Wall]), -Recessed(cat, spec.Room, i)
		if wet, off := a.wetNear(cat, line, s0, s1, face, z0); wet != nil {
			a.about(i, o, a.note(Warning, plateAdvice, cat.Rules.SocketToWet-off, "%s is %s from the %s: %s or more keeps it from the water", a.openingNamed(cat, spec, i), mm(off), wet.name, mm(cat.Rules.SocketToWet))).With = refItem(wet.item)
		}
		before := []body{rectBody(line.Rect(s0, s1, face, a.wallGap), z0, z1)}
		covered, warned := false, false // covered whole by one thing; said to be out of reach
		for _, thing := range a.standing(cat) {
			var parts [][4]float64 // what of it stands before the plate: along its wall and up
			for _, b := range thing.bodies {
				if !collide(before, []body{b}) {
					continue
				}
				along, _ := line.within(b.outline, face, a.wallGap)
				parts = append(parts, [4]float64{along.Lo, along.Hi, b.z0, b.z1})
				if !warned && !(!switched && thing.unit != nil && plugged(*thing.unit, z1)) {
					a.about(i, o, a.note(Warning, plateAdvice, 0.3, "%s is behind the %s: out of reach", a.openingNamed(cat, spec, i), thing.name)).With = thing.ref
					warned = true
				}
			}
			covered = covered || whole(parts, s0, s1, z0, z1)
		}
		if door, ok := a.behindLeaf(spec, line, face, s0, s1, z0); ok && switched {
			a.about(i, o, a.note(Warning, plateAdvice, 0.3, "%s is behind %s when it opens: put it on the handle side", a.openingNamed(cat, spec, i), a.theOpening(cat, spec, door))).With = refOpening(door)
		}
		if covered {
			continue
		}
		for _, unit := range a.units() {
			keep, from := 0.0, ""
			switch unit.Holds() {
			case "sink":
				keep, from = rules.SocketToSink, "splashes"
			case "hob":
				keep, from = rules.SocketToHob, "the heat"
			}
			if keep == 0 {
				continue
			}
			for _, at := range a.Against(*unit) {
				if at.Line.Wall != o.Wall || z1 <= at.Z1+Touching {
					continue
				}
				cut := OnTop(cat, at)
				if gap := max(cut.S0-s1, s0-cut.S1, 0); gap < keep-1e-6 {
					what := at.Holds()
					check := a.note(Warning, plateAdvice, keep-gap, "%s is %s from the %s: %s or more keeps it from %s", a.openingNamed(cat, spec, i), mm(gap), what, mm(keep), from)
					if gap == 0 {
						check.Message = a.openingNamed(cat, spec, i) + " is over the " + what
					}
					a.about(i, o, check).With = refUnit(unit)
				}
			}
		}
	}
}

// stander is a thing that may stand before a socket or a switch: what of it a hand does not reach past, what it is
// called and how a check names it; a unit's, unit.
type stander struct {
	name   string
	ref    *Ref
	bodies []body
	unit   *Placed
}

// standing are what may stand before a socket or a switch: the units (solid), then the bar counters, the corner benches
// and the furniture that hides what is behind it (furniture.yaml, hides), fixed where they stand; a table, a chair or a
// stool is moved away.
func (a *Analysis) standing(cat *catalog.Catalog) []stander {
	var out []stander
	for _, unit := range a.units() {
		out = append(out, stander{lower(unit.Name), refUnit(unit), unit.solid(cat), unit})
	}
	for _, p := range a.furniture {
		if p.bar() || p.is(benchPiece) || p.stood != nil && p.stood.Made.Hides {
			out = append(out, stander{p.name, refItem(p.item), p.bodies(cat), nil})
		}
	}
	return out
}

// behindLeaf is the door (its place in the plan) whose leaf, opening into the room, would stand before a plate at a
// wall's line (from s0 to s1 along it, at face off it), its bottom at z0: one beside the door's hinges, nearer them than
// the leaf is wide, on the far side of the leaf standing open, whether on the door's wall or on one it opens up against,
// and lower than its top.
func (a *Analysis) behindLeaf(spec *Spec, line Line, face, s0, s1, z0 float64) (int, bool) {
	for j, door := range spec.Room.Openings {
		if !door.SwingsIn() || z0 >= door.Sill+door.Height-1e-9 {
			continue
		}
		hinges, open, shut := door.Leaf(0)
		wall := a.Walls[door.Wall]
		at := wall.At(hinges.X, hinges.Y)
		out, back := wall.At(open.X, open.Y).Sub(at), wall.At(shut.X, shut.Y).Sub(at)
		for _, s := range []float64{s0, s1} {
			if v := line.At(s, face).Sub(at); v.Dot(back) < 1e-9 && v.Dot(out) > -1e-9 && v.Len() < door.Width-1e-9 { // on the open leaf's line too, not at its tip
				return j, true
			}
		}
	}
	return -1, false
}

// whole says whether parts (each from s0 to s1 along a wall, from z0 to z1 up it) together cover a stretch of the wall
// at heights, to a micrometre: each piece of it between their edges is in one of them.
func whole(parts [][4]float64, s0, s1, z0, z1 float64) bool {
	cuts := func(lo, hi float64, k int) []float64 {
		out := []float64{lo, hi}
		for _, p := range parts {
			for _, at := range p[k : k+2] {
				if at > lo && at < hi {
					out = append(out, at)
				}
			}
		}
		slices.Sort(out)
		return out
	}
	ss, zs := cuts(s0, s1, 0), cuts(z0, z1, 2)
	for i := 1; i < len(ss); i++ {
		for j := 1; j < len(zs); j++ {
			if ss[i]-ss[i-1] < 1e-6 || zs[j]-zs[j-1] < 1e-6 {
				continue
			}
			s, z := (ss[i-1]+ss[i])/2, (zs[j-1]+zs[j])/2
			if !slices.ContainsFunc(parts, func(p [4]float64) bool { return p[0] <= s && s <= p[1] && p[2] <= z && z <= p[3] }) {
				return false
			}
		}
	}
	return true
}

// plugged says whether a socket as high as z1 at its top may be behind a unit: a plug goes there under a base unit's
// worktop (for it, or for an appliance beside it), behind a hood (in its cover) and behind a fridge standing free (pulled
// out to reach it).
func plugged(p Placed, z1 float64) bool {
	switch {
	case p.Kind.Row == catalog.RowBase:
		return z1 <= p.slab.Z0+Touching
	case p.Holds() == "hood":
		return true
	}
	return p.Kind.Row == catalog.RowFree && p.Holds() == "fridge"
}

// solid is what of a unit a hand does not reach past: its bodies (bodies), but of an open shelf its board alone, of a
// boiler its casing without the pipes and the flue, and of a chimney hood its canopy and chimney (HoodSections), not
// the room it is placed in.
func (p Placed) solid(cat *catalog.Catalog) []body {
	var out []body
	switch {
	case p.Kind.Chimney():
		for _, part := range HoodSections(cat, p) {
			out = append(out, rectBody(p.Line.Rect(part.S0, part.S1, part.Back, part.Front), part.Z0, part.Z1))
		}
	case p.Kind.Shelf() || p.Kind.Below+p.Kind.Above > 0:
		for _, part := range p.Parts(p.Gap, p.Depth) {
			out = append(out, body{part, p.Z0, p.Top(cat)})
		}
	default:
		out = p.bodies()
	}
	return out
}

// Section is a part of a unit's body: from S0 to S1 along its line, and a volume (Volume) of it.
type Section struct {
	S0, S1 float64
	Volume
}

// HoodSections are what a chimney hood is made of: the rim of its canopy as wide as the unit, the canopy narrowing over
// it up to two fifths of its height (hood.height), and the chimney, narrower and shallower still, up to the unit's top.
// The 3D view draws these (scene: chimneyHood); a socket or a switch beside the chimney is in the open (checkPlates).
func HoodSections(cat *catalog.Catalog, p Placed) []Section {
	centre, width, z, deep := (p.S0+p.S1)/2, p.S1-p.S0, p.Z0, p.Depth-p.Gap
	neck, chimney, top := math.Max(width/2-0.03, width*0.3), math.Min(0.14, width*0.3), z+cat.Kitchen.Hood.Height*0.4
	return []Section{
		{p.S0, p.S1, Volume{p.Gap, p.Depth, z, z + 0.05}},
		{centre - neck, centre + neck, Volume{p.Gap, p.Gap + deep*0.8, z + 0.05, top}},
		{centre - chimney, centre + chimney, Volume{p.Gap, p.Gap + deep*0.5, top, p.Z1}},
	}
}

// Pipe is an upright round pipe of a unit: its middle S along the unit's line and T in front of it, from Z0 up to Z1.
type Pipe struct{ S, T, Radius, Z0, Z1 float64 }

// Pipes are the pipes under a boiler, side by side near the wall, as far down as it takes of the room (catalog: below).
// The 3D view draws these (scene: boiler); a small appliance does not stand in them (solids).
func Pipes(p Placed) []Pipe {
	if p.Kind.Below <= 0 {
		return nil
	}
	var out []Pipe
	for _, share := range []float64{-0.32, -0.16, 0, 0.16, 0.32} {
		out = append(out, Pipe{S: (p.S0+p.S1)/2 + share*(p.S1-p.S0), T: p.Gap + 0.08, Radius: 0.011, Z0: p.Z0 - p.Kind.Below, Z1: p.Z0})
	}
	return out
}
