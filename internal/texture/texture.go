// Package texture is the catalog's texture images: as they are, and recoloured to a colour of the plan's.
package texture

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// images and files keep the last ones used: a colour being picked makes a new one at every step, and a
// decoded image takes 4 MB.
var (
	images = cache[*image.NRGBA]{most: 12}
	files  = cache[[]byte]{most: 24}
)

// quality is the JPEG quality of a recoloured image, about that of the catalog's own.
const quality = 88

// File is a texture's image as a JPEG: the catalog's own file, or it recoloured to tint ("#rrggbb").
func File(dir, file, tint string) ([]byte, error) {
	if tint == "" {
		return os.ReadFile(filepath.Join(dir, file))
	}
	return files.get(filepath.Join(dir, file)+tint, func() ([]byte, error) {
		img, err := Image(dir, file, tint)
		if err != nil {
			return nil, err
		}
		var out bytes.Buffer
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
		return out.Bytes(), err
	})
}

// Image is a texture decoded, recoloured to tint when it is not empty.
func Image(dir, file, tint string) (*image.NRGBA, error) {
	path := filepath.Join(dir, file)
	return images.get(path+tint, func() (*image.NRGBA, error) {
		if tint == "" {
			return decode(path)
		}
		img, err := Image(dir, file, "")
		if err != nil {
			return nil, err
		}
		return recolour(img, catalog.RGB(tint)), nil
	})
}

func decode(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	decoded, err := jpeg.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	img := image.NewNRGBA(image.Rectangle{Max: decoded.Bounds().Size()})
	draw.Draw(img, img.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return img, nil
}

// recolour scales an image's channels in linear light by what takes their average to the colour: the grain, the
// joints and the pattern keep their contrast. What comes out brighter than white is cut to white, so a light
// colour of a contrasty texture ends darker than asked, its lightest parts even; what is black in a channel
// stays black in it, and an image with next to nothing of a channel does not get it from the colour.
func recolour(img *image.NRGBA, colour [3]float64) *image.NRGBA {
	var light [256]float64
	for v := range light {
		light[v] = Linear(float64(v) / 255)
	}
	var sum [3]float64
	for i := 0; i < len(img.Pix); i += 4 {
		for c := range 3 {
			sum[c] += light[img.Pix[i+c]]
		}
	}
	var table [3][256]uint8
	for c := range 3 {
		mean := math.Max(sum[c]/float64(len(img.Pix)/4), light[1])
		for v := range 256 {
			table[c][v] = uint8(math.Round(encode(math.Min(1, light[v]/mean*Linear(colour[c]))) * 255))
		}
	}
	out := image.NewNRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		for c := range 3 {
			out.Pix[i+c] = table[c][img.Pix[i+c]]
		}
		out.Pix[i+3] = img.Pix[i+3]
	}
	return out
}

// Linear is an sRGB channel (0 to 1) in linear light.
func Linear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// encode is Linear backwards.
func encode(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// cache keeps the values last used, at most so many.
type cache[T any] struct {
	most   int
	mu     sync.Mutex
	keys   []string // the last used at the end
	values map[string]T
}

func (c *cache[T]) get(key string, make func() (T, error)) (T, error) {
	c.mu.Lock()
	if value, ok := c.values[key]; ok {
		c.keys = append(slices.DeleteFunc(c.keys, func(k string) bool { return k == key }), key)
		c.mu.Unlock()
		return value, nil
	}
	c.mu.Unlock()
	value, err := make()
	if err != nil {
		return value, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; ok {
		return value, nil // another request made it meanwhile
	}
	if c.values == nil {
		c.values = map[string]T{}
	}
	c.values[key] = value
	if c.keys = append(c.keys, key); len(c.keys) > c.most {
		delete(c.values, c.keys[0])
		c.keys = c.keys[1:]
	}
	return value, nil
}
