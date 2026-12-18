package pdf

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The samples are drawings the planner exported (a plan, and a wall with a window, a radiator and an arch): every
// element in them must convert, and the file must hold together and give its text back.
func TestSamples(t *testing.T) {
	doc := New("Кухня")
	for _, name := range []string{"plan", "elevation"} {
		svg, err := os.ReadFile("testdata/" + name + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		w, h, err := DrawingSize(string(svg))
		if err != nil {
			t.Fatal(err)
		}
		page := doc.Page(w*0.05+20, h*0.05+30)
		page.Text(10, 15, SansBold, 5, "#3a3734", Start, "Кухня 3×4 м")
		if err := page.Drawing(string(svg), 10, 20, 0.05); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var file, again bytes.Buffer
	if err := doc.Write(&file); err != nil {
		t.Fatal(err)
	}
	if err := doc.Write(&again); err != nil || !bytes.Equal(file.Bytes(), again.Bytes()) {
		t.Fatal("writing the document twice made two files")
	}
	checkXref(t, file.Bytes())
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Log("no pdftotext to read the text back")
		return
	}
	var text, complaints bytes.Buffer
	cmd := exec.Command("pdftotext", "-enc", "UTF-8", "-", "-")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = &file, &text, &complaints
	if err := cmd.Run(); err != nil || complaints.Len() > 0 {
		t.Fatalf("pdftotext: %v %s", err, complaints.String())
	}
	for _, want := range []string{"Кухня 3×4 м", "Wall C · 4000 mm", "Fridge"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the text read back has no %q:\n%s", want, text.String())
		}
	}
}

// checkXref checks what a reader leans on first: each entry of the cross-reference table points at its object.
func checkXref(t *testing.T, file []byte) {
	t.Helper()
	var at, first, count int
	if _, err := fmt.Sscanf(string(file[bytes.LastIndex(file, []byte("startxref")):]), "startxref\n%d", &at); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Sscanf(string(file[at:]), "xref\n%d %d\n", &first, &count); err != nil {
		t.Fatal(err)
	}
	entries := file[at+len(fmt.Sprintf("xref\n%d %d\n", first, count)):]
	for i := 1; i < count; i++ {
		var offset int
		fmt.Sscanf(string(entries[20*i:20*i+10]), "%d", &offset)
		if !bytes.HasPrefix(file[offset:], fmt.Appendf(nil, "%d 0 obj", i)) {
			t.Errorf("object %d is not at %d", i, offset)
		}
	}
}

// drawing is a drawing of the planner's form with a style sheet and its elements.
func drawing(css, body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" class="d" viewBox="0 0 100 100"><style>` + css + `</style>` + body + `</svg>`
}

// What an element is drawn with comes from the cascade, and an arc from its flags.
func TestConversion(t *testing.T) {
	const square = `width="10" height="10"`
	for _, row := range []struct{ name, css, body, want, not string }{
		{"a more specific rule wins, over the order and the attribute", `.d .m.t{fill:#00ff00} .d .m{fill:#ff0000}`,
			`<rect class="m t" fill="#0000ff" ` + square + `/>`, "0 1 0 rg", ""},
		{"of rules alike the later wins", `.d .m{fill:#ff0000} .d .m{fill:#00ff00}`, `<rect class="m" ` + square + `/>`, "0 1 0 rg", ""},
		{"an attribute counts where no rule sets it", `.d .m{fill:none;stroke:#000}`, `<rect class="m" stroke-width="3" ` + square + `/>`, "3 w", ""},
		{"a group's style is inherited", `.d .g{fill:#0000ff}`, `<g class="g"><rect ` + square + `/></g>`, "0 0 1 rg", ""},
		{"no fill and no stroke paint nothing", `.d .w{fill:none}`, `<polygon class="w" points="0,0 10,0 10,10"/>`, "", " m\n"},
		{"an arc turns the way its sweep says", `.d .s{fill:none;stroke:#000}`, `<path class="s" d="M0,0 a10,10 0 0 1 10,10"/>`,
			"5.523 0 10 4.477 10 10 c", ""},
	} {
		page := New("").Page(100, 100)
		if err := page.Drawing(drawing(row.css, row.body), 0, 0, 1); err != nil {
			t.Fatalf("%s: %v", row.name, err)
		}
		content := page.b.String()
		if !strings.Contains(content, row.want) || row.not != "" && strings.Contains(content, row.not) {
			t.Errorf("%s: drawn as\n%s", row.name, content)
		}
	}
}

// What the drawings do not use is refused by name, not drawn some other way.
func TestRefused(t *testing.T) {
	for _, row := range []struct{ css, body, named string }{
		{"", `<rect rx="2" width="10" height="10"/>`, "rx"},
		{"", `<path d="M0,0 C1,1 2,2 3,3"/>`, "C"},
		{".d .t{font:500 10px 'IBM Plex Sans'}", `<text class="t">a<tspan>b</tspan></text>`, "tspan"},
		{"", `<g transform="translate(5 5)"/>`, "translate"},
		{".d>.x{fill:#000}", "", ".d>.x"},
		{".d .x{opacity:.5}", "", "opacity"},
		{".d .x{font:700 12px Arial}", "", "Arial"},
		{"", `<rect fill="red" width="10" height="10"/>`, "red"},
	} {
		err := New("").Page(100, 100).Drawing(drawing(row.css, row.body), 0, 0, 1)
		if err == nil || !strings.Contains(err.Error(), row.named) {
			t.Errorf("%s%s: %v, want an error naming %s", row.css, row.body, err, row.named)
		}
	}
}

// A subset keeps the glyphs a composite is made of: й is и with a breve.
func TestSubsetKeepsParts(t *testing.T) {
	sub, err := parseFont(Sans.subset([]uint16{Sans.glyph('й')}))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "йи" {
		if len(sub.glyphData(Sans.glyph(r))) == 0 {
			t.Errorf("the subset lost %c", r)
		}
	}
	if len(sub.glyphData(Sans.glyph('Z'))) != 0 {
		t.Error("the subset kept Z, which is not drawn")
	}
}
