package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

// Object is a part of the kitchen of one point class: a wall, a cabinet's carcass and fronts, a worktop
// piece, an appliance. Run and Index tie it to the module it belongs to (-1 for none).
type Object struct {
	ID      string  `json:"id"`
	Class   string  `json:"class"`
	Label   string  `json:"label"`
	Run     int     `json:"run"`
	Index   int     `json:"index"`
	Surface string  `json:"surface,omitempty"` // the finished surface a click on it changes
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

// allFaces is every face of a box.
const allFaces = FaceBack | FaceFront | FaceLeft | FaceRight | FaceBottom | FaceTop

// Material is what a mesh is drawn with.
type Material struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Colour    string     `json:"colour"`
	Texture   string     `json:"texture,omitempty"` // a texture of the catalog
	File      string     `json:"file,omitempty"`    // its image, in the catalog folder
	Size      [2]float64 `json:"size,omitempty"`    // metres one tile of the image covers
	Metallic  float64    `json:"metallic"`
	Roughness float64    `json:"roughness"`
	Opacity   float64    `json:"opacity"`
	Surface   string     `json:"surface,omitempty"` // the finished surface it is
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
	return b.scene
}

// Materials are the catalog's fixed materials and the plan's finishes.
func Materials(cat *catalog.Catalog, spec *plan.Spec) map[string]*Material {
	out := map[string]*Material{}
	for id, m := range cat.Materials {
		out[id] = &Material{ID: id, Name: m.Name, Colour: m.Colour, Metallic: m.Metallic, Roughness: m.Roughness, Opacity: m.Alpha()}
	}
	for _, surface := range catalog.SurfaceKeys {
		finish := spec.Finishes[surface]
		m := &Material{ID: surface, Name: cat.Finishes.Values[surface].Name, Colour: finish.Colour, Roughness: 0.6, Opacity: 1, Surface: surface}
		if texture, ok := cat.Texture(finish.Texture); ok {
			m.Texture, m.File, m.Size, m.Colour = texture.ID, texture.File, texture.SizeM, texture.Colour
		}
		if surface == "worktop" || surface == "backsplash" {
			m.Roughness = 0.35
		}
		out[surface] = m
	}
	return out
}

func (b *builder) object(id, class, label string, run, index int, surface string) *Object {
	o := &Object{ID: id, Class: class, Label: label, Run: run, Index: index, Surface: surface, Wall: -1, Sample: true}
	b.scene.Objects = append(b.scene.Objects, o)
	return o
}

// room: the floor, the ceiling and the walls with their openings cut out.
func (b *builder) room() {
	height, thick := b.spec.Room.Height, b.cat.WallThickness
	b.object("floor", "floor", "Floor", -1, -1, "floor").mesh("floor").Polygon(b.a.Outline, 0, true)
	b.object("ceiling", "ceiling", "Ceiling", -1, -1, "").mesh("ceiling").Polygon(b.a.Outline, height, false)
	for i, wall := range b.a.Walls {
		inner := b.object(fmt.Sprintf("wall:%d", i), "wall", "Wall "+plan.WallName(i), -1, -1, "walls")
		shell := b.object(fmt.Sprintf("shell:%d", i), "wall", "Wall "+plan.WallName(i), -1, -1, "walls")
		inner.Wall, shell.Wall, shell.Sample = i, i, false
		f := Frame{Origin: wall.A, U: wall.Dir}
		face, out := inner.mesh("walls"), shell.mesh("walls")
		var holes []plan.Opening
		for _, opening := range b.spec.Room.Openings {
			if opening.Wall == i && (opening.Kind == "door" || opening.Kind == "window") {
				holes = append(holes, opening)
			}
		}
		slices.SortFunc(holes, func(x, y plan.Opening) int { return cmpFloat(x.Offset, y.Offset) })
		const onlyFront = FaceBack | FaceLeft | FaceRight | FaceTop | FaceBottom
		piece := func(s0, s1, z0, z1 float64) {
			if s1-s0 < 1e-6 || z1-z0 < 1e-6 {
				return
			}
			face.Box(f, s0, s1, -thick, 0, z0, z1, onlyFront)
			out.Box(f, s0, s1, -thick, 0, z0, z1, FaceFront|FaceLeft|FaceRight|FaceBottom|FaceTop)
		}
		cursor := 0.0
		for _, hole := range holes {
			end, top := hole.Offset+hole.Width, hole.Sill+hole.Height
			piece(cursor, hole.Offset, 0, height)
			piece(hole.Offset, end, 0, hole.Sill)
			piece(hole.Offset, end, top, height)
			const reveal = 0.001
			face.Box(f, hole.Offset-reveal, hole.Offset, -thick, 0, hole.Sill, top, ^FaceRight&0x3f)
			face.Box(f, end, end+reveal, -thick, 0, hole.Sill, top, ^FaceLeft&0x3f)
			face.Box(f, hole.Offset, end, -thick, 0, top, top+reveal, ^FaceBottom&0x3f)
			if hole.Sill > 0 {
				face.Box(f, hole.Offset, end, -thick, 0, hole.Sill-reveal, hole.Sill, ^FaceTop&0x3f)
			}
			cursor = end
		}
		piece(cursor, wall.Length, 0, height)
		out.Box(f, 0, wall.Length, -thick, 0, height, height+0.001, ^FaceTop&0x3f)
	}
}

// openings: doors, windows, radiators and the water riser.
func (b *builder) openings() {
	thick := b.cat.WallThickness
	for i, opening := range b.spec.Room.Openings {
		wall := b.a.Walls[opening.Wall]
		f := Frame{Origin: wall.A, U: wall.Dir}
		s0, s1 := opening.Offset, opening.Offset+opening.Width
		z0, z1 := opening.Sill, opening.Sill+opening.Height
		o := b.object(fmt.Sprintf("opening:%d", i), opening.Kind, b.cat.Openings[opening.Kind].Name, -1, -1, "")
		o.Wall = opening.Wall
		switch opening.Kind {
		case "window":
			frame, glass := o.mesh("frame"), o.mesh("window_glass")
			const bar, deep = 0.06, 0.07
			t0 := -thick / 2
			frame.Box(f, s0, s1, t0, t0+deep, z0, z0+bar, 0)
			frame.Box(f, s0, s1, t0, t0+deep, z1-bar, z1, 0)
			frame.Box(f, s0, s0+bar, t0, t0+deep, z0+bar, z1-bar, 0)
			frame.Box(f, s1-bar, s1, t0, t0+deep, z0+bar, z1-bar, 0)
			if opening.Width > 1.0 {
				mid := (s0 + s1) / 2
				frame.Box(f, mid-bar/2, mid+bar/2, t0, t0+deep, z0+bar, z1-bar, 0)
			}
			glass.Box(f, s0+bar, s1-bar, t0+deep/2-0.004, t0+deep/2+0.004, z0+bar, z1-bar, FaceLeft|FaceRight|FaceTop|FaceBottom)
			frame.Box(f, s0-0.04, s1+0.04, t0, 0.05, z0-0.025, z0, FaceBack)
		case "door":
			frame, leaf, steel := o.mesh("frame"), o.mesh("door_leaf"), o.mesh("steel")
			const casing, proud = 0.07, 0.015
			frame.Box(f, s0-casing, s0, 0, proud, 0, z1, FaceBack|FaceBottom)
			frame.Box(f, s1, s1+casing, 0, proud, 0, z1, FaceBack|FaceBottom)
			frame.Box(f, s0-casing, s1+casing, 0, proud, z1, z1+casing, FaceBack)
			leaf.Box(f, s0+0.005, s1-0.005, -thick/2, -thick/2+0.04, 0.01, z1-0.005, 0)
			steel.Box(f, s1-0.12, s1-0.02, -thick/2+0.04, -thick/2+0.1, 1.0, 1.025, 0)
		case "radiator":
			metal := o.mesh("radiator")
			depth := b.cat.Openings["radiator"].Depth
			const standoff, fin = 0.04, 0.025
			metal.Box(f, s0, s1, standoff, standoff+depth*0.6, z0, z1, FaceBack)
			for s := s0 + fin; s+fin <= s1; s += 0.08 {
				metal.Box(f, s, s+fin, standoff+depth*0.6, standoff+depth, z0+0.02, z1-0.02, FaceBack)
			}
		case "riser":
			r := opening.Width / 2
			o.mesh("pipe").Cylinder(f.Plan(opening.Offset+r, r+0.02), r, 0, b.spec.Room.Height, 24, FaceTop|FaceBottom)
		}
	}
}

// neighbours says whether a module of a row stands against a placed one before and after it in its run.
func neighbours(all []plan.Placed, p plan.Placed, rows ...string) (bool, bool) {
	var before, after bool
	for _, other := range all {
		if other.Run != p.Run || other.Index == p.Index || !slices.Contains(rows, other.Kind.Row) {
			continue
		}
		before = before || math.Abs(other.S1-p.S0) < plan.Touching
		after = after || math.Abs(other.S0-p.S1) < plan.Touching
	}
	return before, after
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

func sides(before, after bool) int {
	skip := 0
	if before {
		skip |= FaceLeft
	}
	if after {
		skip |= FaceRight
	}
	return skip
}

// modules: every module of every run.
func (b *builder) modules() {
	for _, p := range b.a.Placed {
		f := Frame{Origin: p.Line.Origin, U: p.Line.Dir}
		id := fmt.Sprintf("module:%d:%d", p.Run, p.Index)
		label := p.Name
		switch p.Kind.Row {
		case catalog.RowTall:
			b.tall(f, p, id)
		case catalog.RowFree:
			b.free(f, p, id)
		default:
			b.base(f, p, id, label)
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
			z := z1 - k.Handle.Length/2 - 0.08
			if handleLow {
				z = z0 + k.Handle.Length/2 + 0.08
			}
			handle(sa, sb, z, true, s)
		}
	}
}

// base: a module under the worktop with its plinth, carcass, fronts, worktop and appliance.
func (b *builder) base(f Frame, p plan.Placed, id, label string) {
	k := b.k
	plinth, carcassTop, worktopTop := k.Base.Plinth, k.Base.Plinth+k.Base.Carcass, k.WorktopTop()
	depth := k.Base.Depth
	before, after := neighbours(b.a.Placed, p, catalog.RowBase)
	hiddenSides := sides(before, after) | b.ends(p)
	island := p.Line.Wall == plan.Island
	o := b.object(id, p.Kind.Class, label, p.Run, p.Index, "fronts")
	s0, s1 := p.S0, p.S1
	back := FaceBack
	if island {
		back = 0
	}
	o.box("plinth", f, s0, s1, 0, depth+k.Base.Front-k.Base.PlinthSetback, 0, plinth, FaceBottom|FaceTop, back|hiddenSides)
	switch {
	case p.Kind.Filler:
		b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontPanel, false)
	case p.Holds() == "dishwasher":
		o.box("steel", f, s0+0.003, s1-0.003, 0.02, depth, plinth, carcassTop-0.002, FaceFront|FaceTop|FaceBottom, back|b.ends(p))
	case p.Holds() != "washer":
		o.box("carcass", f, s0, s1, 0, depth, plinth, carcassTop, FaceFront|FaceTop|FaceBottom, back|hiddenSides)
	}
	switch p.Holds() {
	case "dishwasher":
		b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDoors, false) // an integrated panel, opening at the top
	case "washer":
		b.washer(o, f, p)
	case "hob":
		if oven, ok := plan.Also(b.cat, p.Module, "oven"); ok && oven.Place == "under_hob" {
			ovenHeight := oven.Height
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
		case p.Kind.Corner:
			// The door is the usable part; a fixed panel closes the blind part behind the run round the corner.
			usable, blind := geom.Interval{Lo: s0, Hi: s1 - k.Worktop.Depth}, geom.Interval{Lo: s1 - k.Worktop.Depth, Hi: s1}
			if b.a.BlindAtStart(p) {
				usable, blind = geom.Interval{Lo: s0 + k.Worktop.Depth, Hi: s1}, geom.Interval{Lo: s0, Hi: s0 + k.Worktop.Depth}
			}
			b.fronts(o, "fronts", f, p, usable.Lo, usable.Hi, depth, plinth, carcassTop, frontDoors, false)
			b.fronts(o, "fronts", f, p, blind.Lo, blind.Hi, depth, plinth, carcassTop, frontPanel, false)
		case p.Kind.Front == "drawers":
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDrawers, false)
		case p.Kind.Front == "doors":
			b.fronts(o, "fronts", f, p, s0, s1, depth, plinth, carcassTop, frontDoors, false)
		}
	}
	b.worktop(f, p, id, hiddenSides)
}

// worktop: the worktop over a base module, cut out for a sink.
func (b *builder) worktop(f Frame, p plan.Placed, id string, hiddenSides int) {
	k := b.k
	o := b.object(id+":worktop", "worktop", "Worktop", p.Run, p.Index, "worktop")
	z0, z1 := k.Base.Plinth+k.Base.Carcass, k.WorktopTop()
	t0, t1 := k.Worktop.WallGap, k.Worktop.Depth
	back := FaceBack
	if p.Line.Wall == plan.Island {
		t0, back = -plan.IslandBack(b.cat), 0
	}
	if p.Holds() != "sink" {
		o.box("worktop", f, p.S0, p.S1, t0, t1, z0, z1, FaceBottom, back|hiddenSides)
		return
	}
	hole := b.sinkHole(p)
	o.box("worktop", f, p.S0, p.S1, t0, hole.t0, z0, z1, FaceBottom, back|hiddenSides)
	o.box("worktop", f, p.S0, p.S1, hole.t1, t1, z0, z1, FaceBottom, hiddenSides)
	o.box("worktop", f, p.S0, hole.s0, hole.t0, hole.t1, z0, z1, FaceBottom|FaceBack|FaceFront, hiddenSides&FaceLeft)
	o.box("worktop", f, hole.s1, p.S1, hole.t0, hole.t1, z0, z1, FaceBottom|FaceBack|FaceFront, hiddenSides&FaceRight)
}

type rect struct{ s0, s1, t0, t1 float64 }

// sinkHole is where the sink sits in the worktop of its module.
func (b *builder) sinkHole(p plan.Placed) rect {
	sink := plan.Model(b.cat, p.Module)
	width := math.Min(sink.Width, p.S1-p.S0-0.04)
	centre, middle := (p.S0+p.S1)/2, b.k.Worktop.Depth/2+0.02
	return rect{centre - width/2, centre + width/2, middle - sink.Depth/2, middle + sink.Depth/2}
}

// sink: the bowls in the worktop, their rim and the tap.
func (b *builder) sink(f Frame, p plan.Placed, top float64, id string) {
	o := b.object(id+":sink", "sink", "Sink", p.Run, p.Index, "")
	steel := o.mesh("steel")
	sink := plan.Model(b.cat, p.Module)
	hole := b.sinkHole(p)
	const rim, deck, divider = 0.02, 0.004, 0.04
	steel.Box(f, hole.s0-rim, hole.s1+rim, hole.t0-rim, hole.t0, top, top+deck, FaceBottom)
	steel.Box(f, hole.s0-rim, hole.s1+rim, hole.t1, hole.t1+rim, top, top+deck, FaceBottom)
	steel.Box(f, hole.s0-rim, hole.s0, hole.t0, hole.t1, top, top+deck, FaceBottom|FaceFront|FaceBack)
	steel.Box(f, hole.s1, hole.s1+rim, hole.t0, hole.t1, top, top+deck, FaceBottom|FaceFront|FaceBack)
	bowls := []rect{hole}
	if sink.Bowls == 2 {
		mid := (hole.s0 + hole.s1) / 2
		bowls = []rect{{hole.s0, mid - divider/2, hole.t0, hole.t1}, {mid + divider/2, hole.s1, hole.t0, hole.t1}}
		steel.Box(f, mid-divider/2, mid+divider/2, hole.t0, hole.t1, top-sink.Height, top+deck, FaceBack|FaceFront|FaceBottom)
	}
	for _, bowl := range bowls {
		steel.bowl(f, bowl.s0, bowl.s1, bowl.t0, bowl.t1, top-sink.Height, top)
	}
	tap := f.Plan((hole.s0+hole.s1)/2, hole.t0-0.035)
	steel.Cylinder(tap, 0.018, top+deck, top+0.30, 20, FaceBottom)
	steel.Box(f, (hole.s0+hole.s1)/2-0.012, (hole.s0+hole.s1)/2+0.012, hole.t0-0.035, hole.t0+0.16, top+0.28, top+0.305, 0)
}

// bowl adds an open box seen from inside: its bottom and four walls facing in.
func (m *Mesh) bowl(f Frame, s0, s1, t0, t1, z0, z1 float64) {
	p := func(s, t, z float64) Vec3 { return f.At(s, t, z) }
	u, v := f.u(), f.v()
	m.quad(p(s0, t0, z0), p(s1, t0, z0), p(s1, t1, z0), p(s0, t1, z0), Vec3{0, 0, 1}, s0, t0)
	m.quad(p(s1, t0, z0), p(s0, t0, z0), p(s0, t0, z1), p(s1, t0, z1), v, -s1, z0)
	m.quad(p(s0, t1, z0), p(s1, t1, z0), p(s1, t1, z1), p(s0, t1, z1), v.Scale(-1), s0, z0)
	m.quad(p(s0, t1, z0), p(s0, t0, z0), p(s0, t0, z1), p(s0, t1, z1), u, -t1, z0)
	m.quad(p(s1, t0, z0), p(s1, t1, z0), p(s1, t1, z1), p(s1, t0, z1), u.Scale(-1), t0, z0)
}

// hob: the cooktop on the worktop: black glass with zones, or a steel top with burners and grates.
func (b *builder) hob(f Frame, p plan.Placed, top float64, id string) {
	hob := plan.Model(b.cat, p.Module)
	o := b.object(id+":hob", "hob", "Hob", p.Run, p.Index, "")
	centre, middle := (p.S0+p.S1)/2, b.k.Worktop.Depth/2+0.02
	width := math.Min(hob.Width, p.S1-p.S0-0.01)
	s0, s1 := centre-width/2, centre+width/2
	t0, t1 := middle-hob.Depth/2, middle+hob.Depth/2
	b.cooktop(o, f, s0, s1, t0, t1, top, hob)
}

// cooktop draws a hob's top on a surface at height z.
func (b *builder) cooktop(o *Object, f Frame, s0, s1, t0, t1, z float64, hob catalog.Appliance) {
	gas := hob.Fuel == "gas"
	slab := "black_glass"
	if gas {
		slab = "steel"
	}
	const glass = 0.006
	o.mesh(slab).Box(f, s0, s1, t0, t1, z, z+glass, FaceBottom)
	zones := ZonePositions(hob.Zones)
	for i, zone := range zones {
		at := f.Plan(s0+zone[0]*(s1-s0), t0+zone[1]*(t1-t0))
		r := 0.085
		if hob.Zones == 5 && i == 4 || hob.Zones == 2 && i == 0 {
			r = 0.11
		}
		r = math.Min(r, (s1-s0)/4.4)
		if !gas {
			o.mesh("steel").Disc(at, r-0.006, r, z+glass+0.0005, 40, true)
			continue
		}
		o.mesh("black_glass").Cylinder(at, r*0.55, z+glass, z+glass+0.02, 24, FaceBottom)
		grate := r * 1.15
		zg := z + glass + 0.025
		gf := Frame{Origin: at, U: f.U}
		o.mesh("black_glass").Box(gf, -grate, grate, -0.006, 0.006, zg, zg+0.01, 0)
		o.mesh("black_glass").Box(gf, -0.006, 0.006, -grate, grate, zg, zg+0.01, 0)
	}
}

// ZonePositions are where a hob's zones are, as shares of its width (along the run) and depth.
func ZonePositions(zones int) [][2]float64 {
	switch zones {
	case 2:
		return [][2]float64{{0.5, 0.3}, {0.5, 0.72}}
	case 3:
		return [][2]float64{{0.28, 0.3}, {0.28, 0.72}, {0.72, 0.5}}
	case 5:
		return [][2]float64{{0.18, 0.3}, {0.18, 0.72}, {0.82, 0.3}, {0.82, 0.72}, {0.5, 0.5}}
	default:
		return [][2]float64{{0.27, 0.3}, {0.27, 0.72}, {0.73, 0.3}, {0.73, 0.72}}
	}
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
	for _, knob := range []float64{-0.18, 0.18} {
		o.mesh("black_glass").Box(f, mid+knob-0.018, mid+knob+0.018, t+0.004, t+0.022, z1-strip/2-0.018, z1-strip/2+0.018, FaceBack)
	}
}

// washer: a front-loading washing machine under the worktop.
func (b *builder) washer(o *Object, f Frame, p plan.Placed) {
	k := b.k
	washer := plan.Model(b.cat, p.Module)
	front := k.Base.Depth + k.Base.Front
	height := math.Min(washer.Height, k.Base.Plinth+k.Base.Carcass-0.005)
	o.box("enamel", f, p.S0+0.003, p.S1-0.003, front-washer.Depth, front, 0, height, FaceBottom, FaceBack|b.ends(p))
	door := Frame{Origin: f.Plan((p.S0+p.S1)/2, front+0.001), U: f.U}
	centreZ := height * 0.5
	o.mesh("steel").vring(door, centreZ, 0.17, 0.215)
	o.mesh("black_glass").vring(door, centreZ, 0, 0.17)
	o.mesh("steel").Box(f, p.S0+0.04, p.S1-0.04, front, front+0.004, height-0.11, height-0.04, FaceBack)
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
	top, plinth := k.TopLine(), k.Base.Plinth
	depth := k.Tall.Depth - k.Base.Front
	before, after := neighbours(b.a.Placed, p, catalog.RowTall)
	hiddenSides := sides(before, after) | b.ends(p)
	o := b.object(id, p.Kind.Class, p.Name, p.Run, p.Index, "fronts")
	back := FaceBack
	if p.Line.Wall == plan.Island {
		back = 0
	}
	o.box("plinth", f, p.S0, p.S1, 0, depth+k.Base.Front-k.Base.PlinthSetback, 0, plinth, FaceBottom|FaceTop, back|hiddenSides)
	o.box("carcass", f, p.S0, p.S1, 0, depth, plinth, top, FaceFront|FaceBottom, back|hiddenSides)
	switch p.Holds() {
	case "oven":
		oven := plan.Model(b.cat, p.Module)
		z := math.Max(plinth+0.6, k.WorktopTop()-0.1)
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, plinth, z, frontDrawers, false)
		b.oven(f, p, p.S0, p.S1, depth+k.Base.Front, z, z+oven.Height, id)
		z += oven.Height
		if micro, ok := plan.Also(b.cat, p.Module, "microwave"); ok {
			mo := b.object(id+":microwave", "microwave", "Microwave", p.Run, p.Index, "")
			gap := k.Base.Gap
			mo.box("steel", f, p.S0+gap, p.S1-gap, depth, depth+k.Base.Front+0.004, z+gap, z+micro.Height-gap, FaceBack, b.ends(p))
			mo.mesh("black_glass").Box(f, p.S0+0.03, p.S1-0.14, depth+k.Base.Front+0.004, depth+k.Base.Front+0.008, z+0.04, z+micro.Height-0.05, FaceBack)
			z += micro.Height
		}
		if top-z > 0.1 {
			b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, z, top, frontTallDoors, true)
		}
	case "fridge":
		split := plinth + 0.72
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, plinth, split, frontTallDoors, false)
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, split, top, frontTallDoors, true)
	default:
		split := plinth + (top-plinth)*0.62
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, plinth, split, frontTallDoors, false)
		b.fronts(o, "fronts", f, p, p.S0, p.S1, depth, split, top, frontTallDoors, true)
	}
}

// free: a freestanding fridge or cooker.
func (b *builder) free(f Frame, p plan.Placed, id string) {
	const backGap, door = 0.03, 0.045
	if p.Holds() == "fridge" {
		fridge := plan.Model(b.cat, p.Module)
		o := b.object(id, "fridge", "Fridge", p.Run, p.Index, "")
		s0, s1 := p.S0+0.005, p.S1-0.005
		depth, height := fridge.Depth, fridge.Height
		ends := b.ends(p)
		o.box("steel", f, s0, s1, backGap, depth-door, 0.02, height, 0, FaceBack|ends)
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
		handle(s1-0.05, split-0.3, split-0.06)
		handle(s1-0.05, split+0.08, split+0.5)
		return
	}
	hob := plan.Model(b.cat, p.Module)
	o := b.object(id, "oven", "Cooker", p.Run, p.Index, "")
	s0, s1 := p.S0+0.005, p.S1-0.005
	height := hob.Height
	o.box("enamel", f, s0, s1, backGap, hob.Depth, 0, height-0.006, FaceBottom, FaceBack|b.ends(p))
	o.mesh("black_glass").Box(f, s0+0.04, s1-0.04, hob.Depth, hob.Depth+0.006, 0.14, height-0.16, FaceBack)
	o.mesh("steel").Box(f, s0+0.06, s1-0.06, hob.Depth+0.006, hob.Depth+0.036, height-0.2, height-0.185, FaceBack)
	top := b.object(id+":hob", "hob", "Hob", p.Run, p.Index, "")
	b.cooktop(top, f, s0, s1, backGap, hob.Depth, height-0.006, hob)
}

// uppers: the wall modules: wall cabinets, open shelves, hoods.
func (b *builder) uppers() {
	k := b.k
	bottom, top := k.WallBottom(), k.TopLine()
	depth := k.WallCabinet.Depth - k.Base.Front
	for _, unit := range b.a.Uppers {
		f := Frame{Origin: unit.Line.Origin, U: unit.Line.Dir}
		id := fmt.Sprintf("module:%d:%d", unit.Run, unit.Index)
		shelf, hood := unit.Kind.Front == "none" && unit.Holds() == "", unit.Holds() == "hood"
		if shelf {
			o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, "wall_fronts")
			z := bottom + k.WallCabinet.Height*0.45
			o.box("wall_fronts", f, unit.S0, unit.S1, 0, k.WallCabinet.Depth, z, z+k.WallCabinet.Shelf, 0, FaceBack|b.ends(unit))
			continue
		}
		if hood && unit.Kind.Front == "none" {
			b.chimneyHood(f, unit, id)
			continue
		}
		var before, after bool
		for _, other := range b.a.Uppers {
			if other.Run == unit.Run && other.Index != unit.Index && other.Kind.Front != "none" {
				before = before || math.Abs(other.S1-unit.S0) < plan.Touching
				after = after || math.Abs(other.S0-unit.S1) < plan.Touching
			}
		}
		o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, "wall_fronts")
		o.box("carcass", f, unit.S0, unit.S1, 0, depth, bottom, top, FaceFront, FaceBack|sides(before, after)|b.ends(unit))
		low := bottom
		switch unit.Holds() {
		case "hood":
			low = bottom + 0.1
			h := b.object(id+":hood", "hood", "Hood", unit.Run, unit.Index, "")
			h.box("steel", f, unit.S0+0.01, unit.S1-0.01, 0, k.WallCabinet.Depth+0.02, bottom, low, 0, FaceBack)
		case "microwave":
			// The microwave fills the cabinet's bottom, a door above it.
			micro := plan.Model(b.cat, unit.Module)
			low = math.Min(bottom+micro.Height+0.04, top-0.1)
			mo := b.object(id+":microwave", "microwave", "Microwave", unit.Run, unit.Index, "")
			gap := k.Base.Gap
			mo.box("steel", f, unit.S0+gap, unit.S1-gap, depth, depth+k.Base.Front+0.004, bottom+gap, low-gap, FaceBack, b.ends(unit))
			mo.mesh("black_glass").Box(f, unit.S0+0.03, unit.S1-0.14, depth+k.Base.Front+0.004, depth+k.Base.Front+0.008, bottom+0.04, low-0.05, FaceBack)
		}
		b.fronts(o, "wall_fronts", f, unit, unit.S0, unit.S1, depth, low, top, frontDoors, true)
	}
}

// chimneyHood: the canopy over the hob and its chimney up to the ceiling.
func (b *builder) chimneyHood(f Frame, unit plan.Placed, id string) {
	k := b.k
	o := b.object(id, unit.Kind.Class, unit.Name, unit.Run, unit.Index, "")
	centre, width := (unit.S0+unit.S1)/2, unit.S1-unit.S0
	z := k.WorktopTop() + b.hoodAbove(unit)
	o.box("steel", f, centre-width/2, centre+width/2, 0, k.Hood.Depth, z, z+0.05, 0, FaceBack)
	o.box("steel", f, centre-width/2+0.03, centre+width/2-0.03, 0, k.Hood.Depth*0.8, z+0.05, z+k.Hood.Height*0.4, FaceBottom, FaceBack)
	o.box("steel", f, centre-0.14, centre+0.14, 0, 0.25, z+k.Hood.Height*0.4, b.spec.Room.Height, FaceBottom|FaceTop, FaceBack)
}

// hoodAbove is how high above the worktop a chimney hood's lower edge hangs over a stretch of a run: higher
// over a gas hob there.
func (b *builder) hoodAbove(over plan.Placed) float64 {
	for _, p := range b.a.Placed {
		if p.Run == over.Run && p.Holds() == "hob" && p.S0 < over.S1-plan.Touching && p.S1 > over.S0+plan.Touching && plan.Model(b.cat, p.Module).Fuel == "gas" {
			return b.k.Hood.AboveGas
		}
	}
	return b.k.Hood.AboveElectric
}

// chimneyOver says whether a chimney hood hangs over a base module.
func (b *builder) chimneyOver(p plan.Placed) bool {
	for _, unit := range b.a.Uppers {
		if unit.Run == p.Run && unit.Holds() == "hood" && unit.Kind.Front == "none" && unit.S0 < p.S1-plan.Touching && unit.S1 > p.S0+plan.Touching {
			return true
		}
	}
	return false
}

// backsplash: the wall between the worktop and the wall cabinets of the wall runs.
func (b *builder) backsplash() {
	k := b.k
	worktop := k.WorktopTop()
	for _, p := range b.a.Placed {
		if p.Line.Wall == plan.Island || p.Kind.Row != catalog.RowBase {
			continue
		}
		top := k.WallBottom()
		if b.chimneyOver(p) {
			top = worktop + b.hoodAbove(p)
		}
		for _, opening := range b.spec.Room.Openings {
			if opening.Wall == p.Line.Wall && (opening.Kind == "window" || opening.Kind == "door") && p.S1 > opening.Offset && p.S0 < opening.Offset+opening.Width {
				top = math.Min(top, math.Max(worktop, opening.Sill))
			}
		}
		if top-worktop < 0.01 {
			continue
		}
		f := Frame{Origin: p.Line.Origin, U: p.Line.Dir}
		o := b.object(fmt.Sprintf("backsplash:%d:%d", p.Run, p.Index), "backsplash", "Backsplash", p.Run, p.Index, "backsplash")
		o.box("backsplash", f, p.S0, p.S1, 0, 0.006, worktop, top, FaceBottom|FaceLeft|FaceRight, FaceBack)
	}
}

// dining: the table and the chairs.
func (b *builder) dining() {
	k := b.k
	for _, d := range b.a.Dining {
		option := plan.Table(b.cat, b.spec.Items[d.Item])
		o := b.object(fmt.Sprintf("table:%d", d.Item), "table", "Table", -1, -1, "table")
		wood := o.mesh("table")
		height := option.Height
		const top, leg = 0.03, 0.05
		if d.Round {
			centre := d.Table.Centre()
			wood.Cylinder(centre, d.Table.Length/2, height-top, height, 48, 0)
			wood.Cylinder(centre, 0.04, 0.02, height-top, 16, FaceTop|FaceBottom)
			wood.Cylinder(centre, 0.25, 0, 0.02, 32, FaceBottom)
		} else {
			f := Frame{Origin: d.Table.Origin, U: d.Table.Dir}
			wood.Box(f, 0, d.Table.Length, 0, d.Table.Depth, height-top, height, 0)
			const inset = 0.04
			for _, corner := range [][2]float64{{inset, inset}, {d.Table.Length - inset - leg, inset}, {inset, d.Table.Depth - inset - leg}, {d.Table.Length - inset - leg, d.Table.Depth - inset - leg}} {
				wood.Box(f, corner[0], corner[0]+leg, corner[1], corner[1]+leg, 0, height-top, FaceTop|FaceBottom)
			}
		}
		for c, chair := range d.Chairs {
			co := b.object(fmt.Sprintf("chair:%d:%d", d.Item, c), "chair", "Chair", -1, -1, "")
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

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
