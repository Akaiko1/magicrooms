// Package geom has the plane geometry of the plan: points, segments, polygons and oriented rectangles.
package geom

import (
	"cmp"
	"math"
	"slices"
)

// Vec2 is a point or a direction on the plan, metres; x to the right, y up the plan.
type Vec2 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (a Vec2) Add(b Vec2) Vec2             { return Vec2{a.X + b.X, a.Y + b.Y} }
func (a Vec2) Sub(b Vec2) Vec2             { return Vec2{a.X - b.X, a.Y - b.Y} }
func (a Vec2) Scale(k float64) Vec2        { return Vec2{a.X * k, a.Y * k} }
func (a Vec2) Dot(b Vec2) float64          { return a.X*b.X + a.Y*b.Y }
func (a Vec2) Cross(b Vec2) float64        { return a.X*b.Y - a.Y*b.X }
func (a Vec2) Len() float64                { return math.Hypot(a.X, a.Y) }
func (a Vec2) Dist(b Vec2) float64         { return a.Sub(b).Len() }
func (a Vec2) Left() Vec2                  { return Vec2{-a.Y, a.X} }
func (a Vec2) Lerp(b Vec2, t float64) Vec2 { return a.Add(b.Sub(a).Scale(t)) }

// Unit is the direction of a, length 1.
func (a Vec2) Unit() Vec2 {
	if length := a.Len(); length > 0 {
		return a.Scale(1 / length)
	}
	return a
}

// FromAngle is the unit direction of an angle in degrees, counter-clockwise from x.
func FromAngle(degrees float64) Vec2 {
	radians := degrees * math.Pi / 180
	return Vec2{math.Cos(radians), math.Sin(radians)}
}

// Angle is the angle of a direction in degrees, counter-clockwise from x: the other way of FromAngle.
func (a Vec2) Angle() float64 { return math.Atan2(a.Y, a.X) * 180 / math.Pi }

// Rect is an oriented rectangle: from Origin, Length along Dir and Depth along Dir.Left().
type Rect struct {
	Origin, Dir   Vec2
	Length, Depth float64
}

// Corners are the rectangle's four corners, counter-clockwise when Depth is on Dir's left.
func (r Rect) Corners() [4]Vec2 {
	side := r.Dir.Left().Scale(r.Depth)
	along := r.Dir.Scale(r.Length)
	return [4]Vec2{r.Origin, r.Origin.Add(along), r.Origin.Add(along).Add(side), r.Origin.Add(side)}
}

// EllipseCorners is how many corners stand for an ellipse: the edge of a table's top, drawn and kept clear, is
// off by 1 mm on a table 1 m wide and by 3 mm on one of 3 m.
const EllipseCorners = 48

// Ellipse is the outline of the ellipse that fills the rectangle edge to edge, counter-clockwise.
func (r Rect) Ellipse() []Vec2 {
	centre, along, side := r.Centre(), r.Dir.Scale(r.Length/2), r.Dir.Left().Scale(r.Depth/2)
	out := make([]Vec2, EllipseCorners)
	for i := range out {
		at := FromAngle(360 * float64(i) / EllipseCorners)
		out[i] = centre.Add(along.Scale(at.X)).Add(side.Scale(at.Y))
	}
	return out
}

// Mean is the mean of points: inside a convex outline of them.
func Mean(points []Vec2) Vec2 {
	sum := Vec2{}
	for _, p := range points {
		sum = sum.Add(p)
	}
	return sum.Scale(1 / float64(len(points)))
}

// Centre is the rectangle's centre.
func (r Rect) Centre() Vec2 {
	return r.Origin.Add(r.Dir.Scale(r.Length / 2)).Add(r.Dir.Left().Scale(r.Depth / 2))
}

// Grow is the rectangle larger by margin on every side.
func (r Rect) Grow(margin float64) Rect {
	return Rect{Origin: r.Origin.Sub(r.Dir.Scale(margin)).Sub(r.Dir.Left().Scale(margin)), Dir: r.Dir,
		Length: r.Length + 2*margin, Depth: r.Depth + 2*margin}
}

// Inset is a convex outline, counter-clockwise, moved in by d at every edge (out for d below 0): each corner where its
// two edges, so moved, meet. Of a rectangle's corners it is Grow(-d)'s.
func Inset(outline []Vec2, d float64) []Vec2 {
	n, out := len(outline), make([]Vec2, len(outline))
	for i, corner := range outline {
		in, on := corner.Sub(outline[(i+n-1)%n]).Unit(), outline[(i+1)%n].Sub(corner).Unit()
		along := 0.0 // how far along the edge coming in the corner moves, its two edges straight on: not at all
		if turn := in.Cross(on); math.Abs(turn) > 1e-12 {
			along = -d * (1 - in.Dot(on)) / turn
		}
		out[i] = corner.Add(in.Left().Scale(d)).Add(in.Scale(along))
	}
	return out
}

// Polygon is a simple polygon, its vertices counter-clockwise.
type Polygon []Vec2

// Area is the polygon's area.
func (p Polygon) Area() float64 {
	sum := 0.0
	for i := range p {
		sum += p[i].Cross(p[(i+1)%len(p)])
	}
	return sum / 2
}

// Contains says whether a point is inside the polygon (on an edge counts as inside).
func (p Polygon) Contains(point Vec2) bool {
	for i := range p {
		if SegmentDist(point, p[i], p[(i+1)%len(p)]) < 1e-9 {
			return true
		}
	}
	inside := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a.Y > point.Y) != (b.Y > point.Y) && point.X < (b.X-a.X)*(point.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}

// ContainsRect says whether a rectangle lies inside the polygon, up to tolerance.
func (p Polygon) ContainsRect(r Rect, tolerance float64) bool {
	corners := r.Grow(-tolerance).Corners()
	return p.ContainsOutline(corners[:])
}

// ContainsOutline says whether a convex outline lies inside the polygon.
func (p Polygon) ContainsOutline(outline []Vec2) bool {
	for _, corner := range outline {
		if !p.Contains(corner) {
			return false
		}
	}
	for i := range p {
		if StrictlyInside(outline, p[i]) {
			return false
		}
		for k := range outline {
			if SegmentsCross(p[i], p[(i+1)%len(p)], outline[k], outline[(k+1)%len(outline)]) {
				return false
			}
		}
	}
	return true
}

// Meets says whether a convex outline shares any of the polygon's floor (touching does not count).
func (p Polygon) Meets(outline []Vec2) bool {
	for i, corner := range outline {
		next := outline[(i+1)%len(outline)]
		if p.StrictlyContains(corner) || p.StrictlyContains(corner.Lerp(next, 0.5)) {
			return true
		}
		for k := range p {
			if SegmentsCross(corner, next, p[k], p[(k+1)%len(p)]) {
				return true
			}
		}
	}
	return slices.ContainsFunc(p, func(corner Vec2) bool { return StrictlyInside(outline, corner) })
}

// StrictlyInside says whether a point is inside a convex outline (counter-clockwise), off its edges.
func StrictlyInside(outline []Vec2, point Vec2) bool {
	for i, a := range outline {
		if edge := outline[(i+1)%len(outline)].Sub(a); edge.Cross(point.Sub(a)) <= 1e-9*edge.Len() {
			return false
		}
	}
	return true
}

// StrictlyContains says whether a point is inside the polygon, off its edges: of a polygon that need not be convex.
func (p Polygon) StrictlyContains(point Vec2) bool {
	for i := range p {
		if SegmentDist(point, p[i], p[(i+1)%len(p)]) <= 1e-9 {
			return false
		}
	}
	return p.Contains(point)
}

// Circle is a circle round a point as an outline of so many corners, counter-clockwise from the X axis.
func Circle(centre Vec2, radius float64, corners int) []Vec2 {
	out := make([]Vec2, corners)
	for i := range out {
		out[i] = centre.Add(FromAngle(360 * float64(i) / float64(corners)).Scale(radius))
	}
	return out
}

// SegmentDist is the distance from a point to the segment a–b.
func SegmentDist(point, a, b Vec2) float64 {
	ab := b.Sub(a)
	t := 0.0
	if length := ab.Dot(ab); length > 0 {
		t = math.Max(0, math.Min(1, point.Sub(a).Dot(ab)/length))
	}
	return point.Dist(a.Add(ab.Scale(t)))
}

// SegmentsCross says whether the segments a–b and c–d cross at a point inside both.
func SegmentsCross(a, b, c, d Vec2) bool {
	d1, d2 := b.Sub(a).Cross(c.Sub(a)), b.Sub(a).Cross(d.Sub(a))
	d3, d4 := d.Sub(c).Cross(a.Sub(c)), d.Sub(c).Cross(b.Sub(c))
	return ((d1 > 1e-12 && d2 < -1e-12) || (d1 < -1e-12 && d2 > 1e-12)) && ((d3 > 1e-12 && d4 < -1e-12) || (d3 < -1e-12 && d4 > 1e-12))
}

// SegmentsMeet says whether the segments a–b and c–d have a point in common, their ends among them.
func SegmentsMeet(a, b, c, d Vec2) bool {
	return SegmentsCross(a, b, c, d) || math.Min(math.Min(SegmentDist(a, c, d), SegmentDist(b, c, d)), math.Min(SegmentDist(c, a, b), SegmentDist(d, a, b))) < 1e-9
}

// RectContainsPoint says whether a point is inside a rectangle or on its edge.
func RectContainsPoint(r Rect, point Vec2) bool {
	local := point.Sub(r.Origin)
	along, side := local.Dot(r.Dir), local.Dot(r.Dir.Left())
	const tolerance = 1e-9
	return along >= -tolerance && along <= r.Length+tolerance && side >= -tolerance && side <= r.Depth+tolerance
}

// RectsOverlap says whether two rectangles share area (touching does not count).
func RectsOverlap(a, b Rect) bool {
	one, other := a.Corners(), b.Corners()
	return Overlap(one[:], other[:])
}

// Overlap says whether two convex outlines share area (touching does not count): how far they reach across each of
// their edges shares a stretch.
func Overlap(a, b []Vec2) bool {
	for _, axis := range []Vec2{{X: 1}, {Y: 1}} { // most are nowhere near one another
		alow, ahigh := Extent(a, axis)
		blow, bhigh := Extent(b, axis)
		if !Shares(alow, ahigh, blow, bhigh) {
			return false
		}
	}
	for _, outline := range [][]Vec2{a, b} {
		for i, p := range outline {
			axis := outline[(i+1)%len(outline)].Sub(p).Unit().Left()
			alow, ahigh := Extent(a, axis)
			blow, bhigh := Extent(b, axis)
			if !Shares(alow, ahigh, blow, bhigh) {
				return false
			}
		}
	}
	return true
}

// Shares says whether two stretches (from lo to hi: of a line, of heights) have any length in common; touching is not.
func Shares(lo, hi, otherLo, otherHi float64) bool {
	return hi > otherLo+1e-6 && otherHi > lo+1e-6
}

// Extent is how far an outline reaches along a direction: its least and its most.
func Extent(outline []Vec2, axis Vec2) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for _, p := range outline {
		value := p.Dot(axis)
		low, high = math.Min(low, value), math.Max(high, value)
	}
	return low, high
}

// RectDist is the gap between two rectangles that do not overlap, 0 when they do.
func RectDist(a, b Rect) float64 {
	if RectsOverlap(a, b) {
		return 0
	}
	best := math.Inf(1)
	ac, bc := a.Corners(), b.Corners()
	for i := range 4 {
		for k := range 4 {
			best = math.Min(best, SegmentDist(ac[i], bc[k], bc[(k+1)%4]))
			best = math.Min(best, SegmentDist(bc[i], ac[k], ac[(k+1)%4]))
		}
	}
	return best
}

// RectToPolygon is the least distance from a rectangle inside a polygon to the polygon's edges.
func RectToPolygon(r Rect, p Polygon) float64 {
	best := math.Inf(1)
	corners := r.Corners()
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		for k := range 4 {
			best = math.Min(best, SegmentDist(corners[k], a, b))
		}
		for _, vertex := range []Vec2{a} {
			for k := range 4 {
				best = math.Min(best, SegmentDist(vertex, corners[k], corners[(k+1)%4]))
			}
		}
	}
	return best
}

// Clip is what of a convex outline lies on normal's side of the line through at.
func Clip(outline []Vec2, at, normal Vec2) []Vec2 {
	var out []Vec2
	for i, p := range outline {
		q := outline[(i+1)%len(outline)]
		dp, dq := p.Sub(at).Dot(normal), q.Sub(at).Dot(normal)
		if dp >= -1e-9 {
			out = append(out, p)
		}
		if dp > 1e-9 && dq < -1e-9 || dp < -1e-9 && dq > 1e-9 {
			out = append(out, p.Lerp(q, dp/(dp-dq)))
		}
	}
	return out
}

// Common is what two convex outlines (counter-clockwise) share, empty when nothing.
func Common(a, b []Vec2) []Vec2 {
	for i, p := range b {
		a = Clip(a, p, b[(i+1)%len(b)].Sub(p).Left())
	}
	return a
}

// Uncovered is what of a convex outline lies on none of some convex parts (counter-clockwise), in convex pieces.
func Uncovered(outline []Vec2, parts [][]Vec2) [][]Vec2 {
	left := [][]Vec2{outline}
	for _, part := range parts {
		var next [][]Vec2
		for _, piece := range left {
			if !Overlap(piece, part) {
				next = append(next, piece)
				continue
			}
			for i, p := range part {
				in := part[(i+1)%len(part)].Sub(p).Left()
				if out := Clip(piece, p, in.Scale(-1)); len(out) > 2 && math.Abs(Polygon(out).Area()) > 1e-9 {
					next = append(next, out)
				}
				piece = Clip(piece, p, in)
			}
		}
		left = next
	}
	return left
}

// Hull is the convex outline round points, counter-clockwise, with none of them on its edges (Andrew's monotone chain).
func Hull(points []Vec2) []Vec2 {
	p := slices.Clone(points)
	slices.SortFunc(p, func(a, b Vec2) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y)) })
	if len(p) < 3 {
		return p
	}
	var out []Vec2
	for range 2 { // the lower chain, then the upper one back
		start := len(out)
		for _, q := range p {
			for len(out) >= start+2 && out[len(out)-1].Sub(out[len(out)-2]).Cross(q.Sub(out[len(out)-2])) <= 0 {
				out = out[:len(out)-1]
			}
			out = append(out, q)
		}
		out = out[:len(out)-1]
		slices.Reverse(p)
	}
	return out
}

// Interval is a stretch [Lo, Hi] along a line.
type Interval struct{ Lo, Hi float64 }

// Len is the interval's length.
func (i Interval) Len() float64 { return i.Hi - i.Lo }

// Subtract is what is left of whole without the cuts, in order.
func Subtract(whole Interval, cuts []Interval) []Interval {
	left := []Interval{whole}
	for _, cut := range cuts {
		var next []Interval
		for _, piece := range left {
			if cut.Hi <= piece.Lo || cut.Lo >= piece.Hi {
				next = append(next, piece)
				continue
			}
			if cut.Lo > piece.Lo {
				next = append(next, Interval{piece.Lo, cut.Lo})
			}
			if cut.Hi < piece.Hi {
				next = append(next, Interval{cut.Hi, piece.Hi})
			}
		}
		left = next
	}
	return left
}
