package scene

import (
	"testing"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

func TestDifferentBaseHeights(t *testing.T) {
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := plan.NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	if err != nil {
		t.Fatal(err)
	}
	spec.Room.Openings = nil
	spec.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{
		{Kind: "drawers", At: 0.6, Width: 0.6},
		{Kind: "cooking_oven", At: 1.2, Width: 0.6, Height: cat.Kitchen.Sizes.Base.Height[0]},
	}}}
	a := plan.Analyse(cat, spec)
	// The taller slab has an exposed right end. The smaller oven must fit above the plinth.
	end, oven := false, false
	for _, o := range Build(cat, spec, a).Objects {
		for _, mesh := range o.Meshes {
			for i := 0; i < len(mesh.Positions); i += 3 {
				if o.Class == "worktop" && o.Index == 0 && !mesh.Unseen && mesh.Normals[i] == 1 {
					end = true
				}
				if o.Class == "oven" {
					oven = true
					if z := mesh.Positions[i+2]; z < float32(cat.Kitchen.Base.Plinth) || z > float32(a.Placed[1].Slab().Z0) {
						t.Fatalf("oven vertex outside the cabinet at z=%g", z)
					}
				}
			}
		}
	}
	if !end || !oven {
		t.Errorf("visible worktop end: %t, oven: %t", end, oven)
	}
}

// Through the thickness of the slab each side of a bowl has just one face.
// A worktop edge or a second steel face there would fight the bowl for depth.
func TestSinkCutout(t *testing.T) {
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	for _, sink := range []plan.Module{
		{Kind: "sink", Model: "single_60", At: 0.9, Width: 0.6},
		{Kind: "sink", Model: "double_80", At: 0.9, Width: 0.8},
	} {
		spec, err := plan.NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		if err != nil {
			t.Fatal(err)
		}
		spec.Room.Openings = nil
		spec.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{sink}}}
		a := plan.Analyse(cat, spec)
		p := a.Placed[0]
		mid := float32((p.Slab().Z0 + p.Slab().Z1) / 2)
		// Wall A runs along X. Count triangles crossing mid-height by the
		// plane they lie in (constant X or Y), including the divider.
		planes := [2]map[float32]int{{}, {}}
		for _, o := range Build(cat, spec, a).Objects {
			if o.Class != "worktop" && o.Class != "sink" {
				continue
			}
			for _, mesh := range o.Meshes {
				v := mesh.Positions
				for i := 0; i < len(mesh.Indices); i += 3 {
					a, b, c := 3*mesh.Indices[i], 3*mesh.Indices[i+1], 3*mesh.Indices[i+2]
					if min(v[a+2], v[b+2], v[c+2]) >= mid || max(v[a+2], v[b+2], v[c+2]) <= mid {
						continue
					}
					for axis := range uint32(2) {
						if v[a+axis] == v[b+axis] && v[a+axis] == v[c+axis] {
							planes[axis][v[a+axis]]++
						}
					}
				}
			}
		}
		check := func(axis int, edge float64, want int) {
			if got := planes[axis][float32(edge)]; got != want {
				t.Errorf("%s at %c=%f: got %d triangles, want %d", sink.Model, "xy"[axis], edge, got, want)
			}
		}
		hole, n := plan.OnTop(cat, p), plan.Model(cat, sink).Bowls
		check(1, hole.T0, 2*n)
		check(1, hole.T1, 2*n)
		for _, bowl := range hole.Bowls(n) {
			check(0, bowl.S0, 2)
			check(0, bowl.S1, 2)
		}
	}
}

// Every face of every unit and every thing of furniture is wound counter-clockwise as seen from where its normal points:
// a renderer that draws front faces alone leaves out one wound the other way.
func TestFacesOut(t *testing.T) {
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	inside := map[string]bool{}
	check := func(name string, spec *plan.Spec) {
		for _, o := range Build(cat, spec, plan.Analyse(cat, spec)).Objects {
			for _, m := range o.Meshes {
				at := func(values []float32, i uint32) Vec3 {
					return Vec3{float64(values[3*i]), float64(values[3*i+1]), float64(values[3*i+2])}
				}
				for i := 0; i < len(m.Indices); i += 3 {
					a, b, c := at(m.Positions, m.Indices[i]), at(m.Positions, m.Indices[i+1]), at(m.Positions, m.Indices[i+2])
					u, v, n := b.Sub(a), c.Sub(a), at(m.Normals, m.Indices[i])
					if u.Cross(v).Dot(n) < -1e-9 {
						inside[name+": "+o.ID+", "+m.Material] = true
					}
				}
			}
		}
	}
	empty := func(space string) *plan.Spec {
		spec, err := plan.NewSpec(cat, space, "rectangle")
		if err != nil {
			t.Fatal(err)
		}
		spec.Room.Openings = nil
		return spec
	}
	for _, module := range cat.Modules {
		width := 0.9
		if len(module.Widths) > 0 {
			width = module.Widths[0]
		}
		spec := empty(catalog.SpaceKitchen)
		spec.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{{Kind: module.ID, At: 0.9, Width: width}}}}
		check(module.ID, spec)
	}
	for _, kind := range cat.Appliances.Keys {
		if _, item := catalog.ItemSurfaces[kind]; !item {
			continue
		}
		space := catalog.SpaceKitchen
		if kind == catalog.KindPiece {
			space = "living_room"
		}
		for _, option := range cat.Appliances.Values[kind].Options {
			for _, shape := range append([]string{""}, option.Shapes...) {
				for _, mirror := range []bool{false, true} {
					spec := empty(space)
					spec.Items = []plan.Item{{Kind: kind, Model: option.ID, Shape: shape, Mirror: mirror, X: 1.8, Y: 1.4, Angle: 90}}
					check(option.ID+" "+shape, spec)
				}
			}
		}
	}
	for name := range inside {
		t.Error("wound the other way: " + name)
	}
}
