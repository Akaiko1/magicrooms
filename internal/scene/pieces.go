package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

// pieces: the things of furniture.yaml, each drawn by its form (catalog.PieceForms) inside the room it takes: enough of
// it to be told from the others. What of it is in a finish of the plan's is an object of its own, so that a click on it
// changes that finish.
func (b *builder) pieces() {
	for _, s := range b.a.Pieces {
		d := piece{Stood: s, b: b, w: s.Box.Length, d: s.Box.Depth, h: s.Z1 - s.Z0, f: Frame{Origin: s.Box.Origin, U: s.Box.Dir}}
		switch made := s.Made; made.Form {
		case "basin":
			d.basin()
		case "basket":
			d.prism("wood", 0, d.h*0.93)
			d.prism("dark_plastic", d.h*0.93, d.h*0.95)
			d.prism("wood", d.h*0.95, d.h)
		case "bath":
			d.bath()
		case "bed":
			d.bed()
		case "bidet":
			d.pan(d.h)
		case "cabinet":
			d.cabinet(0, d.h, made.Front, 0)
		case "chair":
			d.chair()
		case "cot":
			d.cot()
		case "washer", "dryer":
			d.laundry()
		case "heater":
			d.heater()
		case "lamp":
			d.lamp()
		case "mirror":
			d.framed("mirror", 0.02)
		case "picture":
			d.framed("canvas", 0.03)
		case "plant":
			d.plant()
		case "pouf":
			d.prism("dark_plastic", 0, 0.03)
			d.prism("upholstery", 0.03, d.h)
		case "rug":
			d.prism("rug", 0, d.h)
		case "shelf":
			d.box("wood", 0, d.w, 0, d.d, 0, d.h)
		case "shelves":
			d.shelves()
		case "shower":
			d.shower()
		case "sofa":
			d.sofa()
		case "table":
			d.table()
		case "toilet":
			d.toilet()
		case "towel_rail":
			d.towelRail()
		case "tv":
			d.box(made.Body, 0, d.w, 0, d.d*0.8, 0, d.h)
			d.box("black_glass", 0.01, d.w-0.01, d.d*0.8, d.d, 0.015, d.h-0.01)
		case "vanity":
			d.vanity()
		}
	}
}

// piece is a thing of furniture.yaml being drawn: its box, w wide, d deep and h high, from its back on the left at f.
type piece struct {
	plan.Stood
	b       *builder
	f       Frame
	w, d, h float64
}

// of is the object of it that is in a material: its own for each finished surface it shows, one for all the rest.
func (d piece) of(material string) *Object {
	id, surface := fmt.Sprintf("piece:%d", d.Item), ""
	if slices.Contains(d.Made.Shows, material) {
		id, surface = id+":"+material, material
	}
	objects := d.b.scene.Objects
	for i := len(objects) - 1; i >= 0 && objects[i].Item == d.Item; i-- {
		if objects[i].ID == id {
			return objects[i]
		}
	}
	o := d.b.object(id, d.Made.Class, d.Made.Name, -1, -1, surface)
	o.Item = d.Item
	return o
}

func (d piece) mesh(material string) *Mesh { return d.of(material).mesh(material) }

// side is a stretch along it, at its other side where it is mirrored.
func (d piece) side(s0, s1 float64) (float64, float64) {
	if d.Mirrored {
		return d.w - s1, d.w - s0
	}
	return s0, s1
}

// box is a part of it, in metres from its left, its back and its bottom.
func (d piece) box(material string, s0, s1, t0, t1, z0, z1 float64) {
	s0, s1 = d.side(s0, s1)
	d.mesh(material).Box(d.f, s0, s1, t0, t1, d.Z0+z0, d.Z0+z1, 0)
}

// column is an upright part of an oval section round a point of it.
func (d piece) column(material string, s, t, across, deep, z0, z1 float64) {
	s, _ = d.side(s, s)
	d.mesh(material).Column(Frame{Origin: d.f.Plan(s, t), U: d.f.U}, across, deep, d.Z0+z0, d.Z0+z1, geom.EllipseCorners/2, 0)
}

// prism is a part of its own outline (a convex one: a sofa's l is drawn in boxes), from one height to another.
func (d piece) prism(material string, z0, z1 float64) {
	d.of(material).prism(material, d.Outline, d.Z0+z0, d.Z0+z1, never, true, true)
}

// rod is a round bar across it, or out from its back.
func (d piece) rod(material string, s0, s1, t, z, r float64) {
	s0, s1 = d.side(s0, s1)
	d.mesh(material).Rod(d.f, s0, s1, t, d.Z0+z, r, 12)
}
func (d piece) rodOut(material string, s, t0, t1, z, r float64, segments int) {
	s, _ = d.side(s, s)
	d.mesh(material).Rod(Frame{Origin: d.f.Plan(s, 0), U: d.f.U.Left()}, t0, t1, 0, d.Z0+z, r, segments)
}

// hollow is a tub: a box of a material open at its top, with walls so thick and a bottom so far down.
func (d piece) hollow(material, within string, s0, s1, t0, t1, z0, z1, wall, deep float64) {
	s0, s1 = d.side(s0, s1)
	m, low, top := d.mesh(material), d.Z0+z0, d.Z0+z1
	m.Box(d.f, s0, s1, t0, t1, low, top, FaceTop)
	for _, rim := range [][4]float64{{s0, s1, t0, t0 + wall}, {s0, s1, t1 - wall, t1}, {s0, s0 + wall, t0 + wall, t1 - wall}, {s1 - wall, s1, t0 + wall, t1 - wall}} {
		m.Box(d.f, rim[0], rim[1], rim[2], rim[3], low, top, allFaces&^FaceTop)
	}
	d.mesh(within).bowl(d.f, s0+wall, s1-wall, t0+wall, t1-wall, top-deep, top)
}

// tap is a tap standing at a point of it, its spout coming forward.
func (d piece) tap(s, t, z float64) {
	d.column("steel", s, t, 0.02, 0.02, z, z+0.14)
	d.box("steel", s-0.012, s+0.012, t, t+0.13, z+0.115, z+0.14)
}

func (d piece) basin() {
	d.hollow(d.Made.Body, d.Made.Body, 0, d.w, 0, d.d, d.h-0.16, d.h, 0.04, 0.12)
	d.column(d.Made.Body, d.w/2, d.d*0.45, d.w*0.16, d.d*0.2, 0, d.h-0.16)
	d.tap(d.w/2, 0.035, d.h)
}

func (d piece) vanity() {
	const top = 0.03
	d.cabinet(0, d.h-top, d.Made.Front, FaceTop) // open to the basin
	// The basin sunk in the middle of its top.
	along, out, _ := d.Bowl()
	s0, s1, t0, t1 := along.Lo, along.Hi, out.Lo, out.Hi
	for _, slab := range [][4]float64{{0, d.w, 0, t0}, {0, d.w, t1, d.d}, {0, s0, t0, t1}, {s1, d.w, t0, t1}} {
		d.box("worktop", slab[0], slab[1], slab[2], slab[3], d.h-top, d.h)
	}
	d.mesh(d.Made.Body).bowl(d.f, s0, s1, t0, t1, d.Z1-0.13, d.Z1)
	d.tap(d.w/2, d.d*0.12, d.h)
}

func (d piece) bath() {
	const wall, bottom = 0.06, 0.12
	if d.Made.Shape == catalog.ShapeRectangle {
		d.hollow(d.Made.Body, d.Made.Body, 0, d.w, 0, d.d, 0, d.h, wall, d.h-bottom)
	} else {
		m, f := d.mesh(d.Made.Body), Frame{Origin: d.Box.Centre(), U: d.f.U}
		m.Column(f, d.w/2, d.d/2, d.Z0, d.Z1, geom.EllipseCorners, FaceTop)
		m.ring(f, d.w/2-wall, d.d/2-wall, d.w/2, d.d/2, d.Z1, geom.EllipseCorners, true)
		m.well(f, d.w/2-wall, d.d/2-wall, d.Z0+bottom, d.Z1, geom.EllipseCorners)
	}
	d.tap(d.w/2, wall/2, d.h)
}

// pan is the bowl of a toilet or a bidet: up to a height, its front round.
func (d piece) pan(top float64) {
	body, round := d.Made.Body, math.Min(d.w/2, d.d/2)
	d.box(body, d.w*0.18, d.w*0.82, 0, d.d-round, 0, top-0.04)
	d.column(body, d.w/2, d.d-round, d.w*0.34, round*0.8, 0, top-0.04)
	d.box(body, d.w*0.04, d.w*0.96, 0, d.d-round, top-0.04, top)
	m, f := d.mesh(body), Frame{Origin: d.f.Plan(d.w/2, d.d-round), U: d.f.U}
	m.Column(f, d.w*0.46, round, d.Z0+top-0.04, d.Z0+top, geom.EllipseCorners, 0)
}

func (d piece) toilet() {
	if d.Hangs() {
		d.pan(d.h)
		return
	}
	seat := math.Min(0.42, d.h*0.55)
	d.pan(seat)
	d.box(d.Made.Body, d.w*0.02, d.w*0.98, 0, math.Min(0.18, d.d*0.3), seat, d.h-0.03)
	d.box(d.Made.Body, 0, d.w, 0, math.Min(0.19, d.d*0.32), d.h-0.03, d.h)
	d.box("steel", d.w/2-0.03, d.w/2+0.03, 0.06, 0.12, d.h, d.h+0.005)
}

// shower: its tray and glass round it, but along a wall.
func (d piece) shower() {
	const tray, glass = 0.06, 0.012
	d.prism(d.Made.Body, 0, tray)
	atWall := func(a, b geom.Vec2) bool {
		return slices.ContainsFunc(d.b.a.Walls, func(w plan.Wall) bool {
			return geom.SegmentDist(a, w.A, w.B) < plan.InsideFurniture+0.03 && geom.SegmentDist(b, w.A, w.B) < plan.InsideFurniture+0.03
		})
	}
	for i, a := range d.Outline {
		b := d.Outline[(i+1)%len(d.Outline)]
		if a.Dist(b) < 1e-6 || atWall(a, b) {
			continue
		}
		f := Frame{Origin: a, U: b.Sub(a).Unit()}
		d.mesh("shower_glass").Box(f, 0, a.Dist(b), 0, glass, d.Z0+tray, d.Z1-0.02, 0)
		d.mesh("steel").Box(f, 0, a.Dist(b), 0, glass, d.Z1-0.02, d.Z1, 0)
	}
	middle := math.Min(d.w, d.d) / 2
	d.box("steel", middle-0.012, middle+0.012, 0, 0.024, 0.9, d.h-0.06)
	d.box("steel", middle-0.012, middle+0.012, 0, 0.30, d.h-0.08, d.h-0.06)
	d.column("steel", middle, 0.30, 0.1, 0.1, d.h-0.1, d.h-0.08)
}

// laundry: a washing machine or a dryer, or one on the other where it is as high as two.
func (d piece) laundry() {
	const two = 1.3
	machines := 1
	if d.h > two {
		machines = 2
	}
	high := d.h / float64(machines)
	for i := range machines {
		z := high * float64(i)
		d.box(d.Made.Body, 0.003, d.w-0.003, 0, d.d-0.004, z, z+high-0.004)
		d.b.porthole(d.of("steel"), Frame{Origin: d.f.Plan(d.w/2, d.d-0.003), U: d.f.U}, d.Z0+z+high*0.48, math.Min(0.215, d.w*0.42))
		d.box("steel", 0.04, d.w-0.04, d.d-0.004, d.d, z+high-0.11, z+high-0.04)
		if d.Made.Form == "dryer" || i > 0 { // the drawer of the water it takes out
			d.box("dark_plastic", d.w*0.12, d.w*0.45, d.d-0.004, d.d-0.001, z+high-0.1, z+high-0.05)
		}
	}
}

func (d piece) heater() {
	d.column(d.Made.Body, d.w/2, d.d/2, d.w/2, d.d/2, 0.05, d.h)
	d.box("black_glass", d.w*0.35, d.w*0.65, d.d-0.03, d.d, d.h*0.2, d.h*0.2+0.06)
	for _, s := range []float64{0.38, 0.62} {
		d.column("pipe", d.w*s, d.d/2, 0.011, 0.011, 0, 0.05)
	}
}

func (d piece) towelRail() {
	r := math.Min(0.015, d.d/4)
	out := d.d - r
	for _, s := range []float64{r, d.w - r} {
		d.column(d.Made.Body, s, out, r, r, 0, d.h)
		for _, z := range []float64{0.06, d.h - 0.06} {
			d.rodOut(d.Made.Body, s, 0, out, z, r*0.6, 8)
		}
	}
	bars := max(2, int(math.Round(d.h/0.1)))
	for i := range bars {
		d.rod(d.Made.Body, r, d.w-r, out, 0.04+(d.h-0.08)*float64(i)/float64(bars-1), r*0.8)
	}
}

// framed: a mirror or a picture in its wooden frame, round where it is.
func (d piece) framed(material string, rim float64) {
	if d.Made.Shape == catalog.ShapeRound {
		r := d.w / 2
		d.rodOut("wood", r, 0, d.d*0.8, r, r, geom.EllipseCorners)
		d.rodOut(material, r, d.d*0.8, d.d, r, math.Max(r-rim, r/2), geom.EllipseCorners)
		return
	}
	rim = math.Min(rim, math.Min(d.w, d.h)/4)
	d.box("wood", 0, d.w, 0, d.d*0.8, 0, d.h)
	d.box(material, rim, d.w-rim, d.d*0.8, d.d, rim, d.h-rim)
}

// cabinet: a chest, a wardrobe, a TV stand, a bedside table, what a basin stands on: all in the finish of its fronts,
// on a plinth where it stands on the floor, from z0 to z1 of it; its carcass open at some of its faces.
func (d piece) cabinet(z0, z1 float64, kind string, open int) {
	base := d.b.k.Base
	const doorWide, drawerWide, slideWide = 0.60, 1.20, 1.10 // the widest one of each is before there are more of them
	low, front := z0, d.d-base.Front
	if !d.Hangs() {
		low = z0 + math.Min(0.06, (z1-z0)*0.12)
		d.box("plinth", 0.01, d.w-0.01, 0, front-0.03, z0, low)
	}
	if kind == "sliding" {
		front -= base.Front
	}
	d.mesh("fronts").Box(d.f, 0, d.w, 0, front, d.Z0+low, d.Z0+z1, open)
	// face is one of its fronts, off its neighbours by the gap between fronts.
	face := func(s0, s1, t, za, zb float64) {
		d.box("fronts", s0+base.Gap/2, s1-base.Gap/2, t, t+base.Front, za+base.Gap/2, zb-base.Gap/2)
		if kind == "mirror" {
			d.box("mirror", s0+base.Gap/2+0.004, s1-base.Gap/2-0.004, t+base.Front, t+base.Front+0.002, za+base.Gap/2+0.004, zb-base.Gap/2-0.004)
		}
	}
	split := func(widest float64) (int, float64) {
		n := max(1, int(math.Ceil(d.w/widest-1e-6)))
		return n, d.w / float64(n)
	}
	handle := d.b.k.Handle
	switch kind {
	case "drawers":
		across, wide := split(drawerWide)
		rows := max(1, d.Made.Drawers)
		high := (z1 - low) / float64(rows)
		for i := range across {
			for row := range rows {
				s, z := wide*float64(i), low+high*float64(row)
				face(s, s+wide, front, z, z+high)
				long := math.Min(handle.Length, wide*0.5)
				d.box("steel", s+(wide-long)/2, s+(wide+long)/2, front+base.Front, front+base.Front+math.Min(handle.Standoff, 0.02), z+high-math.Min(0.045, high*0.3)-handle.Thickness, z+high-math.Min(0.045, high*0.3))
			}
		}
	case "sliding":
		across, wide := split(slideWide)
		across = max(across, 2)
		wide = d.w / float64(across)
		for i := range across { // every other one behind the first, each a little over the next
			face(wide*float64(i), wide*float64(i+1), front+base.Front*float64(1-i%2), low, z1)
		}
	default: // doors, a mirror cabinet's too
		across, wide := split(doorWide)
		for i := range across {
			s := wide * float64(i)
			face(s, s+wide, front, low, z1)
			if kind != "doors" {
				continue
			}
			at := s + wide - 0.04 // by the edge it opens at: the middle of a pair
			if i%2 == 1 {
				at = s + 0.04
			}
			long := math.Min(handle.Length, (z1-low)*0.4)
			middle := math.Min((low+z1)/2, math.Max(low+long, 1.05-d.Z0))
			d.box("steel", at-handle.Thickness/2, at+handle.Thickness/2, front+base.Front, front+base.Front+math.Min(handle.Standoff, 0.02), middle-long/2, middle+long/2)
		}
	}
}

func (d piece) shelves() {
	const board, back, apart = 0.022, 0.008, 0.36
	d.box("wood", 0, board, 0, d.d, 0, d.h)
	d.box("wood", d.w-board, d.w, 0, d.d, 0, d.h)
	d.box("wood", board, d.w-board, 0, back, 0, d.h)
	rows := max(1, int(math.Round((d.h-board)/apart)))
	bays := max(1, int(math.Ceil(d.w/1.0-1e-6)))
	for i := range rows + 1 {
		z := math.Max(0.05*float64(1-min(i, 1)), (d.h-board)*float64(i)/float64(rows))
		d.box("wood", board, d.w-board, back, d.d, z, z+board)
	}
	for i := 1; i < bays; i++ {
		s := d.w * float64(i) / float64(bays)
		d.box("wood", s-board/2, s+board/2, back, d.d-0.004, 0.05, d.h-board)
	}
}

// Of a bed: how high its frame and its mattress are, and how thick its head.
const (
	bedFrame    = 0.28
	bedMattress = 0.20
	bedHead     = 0.07
)

func (d piece) bed() {
	const foot, side = 0.10, 0.03
	frame := math.Min(bedFrame, d.h*0.5)
	top := math.Min(frame+bedMattress, d.h)
	for _, at := range [][2]float64{{0.05, 0.05}, {d.w - 0.11, 0.05}, {0.05, d.d - 0.11}, {d.w - 0.11, d.d - 0.11}} {
		d.box("wood", at[0], at[0]+0.06, at[1], at[1]+0.06, 0, foot)
	}
	d.box("wood", 0, d.w, bedHead, d.d, foot, frame)
	d.box("upholstery", 0, d.w, 0, bedHead, foot, d.h)
	d.box("bedding", side, d.w-side, bedHead, d.d-side, frame, top)
	// The duvet a little over the mattress, the pillows at the head of it.
	pillows := 1
	if d.w >= 1.35 {
		pillows = 2
	}
	d.box("bedding", side/2, d.w-side/2, bedHead+0.55, d.d-side/2, top-0.12, top+0.04)
	wide := (d.w - 2*side) / float64(pillows)
	for i := range pillows {
		s := side + wide*float64(i)
		d.box("bedding", s+0.05, s+wide-0.05, bedHead+0.05, bedHead+0.45, top, top+0.10)
	}
}

func (d piece) cot() {
	const post, bar, apart = 0.04, 0.014, 0.09
	for _, at := range [][2]float64{{0, 0}, {d.w - post, 0}, {0, d.d - post}, {d.w - post, d.d - post}} {
		d.box("wood", at[0], at[0]+post, at[1], at[1]+post, 0, d.h)
	}
	low := d.h * 0.3
	for _, z := range [][2]float64{{low, low + 0.04}, {d.h - 0.04, d.h}} {
		for _, rail := range [][4]float64{{post, d.w - post, 0.01, 0.03}, {post, d.w - post, d.d - 0.03, d.d - 0.01}, {0.01, 0.03, post, d.d - post}, {d.w - 0.03, d.w - 0.01, post, d.d - post}} {
			d.box("wood", rail[0], rail[1], rail[2], rail[3], z[0], z[1])
		}
	}
	bars := func(length float64, at func(along float64)) {
		n := max(1, int(math.Round((length-2*post)/apart)))
		for i := 1; i < n; i++ {
			at(post + (length-2*post)*float64(i)/float64(n))
		}
	}
	bars(d.w, func(s float64) {
		for _, t := range []float64{0.02, d.d - 0.02} {
			d.box("wood", s-bar/2, s+bar/2, t-bar/2, t+bar/2, low+0.04, d.h-0.04)
		}
	})
	bars(d.d, func(t float64) {
		for _, s := range []float64{0.02, d.w - 0.02} {
			d.box("wood", s-bar/2, s+bar/2, t-bar/2, t+bar/2, low+0.04, d.h-0.04)
		}
	})
	d.box("bedding", post, d.w-post, post, d.d-post, low, low+0.12)
}

// sofa: a sofa, a corner sofa or an armchair: its back along the wall and, of a corner one, along its arm's outer side.
func (d piece) sofa() {
	const foot, gap = 0.05, 0.008
	seat, deep := math.Min(0.43, d.h*0.55), d.Made.Depth
	back := math.Min(0.22, deep*0.25)
	rest := math.Min(0.18, d.w*0.18) // an arm rest
	high := math.Min(d.h, seat+0.18)
	corner := d.d > deep+1e-6
	d.box("dark_plastic", 0.05, d.w-0.05, 0.05, deep-0.05, 0, foot)
	d.box("upholstery", 0, d.w, 0, deep, foot, seat-0.14)
	d.box("upholstery", 0, d.w, 0, back, seat-0.14, d.h)
	d.box("upholstery", 0, rest, back, deep, seat-0.14, high)
	end := d.w - rest
	if corner {
		end = d.w - back
		d.box("dark_plastic", d.w-deep+0.05, d.w-0.05, deep, d.d-0.05, 0, foot)
		d.box("upholstery", d.w-deep, d.w, deep, d.d, foot, seat-0.14)
		d.box("upholstery", d.w-back, d.w, back, d.d, seat-0.14, d.h)
	} else {
		d.box("upholstery", d.w-rest, d.w, back, deep, seat-0.14, high)
	}
	// Its cushions side by side, each no wider than one sits on.
	to := end
	if corner {
		to = d.w - deep
		d.box("upholstery", to+gap, end-gap, back, d.d-gap, seat-0.14, seat)
	}
	n := max(1, int(math.Round((to-rest)/0.75)))
	for i := range n {
		wide := (to - rest) / float64(n)
		s := rest + wide*float64(i)
		d.box("upholstery", s+gap, s+wide-gap, back, deep-gap, seat-0.14, seat)
		d.box("upholstery", s+gap, s+wide-gap, back, back+0.12, seat, d.h-0.06)
	}
}

func (d piece) chair() {
	seat, middle := d.Made.Seat, d.d*0.55
	d.box("upholstery", 0.02, d.w-0.02, d.d*0.1, d.d, seat-0.06, seat)
	d.box("upholstery", d.w*0.1, d.w*0.9, 0, d.d*0.1, seat+0.05, d.h)
	d.box("dark_plastic", d.w*0.45, d.w*0.55, 0.02, d.d*0.1, seat-0.06, seat+0.05)
	d.column("steel", d.w/2, middle, 0.025, 0.025, 0.06, seat-0.06)
	d.column("dark_plastic", d.w/2, middle, d.w*0.42, d.d*0.42, 0, 0.05)
}

// table: its top in its own shape, on the legs the plan has it on.
func (d piece) table() {
	d.prism("wood", d.h-d.Made.Under, d.h)
	for _, leg := range d.TableLegs(d.b.cat) {
		d.of("wood").prism("wood", leg, d.Z0, d.Z1-d.Made.Under, never, false, false)
	}
	if d.Made.Shape != catalog.ShapeRectangle {
		d.column("wood", d.w/2, d.d/2, d.w*0.28, d.d*0.28, 0, 0.02)
	}
}

func (d piece) lamp() {
	const shade = 0.30
	r := d.w / 2
	d.column(d.Made.Body, r, d.d/2, r*0.75, d.d*0.375, 0, 0.025)
	d.column(d.Made.Body, r, d.d/2, 0.012, 0.012, 0.025, d.h-shade)
	d.column("lampshade", r, d.d/2, r, d.d/2, d.h-shade, d.h)
}

func (d piece) plant() {
	pot := math.Min(0.35, d.h*0.32)
	r, t := d.w/2, d.d/2
	d.column(d.Made.Body, r, t, r*0.62, t*0.62, 0, pot)
	// Its leaves in three rounds: the widest low, one beside and one over it.
	high := d.h - pot
	for _, leaf := range [][5]float64{{0, 0, 1, 0, 0.62}, {-0.22, 0.12, 0.72, 0.28, 0.86}, {0.14, -0.1, 0.62, 0.48, 1}} {
		f := Frame{Origin: d.f.Plan(r*(1+leaf[0]), t*(1+leaf[1])), U: d.f.U}
		d.mesh("leaves").Ball(f, r*leaf[2], t*leaf[2], d.Z0+pot+high*leaf[3]-0.02, d.Z0+pot+high*leaf[4], 16)
	}
}
