// Package geom has the plane geometry of the plan: points, segments, polygons and oriented rectangles.
package geom

import "math"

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

// Centre is the rectangle's centre.
func (r Rect) Centre() Vec2 {
	return r.Origin.Add(r.Dir.Scale(r.Length / 2)).Add(r.Dir.Left().Scale(r.Depth / 2))
}

// Grow is the rectangle larger by margin on every side.
func (r Rect) Grow(margin float64) Rect {
	return Rect{Origin: r.Origin.Sub(r.Dir.Scale(margin)).Sub(r.Dir.Left().Scale(margin)), Dir: r.Dir,
		Length: r.Length + 2*margin, Depth: r.Depth + 2*margin}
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
	shrunk := r.Grow(-tolerance)
	corners := shrunk.Corners()
	for _, corner := range corners {
		if !p.Contains(corner) {
			return false
		}
	}
	for i := range p {
		if RectContains(shrunk, p[i]) {
			return false
		}
		for k := range corners {
			if SegmentsCross(p[i], p[(i+1)%len(p)], corners[k], corners[(k+1)%4]) {
				return false
			}
		}
	}
	return true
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

// RectContains says whether a point is strictly inside a rectangle.
func RectContains(r Rect, point Vec2) bool {
	local := point.Sub(r.Origin)
	along, side := local.Dot(r.Dir), local.Dot(r.Dir.Left())
	const inset = 1e-9
	return along > inset && along < r.Length-inset && side > inset && side < r.Depth-inset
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
	for _, axis := range []Vec2{a.Dir, a.Dir.Left(), b.Dir, b.Dir.Left()} {
		amin, amax := project(a, axis)
		bmin, bmax := project(b, axis)
		if amax <= bmin+1e-6 || bmax <= amin+1e-6 {
			return false
		}
	}
	return true
}

func project(r Rect, axis Vec2) (float64, float64) {
	low, high := math.Inf(1), math.Inf(-1)
	for _, corner := range r.Corners() {
		value := corner.Dot(axis)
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
