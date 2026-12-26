package plan

import (
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Stood is a thing of furniture.yaml where it stands, hangs or lies: the box round it on the floor, from its back (Depth
// 0) to its front, its edge there with its convex parts, and its bottom and its top.
type Stood struct {
	Item    int           `json:"item"`
	Box     geom.Rect     `json:"box"`
	Outline []geom.Vec2   `json:"outline"`
	Parts   [][]geom.Vec2 `json:"parts"`
	Z0      float64       `json:"z0"`
	Z1      float64       `json:"z1"`
	// Made is what it is, in the sizes it has now, Mirrored whether its arm or its square corner is at its other side.
	Made     catalog.Appliance `json:"-"`
	Mirrored bool              `json:"-"`
}

// QuadrantRound is how much of a quadrant's lesser side its round front takes, QuadrantCorners how many corners stand
// for it. The page has the same edge (edit.js, pieceShape).
const (
	QuadrantRound   = 0.6
	QuadrantCorners = 12
)

// stand places an item of furniture.yaml.
func stand(cat *catalog.Catalog, index int, item Item) Stood {
	made := Furniture(cat, item)
	w, deep := made.Width, boxDepth(made)
	box := itemRect(catalog.Appliance{Width: w, Depth: deep}, item)
	corners := box.Corners()
	outline, parts := corners[:], [][]geom.Vec2(nil)
	// at is a point of its box, from its back on the left; own the outline of some, the other way round when mirrored.
	own := func(points ...[2]float64) []geom.Vec2 {
		out := make([]geom.Vec2, len(points))
		for i, p := range points {
			if item.Mirror {
				p[0] = w - p[0]
			}
			out[i] = box.Origin.Add(box.Dir.Scale(p[0])).Add(box.Dir.Left().Scale(p[1]))
		}
		if item.Mirror {
			slices.Reverse(out)
		}
		return out
	}
	switch shape := made.Shape; {
	case shape == catalog.ShapeOval || shape == catalog.ShapeRound:
		if made.Stand != catalog.StandWall { // what hangs has its shape seen from the front (catalog.Across)
			outline = box.Ellipse()
		}
	case shape == catalog.ShapeQuadrant:
		r := QuadrantRound * math.Min(w, deep)
		points := [][2]float64{{0, 0}, {w, 0}}
		for i := range QuadrantCorners + 1 {
			at := geom.FromAngle(90 * float64(i) / QuadrantCorners)
			points = append(points, [2]float64{w - r + r*at.X, deep - r + r*at.Y})
		}
		outline = own(append(points, [2]float64{0, deep})...)
	case shape == catalog.BarL:
		arm := made.Depth
		outline = own([2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, deep}, [2]float64{w - arm, deep}, [2]float64{w - arm, arm}, [2]float64{0, arm})
		parts = [][]geom.Vec2{own([2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, arm}, [2]float64{0, arm})}
		if deep-arm > 1e-6 {
			parts = append(parts, own([2]float64{w - arm, arm}, [2]float64{w, arm}, [2]float64{w, deep}, [2]float64{w - arm, deep}))
		}
	}
	if parts == nil {
		parts = [][]geom.Vec2{outline}
	}
	return Stood{Item: index, Box: box, Outline: outline, Parts: parts, Z0: made.Level, Z1: made.Level + made.Height, Made: made, Mirrored: item.Mirror}
}

// boxDepth is how deep the box round a thing is: an L's as its arm comes forward.
func boxDepth(made catalog.Appliance) float64 {
	if made.Shape == catalog.BarL {
		return made.Side
	}
	return made.Depth
}

// front is the edge one comes to it from, along its back and out from it: all of its front, an L's before its seat,
// beside its arm.
func (s Stood) front() (along geom.Interval, out float64) {
	switch arm := s.Made.Depth; {
	case s.Made.Shape != catalog.BarL:
		return geom.Interval{Hi: s.Box.Length}, s.Box.Depth
	case s.Mirrored:
		return geom.Interval{Lo: arm, Hi: s.Box.Length}, arm
	default:
		return geom.Interval{Hi: s.Box.Length - arm}, arm
	}
}

// Hangs says whether it hangs on a wall, Lies whether it lies flat on the floor: what lies takes no room, everything else
// stands on it.
func (s Stood) Hangs() bool { return s.Made.Stand == catalog.StandWall }
func (s Stood) Lies() bool  { return s.Made.Stand == catalog.StandFlat }

// TableLegs are the legs of a table, from its edge in: one in the middle of a round or an oval one, else one in each
// corner, as thick as a dining table's (kitchen.yaml, table.leg).
func (s Stood) TableLegs(cat *catalog.Catalog) [][]geom.Vec2 {
	leg := cat.Kitchen.Table.Leg
	if s.Made.Shape != catalog.ShapeRectangle {
		return [][]geom.Vec2{geom.Circle(s.Box.Centre(), leg, LegCorners)}
	}
	line := s.line()
	var out [][]geom.Vec2
	for _, at := range [][2]float64{{0, 0}, {s.Box.Length - leg, 0}, {0, s.Box.Depth - leg}, {s.Box.Length - leg, s.Box.Depth - leg}} {
		corners := line.Rect(at[0], at[0]+leg, at[1], at[1]+leg).Corners()
		out = append(out, corners[:])
	}
	return out
}

// Bowl is where a vanity's basin is sunk in its top, along it and out from its back; false for a thing with none.
func (s Stood) Bowl() (along, out geom.Interval, ok bool) {
	if s.Made.Form != "vanity" {
		return along, out, false
	}
	wide, deep := s.Box.Length, s.Box.Depth
	bowl := math.Min(wide-0.1, 0.50)
	return geom.Interval{Lo: (wide - bowl) / 2, Hi: (wide + bowl) / 2}, geom.Interval{Lo: deep * 0.24, Hi: deep - 0.05}, true
}

// ChairBack is how much of a chair's depth its back takes.
const ChairBack = 0.15

// line is its back's line, what is in front of it on its normal's side.
func (s Stood) line() Line {
	return Line{Origin: s.Box.Origin, Dir: s.Box.Dir, Normal: s.Box.Dir.Left(), Wall: Island}
}

// bodies are what it takes of the room: a table its top and its legs, so that a chair goes under it; a chair its seat and
// its back; what lies on the floor nothing; any other all the room it is as high as.
func (s Stood) bodies(cat *catalog.Catalog) []body {
	out := []body{}
	add := func(parts [][]geom.Vec2, z0, z1 float64) {
		for _, part := range parts {
			out = append(out, body{part, z0, z1})
		}
	}
	switch {
	case s.Lies():
	case s.Made.Under > 0:
		add(s.Parts, s.Z1-s.Made.Under, s.Z1)
		add(s.TableLegs(cat), s.Z0, s.Z1-s.Made.Under)
	case s.Made.Seat > 0:
		add(s.Parts, s.Z0, s.Z0+s.Made.Seat)
		out = append(out, rectBody(s.line().Rect(0, s.Box.Length, 0, ChairBack*s.Box.Depth), s.Z0+s.Made.Seat, s.Z1))
	default:
		add(s.Parts, s.Z0, s.Z1)
	}
	return out
}

// Behind is the wall at the back of something as wide and as deep, its back at a point and going along a direction: the
// nearest such wall no further off than reach (or with its back in it by less than half its depth) along which its middle
// is, the first of two as near or of two in line that meet there; how far along the wall it starts and how far off it is.
func (a *Analysis) Behind(at, dir geom.Vec2, width, depth, reach float64) (wall Wall, s, t float64, ok bool) {
	t = math.Inf(1)
	for _, w := range a.Walls {
		// To a nanometre: what the sums leave of a position the page put it at from a place on the wall (0.4 coming back as
		// 0.3999999999999999) goes, and it stands at the wall as it would in the wall's run.
		local := at.Sub(w.A)
		along, off := math.Round(local.Dot(w.Dir)*1e9)/1e9, math.Round(local.Dot(w.Normal)*1e9)/1e9
		if w.Dir.Dot(dir) < 1-1e-6 || off < -depth/2 || off > reach+1e-6 || off > t-1e-6 || along+width/2 < -1e-6 || along+width/2 > w.Length+1e-6 || w.Length < width-1e-6 {
			continue
		}
		wall, s, t, ok = w, along, off, true
	}
	return wall, s, t, ok
}

// StandsAt is the wall a thing of furniture stands or hangs at, no further off it than a drag draws it there
// (furniture.yaml, rules.to_wall), and how far along it it starts; false for one standing free in the room. The page has
// the same wall (Layout.atWall).
func (a *Analysis) StandsAt(s Stood) (wall Wall, from float64, ok bool) {
	wall, from, _, ok = a.Behind(s.Box.Origin, s.Box.Dir, s.Box.Length, s.Box.Depth, a.toWall)
	return wall, from, ok && !s.Lies()
}

// HungWithin is how far off its wall the back of what hangs on it may be.
const HungWithin = 0.002

// hung says what is wrong with where a thing hangs, "" for nothing: its whole back is on one wall, with no door, window,
// arch or recess behind it.
func (a *Analysis) hung(cat *catalog.Catalog, room Room, s Stood) string {
	wall, from, off, ok := a.Behind(s.Box.Origin, s.Box.Dir, s.Box.Length, s.Box.Depth, HungWithin)
	to := from + s.Box.Length
	if !ok || off < -HungWithin || from < -HungWithin || to > wall.Length+HungWithin {
		return "on no wall: its whole back goes against one"
	}
	for _, hole := range Holes(cat, room, wall.Index, -1) {
		if geom.Shares(from+HungWithin, to-HungWithin, hole.Offset, hole.Offset+hole.Width) && geom.Shares(s.Z0, s.Z1, hole.Sill, hole.Sill+hole.Height) {
			return "over the " + lower(hole.Named(cat)) + " of wall " + wall.Name + ", where there is no wall to hang it on"
		}
	}
	return ""
}

// Rules of the checks of furniture: "furniture" of where a thing may be at all, "clear" of the floor before and beside it,
// "missing" of what the room is not itself without.
const (
	ruleFurniture = "furniture"
	ruleClear     = "clear"
	ruleMissing   = "missing"
)

// Heights between which a thing is in one's way, and how far before a window what stands there is before it.
const (
	overHead     = 1.90
	underFoot    = 0.05
	beforeWindow = 0.30
)

// checkPieces: the floor each thing of furniture wants free before it and beside it (furniture.yaml, clear) is, and none
// stands higher than its sill before a window. Of those that stand wrong (wrong, by item) nothing more is said.
func (a *Analysis) checkPieces(cat *catalog.Catalog, spec *Spec, wrong map[int]bool) {
	for _, p := range a.furniture {
		if p.stood == nil || wrong[p.item] {
			continue
		}
		s := *p.stood
		if clear := s.Made.Clear; clear != nil {
			line := s.line()
			width, front := s.front()
			if free := a.free(cat, p.item, line.At(width.Lo, front), line.Dir, line.Normal, width.Len(), clear.Front); free < clear.Front-1e-6 {
				a.notePiece(Warning, ruleClear, p, clear.Front-free, "In front of the %s: %s free, %s wanted", p.name, mm(free), mm(clear.Front))
			}
			deep := s.Box.Depth / 2 // what stands at its head, a bedside table, is in nobody's way
			left := a.free(cat, p.item, line.At(0, deep), line.Normal, line.Dir.Scale(-1), deep, clear.Beside)
			right := a.free(cat, p.item, line.At(s.Box.Length, deep), line.Normal, line.Dir, deep, clear.Beside)
			free, sides := math.Max(left, right), "at one side"
			if s.Box.Length >= clear.BothFrom-1e-6 {
				free, sides = math.Min(left, right), "at both"
			}
			if free < clear.Beside-1e-6 {
				a.notePiece(Warning, ruleClear, p, clear.Beside-free, "Beside the %s: %s free, %s wanted %s", p.name, mm(free), mm(clear.Beside), sides)
			}
		}
		if s.Hangs() || s.Lies() || s.Made.Moves {
			continue
		}
		for i, o := range spec.Room.Openings {
			if cat.Openings[o.Kind].Clear != catalog.ClearLight || s.Z1 <= o.Sill+1e-6 {
				continue
			}
			before := rectBody(wallLine(a.Walls[o.Wall]).Rect(o.Offset, o.Offset+o.Width, 0, beforeWindow), o.Sill, o.Sill+o.Height)
			if collide([]body{before}, s.bodies(cat)) {
				a.notePiece(Warning, ruleFurniture, p, s.Z1-o.Sill, "The %s stands before %s, %s over its sill", p.name, a.theOpening(cat, spec, i), mm(s.Z1-o.Sill)).With = refOpening(i)
			}
		}
	}
}

// free is how much floor there is free out from an edge, so wide from a point along a direction: up to a wall, a unit, a
// radiator or furniture of another item that nobody moves aside, no more than wanted.
func (a *Analysis) free(cat *catalog.Catalog, item int, from, along, out geom.Vec2, width, wanted float64) float64 {
	const inside = 0.01 // what only touches the strip's sides is beside it
	if wanted <= 0 || width <= 2*inside {
		return wanted
	}
	// The strip lies along the way out, so that what is in it (within) is so far along it.
	line, left := Line{Origin: from, Dir: out, Normal: along}, wanted
	meet := func(b body) {
		if b.z0 >= overHead || b.z1 <= underFoot {
			return
		}
		if at, ok := line.within(b.outline, inside, width-inside); ok && at.Hi > 1e-6 {
			left = math.Min(left, math.Max(0, at.Lo))
		}
	}
	for _, unit := range a.units() {
		for _, b := range unit.bodies() {
			meet(b)
		}
	}
	for _, p := range a.furniture {
		if p.item == item || p.chair >= 0 || p.stood != nil && p.stood.Made.Moves {
			continue
		}
		for _, b := range p.bodies(cat) {
			meet(b)
		}
	}
	for _, keep := range a.Keepouts {
		if keep.solid() {
			meet(keep.body())
		}
	}
	for _, t := range []float64{inside, width / 2, width - inside} {
		left = math.Min(left, rayInside(from.Add(along.Scale(t)), out, a.Outline))
	}
	for _, corner := range a.Outline { // one that comes between those three
		rel := corner.Sub(from)
		if t, s := rel.Dot(along), rel.Dot(out); t > inside && t < width-inside && s > 1e-6 {
			left = math.Min(left, s)
		}
	}
	return math.Max(0, left)
}

// bare is how much of the floor nothing stands on: neither the units, the tables, the benches and the bar counters nor
// the things of furniture.yaml, but what lies flat, hangs or is a chair. What stands under another takes its floor once.
func (a *Analysis) bare(cat *catalog.Catalog) float64 {
	left := a.Summary.Area
	var taken [][]geom.Vec2
	take := func(parts [][]geom.Vec2) {
		for _, part := range parts {
			if geom.Polygon(part).Area() < 0 {
				part = slices.Clone(part)
				slices.Reverse(part)
			}
			for _, own := range geom.Uncovered(part, taken) {
				left -= math.Abs(geom.Polygon(own).Area())
			}
			taken = append(taken, part)
		}
	}
	for _, p := range a.Placed {
		take(p.Parts(math.Max(p.Back, 0), p.Depth))
	}
	for _, p := range a.furniture {
		if p.chair < 0 && (p.stood == nil || !p.stood.Hangs() && !p.stood.Lies()) {
			take(p.outlines(0))
		}
	}
	return math.Max(0, left)
}

// checkWants: what the room is not itself without (spaces.yaml, wants).
func (a *Analysis) checkWants(cat *catalog.Catalog, spec *Spec) {
	space, _ := cat.Space(spec.Space)
	for _, want := range space.Wants {
		if !slices.ContainsFunc(spec.Items, func(item Item) bool { return item.Kind == ItemPiece && slices.Contains(want.Things, item.Model) }) {
			a.note(Warning, ruleMissing, 1, "The %s has %s", lower(space.Name), want.Say)
		}
	}
}

// wetNear is the wet thing (a bath, a shower) nearer a stretch of a wall, at face off it, than furniture.yaml's
// rules.socket_to_wet, and how far off it is along the floor; nil for none. What is over its zones
// (rules.wet_up_to) is far from the water.
func (a *Analysis) wetNear(cat *catalog.Catalog, line Line, s0, s1, face, z0 float64) (near *piece, off float64) {
	off = cat.Rules.SocketToWet
	if z0 >= cat.Rules.WetUpTo {
		return nil, off
	}
	ends := [2]geom.Vec2{line.At(s0, face), line.At(s1, face)}
	for i, p := range a.furniture {
		if p.stood == nil || !p.stood.Made.Wet {
			continue
		}
		for _, part := range p.stood.Parts {
			for k, corner := range part {
				d := geom.SegmentDist(corner, ends[0], ends[1])
				for _, end := range ends {
					d = math.Min(d, geom.SegmentDist(end, corner, part[(k+1)%len(part)]))
					if geom.Polygon(part).Contains(end) {
						d = 0
					}
				}
				if d < off-1e-6 {
					near, off = &a.furniture[i], d
				}
			}
		}
	}
	return near, off
}
