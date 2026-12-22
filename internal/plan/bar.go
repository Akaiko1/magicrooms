package plan

import (
	"cmp"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// A bar counter is drawn in its own frame first: its origin the middle of the box round it, x along its width, y to its
// front, its back at -y. The page draws it so too (edit.js, barShape): the two are checked against each other.

// Bar is a bar counter where it stands, with its legs and its stools.
type Bar struct {
	Item    int           `json:"item"`
	Shape   string        `json:"shape"`
	Box     geom.Rect     `json:"box"`     // the box round it, its back at Depth 0
	Outline []geom.Vec2   `json:"outline"` // its top's edge, counter-clockwise
	Parts   [][]geom.Vec2 `json:"parts"`   // its top in convex parts, counter-clockwise
	Path    []geom.Vec2   `json:"path"`    // the middle line of its top, from its left end to its right end
	Legs    []BarLeg      `json:"legs"`
	// Brackets hold it where its edge runs along a wall, each the floor under the top it takes; Chairs are its stools,
	// each from its back (Depth 0) to its front.
	Brackets []geom.Rect `json:"brackets"`
	Chairs   []geom.Rect `json:"chairs"`
	Height   float64     `json:"height"` // its top's
	Under    float64     `json:"under"`  // its top's underside
	Seat     float64     `json:"seat"`   // its stools' seats' height
	Depth    float64     `json:"depth"`  // its top's, across its middle line
}

// BarLeg is a leg of a bar counter where it stands: the floor it takes, from Z0 to Z1, so far along the counter's middle
// line (Along).
type BarLeg struct {
	Outline []geom.Vec2 `json:"outline"`
	Z0      float64     `json:"z0"`
	Z1      float64     `json:"z1"`
	Along   float64     `json:"along"`
}

// LegCorners is how many corners stand for a round leg.
const LegCorners = 16

// barShape is a bar counter's top in its own frame.
type barShape struct {
	half    geom.Vec2     // half the box round it
	outline []geom.Vec2   // its edge, counter-clockwise
	parts   [][]geom.Vec2 // in convex parts, counter-clockwise: part i along the path from point i to point i+1
	path    []geom.Vec2   // its middle line, from its left end to its right end (an L-shaped one's: its other arm's end)
	full    float64       // how far along the path it is its whole depth across: to a rounded end's round
	round   *geom.Vec2    // a half-moon's: the middle of its round, which its middle line goes round
	// A half-moon's: how far from its round's middle a point of the floor stands under its top, from its hole's corners
	// (0 for a half disc) out to its rim's straight stretches where they come nearest.
	hole, rim float64
}

// shapeOf is a bar counter's top in its own frame (Furniture: its sizes as they are).
func shapeOf(piece catalog.Appliance) barShape {
	w, d := piece.Width, piece.Depth
	rect := func(x0, y0, x1, y1 float64) []geom.Vec2 {
		return []geom.Vec2{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	}
	straight := func(half geom.Vec2) barShape {
		top := rect(-w/2, -half.Y, w/2, -half.Y+d)
		y := -half.Y + d/2
		return barShape{half: half, outline: top, parts: [][]geom.Vec2{top}, path: []geom.Vec2{{X: -w / 2, Y: y}, {X: w / 2, Y: y}}, full: w}
	}
	switch piece.Shape {
	case catalog.BarRounded:
		r, n := d/2, geom.EllipseCorners/2
		outline := []geom.Vec2{{X: -w / 2, Y: -r}}
		for i := range n + 1 {
			outline = append(outline, geom.Vec2{X: w/2 - r}.Add(geom.FromAngle(-90+180*float64(i)/float64(n)).Scale(r)))
		}
		outline = append(outline, geom.Vec2{X: -w / 2, Y: r})
		return barShape{half: geom.Vec2{X: w / 2, Y: r}, outline: outline, parts: [][]geom.Vec2{outline},
			path: []geom.Vec2{{X: -w / 2}, {X: w / 2}}, full: w - r}
	case catalog.BarL:
		half := geom.Vec2{X: w / 2, Y: piece.Side / 2}
		shape := straight(half)
		if piece.Side-d < 1e-6 {
			return shape // no other arm: a straight one
		}
		y0, y1 := -half.Y, half.Y
		shape.outline = []geom.Vec2{{X: -w / 2, Y: y0}, {X: w / 2, Y: y0}, {X: w / 2, Y: y1}, {X: w/2 - d, Y: y1}, {X: w/2 - d, Y: y0 + d}, {X: -w / 2, Y: y0 + d}}
		shape.parts = append(shape.parts, rect(w/2-d, y0+d, w/2, y1))
		shape.path = []geom.Vec2{shape.path[0], {X: w/2 - d/2, Y: y0 + d/2}, {X: w/2 - d/2, Y: y1}}
		shape.full = pathLength(shape.path)
		return shape
	case catalog.BarArc:
		outer, n := w/2, geom.EllipseCorners/2
		inner, centre := outer-d, geom.Vec2{Y: -outer / 2}
		on := func(radius float64, k int) geom.Vec2 {
			return centre.Add(geom.FromAngle(180 * float64(k) / float64(n)).Scale(radius))
		}
		shape := barShape{half: geom.Vec2{X: outer, Y: outer / 2}, round: &centre, hole: math.Max(0, inner), rim: outer * math.Cos(math.Pi/float64(2*n))}
		for k := n; k >= 0; k-- {
			shape.path = append(shape.path, on(outer-d/2, k))
			if k > 0 {
				part := []geom.Vec2{on(inner, k-1), on(outer, k-1), on(outer, k), on(inner, k)}
				if inner < 1e-9 {
					part = part[1:] // a half disc: its parts meet in its middle
				}
				shape.parts = append(shape.parts, part)
			}
		}
		for k := range n + 1 {
			shape.outline = append(shape.outline, on(outer, k))
		}
		for k := n; k >= 0 && inner >= 1e-9; k-- {
			shape.outline = append(shape.outline, on(inner, k))
		}
		if inner < 1e-9 {
			shape.outline = append(shape.outline, centre)
		}
		shape.full = pathLength(shape.path)
		return shape
	}
	return straight(geom.Vec2{X: w / 2, Y: d / 2})
}

// pathLength is how long a line through points is.
func pathLength(path []geom.Vec2) float64 {
	length := 0.0
	for i := 1; i < len(path); i++ {
		length += path[i].Dist(path[i-1])
	}
	return length
}

// at is the point of the middle line so far along it, and the way the line goes there: at a corner, the way it comes in;
// round a half-moon, the way its round goes there (square to the middle of the round).
func (b barShape) at(s float64) (geom.Vec2, geom.Vec2) {
	last := len(b.path) - 1
	for i := 1; i <= last; i++ {
		step := b.path[i].Dist(b.path[i-1])
		if s <= step+1e-9 || i == last {
			dir := b.path[i].Sub(b.path[i-1]).Unit()
			at := b.path[i-1].Add(dir.Scale(s))
			if b.round != nil {
				return at, b.tangent(at)
			}
			return at, dir
		}
		s -= step
	}
	return b.path[0], geom.Vec2{X: 1}
}

// atEnd is where an end panel stands so far along the middle line, and the way it goes: square to the line's left end, or
// to its right one (right), the way the line leaves or comes to it, so that the panel stands as the end does however
// short the line's stretch there.
func (b barShape) atEnd(s float64, right bool) (geom.Vec2, geom.Vec2) {
	end, next := b.path[0], b.path[1]
	if right {
		end, next, s = b.path[len(b.path)-1], b.path[len(b.path)-2], s-pathLength(b.path)
	}
	dir := next.Sub(end).Unit()
	switch {
	case b.round != nil:
		dir = b.tangent(end)
	case right:
		dir = dir.Scale(-1)
	}
	return end.Add(dir.Scale(s)), dir
}

// tangent is the way a half-moon's middle line goes round at a point: square to the way out from its round's middle.
func (b barShape) tangent(p geom.Vec2) geom.Vec2 {
	out := p.Sub(*b.round)
	return geom.Vec2{X: out.Y, Y: -out.X}.Unit()
}

// legSpots are how far along a counter's middle line its legs stand: one alone its kind's In from the right end, more
// evenly from In in from the left end to In in from the right; a panel no further right than the top is its whole depth.
func legSpots(n int, leg catalog.Leg, shape barShape) []float64 {
	to := pathLength(shape.path)
	if leg.Shape == catalog.LegPanel {
		to = shape.full
	}
	if n == 1 {
		return []float64{to - leg.In}
	}
	spots := make([]float64, n)
	for k := range spots {
		spots[k] = leg.In + float64(k)*(to-2*leg.In)/float64(n-1)
	}
	return spots
}

// legOutline is the floor a leg of a kind takes at a point of a counter of a shape, as deep as depth, its middle line going
// dir there: a panel across the whole top, on a half-moon no further than its corners stay under the top.
func legOutline(leg catalog.Leg, shape barShape, at, dir geom.Vec2, depth float64) []geom.Vec2 {
	side := dir.Left()
	along, left, right := leg.Size/2, leg.Size/2, leg.Size/2 // from its middle: along dir, to its left and to its right
	switch leg.Shape {
	case catalog.LegRound:
		return geom.Circle(at, leg.Size/2, LegCorners)
	case catalog.LegPanel:
		left, right = depth/2, depth/2
		if shape.round != nil {
			from := at.Sub(*shape.round)
			off, across := math.Abs(from.Dot(dir)), from.Dot(side) // its middle off the radius, and along it
			out := math.Abs(across)
			// a corner so far off the radius stands under the top no further out along it than this
			reach := func(radius, off float64) float64 { return math.Sqrt(math.Max(0, radius*radius-off*off)) }
			outward, inward := math.Min(depth/2, reach(shape.rim, off+along)-out), math.Min(depth/2, out-reach(shape.hole, math.Max(0, off-along)))
			left, right = outward, inward
			if across < 0 { // its left towards the round's middle
				left, right = inward, outward
			}
		}
	}
	return []geom.Vec2{at.Sub(dir.Scale(along)).Sub(side.Scale(right)), at.Add(dir.Scale(along)).Sub(side.Scale(right)),
		at.Add(dir.Scale(along)).Add(side.Scale(left)), at.Sub(dir.Scale(along)).Add(side.Scale(left))}
}

// barFrame turns a point of a counter's own frame into the plan's: its middle where the item stands, turned as it is.
func barFrame(item Item) func(geom.Vec2) geom.Vec2 {
	centre, dir := geom.Vec2{X: item.X, Y: item.Y}, geom.FromAngle(item.Angle)
	return func(p geom.Vec2) geom.Vec2 { return centre.Add(dir.Scale(p.X)).Add(dir.Left().Scale(p.Y)) }
}

func mapped(points []geom.Vec2, to func(geom.Vec2) geom.Vec2) []geom.Vec2 {
	out := make([]geom.Vec2, len(points))
	for i, p := range points {
		out[i] = to(p)
	}
	return out
}

// placeBar is the bar counter an item is where it stands, its legs up to the ceiling where theirs go there; its stools
// and brackets are not placed yet.
func placeBar(cat *catalog.Catalog, index int, item Item, ceiling float64) Bar {
	piece := Furniture(cat, item)
	shape, to := shapeOf(piece), barFrame(item)
	dir := geom.FromAngle(item.Angle)
	corner := to(shape.half.Scale(-1))
	bar := Bar{Item: index, Shape: piece.Shape, Box: geom.Rect{Origin: corner, Dir: dir, Length: 2 * shape.half.X, Depth: 2 * shape.half.Y},
		Outline: mapped(shape.outline, to), Path: mapped(shape.path, to), Height: piece.Height, Under: piece.Height - cat.Kitchen.Bar.Top, Seat: piece.Height - cat.Kitchen.Bar.Stool.Below, Depth: piece.Depth,
		Legs: []BarLeg{}, Brackets: []geom.Rect{}, Chairs: []geom.Rect{}}
	for _, part := range shape.parts {
		bar.Parts = append(bar.Parts, mapped(part, to))
	}
	leg, _ := cat.Kitchen.Bar.Leg(piece.Leg)
	top := bar.Under
	if leg.Ceiling {
		top = ceiling
	}
	spots := legSpots(piece.Legs, leg, shape)
	for k, s := range spots {
		at, along := shape.at(s)
		if right := k == len(spots)-1; leg.Shape == catalog.LegPanel && (k == 0 || right) {
			at, along = shape.atEnd(s, right)
		}
		bar.Legs = append(bar.Legs, BarLeg{Outline: mapped(legOutline(leg, shape, at, along, piece.Depth), to), Z0: 0, Z1: top, Along: s})
	}
	return bar
}

// BarSeats are the stools a bar counter comes with: along its front, the space each takes (kitchen.yaml, bar.stool) apart
// or closer where it is short, each pushed in under it by its tuck and facing it: a straight one's whole front, a rounded
// one's up to its round, an L-shaped one's before its first arm, a half-moon one's round its round edge.
func BarSeats(cat *catalog.Catalog, piece catalog.Appliance) []Seat {
	stool := cat.Kitchen.Bar.Stool
	shape, n := shapeOf(piece), piece.Seats
	out := []Seat{}
	if n == 0 {
		return out
	}
	off := piece.Depth/2 + stool.Width/2 - stool.Width*stool.Tuck // from the middle line to a stool's middle
	if piece.Shape == catalog.BarArc {
		centre, radius := geom.Vec2{Y: -shape.half.Y}, shape.half.X-piece.Depth/2+off
		step := math.Min(stool.Space/radius*180/math.Pi, 180/float64(n))
		for k := range n {
			angle := 90 + (float64(k)-float64(n-1)/2)*step
			at := centre.Add(geom.FromAngle(angle).Scale(radius))
			out = append(out, Seat{X: at.X, Y: at.Y, Facing: angle + 180})
		}
		return out
	}
	from, to := shape.path[0].X, shape.path[1].X
	switch piece.Shape {
	case catalog.BarRounded:
		to = shape.full - piece.Width/2
	case catalog.BarL:
		if len(shape.path) > 2 {
			to = piece.Width/2 - piece.Depth
		}
	}
	step := math.Min(stool.Space, (to-from)/float64(n))
	for k := range n {
		out = append(out, Seat{X: (from+to)/2 + (float64(k)-float64(n-1)/2)*step, Y: shape.path[0].Y + off, Facing: -90})
	}
	return out
}

// stoolSize is a bar stool's floor: as wide as it is deep.
func stoolSize(cat *catalog.Catalog) geom.Vec2 {
	return geom.Vec2{X: cat.Kitchen.Bar.Stool.Width, Y: cat.Kitchen.Bar.Stool.Width}
}

// support is a stretch of a counter's middle line held from under it: a leg, a bracket or a unit it rests on.
type support struct{ lo, hi float64 }

// onPath is how far along a counter's middle line the point of it nearest a point is.
func onPath(path []geom.Vec2, point geom.Vec2) float64 {
	best, bestAt, along := math.Inf(1), 0.0, 0.0
	for i := 1; i < len(path); i++ {
		edge := path[i].Sub(path[i-1])
		step := edge.Len()
		t := math.Max(0, math.Min(step, point.Sub(path[i-1]).Dot(edge.Unit())))
		if d := path[i-1].Add(edge.Unit().Scale(t)).Dist(point); d < best-1e-9 {
			best, bestAt = d, along+t
		}
		along += step
	}
	return bestAt
}

// restsOn is how much of a counter's middle line a convex outline holds under its top: for each part of the top it
// shares floor with, the stretch of the part's own piece of the line (part i along points i to i+1) it reaches over.
func restsOn(bar *Bar, outline []geom.Vec2) []support {
	var out []support
	along := 0.0
	for i, part := range bar.Parts {
		from, step := bar.Path[i], bar.Path[i+1].Sub(bar.Path[i])
		length := step.Len()
		if common := geom.Common(part, outline); len(common) >= 3 && math.Abs(geom.Polygon(common).Area()) > 1e-8 {
			lo, hi := geom.Extent(common, step.Unit())
			start := from.Dot(step.Unit())
			lo, hi = math.Max(0, lo-start), math.Min(length, hi-start)
			if lo <= hi {
				out = append(out, support{along + lo, along + hi})
			}
		}
		along += length
	}
	return out
}

// AtWall are the stretches of a wall, along it from its start, that a bar counter's top runs along within reach of it
// (kitchen.yaml, bar.bracket): where brackets may hold it, and what a drawing of the wall shows it for; none for a counter
// away from the wall.
func AtWall(cat *catalog.Catalog, wall Wall, bar *Bar) []geom.Interval {
	corners := wallLine(wall).Rect(0, wall.Length, -1e-6, cat.Kitchen.Bar.Bracket.Reach+1e-6).Corners() // its edge as far off as Reach too
	var stretches []geom.Interval
	for _, part := range bar.Parts {
		if common := geom.Common(part, corners[:]); len(common) >= 3 && math.Abs(geom.Polygon(common).Area()) > 1e-9 {
			lo, hi := geom.Extent(common, wall.Dir)
			start := wall.A.Dot(wall.Dir)
			stretches = append(stretches, geom.Interval{Lo: lo - start, Hi: hi - start})
		}
	}
	return merged(stretches)
}

// bracketsOf are the brackets that hold a counter at the walls its edge runs along within reach (AtWall): along each
// stretch, the end ones In in from its ends, evenly no more than Every apart; one that would stand in something (keep
// says it may) or on no wall (Walled: in the mouth of a niche) is left out.
func (a *Analysis) bracketsOf(cat *catalog.Catalog, room Room, bar *Bar, keep func(body) bool) []geom.Rect {
	b := cat.Kitchen.Bar.Bracket
	out := []geom.Rect{}
	for w, wall := range a.Walls {
		line := wallLine(wall)
		for _, stretch := range AtWall(cat, wall, bar) {
			for _, s := range Evenly(stretch, b.In, b.Every) {
				rect := line.Rect(s-b.Thick/2, s+b.Thick/2, 0, math.Min(b.Depth, bar.Depth))
				if Walled(cat, room, w, s-b.Thick/2, s+b.Thick/2, bar.Under-b.Height, bar.Under) && keep(rectBody(rect, bar.Under-b.Height, bar.Under)) {
					out = append(out, rect)
				}
			}
		}
	}
	return out
}

// merged are stretches with those that overlap or touch made one, in order.
func merged(stretches []geom.Interval) []geom.Interval {
	slices.SortFunc(stretches, func(x, y geom.Interval) int { return cmp.Compare(x.Lo, y.Lo) })
	var out []geom.Interval
	for _, s := range stretches {
		if n := len(out); n > 0 && s.Lo <= out[n-1].Hi+1e-6 {
			out[n-1].Hi = math.Max(out[n-1].Hi, s.Hi)
			continue
		}
		out = append(out, s)
	}
	return out
}

// Evenly are places along a stretch: the end ones in from its ends, the rest evenly between, no more than every apart;
// one in the middle of a stretch too short for two.
func Evenly(stretch geom.Interval, in, every float64) []float64 {
	span := stretch.Len() - 2*in
	if span <= 1e-6 {
		return []float64{(stretch.Lo + stretch.Hi) / 2}
	}
	n := int(math.Ceil(span/every - 1e-9))
	out := make([]float64, n+1)
	for k := range out {
		out[k] = stretch.Lo + in + float64(k)*span/float64(n)
	}
	return out
}
