# Magic Rooms

Plan a kitchen in your browser, in 3D and on a floor plan, and take it away as a 3D model, drawings or a
labelled point cloud.

![A kitchen planned in Magic Rooms](site/screenshots/kitchen-3d.jpg)

Magic Rooms is a small program that runs on your computer and opens in your browser. You give it the
room: its shape, its sizes, the doors and windows. Then either let it lay out a kitchen by the usual
planning rules, or build one yourself, unit by unit. It checks the plan as you go: the work triangle,
worktop beside the sink and the hob, room to walk past and to pull a chair out.

Kitchens work today. Bathrooms, living rooms and bedrooms come next.

<details>
<summary>Terms and abbreviations</summary>

| Term | Meaning |
|---|---|
| 3D | three-dimensional: the room as a model you turn and look into |
| GLB | binary glTF, the 3D model with its textures in one file |
| glTF | GL Transmission Format, the Khronos Group's open format for 3D scenes |
| GL | Graphics Library, as in glTF |
| PLY | Polygon File Format: here the point cloud, with normals, colours and a class per point |
| XYZ | the point cloud as text, one point per line |
| SVG | Scalable Vector Graphics: the plan and the wall drawings |
| CC0 | Creative Commons Zero, a public-domain dedication (the textures) |
| MIT | the MIT Licence (three.js) |
| SIL OFL | SIL Open Font Licence (the IBM Plex fonts) |
| Elevation | one wall drawn as seen from inside the room |
| Work triangle | the sink, the hob and the fridge, and the walk between them |

</details>

## Download and run

Get the zip for your system from the [downloads page](https://akaiko1.github.io/magicrooms/) or from
[Releases](https://github.com/Akaiko1/magicrooms/releases). Unpack it and start `magicrooms`
(`magicrooms.exe` on Windows); double-clicking works. It opens the planner in your browser at
`http://127.0.0.1:8095` and keeps a terminal window open: close that window to stop it.

Keep the `catalog` folder next to the program. Plans you export go into an `output` folder beside it.

The builds aren't signed by Apple or Microsoft, so the first start needs one extra step:

- **macOS** (Apple Silicon and Intel): when macOS refuses to open it, choose Done, then go to System
  Settings → Privacy & Security and press Open Anyway. Or clear the download flag in Terminal:
  `xattr -dr com.apple.quarantine magicrooms-*`
- **Windows**: SmartScreen may stop the first start. Click More info, then Run anyway.
- **Linux**: if your file manager dropped the run permission, `chmod +x magicrooms`.

## Planning a kitchen

1. **Room tab.** Pick the shape, type the sizes in millimetres, add the doors, windows, radiator and
   water riser.
2. **Kitchen tab.** Choose a layout (Straight, L, U, Galley, Island) and the planner arranges it. Or
   press Empty and drag units in from *Add units*: base units, tall units, appliances, wall cabinets,
   a table and chairs.
3. **Move things.** Drag a unit along the walls, the table over the floor, a chair on its own, a door
   or a window along its wall. Units snap to a 50 mm grid and line up with their neighbours, which step
   aside to make room. Hold Alt for 10 mm steps. A drop that would break a planning rule is refused,
   and the outline turns red before you let go.
4. **Change things.** Click anything to select it. The panel on the right has its model (an induction
   or a gas hob, a single or a double sink, the size of a table…), its width and position, its finishes,
   and Duplicate and Delete.
5. **Finishes.** Double-click a wall, the floor, a front or the worktop in 3D and pick a texture or a
   colour. Hovering over a sample tries it on.
6. **Views.** 3D as solid shapes or as a point cloud, with cel shading if you like. Cutaway hides the
   walls between you and the room. Plan is a dimensioned drawing, Elevations draws each wall.
7. **Export.** Saves the plan file, a GLB model, the drawings as SVG and the point cloud as PLY or
   XYZ, every point labelled with what it belongs to.

| | |
|---|---|
| ![Moving a unit in 3D](site/screenshots/drag-3d.jpg) | ![The plan](site/screenshots/plan.jpg) |
| Dragging a wall cabinet in 3D, with the free wall either side measured | The plan, with the work triangle and the selected unit's settings |
| ![An island kitchen](site/screenshots/island.jpg) | ![Wall elevations](site/screenshots/elevations.jpg) |
| An island, and a table with its chairs | Elevations: every wall as seen from the room |
| ![The point cloud](site/screenshots/points.jpg) | ![Choosing a finish](site/screenshots/finishes.jpg) |
| The point cloud, coloured by class | Trying finishes on |

| Keys | |
|---|---|
| `←` `→` | move the selected unit, door or window one grid step along its wall |
| arrows | move the selected table (with its chairs) or chair one grid step |
| `⇧` + `←` `→` | the selected unit's next width |
| `R` | turn the island, the table or the chair selected by 90° |
| `D` | duplicate the unit selected; one more chair at the table |
| `⌫` | delete what is selected |
| `⌘Z`, `⇧⌘Z` | undo, redo (Ctrl on Windows and Linux) |
| `Esc` | cancel a drag, clear the selection |

The button with the issue count lists every rule the plan breaks. Click one to jump to what it is about.

Everything else is in [the reference](docs/REFERENCE.md): the plan file, the export formats and
point classes, the catalog files you can edit, and the planning rules with their sources.

## Building it yourself

You need Go 1.23 or newer. With Node installed, `go test` also runs the tests of the page's placing rules.

```sh
go build -o bin/magicrooms ./cmd/magicrooms
./bin/magicrooms                 # serves http://127.0.0.1:8095 and opens it
go vet ./... && go test ./...
```

It works from the command line too:

```sh
./bin/magicrooms new -shape l_shape -layout u -name flat12 -formats json,glb,svg,ply
./bin/magicrooms save -plan output/flat12/flat12.kitchen.json -formats glb,xyz -spacing 5
./bin/magicrooms catalog         # check the catalog and list it
./bin/magicrooms version
```

## Credits

[three.js](https://threejs.org) (MIT), [IBM Plex](https://github.com/IBM/plex) Sans and Mono (SIL OFL),
and textures from [ambientCG](https://ambientcg.com), [cgbookcase](https://www.cgbookcase.com) and
[Poly Haven](https://polyhaven.com), all CC0. The full list is in the reference.
