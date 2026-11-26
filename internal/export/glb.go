// Package export writes a kitchen out: the 3D model as GLB (glTF 2.0), the point cloud as PLY or XYZ, the
// plan and the wall elevations as SVG.
package export

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

// glTF's own constants: chunk types, component types, targets, sampler modes.
const (
	glbMagic        = 0x46546C67 // "glTF"
	glbVersion      = 2
	chunkJSON       = 0x4E4F534A
	chunkBIN        = 0x004E4942
	componentFloat  = 5126
	componentUint32 = 5125
	targetArray     = 34962
	targetIndices   = 34963
	wrapRepeat      = 10497
	filterLinear    = 9729
	filterMipLinear = 9987
)

type gltfDoc struct {
	Asset       map[string]string `json:"asset"`
	Scene       int               `json:"scene"`
	Scenes      []map[string]any  `json:"scenes"`
	Nodes       []map[string]any  `json:"nodes"`
	Meshes      []map[string]any  `json:"meshes"`
	Materials   []map[string]any  `json:"materials"`
	Textures    []map[string]any  `json:"textures,omitempty"`
	Images      []map[string]any  `json:"images,omitempty"`
	Samplers    []map[string]any  `json:"samplers,omitempty"`
	Accessors   []map[string]any  `json:"accessors"`
	BufferViews []map[string]any  `json:"bufferViews"`
	Buffers     []map[string]any  `json:"buffers"`
}

type glbWriter struct {
	doc       gltfDoc
	bin       bytes.Buffer
	materials map[string]int
}

func (w *glbWriter) view(data []byte, target int) int {
	for w.bin.Len()%4 != 0 {
		w.bin.WriteByte(0)
	}
	view := map[string]any{"buffer": 0, "byteOffset": w.bin.Len(), "byteLength": len(data)}
	if target != 0 {
		view["target"] = target
	}
	w.bin.Write(data)
	w.doc.BufferViews = append(w.doc.BufferViews, view)
	return len(w.doc.BufferViews) - 1
}

func (w *glbWriter) accessor(values []float32, size int, kind string, withBounds bool) int {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, values)
	accessor := map[string]any{"bufferView": w.view(buf.Bytes(), targetArray), "componentType": componentFloat,
		"count": len(values) / size, "type": kind}
	if withBounds {
		low, high := make([]float64, size), make([]float64, size)
		for i := range size {
			low[i], high[i] = math.Inf(1), math.Inf(-1)
		}
		for i, v := range values {
			low[i%size], high[i%size] = math.Min(low[i%size], float64(v)), math.Max(high[i%size], float64(v))
		}
		accessor["min"], accessor["max"] = low, high
	}
	w.doc.Accessors = append(w.doc.Accessors, accessor)
	return len(w.doc.Accessors) - 1
}

func (w *glbWriter) indices(values []uint32) int {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, values)
	w.doc.Accessors = append(w.doc.Accessors, map[string]any{"bufferView": w.view(buf.Bytes(), targetIndices),
		"componentType": componentUint32, "count": len(values), "type": "SCALAR"})
	return len(w.doc.Accessors) - 1
}

// linear is an sRGB channel in linear light, as glTF's colour factors are.
func linear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func (w *glbWriter) material(cat *catalog.Catalog, m *scene.Material) (int, error) {
	if index, ok := w.materials[m.ID]; ok {
		return index, nil
	}
	rgb := catalog.RGB(m.Colour)
	pbr := map[string]any{"baseColorFactor": []float64{linear(rgb[0]), linear(rgb[1]), linear(rgb[2]), m.Opacity},
		"metallicFactor": m.Metallic, "roughnessFactor": m.Roughness}
	material := map[string]any{"name": m.Name, "pbrMetallicRoughness": pbr}
	if m.Opacity < 1 {
		material["alphaMode"] = "BLEND"
	}
	if m.File != "" {
		data, err := os.ReadFile(filepath.Join(cat.Dir, m.File))
		if err != nil {
			return 0, err
		}
		if len(w.doc.Samplers) == 0 {
			w.doc.Samplers = append(w.doc.Samplers, map[string]any{"wrapS": wrapRepeat, "wrapT": wrapRepeat,
				"magFilter": filterLinear, "minFilter": filterMipLinear})
		}
		w.doc.Images = append(w.doc.Images, map[string]any{"bufferView": w.view(data, 0), "mimeType": "image/jpeg", "name": m.Texture})
		w.doc.Textures = append(w.doc.Textures, map[string]any{"source": len(w.doc.Images) - 1, "sampler": 0})
		pbr["baseColorTexture"] = map[string]any{"index": len(w.doc.Textures) - 1}
		pbr["baseColorFactor"] = []float64{1, 1, 1, m.Opacity}
	}
	w.doc.Materials = append(w.doc.Materials, material)
	w.materials[m.ID] = len(w.doc.Materials) - 1
	return w.materials[m.ID], nil
}

// GLB writes the scene as a binary glTF 2.0 file: y up (the plan's y goes to -z), a node per object named
// by its label, with its class in the node's extras.
func GLB(cat *catalog.Catalog, sc *scene.Scene, out io.Writer) error {
	w := &glbWriter{materials: map[string]int{}}
	w.doc.Asset = map[string]string{"version": "2.0", "generator": "Magic Rooms"}
	var roots []int
	for _, o := range sc.Objects {
		var primitives []map[string]any
		for _, m := range o.Meshes {
			if len(m.Indices) == 0 {
				continue
			}
			material := sc.Materials[m.Material]
			index, err := w.material(cat, material)
			if err != nil {
				return err
			}
			positions, normals := yUp(m.Positions), yUp(m.Normals)
			attributes := map[string]any{"POSITION": w.accessor(positions, 3, "VEC3", true), "NORMAL": w.accessor(normals, 3, "VEC3", false)}
			if material.File != "" {
				uvs := make([]float32, len(m.UVs))
				for i := 0; i < len(uvs); i += 2 {
					uvs[i] = m.UVs[i] / float32(material.Size[0])
					uvs[i+1] = -m.UVs[i+1] / float32(material.Size[1])
				}
				attributes["TEXCOORD_0"] = w.accessor(uvs, 2, "VEC2", false)
			}
			primitives = append(primitives, map[string]any{"attributes": attributes, "indices": w.indices(m.Indices), "material": index})
		}
		if len(primitives) == 0 {
			continue
		}
		w.doc.Meshes = append(w.doc.Meshes, map[string]any{"name": o.ID, "primitives": primitives})
		class := cat.Class(o.Class)
		w.doc.Nodes = append(w.doc.Nodes, map[string]any{"name": fmt.Sprintf("%s (%s)", o.Label, class.Name), "mesh": len(w.doc.Meshes) - 1,
			"extras": map[string]any{"class": class.Key, "class_id": class.ID, "id": o.ID}})
		roots = append(roots, len(w.doc.Nodes)-1)
	}
	w.doc.Scenes = []map[string]any{{"name": "Kitchen", "nodes": roots}}
	for w.bin.Len()%4 != 0 {
		w.bin.WriteByte(0)
	}
	w.doc.Buffers = []map[string]any{{"byteLength": w.bin.Len()}}
	text, err := json.Marshal(w.doc)
	if err != nil {
		return err
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	total := 12 + 8 + len(text) + 8 + w.bin.Len()
	for _, value := range []uint32{glbMagic, glbVersion, uint32(total), uint32(len(text)), chunkJSON} {
		if err := binary.Write(out, binary.LittleEndian, value); err != nil {
			return err
		}
	}
	if _, err := out.Write(text); err != nil {
		return err
	}
	for _, value := range []uint32{uint32(w.bin.Len()), chunkBIN} {
		if err := binary.Write(out, binary.LittleEndian, value); err != nil {
			return err
		}
	}
	_, err = out.Write(w.bin.Bytes())
	return err
}

// yUp turns the plan's z-up triples into glTF's y-up: (x, y, z) to (x, z, -y).
func yUp(values []float32) []float32 {
	out := make([]float32, len(values))
	for i := 0; i < len(values); i += 3 {
		out[i], out[i+1], out[i+2] = values[i], values[i+2], -values[i+1]
	}
	return out
}

// ClassTable is the point classes the cloud files carry, by id.
func ClassTable(cat *catalog.Catalog) []catalog.Class {
	classes := append([]catalog.Class(nil), cat.Classes...)
	sort.Slice(classes, func(i, j int) bool { return classes[i].ID < classes[j].ID })
	return classes
}
