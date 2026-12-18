package export

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Akaiko1/magicrooms/internal/catalog"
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
	spec, err := plan.NewSpec(cat, "rectangle")
	if err != nil {
		t.Fatal(err)
	}
	spec.Layout = layout
	plan.Arrange(cat, spec)
	a := plan.Analyse(cat, spec)
	return cat, spec, a, scene.Build(cat, spec, a)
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
// hinges at the far end, a boiler, a unit of its own sizes off the wall, a corner bench and an oval table.
func furnished(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	t.Helper()
	cat, spec, _, _ := kitchen(t)
	for i := range spec.Room.Openings {
		if door := &spec.Room.Openings[i]; door.Kind == "door" {
			door.Hinge, door.Swing = plan.HingeEnd, plan.SwingOut
		}
	}
	arch := cat.Openings["arch"]
	spec.Room.Openings = append(spec.Room.Openings, plan.Opening{Kind: "arch", Wall: 3, Offset: 0.3, Width: arch.Width, Height: arch.Height, Rise: arch.Rise})
	spec.Runs = []plan.Run{
		{Wall: 1, Modules: []plan.Module{{Kind: "fridge", Width: 0.8, Depth: 0.73, At: 0.3, Gap: 0.1}, {Kind: "boiler", Width: 0.4, At: 1.3}}},
		{Wall: plan.Island, Origin: &plan.Point{X: 1.2, Y: 1.9}, Modules: []plan.Module{{Kind: "fridge", Width: 0.6}}},
	}
	spec.Items = []plan.Item{
		{Kind: plan.ItemBench, Model: "nook_150", X: 2.6, Y: 0.7},
		{Kind: plan.ItemDining, Model: "nook_90", Shape: catalog.ShapeOval, X: 2.6, Y: 0.8, Angle: 30},
	}
	if err := spec.Check(cat); err != nil {
		t.Fatal(err)
	}
	a := plan.Analyse(cat, spec)
	return cat, spec, a, scene.Build(cat, spec, a)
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
		{"furnished", furnished, []string{`<ellipse class="table"`, `<circle class="upper"`, `<polyline class="overhang"`, `<polygon class="way"`}},
	} {
		t.Run(example.name, func(t *testing.T) { checkDrawings(t, example.build, example.want) })
	}
}

func checkDrawings(t *testing.T, build func(*testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene), want []string) {
	cat, spec, a, sc := build(t)
	drawing := Plan(cat, spec, a)
	all, wide := drawing, 0 // the units wide enough for their width
	for _, placed := range a.Placed {
		if placed.S1-placed.S0 >= minLabelled {
			wide++
		}
	}
	if sizes := legible(t, drawing); sizes["0"] == 0 || sizes["90"] == 0 || sizes["width"] != wide || sizes["triangle"] != map[bool]int{true: 3}[a.Triangle != nil] {
		t.Errorf("sizes the plan is without: %v", sizes)
	}
	if groups := strings.Count(drawing, `class="module-group"`); groups != len(a.Placed) {
		t.Errorf("%d module groups for %d modules", groups, len(a.Placed))
	}
	if groups := strings.Count(drawing, `class="module-group upper-group"`); groups != len(a.Uppers) || groups == 0 {
		t.Errorf("%d wall module groups for %d wall modules", groups, len(a.Uppers))
	}
	for i := range spec.Items {
		if !strings.Contains(drawing, fmt.Sprintf(`class="item" data-item="%d"`, i)) {
			t.Errorf("the plan does not draw the %s", spec.Items[i].Kind)
		}
	}
	if strings.Contains(drawing, `class="triangle"`) != (a.Triangle != nil) || !strings.Contains(drawing, `class="drawing"`) {
		t.Error("no work triangle, or no root class for the drawing's styles")
	}
	for i := range a.Walls {
		elevation := Elevation(cat, spec, a, sc, i)
		all += elevation
		sizes := legible(t, elevation)
		run := slices.IndexFunc(spec.Runs, func(r plan.Run) bool { return r.Wall == i })
		if run >= 0 && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-run="%d"`, run)) {
			t.Errorf("wall %s has a run but its elevation none of its faces", plan.WallName(i))
		}
		if sizes["side"] == 0 || (sizes["0"] == 0) != (run < 0) {
			t.Errorf("sizes the elevation of wall %s is without: %v", plan.WallName(i), sizes)
		}
		// The page selects a door or a window clicked on an elevation by its group's id.
		for k, opening := range spec.Room.Openings {
			if opening.Wall == i && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-run="-1" data-index="-1" data-opening="%d"`, k)) {
				t.Errorf("the %s %d on wall %s has no face group of its own on the elevation", opening.Kind, k, plan.WallName(i))
			}
		}
	}
	for _, shape := range want {
		if !strings.Contains(all, shape) {
			t.Errorf("no drawing has the %s", shape)
		}
	}
}

var text = regexp.MustCompile(`<text class="(dim-text|triangle-text|size)( side)?" x="([-\d.]+)" y="([-\d.]+)"(?: transform="rotate\(([-\d.]+)[^"]*")?[^>]*>(\d+)</text>`)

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
}
