package plan

import (
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// Gangs is how many sockets or keys a socket's or a switch's plate has in a row: one to each square of its height.
func Gangs(o Opening) int { return max(1, int(math.Round(o.Width/o.Height+1e-9))) }

// plateAdvice is the rule of sockets and switches: advice the arrangement does not go by (Score), as they are moved to
// suit a kitchen rather than it to suit them.
const plateAdvice = "plates"

// checkPlates: a socket or a switch stays within reach: no unit stands before a switch (what of it a hand does not
// reach past, solid, in front of it nearer the wall than a unit's back stands off one, sizes.wall_gap, or in the recess
// it is in), nor before a socket but where a plug goes behind it (plugged). One that no unit covers whole (all its parts
// before it together: whole), in the open over a sink's or a hob's worktop, keeps its distance along their wall from the
// cut-out (rules.socket_to_sink, socket_to_hob). A unit of the wall round a corner stands before one by its side too.
func (a *Analysis) checkPlates(cat *catalog.Catalog, spec *Spec) {
	rules := cat.Kitchen.Rules
	for i, o := range spec.Room.Openings {
		if cat.Openings[o.Kind].Clear != catalog.ClearPlate {
			continue
		}
		s0, s1, z0, z1 := o.Offset, o.Offset+o.Width, o.Sill, o.Sill+o.Height
		line, face := wallLine(a.Walls[o.Wall]), -Recessed(cat, spec.Room, i)
		before := []body{rectBody(line.Rect(s0, s1, face, a.wallGap), z0, z1)}
		covered, warned := false, false // covered whole by a unit; said to be out of reach
		for _, unit := range a.units() {
			var parts [][4]float64 // what of the unit stands before it: along its wall and up
			for _, b := range unit.solid(cat) {
				if !collide(before, []body{b}) {
					continue
				}
				along, _ := line.within(b.outline, face, a.wallGap)
				parts = append(parts, [4]float64{along.Lo, along.Hi, b.z0, b.z1})
				if !warned && !(o.Kind == "socket" && plugged(*unit, z1)) {
					a.about(i, o, a.note(Warning, plateAdvice, 0.3, "%s is behind the %s: out of reach", a.openingNamed(cat, spec, i), lower(unit.Name))).With = refUnit(unit)
					warned = true
				}
			}
			covered = covered || whole(parts, s0, s1, z0, z1)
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
