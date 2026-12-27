# Magic Rooms

Plan a kitchen, a bathroom, a living room or a bedroom in your browser, in 3D and on a floor plan, and take
it away as a 3D model, drawings or a labelled point cloud.

![A kitchen planned in Magic Rooms](site/screenshots/kitchen-3d.jpg)

Magic Rooms is a small program that runs on your computer and opens in your browser. You give it the
room: its shape, any you can draw, its sizes, the doors and windows. Then either let it lay the room out by
the usual planning rules, or furnish it yourself, piece by piece. It checks the plan as you go: in a kitchen
the work triangle and the worktop beside the sink and the hob, in any room the floor to walk past, to pull a
chair out, to get to a bed or out of a bath.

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
| PDF | Portable Document Format: the project's documents to print |
| CC0 | Creative Commons Zero, a public-domain dedication (the textures) |
| MIT | the MIT Licence (three.js) |
| SIL OFL | the Open Font Licence of SIL International (the IBM Plex fonts) |
| Elevation | one wall drawn as seen from inside the room |
| Recess | a niche in a wall; not the room shape Niche, a bay of the room |
| Custom shape | a room with corners of your own, from 3 to 24, and walls at any angle |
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

## Planning a room

The switcher at the top says what you plan: a kitchen, a bathroom, a living room or a bedroom. Each keeps a
plan of its own while you work on another.

1. **Room tab.** Pick the shape, type the sizes in millimetres, add the doors, arches, windows, radiator
   and water riser. *Custom* takes the room as it is and lets you make any shape of it on the plan: put
   corners on the walls by the pointer or by typed distances from the wall's end, several at once, then drag
   them freely or type where they go. Switch the *Grid* on, with a step of your own, to have corners and walls
   go by its lines. What stands at a wall goes with it. A door opens the way you choose: into the room or out of it, hinges on either side.
   A new window comes with a radiator under it where there is room, in a recess under it too. A recess
   is a niche in a wall, as wide, high and deep as you set it: a window or a radiator in it stands at its
   back, and a fridge or a tall unit put in one from the floor stands in it.
2. **The kitchen.** In the *Kitchen* tab choose a layout (Straight, L, U, Galley, Island) and the planner arranges it. Or
   press Empty and drag things in from the list below: base units, tall units, appliances (a gas boiler
   too), wall cabinets, open shelves, a utensil rail, tables, chairs, a corner bench, bar counters and bar
   stools, small appliances (an air fryer, a bread maker, a kettle), sockets and switches, single and in blocks of up to 5, mixed too. Corner units come
   blind, L-shaped or diagonal, below and above the worktop; the L-shaped and the diagonal ones take a
   square corner of the room.
   **A bathroom, a living room, a bedroom.** The tab named after the room has *Arrange*, *Empty* and the
   furniture: baths, showers, basins, toilets, washing machines; sofas, armchairs, tables, TVs, bookcases;
   beds, wardrobes, chests; mirrors, shelves and pictures for the walls; lamps, rugs and plants. Each stands
   freely, anywhere on the floor and at any angle, and lines up with a wall you bring it to. What hangs goes
   along the walls and up and down them.
3. **Move things.** Drag a unit along the walls, furniture over the floor, a chair on its own, a door
   or a window along its wall, a small appliance over the worktops, the tables and the shelves. In 3D a
   shelf, a rail, a mirror, a socket or a switch goes up and down its wall too, and shelves hang one over another. Units snap to a 50 mm grid and line up with their neighbours, which step
   aside to make room. Hold Alt for 10 mm steps. Where there is no room for it, the outline turns red
   before you let go and the drop is refused. A door or a window goes anywhere along its wall: what it
   then leaves in its way is listed under Issues, with the advice of the planning rules.
4. **Change things.** Click anything to select it. The panel on the right has its sizes, any you type in
   (a fridge 800 × 730, if that is the one you have), where it stands at the wall and how far off it, for
   a radiator or a pipe behind it, its model, its finishes, and Rotate, Duplicate and Delete. Tick
   Placed freely to take a floor unit off its wall and put it anywhere, by a window or a radiator. A
   table is rectangular, oval or round. A bar counter is straight, with a rounded end, L-shaped or a
   half-moon, as long, deep and high as you type, on 0 to 6 legs of the kind you pick (pipes to the floor
   or the ceiling, square posts, end panels) or held by brackets at a wall. Its top goes over whatever is
   lower than it, a radiator or base units; the plan warns where it wants another leg. It may stand across
   an arch, and the plan warns when too little is left to walk through. One with nothing
   to hold it turns red as you drag it, and is refused with the reason; so is moving the unit it rests on
   from under it.
5. **Finishes.** Double-click a wall, the floor, a front or the worktop in 3D and pick a texture or a
   colour, or recolour the texture you picked: for all of a kind, or for one thing alone. Hovering over a sample tries it on.
6. **Views.** 3D as solid shapes or, to look at, as a point cloud, with cel shading if you like. Cutaway hides the
   walls between you and the room. Lock keeps everything where it is while you turn the room and look
   around. Plan is a dimensioned drawing, Elevations draws each wall. Every size along a wall is measured
   from its left or its right corner, as you choose above the drawings.
7. **Export.** Saves the project's documents as PDF (the plan and each wall at a scale, and the
   specification), the plan file, a GLB model, the drawings as SVG and the point cloud as PLY or
   XYZ, every point labelled with what it belongs to. The plan you are working on also stays in the
   browser: it is there when you come back, and New starts another.

| | |
|---|---|
| ![Moving a unit in 3D](site/screenshots/drag-3d.jpg) | ![The plan](site/screenshots/plan.jpg) |
| Dragging a wall cabinet in 3D, with the free wall either side measured | The plan, with the work triangle and the selected unit's settings |
| ![An island kitchen](site/screenshots/island.jpg) | ![Wall elevations](site/screenshots/elevations.jpg) |
| An island, and a table with its chairs | Elevations: every wall as seen from the room |
| ![A living room of any shape](site/screenshots/shape.jpg) | ![A bathroom](site/screenshots/bathroom.jpg) |
| A room of any shape: drag its corners and walls | A bathroom, with its furniture placed freely |
| ![The point cloud](site/screenshots/points.jpg) | ![Choosing a finish](site/screenshots/finishes.jpg) |
| The point cloud, coloured by class | Trying finishes on |

| Keys | |
|---|---|
| `←` `→` | move the selected unit, door or window one grid step along its wall |
| arrows | move furniture (a table with its chairs, a bar counter with its stools), a small appliance or a unit standing free one grid step; on the plan a wall or a corner of a custom room too |
| `⇧` + `←` `→` | the selected unit's next width |
| `⇧` + `↑` `↓` | hang the selected shelf, rail, mirror, TV, socket or switch higher or lower |
| `R` | turn what is selected by 90°: a unit, an island, anything that stands on the floor or on a worktop |
| `⇧` + `R` | turn the furniture of a bathroom, a living room or a bedroom by 15° |
| `D` | duplicate the unit, the furniture or the small appliance selected; one more chair at the table, one more stool at the counter |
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
./bin/magicrooms new -space bedroom -name guests -formats json,pdf
./bin/magicrooms save -plan output/flat12/flat12.kitchen.json -formats glb,xyz -spacing 5
./bin/magicrooms catalog         # check the catalog and list it
./bin/magicrooms version
```

## Credits

[three.js](https://threejs.org) (MIT), [IBM Plex](https://github.com/IBM/plex) Sans and Mono (SIL OFL),
and textures from [ambientCG](https://ambientcg.com), [cgbookcase](https://www.cgbookcase.com) and
[Poly Haven](https://polyhaven.com), all CC0. The full list is in the reference.
