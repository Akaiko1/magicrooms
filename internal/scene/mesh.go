// Package scene turns a plan into 3D: objects made of triangle meshes, one mesh per material, with UVs in
// metres. The 3D view, the GLB file and the point cloud all come from it.
package scene

import (
	"math"

	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Vec3 is a point in the room, metres; z up.
type Vec3 struct{ X, Y, Z float64 }

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(k float64) Vec3 { return Vec3{a.X * k, a.Y * k, a.Z * k} }
func (a Vec3) Dot(b Vec3) float64   { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}
func (a Vec3) Len() float64 { return math.Sqrt(a.Dot(a)) }
func (a Vec3) Unit() Vec3 {
	if length := a.Len(); length > 0 {
		return a.Scale(1 / length)
	}
	return a
}

func flat(v geom.Vec2, z float64) Vec3 { return Vec3{v.X, v.Y, z} }

// Mesh is the triangles of one material of an object.
type Mesh struct {
	Material  string
	Positions []float32
	Normals   []float32
	UVs       []float32 // metres along the surface
	Indices   []uint32
	// Quads says every four vertices in turn are a flat quad (all but a polygon's mesh): an elevation draws
	// them as faces.
	Quads bool
	// Unseen says no scanner sees these faces (a back against the wall, a side against a neighbour): the
	// views draw them, so that a cutaway shows closed cabinets, but the point cloud leaves them out.
	Unseen bool
}

// vertex adds a vertex and is its index.
func (m *Mesh) vertex(p, n Vec3, u, v float64) uint32 {
	index := uint32(len(m.Positions) / 3)
	m.Positions = append(m.Positions, float32(p.X), float32(p.Y), float32(p.Z))
	m.Normals = append(m.Normals, float32(n.X), float32(n.Y), float32(n.Z))
	m.UVs = append(m.UVs, float32(u), float32(v))
	return index
}

// quad adds the quad p0 p1 p2 p3 (counter-clockwise seen from where n points) with UVs in metres from
// p0 along p0→p1 (u) and p0→p3 (v).
func (m *Mesh) quad(p0, p1, p2, p3, n Vec3, u0, v0 float64) {
	uAxis, vAxis := p1.Sub(p0), p3.Sub(p0)
	uLen, vLen := uAxis.Len(), vAxis.Len()
	if uLen < 1e-9 || vLen < 1e-9 {
		return
	}
	m.face([4]Vec3{p0, p1, p2, p3}, n, [4][2]float64{{u0, v0}, {u0 + uLen, v0}, {u0 + uLen, v0 + vLen}, {u0, v0 + vLen}})
}

// face adds a flat quad of any four corners (counter-clockwise seen from where n points) with the UVs given.
func (m *Mesh) face(corners [4]Vec3, n Vec3, uv [4][2]float64) {
	var at [4]uint32
	for i, p := range corners {
		at[i] = m.vertex(p, n, uv[i][0], uv[i][1])
	}
	m.Indices = append(m.Indices, at[0], at[1], at[2], at[0], at[2], at[3])
}

// Frame places a module: from Origin, U along the run and V = U.Left() away from the wall (into the
// room), Z up. U, V, Z are right-handed, so every box face winds counter-clockwise seen from outside.
type Frame struct {
	Origin geom.Vec2
	U      geom.Vec2
}

// At is the point at s along the run, t from the wall, height z.
func (f Frame) At(s, t, z float64) Vec3 {
	return flat(f.Origin.Add(f.U.Scale(s)).Add(f.U.Left().Scale(t)), z)
}

// Plan is the plan point at s along the run and t from the wall.
func (f Frame) Plan(s, t float64) geom.Vec2 {
	return f.Origin.Add(f.U.Scale(s)).Add(f.U.Left().Scale(t))
}

func (f Frame) u() Vec3 { return flat(f.U, 0) }
func (f Frame) v() Vec3 { return flat(f.U.Left(), 0) }

// Faces of a box, to leave out where nothing can see them: against a wall, a neighbour, the floor.
const (
	FaceBack   = 1 << iota // t0, towards the wall
	FaceFront              // t1
	FaceLeft               // s0
	FaceRight              // s1
	FaceBottom             // z0
	FaceTop                // z1
)

// Box adds the box [s0,s1] x [t0,t1] x [z0,z1] of a frame, without the faces in skip. UVs run in metres
// so that neighbouring boxes continue each other's texture. One with no room between its sides is none: a part of
// something smaller than it is made for.
func (m *Mesh) Box(f Frame, s0, s1, t0, t1, z0, z1 float64, skip int) {
	if min(s1-s0, t1-t0, z1-z0) < 1e-6 {
		return
	}
	p := func(s, t, z float64) Vec3 { return f.At(s, t, z) }
	u, v, up := f.u(), f.v(), Vec3{0, 0, 1}
	face := func(bit int, a, b, c, d, n Vec3, u0, v0 float64) {
		if skip&bit == 0 {
			m.quad(a, b, c, d, n, u0, v0)
		}
	}
	face(FaceFront, p(s1, t1, z0), p(s0, t1, z0), p(s0, t1, z1), p(s1, t1, z1), v, -s1, z0)
	face(FaceBack, p(s0, t0, z0), p(s1, t0, z0), p(s1, t0, z1), p(s0, t0, z1), v.Scale(-1), s0, z0)
	face(FaceRight, p(s1, t0, z0), p(s1, t1, z0), p(s1, t1, z1), p(s1, t0, z1), u, t0, z0)
	face(FaceLeft, p(s0, t1, z0), p(s0, t0, z0), p(s0, t0, z1), p(s0, t1, z1), u.Scale(-1), -t1, z0)
	face(FaceTop, p(s0, t0, z1), p(s1, t0, z1), p(s1, t1, z1), p(s0, t1, z1), up, s0, t0)
	face(FaceBottom, p(s0, t1, z0), p(s1, t1, z0), p(s1, t0, z0), p(s0, t0, z0), up.Scale(-1), s0, -t1)
}

// Cylinder adds an upright cylinder of radius r from z0 to z1 at a point, with its caps (skip FaceTop,
// FaceBottom to leave them out).
func (m *Mesh) Cylinder(centre geom.Vec2, r, z0, z1 float64, segments int, skip int) {
	m.Column(Frame{Origin: centre, U: geom.Vec2{X: 1}}, r, r, z0, z1, segments, skip)
}

// Column adds an upright column of an oval section, ru along the frame and rv across it, as Cylinder does.
func (m *Mesh) Column(f Frame, ru, rv, z0, z1 float64, segments int, skip int) {
	ring := func(i int) (Vec3, Vec3) {
		angle := 2 * math.Pi * float64(i) / float64(segments)
		c, s := math.Cos(angle), math.Sin(angle)
		return f.At(ru*c, rv*s, 0), f.u().Scale(c / ru).Add(f.v().Scale(s / rv)).Unit()
	}
	circumference := math.Pi * (ru + rv)
	for i := range segments {
		a, na := ring(i)
		b, nb := ring(i + 1)
		ua, ub := circumference*float64(i)/float64(segments), circumference*float64(i+1)/float64(segments)
		i0 := m.vertex(Vec3{a.X, a.Y, z0}, na, ua, z0)
		i1 := m.vertex(Vec3{b.X, b.Y, z0}, nb, ub, z0)
		i2 := m.vertex(Vec3{b.X, b.Y, z1}, nb, ub, z1)
		i3 := m.vertex(Vec3{a.X, a.Y, z1}, na, ua, z1)
		m.Indices = append(m.Indices, i0, i1, i2, i0, i2, i3)
	}
	if skip&FaceTop == 0 {
		m.ring(f, 0, 0, ru, rv, z1, segments, true)
	}
	if skip&FaceBottom == 0 {
		m.ring(f, 0, 0, ru, rv, z0, segments, false)
	}
}

// well adds the inside of an oval tub: its wall facing its middle, and its bottom.
func (m *Mesh) well(f Frame, ru, rv, z0, z1 float64, segments int) {
	at := func(i int) (geom.Vec2, Vec3) {
		c, s := math.Cos(2*math.Pi*float64(i)/float64(segments)), math.Sin(2*math.Pi*float64(i)/float64(segments))
		return f.Plan(ru*c, rv*s), f.u().Scale(-c / ru).Add(f.v().Scale(-s / rv)).Unit()
	}
	for i := range segments {
		a, na := at(i)
		b, nb := at(i + 1)
		m.quad(flat(b, z0), flat(a, z0), flat(a, z1), flat(b, z1), na.Add(nb).Unit(), 0, z0)
	}
	m.ring(f, 0, 0, ru, rv, z0, segments, true)
}

// Ball adds a ball drawn out to its radii along a frame and across it, from z0 to z1.
func (m *Mesh) Ball(f Frame, ru, rv, z0, z1 float64, segments int) {
	middle, rz := (z0+z1)/2, (z1-z0)/2
	at := func(i, j int) (Vec3, Vec3) {
		round, up := 2*math.Pi*float64(i)/float64(segments), math.Pi*(float64(j)/float64(segments/2)-0.5)
		c, s, h := math.Cos(up)*math.Cos(round), math.Cos(up)*math.Sin(round), math.Sin(up)
		return f.At(ru*c, rv*s, middle+rz*h), f.u().Scale(c / ru).Add(f.v().Scale(s / rv)).Add(Vec3{Z: h / rz}).Unit()
	}
	for j := range segments / 2 {
		for i := range segments {
			var corner [4]uint32
			for k, of := range [4][2]int{{i, j}, {i + 1, j}, {i + 1, j + 1}, {i, j + 1}} {
				p, n := at(of[0], of[1])
				corner[k] = m.vertex(p, n, 0, 0)
			}
			m.Indices = append(m.Indices, corner[0], corner[1], corner[2], corner[0], corner[2], corner[3])
		}
	}
}

// Rod adds a round bar of radius r along the frame from s0 to s1, its middle t from the wall at height z, with its ends.
func (m *Mesh) Rod(f Frame, s0, s1, t, z, r float64, segments int) {
	at := func(s float64, i int) (Vec3, Vec3) {
		angle := 2 * math.Pi * float64(i) / float64(segments)
		out := f.v().Scale(math.Cos(angle)).Add(Vec3{Z: math.Sin(angle)})
		return f.At(s, t, z).Add(out.Scale(r)), out
	}
	for i := range segments {
		a0, na := at(s0, i)
		b0, nb := at(s0, i+1)
		a1, _ := at(s1, i)
		b1, _ := at(s1, i+1)
		va, vb := 2*math.Pi*r*float64(i)/float64(segments), 2*math.Pi*r*float64(i+1)/float64(segments)
		i0, i1, i2, i3 := m.vertex(a0, na, s0, va), m.vertex(b0, nb, s0, vb), m.vertex(b1, nb, s1, vb), m.vertex(a1, na, s1, va)
		m.Indices = append(m.Indices, i0, i1, i2, i0, i2, i3)
		end := [4][2]float64{}
		c0, c1 := f.At(s0, t, z), f.At(s1, t, z)
		m.face([4]Vec3{c1, a1, b1, c1}, f.u(), end)
		m.face([4]Vec3{c0, b0, a0, c0}, f.u().Scale(-1), end)
	}
}

// Disc adds a flat ring from r0 to r1 (r0 0: a disc) at height z, facing up or down.
func (m *Mesh) Disc(centre geom.Vec2, r0, r1, z float64, segments int, up bool) {
	m.ring(Frame{Origin: centre, U: geom.Vec2{X: 1}}, r0, r0, r1, r1, z, segments, up)
}

// ring adds a flat oval ring from the radii u0, v0 to u1, v1 of a frame.
func (m *Mesh) ring(f Frame, u0, v0, u1, v1, z float64, segments int, up bool) {
	n := Vec3{0, 0, 1}
	if !up {
		n = Vec3{0, 0, -1}
	}
	for i := range segments {
		a0, a1 := 2*math.Pi*float64(i)/float64(segments), 2*math.Pi*float64(i+1)/float64(segments)
		at := func(ru, rv, angle float64) Vec3 { return f.At(ru*math.Cos(angle), rv*math.Sin(angle), z) }
		p0, p1, p2, p3 := at(u0, v0, a0), at(u1, v1, a0), at(u1, v1, a1), at(u0, v0, a1)
		i0 := m.vertex(p0, n, p0.X, p0.Y)
		i1 := m.vertex(p1, n, p1.X, p1.Y)
		i2 := m.vertex(p2, n, p2.X, p2.Y)
		i3 := m.vertex(p3, n, p3.X, p3.Y)
		if up {
			m.Indices = append(m.Indices, i0, i1, i2, i0, i2, i3)
		} else {
			m.Indices = append(m.Indices, i0, i2, i1, i0, i3, i2)
		}
	}
}

// Polygon adds a flat polygon at height z (its vertices counter-clockwise on the plan), facing up or
// down, UVs its plan coordinates. Ear clipping: the room outlines are simple polygons.
func (m *Mesh) Polygon(outline geom.Polygon, z float64, up bool) {
	n := Vec3{0, 0, 1}
	if !up {
		n = Vec3{0, 0, -1}
	}
	m.Quads = false
	base := uint32(len(m.Positions) / 3)
	for _, p := range outline {
		m.vertex(flat(p, z), n, p.X, p.Y)
	}
	for _, tri := range triangulate(outline) {
		a, b, c := base+uint32(tri[0]), base+uint32(tri[1]), base+uint32(tri[2])
		if up {
			m.Indices = append(m.Indices, a, b, c)
		} else {
			m.Indices = append(m.Indices, a, c, b)
		}
	}
}

// triangulate cuts a counter-clockwise simple polygon into triangles by ear clipping.
func triangulate(p geom.Polygon) [][3]int {
	index := make([]int, len(p))
	for i := range index {
		index[i] = i
	}
	var out [][3]int
	for guard := 0; len(index) > 3 && guard < 10*len(p); guard++ {
		for i := range index {
			a, b, c := index[(i+len(index)-1)%len(index)], index[i], index[(i+1)%len(index)]
			if p[b].Sub(p[a]).Cross(p[c].Sub(p[b])) <= 1e-12 {
				continue // reflex or flat
			}
			ear := true
			for _, other := range index {
				if other == a || other == b || other == c {
					continue
				}
				if inTriangle(p[other], p[a], p[b], p[c]) {
					ear = false
					break
				}
			}
			if ear {
				out = append(out, [3]int{a, b, c})
				index = append(index[:i], index[i+1:]...)
				break
			}
		}
	}
	if len(index) == 3 {
		out = append(out, [3]int{index[0], index[1], index[2]})
	}
	return out
}

func inTriangle(point, a, b, c geom.Vec2) bool {
	d1 := b.Sub(a).Cross(point.Sub(a))
	d2 := c.Sub(b).Cross(point.Sub(b))
	d3 := a.Sub(c).Cross(point.Sub(c))
	return d1 >= -1e-12 && d2 >= -1e-12 && d3 >= -1e-12
}
