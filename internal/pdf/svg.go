package pdf

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A drawing of the planner (internal/export) goes onto a page styled by its own <style>. What the drawings use
// of SVG and CSS is converted; anything else is refused with an error that names it, as a drawing put down
// wrong without a word is worse than none.

const svgNS = "http://www.w3.org/2000/svg"

// node is an element of a drawing.
type node struct {
	name     string
	attrs    []xml.Attr
	classes  []string
	text     string
	parent   *node
	children []*node
}

func (n *node) attr(name string) (string, bool) {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// geometry is the elements the drawings hold, each with the attributes that place it.
var geometry = map[string][]string{
	"svg":      {"xmlns", "viewBox", "width", "height"},
	"g":        nil,
	"rect":     {"x", "y", "width", "height"},
	"line":     {"x1", "y1", "x2", "y2"},
	"polyline": {"points"},
	"polygon":  {"points"},
	"circle":   {"cx", "cy", "r"},
	"ellipse":  {"cx", "cy", "rx", "ry"},
	"path":     {"d"},
	"text":     {"x", "y"},
}

func parseSVG(src string) (*node, error) {
	decoder := xml.NewDecoder(strings.NewReader(src))
	var root, open *node
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("svg: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Space != "" && t.Name.Space != svgNS || open == nil && root != nil {
				return nil, fmt.Errorf("svg: element <%s> not supported", t.Name.Local)
			}
			n := &node{name: t.Name.Local, attrs: t.Attr, parent: open}
			if class, ok := n.attr("class"); ok {
				n.classes = strings.Fields(class)
			}
			if open == nil {
				root = n
			} else {
				open.children = append(open.children, n)
			}
			open = n
		case xml.EndElement:
			open = open.parent
		case xml.CharData:
			if open != nil {
				open.text += string(t)
			}
		}
	}
	if root == nil || root.name != "svg" {
		return nil, errors.New("svg: not an <svg> element")
	}
	return root, nil
}

func viewBox(root *node) ([4]float64, error) {
	v, _ := root.attr("viewBox")
	box, err := numbers(v)
	if err != nil || len(box) != 4 || box[2] <= 0 || box[3] <= 0 {
		return [4]float64{}, fmt.Errorf("svg: viewBox %q not supported", v)
	}
	return [4]float64(box), nil
}

// DrawingSize is the size of a drawing's viewBox, in its own units: the room's mm in the planner's drawings.
func DrawingSize(svg string) (w, h float64, err error) {
	root, err := parseSVG(svg)
	if err != nil {
		return 0, 0, err
	}
	box, err := viewBox(root)
	return box[2], box[3], err
}

// Drawing puts an SVG drawing on the page with its viewBox's top-left corner at (x, y), scale mm of the page to
// a unit of the drawing: 0.05 puts a drawing in mm at 1:20. Its lines and dashes scale with it, and what lies
// outside its viewBox is cut off, as SVG does. A drawing with anything the conversion does not know fails whole.
func (p *Page) Drawing(svg string, x, y, scale float64) error {
	root, err := parseSVG(svg)
	if err != nil {
		return err
	}
	box, err := viewBox(root)
	if err != nil {
		return err
	}
	c := &converter{canvas: canvas{doc: p.doc}}
	if err := c.sheets(root); err != nil {
		return err
	}
	put(&c.b, "q", precise(scale), 0, 0, precise(scale), precise(x-box[0]*scale), precise(y-box[1]*scale), "cm")
	put(&c.b, box[0], box[1], box[2], box[3], "re", "W", "n")
	if err := c.element(root, style{paint: paint{fill: &colour{0, 0, 0, 1}, width: 1}, fillOpacity: 1}); err != nil {
		return err
	}
	put(&c.b, "Q")
	p.b.Write(c.b.Bytes())
	return nil
}

// converter draws a drawing's elements by its style sheets' rules.
type converter struct {
	canvas
	rules []rule // in the order written
}

// style is what an element is drawn with, as CSS computes it. All of it is inherited.
type style struct {
	paint
	fillOpacity float64
	font        *Font // nil where nothing sets one
	size        float64
	anchor      Anchor
	central     bool // dominant-baseline:central, else alphabetic
}

// painted is the style's paint, with the fill as transparent as fill-opacity makes it.
func (s style) painted() paint {
	p := s.paint
	if p.fill != nil && s.fillOpacity < 1 {
		fill := *p.fill
		fill.a *= s.fillOpacity
		p.fill = &fill
	}
	return p
}

// properties are the CSS properties the drawings use, each setting its part of a style. The same names are
// presentation attributes, all but font.
var properties = map[string]func(*style, string) error{
	"fill":   func(s *style, v string) (err error) { s.fill, err = parseColour(v); return err },
	"stroke": func(s *style, v string) (err error) { s.stroke, err = parseColour(v); return err },
	"fill-opacity": func(s *style, v string) error {
		opacity, err := single(v, 0)
		s.fillOpacity = min(1, opacity)
		return err
	},
	"stroke-width": func(s *style, v string) (err error) {
		s.width, err = single(strings.TrimSuffix(v, "px"), 0)
		return err
	},
	"stroke-dasharray": func(s *style, v string) error {
		if v == "none" {
			s.dash = nil
			return nil
		}
		dash, err := numbers(v)
		if err != nil || len(dash) == 0 || slices.Min(dash) < 0 {
			return fmt.Errorf("%q not supported", v)
		}
		if len(dash)%2 == 1 {
			dash = append(dash, dash...)
		}
		if slices.Max(dash) == 0 {
			dash = nil
		}
		s.dash = dash
		return nil
	},
	"stroke-linecap":    keyword(func(s *style, k int) { s.cap = k }, "butt", "round", "square"),
	"stroke-linejoin":   keyword(func(s *style, k int) { s.join = k }, "miter", "round", "bevel"),
	"fill-rule":         keyword(func(s *style, k int) { s.evenOdd = k == 1 }, "nonzero", "evenodd"),
	"text-anchor":       keyword(func(s *style, k int) { s.anchor = Anchor(k) }, "start", "middle", "end"),
	"dominant-baseline": keyword(func(s *style, k int) { s.central = k == 2 }, "auto", "alphabetic", "central"),
	"font":              fontShorthand,
	"pointer-events":    func(*style, string) error { return nil }, // what the planner's page lets the mouse hit
}

// keyword sets a property that takes one of words, by its place among them.
func keyword(set func(*style, int), words ...string) func(*style, string) error {
	return func(s *style, v string) error {
		k := slices.Index(words, v)
		if k < 0 {
			return fmt.Errorf("%q not supported", v)
		}
		set(s, k)
		return nil
	}
}

// fontShorthand reads the font shorthand as the drawings write it: a weight, a size in px and families, the
// first of them one of ours. A weight we have no face of takes the nearest we have.
func fontShorthand(s *style, v string) error {
	fields := strings.Fields(v)
	weight, k := 400, 0
	for ; k < len(fields); k++ {
		if w, err := single(fields[k], 1); err == nil && w <= 1000 {
			weight = int(w)
		} else if fields[k] == "bold" {
			weight = 700
		} else if fields[k] != "normal" {
			break
		}
	}
	if k == len(fields) || !strings.HasSuffix(fields[k], "px") {
		return fmt.Errorf("%q not supported", v)
	}
	size, err := single(strings.TrimSuffix(fields[k], "px"), 0)
	family, _, _ := strings.Cut(strings.Join(fields[k+1:], " "), ",")
	family = strings.Trim(family, `'" `)
	var font *Font
	for _, f := range fonts {
		if f.family == family && (font == nil || abs(f.weight-weight) < abs(font.weight-weight) ||
			abs(f.weight-weight) == abs(font.weight-weight) && f.weight > font.weight) {
			font = f
		}
	}
	if err != nil || font == nil {
		return fmt.Errorf("%q not supported", v)
	}
	s.font, s.size = font, size
	return nil
}

func abs(v int) int { return max(v, -v) }

// rule is a selector of a style sheet with the declarations it sets: a list of selectors makes a rule of each.
type rule struct {
	compounds   []compound // each a descendant of the one before
	specificity int        // its classes, then its element names
	decls       []decl
}

// compound is a selector of one element: its name, or any where empty, and classes it has.
type compound struct {
	name    string
	classes []string
}

type decl struct {
	set   func(*style, string) error
	value string
}

func (c compound) matches(n *node) bool {
	if c.name != "" && c.name != n.name {
		return false
	}
	for _, class := range c.classes {
		if !slices.Contains(n.classes, class) {
			return false
		}
	}
	return true
}

func (r *rule) matches(n *node) bool {
	last := len(r.compounds) - 1
	if !r.compounds[last].matches(n) {
		return false
	}
	k := last - 1
	for a := n.parent; a != nil && k >= 0; a = a.parent {
		if r.compounds[k].matches(a) {
			k--
		}
	}
	return k < 0
}

// sheets reads the rules of the drawing's style elements.
func (c *converter) sheets(n *node) error {
	for _, child := range n.children {
		if child.name != "style" {
			if err := c.sheets(child); err != nil {
				return err
			}
			continue
		}
		if len(child.attrs) > 0 {
			return fmt.Errorf("svg: <style> attribute %s not supported", child.attrs[0].Name.Local)
		}
		rules, err := parseCSS(child.text)
		if err != nil {
			return err
		}
		c.rules = append(c.rules, rules...)
	}
	return nil
}

// parseCSS reads a style sheet whose selectors are element names and classes, each a descendant of the one before.
func parseCSS(sheet string) ([]rule, error) {
	for {
		from := strings.Index(sheet, "/*")
		if from < 0 {
			break
		}
		to := strings.Index(sheet[from+2:], "*/")
		if to < 0 {
			return nil, errors.New("svg: CSS comment not closed")
		}
		sheet = sheet[:from] + sheet[from+2+to+2:]
	}
	var rules []rule
	for _, block := range strings.Split(sheet, "}") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		selectors, body, ok := strings.Cut(block, "{")
		if !ok || strings.Contains(selectors, "@") {
			return nil, fmt.Errorf("svg: CSS %q not supported", strings.TrimSpace(block))
		}
		var decls []decl
		for _, declaration := range strings.Split(body, ";") {
			if strings.TrimSpace(declaration) == "" {
				continue
			}
			name, value, _ := strings.Cut(declaration, ":")
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			set := properties[name]
			if set == nil {
				return nil, fmt.Errorf("svg: CSS property %s not supported", name)
			}
			if err := set(&style{}, value); err != nil {
				return nil, fmt.Errorf("svg: CSS property %s: %w", name, err)
			}
			decls = append(decls, decl{set, value})
		}
		for _, selector := range strings.Split(selectors, ",") {
			r := rule{decls: decls}
			for _, part := range strings.Fields(selector) {
				words := strings.Split(part, ".")
				for i, word := range words {
					if word == "" && i == 0 {
						continue
					}
					if word == "" || strings.Trim(word, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "" {
						return nil, fmt.Errorf("svg: CSS selector %q not supported", strings.TrimSpace(selector))
					}
				}
				r.compounds = append(r.compounds, compound{name: words[0], classes: words[1:]})
				r.specificity += 1000 * (len(words) - 1)
				if words[0] != "" {
					r.specificity++
				}
			}
			if len(r.compounds) == 0 {
				return nil, fmt.Errorf("svg: CSS selector %q not supported", strings.TrimSpace(selectors))
			}
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// style is n's style: what it inherits, then its presentation attributes, then the rules that match it, the more
// specific and, of the same, the later winning. It also returns the cm operators of n's transform.
func (c *converter) style(n *node, inherited style) (style, string, error) {
	s, transform := inherited, ""
	for _, a := range n.attrs {
		name := a.Name.Local
		set := properties[name]
		switch {
		case a.Name.Space != "":
			return s, "", fmt.Errorf("svg: <%s> attribute %s:%s not supported", n.name, a.Name.Space, name)
		case name == "class", strings.HasPrefix(name, "data-"), slices.Contains(geometry[n.name], name):
		case name == "transform":
			var err error
			if transform, err = transformOf(a.Value); err != nil {
				return s, "", fmt.Errorf("svg: <%s> %w", n.name, err)
			}
		case set != nil && name != "font":
			if err := set(&s, a.Value); err != nil {
				return s, "", fmt.Errorf("svg: <%s> attribute %s: %w", n.name, name, err)
			}
		default:
			return s, "", fmt.Errorf("svg: <%s> attribute %s not supported", n.name, name)
		}
	}
	var matched []*rule
	for i := range c.rules {
		if c.rules[i].matches(n) {
			matched = append(matched, &c.rules[i])
		}
	}
	slices.SortStableFunc(matched, func(a, b *rule) int { return cmp.Compare(a.specificity, b.specificity) })
	for _, r := range matched {
		for _, d := range r.decls {
			_ = d.set(&s, d.value) // read once already
		}
	}
	return s, transform, nil
}

// element draws n and what it holds.
func (c *converter) element(n *node, inherited style) error {
	if n.name == "title" || n.name == "style" {
		return nil // the name the page shows on hover; the rules, read already
	}
	if _, ok := geometry[n.name]; !ok {
		return fmt.Errorf("svg: element <%s> not supported", n.name)
	}
	s, transform, err := c.style(n, inherited)
	if err != nil {
		return err
	}
	if transform != "" {
		put(&c.b, "q")
		c.b.WriteString(transform)
	}
	switch n.name {
	case "svg", "g":
		for _, child := range n.children {
			if err := c.element(child, s); err != nil {
				return err
			}
		}
	case "text":
		err = c.textElement(n, s)
	default:
		err = c.shape(n, s)
	}
	if transform != "" {
		put(&c.b, "Q")
	}
	return err
}

// onlyTitles refuses what a shape or a text holds besides its title.
func onlyTitles(n *node) error {
	for _, child := range n.children {
		if child.name != "title" {
			return fmt.Errorf("svg: element <%s> in <%s> not supported", child.name, n.name)
		}
	}
	return nil
}

// attrs are n's attributes of names as numbers, 0 for one it has not.
func attrs(n *node, names ...string) ([]float64, error) {
	out := make([]float64, len(names))
	for i, name := range names {
		if v, ok := n.attr(name); ok {
			var err error
			if out[i], err = single(v, math.Inf(-1)); err != nil {
				return nil, fmt.Errorf("svg: <%s> attribute %s: %w", n.name, name, err)
			}
		}
	}
	return out, nil
}

func (c *converter) shape(n *node, s style) error {
	if err := onlyTitles(n); err != nil {
		return err
	}
	var path bytes.Buffer
	switch n.name {
	case "rect":
		v, err := attrs(n, "x", "y", "width", "height")
		if err != nil {
			return err
		}
		if v[2] > 0 && v[3] > 0 {
			put(&path, v[0], v[1], v[2], v[3], "re")
		}
	case "line":
		v, err := attrs(n, "x1", "y1", "x2", "y2")
		if err != nil {
			return err
		}
		put(&path, v[0], v[1], "m", v[2], v[3], "l")
	case "polyline", "polygon":
		points, _ := n.attr("points")
		v, err := numbers(points)
		if err != nil || len(v)%2 == 1 {
			return fmt.Errorf("svg: <%s> points %q not supported", n.name, points)
		}
		for i := 0; i < len(v); i += 2 {
			op := "l"
			if i == 0 {
				op = "m"
			}
			put(&path, v[i], v[i+1], op)
		}
		if n.name == "polygon" && len(v) > 0 {
			put(&path, "h")
		}
	case "circle", "ellipse":
		names := []string{"cx", "cy", "rx", "ry"}
		if n.name == "circle" {
			names = []string{"cx", "cy", "r", "r"}
		}
		v, err := attrs(n, names...)
		if err != nil {
			return err
		}
		if cx, cy, rx, ry := v[0], v[1], v[2], v[3]; rx > 0 && ry > 0 {
			put(&path, cx+rx, cy, "m")
			arc(&path, cx+rx, cy, rx, ry, 0, false, true, cx-rx, cy)
			arc(&path, cx-rx, cy, rx, ry, 0, false, true, cx+rx, cy)
			put(&path, "h")
		}
	case "path":
		d, _ := n.attr("d")
		ops, err := pathData(d)
		if err != nil {
			return fmt.Errorf("svg: <path> d: %w", err)
		}
		path.WriteString(ops)
	}
	if path.Len() > 0 {
		c.draw(path.String(), s.painted())
	}
	return nil
}

func (c *converter) textElement(n *node, s style) error {
	if err := onlyTitles(n); err != nil {
		return err
	}
	if s.font == nil {
		return errors.New("svg: <text> with no font")
	}
	if s.stroke != nil {
		return errors.New("svg: <text> with a stroke not supported")
	}
	v, err := attrs(n, "x", "y")
	if err != nil {
		return err
	}
	// Spaces as SVG shows them: line breaks are spaces, a run of them is one, and none at the ends.
	text := strings.Join(strings.FieldsFunc(n.text, func(r rune) bool { return strings.ContainsRune(" \t\n\r", r) }), " ")
	x, y := v[0]-s.anchor.before()*Measure(s.font, s.size, text), v[1]
	if s.central {
		y += s.font.central() * s.size
	}
	return c.text(x, y, s.font, s.size, s.painted().fill, text)
}

// transformOf is the cm operators of a transform attribute: rotations, the one transform the drawings use.
func transformOf(v string) (string, error) {
	var b bytes.Buffer
	for rest := strings.TrimSpace(v); rest != ""; {
		name, args, _ := strings.Cut(rest, "(")
		inner, after, closed := strings.Cut(args, ")")
		a, err := numbers(inner)
		if name = strings.TrimSpace(name); name != "rotate" || !closed || err != nil || len(a) != 1 && len(a) != 3 {
			return "", fmt.Errorf("transform %q not supported", v)
		}
		a = append(a, 0, 0)
		sin, cos := math.Sincos(a[0] * math.Pi / 180)
		cx, cy := a[1], a[2]
		put(&b, precise(cos), precise(sin), precise(-sin), precise(cos), precise(cx-cos*cx+sin*cy), precise(cy-sin*cx-cos*cy), "cm")
		rest = strings.TrimLeft(after, " \t\r\n,")
	}
	return b.String(), nil
}

// scanner reads the numbers of an attribute: apart by spaces or commas, or by nothing where a sign or a second
// point starts the next one.
type scanner struct {
	src string
	at  int
	err error
}

func (s *scanner) skip() {
	for s.at < len(s.src) && strings.IndexByte(" \t\r\n,", s.src[s.at]) >= 0 {
		s.at++
	}
}

func (s *scanner) done() bool { return s.at >= len(s.src) }

func (s *scanner) fail() {
	if s.err == nil {
		s.err = fmt.Errorf("no number at %q", s.src[s.at:])
	}
}

func (s *scanner) num() float64 {
	s.skip()
	from, digits := s.at, 0
	run := func() {
		for s.at < len(s.src) && s.src[s.at] >= '0' && s.src[s.at] <= '9' {
			s.at, digits = s.at+1, digits+1
		}
	}
	if s.at < len(s.src) && (s.src[s.at] == '+' || s.src[s.at] == '-') {
		s.at++
	}
	run()
	if s.at < len(s.src) && s.src[s.at] == '.' {
		s.at++
		run()
	}
	if digits > 0 && s.at < len(s.src) && (s.src[s.at] == 'e' || s.src[s.at] == 'E') {
		at := s.at + 1
		if at < len(s.src) && (s.src[at] == '+' || s.src[at] == '-') {
			at++
		}
		if at < len(s.src) && s.src[at] >= '0' && s.src[at] <= '9' {
			s.at = at
			run()
		}
	}
	v, err := strconv.ParseFloat(s.src[from:s.at], 64)
	if digits == 0 || err != nil {
		s.at = from
		s.fail()
		return 0
	}
	return v
}

// flag reads an arc's flag, a single 0 or 1.
func (s *scanner) flag() bool {
	s.skip()
	if s.at < len(s.src) && (s.src[s.at] == '0' || s.src[s.at] == '1') {
		s.at++
		return s.src[s.at-1] == '1'
	}
	s.fail()
	return false
}

func numbers(v string) ([]float64, error) {
	s := &scanner{src: v}
	var out []float64
	for s.skip(); !s.done() && s.err == nil; s.skip() {
		out = append(out, s.num())
	}
	return out, s.err
}

// single reads an attribute of one number, no less than least.
func single(v string, least float64) (float64, error) {
	n, err := numbers(v)
	if err != nil || len(n) != 1 || n[0] < least {
		return 0, fmt.Errorf("%q not supported", v)
	}
	return n[0], nil
}

// pathData is the construction operators of a path's data: moves, lines, arcs and closes, absolute or relative.
func pathData(d string) (string, error) {
	var b bytes.Buffer
	s := &scanner{src: d}
	var x, y, startX, startY float64 // the current point and where its subpath starts
	var command byte
	for s.skip(); !s.done(); s.skip() {
		if c := s.src[s.at] | 0x20; c >= 'a' && c <= 'z' {
			command = s.src[s.at]
			s.at++
		} else if command == 0 || command|0x20 == 'z' {
			return "", fmt.Errorf("%q: a number with no command", d)
		}
		if b.Len() == 0 && command|0x20 != 'm' {
			return "", fmt.Errorf("%q: no moveto first", d)
		}
		dx, dy := 0.0, 0.0
		if command >= 'a' {
			dx, dy = x, y
		}
		switch command | 0x20 {
		case 'm':
			x, y = s.num()+dx, s.num()+dy
			startX, startY = x, y
			put(&b, x, y, "m")
			command -= 'm' - 'l' // the pairs after a moveto are linetos
		case 'l':
			x, y = s.num()+dx, s.num()+dy
			put(&b, x, y, "l")
		case 'h':
			x = s.num() + dx
			put(&b, x, y, "l")
		case 'v':
			y = s.num() + dy
			put(&b, x, y, "l")
		case 'a':
			rx, ry, angle := s.num(), s.num(), s.num()
			large, sweep := s.flag(), s.flag()
			toX, toY := s.num()+dx, s.num()+dy
			arc(&b, x, y, rx, ry, angle, large, sweep, toX, toY)
			x, y = toX, toY
		case 'z':
			put(&b, "h")
			x, y = startX, startY
		default:
			return "", fmt.Errorf("command %c not supported", command)
		}
		if s.err != nil {
			return "", fmt.Errorf("%q: %w", d, s.err)
		}
	}
	return b.String(), nil
}

// arc draws an SVG arc from (x1, y1) as Bézier curves of at most 90° each, found from its centre as the SVG
// spec's implementation notes find it (SVG 1.1, F.6.5).
func arc(b *bytes.Buffer, x1, y1, rx, ry, angle float64, large, sweep bool, x2, y2 float64) {
	if x1 == x2 && y1 == y2 {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		put(b, x2, y2, "l")
		return
	}
	sin, cos := math.Sincos(angle * math.Pi / 180)
	// The start in the ellipse's axes, from the middle of the chord; radii too short to reach grow to.
	mx, my := (x1-x2)/2, (y1-y2)/2
	px, py := cos*mx+sin*my, -sin*mx+cos*my
	if grow := px*px/(rx*rx) + py*py/(ry*ry); grow > 1 {
		rx, ry = rx*math.Sqrt(grow), ry*math.Sqrt(grow)
	}
	k := math.Sqrt(math.Max(0, (rx*rx*ry*ry-rx*rx*py*py-ry*ry*px*px)/(rx*rx*py*py+ry*ry*px*px)))
	if large == sweep {
		k = -k
	}
	qx, qy := k*rx*py/ry, -k*ry*px/rx // the centre in those axes
	cx, cy := cos*qx-sin*qy+(x1+x2)/2, sin*qx+cos*qy+(y1+y2)/2
	from := math.Atan2((py-qy)/ry, (px-qx)/rx)
	turn := math.Atan2((-py-qy)/ry, (-px-qx)/rx) - from
	if sweep && turn < 0 {
		turn += 2 * math.Pi
	} else if !sweep && turn > 0 {
		turn -= 2 * math.Pi
	}
	n := max(1, int(math.Ceil(math.Abs(turn)/(math.Pi/2)-1e-9)))
	step := turn / float64(n)
	h := 4.0 / 3 * math.Tan(step/4) // how far a control point stands along the tangent of the unit circle
	on := func(ux, uy float64) (float64, float64) { return cx + cos*rx*ux - sin*ry*uy, cy + sin*rx*ux + cos*ry*uy }
	for i := range n {
		t1, t2 := from+float64(i)*step, from+float64(i+1)*step
		ax, ay := on(math.Cos(t1)-h*math.Sin(t1), math.Sin(t1)+h*math.Cos(t1))
		bx, by := on(math.Cos(t2)+h*math.Sin(t2), math.Sin(t2)-h*math.Cos(t2))
		ex, ey := on(math.Cos(t2), math.Sin(t2))
		if i == n-1 {
			ex, ey = x2, y2
		}
		put(b, ax, ay, bx, by, ex, ey, "c")
	}
}
