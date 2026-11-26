package export

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

func kitchen(t *testing.T) (*catalog.Catalog, *plan.Spec, *plan.Analysis, *scene.Scene) {
	t.Helper()
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := plan.NewSpec(cat, "rectangle")
	if err != nil {
		t.Fatal(err)
	}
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

// The plan draws every module as a group the page can pick, the triangle and the walls' letters; each wall
// with a run has an elevation of the faces facing the room.
func TestDrawings(t *testing.T) {
	cat, spec, a, sc := kitchen(t)
	drawing := Plan(cat, spec, a)
	if groups := strings.Count(drawing, `class="module-group"`); groups != len(a.Placed) {
		t.Errorf("%d module groups for %d modules", groups, len(a.Placed))
	}
	if groups := strings.Count(drawing, `class="module-group upper-group"`); groups != len(a.Uppers) || groups == 0 {
		t.Errorf("%d wall module groups for %d wall modules", groups, len(a.Uppers))
	}
	if !strings.Contains(drawing, `class="triangle"`) || !strings.Contains(drawing, `class="drawing"`) {
		t.Error("no work triangle, or no root class for the drawing's styles")
	}
	for i := range a.Walls {
		elevation := Elevation(cat, spec, a, sc, i)
		hasRun := slices.ContainsFunc(spec.Runs, func(r plan.Run) bool { return r.Wall == i })
		if faces := strings.Count(elevation, `class="face-group"`); hasRun && faces == 0 {
			t.Errorf("wall %s has a run but its elevation no faces", plan.WallName(i))
		}
		// The page selects a door or a window clicked on an elevation by its group's id.
		for k, opening := range spec.Room.Openings {
			if opening.Wall == i && !strings.Contains(elevation, fmt.Sprintf(`class="face-group" data-id="opening:%d"`, k)) {
				t.Errorf("the %s %d on wall %s has no face group of its own on the elevation", opening.Kind, k, plan.WallName(i))
			}
		}
	}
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
