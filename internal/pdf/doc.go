// Package pdf writes PDF documents: pages in millimetres with y down from the top-left corner, as a drawing's
// SVG has it, text in the planner's IBM Plex fonts, lines, rectangles and the planner's own SVG drawings. It is
// our own: of the Go libraries, go-pdf/fpdf is archived and gopdf cannot fill a shape with a hole.
package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// pt is a millimetre in PDF points.
const pt = 72 / 25.4

// Doc is a PDF document being made: its pages, and the glyphs and transparencies they use.
type Doc struct {
	// Created is the creation date the file states; the zero time states none, so the same pages always make
	// the same file.
	Created time.Time
	title   string
	pages   []*Page
	used    map[*Font]map[uint16]rune // the glyphs drawn in each font, with the character each was drawn for
	alphas  [][2]float64              // the transparencies drawn, of fill and of stroke: an ExtGState each
	err     error                     // the first thing a page could not draw
}

// New starts a document; title is its title in a reader's window.
func New(title string) *Doc { return &Doc{title: title, used: map[*Font]map[uint16]rune{}} }

// Page is a page of a document: x runs right and y down from its top-left corner, in mm.
type Page struct {
	canvas
	width, height float64
}

// Page adds a page width by height mm.
func (d *Doc) Page(width, height float64) *Page {
	p := &Page{canvas: canvas{doc: d}, width: width, height: height}
	d.pages = append(d.pages, p)
	return p
}

// canvas collects the content of a page, or of a drawing on its way to one.
type canvas struct {
	doc *Doc
	b   bytes.Buffer
}

// Anchor is the point of a text that stands at its x: its start, its middle or its end.
type Anchor int

const (
	Start Anchor = iota
	Middle
	End
)

// before is the part of a text's width that comes before its x.
func (a Anchor) before() float64 { return float64(a) / 2 }

// Text writes s in font, size mm high, with its baseline at y and its anchor at x. A colour is #rgb, #rrggbb,
// rgb() or rgba(); a character the font has not fails the document's Write, as a colour it cannot read does.
func (p *Page) Text(x, y float64, font *Font, size float64, colour string, anchor Anchor, s string) {
	fill, err := parseColour(colour)
	if err == nil {
		err = p.text(x-anchor.before()*Measure(font, size, s), y, font, size, fill, s)
	}
	p.doc.fail(err)
}

// Line draws a line from (x1, y1) to (x2, y2), width mm wide.
func (p *Page) Line(x1, y1, x2, y2 float64, colour string, width float64) {
	stroke, err := parseColour(colour)
	p.doc.fail(err)
	var path bytes.Buffer
	put(&path, x1, y1, "m", x2, y2, "l")
	p.draw(path.String(), paint{stroke: stroke, width: width})
}

// Rect draws a rectangle filled with fill and outlined with stroke, width mm wide; "none" leaves either out.
func (p *Page) Rect(x, y, w, h float64, fill, stroke string, width float64) {
	inside, err := parseColour(fill)
	p.doc.fail(err)
	edge, err := parseColour(stroke)
	p.doc.fail(err)
	var path bytes.Buffer
	put(&path, x, y, w, h, "re")
	p.draw(path.String(), paint{fill: inside, stroke: edge, width: width})
}

// fail keeps the first error a page meets, for Write to return.
func (d *Doc) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

// colour is an sRGB colour, each part 0 to 1, with its opacity.
type colour struct{ r, g, b, a float64 }

// parseColour reads a colour as the drawings write one: #rgb, #rrggbb, rgb() or rgba(); none is nil.
func parseColour(v string) (*colour, error) {
	switch {
	case v == "none":
		return nil, nil
	case strings.HasPrefix(v, "#"):
		hex := v[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if n, err := strconv.ParseUint(hex, 16, 32); err == nil && len(hex) == 6 {
			return &colour{float64(n>>16) / 255, float64(n>>8&255) / 255, float64(n&255) / 255, 1}, nil
		}
	case strings.HasSuffix(v, ")"):
		name, args, _ := strings.Cut(strings.TrimSuffix(v, ")"), "(")
		parts, err := numbers(args)
		if err == nil && (name == "rgb" && len(parts) == 3 || name == "rgba" && len(parts) == 4) {
			parts = append(parts, 1)
			clamp := func(x float64) float64 { return math.Min(1, math.Max(0, x)) }
			return &colour{clamp(parts[0] / 255), clamp(parts[1] / 255), clamp(parts[2] / 255), clamp(parts[3])}, nil
		}
	}
	return nil, fmt.Errorf("colour %q not supported", v)
}

// paint is how a path is painted: its fill and its stroke, nil for none, and the stroke's line.
type paint struct {
	fill, stroke *colour
	width        float64
	dash         []float64
	cap, join    int // as PDF numbers them: butt, round, square; miter, round, bevel
	evenOdd      bool
}

// draw paints a path given as its construction operators.
func (c *canvas) draw(path string, p paint) {
	if p.width <= 0 {
		p.stroke = nil
	}
	if p.fill == nil && p.stroke == nil {
		return
	}
	put(&c.b, "q")
	c.alpha(p.fill, p.stroke)
	op := "S"
	if f := p.fill; f != nil {
		put(&c.b, f.r, f.g, f.b, "rg")
		op = "f"
		if p.stroke != nil {
			op = "B"
		}
		if p.evenOdd {
			op += "*"
		}
	}
	if s := p.stroke; s != nil {
		put(&c.b, s.r, s.g, s.b, "RG", p.width, "w")
		if p.cap != 0 {
			put(&c.b, p.cap, "J")
		}
		if p.join != 0 {
			put(&c.b, p.join, "j")
		}
		if len(p.dash) > 0 {
			dash := make([]string, len(p.dash))
			for i, d := range p.dash {
				dash[i] = num(d, 3)
			}
			put(&c.b, "["+strings.Join(dash, " ")+"]", 0, "d")
		}
	}
	c.b.WriteString(path)
	put(&c.b, op, "Q")
}

// text writes s in font, size units high, with its baseline from (x, y) on.
func (c *canvas) text(x, y float64, font *Font, size float64, fill *colour, s string) error {
	if fill == nil || s == "" {
		return nil
	}
	glyphs, err := c.doc.glyphs(font, s)
	if err != nil {
		return err
	}
	put(&c.b, "q")
	c.alpha(fill, nil)
	// The text matrix turns y back up, which the page turned down.
	put(&c.b, fill.r, fill.g, fill.b, "rg", "BT", "/"+font.name, 1, "Tf", size, 0, 0, -size, x, y, "Tm", "<"+glyphs+">", "Tj", "ET", "Q")
	return nil
}

// glyphs is s as font's glyph ids in hex, as Identity-H encodes them; it notes the glyphs for the file.
func (d *Doc) glyphs(font *Font, s string) (string, error) {
	used := d.used[font]
	if used == nil {
		used = map[uint16]rune{}
		d.used[font] = used
	}
	var b strings.Builder
	for _, r := range s {
		g := font.glyph(r)
		if g == 0 {
			return "", fmt.Errorf("pdf: %s has no glyph for %q (U+%04X)", font.name, r, r)
		}
		if _, ok := used[g]; !ok {
			used[g] = r
		}
		fmt.Fprintf(&b, "%04X", g)
	}
	return b.String(), nil
}

// alpha sets the transparency of what follows, where the fill or the stroke has some.
func (c *canvas) alpha(fill, stroke *colour) {
	a := [2]float64{1, 1}
	for i, part := range []*colour{fill, stroke} {
		if part != nil {
			a[i] = math.Round(part.a*1000) / 1000
		}
	}
	if a == [2]float64{1, 1} {
		return
	}
	k := slices.Index(c.doc.alphas, a)
	if k < 0 {
		c.doc.alphas, k = append(c.doc.alphas, a), len(c.doc.alphas)
	}
	put(&c.b, "/G"+strconv.Itoa(k), "gs")
}

// precise is a number put with six decimals, as the entries of a matrix want.
type precise float64

// put writes an operator line of a content stream: numbers to three decimals, precise ones to six, strings as
// they are.
func put(b *bytes.Buffer, args ...any) {
	for i, arg := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		switch v := arg.(type) {
		case float64:
			b.WriteString(num(v, 3))
		case precise:
			b.WriteString(num(float64(v), 6))
		case int:
			b.WriteString(strconv.Itoa(v))
		case string:
			b.WriteString(v)
		default:
			panic(fmt.Sprintf("pdf: put %T", arg))
		}
	}
	b.WriteByte('\n')
}

// num is v to places decimals, with no trailing zeros.
func num(v float64, places int) string {
	scale := math.Pow10(places)
	s := strconv.FormatFloat(math.Round(v*scale)/scale, 'f', -1, 64)
	if s == "-0" {
		return "0"
	}
	return s
}

// Write writes the document out as PDF; the same pages make the same bytes.
func (d *Doc) Write(out io.Writer) error {
	if d.err != nil {
		return d.err
	}
	if len(d.pages) == 0 {
		return errors.New("pdf: a document with no pages")
	}
	var used []*Font
	for _, f := range fonts {
		if len(d.used[f]) > 0 {
			used = append(used, f)
		}
	}
	// The objects: the catalog, the page tree, the info, the resources the pages share, five for each font,
	// then each page and its content.
	const fontObjects = 5
	firstFont := 5
	firstPage := firstFont + fontObjects*len(used)
	w := &writer{}
	w.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	w.object("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, len(d.pages))
	for i := range d.pages {
		kids[i] = fmt.Sprintf("%d 0 R", firstPage+2*i)
	}
	w.object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	info := "<< /Title " + textString(d.title) + " /Creator (Magic Rooms)"
	if !d.Created.IsZero() {
		info += " /CreationDate (" + date(d.Created) + ")"
	}
	w.object(info + " >>")
	resources := "<<"
	if len(used) > 0 {
		resources += " /Font <<"
		for i, f := range used {
			resources += fmt.Sprintf(" /%s %d 0 R", f.name, firstFont+fontObjects*i)
		}
		resources += " >>"
	}
	if len(d.alphas) > 0 {
		resources += " /ExtGState <<"
		for k, a := range d.alphas {
			resources += fmt.Sprintf(" /G%d << /ca %s /CA %s >>", k, num(a[0], 3), num(a[1], 3))
		}
		resources += " >>"
	}
	w.object(resources + " >>")
	for i, f := range used {
		f.embed(w, d.used[f], firstFont+fontObjects*i)
	}
	for i, p := range d.pages {
		w.object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources 4 0 R /Contents %d 0 R >>",
			num(p.width*pt, 3), num(p.height*pt, 3), firstPage+2*i+1))
		// Millimetres with y down, and SVG's miter limit.
		var content bytes.Buffer
		put(&content, precise(pt), 0, 0, precise(-pt), 0, precise(p.height*pt), "cm", 4, "M")
		content.Write(p.b.Bytes())
		w.stream("", content.Bytes())
	}
	at := w.Len()
	fmt.Fprintf(w, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets)+1)
	for _, offset := range w.offsets {
		fmt.Fprintf(w, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(w, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets)+1, at)
	_, err := out.Write(w.Bytes())
	return err
}

// writer lays a PDF file out: its objects, numbered in the order written, and where each starts.
type writer struct {
	bytes.Buffer
	offsets []int
}

func (w *writer) object(body string) {
	w.offsets = append(w.offsets, w.Len())
	fmt.Fprintf(w, "%d 0 obj\n%s\nendobj\n", len(w.offsets), body)
}

// stream writes an object of data, Flate-compressed; dict adds entries to its dictionary.
func (w *writer) stream(dict string, data []byte) {
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	zw.Write(data)
	zw.Close()
	w.object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode%s >>\nstream\n%s\nendstream", z.Len(), dict, z.Bytes()))
}

// textString is s as a PDF text string: UTF-16 with its byte order mark, in hex.
func textString(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, unit := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", unit)
	}
	return b.String() + ">"
}

// date is t as a PDF date: D:YYYYMMDDHHmmSS and its offset from UTC.
func date(t time.Time) string {
	s := "D:" + t.Format("20060102150405")
	_, offset := t.Zone()
	if offset == 0 {
		return s + "Z"
	}
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	return fmt.Sprintf("%s%c%02d'%02d'", s, sign, offset/3600, offset/60%60)
}
