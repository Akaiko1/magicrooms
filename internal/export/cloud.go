package export

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // the catalog's textures
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

// Cloud is the kitchen as points: where, facing which way, of what colour and class, and which wall of
// the room each belongs to (-1 none), so the 3D view can cut a wall away.
type Cloud struct {
	Positions []float32
	Normals   []float32
	Colours   []uint8
	Classes   []uint8
	Walls     []int8
}

// Len is the number of points.
func (c *Cloud) Len() int { return len(c.Classes) }

// textures caches decoded texture images by file.
type textures struct {
	mu     sync.Mutex
	images map[string]*image.NRGBA
}

var cache = textures{images: map[string]*image.NRGBA{}}

func (t *textures) get(cat *catalog.Catalog, file string) (*image.NRGBA, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	path := filepath.Join(cat.Dir, file)
	if img, ok := t.images[path]; ok {
		return img, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	img := image.NewNRGBA(decoded.Bounds())
	draw.Draw(img, img.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	t.images[path] = img
	return img, nil
}

// at is the texture's colour at UV metres, tiled every size metres, the image's top row at the tile's top
// (as the 3D view and the GLB file map it).
func at(img *image.NRGBA, size [2]float64, u, v float64) [3]uint8 {
	fu, fv := u/size[0], v/size[1]
	fu, fv = fu-math.Floor(fu), fv-math.Floor(fv)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	x, y := fu*float64(w)-0.5, (1-fv)*float64(h)-0.5
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	ax, ay := x-float64(x0), y-float64(y0)
	pixel := func(px, py int) [3]float64 {
		px, py = (px%w+w)%w, (py%h+h)%h
		i := img.PixOffset(px, py)
		return [3]float64{float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])}
	}
	c00, c10, c01, c11 := pixel(x0, y0), pixel(x0+1, y0), pixel(x0, y0+1), pixel(x0+1, y0+1)
	var out [3]uint8
	for k := range 3 {
		top := c00[k]*(1-ax) + c10[k]*ax
		bottom := c01[k]*(1-ax) + c11[k]*ax
		out[k] = uint8(math.Round(top*(1-ay) + bottom*ay))
	}
	return out
}

// Sample turns the scene into points, spacing apart on average, each with its surface's colour (the
// texture's where there is one) and its object's class. The same scene and seed give the same points.
func Sample(cat *catalog.Catalog, sc *scene.Scene, spacing float64, seed uint64) (*Cloud, error) {
	rng := rand.New(rand.NewPCG(seed, 0x6b69746368656e))
	density := 1 / (spacing * spacing)
	cloud := &Cloud{}
	for _, o := range sc.Objects {
		if !o.Sample {
			continue
		}
		class := uint8(cat.Class(o.Class).ID)
		for _, m := range o.Meshes {
			if m.Unseen {
				continue
			}
			material := sc.Materials[m.Material]
			flat := catalog.RGB(material.Colour)
			plain := [3]uint8{uint8(math.Round(flat[0] * 255)), uint8(math.Round(flat[1] * 255)), uint8(math.Round(flat[2] * 255))}
			var img *image.NRGBA
			if material.File != "" {
				var err error
				if img, err = cache.get(cat, material.File); err != nil {
					return nil, err
				}
			}
			for t := 0; t+2 < len(m.Indices); t += 3 {
				ia, ib, ic := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
				pa, pb, pc := vec(m.Positions, ia), vec(m.Positions, ib), vec(m.Positions, ic)
				area := pb.Sub(pa).Cross(pc.Sub(pa)).Len() / 2
				expected := area * density
				n := int(expected)
				if rng.Float64() < expected-float64(n) {
					n++
				}
				for range n {
					r1, r2 := rng.Float64(), rng.Float64()
					if r1+r2 > 1 {
						r1, r2 = 1-r1, 1-r2
					}
					w0 := 1 - r1 - r2
					p := pa.Scale(w0).Add(pb.Scale(r1)).Add(pc.Scale(r2))
					normal := vec(m.Normals, ia).Scale(w0).Add(vec(m.Normals, ib).Scale(r1)).Add(vec(m.Normals, ic).Scale(r2)).Unit()
					colour := plain
					if img != nil {
						u := float64(m.UVs[2*ia])*w0 + float64(m.UVs[2*ib])*r1 + float64(m.UVs[2*ic])*r2
						v := float64(m.UVs[2*ia+1])*w0 + float64(m.UVs[2*ib+1])*r1 + float64(m.UVs[2*ic+1])*r2
						colour = at(img, material.Size, u, v)
					}
					cloud.Positions = append(cloud.Positions, float32(p.X), float32(p.Y), float32(p.Z))
					cloud.Normals = append(cloud.Normals, float32(normal.X), float32(normal.Y), float32(normal.Z))
					cloud.Colours = append(cloud.Colours, colour[0], colour[1], colour[2])
					cloud.Classes = append(cloud.Classes, class)
					cloud.Walls = append(cloud.Walls, int8(o.Wall))
				}
			}
		}
	}
	return cloud, nil
}

func vec(values []float32, i int) scene.Vec3 {
	return scene.Vec3{X: float64(values[3*i]), Y: float64(values[3*i+1]), Z: float64(values[3*i+2])}
}

// PLY writes the cloud as binary PLY: x y z, nx ny nz, red green blue and class per point; the header's
// comments name the classes (CloudCompare shows class as a scalar field).
func PLY(cat *catalog.Catalog, cloud *Cloud, out io.Writer) error {
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "ply\nformat binary_little_endian 1.0\ncomment Magic Rooms point cloud, metres, z up\n")
	for _, class := range ClassTable(cat) {
		fmt.Fprintf(w, "comment class %d %s\n", class.ID, class.Key)
	}
	fmt.Fprintf(w, "element vertex %d\n", cloud.Len())
	for _, name := range []string{"x", "y", "z", "nx", "ny", "nz"} {
		fmt.Fprintf(w, "property float %s\n", name)
	}
	fmt.Fprintf(w, "property uchar red\nproperty uchar green\nproperty uchar blue\nproperty uchar class\nend_header\n")
	record := make([]byte, 6*4+4)
	for i := range cloud.Len() {
		for k := range 3 {
			binary.LittleEndian.PutUint32(record[4*k:], math.Float32bits(cloud.Positions[3*i+k]))
			binary.LittleEndian.PutUint32(record[12+4*k:], math.Float32bits(cloud.Normals[3*i+k]))
		}
		copy(record[24:27], cloud.Colours[3*i:3*i+3])
		record[27] = cloud.Classes[i]
		if _, err := w.Write(record); err != nil {
			return err
		}
	}
	return w.Flush()
}

// XYZ writes the cloud as text, a point a line: x y z r g b class, millimetre coordinates.
func XYZ(cloud *Cloud, out io.Writer) error {
	w := bufio.NewWriter(out)
	for i := range cloud.Len() {
		p, c := cloud.Positions[3*i:3*i+3], cloud.Colours[3*i:3*i+3]
		if _, err := fmt.Fprintf(w, "%.3f %.3f %.3f %d %d %d %d\n", p[0], p[1], p[2], c[0], c[1], c[2], cloud.Classes[i]); err != nil {
			return err
		}
	}
	return w.Flush()
}
