package export

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"maps"
	"math"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

func kitchen(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	t.Helper()
	return arranged(t, plan.LayoutL)
}

func arranged(t *testing.T, layout string) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	t.Helper()
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := plan.NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	if err != nil {
		t.Fatal(err)
	}
	spec.Layout = layout
	plan.Arrange(cat, spec)
	a := plan.Analyse(cat, spec)
	return cat, spec, a, scene.Build(cat, spec, a)
}

// room is a room of a kind as it is arranged, its corners given or as it comes with none.
func room(space string, outline geom.Polygon) func(*testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	return func(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
		cat, _, _, _ := kitchen(t)
		shape := "rectangle"
		if outline != nil {
			shape = catalog.ShapeCustom
		}
		spec, err := plan.NewSpec(cat, space, shape)
		if err != nil {
			t.Fatal(err)
		}
		if outline != nil {
			spec.Room.Outline = outline
			for i, wall := range plan.Walls(spec.Room) { // a door, and a window across, as wide as their walls let them be
				if i < len(spec.Room.Openings) {
					o := &spec.Room.Openings[i]
					o.Wall, o.Width = i, math.Min(o.Width, wall.Length-0.1)
					o.Offset = (wall.Length - o.Width) / 2
				}
			}
		}
		plan.Arrange(cat, spec)
		a := plan.Analyse(cat, spec)
		return cat, spec, a, scene.Build(cat, spec, a)
	}
}

// The GLB keeps to glTF 2.0: its chunks, buffer views inside the buffer, accessors inside their views,
// indices below their vertex count, POSITION bounds, a class on every node, the textures embedded.
func TestGLB(t *testing.T) {
	cat, _, _, sc := kitchen(t)
	var out bytes.Buffer
	if err := GLB(cat, sc, &out); err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	header := make([]uint32, 5)
	_ = binary.Read(bytes.NewReader(data), binary.LittleEndian, header)
	if header[0] != glbMagic || header[1] != 2 || int(header[2]) != len(data) || header[4] != chunkJSON {
		t.Fatalf("header %x", header)
	}
	var doc struct {
		Nodes []struct {
			Extras struct{ Class string } `json:"extras"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
				Indices    int            `json:"indices"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			BufferView, Count int
			Type              string
			Min, Max          []float64
		} `json:"accessors"`
		BufferViews []struct{ ByteOffset, ByteLength int } `json:"bufferViews"`
		Images      []struct{ BufferView int }             `json:"images"`
	}
	if err := json.Unmarshal(data[20:20+header[3]], &doc); err != nil {
		t.Fatal(err)
	}
	bin := data[28+header[3]:]
	for i, view := range doc.BufferViews {
		if view.ByteOffset+view.ByteLength > len(bin) || view.ByteOffset%4 != 0 {
			t.Errorf("view %d outside the buffer or unaligned", i)
		}
	}
	width := map[string]int{"SCALAR": 4, "VEC2": 8, "VEC3": 12}
	for i, accessor := range doc.Accessors {
		if accessor.Count*width[accessor.Type] > doc.BufferViews[accessor.BufferView].ByteLength {
			t.Errorf("accessor %d past its view", i)
		}
	}
	for _, mesh := range doc.Meshes {
		for _, p := range mesh.Primitives {
			vertices := doc.Accessors[p.Attributes["POSITION"]].Count
			if position := doc.Accessors[p.Attributes["POSITION"]]; len(position.Min) != 3 || len(position.Max) != 3 {
				t.Error("POSITION without bounds")
			}
			indices := doc.Accessors[p.Indices]
			view := doc.BufferViews[indices.BufferView]
			for k := range indices.Count {
				if int(binary.LittleEndian.Uint32(bin[view.ByteOffset+4*k:])) >= vertices {
					t.Fatalf("an index past the %d vertices", vertices)
				}
			}
		}
	}
	classes := map[string]bool{}
	for _, node := range doc.Nodes {
		if cat.Class(node.Extras.Class).Key == "" {
			t.Errorf("a node of no class: %q", node.Extras.Class)
		}
		classes[node.Extras.Class] = true
	}
	for _, want := range []string{"sink", "hob", "fridge", "worktop", "base_cabinet", "wall_cabinet", "wall", "floor"} {
		if !classes[want] {
			t.Errorf("no %s in the model", want)
		}
	}
	for _, image := range doc.Images {
		view := doc.BufferViews[image.BufferView]
		if !bytes.HasPrefix(bin[view.ByteOffset:], []byte{0xFF, 0xD8}) {
			t.Error("an embedded image that is not a JPEG")
		}
	}
	if len(doc.Images) == 0 {
		t.Error("no textures embedded, though the default finishes have some")
	}
}

// The cloud: as dense as asked, the same every time, each class of the kitchen in it, textured surfaces
// in their texture's colours; PLY and XYZ hold every point.
func TestCloud(t *testing.T) {
	cat, spec, a, sc := kitchen(t)
	const spacing = 0.02
	one, err := Sample(cat, sc, spacing, 1)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := Sample(cat, sc, spacing, 1)
	if one.Len() != two.Len() || !slices.Equal(one.Positions, two.Positions) || !slices.Equal(one.Colours, two.Colours) {
		t.Fatal("the same scene and seed gave other points")
	}
	floor := a.Outline.Area() / (spacing * spacing)
	if n := float64(one.Len()); n < 2*floor || n > 12*floor {
		t.Errorf("%d points for a floor of %.0f at this spacing", one.Len(), floor)
	}
	present := map[uint8]bool{}
	floorColours := map[[3]uint8]bool{}
	floorID := uint8(cat.Class("floor").ID)
	for i, class := range one.Classes {
		present[class] = true
		if class == floorID {
			floorColours[[3]uint8(one.Colours[3*i:3*i+3])] = true
		}
	}
	for _, key := range []string{"floor", "wall", "sink", "hob", "fridge", "worktop", "table", "chair"} {
		if !present[uint8(cat.Class(key).ID)] {
			t.Errorf("no %s points", key)
		}
	}
	if spec.Finishes["floor"].Texture != "" && len(floorColours) < 50 {
		t.Errorf("a textured floor in %d colours", len(floorColours))
	}
	var ply, xyz bytes.Buffer
	if err := PLY(cat, one, &ply); err != nil {
		t.Fatal(err)
	}
	head := ply.String()[:strings.Index(ply.String(), "end_header\n")+len("end_header\n")]
	if !strings.Contains(head, fmt.Sprintf("element vertex %d\n", one.Len())) || ply.Len() != len(head)+28*one.Len() {
		t.Errorf("PLY of %d bytes for %d points", ply.Len(), one.Len())
	}
	if err := XYZ(one, &xyz); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(xyz.String(), "\n"); lines != one.Len() {
		t.Errorf("XYZ of %d lines for %d points", lines, one.Len())
	}
}

// A textured floor with a colour of its own comes out in that colour on average, in the model's embedded
// image and in the cloud, and no other texture changes.
func TestRecolouredTexture(t *testing.T) {
	cat, spec, a, _ := kitchen(t)
	images := func() map[string][]byte {
		var out bytes.Buffer
		if err := GLB(cat, scene.Build(cat, spec, a), &out); err != nil {
			t.Fatal(err)
		}
		return embedded(t, out.Bytes())
	}
	before := images()
	asked := [3]float64{0x3a, 0x5a, 0x8c}
	finish := spec.Finishes["floor"]
	finish.Colour = "#3a5a8c"
	spec.Finishes["floor"] = finish
	if err := spec.Check(cat); err != nil {
		t.Fatal(err)
	}
	after := images()
	// light is a channel in linear light near enough to average in.
	light := func(v float64) float64 { return math.Pow(v/255, 2.2) }
	same := func(what string, sum [3]float64, n int) {
		for c := range 3 {
			if got := 255 * math.Pow(sum[c]/float64(n), 1/2.2); math.Abs(got-asked[c]) > 6 {
				t.Errorf("%s: channel %d is %.0f on average, %.0f asked", what, c, got, asked[c])
			}
		}
	}
	if after[finish.Texture] == nil {
		t.Fatal("the model has no image of the floor")
	}
	for id, data := range after {
		if id != finish.Texture {
			if !bytes.Equal(data, before[id]) {
				t.Errorf("the floor's colour changed the texture %s", id)
			}
			continue
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		var sum [3]float64
		size := img.Bounds().Size()
		for y := range size.Y {
			for x := range size.X {
				r, g, b, _ := img.At(x, y).RGBA()
				for c, v := range []uint32{r, g, b} {
					sum[c] += light(float64(v >> 8))
				}
			}
		}
		same("the model's floor", sum, size.X*size.Y)
		if p, q := img.At(0, 0), img.At(size.X/2, size.Y/3); p == q {
			t.Error("the recoloured floor has lost its grain")
		}
	}
	cloud, err := Sample(cat, scene.Build(cat, spec, a), 0.02, 1)
	if err != nil {
		t.Fatal(err)
	}
	var sum [3]float64
	n := 0
	for i, class := range cloud.Classes {
		if int(class) == cat.Class("floor").ID {
			n++
			for c := range 3 {
				sum[c] += light(float64(cloud.Colours[3*i+c]))
			}
		}
	}
	if n == 0 {
		t.Fatal("the cloud has no points on the floor")
	}
	same("the cloud's floor", sum, n)
}

// embedded are a GLB's images by their names.
func embedded(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	length := binary.LittleEndian.Uint32(data[12:])
	var doc struct {
		BufferViews []struct{ ByteOffset, ByteLength int } `json:"bufferViews"`
		Images      []struct {
			BufferView int
			Name       string
		} `json:"images"`
	}
	if err := json.Unmarshal(data[20:20+length], &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, image := range doc.Images {
		view := doc.BufferViews[image.BufferView]
		out[image.Name] = data[28+int(length)+view.ByteOffset:][:view.ByteLength]
	}
	return out
}

// furnished is the planner's kitchen with what it never places itself: an arch, a door opening out with its
// hinges at the far end, a boiler, a unit of its own sizes off the wall, a corner bench, an oval table and a half-moon
// bar counter, its back to wall C, on legs of its own.
func furnished(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	t.Helper()
	cat, spec, _, _ := kitchen(t)
	for i := range spec.Room.Openings {
		if door := &spec.Room.Openings[i]; door.Kind == "door" {
			door.Hinge, door.Swing = plan.HingeEnd, plan.SwingOut
		}
	}
	arch := cat.Openings["arch"]
	spec.Room.Openings = append(spec.Room.Openings, plan.Opening{Kind: "arch", Wall: 3, Offset: 0.3, Width: arch.Width, Height: arch.Height, Rise: arch.Rise},
		// A double socket behind the fridge standing free, for its plug, half as wide again as high (the ratio a hair
		// under 1.5 in floating point); a switch by the door; a single socket by the arch, a third wider than high.
		plan.Opening{Kind: "socket", Wall: 1, Offset: 0.6, Width: 0.15, Height: 0.1, Sill: 0.3},
		plan.Opening{Kind: "switch", Wall: 0, Offset: 1.15, Width: 0.08, Height: 0.08, Sill: 0.86},
		plan.Opening{Kind: "socket", Wall: 3, Offset: 1.5, Width: 0.16, Height: 0.12, Sill: 0.3},
		plan.Opening{Kind: "socket", Wall: 3, Offset: 1.8, Width: 0.222, Height: 0.08, Sill: 0.32, Gangs: []string{"socket", "socket", "switch"}})
	posts := 3
	spec.Runs = []plan.Run{
		{Wall: 1, Modules: []plan.Module{{Kind: "fridge", Width: 0.8, Depth: 0.73, At: 0.3, Gap: 0.1}, {Kind: "boiler", Width: 0.4, At: 1.3}}},
		{Wall: plan.Island, Origin: &plan.Point{X: 1.2, Y: 1.9}, Modules: []plan.Module{{Kind: "fridge", Width: 0.6}}},
	}
	spec.Items = []plan.Item{
		{Kind: plan.ItemBench, Model: "nook_150", X: 2.6, Y: 0.7},
		{Kind: plan.ItemDining, Model: "nook_90", Shape: catalog.ShapeOval, X: 2.6, Y: 0.8, Angle: 30},
		{Kind: plan.ItemBar, Model: "bar_arc_160", X: 1.8, Y: 2.4, Angle: 180, Legs: &posts, Leg: "post"},
		{Kind: plan.ItemSmall, Model: "air_fryer", X: 2.6, Y: 0.8, Angle: 30}, // on the table
		{Kind: plan.ItemSmall, Model: "kettle", X: 1.2, Y: 2.6, Angle: 180},   // on the bar counter, at wall C
	}
	if err := spec.Check(cat); err != nil {
		t.Fatal(err)
	}
	a := plan.Analyse(cat, spec)
	return cat, spec, a, scene.Build(cat, spec, a)
}

// A block of sockets and switches is one of each kind on the plan, taken by the room round them, and how many where there
// are several; each piece of its frame is of its own class for the point cloud, and all of them the one opening's.
func TestBlock(t *testing.T) {
	cat, spec, a, sc := furnished(t)
	block := slices.IndexFunc(spec.Room.Openings, func(o plan.Opening) bool { return len(o.Gangs) > 1 })
	drawing := Plan(cat, spec, a, true)
	_, drawing, _ = strings.Cut(drawing, fmt.Sprintf(`data-opening="%d"><title>Socket and light switch, wall D</title><polygon class="way"`, block))
	drawing, _, _ = strings.Cut(drawing, "</g>")
	if symbols, counts := strings.Count(drawing, `class="symbol"`), strings.Count(drawing, `class="count"`); symbols != 4 || counts != 1 || !strings.Contains(drawing, ">2</text>") {
		t.Errorf("%d lines and %d counts, want 4 and one, 2: %s", symbols, counts, drawing)
	}
	var classes []string
	for _, o := range sc.Objects {
		if o.Opening == block {
			classes = append(classes, o.Class)
		}
	}
	if !slices.Equal(classes, []string{"socket", "switch"}) {
		t.Errorf("a block of the classes %v", classes)
	}
}

// Plates one over another on a wall step into the room on the plan, 180 mm at a time, the lowest where it is: a socket
// over another, and a switch over both; one beside them, one at the same place of another wall and a plate further along
// stay at the wall. On wall C a socket in a niche 180 mm deep over one under the niche is a step from it already: at the
// niche's back; one more over it, a step into the room from the lower one.
func TestStackedPlates(t *testing.T) {
	cat, spec, _, _ := kitchen(t)
	plate := func(kind string, wall int, offset, sill float64) plan.Opening {
		return plan.Opening{Kind: kind, Wall: wall, Offset: offset, Width: 0.08, Height: 0.08, Sill: sill}
	}
	spec.Room.Openings = []plan.Opening{plate("socket", 0, 1, 1.06), plate("socket", 0, 1, 0.3), plate("switch", 0, 1.05, 1.4),
		plate("socket", 1, 1, 0.3), plate("socket", 0, 1.2, 0.3), plate("switch", 0, 1.5, 0.86),
		{Kind: "niche", Wall: 2, Offset: 0.5, Width: 1, Height: 1, Sill: 1, Depth: 0.18}, plate("socket", 2, 0.9, 0.3), plate("socket", 2, 0.9, 1.2), plate("switch", 2, 0.9, 1.6)}
	in, want := stacked(cat, spec, cup, 0.18), []float64{0.18, 0, 0.36, 0, 0, 0, 0, 0, -0.18, 0.18}
	got := make([]float64, len(want))
	for i := range got {
		got[i] = math.Round(in[i]*1000) / 1000
	}
	if !slices.Equal(got, want) {
		t.Errorf("into the room %v, want %v", got, want)
	}
}

// The plan draws every module as a group the page can pick, the triangle and the walls' letters; each wall
// with a run has an elevation of the faces facing the room.
func TestDrawings(t *testing.T) {
	for _, example := range []struct {
		name  string
		build func(*testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene)
		want  []string // what its plan or an elevation draws besides
	}{
		{"arranged", kitchen, nil},
		{"in one run", func(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
			return arranged(t, plan.LayoutStraight)
		}, []string{`<polygon class="triangle"`}},
		{"with a narrow triangle", func(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
			cat, spec, _, _ := kitchen(t)
			spec.Items, spec.Runs = nil, []plan.Run{
				{Wall: 0, Modules: []plan.Module{{Kind: "sink", Width: 0.6, At: 0.9}, {Kind: "cooking", Width: 0.6, At: 1.6}, {Kind: "wall_cabinet", Width: 0.6, At: 0.9}}},
				{Wall: 2, Modules: []plan.Module{{Kind: "fridge", Width: 0.6, At: 1.7}}},
			}
			a := plan.Analyse(cat, spec)
			return cat, spec, a, scene.Build(cat, spec, a)
		}, []string{`<polygon class="triangle"`}},
		// The radiator under wall C's window is under the half-moon's top: dashed over it, to pick.
		{"furnished", furnished, []string{`data-item="2"><title>Bar counter<`, `<ellipse class="table"`, `<circle class="upper"`, `<polyline class="overhang"`, `<polygon class="way"`,
			`<g class="opening" data-opening="2"><polygon class="overhang"`, `<g class="opening socket" data-opening="5">`, `<g class="opening switch" data-opening="6">`,
			`<g class="item small-item" data-item="3"><title>Air fryer</title>`, `<g class="face-group" data-run="-1" data-index="-1" data-opening="-1" data-item="4"><title>Kettle<`}},
		{"furnished, measured from the right", func(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
			cat, spec, _, _ := furnished(t)
			spec.MeasureFrom = plan.MeasureRight
			a := plan.Analyse(cat, spec)
			return cat, spec, a, scene.Build(cat, spec, a)
		}, nil},
		{"with corner units of two walls and a blind one on the wall", func(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
			cat, spec, a, _ := kitchen(t)
			at := a.Walls[0].Length - 0.9
			spec.Items, spec.Runs = nil, []plan.Run{
				{Wall: 0, Modules: []plan.Module{{Kind: "corner_l", Width: 0.9, At: at}, {Kind: "wall_corner_diagonal", Width: 0.6, At: at + 0.3}, {Kind: "drawers", Width: 0.6, At: at - 0.6}}},
				{Wall: 1, Modules: []plan.Module{{Kind: "doors", Width: 0.6, At: 0.9}, {Kind: "wall_corner", Width: 0.6, At: a.Walls[1].Length - 0.6}}},
			}
			a = plan.Analyse(cat, spec)
			return cat, spec, a, scene.Build(cat, spec, a)
		}, nil},
		// Rooms of furniture: arranged, their things drawn on the plan and at their walls, one of the walls' own at any angle.
		{"a bathroom", room("bathroom", nil), []string{`<title>Bathtub<`, `<title>Mirror<`, `<title>Heated towel rail<`}},
		{"a living room of its own shape", room("living_room", geom.Polygon{{X: 0, Y: 0}, {X: 5.2, Y: 0}, {X: 6, Y: 2.4}, {X: 4.1, Y: 4.6}, {X: 0.4, Y: 4}}), []string{`<title>Sofa<`, `<title>TV<`}},
		{"a bedroom in a triangle", room("bedroom", geom.Polygon{{X: 0, Y: 0}, {X: 6, Y: 0}, {X: 0, Y: 5}}), []string{`<title>Double bed<`}},
		{"a kitchen of as many walls as there may be", room(catalog.SpaceKitchen, geom.Circle(geom.Vec2{X: 3, Y: 3}, 3, catalog.MostWalls)), nil},
	} {
		t.Run(example.name, func(t *testing.T) { checkDrawings(t, example.build, example.want) })
	}
}

// atWall says whether the back of a thing of furniture is at a wall, as this test reckons it.
func atWall(w plan.Wall, piece plan.Stood) bool {
	local := piece.Box.Origin.Sub(w.A)
	return !piece.Lies() && math.Abs(local.Dot(w.Normal)) < 1e-6 && w.Dir.Dot(piece.Box.Dir) > 1-1e-6 && local.Dot(w.Dir) > -1e-6 && local.Dot(w.Dir) < w.Length
}

// standsAt are the walls a unit stands at, as this test reckons them: its own, and of a corner unit of two walls the one
// round the corner at the end of its own it stands at.
func standsAt(a *plan.Analysis, p plan.Placed) []int {
	if p.Line.Wall == plan.Island {
		return nil
	}
	walls, n := []int{p.Line.Wall}, len(a.Walls)
	switch {
	case !p.Kind.TwoWalls():
	case math.Abs(p.S1-a.Walls[p.Line.Wall].Length) < 1e-6:
		walls = append(walls, (p.Line.Wall+1)%n)
	case math.Abs(p.S0) < 1e-6:
		walls = append(walls, (p.Line.Wall+n-1)%n)
	}
	return walls
}

func checkDrawings(t *testing.T, build func(*testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene), want []string) {
	cat, spec, a, sc := build(t)
	drawing := Plan(cat, spec, a, true)
	all, wide := drawing, 0 // the units wide enough for their width
	for _, placed := range a.Placed {
		if placed.S1-placed.S0 >= minLabelled {
			wide++
		}
	}
	// A unit's distances to its wall's ends are shown when it is selected, one unit's at a time: each read with the rest.
	units := unitDims.FindAllString(drawing, -1)
	rest := unitDims.ReplaceAllString(drawing, "")
	if sizes := legible(t, rest); spec.Room.Outline == nil && (sizes["0"] == 0 || sizes["90"] == 0) || sizes["width"] != wide || sizes["triangle"] != map[bool]int{true: 3}[a.Triangle != nil] {
		t.Errorf("sizes the plan is without: %v", sizes)
	}
	walled := 0 // a corner unit at two walls has its distances to the ends of both, shown together
	for _, p := range slices.Concat(a.Placed, a.Uppers) {
		walled += len(standsAt(a, p))
	}
	for _, piece := range a.Pieces {
		if slices.ContainsFunc(a.Walls, func(w plan.Wall) bool { return atWall(w, piece) }) {
			walled++
		}
	}
	if len(units) != walled {
		t.Errorf("%d units' distances to the walls for %d units' stretches at the walls", len(units), walled)
	}
	shown := map[string]string{}
	for _, unit := range units {
		key := regexp.MustCompile(`data-dims="([^"]*)"`).FindStringSubmatch(unit)[1]
		shown[key] += unit
	}
	for _, together := range shown {
		legible(t, rest+together)
	}
	sheet := Plan(cat, spec, a, false)
	legible(t, sheet) // a sheet has the running rows where the page has the units'
	all += sheet
	// The page's sheet leaves out its running rows, shown at its asking; the one that takes them in is wider.
	view, asked := boxOf(drawing, "viewBox"), boxOf(drawing, "data-asked")
	if len(asked) != 4 || !(asked[0] < view[0] && asked[1] < view[1] && asked[0]+asked[2] > view[0]+view[2] && asked[1]+asked[3] > view[1]+view[3]) {
		t.Errorf("the sheet with the running rows %v does not take in the page's %v", asked, view)
	}
	if strings.Contains(sheet, "data-asked") {
		t.Error("a sheet for a file shows what it has: nothing at its asking")
	}
	if groups := strings.Count(drawing, `class="module-group"`); groups != len(a.Placed) {
		t.Errorf("%d module groups for %d modules", groups, len(a.Placed))
	}
	if groups := strings.Count(drawing, `class="module-group upper-group"`); groups != len(a.Uppers) || groups == 0 && len(spec.Runs) > 0 {
		t.Errorf("%d wall module groups for %d wall modules", groups, len(a.Uppers))
	}
	for i := range spec.Items {
		if !regexp.MustCompile(fmt.Sprintf(`class="item( [a-z-]+)*" data-item="%d"`, i)).MatchString(drawing) {
			t.Errorf("the plan does not draw the %s", spec.Items[i].Kind)
		}
	}
	if strings.Contains(drawing, `class="triangle"`) != (a.Triangle != nil) || !strings.Contains(drawing, `class="drawing"`) {
		t.Error("no work triangle, or no root class for the drawing's styles")
	}
	for i := range a.Walls {
		elevation := Elevation(cat, spec, a, sc, i)
		// Each unit at a wall is drawn on the elevation of every wall it stands at: a corner unit's on both of its own.
		for _, unit := range slices.Concat(a.Placed, a.Uppers) {
			if slices.Contains(standsAt(a, unit), i) && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-run="%d" data-index="%d" `, unit.Run, unit.Index)) {
				t.Errorf("the elevation of wall %s does not draw the %s standing at it", plan.WallName(i), unit.Kind.Name)
			}
		}
		all += elevation
		sizes := legible(t, elevation)
		run := slices.IndexFunc(spec.Runs, func(r plan.Run) bool { return r.Wall == i })
		if run >= 0 && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-run="%d"`, run)) {
			t.Errorf("wall %s has a run but its elevation none of its faces", plan.WallName(i))
		}
		if sizes["side"] == 0 || sizes["0"] == 0 { // how far each edge is from the corner, on every wall
			t.Errorf("sizes the elevation of wall %s is without: %v", plan.WallName(i), sizes)
		}
		// A bar counter is drawn on the elevation of a wall its top comes up to, as this test reckons it: a corner of its
		// top within the brackets' reach of the wall, between its ends; its stools, which stand free, on none.
		for _, bar := range a.Bars {
			w, near := a.Walls[i], false
			for _, p := range bar.Outline {
				local := p.Sub(w.A)
				near = near || local.Dot(w.Normal) <= cat.Kitchen.Bar.Bracket.Reach && local.Dot(w.Dir) >= 0 && local.Dot(w.Dir) <= w.Length
			}
			if drawn := strings.Contains(elevation, fmt.Sprintf(`data-item="%d"><title>%s<`, bar.Item, cat.Class("bar").Name)); drawn != near {
				t.Errorf("the elevation of wall %s draws the bar counter %v, its top at the wall %v", plan.WallName(i), drawn, near)
			}
		}
		// A thing of furniture is drawn on the elevation of the wall its back is at.
		for _, piece := range a.Pieces {
			if atWall(a.Walls[i], piece) && !strings.Contains(elevation, fmt.Sprintf(`data-item="%d"><title>`, piece.Item)) {
				t.Errorf("the elevation of wall %s does not draw the %s at it", plan.WallName(i), piece.Made.Name)
			}
		}
		if strings.Contains(elevation, "<title>"+cat.Class("stool").Name+"<") {
			t.Errorf("the elevation of wall %s draws a bar stool", plan.WallName(i))
		}
		// The page selects a door or a window clicked on an elevation by its group's id. A socket or a switch is sized
		// by its middle, along the wall from the corner the plan measures from and up from the floor.
		for k, opening := range spec.Room.Openings {
			if opening.Wall == i && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-run="-1" data-index="-1" data-opening="%d"`, k)) {
				t.Errorf("the %s %d on wall %s has no face group of its own on the elevation", opening.Kind, k, plan.WallName(i))
			}
			if opening.Wall != i || cat.Openings[opening.Kind].Clear != catalog.ClearPlate {
				continue
			}
			size := func(metres float64) string { return fmt.Sprintf(">%d</text>", int(math.Round(metres*1000))) }
			along := a.Walls[i].Length - opening.Offset - opening.Width/2 // from its left corner as seen from the room
			if spec.MeasureFrom == plan.MeasureRight {
				along = opening.Offset + opening.Width/2
			}
			if !strings.Contains(elevation, size(along)) || !strings.Contains(elevation, size(opening.Sill+opening.Height/2)) {
				t.Errorf("the elevation of wall %s does not size the %s %d by its middle", plan.WallName(i), opening.Kind, k)
			}
		}
	}
	for _, shape := range want {
		if !strings.Contains(all, shape) {
			t.Errorf("no drawing has the %s", shape)
		}
	}
}

var unitDims = regexp.MustCompile(`<g class="unit-dims" data-dims="[^"]*">.*?</g>`)

// boxOf is a box a drawing's root gives in an attribute (x, y, width, height), none when it gives none.
func boxOf(drawing, attribute string) []float64 {
	found := regexp.MustCompile(`<svg [^>]*` + attribute + `="([^"]*)"`).FindStringSubmatch(drawing)
	if found == nil {
		return nil
	}
	var box []float64
	for _, field := range strings.Fields(found[1]) {
		v, _ := strconv.ParseFloat(field, 64)
		box = append(box, v)
	}
	return box
}

var text = regexp.MustCompile(`<text class="(dim-text|triangle-text|size)( side)?" x="([-\d.]+)" y="([-\d.]+)"(?: transform="rotate\(([-\d.]+)[^"]*")?[^>]*>(-?\d+)</text>`)

// legible finds two sizes written one way on a drawing that run into one another: their digits are 0.6 of the text's
// height wide, and half a digit between them keeps them apart. It returns how many there are of each kind: along the
// drawing (0), up its side (90), beside their line (side), in the units, of the triangle.
func legible(t *testing.T, drawing string) map[string]int {
	t.Helper()
	const height = 78.0
	type size struct{ along, across, half float64 }
	seen, kinds := map[string][]size{}, map[string]int{}
	for _, m := range text.FindAllStringSubmatch(drawing, -1) {
		x, _ := strconv.ParseFloat(m[3], 64)
		y, _ := strconv.ParseFloat(m[4], 64)
		turn, _ := strconv.ParseFloat(m[5], 64)
		sin, cos := math.Sincos(turn * math.Pi / 180)
		own := size{x*cos + y*sin, y*cos - x*sin, float64(len(m[6])) * 0.3 * height}
		way := strconv.Itoa(int(math.Abs(math.Round(turn))) % 180)
		kind := way
		switch {
		case m[2] != "":
			own.along += own.half // it starts at its place, the others have their middle there
			kind = "side"
		case m[1] == "triangle-text":
			kind = "triangle"
		case m[1] == "size":
			kind = "width"
		}
		kinds[kind]++
		for _, o := range seen[way] {
			if math.Abs(o.across-own.across) < height && math.Abs(o.along-own.along) < o.half+own.half+0.3*height {
				t.Errorf("%s runs into the size beside it at %.0f, %.0f", m[6], x, y)
			}
		}
		seen[way] = append(seen[way], own)
	}
	return kinds
}

// A cabinet against a wall is closed from behind, so that the cutaway shows it whole, but no scanner sees
// its back: the cloud has no points there.
func TestClosedAgainstTheWall(t *testing.T) {
	cat, spec, a, sc := kitchen(t)
	intoWall := func(normal, wallNormal [3]float64) bool {
		return normal[0]*-wallNormal[0]+normal[1]*-wallNormal[1] > 0.99
	}
	for _, o := range sc.Objects {
		if o.Run < 0 || spec.Runs[o.Run].Wall == plan.Island || !(strings.HasPrefix(o.ID, "module:") && strings.Count(o.ID, ":") == 2 || strings.HasSuffix(o.ID, ":worktop") || strings.HasPrefix(o.ID, "backsplash:")) {
			continue
		}
		wall := a.Walls[spec.Runs[o.Run].Wall]
		back := false
		for _, m := range o.Meshes {
			for i := 0; i+2 < len(m.Normals); i += 3 {
				if intoWall([3]float64{float64(m.Normals[i]), float64(m.Normals[i+1]), float64(m.Normals[i+2])}, [3]float64{wall.Normal.X, wall.Normal.Y, 0}) {
					back = back || m.Unseen
				}
			}
		}
		if !back {
			t.Errorf("%s (%s) is open towards the wall", o.ID, o.Label)
		}
	}
	cloud, err := Sample(cat, sc, 0.02, 1)
	if err != nil {
		t.Fatal(err)
	}
	furniture := map[uint8]bool{}
	for _, key := range []string{"base_cabinet", "tall_cabinet", "wall_cabinet", "worktop", "backsplash", "fridge", "dishwasher", "washer", "hood", "oven", "microwave"} {
		furniture[uint8(cat.Class(key).ID)] = true
	}
	for i, class := range cloud.Classes {
		if !furniture[class] {
			continue
		}
		at := [2]float64{float64(cloud.Positions[3*i]), float64(cloud.Positions[3*i+1])}
		normal := [3]float64{float64(cloud.Normals[3*i]), float64(cloud.Normals[3*i+1]), float64(cloud.Normals[3*i+2])}
		for w, wall := range a.Walls {
			off := (at[0]-wall.A.X)*wall.Normal.X + (at[1]-wall.A.Y)*wall.Normal.Y
			if math.Abs(off) < 0.01 && intoWall(normal, [3]float64{wall.Normal.X, wall.Normal.Y, 0}) {
				t.Fatalf("a %s point on the back against wall %s at %v", cat.Classes[class].Key, plan.WallName(w), at)
			}
		}
	}
	// Nor is any inside a bar counter's top: where two of the half-moon's parts meet, where a pipe goes through it to
	// the ceiling.
	cat, spec, _, _ = furnished(t)
	spec.Items[2].Leg = "ceiling_pipe"
	a = plan.Analyse(cat, spec)
	if cloud, err = Sample(cat, scene.Build(cat, spec, a), 0.01, 1); err != nil {
		t.Fatal(err)
	}
	bar, barID := a.Bars[0], uint8(cat.Class("bar").ID)
	for i, class := range cloud.Classes {
		at, z := geom.Vec2{X: float64(cloud.Positions[3*i]), Y: float64(cloud.Positions[3*i+1])}, float64(cloud.Positions[3*i+2])
		if class != barID || z < bar.Under+0.002 || z > bar.Height-0.002 || !geom.Polygon(bar.Outline).Contains(at) {
			continue
		}
		if edgeDist(bar.Outline, at) > 0.002 {
			t.Fatalf("a point inside the bar counter's top at %v, %.3f high", at, z)
		}
	}
}

// edgeDist is how far a point is from the edge of an outline.
func edgeDist(outline []geom.Vec2, point geom.Vec2) float64 {
	far := math.Inf(1)
	for i, p := range outline {
		far = math.Min(far, geom.SegmentDist(point, p, outline[(i+1)%len(outline)]))
	}
	return far
}

// An open shelf's board hangs where the plan says, its top so far from the ceiling as the elevation writes and as
// thick and as high above the floor as the specification lists it; one of a plan saved before shelves could be hung
// so hangs where it did then, 1732 mm up.
func TestShelfBoard(t *testing.T) {
	cat, spec, _, _ := kitchen(t)
	spec.Room.Height = 2.7
	spec.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{{Kind: "wall_shelf", Width: 0.6, At: 0.3}, {Kind: "wall_shelf", Width: 0.6, At: 1.2, Bottom: 2.375}}}}
	a := plan.Analyse(cat, spec)
	sc := scene.Build(cat, spec, a)
	for i, want := range []float64{1.732, 2.375} {
		low, high := math.Inf(1), math.Inf(-1)
		for _, o := range sc.Objects {
			if o.ID != fmt.Sprintf("module:0:%d", i) {
				continue
			}
			for _, m := range o.Meshes {
				for k := 2; k < len(m.Positions); k += 3 {
					low, high = math.Min(low, float64(m.Positions[k])), math.Max(high, float64(m.Positions[k]))
				}
			}
		}
		if math.Abs(low-want) > 1e-4 || math.Abs(high-want-0.025) > 1e-4 {
			t.Errorf("shelf %d: its board from %.4f to %.4f, want from %.4f", i, low, high, want)
		}
	}
	if elevation := Elevation(cat, spec, a, sc, 0); !strings.Contains(elevation, ">300</text>") {
		t.Error("the elevation does not write the board 300 mm from the ceiling")
	}
	var listed []string // how high each is and how far above the floor
	for _, row := range unitRows(cat, spec, a) {
		listed = append(listed, row[8]+" "+row[9])
	}
	if slices.Sort(listed); !slices.Equal(listed, []string{"25 1732", "25 2375"}) {
		t.Errorf("the specification lists the boards %v high and above the floor", listed)
	}
}

// A unit that runs past the end of its wall at the corner the plan measures from is less than nothing from it, the
// same in each place that says how far: its own distances to the wall's ends, the plan's and the elevation's running
// rows, the specification; legibly, as every drawing is.
func TestPastItsWall(t *testing.T) {
	cat, spec, a, _ := kitchen(t)
	length := a.Walls[0].Length
	spec.Items, spec.Runs = nil, []plan.Run{{Wall: 0, Modules: []plan.Module{{Kind: "doors", Width: 0.6, At: length - 0.55}, {Kind: "wall_cabinet", Width: 0.6, At: 0.3}}}}
	for _, corner := range []string{plan.MeasureLeft, plan.MeasureRight} {
		spec.MeasureFrom = corner
		a := plan.Analyse(cat, spec)
		checkDrawings(t, func(*testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
			return cat, spec, a, scene.Build(cat, spec, a)
		}, nil)
		want := map[string]string{plan.MeasureLeft: "-50", plan.MeasureRight: mm(length - 0.55)}[corner]
		page := Plan(cat, spec, a, true)
		says := map[string]string{
			"its distances to the wall's ends": regexp.MustCompile(`<g class="unit-dims" data-dims="0:0">.*?</g>`).FindString(page),
			"the plan's running row":           regexp.MustCompile(`<g class="running">.*?</g>`).FindString(page),
			"the elevation":                    Elevation(cat, spec, a, scene.Build(cat, spec, a), 0),
		}
		for where, drawn := range says {
			if !strings.Contains(drawn, ">"+want+"</text>") {
				t.Errorf("measured from the %s, %s does not write %s", corner, where, want)
			}
		}
		if row := unitRows(cat, spec, a)[0]; row[4] != want {
			t.Errorf("measured from the %s, the specification lists it %s from the corner, want %s", corner, row[4], want)
		}
	}
}

// A unit placed freely (a base unit given a height of its own is) with its back along a wall, no further off it than a
// unit of the wall's run may stand, is at that wall as the same unit standing in the run: on the wall's elevation with
// the same sizes, with the same sizes to the wall's ends on the plan, the same backsplash behind it, and the same row of
// the specification. Further off it is at no wall.
func TestPlacedFreelyAtAWall(t *testing.T) {
	cat, spec, _, _ := kitchen(t)
	spec.Room.Openings, spec.Items = nil, nil
	unit, wall := plan.Module{Kind: "drawers", Width: 0.6, Height: 0.9}, plan.Walls(spec.Room)[0]
	build := func(off float64, free bool) (*plan.Analysis, *scene.Scene) {
		spec.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{{Kind: "sink", Width: 0.6, At: 0.6}}}}
		if free {
			origin := wall.At(2.2, off)
			spec.Runs = append(spec.Runs, plan.Run{Wall: plan.Island, Free: true, Origin: &plan.Point{X: origin.X, Y: origin.Y},
				Angle: math.Atan2(wall.Dir.Y, wall.Dir.X) * 180 / math.Pi, Modules: []plan.Module{unit}})
		} else {
			in := unit
			in.At, in.Gap = 2.2, off
			spec.Runs = append(spec.Runs, plan.Run{Wall: 0, Modules: []plan.Module{in}})
		}
		a := plan.Analyse(cat, spec)
		return a, scene.Build(cat, spec, a)
	}
	texts := regexp.MustCompile(`>([^<]*)</text>`)
	seen := func(a *plan.Analysis, sc *scene.Scene) (sizes []string, drawn bool, dims string, rows [][]string, backsplash string) {
		elevation := Elevation(cat, spec, a, sc, 0)
		for _, m := range texts.FindAllStringSubmatch(elevation, -1) {
			sizes = append(sizes, m[1])
		}
		slices.Sort(sizes)
		dims = regexp.MustCompile(`<g class="unit-dims" data-dims="1:0">.*?</g>`).FindString(Plan(cat, spec, a, true))
		for _, o := range sc.Objects {
			if o.ID == "backsplash:1:0" {
				backsplash = fmt.Sprint(o.Meshes[0].Positions)
			}
		}
		return sizes, strings.Contains(elevation, `data-run="1" data-index="0"`), dims, unitRows(cat, spec, a), backsplash
	}
	inRunSizes, _, inRunDims, inRunRows, inRunBacksplash := seen(build(0.02, false))
	sizes, drawn, dims, rows, backsplash := seen(build(0.02, true))
	switch {
	case !drawn:
		t.Error("the elevation of its wall does not draw it")
	case !slices.Equal(sizes, inRunSizes):
		t.Errorf("the elevation writes %v, in the run %v", sizes, inRunSizes)
	case dims == "" || dims != inRunDims:
		t.Errorf("the plan measures it to the wall's ends as %q, in the run %q", dims, inRunDims)
	case backsplash == "" || backsplash != inRunBacksplash:
		t.Errorf("its backsplash %q, in the run %q", backsplash, inRunBacksplash)
	case !slices.EqualFunc(rows, inRunRows, slices.Equal):
		t.Errorf("the specification lists %v, in the run %v", rows, inRunRows)
	}
	_, drawn, dims, rows, backsplash = seen(build(0.35, true))
	if drawn || dims != "" || backsplash != "" || rows[1][3] != "Placed freely" {
		t.Errorf("further off the wall: drawn on it %v, measured to its ends %q, a backsplash %q, listed at %q", drawn, dims, backsplash, rows[1][3])
	}
}

// The project's documents are made and written: the plan on a sheet at a scale, a sheet for each wall, and the
// specification with each thing in the walls as far from the corner the plan measures from as the plan has it, a unit
// as far off its wall too, an appliance given sizes of its own and a table as they are now, not as their models
// came; a name the fonts cannot write all of still makes them.
func TestDocuments(t *testing.T) {
	cat, spec, a, _ := furnished(t)
	spec.Name = "Кухня 厨房"
	// The bar counter's worktop of its own: in the model on its own, listed; its own end panels, which its posts do not
	// show, neither.
	spec.Items[2].Finishes = map[string]catalog.Finish{"worktop": {Colour: "#a3b096"}, "panels": {Colour: "#c9c2b6"}}
	sc := scene.Build(cat, spec, a)
	worktops := map[string]bool{}
	for _, o := range sc.Objects {
		for _, m := range o.Meshes {
			if surface := sc.Materials[m.Material].Surface; surface == "worktop" || surface == "panels" {
				worktops[fmt.Sprintf("%d %s", o.Item, m.Material)] = true
			}
		}
	}
	if own := sc.Materials["worktop@item:2"]; !maps.Equal(worktops, map[string]bool{"2 worktop@item:2": true}) || !own.Own || own.Colour != "#a3b096" {
		t.Errorf("the worktops and end panels of the model %v, the bar's own %+v", worktops, own)
	}
	// Drawers' own fronts likewise, but not a backsplash of their own: the backsplash over them is the kitchen's. A click
	// on a part of no finish changes the drawers' fronts, and nothing of a washing machine, which has none.
	drawers, _ := plan.NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	drawers.Room.Openings, drawers.Items = nil, nil
	// So do the doors of a microwave cabinet, where it is high enough for one over the microwave; one too low shows
	// none, and its own finish of them is kept but neither drawn nor listed.
	wallFronts := map[string]catalog.Finish{"wall_fronts": {Colour: "#a3b096"}}
	drawers.Runs = []plan.Run{{Wall: 0, Modules: []plan.Module{{Kind: "drawers", At: 0.6, Width: 0.6,
		Finishes: map[string]catalog.Finish{"fronts": {Colour: "#a3b096"}, "backsplash": {Colour: "#c9c2b6"}}}, {Kind: "washer", At: 1.2, Width: 0.6},
		{Kind: "microwave_cabinet", At: 0.6, Width: 0.6, Finishes: wallFronts}, {Kind: "microwave_cabinet", At: 1.2, Width: 0.6, Height: 0.45, Finishes: wallFronts}}}}
	splashed := scene.Build(cat, drawers, plan.Analyse(cat, drawers))
	used, clicked := map[string]bool{}, map[string]string{}
	for _, o := range splashed.Objects {
		if o.Run == 0 && (o.Class == "base_cabinet" || o.Class == "washer" || o.Class == "wall_cabinet") {
			clicked[fmt.Sprintf("%s %d", o.Class, o.Index)] = o.Surface
		}
		for _, m := range o.Meshes {
			if surface := splashed.Materials[m.Material].Surface; surface == "fronts" || surface == "backsplash" || surface == "wall_fronts" {
				used[m.Material] = true
			}
		}
	}
	listed := ownFinishes(cat, drawers, plan.Analyse(cat, drawers))
	if !maps.Equal(used, map[string]bool{"fronts@module:0:0": true, "backsplash": true, "wall_fronts@module:0:2": true}) || len(listed) != 2 ||
		!strings.Contains(listed[0][0], "fronts") || !strings.Contains(listed[1][0], "wall cabinet fronts") {
		t.Errorf("the drawers' fronts, the backsplash and the microwave cabinets' doors in the model %v, listed %v", used, listed)
	}
	if !maps.Equal(clicked, map[string]string{"base_cabinet 0": "fronts", "washer 1": "", "wall_cabinet 2": "wall_fronts", "wall_cabinet 3": ""}) {
		t.Errorf("a click on a part of no finish changes %v", clicked)
	}
	for _, corner := range []string{plan.MeasureLeft, plan.MeasureRight} {
		spec.MeasureFrom = corner
		documents, err := Documents(cat, spec, a, sc, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		text := map[string]string{}
		for _, document := range documents {
			var file bytes.Buffer
			if err := document.Doc.Write(&file); err != nil {
				t.Fatalf("%s: %v", document.Suffix, err)
			}
			text[document.Suffix] = pdfText(t, file.Bytes())
		}
		if suffixes := slices.Sorted(maps.Keys(text)); !slices.Equal(suffixes, []string{"_elevations.pdf", "_plan.pdf", "_specification.pdf"}) {
			t.Fatalf("documents %v", suffixes)
		}
		if text["_plan.pdf"] == "skip" {
			continue
		}
		// The fridge on wall B: 800 wide from 300 along it, 730 deep, 100 off the wall; the small table made oval.
		fridge := 0.3
		if corner == plan.MeasureLeft {
			fridge = a.Walls[1].Length - 0.3 - 0.8
		}
		want := []string{"Scale 1:", "Кухня ??", fmt.Sprintf("Sheet %d of %d", len(a.Walls), len(a.Walls)), "From the " + corner, "Corner bench", "Island",
			fmt.Sprintf("B %d 100 800 730", int(math.Round(fridge*1000))), "Oval table 900 × 600",
			"Half-moon bar counter, 3 × post 1600 × 800, 400 deep 1050 3", "Finishes of their own", "Furniture No. 3, worktop Sage", "Sockets and switches",
			"Small appliances", "4 Air fryer 300 × 410 330 Table 750", "5 Kettle 238 × 158 258 Bar counter 1050"}
		for i, o := range spec.Room.Openings {
			distance := o.Offset // from the wall's start, its right corner as seen from the room
			if corner == plan.MeasureLeft {
				distance = a.Walls[o.Wall].Length - o.Offset - o.Width
			}
			if o.Kind == "socket" || o.Kind == "switch" { // by its middle, along the wall and up
				what := cat.Openings[o.Kind].Name
				switch o.Width { // the blocks of the fixture
				case 0.15:
					what = "Socket block, 2 in a row"
				case 0.222:
					what = "Socket and light switch, from the left: 2 ×"
					want = append(want, "\n socket, light switch\n") // on the next line of its cell
				}
				want = append(want, fmt.Sprintf("%d %s %s %d %d %d", i+1, what, plan.WallName(o.Wall), int(math.Round((distance+o.Width/2)*1000)),
					int(math.Round((o.Sill+o.Height/2)*1000)), int(math.Round(o.Width*1000))))
				continue
			}
			want = append(want, fmt.Sprintf("%d %s %s %d %d", i+1, cat.Openings[o.Kind].Name, plan.WallName(o.Wall), int(math.Round(distance*1000)), int(math.Round(o.Width*1000))))
		}
		all := strings.Join(slices.Collect(maps.Values(text)), "\n")
		all = regexp.MustCompile(`[ \t]+`).ReplaceAllString(all, " ")
		for _, s := range want {
			if !strings.Contains(all, s) {
				t.Errorf("measured from the %s, the documents have no %q", corner, s)
			}
		}
		if strings.Contains(all, "No. 3, bar end panels") {
			t.Error("the specification lists end panels the bar counter does not show")
		}
		if strings.Contains(all, "Small table") {
			t.Error("the specification names the oval table as its model came")
		}
		if n := strings.Count(all, "resized"); n != 1 { // the fridge on wall B, not the one on the island as it comes
			t.Errorf("%d appliances resized, want the one", n)
		}
	}
}

// pdfText is the text of a PDF file as pdftotext reads it, its lines laid out as on the page; "skip" with no
// pdftotext to read it.
func pdfText(t *testing.T, file []byte) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Log("no pdftotext to read the documents back")
		return "skip"
	}
	var text, complaints bytes.Buffer
	cmd := exec.Command("pdftotext", "-layout", "-enc", "UTF-8", "-", "-")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(file), &text, &complaints
	if err := cmd.Run(); err != nil || complaints.Len() > 0 {
		t.Fatalf("pdftotext: %v %s", err, complaints.String())
	}
	return text.String()
}
