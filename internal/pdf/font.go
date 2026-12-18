package pdf

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"math/bits"
	"slices"
	"strings"
	"unicode/utf16"
)

// The fonts are IBM Plex, under the SIL Open Font License (fonts/OFL.txt); each embedded font keeps its name
// table, which carries the license as well.
//
//go:embed fonts
var fontFiles embed.FS

// Font is a typeface of the planner: a TrueType font, embedded in a file with the outlines of only the glyphs
// drawn in it.
type Font struct {
	name   string // the PostScript name, which is also its resource name on a page
	family string // the CSS family a drawing asks for it by
	weight int
	tables map[string][]byte
	cmap   []byte // the Unicode subtable of format 4
	upem   float64
	glyphs int
	long   bool // loca holds 32-bit offsets
}

var (
	// Sans is IBM Plex Sans Medium (500).
	Sans = load("IBMPlexSans-Medium", "IBM Plex Sans", 500)
	// SansBold is IBM Plex Sans SemiBold (600).
	SansBold = load("IBMPlexSans-SemiBold", "IBM Plex Sans", 600)
	// Mono is IBM Plex Mono Medium (500).
	Mono = load("IBMPlexMono-Medium", "IBM Plex Mono", 500)
)

// fonts are all the fonts, in the order a file writes them.
var fonts = []*Font{Sans, SansBold, Mono}

func load(name, family string, weight int) *Font {
	data, err := fontFiles.ReadFile("fonts/" + name + ".ttf")
	if err == nil {
		var f *Font
		if f, err = parseFont(data); err == nil {
			f.name, f.family, f.weight = name, family, weight
			return f
		}
	}
	panic(fmt.Sprintf("pdf: font %s: %v", name, err))
}

func u16(b []byte, at int) uint16 { return binary.BigEndian.Uint16(b[at:]) }
func u32(b []byte, at int) uint32 { return binary.BigEndian.Uint32(b[at:]) }

// parseFont reads the tables of a TrueType font.
func parseFont(data []byte) (*Font, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("not a font")
	}
	f := &Font{tables: map[string][]byte{}}
	for i := range int(u16(data, 4)) {
		record := 12 + 16*i
		if record+16 > len(data) {
			return nil, fmt.Errorf("table directory cut short")
		}
		at, size := int(u32(data, record+8)), int(u32(data, record+12))
		if at+size > len(data) {
			return nil, fmt.Errorf("table %s cut short", data[record:record+4])
		}
		f.tables[string(data[record:record+4])] = data[at : at+size]
	}
	for _, tag := range []string{"head", "hhea", "hmtx", "maxp", "loca", "glyf", "cmap", "OS/2", "post"} {
		if f.tables[tag] == nil {
			return nil, fmt.Errorf("no %s table", tag)
		}
	}
	head, cmap := f.tables["head"], f.tables["cmap"]
	f.upem, f.long, f.glyphs = float64(u16(head, 18)), u16(head, 50) == 1, int(u16(f.tables["maxp"], 4))
	for i := range int(u16(cmap, 2)) {
		platform, encoding, at := u16(cmap, 4+8*i), u16(cmap, 6+8*i), int(u32(cmap, 8+8*i))
		if (platform == 3 && encoding == 1 || platform == 0 && encoding == 3) && u16(cmap, at) == 4 {
			f.cmap = cmap[at:]
			break
		}
	}
	if f.cmap == nil {
		return nil, fmt.Errorf("no Unicode cmap of format 4")
	}
	return f, nil
}

// Has says whether the font has a glyph for r: a text with one it has not cannot be written in it (Page.Text).
func (f *Font) Has(r rune) bool { return f.glyph(r) != 0 }

// glyph is the glyph of r, 0 (.notdef) for one the font has not.
func (f *Font) glyph(r rune) uint16 {
	if r < 0 || r > 0xFFFF {
		return 0
	}
	c, segments := uint16(r), int(u16(f.cmap, 6))
	ends, starts, deltas, offsets := 14, 16+segments, 16+2*segments, 16+3*segments
	for i := 0; i < segments; i += 2 {
		if c > u16(f.cmap, ends+i) {
			continue
		}
		start := u16(f.cmap, starts+i)
		if c < start {
			return 0
		}
		delta, offset := u16(f.cmap, deltas+i), int(u16(f.cmap, offsets+i))
		if offset == 0 {
			return c + delta
		}
		g := u16(f.cmap, offsets+i+offset+2*int(c-start))
		if g == 0 {
			return 0
		}
		return g + delta
	}
	return 0
}

// advance is how far glyph g moves the pen, in font units.
func (f *Font) advance(g uint16) int {
	last := int(u16(f.tables["hhea"], 34)) - 1
	return int(u16(f.tables["hmtx"], 4*min(int(g), last)))
}

// em is a length in font units in thousandths of an em, as a PDF font's metrics are.
func (f *Font) em(v int) int { return int(math.Round(float64(v) * 1000 / f.upem)) }

// central is how far below a line's central baseline its alphabetic one lies, in ems: halfway between the
// ascender and the descender, as browsers place dominant-baseline:central.
func (f *Font) central() float64 {
	hhea := f.tables["hhea"]
	return (float64(int16(u16(hhea, 4))) + float64(int16(u16(hhea, 6)))) / 2 / f.upem
}

// Measure is how wide s is set in font at size, both in mm.
func Measure(font *Font, size float64, s string) float64 {
	width := 0
	for _, r := range s {
		width += font.advance(font.glyph(r))
	}
	return float64(width) * size / font.upem
}

// glyphData is the outline of glyph g, empty for one with none.
func (f *Font) glyphData(g uint16) []byte {
	loca := f.tables["loca"]
	from, to := 2*int(u16(loca, 2*int(g))), 2*int(u16(loca, 2*int(g)+2))
	if f.long {
		from, to = int(u32(loca, 4*int(g))), int(u32(loca, 4*int(g)+4))
	}
	return f.tables["glyf"][from:to]
}

// components are the glyphs a composite glyph is made of; a simple glyph has none.
func components(glyph []byte) []uint16 {
	if len(glyph) < 10 || int16(u16(glyph, 0)) >= 0 {
		return nil
	}
	const words, scale, more, xyScale, twoByTwo = 0x1, 0x8, 0x20, 0x40, 0x80
	var out []uint16
	for at := 10; ; {
		flags := u16(glyph, at)
		out = append(out, u16(glyph, at+2))
		at += 6
		if flags&words != 0 {
			at += 2
		}
		switch {
		case flags&scale != 0:
			at += 2
		case flags&xyScale != 0:
			at += 4
		case flags&twoByTwo != 0:
			at += 8
		}
		if flags&more == 0 {
			return out
		}
	}
}

// subset is the font program with the outlines of only glyphs and the glyphs they are made of. The others stay
// with no outline, so glyph ids and metrics do not change; the tables a PDF reader has no use for go.
func (f *Font) subset(glyphs []uint16) []byte {
	keep, todo := map[uint16]bool{}, append([]uint16{0}, glyphs...)
	for len(todo) > 0 {
		g := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if !keep[g] {
			keep[g] = true
			todo = append(todo, components(f.glyphData(g))...)
		}
	}
	var glyf []byte
	loca := make([]byte, 4*(f.glyphs+1))
	for g := range f.glyphs {
		if keep[uint16(g)] {
			glyf = append(glyf, f.glyphData(uint16(g))...)
			for len(glyf)%4 != 0 {
				glyf = append(glyf, 0)
			}
		}
		binary.BigEndian.PutUint32(loca[4*g+4:], uint32(len(glyf)))
	}
	head := slices.Clone(f.tables["head"])
	binary.BigEndian.PutUint32(head[8:], 0)  // checkSumAdjustment, set once the file is laid out
	binary.BigEndian.PutUint16(head[50:], 1) // loca of 32-bit offsets
	post := slices.Clone(f.tables["post"][:32])
	binary.BigEndian.PutUint32(post, 0x00030000) // no glyph names
	tables := map[string][]byte{"glyf": glyf, "loca": loca, "head": head, "post": post}
	// name stays for the license it carries, cmap for the readers that look a glyph up in it.
	for _, tag := range []string{"OS/2", "cmap", "cvt ", "fpgm", "gasp", "hhea", "hmtx", "maxp", "name", "prep"} {
		if data := f.tables[tag]; data != nil {
			tables[tag] = data
		}
	}
	return sfnt(tables)
}

// sfnt lays tables out as a TrueType file, with the checksums the format asks for.
func sfnt(tables map[string][]byte) []byte {
	tags := slices.Sorted(maps.Keys(tables))
	n := len(tags)
	selector := bits.Len(uint(n)) - 1
	out := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(out, 0x00010000)
	for i, v := range []int{n, 16 << selector, selector, 16*n - 16<<selector} {
		binary.BigEndian.PutUint16(out[4+2*i:], uint16(v))
	}
	head := 0
	for i, tag := range tags {
		data, record := tables[tag], 12+16*i
		if tag == "head" {
			head = len(out)
		}
		copy(out[record:], tag)
		binary.BigEndian.PutUint32(out[record+4:], checksum(data))
		binary.BigEndian.PutUint32(out[record+8:], uint32(len(out)))
		binary.BigEndian.PutUint32(out[record+12:], uint32(len(data)))
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	binary.BigEndian.PutUint32(out[head+8:], 0xB1B0AFBA-checksum(out))
	return out
}

func checksum(data []byte) uint32 {
	var sum uint32
	for i := 0; i < len(data); i += 4 {
		var word [4]byte
		copy(word[:], data[i:])
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}

// embed writes the font's five objects from number first on: the Type0 font a page names, its CIDFont (glyph
// ids for character codes), the descriptor, the font program cut down to the glyphs drawn, and the map from
// those glyphs back to the characters, which lets a reader copy the text out.
func (f *Font) embed(w *writer, used map[uint16]rune, first int) {
	glyphs := slices.Sorted(maps.Keys(used))
	name := subsetTag(glyphs) + "+" + f.name
	w.object(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
		name, first+1, first+4))
	var widths strings.Builder
	for i, g := range glyphs {
		switch {
		case i == 0:
			fmt.Fprintf(&widths, "%d [", g)
		case g != glyphs[i-1]+1:
			fmt.Fprintf(&widths, "] %d [", g)
		default:
			widths.WriteByte(' ')
		}
		fmt.Fprint(&widths, f.em(f.advance(g)))
	}
	w.object(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /W [%s]] /CIDToGIDMap /Identity >>",
		name, first+2, widths.String()))
	head, hhea, os2, post := f.tables["head"], f.tables["hhea"], f.tables["OS/2"], f.tables["post"]
	flags := 4 // symbolic: its glyphs are outside the standard Latin set
	if u32(post, 12) != 0 {
		flags |= 1 // fixed pitch
	}
	metric := func(table []byte, at int) int { return f.em(int(int16(u16(table, at)))) }
	w.object(fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags %d /FontBBox [%d %d %d %d] /ItalicAngle %s /Ascent %d /Descent %d /CapHeight %d /StemV 80 /FontFile2 %d 0 R >>",
		name, flags, metric(head, 36), metric(head, 38), metric(head, 40), metric(head, 42), num(float64(int32(u32(post, 4)))/65536, 3),
		metric(hhea, 4), metric(hhea, 6), metric(os2, 88), first+3))
	program := f.subset(glyphs)
	w.stream(fmt.Sprintf(" /Length1 %d", len(program)), program)
	w.stream("", toUnicode(glyphs, used))
}

// subsetTag names a subset by the glyphs in it with six capitals, as the format asks of a font cut down.
func subsetTag(glyphs []uint16) string {
	h := fnv.New32a()
	for _, g := range glyphs {
		h.Write([]byte{byte(g >> 8), byte(g)})
	}
	n, tag := h.Sum32(), make([]byte, 6)
	for i := range tag {
		tag[i], n = 'A'+byte(n%26), n/26
	}
	return string(tag)
}

// toUnicode is the CMap from glyph ids to the characters they were drawn for.
func toUnicode(glyphs []uint16, used map[uint16]rune) []byte {
	var b bytes.Buffer
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n" +
		"1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for chunk := range slices.Chunk(glyphs, 100) {
		fmt.Fprintf(&b, "%d beginbfchar\n", len(chunk))
		for _, g := range chunk {
			fmt.Fprintf(&b, "<%04X> <", g)
			for _, unit := range utf16.Encode([]rune{used[g]}) {
				fmt.Fprintf(&b, "%04X", unit)
			}
			b.WriteString(">\n")
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return b.Bytes()
}
