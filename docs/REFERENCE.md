# Magic Rooms reference

How the planner behaves in detail, what it writes, and what you can change in its catalog. The
[front page](../README.md) has the short version.

## Contents

- [Terms and abbreviations](#terms-and-abbreviations)
- [Running](#running)
- [Using it](#using-it)
- [Saved files](#saved-files)
- [Point classes](#point-classes)
- [The catalog](#the-catalog)
- [Planning rules](#planning-rules)
- [Third-party material](#third-party-material)
- [Development](#development)

## Terms and abbreviations

| Term | Meaning |
|---|---|
| 3D | three-dimensional: the room as a model you turn and look into |
| API | Application Programming Interface: the planner's HTTP endpoints under `/api/` |
| CC0 | Creative Commons Zero: a public-domain dedication; the textures carry it |
| CLI | Command-Line Interface: the `magicrooms` command |
| DW | dishwasher, as the plan labels it |
| GLB | binary glTF: the model, its textures and its buffers in one file |
| glTF | GL Transmission Format 2.0, the Khronos Group's open format for 3D scenes |
| GL | Graphics Library, as in glTF |
| HTTP | Hypertext Transfer Protocol |
| JSON | JavaScript Object Notation: the plan files and the API's data |
| MIT | the MIT Licence of three.js |
| NKBA | National Kitchen & Bath Association (United States): the planning rules come from its guidelines |
| OFL | SIL Open Font Licence of the IBM Plex fonts |
| PLY | Polygon File Format: the binary point cloud with normals, colours and classes |
| RGB | red, green, blue: a point's colour |
| SVG | Scalable Vector Graphics: the plan and the elevations |
| UV | texture coordinates of a surface; here in metres, so a texture keeps its real size |
| WM | washing machine, as the plan labels it |
| XYZ | the point cloud as text, a point per line |
| YAML | YAML Ain't Markup Language: the catalog's files |
| Elevation | a wall drawn as seen from inside the room, with what stands and hangs on it |
| Landing | free worktop beside the sink, the hob or the fridge |
| Opening | a door, a window, a radiator or the water riser: what stands in a wall |
| Run | the units along one wall, or an island |
| Module, unit | one cabinet, appliance or shelf of a run, in the widths it comes in, standing where it starts along its wall |
| Floor unit | a base unit, a tall unit or a freestanding appliance: it stands on the floor |
| Wall unit | a wall cabinet, an open shelf or a hood: it hangs on the wall above the worktop |
| Work triangle | the sink, the hob and the fridge, and the walk between them |

## Running

The planner is a small HTTP server on your own computer, and its page loads nothing from the internet:
three.js, the fonts and the textures ship with it.

```sh
go build -o bin/magicrooms ./cmd/magicrooms
./bin/magicrooms                   # serves http://127.0.0.1:8095 and opens it in the browser
```

Double-clicking the program works too: it runs in a terminal window, and closing that window stops it.
Started again while it runs, it opens the running planner instead. However it is started, it uses the
`catalog/` folder beside its binary or one folder up from it, and saves plans to `output/` in that same
folder; `-catalog` and `-out` name other folders, and `-open=false` keeps the browser closed.

The CLI also writes plans without the browser:

```sh
./bin/magicrooms new -shape l_shape -layout u -name flat12 -formats json,glb,svg,ply   # an arranged plan and its files
./bin/magicrooms save -plan output/flat12/flat12.kitchen.json -formats glb,xyz -spacing 5
./bin/magicrooms catalog                                                              # check the catalog and list it
./bin/magicrooms version                                                              # the release it is
```

## Using it

**What you plan.** The switcher at the top: *Kitchen*. The other kinds of room show as *next*; the
list is `catalog/spaces.yaml`.

**Room** (the first tab on the left). Choose a shape: Rectangle, L-shaped, Niche, or Cut corner. Then
set its sizes and the ceiling height in millimetres. The walls are lettered A, B, C… counter-clockwise
from the bottom-left corner. The plan prints the letters beside the walls.

Doors, windows, radiators and the water riser stand in a wall, from an offset along it. A door keeps
its opening and its swing clear. A window keeps wall units and tall units clear, and base units too
when its sill is lower than the worktop. A radiator keeps base and tall units clear. The sink goes
near the riser.

**Kitchen** (the second tab).
- *Start from a layout*: Straight, L, U, Galley or Island. The planner tries every way to share the
  sink, the hob and the tall units (fridge, oven column) between the walls, hangs wall cabinets over
  the base units and the hood over the hob, and keeps the arrangement that breaks the fewest rules.
  Which units it places, and as which models, is `kitchen.yaml`, `arrange.units` and `arrange.table`.
  When the room cannot take the layout, it says so and uses the next best one. *Empty* takes every
  unit off the walls, to start from nothing.
- *Add units*: base units, tall units, appliances and wall units, each at the width it comes in; the
  appliances by the kitchen's work zones (cooking, washing, cooling), every hood and microwave among
  them; and under *Furniture* the dining table and a chair. Drag one onto a wall in 3D or on the plan,
  or click it: it goes beside the unit selected (a wall unit over it if that is free, a hood over the
  hob), else into the first free stretch of the walls. A floor unit dropped on open floor, far from
  the walls' units, starts an island there (see *Islands*). The table goes where it is dropped, or
  where there is room nearest the middle of the room. A chair joins the table nearest where it is
  dropped; clicked, it goes to the table selected, where there is room at it.

**An appliance's model** is the unit's own: select the unit, and the inspector's *Model* lists the
models it takes (an induction or a gas hob, 60 or 80 cm; a 60 or 70 cm fridge or a side by side; a
single or a double sink…). A wider model widens the unit, the neighbours stepping aside. A dining
table's model (its size, round or not) is chosen the same way, and comes with its own chairs.

A change of the room lays the kitchen out anew until you place a unit by hand. After that, your
kitchen stays until you press *Arrange*. Every change can be undone.

**Placing a unit.** A unit dragged moves along its wall in cells of 50 mm from the wall's start; near a
neighbour's edge, a wall's end or a door's or window's edge it lines up with it. Hold `Alt` for 10 mm
steps without lining up. Units in its way step aside along the wall while there is room; dropped onto
a neighbour in a packed row, the two swap. Where it does not fit, its outline turns red and the drop
is refused. It never goes in front of a door, over another run's corner unit or onto the table or a
chair, and a wall unit never in front of a window or into a tall unit: a unit, an island, the table or
a chair cannot be dragged to where the planning rules would call it an error. (Moving a door or a
window can still leave units in its way; the issues then say so.) While you drag, the floor shows its
grid and the free stretches either side of the unit are measured.

In 3D a unit slides along its own wall, and goes over to another wall when the pointer is over that
wall's row of units. On the plan, *Floor units* or *Wall units* above the drawing chooses which the
pointer takes; the other kind is drawn back.

**Islands.** A floor unit dropped on open floor (at least 900 mm from every wall's units and every
island) starts an island there, its front facing the nearest wall and a seating overhang behind it. The
island's units move along it as a wall's do, and more units go beside them. Select any of its units:
the ✥ handle over the island's middle (in 3D and on the plan) moves the whole island over the floor in
cells of 50 mm, red where it would leave the room or stand on other units or the table; *Turn 90°* (or
`R`) turns it round its middle; *Delete island* takes it away with its units. *Start from a layout*,
*Island* arranges one by itself in a room large enough.

**The table and its chairs.** The table moves over the floor in cells of 50 mm and turns by 90°, its
chairs with it. Each chair also moves on its own: dragged beside the table (within a chair's depth of
it) it turns to face it, elsewhere it keeps the way it faced, and `R` turns it. Neither goes outside
the room, onto the units or onto other furniture, and a chair may stand under its own table only as far
as a chair pushed in. The table's inspector adds a chair where there is room at it; a chair's
duplicates it the same way.

**Doors, windows, radiators and the riser** slide along their wall, in 3D and on the plan, in cells of
50 mm (10 mm with `Alt`), lining up with the wall's ends and the other openings' edges; in 3D the
outline shows where it lands and how far that is from the wall's ends. Selected, the inspector has its
wall, its position and its sizes.

**The inspector** (on the right, for what is selected): a unit's *Duplicate*, *Delete*, model, width,
place from the wall's start in millimetres, another unit of its kind in its place, and its finishes; a
table's model, turn, one more chair and delete; a chair's turn, one more and delete; an opening's wall,
position and sizes, and delete. Rules the selection breaks are listed under it.

**Finishes.** Double-click a surface in 3D, click a wall or the floor, use a unit's finish in the
inspector, or the *Finishes* tab. A board of samples opens: textures for that surface and plain
colours, and any other colour typed in. Hovering over a sample tries it on the 3D view; clicking it
applies it.

**Views.**
- **3D**: *Model* (solid shapes) or *Points* (the cloud at 5, 10 or 20 mm). Colours show the
  *Finishes* or the point *Classes*.
- *Cel shading* draws flat bands of light and ink outlines.
- *Cutaway* hides the walls between you and the room, from any height, with their doors and windows,
  and nothing else: the units standing against them stay, closed from behind.
- **Plan**: DW marks the dishwasher and WM the washing machine; wall units are dashed; a chair's back
  is its bold edge.
- **Elevations** shows each wall from the room, with the unit widths and the heights.

| Mouse, in 3D and on the plan | |
|---|---|
| drag a unit | move it along the walls (see *Placing a unit*) |
| drag something from *Add units* | put a new one in the room |
| click a unit, the table, a chair, a door, a window, a radiator or the riser | select it |
| click a face on an elevation | select its unit, door or window |
| drag the ● at a selected unit's edge (plan) | its width, snapping to the widths it comes in |
| drag the ✥ over an island | move the whole island, in 50 mm cells |
| drag the table | move it with its chairs, in 50 mm cells |
| drag a chair | move it on its own, in 50 mm cells |
| drag a door, window, radiator or riser | slide it along its wall |
| drag the room (3D), right-drag, scroll | turn, pan, zoom |
| drag the paper, scroll (plan) | pan, zoom |
| double-click a surface (3D) | its finishes |
| click an amber or red dot (plan) | the rule it breaks |

| Keys | |
|---|---|
| `←` `→` | move the selected unit, door, window, radiator or riser 50 mm along its wall |
| `⇧` + `←` `→` | the selected unit's next width down or up |
| `D`, `⌫` | duplicate, delete the unit |
| `R` | turn the island of the unit selected 90° |
| arrows, `R`, `⌫` | the table: move it 50 mm, turn it 90° with its chairs, delete it |
| arrows, `R`, `D`, `⌫` | a chair: move it 50 mm, turn it 90°, one more at its table, delete it |
| `⌫` | an opening: delete it |
| `⌘Z`, `⇧⌘Z` | undo, redo (Ctrl on Windows and Linux) |
| `Esc` | cancel a drag, close a board, clear the selection |

The **issues** button in the top bar lists every rule the plan breaks. Click one to select what it is
about.

## Saved files

**Export** writes into `output/<plan name>/`. The *Open* button reads a plan file back.

| File | What |
|---|---|
| `<name>.kitchen.json` | the plan as JSON: what it plans (`space`), room, layout, finishes, the runs (each unit's kind, width, `at`: where it starts along its wall, metres, and `model`: its appliance's), the tables with their models and `chairs` |
| `<name>.glb` | the 3D model, glTF 2.0, y up, metres. Its nodes are named `<part> (<class>)`, and each node's extras hold the class key and id. Textures are embedded and tile at their real size |
| `<name>_plan.svg`, `<name>_wall_<A…>.svg` | the plan and the elevations, 1 unit = 1 mm |
| `<name>.ply` | the point cloud, binary: `x y z` (metres, z up), `nx ny nz`, the colour as RGB (`red green blue`), `class`. The header names the classes; CloudCompare shows `class` as a scalar field |
| `<name>.xyz` | the same points as text: `x y z r g b class` |

A table's `chairs` lists where each chair stands in the table's own frame, so that they move and turn
with it: `x` along the table's width and `y` across it from its middle, metres, and `facing`, the way
the chair faces in degrees from the table's width. `null` (or no `chairs`) means the chairs its model
comes with; `[]` means none.

The point cloud samples every visible surface evenly at the spacing you choose. A textured surface's
points take the texture's colours. What a scanner inside the room would never see is left out: the
outer faces of the walls, and the backs and sides of the units standing against a wall or against
each other (the 3D views draw them, so that a cut-away wall shows the units closed). The same plan
always gives the same points.

Plan files of the earlier planner (units packed from a run's start, one choice of each appliance for
the whole kitchen, wall cabinets implied by the base units) are brought up to date when opened: the
units stand side by side as they did, each appliance unit takes the model the file chose, the table
its size. Their wall cabinets are not made up: add them from the tray, or press *Arrange*. A
microwave on the worktop is no longer a unit: microwaves are built into a wall cabinet or above the
oven in a tall column.

## Point classes

`catalog/classes.yaml` holds the classes; the ids are what the cloud files store.

| id | key | id | key | id | key |
|---|---|---|---|---|---|
| 0 | floor | 8 | wall_cabinet | 16 | hood |
| 1 | wall | 9 | tall_cabinet | 17 | fridge |
| 2 | ceiling | 10 | worktop | 18 | dishwasher |
| 3 | door | 11 | backsplash | 19 | washer |
| 4 | window | 12 | sink | 20 | table |
| 5 | radiator | 13 | hob | 21 | chair |
| 6 | riser | 14 | oven | | |
| 7 | base_cabinet | 15 | microwave | | |

## The catalog

Everything a person may want to change is in `catalog/`, in YAML files. Each file explains its keys in
comments. A wrong value or an unknown key stops the planner with an error that names the file and the
key, and a test loads the shipped catalog.

| File | What |
|---|---|
| `kitchen.yaml` | standard dimensions: plinth, carcass, worktop, wall cabinets, tall units, handles, fillers, hood, chairs (and how far one pushed in stands under the table). How the planner arranges (preferred module width, island lengths, the units and the table it places); how things move by hand (`edit`: the grid, the fine grid with `Alt`, the magnet in pixels, how far from the walls' units a dropped unit starts an island); and the planning rules with their sources |
| `modules.yaml` | the units: their row (base, tall, freestanding, wall), fronts, the appliance each holds and the models of it it takes (the first it comes with), what else it holds (an oven under a hob), the widths it comes in, the wall unit the arrangement hangs above it |
| `appliances.yaml` | the models of each appliance kind with their sizes, and the kitchen work zone of each kind; the dining tables with the chairs each comes with |
| `spaces.yaml` | the kinds of room in the switcher, and which of them the planner plans |
| `materials.yaml` | fixed materials (carcass, steel, glass…), the finished surfaces with their defaults, the plain colour palette |
| `textures.yaml`, `textures/` | the textures: what each is for, the real size one tile covers, source, author, licence |
| `rooms.yaml` | the room shapes with their sizes, defaults and ranges; what stands in walls and what it keeps clear |
| `classes.yaml` | the point classes |

## Planning rules

The planner checks every plan against these rules, the same check whether it arranged the plan or you
edited it. Their numbers are in `kitchen.yaml`, `rules`.

- **Work triangle** (NKBA): each leg 1220–2740 mm, 7920 mm at most in all.
- **Work aisle** (NKBA): 1070 mm between facing runs, 1220 mm for two cooks. A walkway beside a
  counter is at least 915 mm.
- **Landings** (NKBA):
  - beside the sink, 600 mm on one side and 450 mm on the other;
  - beside the hob, 300 mm and 380 mm;
  - beside the fridge, 380 mm;
  - 900 mm to prepare food next to the sink.
- **Dishwasher** within 900 mm of the sink (NKBA). **Sink** within 3 m of the water riser, for the
  drain's slope.
- **Hob** not under a window. Nothing in a door's swing.
- **Seating**: 800 mm from the table's edge to a wall or a cabinet. Every chair inside the room and off
  the units.
- **Heights**:
  - worktop at 858 mm (100 mm plinth, 720 mm carcass, 38 mm worktop);
  - wall cabinets 550 mm above it;
  - hood 650 mm above an electric hob and 750 mm above a gas one.

Sources:
- [NKBA Kitchen Planning Guidelines](https://kb.nkba.org/uploads/2022/05/Kitchen-Planning-Guidelines.pdf)
- [IKEA METOD sizes](https://www.ikea.com/sa/en/rooms/kitchen/how-to/how-to-choose-kitchen-cabinets-and-cabinet-interiors-pubde8f91e0)
- [worktop and wall cabinet heights](https://www.cian.ru/stati-gramotnaja-ergonomika-kuhni-za-8-shagov-343227/)
- [hood heights, Bosch](https://www.bosch-home.com/za/experience-bosch/kitchen-planning-tips/appliances)
- [niche sizes of built-in appliances](https://www.mediamarkt.nl/en/content/kitchen/refrigerators/niche-sizes-built-in-appliances)

## Third-party material

- **three.js** 0.187.0 (`internal/server/web/vendor/three/`): MIT, its `LICENSE` beside it. Files
  used: the core, OrbitControls, RoomEnvironment.
- **IBM Plex Sans and Plex Mono** (`internal/server/web/fonts/`): SIL OFL 1.1, `OFL.txt` beside them.
- **Textures** (`catalog/textures/`): every one CC0 1.0. Only their base-colour maps are kept, at
  1024 px.

| Texture | For | Author | Source |
|---|---|---|---|
| White woodchip | walls | ambientCG | <https://ambientcg.com/view?id=Wallpaper001A> |
| Green trellis print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-01> |
| Retro petal print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-02> |
| Sage scallop print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-06> |
| Light oak veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/oak_veneer_02> |
| Walnut veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/walnut_veneer> |
| White maple veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/white_maple_veneer> |
| Light grey concrete | fronts | ambientCG | <https://ambientcg.com/view?id=Concrete034> |
| Dark stained oak veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/black_oak_veneer> |
| White marble | worktop | ambientCG | <https://ambientcg.com/view?id=Marble005> |
| Dark granite | worktop | cgbookcase | <https://www.cgbookcase.com/textures/granite-08-large> |
| Birch butcher block | worktop | ambientCG | <https://ambientcg.com/view?id=Wood091A> |
| White terrazzo | worktop | ambientCG | <https://ambientcg.com/view?id=Terrazzo013> |
| Oak laminate planks | floor | Dario Barresi, Charlotte Baglioni | <https://polyhaven.com/a/laminate_floor_02> |
| Large beige ceramic tiles | floor | Charlotte Baglioni | <https://polyhaven.com/a/interior_tiles> |
| Beige limestone tiles | floor | ambientCG | <https://ambientcg.com/view?id=Tiles139> |
| Oak herringbone parquet | floor | Jenelle van Heerden, Sergej Majboroda | <https://polyhaven.com/a/herringbone_parquet> |
| White subway tiles | backsplash | cgbookcase | <https://www.cgbookcase.com/textures/subway-tiles-01> |
| White hexagon mosaic | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles071> |
| White square tiles | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles107> |
| Blue and white patterned tiles | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles101> |

The three wallpaper prints are flat graphic patterns, not scans of paper. No CC0 1.0 damask or
striped wallpaper scan could be found.

## Development

```sh
go vet ./... && go test ./...
```

| Package | What |
|---|---|
| `cmd/magicrooms` | the command: the planner's folder, the browser, `new`, `save`, `catalog`, `version` |
| `internal/catalog` | loads and checks the catalog |
| `internal/plan` | the plan: room geometry, what doors and windows keep clear, the arrangement, the planning rules, where the chairs stand |
| `internal/scene` | the plan in 3D: objects of one class each, meshes per material, UVs in metres |
| `internal/export` | GLB, the point cloud (PLY, XYZ) and the drawings (SVG); an elevation is the scene's faces seen from the room |
| `internal/server` | the API and the page (`web/`, embedded into the binary); `web/edit.js` is the placing rule the 3D view and the plan share |
| `internal/geom` | plane geometry |

The tests cover:
- the catalog and its errors;
- every room shape with every layout, the island, and the wall units and the hood the arrangement hangs;
- refused plans, and every way a hand-placed unit can break a rule (past the wall's end, onto a
  neighbour, in front of a window, into a tall unit, a hood away from the hob);
- the chairs: the ones a model comes with, chairs set by hand moving and turning with their table, a
  chair outside the room or on the units;
- the placing rule of the page (`testdata/edit.test.mjs`, run by `go test` through Node when Node is
  installed, skipped otherwise): the grid, lining up, stepping aside, swapping, refusing, doors, corner
  units, the dining table, wall units and tall units, moving to another wall, adding without dragging,
  starting an island, turning it, where an island and the table fit, a door sliding along its wall, a
  chair moving on its own, the table moving and turning with its chairs, where one more chair goes;
- the GLB checked against the glTF 2.0 structure;
- the point cloud, its determinism and its classes, and no points on the faces against a wall;
- the drawings, a door's and a window's own faces on an elevation among them;
- the API, including refused requests and files outside the served folders.

Releases are built by GitHub Actions when an annotated `v*` tag is pushed (`.github/workflows/release.yml`):
the tests, then archives for macOS (one universal binary), Windows and Linux with the catalog, published
with the tag's message as the release notes. The downloads page (`site/`) reads the releases from the
GitHub API in the browser; `.github/workflows/pages.yml` publishes it when `site/` changes on main.
