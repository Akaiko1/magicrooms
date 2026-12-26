// Package server is the planner's web interface: the page, and the API it plans, draws and saves with.
package server

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/export"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
	"github.com/Akaiko1/magicrooms/internal/texture"
)

//go:embed web
var web embed.FS

// Server serves the page and the API.
type Server struct {
	cat *catalog.Catalog
	out string
	log *slog.Logger
}

// New is a server of a catalog that saves into out.
func New(cat *catalog.Catalog, out string, log *slog.Logger) *Server {
	return &Server{cat: cat, out: out, log: log}
}

// Handler routes the requests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	page, _ := fs.Sub(web, "web")
	mux.Handle("GET /", http.FileServer(http.FS(page)))
	mux.Handle("GET /textures/", http.StripPrefix("/textures/", http.FileServer(http.Dir(filepath.Join(s.cat.Dir, "textures")))))
	mux.HandleFunc("GET /tinted/{colour}/{texture}", s.tinted)
	mux.Handle("GET "+filesPath, http.StripPrefix(filesPath, http.FileServer(http.Dir(s.out))))
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("POST /api/new", s.newPlan)
	mux.HandleFunc("POST /api/arrange", s.arrange)
	mux.HandleFunc("POST /api/build", s.build)
	mux.HandleFunc("POST /api/refit", s.refit)
	mux.HandleFunc("POST /api/place", s.place)
	mux.HandleFunc("POST /api/open", s.open)
	mux.HandleFunc("POST /api/model", s.model)
	mux.HandleFunc("POST /api/cloud", s.cloud)
	mux.HandleFunc("POST /api/save", s.save)
	mux.HandleFunc("POST /api/file", s.file)
	return s.logged(mux)
}

func (s *Server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.log.Info("request", "path", r.URL.Path, "ms", time.Since(start).Milliseconds())
		}
	})
}

func (s *Server) fail(w http.ResponseWriter, status int, err error) {
	s.log.Warn("refused", "error", err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *Server) reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.log.Warn("reply", "error", err)
	}
}

// maxBody is the largest request the API reads: a plan is a few kilobytes.
const maxBody = 4 << 20

// filesPath is where the saved files are served.
const filesPath = "/files/"

// decode reads a request with a plan into into; readSpec checks that plan too.
func (s *Server) decode(r *http.Request, into any, spec func() *plan.Spec) error {
	if err := plan.Decode(io.LimitReader(r.Body, maxBody), into); err != nil {
		return fmt.Errorf("the request: %w", err)
	}
	if spec() == nil {
		return errors.New("the request has no plan")
	}
	return nil
}
func (s *Server) readSpec(r *http.Request, into any, spec func() *plan.Spec) error {
	if err := s.decode(r, into, spec); err != nil {
		return err
	}
	return spec().Check(s.cat)
}

func (s *Server) catalog(w http.ResponseWriter, _ *http.Request) {
	// The chairs each table comes with and the stools each bar counter does, by kind and model.
	seats := map[string]map[string][]plan.Seat{catalog.KindDining: {}, catalog.KindBar: {}}
	for _, table := range s.cat.Appliances.Values[catalog.KindDining].Options {
		seats[catalog.KindDining][table.ID] = plan.DefaultSeats(s.cat, table)
	}
	for _, bar := range s.cat.Appliances.Values[catalog.KindBar].Options { // none where the catalog has no bar counters
		seats[catalog.KindBar][bar.ID] = plan.BarSeats(s.cat, bar)
	}
	type table struct {
		Shape string `json:"shape"`
		Name  string `json:"name"`  // what a table or a bar counter of the shape is called
		Model string `json:"model"` // the one a new one of the shape is
	}
	tables := make([]table, 0, len(catalog.TableShapes))
	for _, shape := range catalog.TableShapes {
		tables = append(tables, table{shape, catalog.TableNames[shape], s.cat.Table(shape).ID})
	}
	bars := []table{}
	for _, shape := range catalog.BarShapes {
		if s.cat.Bars() {
			bars = append(bars, table{shape, catalog.BarNames[shape], s.cat.Bar(shape).ID})
		}
	}
	type corner struct {
		Shape catalog.CornerShape `json:"shape"`
		Name  string              `json:"name"` // what a corner unit of the shape is called on the form
	}
	corners := make([]corner, 0, len(catalog.CornerShapes))
	for _, shape := range catalog.CornerShapes {
		corners = append(corners, corner{shape, catalog.CornerNames[shape]})
	}
	// What a new plan of each kind of room is called, and what its files end in.
	names, files := map[string]string{}, map[string]string{}
	for _, space := range s.cat.Spaces {
		names[space.ID], files[space.ID] = plan.DefaultName(space), plan.FileSuffix(space.ID)
	}
	s.reply(w, map[string]any{"catalog": s.cat, "names": names, "files": files, "layouts": plan.Layouts, "openings": s.cat.OpeningKinds(), "frames": s.cat.Frames(), "tables": tables, "bars": bars, "corners": corners, "doors": export.DoorWays(), "seats": seats,
		"inside": map[string]float64{"unit": plan.InsideUnit, "furniture": plan.InsideFurniture}, "ellipse": geom.EllipseCorners, "overhang": plan.IslandBack(s.cat),
		"cooktop": map[string]float64{"forward": plan.BehindTap, "edge": plan.CutoutEdge("hob"), "aside": plan.Aside, "sink_edge": plan.CutoutEdge("sink"),
			"thick": plan.CooktopThick, "rise_gas": plan.HobRise(catalog.Appliance{Fuel: "gas"}), "rise": plan.HobRise(catalog.Appliance{})},
		"tap":   map[string]float64{"behind": plan.TapBehind, "radius": plan.TapRadius, "reach": plan.TapReach, "height": plan.TapHeight},
		"proud": plan.Proud, "leg_corners": plan.LegCorners, "rest_on": plan.RestOn, "air_from": plan.AirFrom, "touching": plan.Touching,
		"quadrant": map[string]float64{"round": plan.QuadrantRound, "corners": plan.QuadrantCorners}, "hung_within": plan.HungWithin, "chair_back": plan.ChairBack})
}

// tinted is a texture of the catalog, by its id, recoloured to a colour (rrggbb): the image the 3D view
// draws and the GLB holds; the cloud takes its colours from it before it is a JPEG.
func (s *Server) tinted(w http.ResponseWriter, r *http.Request) {
	colour := "#" + r.PathValue("colour")
	found, ok := s.cat.Texture(r.PathValue("texture"))
	if !ok || !catalog.IsColour(colour) {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no texture %q in colour %q", r.PathValue("texture"), colour))
		return
	}
	data, err := texture.File(s.cat.Dir, found.File, colour)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}

// result is what the page shows of a plan.
type result struct {
	Spec       *plan.Spec     `json:"spec"`
	Notes      []string       `json:"notes"`
	Analysis   *plan.Analysis `json:"analysis"`
	Plan       string         `json:"plan"`
	PlanTop    float64        `json:"plan_top"`
	Elevations []elevation    `json:"elevations"`
	Openings   []plan.Opening `json:"openings"` // what can be added to its walls, one of each kind
}

type elevation struct {
	Wall int    `json:"wall"`
	Name string `json:"name"`
	SVG  string `json:"svg"`
	Runs bool   `json:"runs"` // units or things of furniture stand or hang at the wall (plan.Analysis.Against, StandsAt)
}

func (s *Server) result(spec *plan.Spec, notes []string) result {
	spec.Lists(s.cat)
	a := plan.Analyse(s.cat, spec)
	sc := scene.Build(s.cat, spec, a)
	out := result{Spec: spec, Notes: notes, Analysis: a, Plan: export.Plan(s.cat, spec, a, true), PlanTop: export.PlanTop(s.cat, a), Openings: plan.DefaultOpenings(s.cat, spec.Room.Height)}
	if out.Notes == nil {
		out.Notes = []string{}
	}
	for i := range a.Walls {
		runs := false
		for _, p := range slices.Concat(a.Placed, a.Uppers) {
			runs = runs || slices.ContainsFunc(a.Against(p), func(arm plan.Placed) bool { return arm.Line.Wall == i })
		}
		for _, p := range a.Pieces {
			at, _, ok := a.StandsAt(p)
			runs = runs || ok && at.Index == i
		}
		out.Elevations = append(out.Elevations, elevation{Wall: i, Name: plan.WallName(i), SVG: export.Elevation(s.cat, spec, a, sc, i), Runs: runs})
	}
	return out
}

func (s *Server) newPlan(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Space  string `json:"space"` // left out: a kitchen
		Shape  string `json:"shape"`
		Layout string `json:"layout"`
	}
	if err := plan.Decode(io.LimitReader(r.Body, maxBody), &request); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	spec, err := plan.NewSpec(s.cat, cmp.Or(request.Space, catalog.SpaceKitchen), request.Shape)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if request.Layout != "" {
		spec.Layout = request.Layout
	}
	if err := spec.Check(s.cat); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	notes := plan.Arrange(s.cat, spec)
	s.reply(w, s.result(spec, notes))
}

func (s *Server) arrange(w http.ResponseWriter, r *http.Request) {
	var spec *plan.Spec
	if err := s.readSpec(r, &spec, func() *plan.Spec { return spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	notes := plan.Arrange(s.cat, spec)
	s.reply(w, s.result(spec, notes))
}

// open builds the plan of a file, of this planner or an earlier one.
func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	var spec *plan.Spec
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err == nil {
		spec, err = plan.Read(s.cat, data)
	}
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.reply(w, s.result(spec, nil))
}

func (s *Server) build(w http.ResponseWriter, r *http.Request) {
	var spec *plan.Spec
	if err := s.readSpec(r, &spec, func() *plan.Spec { return spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.reply(w, s.result(spec, nil))
}

// refit builds a plan whose room has other walls than it had (was): what is at the walls goes with them, to saying which
// wall each is now (plan.Refit). With arrange it is laid out anew then.
func (s *Server) refit(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Spec *plan.Spec `json:"spec"`
		Was  plan.Room  `json:"was"`
		To   []int      `json:"to"`
		// Arrange lays the room out anew in its new walls.
		Arrange bool `json:"arrange"`
	}
	// Refit checks the plan, before and after: until it is done the openings and the units name the walls there were.
	err := s.decode(r, &request, func() *plan.Spec { return request.Spec })
	if err == nil {
		err = plan.Refit(s.cat, request.Spec, request.Was, request.To)
	}
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var notes []string
	if request.Arrange {
		notes = plan.Arrange(s.cat, request.Spec)
	}
	s.reply(w, s.result(request.Spec, notes))
}

// place builds a plan whose last item, a thing of furniture.yaml, is new to it and stands wherever there is a good place
// for it (plan.Place): by the item selected (near) of those as good, -1 for none.
func (s *Server) place(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Spec *plan.Spec `json:"spec"`
		Near int        `json:"near"`
	}
	err := s.readSpec(r, &request, func() *plan.Spec { return request.Spec })
	if err == nil {
		err = plan.Place(s.cat, request.Spec, request.Near)
	}
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.reply(w, s.result(request.Spec, nil))
}

// meshJSON is a mesh for the page: its arrays little-endian, base64.
type meshJSON struct {
	Material  string `json:"material"`
	Positions string `json:"positions"`
	Normals   string `json:"normals"`
	UVs       string `json:"uvs"`
	Indices   string `json:"indices"`
}

func encode(values any) string {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, values)
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func (s *Server) model(w http.ResponseWriter, r *http.Request) {
	var spec *plan.Spec
	if err := s.readSpec(r, &spec, func() *plan.Spec { return spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	sc := scene.Build(s.cat, spec, plan.Analyse(s.cat, spec))
	type objectJSON struct {
		*scene.Object
		Meshes []meshJSON `json:"meshes"`
	}
	objects := make([]objectJSON, 0, len(sc.Objects))
	for _, o := range sc.Objects {
		entry := objectJSON{Object: o}
		for _, m := range o.Meshes {
			if len(m.Indices) > 0 {
				entry.Meshes = append(entry.Meshes, meshJSON{m.Material, encode(m.Positions), encode(m.Normals), encode(m.UVs), encode(m.Indices)})
			}
		}
		objects = append(objects, entry)
	}
	s.reply(w, map[string]any{"objects": objects, "materials": sc.Materials, "height": sc.Height})
}

// spacingRange is the point spacing the page and the CLI may ask for: finer makes clouds too large to
// draw, coarser too sparse to read.
var spacingRange = [2]float64{0.003, 0.1}

func checkSpacing(spacing float64) error {
	if !(spacing >= spacingRange[0] && spacing <= spacingRange[1]) {
		return fmt.Errorf("spacing %g: from %g to %g m", spacing, spacingRange[0], spacingRange[1])
	}
	return nil
}

// cloud sends the point cloud: a count, then positions (float32 x3), normals (int8 x3, of 127), colours
// (uint8 x3), classes (uint8) and walls (int8), each array whole in turn.
func (s *Server) cloud(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Spec    *plan.Spec `json:"spec"`
		Spacing float64    `json:"spacing"`
	}
	if err := s.readSpec(r, &request, func() *plan.Spec { return request.Spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err := checkSpacing(request.Spacing); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	spec := request.Spec
	cloud, err := export.Sample(s.cat, scene.Build(s.cat, spec, plan.Analyse(s.cat, spec)), request.Spacing, 1)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	normals := make([]int8, len(cloud.Normals))
	for i, n := range cloud.Normals {
		normals[i] = int8(math.Round(float64(n) * 127))
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	for _, part := range []any{uint32(cloud.Len()), cloud.Positions, normals, cloud.Colours, cloud.Classes, cloud.Walls} {
		if err := binary.Write(w, binary.LittleEndian, part); err != nil {
			s.log.Warn("cloud", "error", err)
			return
		}
	}
}

// saved is a file a save wrote.
type saved struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Spec    *plan.Spec `json:"spec"`
		Formats []string   `json:"formats"`
		Spacing float64    `json:"spacing"`
	}
	if err := s.readSpec(r, &request, func() *plan.Spec { return request.Spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	files, err := Save(s.cat, request.Spec, s.out, request.Formats, request.Spacing)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	var out []saved
	for _, file := range files {
		info, _ := os.Stat(file)
		rel, _ := filepath.Rel(s.out, file)
		size := int64(0)
		if info != nil {
			size = info.Size()
		}
		// A plan's name may have what means something in a URL.
		link := url.URL{Path: filesPath + filepath.ToSlash(rel)}
		out = append(out, saved{Name: filepath.Base(file), URL: link.EscapedPath(), Size: size})
	}
	s.log.Info("saved", "name", request.Spec.Name, "formats", strings.Join(request.Formats, ","), "files", len(out))
	folder := filepath.Join(s.out, plan.Folder(request.Spec))
	if whole, err := filepath.Abs(folder); err == nil {
		folder = whole
	}
	s.reply(w, map[string]any{"files": out, "folder": folder})
}

// file answers with the text of a plan's file, written nowhere: the page saves it where the person chooses.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	var spec *plan.Spec
	if err := s.readSpec(r, &spec, func() *plan.Spec { return spec }); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := plan.Write(w, spec); err != nil {
		s.log.Error("plan file", "err", err)
	}
}

// Formats a save writes.
var Formats = []string{"json", "pdf", "glb", "svg", "ply", "xyz"}

// Save writes a plan's files into its folder of out (plan.Folder): the plan itself (json), the project's documents to print (pdf), the 3D
// model (glb), the drawings (svg), the point cloud (ply, xyz). It returns the files written.
func Save(cat *catalog.Catalog, spec *plan.Spec, out string, formats []string, spacing float64) ([]string, error) {
	if len(formats) == 0 {
		return nil, errors.New("no format to save: " + strings.Join(Formats, ", "))
	}
	for _, format := range formats {
		if !slices.Contains(Formats, format) {
			return nil, fmt.Errorf("format %q: one of %s", format, strings.Join(Formats, ", "))
		}
	}
	dir := filepath.Join(out, plan.Folder(spec))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	a := plan.Analyse(cat, spec)
	sc := scene.Build(cat, spec, a)
	var cloud *export.Cloud
	if slices.Contains(formats, "ply") || slices.Contains(formats, "xyz") {
		if err := checkSpacing(spacing); err != nil {
			return nil, err
		}
		var err error
		if cloud, err = export.Sample(cat, sc, spacing, 1); err != nil {
			return nil, err
		}
	}
	var written []string
	write := func(name string, fill func(io.Writer) error) error {
		path := filepath.Join(dir, name)
		temp := path + ".part"
		file, err := os.Create(temp)
		if err != nil {
			return err
		}
		if err := fill(file); err != nil {
			file.Close()
			os.Remove(temp)
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := file.Close(); err != nil {
			return err
		}
		if err := os.Rename(temp, path); err != nil {
			return err
		}
		written = append(written, path)
		return nil
	}
	for _, format := range formats {
		var err error
		switch format {
		case "json":
			err = write(spec.Name+plan.FileSuffix(spec.Space), func(w io.Writer) error { return plan.Write(w, spec) })
		case "pdf":
			var documents []export.Document
			if documents, err = export.Documents(cat, spec, a, sc, time.Now()); err != nil {
				break
			}
			for _, document := range documents {
				if err = write(spec.Name+document.Suffix, document.Doc.Write); err != nil {
					break
				}
			}
		case "glb":
			err = write(spec.Name+".glb", func(w io.Writer) error { return export.GLB(cat, sc, w) })
		case "svg":
			err = write(spec.Name+"_plan.svg", func(w io.Writer) error { _, e := io.WriteString(w, export.Plan(cat, spec, a, false)); return e })
			for i := range a.Walls {
				if err != nil {
					break
				}
				wall := i
				err = write(fmt.Sprintf("%s_wall_%s.svg", spec.Name, plan.WallName(wall)), func(w io.Writer) error {
					_, e := io.WriteString(w, export.Elevation(cat, spec, a, sc, wall))
					return e
				})
			}
		case "ply":
			err = write(spec.Name+".ply", func(w io.Writer) error { return export.PLY(cat, cloud, w) })
		case "xyz":
			err = write(spec.Name+".xyz", func(w io.Writer) error { return export.XYZ(cloud, w) })
		}
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

// Spacing parses a point spacing in millimetres, as the CLI takes it.
func Spacing(mm string) (float64, error) {
	value, err := strconv.ParseFloat(mm, 64)
	if err != nil {
		return 0, fmt.Errorf("spacing %q: millimetres", mm)
	}
	return value / 1000, checkSpacing(value / 1000)
}
