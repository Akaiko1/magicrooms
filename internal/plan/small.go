package plan

import (
	"math"
	"slices"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Small is a small appliance where it stands: its floor from its back (Depth 0) to its front, from Z0 to Z1, and what it
// stands on, a unit or a piece of furniture; nil when nothing is under it: it is then drawn on the floor.
type Small struct {
	Item int       `json:"item"`
	Box  geom.Rect `json:"box"`
	Z0   float64   `json:"z0"`
	Z1   float64   `json:"z1"`
	On   *Ref      `json:"on"`
}

// Surface is a top a small appliance may stand on, Z high: a worktop, the top of a tall unit or of an appliance standing
// free, an open shelf's board, a table, a bar counter. Parts are its convex parts, Angle the way it is turned (degrees,
// its back down at 0, as an Item's). The page finds what an appliance stands on by the same rule (edit.js, Layout.under).
type Surface struct {
	Ref   *Ref          `json:"ref"`
	Parts [][]geom.Vec2 `json:"parts"`
	Z     float64       `json:"z"`
	Angle float64       `json:"angle"`
	// held is what the parts hold: half of Touching past their edges, so that two tops no further apart hold as one.
	held [][]geom.Vec2
}

func surface(ref *Ref, parts [][]geom.Vec2, z float64, dir geom.Vec2) Surface {
	s := Surface{Ref: ref, Parts: parts, Z: z, Angle: dir.Angle()}
	for _, part := range parts {
		s.held = append(s.held, geom.Inset(part, -Touching/2))
	}
	return s
}

// holds says whether a point of the floor is under one of some parts (Surface.held), its edge too.
func holds(held [][]geom.Vec2, point geom.Vec2) bool {
	return slices.ContainsFunc(held, func(part []geom.Vec2) bool { return geom.Polygon(part).Contains(point) })
}

// level is what the tops so high hold, together: what stands on them stands on any of them.
func (a *Analysis) level(z float64) [][]geom.Vec2 {
	var out [][]geom.Vec2
	for _, s := range a.Surfaces {
		if math.Abs(s.Z-z) < Touching {
			out = append(out, s.held...)
		}
	}
	return out
}

// surfaces are the tops there are: a unit's on the floor and an open shelf's, not that of a wall cabinet or a hood, out
// of reach under the ceiling; and the furniture's things stand on (furniture.yaml, top).
func (a *Analysis) surfaces(cat *catalog.Catalog) []Surface {
	out := []Surface{}
	for _, p := range a.units() {
		top := Volume{Back: p.Gap, Front: p.Depth, Z1: p.Top(cat)}
		switch {
		case p.Kind.Row == catalog.RowBase:
			top = p.slab
		case !catalog.OnFloor(p.Kind.Row) && !p.Kind.Shelf():
			continue
		}
		out = append(out, surface(refUnit(p), p.Parts(top.Back, top.Front), top.Z1, p.Line.Dir))
	}
	for _, p := range a.furniture {
		if p.is(tablePiece) || p.bar() || p.stood != nil && p.stood.Made.Top {
			out = append(out, surface(refItem(p.item), p.outlines(0), p.height, p.rect.Dir))
		}
	}
	return out
}

// flush is how high over a top what is level with it, a sink's cut-out or a cooker's glass, takes what would stand there:
// any, for that is no place to stand on.
const flush = 0.001

// solids are what a small appliance may not stand in: the units (solid), the pipes under a boiler, what stands on their worktops and the water
// risers (Fixtures), the sinks' cut-outs, the radiators, the tables, the benches, the bar counters and the things of
// furniture.yaml, the bowl of a basin in its top too (Stood.Bowl). A chair or a stool is moved away.
func (a *Analysis) solids(cat *catalog.Catalog, spec *Spec) []Fixture {
	out := []Fixture{}
	add := func(name string, ref *Ref, bodies []body) {
		for _, b := range bodies {
			out = append(out, Fixture{name, ref, b.outline, b.z0, b.z1})
		}
	}
	for _, p := range a.units() {
		add("the "+lower(p.Name)+" "+Where(p), refUnit(p), p.solid(cat))
		for _, pipe := range Pipes(*p) {
			add("the pipes of the "+lower(p.Name)+" "+Where(p), refUnit(p), []body{{geom.Circle(p.Line.At(pipe.S, pipe.T), pipe.Radius, LegCorners), pipe.Z0, pipe.Z1}})
		}
		if p.Holds() == "sink" {
			cut := OnTop(cat, *p)
			add("the sink", refUnit(p), []body{rectBody(p.Line.Rect(cut.S0, cut.S1, cut.T0, cut.T1), p.slab.Z1, p.slab.Z1+flush)})
		}
	}
	for _, f := range a.Fixtures {
		f.Z1 += flush // an electric cooker's glass is level with its top
		out = append(out, f)
	}
	for _, keep := range a.Keepouts {
		if keep.solid() {
			add(a.theOpening(cat, spec, keep.Opening), refOpening(keep.Opening), []body{keep.body()})
		}
	}
	for _, p := range a.furniture {
		if p.chair < 0 {
			add("the "+p.name, refItem(p.item), p.bodies(cat))
		}
		if p.stood == nil {
			continue
		}
		if along, out, ok := p.stood.Bowl(); ok {
			add("the basin of the "+p.name, refItem(p.item), []body{rectBody(p.stood.line().Rect(along.Lo, along.Hi, out.Lo, out.Hi), p.stood.Z1, p.stood.Z1+flush)})
		}
	}
	return out
}

// under is the surface an appliance so high stands on with its middle at a point: of those there the nearest to the level
// asked for (Item.Level), room for it there or not; with none asked for the lowest with room for it under what is over
// that, the lowest where none has. Nil where there is none.
func (a *Analysis) under(point geom.Vec2, height, level float64) *Surface {
	var there, roomy []*Surface
	for i, s := range a.Surfaces {
		if !holds(s.held, point) {
			continue
		}
		there = append(there, &a.Surfaces[i])
		over := a.ceiling
		for _, solid := range a.Solids {
			if solid.Z0 > s.Z+1e-6 && geom.Polygon(solid.Outline).Contains(point) {
				over = math.Min(over, solid.Z0)
			}
		}
		if over-s.Z >= height-1e-6 {
			roomy = append(roomy, &a.Surfaces[i])
		}
	}
	if level <= 0 && len(roomy) > 0 {
		there = roomy
	}
	if len(there) == 0 {
		return nil
	}
	off := func(s *Surface) float64 {
		if level > 0 {
			return math.Abs(s.Z - level)
		}
		return s.Z
	}
	return slices.MinFunc(there, func(x, y *Surface) int { return compare(off(x), off(y)) })
}

func compare(x, y float64) int {
	switch {
	case x < y-1e-6:
		return -1
	case x > y+1e-6:
		return 1
	}
	return 0
}

// AirFrom is how high over what an appliance stands on a thing beside it takes its air: a hob's glass does not.
const AirFrom = 0.05

// appliances places the small appliances and warns of each that stands wrong, for the first reason that holds: on
// nothing, in something, over an edge, or with less air round it than its maker wants. Nothing else in the plan gives way
// to one: it is picked up and put elsewhere.
func (a *Analysis) appliances(cat *catalog.Catalog, spec *Spec) {
	a.Surfaces, a.Solids = a.surfaces(cat), a.solids(cat, spec)
	var own []Fixture // the appliances, by what they are called
	for i, item := range spec.Items {
		if item.Kind != ItemSmall {
			continue
		}
		made := Furniture(cat, item)
		small := Small{Item: i, Box: itemRect(made, item), Z1: made.Height}
		on := a.under(small.Box.Centre(), made.Height, item.Level)
		if on != nil {
			small.On, small.Z0, small.Z1 = on.Ref, on.Z, on.Z+made.Height
		}
		a.Smalls = append(a.Smalls, small)
		corners := small.Box.Corners()
		own = append(own, Fixture{"the " + lower(made.Name), refItem(i), corners[:], small.Z0, small.Z1})
	}
	for k, small := range a.Smalls {
		i, made, on := small.Item, Furniture(cat, spec.Items[small.Item]), small.On
		warn := func(format string, args ...any) {
			check, at := a.note(Warning, "small", 0.1, format, args...), small.Box.Centre()
			check.Item, check.At = i, &at
		}
		in := func(solids []Fixture, bodies []body) int {
			return slices.IndexFunc(solids, func(s Fixture) bool { return collide(bodies, s.body()) })
		}
		solids, others := slices.Concat(a.Solids, own[:k]), slices.Concat(a.Solids, own[:k], own[k+1:]) // of two in one another the later says so
		inside, level := small.Box.Grow(-InsideFurniture).Corners(), a.level(small.Z0)
		walled := slices.ContainsFunc(inside[:], func(p geom.Vec2) bool { return !a.Outline.Contains(p) && !holds(level, p) })
		switch hit := in(solids, own[k].body()); {
		case on == nil:
			warn("%s stands on nothing: put it on a worktop, a table or a shelf", made.Name)
		case small.Z1 > a.ceiling+1e-6:
			warn("%s is too high to stand there: %s from what it stands on to the ceiling", made.Name, mm(a.ceiling-small.Z0))
		case hit >= 0 && solids[hit].Z0 > small.Z0+1e-6:
			warn("%s is %s high and stands %s under %s", made.Name, mm(made.Height), mm(solids[hit].Z0-small.Z0), solids[hit].Name)
		case hit >= 0:
			warn("%s stands in %s", made.Name, solids[hit].Name)
		case walled:
			warn("%s stands in the wall", made.Name)
		case len(geom.Uncovered(inside[:], level)) > 0: // a hole under it too, of a half-moon counter
			warn("%s reaches over the edge of what it stands on", made.Name)
		default:
			if wants := a.airless(made.Air, small, func(b body) bool { return in(others, []body{b}) >= 0 }); len(wants) > 0 {
				warn("%s has less air round it than its maker wants: %s", made.Name, strings.Join(wants, ", "))
			}
		}
	}
}

// airless is where a small appliance has less room round it than its maker wants (catalog.Air), in the words of a check;
// taken says whether something is in a part of the room.
func (a *Analysis) airless(air catalog.Air, small Small, taken func(body) bool) []string {
	box, low := small.Box, math.Min(small.Z0+AirFrom, small.Z1)
	side, level := box.Dir.Left(), a.level(small.Z0)
	beside := func(at geom.Vec2, dir geom.Vec2, length, depth float64) bool {
		r := geom.Rect{Origin: at, Dir: dir, Length: length, Depth: depth}
		corners := r.Grow(-InsideFurniture).Corners()
		return taken(rectBody(r, low, small.Z1)) || slices.ContainsFunc(corners[:], func(p geom.Vec2) bool {
			return !a.Outline.Contains(p) && !holds(level, p)
		})
	}
	var out []string
	if air.Above > 0 && (small.Z1+air.Above > a.ceiling+1e-6 || taken(rectBody(box, small.Z1, small.Z1+air.Above))) {
		out = append(out, mm(air.Above)+" over it")
	}
	if air.Behind > 0 && beside(box.Origin.Sub(side.Scale(air.Behind)), box.Dir, box.Length, air.Behind) {
		out = append(out, mm(air.Behind)+" behind it")
	}
	if air.Beside > 0 && (beside(box.Origin.Sub(box.Dir.Scale(air.Beside)), box.Dir, air.Beside, box.Depth) || beside(box.Origin.Add(box.Dir.Scale(box.Length)), box.Dir, air.Beside, box.Depth)) {
		out = append(out, mm(air.Beside)+" at each side of it")
	}
	return out
}
