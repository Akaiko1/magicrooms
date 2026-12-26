package scene

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

// Object is a part of the kitchen of one point class: a wall, a cabinet's carcass and fronts, a worktop
// piece, an appliance. Run and Index tie it to the module it belongs to, Opening to the opening, Item and
// Chair to the furniture (-1 for none).
type Object struct {
	ID      string  `json:"id"`
	Class   string  `json:"class"`
	Label   string  `json:"label"`
	Run     int     `json:"run"`
	Index   int     `json:"index"`
	Opening int     `json:"opening"`
	Item    int     `json:"item"`
	Chair   int     `json:"chair"`
	Surface string  `json:"surface,omitempty"` // the finished surface a click on it changes, where the part clicked is of none (Material.Surface)
	Wall    int     `json:"wall"`              // the wall it is part of (the cutaway hides it), -1 for none
	Sample  bool    `json:"-"`                 // the point cloud samples it: false for the walls' outside
	Meshes  []*Mesh `json:"-"`
}

// mesh is the object's mesh of a material.
func (o *Object) mesh(material string) *Mesh { return o.meshOf(material, false) }

// unseen is the object's mesh of a material for faces no scanner sees.
func (o *Object) unseen(material string) *Mesh { return o.meshOf(material, true) }

func (o *Object) meshOf(material string, unseen bool) *Mesh {
	for _, m := range o.Meshes {
		if m.Material == material && m.Unseen == unseen {
			return m
		}
	}
	m := &Mesh{Material: material, Quads: true, Unseen: unseen}
	o.Meshes = append(o.Meshes, m)
	return m
}

// box adds a box of a material without the faces in skip; the faces in hidden (against the wall or a
// neighbour) go to the unseen mesh, so that a cutaway or a module dragged away shows the box closed.
func (o *Object) box(material string, f Frame, s0, s1, t0, t1, z0, z1 float64, skip, hidden int) {
	o.mesh(material).Box(f, s0, s1, t0, t1, z0, z1, skip|hidden)
	if faces := hidden &^ skip; faces != 0 {
		o.unseen(material).Box(f, s0, s1, t0, t1, z0, z1, ^faces&allFaces)
	}
}

// never hides no side of a prism.
func never(geom.Vec2, geom.Vec2) bool { return false }

// prism adds an upright prism of a material over a convex outline (counter-clockwise on the plan) from z0 to z1: its
// sides facing out, those along hidden (against a wall) unseen, and its top and its bottom where asked for.
func (o *Object) prism(material string, outline []geom.Vec2, z0, z1 float64, hidden func(a, b geom.Vec2) bool, top, bottom bool) {
	along := 0.0
	for i, a := range outline {
		b := outline[(i+1)%len(outline)]
		m := o.mesh(material)
		if hidden(a, b) {
			m = o.unseen(material)
		}
		edge := b.Sub(a)
		m.quad(flat(a, z0), flat(b, z0), flat(b, z1), flat(a, z1), flat(geom.Vec2{X: edge.Y, Y: -edge.X}.Unit(), 0), along, z0)
		along += edge.Len()
	}
	for _, cap := range []struct {
		on bool
		z  float64
	}{{top, z1}, {bottom, z0}} {
		if cap.on {
			o.caps(material).Polygon(outline, cap.z, cap.z == z1)
		}
	}
}

// caps is the object's mesh of a material for flat polygons, which are no quads.
func (o *Object) caps(material string) *Mesh {
	for _, m := range o.Meshes {
		if m.Material == material && !m.Quads && !m.Unseen {
			return m
		}
	}
	m := &Mesh{Material: material}
	o.Meshes = append(o.Meshes, m)
	return m
}

// allFaces is every face of a box.
const allFaces = FaceBack | FaceFront | FaceLeft | FaceRight | FaceBottom | FaceTop

// Material is what a mesh is drawn with.
type Material struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Colour    string     `json:"colour"`
	Texture   string     `json:"texture,omitempty"` // a texture of the catalog
	File      string     `json:"file,omitempty"`    // its image, in the catalog folder
	Tint      string     `json:"tint,omitempty"`    // the colour the image is recoloured to
	Size      [2]float64 `json:"size,omitempty"`    // metres one tile of the image covers
	Metallic  float64    `json:"metallic"`
	Roughness float64    `json:"roughness"`
	Opacity   float64    `json:"opacity"`
	Surface   string     `json:"surface,omitempty"` // the finished surface it is
	Own       bool       `json:"own,omitempty"`     // one unit's or piece of furniture's own finish of it (Owner)
}

// Scene is the kitchen in 3D.
type Scene struct {
	Objects   []*Object            `json:"objects"`
	Materials map[string]*Material `json:"materials"`
	Height    float64              `json:"height"`
}

type builder struct {
	cat   *catalog.Catalog
	spec  *plan.Spec
	a     *plan.Analysis
	scene *Scene
	k     catalog.Kitchen
}

// Build makes the scene of an analysed plan.
func Build(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis) *Scene {
	b := &builder{cat: cat, spec: spec, a: a, k: cat.Kitchen,
		scene: &Scene{Materials: Materials(cat, spec), Height: spec.Room.Height}}
	b.room()
	b.openings()
	b.modules()
	b.uppers()
	b.backsplash()
	b.dining()
	b.benches()
	b.bars()
	b.pieces()
	b.smalls()
	b.own()
	return b.scene
}

// own gives what a unit or a piece of furniture shows of a surface it has a finish of its own for that finish's
// material (Materials): the meshes of its objects, its worktop's too.
func (b *builder) own() {
	for _, o := range b.scene.Objects {
		owner, finishes := plan.Owner(b.cat, b.spec, o.Run, o.Index, o.Item)
		for _, m := range o.Meshes {
			if _, ok := finishes[m.Material]; ok {
				m.Material = ownMaterial(m.Material, owner)
			}
		}
	}
}

// its is the surface a click changes on a part of a unit that is of none (Object.Surface): its fronts, where it shows
// them (plan.UnitShows); none for one that does not, as a washing machine's glass is of no front.
func (b *builder) its(p plan.Placed, surface string) string {
	if slices.Contains(plan.UnitShows(b.cat, p.Module), surface) {
		return surface
	}
	return ""
}

// ownMaterial is the material of the finish of a surface its owner has of its own.
func ownMaterial(surface, owner string) string { return surface + "@" + owner }

// Materials are the catalog's fixed materials, the plan's finishes, and those units and furniture have of their own.
func Materials(cat *catalog.Catalog, spec *plan.Spec) map[string]*Material {
	out := map[string]*Material{}
	for id, m := range cat.Materials {
		out[id] = &Material{ID: id, Name: m.Name, Colour: m.Colour, Metallic: m.Metallic, Roughness: m.Roughness, Opacity: m.Alpha()}
	}
	space, _ := cat.Space(spec.Space)
	for _, surface := range space.Surfaces {
		out[surface] = finishMaterial(cat, surface, surface, spec.Finishes[surface])
	}
	own := func(owner string, finishes map[string]catalog.Finish) {
		for surface, finish := range finishes {
			if slices.Contains(catalog.SurfaceKeys, surface) {
				m := finishMaterial(cat, ownMaterial(surface, owner), surface, finish)
				m.Own = true
				out[m.ID] = m
			}
		}
	}
	for r, run := range spec.Runs {
		for i := range run.Modules {
			own(plan.Owner(cat, spec, r, i, -1))
		}
	}
	for i := range spec.Items {
		own(plan.Owner(cat, spec, -1, -1, i))
	}
	return out
}

// finishMaterial is the material id of a finish of a surface.
func finishMaterial(cat *catalog.Catalog, id, surface string, finish catalog.Finish) *Material {
	m := &Material{ID: id, Name: cat.Finishes.Values[surface].Name, Colour: finish.Colour, Roughness: 0.6, Opacity: 1, Surface: surface}
	if texture, ok := cat.Texture(finish.Texture); ok {
		m.Texture, m.File, m.Size, m.Tint = texture.ID, texture.File, texture.SizeM, finish.Colour
		if m.Tint == "" {
			m.Colour = texture.Colour
		}
	}
	if surface == "worktop" || surface == "backsplash" || surface == "panels" {
		m.Roughness = 0.35
	}
	return m
}

func (b *builder) object(id, class, label string, run, index int, surface string) *Object {
	o := &Object{ID: id, Class: class, Label: label, Run: run, Index: index, Surface: surface, Opening: -1, Item: -1, Chair: -1, Wall: -1, Sample: true}
	b.scene.Objects = append(b.scene.Objects, o)
	return o
}

// room: the floor, the ceiling and the walls with their openings and niches cut out, the niches with what is in them.
func (b *builder) room() {
	height, thick := b.spec.Room.Height, b.cat.WallThickness
	b.object("floor", "floor", "Floor", -1, -1, "floor").mesh("floor").Polygon(b.a.Outline, 0, true)
	b.object("ceiling", "ceiling", "Ceiling", -1, -1, "").mesh("ceiling").Polygon(b.a.Outline, height, false)
	for i, wall := range b.a.Walls {
		inner := b.object(fmt.Sprintf("wall:%d", i), "wall", "Wall "+plan.WallName(i), -1, -1, "walls")
		shell := b.object(fmt.Sprintf("shell:%d", i), "wall", "Wall "+plan.WallName(i), -1, -1, "walls")
		inner.Wall, shell.Wall, shell.Sample = i, i, false
		f := Frame{Origin: wall.A, U: wall.Dir}
		b.cut(inner.mesh("walls"), shell.mesh("walls"), f, 0, wall.Length, 0, height, plan.Holes(b.cat, b.spec.Room, i, -1))
		shell.mesh("walls").Box(f, 0, wall.Length, -thick, 0, height, height+0.001, ^FaceTop&0x3f)
	}
	for _, n := range plan.Niches(b.cat, b.spec.Room) {
		b.niche(n)
	}
}

// cut builds a wall from s0 to s1 along f and from z0 to z1 up, as thick as walls are behind f's line, round the holes
// in it, one over another as well (a window over a niche): its face and its shell outside, in columns between the
// holes' sides, each from hole to hole up it, and the reveals of each hole but an arch's (its lining) and a niche's (its
// sides).
func (b *builder) cut(face, out *Mesh, f Frame, s0, s1, z0, z1 float64, holes []plan.Opening) {
	thick := b.cat.WallThickness
	const onlyFront = FaceBack | FaceLeft | FaceRight | FaceTop | FaceBottom
	piece := func(s0, s1, z0, z1 float64) {
		if s1-s0 < 1e-6 || z1-z0 < 1e-6 {
			return
		}
		face.Box(f, s0, s1, -thick, 0, z0, z1, onlyFront)
		out.Box(f, s0, s1, -thick, 0, z0, z1, FaceFront|FaceLeft|FaceRight|FaceBottom|FaceTop)
	}
	up := slices.Clone(holes)
	slices.SortFunc(up, func(x, y plan.Opening) int { return cmp.Compare(x.Sill, y.Sill) })
	sides := []float64{s0, s1}
	for _, hole := range holes {
		sides = append(sides, math.Max(s0, math.Min(s1, hole.Offset)), math.Max(s0, math.Min(s1, hole.Offset+hole.Width)))
	}
	slices.Sort(sides)
	for k := range sides[1:] {
		lo, hi, z := sides[k], sides[k+1], z0
		for _, hole := range up {
			if hole.Offset <= lo+1e-9 && hi <= hole.Offset+hole.Width+1e-9 {
				piece(lo, hi, z, hole.Sill)
				z = math.Max(z, hole.Sill+hole.Height)
			}
		}
		piece(lo, hi, z, z1)
	}
	for _, hole := range holes {
		end, top := hole.Offset+hole.Width, hole.Sill+hole.Height
		switch {
		case hole.Kind == "arch":
			b.spandrels(face, out, f, hole)
			continue // its reveals are the arch's own lining
		case b.cat.Openings[hole.Kind].Clear == catalog.ClearRecess:
			continue // its sides are the niche's own
		}
		const reveal = 0.001
		face.Box(f, hole.Offset-reveal, hole.Offset, -thick, 0, hole.Sill, top, ^FaceRight&0x3f)
		face.Box(f, end, end+reveal, -thick, 0, hole.Sill, top, ^FaceLeft&0x3f)
		face.Box(f, hole.Offset, end, -thick, 0, top, top+reveal, ^FaceBottom&0x3f)
		if hole.Sill > 0 {
			face.Box(f, hole.Offset, end, -thick, 0, hole.Sill-reveal, hole.Sill, ^FaceTop&0x3f)
		}
	}
}

// niche: a niche's sides, its top and its bottom, the floor going on into one from the floor and the ceiling into one up
// to it, the wall at its back with the windows in it cut out, and outside the shell round it as thick as walls are. It is
// of the wall, picked as the niche.
func (b *builder) niche(n plan.Niche) {
	height, thick, d := b.spec.Room.Height, b.cat.WallThickness, n.Depth
	wall, opening := b.a.Walls[n.Wall], b.spec.Room.Openings[n.Opening]
	id, name := fmt.Sprintf("opening:%d", n.Opening), b.cat.Openings[opening.Kind].Name
	inner, shell := b.object(id, "wall", name, -1, -1, "walls"), b.object(id+":shell", "wall", name, -1, -1, "walls")
	inner.Wall, inner.Opening, shell.Wall, shell.Opening, shell.Sample = n.Wall, n.Opening, n.Wall, n.Opening, false
	face, out := inner.mesh("walls"), shell.mesh("walls")
	f, back := Frame{Origin: wall.A, U: wall.Dir}, Frame{Origin: wall.A.Sub(wall.Normal.Scale(d)), U: wall.Dir}
	b.cut(face, out, back, n.S0, n.S1, n.Z0, n.Z1, plan.Holes(b.cat, b.spec.Room, n.Wall, n.Opening))
	const reveal = 0.001
	face.Box(f, n.S0-reveal, n.S0, -d, 0, n.Z0, n.Z1, ^FaceRight&0x3f)
	face.Box(f, n.S1, n.S1+reveal, -d, 0, n.Z0, n.Z1, ^FaceLeft&0x3f)
	if n.Z1 < height-1e-6 {
		face.Box(f, n.S0, n.S1, -d, 0, n.Z1, n.Z1+reveal, ^FaceBottom&0x3f)
	} else {
		over := b.object(id+":ceiling", "ceiling", "Ceiling", -1, -1, "")
		over.Opening = n.Opening
		over.mesh("ceiling").quad(f.At(n.S0, 0, height), f.At(n.S1, 0, height), f.At(n.S1, -d, height), f.At(n.S0, -d, height), Vec3{Z: -1}, n.S0, -d)
	}
	if n.Z0 > 1e-6 {
		face.Box(f, n.S0, n.S1, -d, 0, n.Z0-reveal, n.Z0, ^FaceTop&0x3f)
	} else {
		under := b.object(id+":floor", "floor", "Floor", -1, -1, "floor")
		under.Opening = n.Opening
		under.mesh("floor").quad(f.At(n.S0, -d, 0), f.At(n.S1, -d, 0), f.At(n.S1, 0, 0), f.At(n.S0, 0, 0), Vec3{Z: 1}, n.S0, -d)
	}
	z0, z1 := math.Max(0, n.Z0-thick), math.Min(height, n.Z1+thick)
	out.Box(f, n.S0-thick, n.S0, -d-thick, -thick, z0, z1, FaceFront|FaceRight)
	out.Box(f, n.S1, n.S1+thick, -d-thick, -thick, z0, z1, FaceFront|FaceLeft)
	out.Box(f, n.S0, n.S1, -d-thick, -thick, n.Z1, z1, FaceFront|FaceLeft|FaceRight|FaceBottom)
	out.Box(f, n.S0, n.S1, -d-thick, -thick, z0, n.Z0, FaceFront|FaceLeft|FaceRight|FaceTop)
}

// spandrels fill a wall, inside and out, between an arch's curve and the top of its opening.
func (b *builder) spandrels(face, out *Mesh, f Frame, arch plan.Opening) {
	thick, top := b.cat.WallThickness, arch.Sill+arch.Height
	profile := plan.ArchProfile(arch)
	for i := range profile[1:] {
		p, q := profile[i], profile[i+1]
		if top-p[1] < 1e-6 && top-q[1] < 1e-6 {
			continue
		}
		face.face([4]Vec3{f.At(q[0], 0, q[1]), f.At(p[0], 0, p[1]), f.At(p[0], 0, top), f.At(q[0], 0, top)}, f.v(),
			[4][2]float64{{-q[0], q[1]}, {-p[0], p[1]}, {-p[0], top}, {-q[0], top}})
		out.face([4]Vec3{f.At(p[0], -thick, p[1]), f.At(q[0], -thick, q[1]), f.At(q[0], -thick, top), f.At(p[0], -thick, top)}, f.v().Scale(-1),
			[4][2]float64{{p[0], p[1]}, {q[0], q[1]}, {q[0], top}, {p[0], top}})
	}
}

// casing is the width of the boards round a door.
const casing = 0.07

// onWall keeps a point of the boards round an opening on its wall: along it and up.
func onWall(wall plan.Wall, ceiling, s, z float64) [2]float64 {
	return [2]float64{math.Max(0, math.Min(wall.Length, s)), math.Min(ceiling, z)}
}

// ArchEdge is the edge of an arch's opening, along the wall and up, from the floor at its start to the floor at its
// end.
func ArchEdge(arch plan.Opening) [][2]float64 {
	out := append([][2]float64{{arch.Offset, arch.Sill}}, plan.ArchProfile(arch)...)
	return append(out, [2]float64{arch.Offset + arch.Width, arch.Sill})
}

// arch: the lining of an arch through the wall, up its sides and along its curve, with the floor going on under it.
// It is a hole in the wall, with no boards round it: units stand up to its sides (rooms.yaml, aside).
func (b *builder) arch(o *Object, f Frame, arch plan.Opening) {
	thick, frame := b.cat.WallThickness, o.mesh("frame")
	s0, s1 := arch.Offset, arch.Offset+arch.Width
	edge := ArchEdge(arch)
	along := 0.0
	for i := range edge[1:] {
		p, q := edge[i], edge[i+1]
		length := math.Hypot(q[0]-p[0], q[1]-p[1])
		if length < 1e-9 {
			continue
		}
		// inward is across the edge into the opening.
		inward := f.u().Scale((q[1] - p[1]) / length).Add(Vec3{Z: -(q[0] - p[0]) / length})
		frame.quad(f.At(p[0], -thick, p[1]), f.At(p[0], 0, p[1]), f.At(q[0], 0, q[1]), f.At(q[0], -thick, q[1]), inward, 0, along)
		along += length
	}
	o.mesh("floor").quad(f.At(s0, -thick, 0), f.At(s1, -thick, 0), f.At(s1, 0, 0), f.At(s0, 0, 0), Vec3{Z: 1}, s0, -thick)
}

// openings: doors, arches, windows, radiators, the water riser, sockets and switches (a niche is of its wall: room).
func (b *builder) openings() {
	thick := b.cat.WallThickness
	for i, opening := range b.spec.Room.Openings {
		if b.cat.Openings[opening.Kind].Clear == catalog.ClearRecess {
			continue
		}
		wall, back := b.a.Walls[opening.Wall], plan.Recessed(b.cat, b.spec.Room, i)
		f := Frame{Origin: wall.A.Sub(wall.Normal.Scale(back)), U: wall.Dir} // at the back of a niche it stands in
		s0, s1 := opening.Offset, opening.Offset+opening.Width
		z0, z1 := opening.Sill, opening.Sill+opening.Height
		o := b.object(fmt.Sprintf("opening:%d", i), opening.Kind, b.a.Names[i], -1, -1, "")
		o.Wall, o.Opening = opening.Wall, i
		switch opening.Kind {
		case "window":
			frame, glass := o.mesh("frame"), o.mesh("window_glass")
			const deep = 0.07
			bar := math.Min(0.06, math.Min(opening.Width, opening.Height)/2)
			t0 := -thick / 2
			frame.Box(f, s0, s1, t0, t0+deep, z0, z0+bar, 0)
			frame.Box(f, s0, s1, t0, t0+deep, z1-bar, z1, 0)
			frame.Box(f, s0, s0+bar, t0, t0+deep, z0+bar, z1-bar, 0)
			frame.Box(f, s1-bar, s1, t0, t0+deep, z0+bar, z1-bar, 0)
			if opening.Width > 1.0 {
				mid, _ := opening.Middle()
				frame.Box(f, mid-bar/2, mid+bar/2, t0, t0+deep, z0+bar, z1-bar, 0)
			}
			glass.Box(f, s0+bar, s1-bar, t0+deep/2-0.004, t0+deep/2+0.004, z0+bar, z1-bar, FaceLeft|FaceRight|FaceTop|FaceBottom)
			frame.Box(f, s0, s1, t0, plan.Proud, z0-0.025, z0, FaceBack) // the sill, no wider than the glass it keeps clear with
		case "door":
			frame, leaf, steel := o.mesh("frame"), o.mesh("door_leaf"), o.mesh("steel")
			from, to := onWall(wall, b.spec.Room.Height, s0-casing, z1+casing), onWall(wall, b.spec.Room.Height, s1+casing, z1+casing)
			for _, board := range [][4]float64{{from[0], s0, z0, z1}, {s1, to[0], z0, z1}, {from[0], to[0], z1, to[1]}} {
				frame.Box(f, board[0], board[1], 0, plan.Proud, board[2], board[3], FaceBack)
			}
			// The leaf closes in the middle of the wall, one opening out of the room at its far side; the
			// handle is at the edge away from the hinges.
			hinges, _, shut := opening.Leaf(thick)
			t, handle := -thick/2, shut.X-0.12
			if opening.SwingsOut() {
				t = hinges.Y
			}
			if shut.X < hinges.X {
				handle = shut.X + 0.02
			}
			leaf.Box(f, s0+0.005, s1-0.005, t, t+0.04, z0+0.01, z1-0.005, 0)
			grip := z0 + 1.0
			steel.Box(f, handle, handle+0.1, t+0.04, t+0.1, grip, math.Min(grip+0.025, z1), 0)
		case "arch":
			b.arch(o, f, opening)
		case "radiator":
			metal, at := o.mesh("radiator"), plan.Radiator(b.cat, wall, opening, back)
			rf := Frame{Origin: at.Origin, U: at.Dir}
			const fin = 0.025
			metal.Box(rf, 0, at.Length, 0, at.Depth*0.6, z0, z1, FaceBack)
			for s := fin; s+fin <= at.Length; s += 0.08 {
				metal.Box(rf, s, s+fin, at.Depth*0.6, at.Depth, z0+0.02, z1-0.02, FaceBack)
			}
		case "riser":
			centre, r := plan.Riser(b.cat, wall, opening, back)
			o.mesh("pipe").Cylinder(centre, r, 0, b.spec.Room.Height, 24, FaceTop|FaceBottom)
		case "socket", "switch":
			b.plate(o, f, opening)
		}
	}
}

// plate draws a socket or a switch: its frame on the wall, as proud of it as its kind says, and in it, for each of its
// gangs (plan.InFrame), a socket's insert, dark, or a switch's key. Where both are in one frame each has its own piece of
// it, for the point cloud to tell them apart: those of the opening's kind are o's, the others another object's of theirs.
func (b *builder) plate(o *Object, f Frame, opening plan.Opening) {
	const raised = 0.003
	proud, gangs := b.cat.Openings[opening.Kind].Depth, plan.InFrame(b.cat, opening)
	mixed := slices.ContainsFunc(gangs, func(g plan.Gang) bool { return g.Kind != opening.Kind })
	if !mixed {
		o.mesh("frame").Box(f, opening.Offset, opening.Offset+opening.Width, 0, proud, opening.Sill, opening.Sill+opening.Height, FaceBack)
	}
	of := map[string]*Object{opening.Kind: o}
	for _, g := range gangs {
		own := of[g.Kind]
		if own == nil {
			own = b.object(o.ID+":"+g.Kind, g.Kind, o.Label, -1, -1, "")
			own.Wall, own.Opening = o.Wall, o.Opening
			of[g.Kind] = own
		}
		if mixed {
			hidden := FaceBack // and where the next piece of the frame is
			for _, side := range []struct {
				inner bool
				face  int
			}{{g.S0 > opening.Offset+1e-9, FaceLeft}, {g.S1 < opening.Offset+opening.Width-1e-9, FaceRight},
				{g.Z0 > opening.Sill+1e-9, FaceBottom}, {g.Z1 < opening.Sill+opening.Height-1e-9, FaceTop}} {
				if side.inner {
					hidden |= side.face
				}
			}
			own.mesh("frame").Box(f, g.S0, g.S1, 0, proud, g.Z0, g.Z1, hidden)
		}
		part, share := own.mesh("frame"), 0.7 // a key, raised off its frame
		if g.Kind == "socket" {
			part, share = own.mesh("plinth"), 0.55
		}
		size := share * min(g.S1-g.S0, g.Z1-g.Z0) / 2
		part.Box(f, g.S-size, g.S+size, proud, proud+raised, g.Z-size, g.Z+size, FaceBack)
	}
}

// hidden are the faces of a module no scanner sees: its back against the wall, its ends against the walls
// round the corners, and its sides against neighbours of its own kind that hide all of them.
func (b *builder) hidden(all []plan.Placed, p plan.Placed) int {
	faces := b.ends(p)
	if p.Line.Wall != plan.Island && p.Gap < plan.Touching {
		faces |= FaceBack
	}
	return faces | sides(all, p, func(other plan.Placed) bool { return !other.Kind.Shelf() && other.Covers(p) })
}

// sides are the sides of a module that its neighbours along the same wall, or in the same island, cover.
func sides(all []plan.Placed, p plan.Placed, covers func(plan.Placed) bool) int {
	faces := 0
	for _, other := range all {
		apart := other.Line.Wall != p.Line.Wall || p.Line.Wall == plan.Island && other.Run != p.Run
		if apart || other.Run == p.Run && other.Index == p.Index || other.Kind.Row != p.Kind.Row || !covers(other) {
			continue
		}
		if math.Abs(other.S1-p.S0) < plan.Touching {
			faces |= FaceLeft
		}
		if math.Abs(other.S0-p.S1) < plan.Touching {
			faces |= FaceRight
		}
	}
	return faces
}

// ends are the sides of a module standing against the walls round its wall's corners: no scanner sees them.
func (b *builder) ends(p plan.Placed) int {
	if p.Line.Wall == plan.Island {
		return 0
	}
	wall, ends := b.a.Walls[p.Line.Wall], 0
	if p.S0 < 0.01 && wall.PrevConvex90 {
		ends |= FaceLeft
	}
	if p.S1 > wall.Length-0.01 && wall.NextConvex90 {
		ends |= FaceRight
	}
	return ends
}

// endsOf are a module's ends that a stretch of it [s0, s1] reaches.
func (b *builder) endsOf(p plan.Placed, s0, s1 float64) int {
	ends, out := b.ends(p), 0
	if math.Abs(s0-p.S0) < 1e-9 {
		out |= ends & FaceLeft
	}
	if math.Abs(s1-p.S1) < 1e-9 {
		out |= ends & FaceRight
	}
	return out
}

// modules: every module of every run.
func (b *builder) modules() {
	for _, p := range b.a.Placed {
		f := Frame{Origin: p.Line.Origin, U: p.Line.Dir}
		id := fmt.Sprintf("module:%d:%d", p.Run, p.Index)
		switch p.Kind.Row {
		case catalog.RowTall:
			b.tall(f, p, id)
		case catalog.RowFree:
			b.free(f, p, id)
		default:
			b.base(f, p, id)
		}
	}
}

// fronts adds the fronts of a stretch of a module, split into doors (one, or two past maxDoor) or drawers
// (fractions of its height from the top), with bar handles.
type frontKind int

const (
	frontDoors frontKind = iota
	frontDrawers
	frontPanel
	frontTallDoors
)

func (b *builder) fronts(o *Object, material string, f Frame, p plan.Placed, s0, s1, t, z0, z1 float64, kind frontKind, handleLow bool) {
	k := b.k
	gap := k.Base.Gap
	steel := o.mesh("steel")
	const handleInset = 0.04 // a vertical handle's distance from the door's opening edge
	// handle: a bar across a front at height z, or (vertical) up the front at s.
	handle := func(sa, sb, z float64, vertical bool, s float64) {
		hs, ht := k.Handle.Length, k.Handle.Thickness
		if vertical {
			hs = math.Min(hs, (z1-z0)*0.6)
			steel.Box(f, s-ht/2, s+ht/2, t+k.Base.Front, t+k.Base.Front+k.Handle.Standoff, z-hs/2, z+hs/2, FaceBack)
			return
		}
		mid := (sa + sb) / 2
		length := math.Min(hs, (sb-sa)*0.7)
		steel.Box(f, mid-length/2, mid+length/2, t+k.Base.Front, t+k.Base.Front+k.Handle.Standoff, z-ht/2, z+ht/2, FaceBack)
	}
	ends := b.endsOf(p, s0, s1)
	door := func(sa, sb, za, zb float64) {
		hidden := 0
		if sa == s0 {
			hidden |= ends & FaceLeft
		}
		if sb == s1 {
			hidden |= ends & FaceRight
		}
		o.box(material, f, sa+gap/2, sb-gap/2, t, t+k.Base.Front, za+gap/2, zb-gap/2, FaceBack, hidden)
	}
	switch kind {
	case frontPanel:
		door(s0, s1, z0, z1)
	case frontDrawers:
		height := z1 - z0
		cuts := []float64{z1, z1 - k.Base.Drawers[0]*height, z1 - k.Base.Drawers[1]*height, z0}
		for i := range 3 {
			door(s0, s1, cuts[i+1], cuts[i])
			handle(s0, s1, cuts[i]-0.04, false, 0)
		}
	case frontDoors, frontTallDoors:
		parts := 1
		if s1-s0 > k.Base.MaxDoor+1e-6 {
			parts = 2
		}
		width := (s1 - s0) / float64(parts)
		for i := range parts {
			sa, sb := s0+float64(i)*width, s0+float64(i+1)*width
			door(sa, sb, z0, z1)
			if kind == frontDoors {
				z := z1 - 0.05
				if handleLow {
					z = z0 + 0.05
				}
				handle(sa, sb, z, false, 0)
				continue
			}
			// Tall doors: a vertical bar by the opening edge (the middle of a pair), low on an upper door.
			s := sb - handleInset
			if parts == 2 && i == 1 {
				s = sa + handleInset
			}
			in := math.Min(k.Handle.Length/2+0.08, (z1-z0)/2) // in the middle of a door too low for more
			z := z1 - in
			if handleLow {
				z = z0 + in
			}
			handle(sa, sb, z, true, s)
		}
	}
}

// base: a module under the worktop with its plinth, carcass, fronts, worktop and appliance.
func (b *builder) base(f Frame, p plan.Placed, id string) {
	if p.Bend() != nil {
		b.cornerBase(p, id)
		return
	}
	k := b.k
	plinth, carcassTop, worktopTop := k.Base.Plinth, p.Slab().Z0, p.Slab().Z1
	back, depth := p.Gap, plan.CarcassFront(b.cat, p)
	hidden := b.hidden(b.a.Placed, p)
	o := b.object(id, p.Kind.Class, p.Name, p.Run, p.Index, b.its(p, "fronts"))
	s0, s1 := p.S0, p.S1
	o.box("plinth", f, s0, s1, back, depth+k.Base.Front-k.Base.PlinthSetback, 0, plinth, FaceBottom|FaceTop, hidden)
	switch {
	case p.Kind.Filler:
		b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontPanel, false)
	case p.Holds() == "dishwasher":
		o.box("steel", f, s0+0.003, s1-0.003, back+0.02, depth, plinth, carcassTop-0.002, FaceFront|FaceTop|FaceBottom, hidden&FaceBack|b.ends(p))
	case p.Holds() != "washer":
		o.box("carcass", f, s0, s1, back, depth, plinth, carcassTop, FaceFront|FaceTop|FaceBottom, hidden)
	}
	switch p.Holds() {
	case "dishwasher":
		b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDoors, false) // an integrated panel, opening at the top
	case "washer":
		b.washer(o, f, p, depth+k.Base.Front)
	case "hob":
		if oven, ok := p.UnderHob(b.cat); ok {
			ovenHeight := math.Min(oven.Height, carcassTop-plinth)
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop-ovenHeight, frontPanel, false)
			b.oven(f, p, s0, s1, depth+k.Base.Front, carcassTop-ovenHeight, carcassTop, id)
		} else {
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDrawers, false)
		}
		b.hob(f, p, worktopTop, id)
	case "sink":
		b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDoors, false)
		b.sink(f, p, worktopTop, id)
	default:
		switch {
		case p.Kind.Blind():
			b.blindFronts(o, "fronts", f, p, depth, plinth, carcassTop, false)
		case p.Kind.Front == "drawers":
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDrawers, false)
		case p.Kind.Front == "doors":
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDoors, false)
		}
	}
	b.worktop(f, p, id)
}

// blindFronts are a blind corner unit's fronts between two heights (plan.Analysis.Corner): a door, and a fixed panel over
// the part behind the run round the corner.
func (b *builder) blindFronts(o *Object, material string, f Frame, p plan.Placed, depth, z0, z1 float64, handleLow bool) {
	blind, usable := b.a.Corner(b.cat, p)
	for _, part := range []struct {
		at   geom.Interval
		kind frontKind
	}{{usable, frontDoors}, {blind, frontPanel}} {
		if part.at.Len() > 2*b.k.Base.Gap {
			b.fronts(o, material, f, p, part.at.Lo, part.at.Hi, depth, z0, z1, part.kind, handleLow)
		}
	}
}

// cornerBase: a corner unit of two walls in its corner (plan.Placed.Bend): its plinth, carcass, doors and worktop round
// the corner, an L of two arms or the arms with a slant between them.
func (b *builder) cornerBase(p plan.Placed, id string) {
	k := b.k
	plinth, carcassTop, slab := k.Base.Plinth, p.Slab().Z0, p.Slab().Z1
	front := plan.CarcassFront(b.cat, p)
	o := b.object(id, p.Kind.Class, p.Name, p.Run, p.Index, b.its(p, "fronts"))
	b.cornerBody(o, "plinth", p, 0, front+k.Base.Front-k.Base.PlinthSetback, 0, plinth, FaceBottom|FaceTop)
	b.cornerBody(o, "carcass", p, 0, front, plinth, carcassTop, FaceBottom|FaceTop)
	b.cornerDoors(o, "fronts", p, front, plinth, carcassTop, false)
	top := b.object(id+":worktop", "worktop", "Worktop", p.Run, p.Index, "worktop")
	b.cornerBody(top, "worktop", p, p.Slab().Back, p.Slab().Front, carcassTop, slab, FaceBottom)
}

// cornerBody is the part of a corner unit of two walls in its corner from back to front off its walls, between two
// heights: a box along each wall for an L, the second short of the first (plan.Placed.Short), or a prism over the arms
// and the slant between them; without the faces in skip of the top and the bottom. What is against the walls and
// between the two boxes no scanner sees.
func (b *builder) cornerBody(o *Object, material string, p plan.Placed, back, front, z0, z1 float64, skip int) {
	arms := p.Arms()
	own, round := arms[0], arms[1]
	if p.Kind.Corner == catalog.CornerDiagonal {
		on := func(l plan.Line, q geom.Vec2) bool { return math.Abs(q.Sub(l.Origin).Dot(l.Normal)) < 1e-6 }
		walled := func(a, c geom.Vec2) bool {
			return on(own.Line, a) && on(own.Line, c) || on(round.Line, a) && on(round.Line, c)
		}
		o.prism(material, p.Shape(back, front), z0, z1, walled, skip&FaceTop == 0, skip&FaceBottom == 0)
		return
	}
	o.box(material, armFrame(own), own.S0, own.S1, back, front, z0, z1, skip, FaceBack|b.ends(own))
	s0, s1 := round.Short(front)
	inner := FaceRight // its side against the other arm
	if s0 > round.S0 {
		inner = FaceLeft
	}
	o.box(material, armFrame(round), s0, s1, back, front, z0, z1, skip, FaceBack|inner|b.ends(round))
}

// armFrame is the frame of an arm of a unit (plan.Placed.Arms): its wall's.
func armFrame(arm plan.Placed) Frame { return Frame{Origin: arm.Line.Origin, U: arm.Line.Dir} }

// cornerDoors are the doors of a corner unit of two walls in its corner, their backs on its carcass's front (front off
// its walls), between two heights: a leaf on each arm of an L, the second's from the carcass of the first; or one on
// the slant between the arms.
func (b *builder) cornerDoors(o *Object, material string, p plan.Placed, front, z0, z1 float64, handleLow bool) {
	arms := p.Arms()
	own, round := arms[0], arms[1]
	if p.Kind.Corner == catalog.CornerDiagonal {
		// The slant from the far end of one arm's front to the other's, facing out of the corner: into the room from both walls.
		w := p.S1 - p.S0
		ownFar, _ := own.Short(w)
		roundFar, _ := round.Short(w)
		from, to := own.Line.At(ownFar, front), round.Line.At(roundFar, front)
		if to.Sub(from).Left().Dot(own.Line.Normal.Add(round.Line.Normal)) < 0 {
			from, to = to, from
		}
		slant := own
		slant.Line = plan.Line{Origin: from, Dir: to.Sub(from).Unit(), Normal: to.Sub(from).Unit().Left(), Wall: plan.Island}
		slant.S0, slant.S1 = 0, to.Dist(from)
		b.fronts(o, material, Frame{Origin: from, U: slant.Line.Dir}, slant, 0, slant.S1, 0, z0, z1, frontDoors, handleLow)
		return
	}
	s0, s1 := own.Short(front + b.k.Base.Front)
	b.fronts(o, material, armFrame(own), own, s0, s1, front, z0, z1, frontDoors, handleLow)
	s0, s1 = round.Short(front)
	b.fronts(o, material, armFrame(round), round, s0, s1, front, z0, z1, frontDoors, handleLow)
}

// worktop: the worktop over a base module, cut out for a sink. Its underside shows where no body is under it:
// over the seats of an island, and behind a unit standing off its wall.
func (b *builder) worktop(f Frame, p plan.Placed, id string) {
	o, slab := b.object(id+":worktop", "worktop", "Worktop", p.Run, p.Index, "worktop"), p.Slab()
	t0, t1, z0, z1, skip := slab.Back, slab.Front, slab.Z0, slab.Z1, FaceBottom
	sides := b.ends(p) | sides(b.a.Placed, p, func(other plan.Placed) bool {
		return p.SameWorktopHeight(other) && other.Slab().Back <= t0+plan.Touching && other.Depth >= p.Depth-plan.Touching
	})
	hidden := sides
	if p.Line.Wall != plan.Island && t0 < plan.Touching {
		hidden |= FaceBack
	}
	if p.Gap-t0 > plan.Touching {
		o.mesh("worktop").Box(f, p.S0, p.S1, t0, p.Gap, z0, z1, allFaces&^FaceBottom)
	}
	if p.Holds() != "sink" {
		o.box("worktop", f, p.S0, p.S1, t0, t1, z0, z1, skip, hidden)
		return
	}
	hole := plan.OnTop(b.cat, p)
	// Only the steel bowl faces into the cut-out. The four strips meet inside the slab.
	o.box("worktop", f, p.S0, p.S1, t0, hole.T0, z0, z1, skip|FaceFront, hidden)
	o.box("worktop", f, p.S0, p.S1, hole.T1, t1, z0, z1, skip|FaceBack, sides)
	o.box("worktop", f, p.S0, hole.S0, hole.T0, hole.T1, z0, z1, skip|FaceBack|FaceFront|FaceRight, sides&FaceLeft)
	o.box("worktop", f, hole.S1, p.S1, hole.T0, hole.T1, z0, z1, skip|FaceBack|FaceFront|FaceLeft, sides&FaceRight)
}

// sink: the bowls in the worktop, their rim and the tap.
func (b *builder) sink(f Frame, p plan.Placed, top float64, id string) {
	o := b.object(id+":sink", "sink", "Sink", p.Run, p.Index, "")
	steel := o.mesh("steel")
	sink := plan.Model(b.cat, p.Module)
	hole := plan.OnTop(b.cat, p)
	const rim, deck = plan.SinkRim, 0.004
	steel.Box(f, hole.S0-rim, hole.S1+rim, hole.T0-rim, hole.T0, top, top+deck, FaceBottom)
	steel.Box(f, hole.S0-rim, hole.S1+rim, hole.T1, hole.T1+rim, top, top+deck, FaceBottom)
	steel.Box(f, hole.S0-rim, hole.S0, hole.T0, hole.T1, top, top+deck, FaceBottom|FaceFront|FaceBack)
	steel.Box(f, hole.S1, hole.S1+rim, hole.T0, hole.T1, top, top+deck, FaceBottom|FaceFront|FaceBack)
	end := hole.S0
	for _, bowl := range hole.Bowls(sink.Bowls) {
		if bowl.S0 > end {
			// The two bowls already supply the divider's sides up to the rim.
			steel.Box(f, end, bowl.S0, hole.T0, hole.T1, top, top+deck, FaceBack|FaceFront|FaceBottom)
		}
		steel.bowl(f, bowl.S0, bowl.S1, bowl.T0, bowl.T1, top-sink.Height, top)
		end = bowl.S1
	}
	ts, tt := hole.Tap()
	steel.Cylinder(f.Plan(ts, tt), plan.TapRadius, top+deck, top+plan.TapHeight-0.005, 20, FaceBottom)
	steel.Box(f, ts-0.012, ts+0.012, tt, hole.T0+plan.TapReach, top+plan.TapHeight-0.025, top+plan.TapHeight, 0)
}

// bowl adds an open box seen from inside: its bottom and four walls facing in.
func (m *Mesh) bowl(f Frame, s0, s1, t0, t1, z0, z1 float64) {
	p := func(s, t, z float64) Vec3 { return f.At(s, t, z) }
	u, v := f.u(), f.v()
	m.quad(p(s0, t0, z0), p(s1, t0, z0), p(s1, t1, z0), p(s0, t1, z0), Vec3{0, 0, 1}, s0, t0)
	m.quad(p(s1, t0, z0), p(s0, t0, z0), p(s0, t0, z1), p(s1, t0, z1), v, -s1, z0)
	m.quad(p(s0, t1, z0), p(s1, t1, z0), p(s1, t1, z1), p(s0, t1, z1), v.Scale(-1), s0, z0)
	m.quad(p(s0, t0, z0), p(s0, t1, z0), p(s0, t1, z1), p(s0, t0, z1), u, t0, z0)
	m.quad(p(s1, t1, z0), p(s1, t0, z0), p(s1, t0, z1), p(s1, t1, z1), u.Scale(-1), -t1, z0)
}

// cooktop is how thick the top of a hob is, and of a cooker.
const cooktop = plan.CooktopThick

// hob: the cooktop on a surface at height z: black glass with zones, or a steel top with burners and grates.
func (b *builder) hob(f Frame, p plan.Placed, z float64, id string) {
	o, hob, at := b.object(id+":hob", "hob", "Hob", p.Run, p.Index, ""), plan.Model(b.cat, p.Module), plan.OnTop(b.cat, p)
	gas := hob.Fuel == "gas"
	slab := "black_glass"
	if gas {
		slab = "steel"
	}
	o.mesh(slab).Box(f, at.S0, at.S1, at.T0, at.T1, z, z+cooktop, FaceBottom)
	for _, zone := range Zones(hob, at) {
		centre, r := f.Plan(zone.S, zone.T), zone.R
		if !gas {
			o.mesh("steel").Disc(centre, r-0.006, r, z+cooktop+0.0005, 40, true)
			continue
		}
		o.mesh("black_glass").Cylinder(centre, r*0.55, z+cooktop, z+cooktop+0.02, 24, FaceBottom)
		grate := r * grateOver
		zg := z + cooktop + plan.GrateFrom
		gf := Frame{Origin: centre, U: f.U}
		o.mesh("black_glass").Box(gf, -grate, grate, -0.006, 0.006, zg, zg+plan.GrateThick, 0)
		o.mesh("black_glass").Box(gf, -0.006, 0.006, -grate, grate, zg, zg+plan.GrateThick, 0)
	}
}

// Zone is a cooking zone of a hob: its middle along its module's line and off it, and its radius.
type Zone struct{ S, T, R float64 }

// grateOver is how much larger a burner's grate is than its zone.
const grateOver = 1.15

// Zones are the zones of a hob in its place, each inside its top and clear of the others. The middle one of
// five is the large one, and the back one of two.
func Zones(hob catalog.Appliance, at plan.Cut) []Zone {
	shares, large := [][2]float64{{0.27, 0.3}, {0.27, 0.72}, {0.73, 0.3}, {0.73, 0.72}}, -1
	switch hob.Zones {
	case 2:
		shares, large = [][2]float64{{0.5, 0.3}, {0.5, 0.72}}, 0
	case 3:
		shares = [][2]float64{{0.28, 0.3}, {0.28, 0.72}, {0.72, 0.5}}
	case 5:
		shares, large = [][2]float64{{0.18, 0.3}, {0.18, 0.72}, {0.82, 0.3}, {0.82, 0.72}, {0.5, 0.5}}, 4
	}
	width, depth := at.S1-at.S0, at.T1-at.T0
	out := make([]Zone, len(shares))
	for i, share := range shares {
		r := 0.085
		if i == large {
			r = 0.11
		}
		s, t := share[0]*width, share[1]*depth
		room := math.Min(math.Min(s, width-s), math.Min(t, depth-t))
		for k, other := range shares {
			if k != i {
				room = math.Min(room, math.Hypot(s-other[0]*width, t-other[1]*depth)/2)
			}
		}
		out[i] = Zone{at.S0 + s, at.T0 + t, math.Min(r, room/grateOver)}
	}
	return out
}

// oven: a built-in oven's front between z0 and z1 at t.
func (b *builder) oven(f Frame, p plan.Placed, s0, s1, t, z0, z1 float64, id string) {
	k := b.k
	o := b.object(id+":oven", "oven", "Oven", p.Run, p.Index, "")
	const strip = 0.09
	gap := k.Base.Gap
	ends := b.endsOf(p, s0, s1)
	o.box("steel", f, s0+gap, s1-gap, t-k.Base.Front, t+0.004, z1-strip, z1-gap, FaceBack, ends)
	o.box("black_glass", f, s0+gap, s1-gap, t-k.Base.Front, t+0.006, z0+gap, z1-strip-gap, FaceBack, ends)
	mid := (s0 + s1) / 2
	o.mesh("steel").Box(f, mid-(s1-s0)*0.36, mid+(s1-s0)*0.36, t+0.006, t+0.036, z1-strip-0.04, z1-strip-0.025, FaceBack)
	out := math.Min(0.18, (s1-s0)*0.3)
	for _, knob := range []float64{-out, out} {
		o.mesh("black_glass").Box(f, mid+knob-0.018, mid+knob+0.018, t+0.004, t+0.022, z1-strip/2-0.018, z1-strip/2+0.018, FaceBack)
	}
}

// washer: a front-loading washing machine under the worktop, its front at front.
func (b *builder) washer(o *Object, f Frame, p plan.Placed, front float64) {
	washer := plan.Model(b.cat, p.Module)
	height := math.Min(washer.Height, p.Slab().Z0-0.005)
	o.box("enamel", f, p.S0+0.003, p.S1-0.003, math.Max(p.Gap, front-washer.Depth), front, 0, height, FaceBottom, b.hidden(b.a.Placed, p)&FaceBack|b.ends(p))
	b.porthole(o, Frame{Origin: f.Plan((p.S0+p.S1)/2, front+0.001), U: f.U}, height*0.5, math.Min(0.215, (p.S1-p.S0)*0.42))
	o.mesh("steel").Box(f, p.S0+0.04, p.S1-0.04, front, front+0.004, height-0.11, height-0.04, FaceBack)
}

// porthole is the round glass door of a washing machine or a dryer, its middle at a frame's origin and a height.
func (b *builder) porthole(o *Object, f Frame, z, r float64) {
	o.mesh("steel").vring(f, z, r*0.8, r)
	o.mesh("black_glass").vring(f, z, 0, r*0.8)
}

// vring adds a flat ring standing on a module's front plane (facing V) at height z.
func (m *Mesh) vring(f Frame, z, r0, r1 float64) {
	const segments = 40
	n := f.v()
	at := func(r, angle float64) Vec3 {
		return f.At(-r*math.Cos(angle), 0, z+r*math.Sin(angle))
	}
	for i := range segments {
		a0, a1 := 2*math.Pi*float64(i)/segments, 2*math.Pi*float64(i+1)/segments
		p0, p1, p2, p3 := at(r0, a0), at(r1, a0), at(r1, a1), at(r0, a1)
		i0 := m.vertex(p0, n, 0, 0)
		i1 := m.vertex(p1, n, 0, 0)
		i2 := m.vertex(p2, n, 0, 0)
		i3 := m.vertex(p3, n, 0, 0)
		m.Indices = append(m.Indices, i0, i1, i2, i0, i2, i3)
	}
}

// tall: a tall unit: a pantry, an oven column or a built-in fridge.
func (b *builder) tall(f Frame, p plan.Placed, id string) {
	k := b.k
	top, plinth := p.Z1, k.Base.Plinth
	depth := plan.CarcassFront(b.cat, p)
	hidden := b.hidden(b.a.Placed, p)
	o := b.object(id, p.Kind.Class, p.Name, p.Run, p.Index, b.its(p, "fronts"))
	o.box("plinth", f, p.S0, p.S1, p.Gap, depth+k.Base.Front-k.Base.PlinthSetback, 0, plinth, FaceBottom|FaceTop, hidden)
	o.box("carcass", f, p.S0, p.S1, p.Gap, depth, plinth, top, FaceFront|FaceBottom, hidden)
	// close puts fronts of a kind over what is left of the unit, or a panel where it is too low for them.
	close := func(z0, z1 float64, kind frontKind) {
		switch {
		case z1-z0 > 0.1:
			b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, z0, z1, kind, true)
		case z1-z0 > 2*k.Base.Gap:
			b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, z0, z1, frontPanel, false)
		}
	}
	switch p.Holds() {
	case "oven":
		oven := plan.Model(b.cat, p.Module)
		z := plan.OvenAt(b.cat, p)
		close(plinth, z, frontDrawers)
		// In a unit too low for them they end at its top.
		end := math.Min(z+oven.Height, top)
		b.oven(f, p, p.S0, p.S1, depth+k.Base.Front, z, end, id)
		z = end
		if micro, ok := plan.Also(b.cat, p.Module, "microwave"); ok && top-z > 0.1 {
			end = math.Min(z+micro.Height, top)
			b.microwave(f, p, depth, z, end, id)
			z = end
		}
		close(z, top, frontTallDoors)
	case "fridge":
		// The fridge's front as high as it is, a freezer's of its own under it; over it a door, or a panel.
		end := math.Min(plinth+plan.Model(b.cat, p.Module).Height, top)
		if top-end <= 2*k.Base.Gap {
			end = top
		}
		from := plinth
		if plan.Model(b.cat, p.Module).Freezer {
			from += math.Min(0.72, (end-plinth)/2)
			b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, plinth, from, frontTallDoors, false)
		}
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, from, end, frontTallDoors, true)
		close(end, top, frontTallDoors)
	default:
		split := plinth + (top-plinth)*0.62
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, plinth, split, frontTallDoors, false)
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, split, top, frontTallDoors, true)
	}
}

// microwave: a built-in microwave's front between z0 and z1, on a carcass that ends at t.
func (b *builder) microwave(f Frame, p plan.Placed, t, z0, z1 float64, id string) {
	o := b.object(id+":microwave", "microwave", "Microwave", p.Run, p.Index, "")
	gap, front := b.k.Base.Gap, t+b.k.Base.Front+0.004
	o.box("steel", f, p.S0+gap, p.S1-gap, t, front, z0+gap, z1-gap, FaceBack, b.ends(p))
	o.mesh("black_glass").Box(f, p.S0+0.03, p.S1-math.Min(0.14, (p.S1-p.S0)*0.24), front, front+0.004, z0+0.04, z1-0.05, FaceBack)
}

// free: a freestanding fridge or cooker.
func (b *builder) free(f Frame, p plan.Placed, id string) {
	const door = 0.045
	back, depth, height := p.Gap, p.Depth, p.Z1
	s0, s1 := p.S0+plan.Aside, p.S1-plan.Aside
	hidden := b.ends(p) | b.hidden(b.a.Placed, p)&FaceBack
	if p.Holds() == "fridge" {
		fridge := plan.Model(b.cat, p.Module)
		o := b.object(id, "fridge", "Fridge", p.Run, p.Index, "")
		ends := b.ends(p)
		o.box("steel", f, s0, s1, back, depth-door, 0.02, height, 0, hidden)
		handle := func(s, z0, z1 float64) {
			o.mesh("black_glass").Box(f, s-0.01, s+0.01, depth, depth+0.035, z0, z1, FaceBack)
		}
		if fridge.Doors == 2 {
			mid := s0 + (s1-s0)*0.42
			o.box("steel", f, s0, mid-0.003, depth-door, depth, 0.02, height, FaceBack, ends&FaceLeft)
			o.box("steel", f, mid+0.003, s1, depth-door, depth, 0.02, height, FaceBack, ends&FaceRight)
			handle(mid-0.03, height*0.45, height*0.8)
			handle(mid+0.03, height*0.45, height*0.8)
			return
		}
		split := height * 0.36
		o.box("steel", f, s0, s1, depth-door, depth, 0.02, split-0.003, FaceBack, ends)
		o.box("steel", f, s0, s1, depth-door, depth, split+0.003, height, FaceBack, ends)
		handle(s1-0.05, math.Max(0.06, split-0.3), split-0.06)
		handle(s1-0.05, split+0.08, math.Min(split+0.5, height-0.06))
		return
	}
	o := b.object(id, "oven", "Cooker", p.Run, p.Index, "")
	o.box("enamel", f, s0, s1, back, depth, 0, height-cooktop, FaceBottom, hidden)
	o.mesh("black_glass").Box(f, s0+0.04, s1-0.04, depth, depth+0.006, 0.14, height-0.16, FaceBack)
	o.mesh("steel").Box(f, s0+0.06, s1-0.06, depth+0.006, depth+0.036, height-0.2, height-0.185, FaceBack)
	b.hob(f, p, height-cooktop, id)
}

// boiler: a wall-hung gas boiler: its casing, the panel, the pipes under it, the flue up and out of the wall.
func (b *builder) boiler(f Frame, p plan.Placed, id string) {
	o := b.object(id, p.Kind.Class, p.Name, p.Run, p.Index, "")
	hidden := b.hidden(b.a.Uppers, p)
	width, middle := p.S1-p.S0, (p.S0+p.S1)/2
	const front, panel = 0.012, 0.11
	o.box("enamel", f, p.S0, p.S1, p.Gap, p.Depth-front, p.Z0, p.Z1, 0, hidden)
	o.box("enamel", f, p.S0+0.004, p.S1-0.004, p.Depth-front, p.Depth, p.Z0+panel, p.Z1-0.004, FaceBack, 0)
	o.mesh("black_glass").Box(f, middle-width*0.18, middle+width*0.18, p.Depth-front, p.Depth-front+0.004, p.Z0+0.03, p.Z0+0.08, FaceBack)
	for _, pipe := range plan.Pipes(p) {
		o.mesh("pipe").Cylinder(f.Plan(pipe.S, pipe.T), pipe.Radius, pipe.Z0, pipe.Z1, 12, FaceTop)
	}
	const flue = 0.05
	elbow := p.Z1 + p.Kind.Above - flue
	if p.Kind.Above < 2*flue || elbow+flue > b.spec.Room.Height {
		return // no room over it: the flue goes out behind
	}
	out := p.Gap + (p.Depth-p.Gap)/2
	o.mesh("pipe").Cylinder(f.Plan(middle, out), flue, p.Z1, elbow+flue, 24, FaceBottom)
	o.mesh("pipe").Box(f, middle-flue, middle+flue, 0, out, elbow-flue, elbow+flue, FaceBack|FaceFront)
}

// uppers: the wall modules: wall cabinets, open shelves, hoods, the boiler.
func (b *builder) uppers() {
	k := b.k
	for _, unit := range b.a.Uppers {
		f := Frame{Origin: unit.Line.Origin, U: unit.Line.Dir}
		id := fmt.Sprintf("module:%d:%d", unit.Run, unit.Index)
		bottom, top, depth, hidden := unit.Z0, unit.Z1, plan.CarcassFront(b.cat, unit), b.hidden(b.a.Uppers, unit)
		switch {
		case unit.Bend() != nil:
			// A corner cabinet of two walls in its corner: its carcass round the corner, its doors low on it.
			o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, b.its(unit, "wall_fronts"))
			b.cornerBody(o, "carcass", unit, unit.Gap, depth, bottom, top, 0)
			b.cornerDoors(o, "wall_fronts", unit, depth, bottom, top, true)
			continue
		case unit.Kind.Shelf():
			o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, b.its(unit, "wall_fronts"))
			o.box("wall_fronts", f, unit.S0, unit.S1, unit.Gap, unit.Depth, bottom, k.BoardTop(bottom), 0, hidden&FaceBack|b.ends(unit))
			continue
		case unit.Kind.Rail():
			b.rail(f, unit, id)
			continue
		case unit.Kind.Chimney():
			b.chimneyHood(f, unit, id)
			continue
		case unit.Holds() == "boiler":
			b.boiler(f, unit, id)
			continue
		}
		o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, b.its(unit, "wall_fronts"))
		o.box("carcass", f, unit.S0, unit.S1, unit.Gap, depth, bottom, top, FaceFront, hidden)
		low := bottom
		switch unit.Holds() {
		case "hood":
			low = math.Min(bottom+0.1, (bottom+top)/2)
			h := b.object(id+":hood", "hood", "Hood", unit.Run, unit.Index, "")
			h.box("steel", f, unit.S0+0.01, unit.S1-0.01, unit.Gap, unit.Depth+0.02, bottom, low, 0, hidden&FaceBack)
		case "microwave":
			// The microwave fills the cabinet's bottom, a door above it where there is room for one (plan.UnitShows).
			low = top
			if b.its(unit, "wall_fronts") != "" {
				low = bottom + plan.Model(b.cat, unit.Module).Height + catalog.MicrowaveAir
			}
			b.microwave(f, unit, depth, bottom, low, id)
		}
		switch {
		case top <= low:
		case unit.Kind.Blind():
			b.blindFronts(o, "wall_fronts", f, unit, depth, low, top, true)
		default:
			b.fronts(o, "wall_fronts", f, unit, unit.S0, unit.S1, depth, low, top, frontDoors, true)
		}
	}
}

// rail: a utensil rail: its tube along the wall between two brackets, and its hooks, no further apart than the catalog
// has them (rail.hook_every), each a rod down from the tube and its tip turned up in front.
func (b *builder) rail(f Frame, unit plan.Placed, id string) {
	o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, "")
	r := b.k.Rail
	tube, rod := o.mesh("steel"), r.Tube/4 // a hook's rod, across
	low, high := unit.Z1-r.Tube, unit.Z1
	back, front := unit.Gap+r.OffWall-r.Tube/2, unit.Gap+r.OffWall+r.Tube/2
	in := math.Min(4*r.Tube, (unit.S1-unit.S0)/4) // how far from its ends the brackets stand
	tube.Rod(f, unit.S0, unit.S1, unit.Gap+r.OffWall, (low+high)/2, r.Tube/2, 16)
	for _, s := range []float64{unit.S0 + in, unit.S1 - in} {
		tube.Box(f, s-r.Tube/2, s+r.Tube/2, unit.Gap, back+r.Tube/2, low, high, FaceBack)
	}
	for _, s := range plan.Evenly(geom.Interval{Lo: unit.S0, Hi: unit.S1}, 2*in, r.HookEvery) {
		tube.Box(f, s-rod/2, s+rod/2, front, front+rod, unit.Z0, high, 0)
		tube.Box(f, s-rod/2, s+rod/2, front+rod, unit.Depth, unit.Z0, unit.Z0+rod, 0)
		tube.Box(f, s-rod/2, s+rod/2, unit.Depth-rod, unit.Depth, unit.Z0+rod, unit.Z0+r.Hook/3, FaceBottom)
	}
}

// chimneyHood: the canopy over the hob and its chimney up to the ceiling (plan.HoodSections).
func (b *builder) chimneyHood(f Frame, unit plan.Placed, id string) {
	o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, "")
	hidden := b.hidden(b.a.Uppers, unit) & FaceBack
	for i, part := range plan.HoodSections(b.cat, unit) {
		skip := []int{0, FaceBottom, FaceBottom | FaceTop}[i] // each but the rim stands on the one under it
		o.box("steel", f, part.S0, part.S1, part.Back, part.Front, part.Z0, part.Z1, skip, hidden)
	}
}

// backsplash: the wall between the worktop and the wall cabinets of the wall runs, along each wall a base unit stands at
// (plan.Analysis.Against): one of two walls in its corner has it on both, one standing free at the wall its back is
// along; up to a hole in the wall over it (plan.Holes), a window or a niche.
func (b *builder) backsplash() {
	for _, unit := range b.a.Placed {
		if unit.Kind.Row != catalog.RowBase {
			continue
		}
		for i, p := range b.a.Against(unit) {
			worktop, top := p.Slab().Z1, b.k.WallBottom()
			for _, upper := range b.a.Uppers {
				if upper.Line.Wall == p.Line.Wall && upper.Kind.Chimney() && upper.S0 < p.S1-plan.Touching && upper.S1 > p.S0+plan.Touching {
					top = upper.Z0 // up to the hood
				}
			}
			for _, hole := range plan.Holes(b.cat, b.spec.Room, p.Line.Wall, -1) {
				if p.S1 > hole.Offset && p.S0 < hole.Offset+hole.Width && hole.Sill+hole.Height > worktop {
					top = math.Min(top, math.Max(worktop, hole.Sill))
				}
			}
			if top-worktop < 0.01 {
				continue
			}
			id := fmt.Sprintf("backsplash:%d:%d", p.Run, p.Index)
			if i > 0 {
				id += fmt.Sprintf(":%d", i) // round the corner
			}
			o := b.object(id, "backsplash", "Backsplash", p.Run, p.Index, "backsplash")
			o.box("backsplash", armFrame(p), p.S0, p.S1, 0, 0.006, worktop, top, FaceBottom|FaceLeft|FaceRight, FaceBack)
		}
	}
}

// dining: the tables with their chairs.
func (b *builder) dining() {
	k := b.k
	for _, d := range b.a.Dining {
		option := plan.Furniture(b.cat, b.spec.Items[d.Item])
		o := b.object(fmt.Sprintf("table:%d", d.Item), "table", b.cat.Class("table").Name, -1, -1, "table")
		o.Item = d.Item
		wood := o.mesh("table")
		height := option.Height
		top, leg, inset := k.Table.Top, k.Table.Leg, k.Table.Under
		if d.Shape != catalog.ShapeRectangle {
			// One leg in the middle on a foot of the top's own shape.
			f := Frame{Origin: d.Table.Centre(), U: d.Table.Dir}
			along, across := d.Table.Length/2, d.Table.Depth/2
			wood.Column(f, along, across, height-top, height, geom.EllipseCorners, 0)
			wood.Cylinder(f.Origin, 0.04, 0.02, height-top, 16, FaceTop|FaceBottom)
			wood.Column(f, along*0.5, across*0.5, 0, 0.02, 32, FaceBottom)
		} else {
			f := Frame{Origin: d.Table.Origin, U: d.Table.Dir}
			wood.Box(f, 0, d.Table.Length, 0, d.Table.Depth, height-top, height, 0)
			for _, corner := range [][2]float64{{inset, inset}, {d.Table.Length - inset - leg, inset}, {inset, d.Table.Depth - inset - leg}, {d.Table.Length - inset - leg, d.Table.Depth - inset - leg}} {
				wood.Box(f, corner[0], corner[0]+leg, corner[1], corner[1]+leg, 0, height-top, FaceTop|FaceBottom)
			}
		}
		for c, chair := range d.Chairs {
			co := b.object(fmt.Sprintf("chair:%d:%d", d.Item, c), "chair", b.cat.Class("chair").Name, -1, -1, "")
			co.Item, co.Chair = d.Item, c
			m := co.mesh("chair")
			f := Frame{Origin: chair.Origin, U: chair.Dir}
			w, depth := chair.Length, chair.Depth
			seat, back := k.Chair.Seat, k.Chair.Back
			const board, post = 0.04, 0.03
			m.Box(f, 0, w, 0, depth, seat-board, seat, 0)
			m.Box(f, 0.02, w-0.02, 0, board, seat, back, 0)
			for _, corner := range [][2]float64{{0, 0}, {w - post, 0}, {0, depth - post}, {w - post, depth - post}} {
				m.Box(f, corner[0], corner[0]+post, corner[1], corner[1]+post, 0, seat-board, FaceTop|FaceBottom)
			}
		}
	}
}

// benches: each corner bench's two seats with their cushions and backs.
func (b *builder) benches() {
	for _, bench := range b.a.Benches {
		height, seat := plan.Furniture(b.cat, b.spec.Items[bench.Item]).Height, b.k.Bench.Seat
		o := b.object(fmt.Sprintf("bench:%d", bench.Item), "bench", b.cat.Class("bench").Name, -1, -1, "table")
		o.Item = bench.Item
		const cushion, back, foot = 0.06, 0.07, 0.05
		for i, rect := range bench.Seats {
			f := Frame{Origin: rect.Origin, U: rect.Dir}
			wood, cushions, length := o.mesh("table"), o.mesh("chair"), rect.Length
			wood.Box(f, 0, length, 0, rect.Depth-foot, 0, seat-cushion, FaceBottom|FaceTop)
			cushions.Box(f, 0, length, back/2, rect.Depth, seat-cushion, seat, 0)
			if i == 1 {
				length += rect.Depth - back // behind the first seat, up to its back
			}
			wood.Box(f, 0, length, 0, back/2, seat-cushion, height, FaceBottom)
			cushions.Box(f, 0, length, back/2, back, seat+0.04, height-0.03, FaceBack)
		}
	}
}

// bars: each bar counter's top in the worktop's finish, its legs (end panels in their own), the brackets that hold it
// at a wall, and its stools:
// a round seat on a pipe with a ring to rest the feet on and a foot.
func (b *builder) bars() {
	for _, bar := range b.a.Bars {
		o := b.object(fmt.Sprintf("bar:%d", bar.Item), "bar", b.cat.Class("bar").Name, -1, -1, "worktop")
		o.Item = bar.Item
		// Where two parts of its top meet is inside it: unseen, so that no point of the cloud is there.
		inside := func(a, c geom.Vec2) bool {
			return slices.ContainsFunc(bar.Parts, func(part []geom.Vec2) bool {
				for i, p := range part {
					if p.Dist(c) < 1e-9 && part[(i+1)%len(part)].Dist(a) < 1e-9 {
						return true
					}
				}
				return false
			})
		}
		for _, part := range bar.Parts {
			o.prism("worktop", part, bar.Under, bar.Height, inside, true, true)
		}
		leg, _ := b.k.Bar.Leg(plan.Furniture(b.cat, b.spec.Items[bar.Item]).Leg)
		for _, l := range bar.Legs {
			// Up to the top, and from it on to the ceiling for one that goes there: not through it.
			spans := [][2]float64{{l.Z0, math.Min(l.Z1, bar.Under)}}
			if l.Z1 > bar.Height {
				spans = append(spans, [2]float64{bar.Height, l.Z1})
			}
			for _, z := range spans {
				switch leg.Shape {
				case catalog.LegRound:
					o.mesh("steel").Cylinder(geom.Mean(l.Outline), leg.Size/2, z[0], z[1], 20, FaceTop|FaceBottom)
				case catalog.LegPanel:
					o.prism("panels", l.Outline, z[0], z[1], never, false, false)
				default:
					o.prism("steel", l.Outline, z[0], z[1], never, false, false)
				}
			}
		}
		bracket := b.k.Bar.Bracket
		for _, r := range bar.Brackets {
			f := Frame{Origin: r.Origin, U: r.Dir}
			const plate = 0.008
			o.mesh("steel").Box(f, 0, r.Length, 0, r.Depth, bar.Under-plate, bar.Under, FaceTop)
			o.mesh("steel").Box(f, 0, r.Length, 0, plate, bar.Under-bracket.Height, bar.Under-plate, FaceBack)
			o.mesh("steel").Box(f, r.Length/2-plate/2, r.Length/2+plate/2, plate, r.Depth*0.8, bar.Under-bracket.Height*0.6, bar.Under-plate, 0)
		}
		seat := bar.Seat
		for c, stool := range bar.Chairs {
			so := b.object(fmt.Sprintf("stool:%d:%d", bar.Item, c), "stool", b.cat.Class("stool").Name, -1, -1, "")
			so.Item, so.Chair = bar.Item, c
			centre, r := stool.Centre(), stool.Length/2
			const cushion, pipe = 0.05, 0.022
			so.mesh("chair").Cylinder(centre, r*0.9, seat-cushion, seat, 32, 0)
			steel := so.mesh("steel")
			steel.Cylinder(centre, pipe, 0.02, seat-cushion, 16, FaceTop|FaceBottom)
			steel.Cylinder(centre, r*0.75, 0, 0.02, 32, FaceBottom)
			ring := math.Min(seat*0.4, 0.35)
			steel.Disc(centre, r*0.55, r*0.65, ring, 32, true)
			steel.Disc(centre, r*0.55, r*0.65, ring-0.01, 32, false)
		}
	}
}
