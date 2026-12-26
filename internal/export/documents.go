package export

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/pdf"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

// The project's documents: the PDF files of an export, to print and hand to whoever makes and fits the kitchen. The
// plan and each wall's elevation on sheets of their own, at a scale (the drawings above), and the specification of
// what goes where. Their sheets are kitchen.yaml's (documents).

// Document is one of the project's documents: what its file's name ends with after the plan's, and the document.
type Document struct {
	Suffix string
	Doc    *pdf.Doc
}

const (
	ink      = "#3a3734" // the drawings' own ink (drawingStyle)
	inkLight = "#6b665f"
	frame    = 0.35 // mm, a sheet's frame; the title block's lines are half that
	padding  = 5    // mm between the frame and a drawing on its sheet
)

// Documents are a plan's project documents, made on day: its plan, its walls' elevations, its specification.
func Documents(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, sc *scene.Scene, day time.Time) ([]Document, error) {
	d := cat.Kitchen.Documents
	drawings := func(title string, svgs []string, titles []string) (*pdf.Doc, error) {
		doc := pdf.New(spec.Name + " · " + title)
		area := drawingArea(d)
		n, err := scaleFor(svgs, area, d.Scales)
		if err != nil {
			return nil, err
		}
		for i, svg := range svgs {
			w, h, _ := pdf.DrawingSize(svg)
			page := framed(doc, d, d.DrawingSheet)
			// The drawing in the middle of its room on the sheet, on the sheet's own paper.
			if err := page.Drawing(paper.ReplaceAllString(svg, ""), area.x+(area.w-w/n)/2, area.y+(area.h-h/n)/2, 1/n); err != nil {
				return nil, fmt.Errorf("%s: %w", titles[i], err)
			}
			titleBlock(page, d, d.DrawingSheet, spec, titles[i], []string{"Scale 1:" + strconv.FormatFloat(n, 'f', -1, 64), sizesNote(spec)}, day, i+1, len(svgs))
		}
		return doc, nil
	}
	planDoc, err := drawings("Plan", []string{Plan(cat, spec, a, false)}, []string{"Plan"})
	if err != nil {
		return nil, err
	}
	var walls, titles []string
	for i := range a.Walls {
		walls = append(walls, Elevation(cat, spec, a, sc, i))
		titles = append(titles, "Wall "+plan.WallName(i)+" · elevation")
	}
	elevations, err := drawings("Elevations", walls, titles)
	if err != nil {
		return nil, err
	}
	return []Document{{"_plan.pdf", planDoc}, {"_elevations.pdf", elevations}, {"_specification.pdf", specification(cat, spec, a, day)}}, nil
}

// paper is the tint a drawing is drawn on (svg.done): on screen, not on a printed sheet.
var paper = regexp.MustCompile(`<rect class="paper"[^>]*/>`)

// box is a part of a sheet: its top-left corner and its size, mm.
type box struct{ x, y, w, h float64 }

// drawingArea is where a drawing goes on its sheet: inside the frame, over the title block, clear of both.
func drawingArea(d catalog.Documents) box {
	size := d.DrawingSheet
	return box{d.Margin + padding, d.Margin + padding, size[0] - 2*d.Margin - 2*padding, size[1] - 2*d.Margin - d.TitleBlock - 2*padding}
}

// scaleFor is the scale, 1:n, drawings go on their sheets at, all at one: the largest of the scales every one of them
// fits at; where none does, the largest whole one they do.
func scaleFor(svgs []string, area box, scales []float64) (float64, error) {
	least := 0.0 // the least n each fits at, the greatest of them
	for _, svg := range svgs {
		w, h, err := pdf.DrawingSize(svg)
		if err != nil {
			return 0, err
		}
		least = math.Max(least, math.Max(w/area.w, h/area.h))
	}
	if i := slices.IndexFunc(scales, func(n float64) bool { return n >= least }); i >= 0 {
		return scales[i], nil
	}
	return math.Ceil(least), nil
}

// framed is a new page of a size with its frame.
func framed(doc *pdf.Doc, d catalog.Documents, size [2]float64) *pdf.Page {
	page := doc.Page(size[0], size[1])
	page.Rect(d.Margin, d.Margin, size[0]-2*d.Margin, size[1]-2*d.Margin, "none", ink, frame)
	return page
}

// titleBlock writes a sheet's title block along its frame's foot: the project and the sheet's title, what its sizes
// are (notes, a line each), the day it was made and which of the document's sheets it is.
func titleBlock(page *pdf.Page, d catalog.Documents, size [2]float64, spec *plan.Spec, title string, notes []string, day time.Time, number, of int) {
	left, right, top := d.Margin, size[0]-d.Margin, size[1]-d.Margin-d.TitleBlock
	width := right - left
	split := []float64{left + width*0.45, left + width*0.8}
	page.Line(left, top, right, top, ink, frame)
	for _, x := range split {
		page.Line(x, top, x, top+d.TitleBlock, ink, frame/2)
	}
	const big, small, pad = 4.2, 2.6, 4
	page.Text(left+pad, top+8, pdf.SansBold, big, ink, pdf.Start, fit(pdf.SansBold, big, spec.Name, split[0]-left-2*pad))
	page.Text(left+pad, top+15, pdf.Sans, 3.2, inkLight, pdf.Start, fit(pdf.Sans, 3.2, title, split[0]-left-2*pad))
	var lines []string
	for _, note := range notes {
		lines = append(lines, wrap(pdf.Sans, small, note, split[1]-split[0]-2*pad)...)
	}
	for i, line := range lines[:min(len(lines), 3)] {
		page.Text(split[0]+pad, top+7+float64(i)*4.5, pdf.Sans, small, ink, pdf.Start, line)
	}
	page.Text(split[1]+pad, top+7, pdf.Sans, small, ink, pdf.Start, day.Format("2 January 2006"))
	page.Text(split[1]+pad, top+11.5, pdf.Sans, small, ink, pdf.Start, fmt.Sprintf("Sheet %d of %d", number, of))
	page.Text(split[1]+pad, top+16, pdf.Sans, small, inkLight, pdf.Start, "Magic Rooms")
}

// sizesNote says what a project's sizes are and where they are measured from.
func sizesNote(spec *plan.Spec) string {
	return "Sizes in mm, along each wall from its " + spec.Corner() + " corner as seen from the room"
}

// printable is a text as a font can write it: what it has no glyph for a question mark.
func printable(font *pdf.Font, s string) string {
	return strings.Map(func(r rune) rune {
		if font.Has(r) {
			return r
		}
		return '?'
	}, s)
}

// fit is a text a font can write (printable), cut short with an ellipsis to fit a width.
func fit(font *pdf.Font, size float64, s string, width float64) string {
	if s = printable(font, s); pdf.Measure(font, size, s) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && pdf.Measure(font, size, string(runes)+"…") > width {
		runes = runes[:len(runes)-1]
	}
	return strings.TrimSpace(string(runes)) + "…"
}

// wrap is a text a font can write (printable) in lines that fit a width, broken between words; a word wider than the
// width is cut short (fit).
func wrap(font *pdf.Font, size float64, s string, width float64) []string {
	var lines []string
	for _, word := range strings.Fields(printable(font, s)) {
		if n := len(lines); n > 0 && pdf.Measure(font, size, lines[n-1]+" "+word) <= width {
			lines[n-1] += " " + word
			continue
		}
		lines = append(lines, fit(font, size, word, width))
	}
	return lines
}

// mm is a length in metres as the documents write it, in whole millimetres.
func mm(metres float64) string { return strconv.Itoa(int(math.Round(metres * 1000))) }

// ---- The specification ---------------------------------------------------------------------------------------------

// column is a column of a table of the specification: its heading, its width (mm, or its share of the page's where
// a table scales its columns to it), whether it holds numbers, which stand to the right in the monospaced font, and
// whether its texts are faint (a name of what the next column says).
type column struct {
	title  string
	width  float64
	number bool
	faint  bool
}

// list lays out the specification's pages: a cursor going down them, a page after another as one fills.
type list struct {
	doc        *pdf.Doc
	d          catalog.Documents
	pages      []*pdf.Page
	y          float64
	left, wide float64
}

const (
	rowHigh  = 6.2 // mm, a row of a table
	lineHigh = 3.8 // mm, each more line of a text that goes on over lines in its cell
	cellText = 2.9 // mm, a table's text
)

func (l *list) page() *pdf.Page { return l.pages[len(l.pages)-1] }

func (l *list) next() {
	l.pages = append(l.pages, framed(l.doc, l.d, l.d.ListSheet))
	l.y = l.d.Margin + 2*padding
}

// room makes room for so much more down the page: on the next page where this one has not that much left.
func (l *list) room(high float64) bool {
	if l.y+high <= l.d.ListSheet[1]-l.d.Margin-l.d.TitleBlock-padding {
		return false
	}
	l.next()
	return true
}

func (l *list) heading(text string) {
	l.room(14 + 2*rowHigh) // a heading stays with its table's first rows
	l.y += 11
	l.page().Text(l.left, l.y, pdf.SansBold, 3.8, ink, pdf.Start, text)
	l.y += 2
}

// table writes rows under the columns' headings, which come again at the top of each page it goes on to; the
// columns' widths are their shares of the page's.
func (l *list) table(columns []column, rows [][]string) {
	total := 0.0
	for _, c := range columns {
		total += c.width
	}
	columns = slices.Clone(columns)
	for i := range columns {
		columns[i].width *= l.wide / total
	}
	head := func() { l.cells(columns, nil, pdf.SansBold, inkLight, ink) }
	head()
	for _, row := range rows {
		if l.room(high(columns, row, pdf.Sans)) {
			head()
		}
		l.cells(columns, row, pdf.Sans, ink, "rgba(58,55,52,0.25)")
	}
}

// pairs writes a list of names and what each is, two columns of a table with no headings and no lines between.
func (l *list) pairs(rows [][2]string) {
	columns := []column{{"", 48, false, true}, {"", l.wide - 48, false, false}}
	for _, row := range rows {
		l.room(high(columns, row[:], pdf.Sans))
		l.cells(columns, row[:], pdf.Sans, ink, "")
	}
}

// texts are a row's texts, or with none the columns' headings, each in the lines it takes in its column (wrap), and
// the fonts they are in.
func texts(columns []column, row []string, font *pdf.Font) ([][]string, []*pdf.Font) {
	lines, fonts := make([][]string, len(columns)), make([]*pdf.Font, len(columns))
	for i, c := range columns {
		text, cellFont := c.title, font
		if row != nil {
			text = row[i]
			if c.number {
				cellFont = pdf.Mono
			}
		}
		lines[i], fonts[i] = wrap(cellFont, cellText, text, c.width-2), cellFont
	}
	return lines, fonts
}

// high is how far down the page a row of a table goes in a font: as many lines as its longest text takes.
func high(columns []column, row []string, font *pdf.Font) float64 {
	lines, _ := texts(columns, row, font)
	most := 1
	for _, cell := range lines {
		most = max(most, len(cell))
	}
	return rowHigh + lineHigh*float64(most-1)
}

// cells writes a row's texts, or with none the columns' headings, from the line under the cursor down, and a line
// under them in a colour (rule), none for "".
func (l *list) cells(columns []column, row []string, font *pdf.Font, colour, rule string) {
	lines, fonts := texts(columns, row, font)
	down := high(columns, row, font)
	l.y += rowHigh
	x := l.left
	for i, c := range columns {
		anchor, at, tint := pdf.Start, x+1, colour
		if c.number {
			anchor, at = pdf.End, x+c.width-1
		}
		if row != nil && c.faint {
			tint = inkLight
		}
		for k, line := range lines[i] {
			l.page().Text(at, l.y+lineHigh*float64(k), fonts[i], cellText, tint, anchor, line)
		}
		x += c.width
	}
	l.y += down - rowHigh
	if rule != "" {
		l.page().Line(l.left, l.y+1.6, l.left+l.wide, l.y+1.6, rule, frame/2)
	}
}

// specification is the list of what the room is: its sizes, a kitchen's units with their models and sizes, what stands in
// the walls, the furniture, the finishes; each thing along a wall as far as the plan measures it from its corner.
func specification(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, day time.Time) *pdf.Doc {
	d := cat.Kitchen.Documents
	doc := pdf.New(spec.Name + " · Specification")
	l := &list{doc: doc, d: d, left: d.Margin + padding, wide: d.ListSheet[0] - 2*d.Margin - 2*padding}
	l.next()
	l.y += 4
	l.page().Text(l.left, l.y, pdf.SansBold, 6, ink, pdf.Start, fit(pdf.SansBold, 6, spec.Name, l.wide))
	l.y += 6
	l.page().Text(l.left, l.y, pdf.Sans, 3.2, inkLight, pdf.Start, "Specification · "+sizesNote(spec))

	l.heading("The room")
	space, _ := cat.Space(spec.Space)
	shape, _ := space.Shape(spec.Room.Shape)
	room := [][2]string{{"Shape", shape.Name}}
	for _, key := range shape.Params.Keys {
		room = append(room, [2]string{shape.Params.Values[key].Label, mm(spec.Room.Sizes[key]) + " mm"})
	}
	room = append(room, [2]string{"Ceiling height", mm(spec.Room.Height) + " mm"})
	if area := a.Summary.Area; area > 0 {
		room = append(room, [2]string{"Floor area", fmt.Sprintf("%.1f m²", area)})
	}
	var walls []string
	for i, wall := range a.Walls {
		walls = append(walls, plan.WallName(i)+" "+mm(wall.Length))
	}
	room = append(room, [2]string{"Walls", strings.Join(walls, " · ")})
	if shape.Free != nil { // no sizes say its shape: its corners do
		var corners []string
		for i, wall := range a.Walls {
			corners = append(corners, fmt.Sprintf("%s%s %.0f°", a.Walls[(i+len(a.Walls)-1)%len(a.Walls)].Name, wall.Name, plan.CornerAngle(a.Outline, i)))
		}
		room = append(room, [2]string{"Corners", strings.Join(corners, " · ")})
	}
	from, kitchen := "From the "+spec.Corner(), space.Planner == catalog.PlannerKitchen
	if kitchen {
		room = append(room, [2]string{"Worktop", fmt.Sprintf("%.2f m", a.Summary.Worktop)})
	} else {
		room = append(room, [2]string{"Floor left free", fmt.Sprintf("%.1f m²", a.Summary.Free)})
	}
	l.pairs(room)

	if kitchen {
		l.heading("Units")
		l.table([]column{{"No.", 7, true, false}, {"Unit", 26, false, false}, {"Model", 37, false, false}, {"Wall", 12, false, false},
			{from, 15, true, false}, {"Off the wall", 13, true, false}, {"Width", 12, true, false}, {"Depth", 12, true, false},
			{"Height", 12, true, false}, {"Above floor", 13, true, false}}, unitRows(cat, spec, a))
	}
	if len(a.Pieces) > 0 {
		l.heading("Furniture")
		l.table([]column{{"No.", 7, true, false}, {"What", 53, false, false}, {"Wall", 12, false, false},
			{from, 15, true, false}, {"Off the wall", 13, true, false}, {"Width", 12, true, false}, {"Depth", 12, true, false},
			{"Height", 12, true, false}, {"Above floor", 13, true, false}}, pieceRows(spec, a))
	}

	// What stands in the walls, then the sockets and switches, each by its middle as an electrician marks it; each numbered
	// by its place in the plan's openings, as the plan names a niche one stands in.
	var walled, plates [][]string
	for i, o := range spec.Room.Openings {
		kind := cat.Openings[o.Kind]
		what, height, sill, depth := a.Names[i], "", "", ""
		if o.Height > 0 {
			height, sill = mm(o.Height), mm(o.Sill)
		}
		if kind.Clear == catalog.ClearRecess {
			depth = mm(plan.NicheDepth(cat, o))
		}
		if kind.Clear == catalog.ClearPlate {
			what += inFrame(cat, o)
		}
		if n := plan.NicheOf(cat, spec.Room, i); n >= 0 {
			what += fmt.Sprintf(", in No. %d at its back", n+1)
		}
		if kind.Clear == catalog.ClearPlate {
			mid, up := o.Middle()
			plates = append(plates, []string{strconv.Itoa(i + 1), what, plan.WallName(o.Wall), mm(spec.Near(a.Walls[o.Wall].Length, mid, mid)),
				mm(up), mm(o.Width), height})
			continue
		}
		walled = append(walled, []string{strconv.Itoa(i + 1), what, plan.WallName(o.Wall),
			mm(spec.Near(a.Walls[o.Wall].Length, o.Offset, o.Offset+o.Width)), mm(o.Width), height, sill, depth})
	}
	if len(walled) > 0 {
		l.heading("In the walls")
		l.table([]column{{"No.", 7, true, false}, {"What", 40, false, false}, {"Wall", 12, false, false}, {from, 15, true, false},
			{"Width", 12, true, false}, {"Height", 12, true, false}, {"Sill", 12, true, false}, {"Depth", 12, true, false}}, walled)
	}
	if len(plates) > 0 {
		l.heading("Sockets and switches")
		l.table([]column{{"No.", 7, true, false}, {"What", 40, false, false}, {"Wall", 12, false, false}, {from + " to its middle", 22, true, false},
			{"Middle above floor", 20, true, false}, {"Width", 12, true, false}, {"Height", 12, true, false}}, plates)
	}

	if len(spec.Items) > len(a.Smalls)+len(a.Pieces) {
		heading := "Furniture"
		if len(a.Pieces) > 0 {
			heading = "Tables with chairs"
		}
		l.heading(heading)
		var rows [][]string
		// Each as it is now, its shape, sizes and legs its own (plan.Furniture), its chairs or stools those at it: not as its
		// model came.
		for i, item := range spec.Items {
			piece, seats := plan.Furniture(cat, item), ""
			what, size := catalog.TableNames[piece.Shape], mm(piece.Width)+" × "+mm(piece.Depth)
			switch {
			case item.Kind == plan.ItemSmall || item.Kind == plan.ItemPiece:
				continue // in a list of their own
			case item.Kind == plan.ItemBench:
				what = cat.Class("bench").Name
			case item.Kind == plan.ItemBar:
				what = catalog.BarNames[piece.Shape] + ", no legs"
				if leg, _ := cat.Kitchen.Bar.Leg(piece.Leg); piece.Legs > 0 {
					what = fmt.Sprintf("%s, %d × %s", catalog.BarNames[piece.Shape], piece.Legs, strings.ToLower(leg.Name))
				}
				for _, bar := range a.Bars {
					if bar.Item == i {
						seats = strconv.Itoa(len(bar.Chairs))
						if bar.Box.Depth > piece.Depth+1e-6 { // an L-shaped or a half-moon one: the box round it, and how deep its top is
							size = mm(bar.Box.Length) + " × " + mm(bar.Box.Depth) + ", " + mm(piece.Depth) + " deep"
						}
					}
				}
			case piece.Shape == catalog.ShapeRound:
				size = "Ø " + mm(piece.Width)
			}
			for _, dining := range a.Dining {
				if dining.Item == i {
					seats = strconv.Itoa(len(dining.Chairs))
				}
			}
			rows = append(rows, []string{strconv.Itoa(i + 1), what, size, mm(piece.Height), seats})
		}
		l.table([]column{{"No.", 7, true, false}, {"What", 50, false, false}, {"Size", 24, true, false}, {"Height", 12, true, false}, {"Seats", 12, true, false}}, rows)
	}

	// The small appliances, numbered with the furniture, as the plan's items are.
	if len(a.Smalls) > 0 {
		l.heading("Small appliances")
		var rows [][]string
		for _, small := range a.Smalls {
			on := "nothing"
			if ref := small.On; ref != nil && ref.Item >= 0 {
				on = cat.Class(cat.ItemClass(spec.Items[ref.Item].Kind, "")).Name
				if made := plan.Furniture(cat, spec.Items[ref.Item]); spec.Items[ref.Item].Kind == plan.ItemPiece {
					on = made.Name + fmt.Sprintf(", No. %d", ref.Item+1)
				}
			} else if p := a.UnitAt(ref); p != nil {
				on = p.Name + ", " + plan.Where(p)
			}
			rows = append(rows, []string{strconv.Itoa(small.Item + 1), plan.Furniture(cat, spec.Items[small.Item]).Name,
				mm(small.Box.Length) + " × " + mm(small.Box.Depth), mm(small.Z1 - small.Z0), on, mm(small.Z0)})
		}
		l.table([]column{{"No.", 7, true, false}, {"What", 40, false, false}, {"Size", 24, true, false}, {"Height", 12, true, false}, {"Stands on", 50, false, false}, {"Above floor", 13, true, false}}, rows)
	}

	l.heading("Finishes")
	var finishes [][2]string
	for _, key := range space.Surfaces {
		finishes = append(finishes, [2]string{cat.Finishes.Values[key].Name, cat.FinishName(spec.Finishes[key])})
	}
	l.pairs(finishes)
	if own := ownFinishes(cat, spec, a); len(own) > 0 {
		l.heading("Finishes of their own")
		l.pairs(own)
	}

	for i, page := range l.pages {
		titleBlock(page, d, d.ListSheet, spec, "Specification", []string{sizesNote(spec)}, day, i+1, len(l.pages))
	}
	return doc
}

// pieceRows are the specification's rows of the things of furniture.yaml, by their numbers: one at a wall by how far
// along it and off it it is.
func pieceRows(spec *plan.Spec, a *plan.Analysis) [][]string {
	var rows [][]string
	for _, p := range a.Pieces {
		what := p.Made.Name
		switch {
		case p.Made.Shape == catalog.BarL && p.Mirrored:
			what += ", its long end at the right"
		case p.Made.Shape == catalog.BarL:
			what += ", its long end at the left"
		case p.Made.Shape != catalog.ShapeRectangle:
			what += ", " + p.Made.Shape
		}
		where, from, off := "Free", "", ""
		if wall, s, ok := a.StandsAt(p); ok {
			where, from = plan.WallName(wall.Index), mm(spec.Near(wall.Length, s, s+p.Box.Length))
			off = mm(math.Max(0, p.Box.Origin.Sub(wall.A).Dot(wall.Normal)))
		}
		rows = append(rows, []string{strconv.Itoa(p.Item + 1), what, where, from, off, mm(p.Box.Length), mm(p.Box.Depth), mm(p.Z1 - p.Z0), mm(p.Z0)})
	}
	return rows
}

// ownFinishes are the finishes units and furniture have of their own, of the surfaces they show: each by its number in
// the specification's units or furniture, in its order there.
func ownFinishes(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis) [][2]string {
	var out [][2]string
	add := func(what string, finishes map[string]catalog.Finish) {
		for _, key := range cat.Finishes.Keys {
			if finish, ok := finishes[key]; ok {
				out = append(out, [2]string{what + ", " + strings.ToLower(cat.Finishes.Values[key].Name), cat.FinishName(finish)})
			}
		}
	}
	for i, p := range listed(spec, a) {
		_, finishes := plan.Owner(cat, spec, p.Run, p.Index, -1)
		add(fmt.Sprintf("Unit No. %d", i+1), finishes)
	}
	for i := range spec.Items {
		_, finishes := plan.Owner(cat, spec, -1, -1, i)
		add(fmt.Sprintf("Furniture No. %d", i+1), finishes)
	}
	return out
}

// listed are the units as the specification lists them: wall by wall (a unit placed freely by the wall it stands at,
// listedAt), the floor's and then the wall's, each in the order of its distance from the corner the plan measures from;
// then the islands', run by run.
func listed(spec *plan.Spec, a *plan.Analysis) []plan.Placed {
	units := slices.Concat(a.Placed, a.Uppers)
	wall := func(p plan.Placed) int {
		if arm, ok := listedAt(a, p); ok {
			return arm.Line.Wall
		}
		return len(a.Walls) + p.Run
	}
	at := func(p plan.Placed) float64 {
		if arm, ok := listedAt(a, p); ok {
			return spec.Near(a.Walls[arm.Line.Wall].Length, arm.S0, arm.S1)
		}
		return p.S0
	}
	slices.SortStableFunc(units, func(p, q plan.Placed) int {
		if w := wall(p) - wall(q); w != 0 {
			return w
		}
		if f, g := catalog.OnFloor(p.Kind.Row), catalog.OnFloor(q.Kind.Row); f != g {
			if f {
				return -1
			}
			return 1
		}
		return cmp.Compare(at(p), at(q))
	})
	return units
}

// listedAt is a unit as the specification lists it at the wall it stands at, as it stands there
// (plan.Analysis.Against): a corner unit of two walls at its own, one standing free at the wall its back is along;
// false for one at no wall.
func listedAt(a *plan.Analysis, p plan.Placed) (plan.Placed, bool) {
	if arms := a.Against(p); len(arms) > 0 {
		return arms[0], true
	}
	return p, false
}

// inFrame says what is in the frame of a socket or a switch with several: how many and which way they go, and of a mixed
// one, as an electrician puts them in, each from the left or from the top; nothing for a single one.
func inFrame(cat *catalog.Catalog, o plan.Opening) string {
	gangs := plan.Gangs(o)
	if len(gangs) == 1 {
		return ""
	}
	way, from := "row", "left"
	if o.Upright {
		way, from = "column", "top"
	}
	var parts []string
	for i := 0; i < len(gangs); {
		n := i + 1
		for n < len(gangs) && gangs[n] == gangs[i] {
			n++
		}
		part := strings.ToLower(cat.Openings[gangs[i]].Name)
		if n-i > 1 {
			part = fmt.Sprintf("%d × %s", n-i, part)
		}
		parts, i = append(parts, part), n
	}
	if len(parts) == 1 {
		return fmt.Sprintf(", %d in a %s", len(gangs), way)
	}
	return fmt.Sprintf(", from the %s: %s", from, strings.Join(parts, ", "))
}

// unitRows are the specification's rows of the units, as listed has them.
func unitRows(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis) [][]string {
	var rows [][]string
	for i, p := range listed(spec, a) {
		var models []string // what it holds: its own model (plan.Model), then what it holds besides (plan.Also)
		if own := plan.Model(cat, p.Module); own.Name != "" {
			// An appliance on its own given sizes other than its model's is that model no more as it came.
			as, near := p.Kind.Size(p.Module.Model), func(a, b float64) bool { return math.Abs(a-b) < 5e-4 }
			if p.Kind.AsModel() && !(near(as.Width, p.S1-p.S0) && near(as.Depth, p.Depth-p.Gap) && near(as.Height, p.Z1-p.Z0)) {
				own.Name += ", resized"
			}
			models = append(models, own.Name)
		}
		for _, kind := range slices.Sorted(maps.Keys(p.Kind.Also)) {
			if also, ok := plan.Also(cat, p.Module, kind); ok {
				models = append(models, also.Name)
			}
		}
		where, from, off := "Island", "", ""
		if spec.Runs[p.Run].Free {
			where = "Placed freely" // by hand, where it was put, lined up with nothing
		}
		if arm, ok := listedAt(a, p); ok {
			where, from, off = plan.WallName(arm.Line.Wall), mm(spec.Near(a.Walls[arm.Line.Wall].Length, arm.S0, arm.S1)), mm(arm.Gap)
		}
		if bend := p.Bend(); bend != nil {
			where += ", " + plan.WallName(bend.Round.Wall) // round its corner, as wide along both
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), p.Kind.Name, strings.Join(models, " + "), where, from, off,
			mm(p.S1 - p.S0), mm(p.Depth - p.Gap), mm(p.Top(cat) - p.Z0), mm(p.Z0)})
	}
	return rows
}
