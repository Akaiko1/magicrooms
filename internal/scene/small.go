package scene

import (
	"fmt"
	"math"

	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

// smalls: the small appliances, each drawn by its shape (catalog.SmallShapes) inside the box of its sizes: enough of it
// to be told from the others.
func (b *builder) smalls() {
	for _, small := range b.a.Smalls {
		made := plan.Furniture(b.cat, b.spec.Items[small.Item])
		o := b.object(fmt.Sprintf("small:%d", small.Item), b.cat.ItemClass(plan.ItemSmall, made.ID), made.Name, -1, -1, "")
		o.Item = small.Item
		d := drawn{o: o, body: made.Body, f: Frame{Origin: small.Box.Origin, U: small.Box.Dir}, w: made.Width, d: made.Depth, h: made.Height, z: small.Z0}
		switch made.Shape {
		case "basket":
			d.basket(made.Doors)
		case "oven":
			d.oven()
		case "lid":
			d.lid()
		case "pot":
			d.pot()
		case "jug":
			d.jug()
		case "blender":
			d.blender()
		case "toaster":
			d.toaster()
		case "coffee":
			d.coffee()
		case "mixer":
			d.mixer()
		case "lamp":
			d.lamp()
		case "vase":
			d.vase()
		}
	}
}

// drawn is a small appliance being drawn: its box, w wide, d deep and h high, stands at f with its bottom at z.
type drawn struct {
	o          *Object
	body       string
	f          Frame
	w, d, h, z float64
}

// box is a part of it in a material, each edge a share of its box, 0 to 1, from its left, its back and its bottom.
func (d drawn) box(material string, s0, s1, t0, t1, z0, z1 float64) {
	d.o.mesh(material).Box(d.f, s0*d.w, s1*d.w, t0*d.d, t1*d.d, d.z+z0*d.h, d.z+z1*d.h, 0)
}

// round is an upright part of an oval section, its middle and its half sizes shares of its box.
func (d drawn) round(material string, s, t, across, deep, z0, z1 float64) {
	f := Frame{Origin: d.f.Plan(s*d.w, t*d.d), U: d.f.U}
	d.o.mesh(material).Column(f, across*d.w, deep*d.d, d.z+z0*d.h, d.z+z1*d.h, geom.EllipseCorners/2, 0)
}

// basket: an air fryer, its baskets side by side in its front, each with a handle, the panel over them.
func (d drawn) basket(n int) {
	d.box(d.body, 0, 1, 0, 0.88, 0, 1)
	d.box("black_glass", 0.06, 0.94, 0.88, 0.89, 0.72, 0.94)
	for i := range n {
		lo, hi := float64(i)/float64(n)+0.03, float64(i+1)/float64(n)-0.03
		d.box(d.body, lo, hi, 0.88, 0.91, 0.08, 0.68)
		middle := (lo + hi) / 2
		d.box("steel", middle-0.06, middle+0.06, 0.91, 1, 0.4, 0.5)
	}
}

// oven: a microwave or a mini oven, a glass door in its front and its knobs beside it.
func (d drawn) oven() {
	d.box(d.body, 0, 1, 0, 0.94, 0.03, 1)
	d.box("black_glass", 0.03, 0.74, 0.94, 0.96, 0.1, 0.93)
	d.box("steel", 0.7, 0.72, 0.96, 1, 0.18, 0.85)
	for _, z := range []float64{0.3, 0.65} {
		d.box("dark_plastic", 0.82, 0.92, 0.94, 0.97, z, z+0.14)
	}
	for _, s := range []float64{0.05, 0.89} {
		d.box("dark_plastic", s, s+0.06, 0.06, 0.88, 0, 0.03)
	}
}

// lid: a bread maker, its lid with a window over its pan.
func (d drawn) lid() {
	d.box(d.body, 0, 1, 0, 1, 0, 0.82)
	d.box("dark_plastic", 0.03, 0.68, 0.04, 0.96, 0.82, 1)
	d.box("black_glass", 0.72, 0.97, 0.1, 0.9, 0.82, 0.84)
}

// pot: a multicooker, its lid and the panel in its front.
func (d drawn) pot() {
	d.round(d.body, 0.5, 0.48, 0.5, 0.48, 0, 0.8)
	d.round("dark_plastic", 0.5, 0.48, 0.46, 0.44, 0.8, 0.95)
	d.box("steel", 0.42, 0.58, 0.4, 0.56, 0.95, 1)
	d.box("black_glass", 0.3, 0.7, 0.9, 1, 0.15, 0.6)
}

// jug: a kettle on its base, its spout at its left and its handle at its right.
func (d drawn) jug() {
	d.round("dark_plastic", 0.42, 0.5, 0.33, 0.5, 0, 0.08)
	d.round(d.body, 0.42, 0.5, 0.31, 0.47, 0.08, 0.9)
	d.round("dark_plastic", 0.42, 0.5, 0.26, 0.4, 0.9, 1)
	d.box(d.body, 0, 0.16, 0.4, 0.6, 0.74, 0.88)
	d.box("dark_plastic", 0.7, 1, 0.42, 0.58, 0.8, 0.9)
	d.box("dark_plastic", 0.91, 1, 0.42, 0.58, 0.25, 0.8)
}

// blender: a glass jug on its motor.
func (d drawn) blender() {
	d.box(d.body, 0.08, 0.92, 0.08, 0.92, 0, 0.32)
	d.box("steel", 0.4, 0.6, 0.92, 1, 0.1, 0.22)
	d.round("window_glass", 0.5, 0.5, 0.34, 0.34, 0.32, 0.92)
	d.round("dark_plastic", 0.5, 0.5, 0.36, 0.36, 0.92, 1)
	d.box("dark_plastic", 0.82, 0.94, 0.44, 0.56, 0.42, 0.85)
}

// toaster: two slots along it, its lever at its right end.
func (d drawn) toaster() {
	d.box(d.body, 0, 0.94, 0, 1, 0.05, 0.98)
	d.box("dark_plastic", 0.03, 0.91, 0.06, 0.94, 0, 0.05)
	for _, t := range []float64{0.22, 0.6} {
		d.box("dark_plastic", 0.1, 0.84, t, t+0.18, 0.98, 1)
	}
	d.box("dark_plastic", 0.94, 1, 0.4, 0.6, 0.6, 0.72)
}

// coffee: a coffee machine, its head over the tray a cup stands on.
func (d drawn) coffee() {
	d.box(d.body, 0, 1, 0, 0.62, 0, 1)
	d.box(d.body, 0, 1, 0.62, 0.92, 0.6, 1)
	d.box("black_glass", 0.08, 0.92, 0.92, 0.93, 0.68, 0.94)
	d.box("steel", 0.35, 0.65, 0.7, 0.86, 0.48, 0.6)
	d.box("steel", 0.02, 0.98, 0.62, 1, 0, 0.12)
}

// lamp: a table lamp, its shade on its foot.
func (d drawn) lamp() {
	d.round(d.body, 0.5, 0.5, 0.3, 0.3, 0, 0.06)
	d.round(d.body, 0.5, 0.5, 0.14, 0.14, 0.06, 0.45)
	d.round("steel", 0.5, 0.5, 0.03, 0.03, 0.45, 0.5)
	d.round("lampshade", 0.5, 0.5, 0.5, 0.5, 0.5, 1)
}

// vase: a vase with a few sprigs.
func (d drawn) vase() {
	d.round(d.body, 0.5, 0.5, 0.3, 0.3, 0, 0.4)
	d.round(d.body, 0.5, 0.5, 0.18, 0.18, 0.4, 0.55)
	d.round("leaves", 0.5, 0.5, 0.32, 0.32, 0.6, 0.8)
	d.round("leaves", 0.5, 0.5, 0.48, 0.48, 0.8, 0.95)
	d.round("leaves", 0.5, 0.5, 0.05, 0.05, 0.55, 0.6)
}

// mixer: a stand mixer, its head over its bowl.
func (d drawn) mixer() {
	d.box(d.body, 0.1, 0.9, 0, 1, 0, 0.1)
	d.box(d.body, 0.28, 0.72, 0.02, 0.3, 0.1, 0.68)
	d.box(d.body, 0.24, 0.76, 0, 0.92, 0.68, 1)
	d.box("steel", 0.44, 0.56, 0.62, 0.7, 0.5, 0.68)
	d.round("steel", 0.5, 0.66, math.Min(0.5, 0.34*d.d/d.w), 0.34, 0.1, 0.52)
}
