// The 3D view: the room as solid shapes or as a point cloud, in its finishes or its class colours,
// optionally cel-shaded (bands of light and ink outlines from depth and normals), with the walls between
// the camera and the room cut away. A thing of the plan pressed is the app's to drag (hands.js): the view turns
// the pointer into a point of the floor plan and shows where things would go.
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";
import { Kept, MAJOR, at, carry, dragged, keyOf, local, middle, ownTarget, partOf, radians, refOf, turnOf } from "./edit.js";
import { textureURL } from "./finishes.js";
import { MOVE_GLYPH, MOVE_TITLE } from "./glyphs.js";

// The page's colours (style.css), linear once THREE.Color has read them.
const token = (name) => new THREE.Color(getComputedStyle(document.documentElement).getPropertyValue(name).trim());
const COPPER = token("--copper");
const CHILI = token("--chili");
const VIOLET = token("--violet");
const GRAPHITE = token("--graphite"); // ink, and the floor's grid: reads on a light floor and a wood one alike
const HOVER = token("--graphite-2");
const UNCLASSED = new THREE.Color("#999");
const MAX_WALLS = 24; // as many as a room may have (catalog.MostWalls)

function decode(b64, Type) {
  const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  return new Type(bytes.buffer);
}

const ALONG = 0.2; // the least a look goes across a wall's plane to read a height on it (its sine: some 12°)
const REVEAL = Math.PI / 3; // how far off square to a wall the camera turns to show it (View.reveal)

// carried is the move of one frame of the plan to another (edit.js, carry) as a matrix.
function carried(from, to) {
  const move = carry(from, to), origin = move({ x: 0, y: 0 });
  return new THREE.Matrix4().makeRotationZ(radians(turnOf(from, to))).setPosition(origin.x, origin.y, (to.z ?? 0) - (from.z ?? 0));
}

// unbuild lets the materials made go (Viewer.made: the model's own, or a layer's), for none none.
function unbuild(built) { for (const material of built?.values() || []) material.dispose(); }

// outlined is a box of one metre each way, or with oval a cylinder, as its edges and its sides.
// outlined is the outline and the faces of something moved: a unit box or an upright cylinder (oval) stretched to where it
// is, or a prism given its shape there each time (prismOf).
function outlined(kind) {
  const shape = { oval: () => new THREE.CylinderGeometry(0.5, 0.5, 1, 48).rotateX(Math.PI / 2), box: () => new THREE.BoxGeometry(1, 1, 1), prism: () => new THREE.BufferGeometry() }[kind]();
  const edges = new THREE.LineSegments(kind === "prism" ? new THREE.BufferGeometry() : new THREE.EdgesGeometry(shape, 30), new THREE.LineBasicMaterial({ depthTest: false, transparent: true }));
  // The preview lies exactly on the moving top. Bias its fill towards the eye, keeping depth tests against other objects.
  const sides = new THREE.Mesh(shape, new THREE.MeshBasicMaterial({ transparent: true, opacity: 0.22, depthWrite: false,
    polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -2, side: kind === "prism" ? THREE.DoubleSide : THREE.FrontSide }));
  for (const part of [edges, sides]) { part.matrixAutoUpdate = false; part.renderOrder = 10; }
  return [edges, sides];
}

// prismOf is the outline and the faces of a convex outline of the floor (corners) between two heights, where it is.
function prismOf(corners, z0, z1) {
  const n = corners.length, ring = (z) => corners.map(({ x, y }) => [x, y, z]), [low, high] = [ring(z0), ring(z1)], next = (i) => (i + 1) % n;
  const lines = low.flatMap((p, i) => [...p, ...low[next(i)], ...high[i], ...high[next(i)], ...p, ...high[i]]);
  const faces = low.flatMap((p, i) => [...p, ...low[next(i)], ...high[next(i)], ...p, ...high[next(i)], ...high[i]]);
  for (const end of [low, high]) for (let i = 1; i < n - 1; i++) faces.push(...end[0], ...end[i], ...end[i + 1]);
  return [lines, faces].map((points) => new THREE.BufferGeometry().setAttribute("position", new THREE.Float32BufferAttribute(points, 3)));
}

// Three tones of light for cel shading.
function toonRamp() {
  const data = new Uint8Array([90, 170, 255]);
  const texture = new THREE.DataTexture(data, data.length, 1, THREE.RedFormat);
  texture.minFilter = texture.magFilter = THREE.NearestFilter;
  texture.needsUpdate = true;
  return texture;
}

// The points' shader, for class ids below a number.
const pointsVertex = (ids) => `
  attribute vec3 colour;
  attribute float cls;
  attribute float wall;
  uniform float size;
  uniform float scale;
  uniform float hidden;      // the walls cut away, a bit each
  uniform float ceiling;     // the ceiling's class, -1 to show it
  uniform vec3 classColours[${ids}];
  uniform bool useClass;
  varying vec3 vColour;
  varying vec3 vNormal;
  varying float vHide;
  vec3 linear(vec3 c) { return mix(c / 12.92, pow((c + 0.055) / 1.055, vec3(2.4)), step(0.04045, c)); }
  void main() {
    vColour = useClass ? classColours[int(cls)] : linear(colour);
    vNormal = normalize(normal);
    vHide = (wall >= 0.0 && mod(floor(hidden / exp2(wall)), 2.0) > 0.5) || cls == ceiling ? 1.0 : 0.0;
    vec4 mv = modelViewMatrix * vec4(position, 1.0);
    gl_PointSize = clamp(size * scale / -mv.z, 1.0, 24.0);
    gl_Position = projectionMatrix * mv;
  }`;

const pointsFragment = `
  uniform bool cel;
  uniform bool normalPass;
  uniform vec3 light;
  varying vec3 vColour;
  varying vec3 vNormal;
  varying float vHide;
  void main() {
    if (vHide > 0.5) discard;
    vec2 c = gl_PointCoord - 0.5;
    if (dot(c, c) > 0.25) discard;
    if (normalPass) { gl_FragColor = vec4(vNormal * 0.5 + 0.5, 1.0); return; }
    float lambert = max(dot(vNormal, light), 0.0);
    float shade = cel ? (lambert > 0.6 ? 1.0 : lambert > 0.2 ? 0.82 : 0.66) : 0.62 + 0.38 * lambert;
    gl_FragColor = vec4(vColour * shade, 1.0);
    #include <colorspace_fragment>
  }`;

// The ink pass: outlines where depth jumps or the surface turns.
const inkFragment = `
  uniform sampler2D colour;
  uniform sampler2D depth;
  uniform sampler2D normals;
  uniform vec2 texel;
  uniform float near;
  uniform float far;
  uniform vec3 ink;
  uniform bool sparse;   // a point cloud: the background between points is no edge
  varying vec2 vUv;
  float linear(vec2 uv) {
    float z = texture2D(depth, uv).x * 2.0 - 1.0;
    return 2.0 * near * far / (far + near - z * (far - near));
  }
  void main() {
    vec4 base = texture2D(colour, vUv);
    float d = linear(vUv);
    float edge = 0.0;
    vec3 n = texture2D(normals, vUv).xyz;
    for (int i = 0; i < 4; i++) {
      vec2 o = i == 0 ? vec2(texel.x, 0.0) : i == 1 ? vec2(-texel.x, 0.0) : i == 2 ? vec2(0.0, texel.y) : vec2(0.0, -texel.y);
      if (sparse && (texture2D(depth, vUv + o).x > 0.9999 || texture2D(depth, vUv).x > 0.9999)) continue;
      float dn = linear(vUv + o);
      edge = max(edge, smoothstep(0.012, 0.04, abs(dn - d) / max(d, 0.001)));
      vec3 nn = texture2D(normals, vUv + o).xyz;
      edge = max(edge, smoothstep(0.18, 0.4, distance(n, nn)));
    }
    gl_FragColor = vec4(mix(base.rgb, ink, edge * 0.9), base.a);
    #include <colorspace_fragment>
  }`;

export class Viewer {
  // onPress(e, ref, point) is told of a press on a thing of the plan and says whether it takes it; onPick and
  // onFinish of a click and a double click on what was not taken ({ref, surface, label, clientX, clientY}); onHover
  // of what the pointer is over, null for nothing; still says whether nothing is moved here now. state is how the
  // kitchen is shown to begin with (set).
  constructor(canvas, { onPress, onPick, onFinish, onHover, still }, state) {
    Object.assign(this, { canvas, onPress, onPick, onFinish, onHover, still });
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: true, preserveDrawingBuffer: true });
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFShadowMap;
    // The shadows change only when something moves: turning the camera does not redraw them.
    this.renderer.shadowMap.autoUpdate = false;
    this.scene = new THREE.Scene();
    // A soft studio room to reflect: steel and glass read as such, not as black.
    const pmrem = new THREE.PMREMGenerator(this.renderer);
    this.scene.environment = pmrem.fromScene(new RoomEnvironment(), 0.04).texture;
    this.scene.environmentIntensity = 0.55;
    this.camera = new THREE.PerspectiveCamera(38, 1, 0.05, 200);
    this.camera.up.set(0, 0, 1);
    this.controls = new OrbitControls(this.camera, canvas);
    this.controls.enableDamping = true;
    this.controls.dampingFactor = 0.12;
    this.controls.screenSpacePanning = true;
    this.controls.addEventListener("change", () => this.invalidate());
    this.hemi = new THREE.HemisphereLight(0xfff8ee, 0xb9ad9a, 0.9);
    this.sun = new THREE.DirectionalLight(0xfff1e0, 1.5);
    this.sun.castShadow = true;
    this.sun.shadow.mapSize.set(2048, 2048);
    this.sun.shadow.bias = -0.0004;
    this.sun.shadow.normalBias = 0.02;
    this.scene.add(this.hemi, this.sun, this.sun.target);
    this.group = new THREE.Group();
    this.scene.add(this.group);
    this.ramp = toonRamp();
    this.textures = new Map();
    this.state = { ...state };
    // Layers of finishes over the model's own materials, each {finishes: surface → the fields of a scene material it
    // changes (Finishes.material), built: the materials made of them}: the finishes the model shown does not have yet
    // (aheadFinishes), then the one being tried on (previewFinish).
    this.ahead = this.trial = null;
    this.walls = [];
    this.classColours = new Map();
    this.selection = new THREE.Box3Helper(new THREE.Box3(), COPPER);
    this.selection.visible = false;
    this.hoverBox = new THREE.Box3Helper(new THREE.Box3(), HOVER);
    this.hoverBox.visible = false;
    this.scene.add(this.selection, this.hoverBox);
    this.shown = null; // the preview shown
    this.held = new Set(); // why the camera is held: "press", "shown" (hold)
    this.moves = [];   // and what is moved, until the plan has it: by drops not answered yet (kept), then by it
    this.kept = new Kept();
    // A preview's outlines, made as they are needed and only stretched, moved and coloured per pointer move.
    this.outlines = { box: [], oval: [], prism: [] };
    this.blocked = new Set();
    this.obstacles = [];
    this.violet = new THREE.MeshStandardMaterial({ color: VIOLET, roughness: 0.8 });
    this.drag = new THREE.Group();
    this.scene.add(this.drag);
    this.measures = document.createElement("div");
    this.measures.className = "measures";
    // The handle that moves a whole island, over its middle while one of its units is selected.
    this.handle = Object.assign(document.createElement("button"), { className: "island-grip", hidden: true, title: MOVE_TITLE });
    this.handle.setAttribute("aria-label", "Move the island");
    this.handle.innerHTML = `<svg viewBox="0 0 20 20" aria-hidden="true">${MOVE_GLYPH}</svg>`;
    this.handle.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      if (this.onPress(e, this.handleOf, this.handleAt)) this.pressed(e.pointerId);
    });
    this.handleOf = this.handleAt = null;
    canvas.parentElement.append(this.measures, this.handle);
    this.labels = [];
    this.raycaster = new THREE.Raycaster();
    this.setupInk();
    this.setupPointer();
    new ResizeObserver(() => this.resize()).observe(canvas);
    this.resize();
    const loop = () => {
      if (this.controls.update() || this.dirty) {
        this.dirty = false;
        this.draw();
      }
      requestAnimationFrame(loop);
    };
    requestAnimationFrame(loop);
  }

  invalidate() { this.dirty = true; }

  setupInk() {
    // The scene renders into a linear target; the ink pass converts to the screen's colours.
    this.colourTarget = new THREE.WebGLRenderTarget(1, 1, { type: THREE.HalfFloatType });
    this.colourTarget.depthTexture = new THREE.DepthTexture(1, 1);
    this.normalTarget = new THREE.WebGLRenderTarget(1, 1);
    this.inkMaterial = new THREE.ShaderMaterial({
      uniforms: {
        colour: { value: this.colourTarget.texture }, depth: { value: this.colourTarget.depthTexture },
        normals: { value: this.normalTarget.texture }, texel: { value: new THREE.Vector2() },
        near: { value: this.camera.near }, far: { value: this.camera.far }, ink: { value: GRAPHITE }, sparse: { value: false },
      },
      vertexShader: "varying vec2 vUv; void main() { vUv = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
      fragmentShader: inkFragment,
      depthTest: false,
      depthWrite: false,
    });
    this.inkScene = new THREE.Scene();
    this.inkScene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), this.inkMaterial));
    this.inkCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
    this.normalMaterial = new THREE.MeshNormalMaterial();
  }

  setupPointer() {
    let down = null;
    // A press on something movable is the app's (it drags it); the orbit never sees it. Capture runs
    // before the orbit's own listener on the canvas.
    this.canvas.addEventListener("pointerdown", (e) => {
      down = { clientX: e.clientX, clientY: e.clientY, taken: false };
      if (e.button !== 0) return;
      const hit = this.hit(e), ref = hit?.object.userData.ref;
      if (ref && this.onPress(e, ref, hit.point)) {
        down.taken = true;
        this.pressed(e.pointerId, () => { this.canvas.style.cursor = ""; });
        e.stopImmediatePropagation();
        this.hover = null;
        this.mark();
        this.canvas.style.cursor = "grabbing";
      }
    }, { capture: true });
    const told = (e, hit) => ({ ref: hit?.object.userData.ref || null, ...hit?.object.userData.info, clientX: e.clientX, clientY: e.clientY });
    this.canvas.addEventListener("pointerup", (e) => {
      if (!down || down.taken || dragged(down, e) || e.button !== 0 || this.state.display !== "model") return;
      this.onPick(told(e, this.hit(e)));
    });
    this.canvas.addEventListener("dblclick", (e) => this.onFinish(told(e, this.hit(e))));
    let pending = false;
    this.canvas.addEventListener("pointermove", (e) => {
      if (pending || e.buttons) return;
      pending = true;
      requestAnimationFrame(() => {
        pending = false;
        const hit = this.hit(e), pick = told(e, hit);
        this.onHover(hit ? pick : null);
        this.canvas.style.cursor = pick.ref ? (this.still() ? "pointer" : "grab") : pick.surface ? "pointer" : "";
        this.hover = pick.ref;
        this.mark();
      });
    });
    this.canvas.addEventListener("pointerleave", () => { this.onHover(null); this.hover = null; this.mark(); });
  }

  // meshesOf are the meshes of a thing of the plan: a unit, an island's units, a table with its chairs, one of
  // them, an opening.
  meshesOf(ref) { return ref ? (this.meshes || []).filter((mesh) => partOf(mesh.userData.ref, ref)) : []; }

  // select marks the selection; mark puts the boxes round it, in a wall cut away too, and round what the pointer is
  // over, neither while something is being moved. What is selected may be of the room and no mesh of its own, a wall or a
  // corner: it is outlined in its shape then (Layout.wallShape).
  select(ref, shape = null) { Object.assign(this, { selected: ref, chosen: shape }); this.mark(); }
  mark() {
    this.showShapes(this.shown);
    for (const [helper, ref] of [[this.selection, this.selected], [this.hoverBox, this.hover]]) {
      const box = new THREE.Box3();
      if (!this.shown && this.state.display === "model") for (const mesh of this.meshesOf(ref)) box.expandByObject(mesh);
      helper.visible = !box.isEmpty();
      if (helper.visible) helper.box.copy(box.expandByScalar(0.008));
    }
    this.invalidate();
  }

  // hold keeps the camera where it is while something is moved in the view, for a reason (why, on or off): a press
  // that takes a thing, until its pointer is let go (pressed), and a move shown, until its preview ends (preview; a
  // drag from the tray has no press in the view). The pointer is read through the camera
  // (planPoint, linePoint), so the orbit takes no turn, pan or zoom meanwhile, and what of one is still coasting ends.
  hold(why, on) {
    if (on && !this.held.size) this.stopCoasting();
    if (on) this.held.add(why);
    else this.held.delete(why);
    this.controls.enabled = !this.held.size;
  }

  // pressed holds the camera from a press that takes a thing (on it, or on the island's handle) until that pointer
  // is let go; freed is called then.
  pressed(pointerId, freed = null) {
    this.hold("press", true);
    const free = (ev) => {
      if (ev.pointerId !== pointerId) return;
      this.hold("press", false);
      freed?.();
      for (const type of ["pointerup", "pointercancel"]) window.removeEventListener(type, free);
    };
    for (const type of ["pointerup", "pointercancel"]) window.addEventListener(type, free);
  }

  // stopCoasting ends what of a turn or a pan of the orbit is still coasting (its damping), before the camera is held
  // or put somewhere. The vendored OrbitControls (three.js 0.187) keeps it in _sphericalDelta and _panOffset, and its
  // update moves the camera by them whether or not it is enabled.
  stopCoasting() {
    this.controls._sphericalDelta.set(0, 0, 0);
    this.controls._panOffset.set(0, 0, 0);
  }

  // ray is the way the pointer looks from the camera.
  ray(clientX, clientY) {
    const rect = this.canvas.getBoundingClientRect();
    this.raycaster.setFromCamera(new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1), this.camera);
    return this.raycaster.ray;
  }

  // planPoint is the point of the floor plan under the pointer, on the plane at height z; null when the
  // pointer points away from it.
  planPoint(clientX, clientY, z) {
    return this.onPlane(clientX, clientY, new THREE.Plane(new THREE.Vector3(0, 0, 1), -z));
  }

  // linePoint is the point of the floor plan under the pointer for something sliding along a line, held t in front
  // of it at height z: read on the plane through that axis that the camera sees most squarely, the one turned about
  // the axis towards the camera, as a 3D editor's axis handle does. Seen from anywhere but straight along the line,
  // a move of the pointer along it is a move along the line. Null when the pointer points away from the plane.
  linePoint(clientX, clientY, line, t, z) {
    const axis = at(line, 0, t), dir = new THREE.Vector3(line.dir.x, line.dir.y, 0), on = new THREE.Vector3(axis.x, axis.y, z);
    const eye = this.camera.position.clone().sub(on), normal = eye.addScaledVector(dir, -eye.dot(dir));
    return normal.lengthSq() > 1e-12 ? this.onPlane(clientX, clientY, new THREE.Plane().setFromNormalAndCoplanarPoint(normal.normalize(), on)) : null;
  }

  // wallPoint is the point of the room under the pointer, its height (z) too, on the upright plane along a line held t in
  // front of it: for what slides along a wall and up and down it. Null seen so nearly along that plane (from above, or
  // along the wall: ALONG) that a little of the pointer would be a lot of it.
  wallPoint(clientX, clientY, line, t) {
    const on = at(line, 0, t), normal = new THREE.Vector3(line.normal.x, line.normal.y, 0);
    if (Math.abs(this.ray(clientX, clientY).direction.dot(normal)) < ALONG) return null;
    return this.met(clientX, clientY, new THREE.Plane().setFromNormalAndCoplanarPoint(normal, new THREE.Vector3(on.x, on.y, 0)));
  }

  // wallUnder is the wall of a layout under the pointer and the point of it there ({line, point}): of those that face the
  // camera the nearest, whatever stands before it. Null where there is none.
  wallUnder(clientX, clientY, { walls, spec }) {
    const eye = this.camera.position;
    let best = null;
    for (const line of walls) {
      const point = local(line, eye).t > 0 ? this.wallPoint(clientX, clientY, line, 0) : null, s = point && local(line, point).s;
      if (!point || s < 0 || s > line.length || point.z < 0 || point.z > spec.room.height) continue;
      const far = eye.distanceTo(new THREE.Vector3(point.x, point.y, point.z));
      if (!best || far < best.far) best = { line, point, far };
    }
    return best;
  }

  // met is the point of the room under the pointer on a plane, onPlane that point on the floor plan; null when the
  // pointer points away from it or so far past the room that it means nothing there.
  met(clientX, clientY, plane) {
    const point = this.ray(clientX, clientY).intersectPlane(plane, new THREE.Vector3());
    if (!point || this.box && point.distanceTo(this.box.getCenter(new THREE.Vector3())) > 4 * this.box.getSize(new THREE.Vector3()).length()) return null;
    return { x: point.x, y: point.y, z: point.z };
  }
  onPlane(clientX, clientY, plane) {
    const point = this.met(clientX, clientY, plane);
    return point && { x: point.x, y: point.y };
  }

  // metresPerPixel is how much of the plan a pixel covers at a point at height z.
  metresPerPixel(point, z) {
    const distance = this.camera.position.distanceTo(new THREE.Vector3(point.x, point.y, z));
    return (distance * this.span) / this.canvas.clientHeight;
  }

  // span is how high the camera sees at a metre from it.
  get span() { return 2 * Math.tan(radians(this.camera.fov) / 2); }

  // ---- Where things stand ----------------------------------------------------------------------------------------
  // A mesh is made where its thing stood when the server made the model (made); turned and moved by its matrix it
  // stands where the plan has the thing now (stand), or where a preview puts it.

  // stand puts every mesh where its thing stands in the plan (frameAt, of a reference) and ends a preview.
  stand(frameAt) {
    const frames = new Map();
    for (const { userData } of this.meshes || []) {
      if (!userData.ref) continue;
      const key = keyOf(userData.ref);
      if (!frames.has(key)) frames.set(key, frameAt(userData.ref));
      userData.made ||= frames.get(key);
      userData.stand = carried(userData.made, frames.get(key));
    }
    this.clearPreview();
  }

  // follow gives the meshes the references their things have in a new plan (moved), until its model comes, those of a wall
  // the wall it is now (-1: none). What is gone from it goes at once; in a plan made anew all is gone, and stays in sight
  // until its own is here.
  follow(moved, frameAt, anew) {
    this.kept.follow(moved, frameAt);
    for (const mesh of this.meshes || []) {
      const { userData } = mesh, { info } = userData;
      if (info.wall >= 0) info.wall = moved({ type: "wall", index: info.wall })?.index ?? -1;
      if (!userData.ref) continue;
      userData.ref = moved(userData.ref);
      userData.gone = !userData.ref;
      if (userData.gone && !anew) this.group.remove(mesh);
    }
    this.stand(frameAt);
  }

  // preview shows something being moved or put down: the things it moves where they would stand (moves: {ref,
  // from, to}, the frames as Layout.frameAt has them), the outlines of what is moved itself (shapes), copper, or
  // chili and filled when it does not fit, filled too when it is new (ghost), the floor grid and the measures
  // (labels: {at, out, text}, over the floor at labelZ, or at a height of its own, z). p is null to show nothing. Something shown moved holds the
  // camera until the preview ends (hold).
  preview(p) {
    this.hold("shown", !!p);
    this.shown = p;
    this.place(p);
    this.showGrid(!!p && !p.outline); // things go by it, the room's outline does not
    this.setLabels((p?.labels || []).map(({ at, out, text, z = p.labelZ }) => ({ at: new THREE.Vector3(at.x + out.x * 0.02, at.y + out.y * 0.02, z), text })));
    this.mark();
  }

  // place puts the meshes where the plan has their things, those drops not answered yet move (kept) and those a
  // preview moves where they say.
  place(p) {
    const put = (mesh, matrix) => { mesh.matrix.copy(matrix); mesh.matrixWorldNeedsUpdate = true; };
    this.moves = [...this.kept.moves, ...(p?.moves || [])];
    for (const mesh of this.meshes || []) if (mesh.userData.stand) put(mesh, mesh.userData.stand);
    for (const { ref, from, to } of this.moves) {
      const move = carried(from, to);
      for (const mesh of this.meshesOf(ref)) put(mesh, move.clone().multiply(mesh.userData.stand));
    }
    this.group.updateMatrixWorld();
    this.renderer.shadowMap.needsUpdate = true;
  }


  clearPreview() { this.preview(null); }

  // A cutaway hides the opening with its wall. Mark their volumes without making them pickable.
  block(keys, { passages, openings, walls }) {
    this.blocked = keys;
    this.obstacles = [...passages.map((corners) => ({ corners, z0: 0, z1: 0.003 })), ...openings, ...walls];
    this.tryOn();
    this.showShapes(this.shown);
    this.invalidate();
  }

  // showShapes outlines the boxes of what is moved: each a unit box or cylinder stretched to its corners, or of more or
  // fewer corners than four (a diagonal corner unit) or asked for (prism: a part of a bar counter's top) a prism of them.
  // A shape the plan alone draws (only) is not one.
  showShapes(p) {
    const used = { box: 0, oval: 0, prism: 0 };
    const draw = ({ corners, oval = false, prism: asked = false, only, z0, z1 }, colour, filled) => {
      if (only === "plan") return;
      const kind = asked || corners.length !== 4 ? "prism" : oval ? "oval" : "box", pool = this.outlines[kind], i = used[kind]++;
      if (!pool[i]) this.drag.add(...(pool[i] = outlined(kind)));
      const [a, b, , d] = corners, centre = middle(corners), prism = kind === "prism" && prismOf(corners, z0, z1);
      const matrix = prism ? new THREE.Matrix4() : new THREE.Matrix4().makeBasis(new THREE.Vector3(b.x - a.x, b.y - a.y, 0), new THREE.Vector3(d.x - a.x, d.y - a.y, 0), new THREE.Vector3(0, 0, z1 - z0)).setPosition(centre.x, centre.y, (z0 + z1) / 2);
      pool[i].forEach((part, k) => {
        if (prism) { part.geometry.dispose(); part.geometry = prism[k]; }
        part.matrix.copy(matrix);
        part.matrixWorldNeedsUpdate = true;
        part.material.color.copy(colour);
        part.visible = !k || filled;
      });
    };
    if (!p && this.chosen && this.state.display === "model") draw(this.chosen, COPPER, false);
    for (const shape of p?.shapes || []) draw(shape, p.ok ? COPPER : CHILI, p.ghost || !p.ok);
    for (const shape of this.obstacles) if (shape.wall === undefined || this.hidden?.[shape.wall] === "1") draw(shape, VIOLET, true);
    for (const [kind, count] of Object.entries(used)) for (const part of this.outlines[kind].slice(count).flat()) part.visible = false;
  }

  showGrid(on) { if (this.grid) this.grid.visible = on; }

  // setLabels shows measures over points of the room, reusing their elements.
  setLabels(labels) {
    this.labels = labels;
    const nodes = this.measures.children;
    while (nodes.length < labels.length) this.measures.appendChild(document.createElement("span"));
    labels.forEach((label, i) => { label.node = nodes[i]; nodes[i].textContent = label.text; });
    for (let i = labels.length; i < nodes.length; i++) nodes[i].hidden = true;
  }

  // setHandle puts the handle of an island (ref) over a point of the room, null for none.
  setHandle(ref, point) {
    this.handleOf = ref;
    this.handleAt = ref && new THREE.Vector3(point.x, point.y, point.z);
    this.showHandle();
  }

  showHandle() {
    this.handle.hidden = !this.handleOf || this.still();
    this.invalidate();
  }

  // setGrid makes the floor grid a drag shows: cells of step, every MAJOR line darker. It is made again
  // only when the room or the step changed.
  setGrid(step) {
    const key = `${this.box.min.toArray()}|${this.box.max.toArray()}|${step}`;
    if (this.grid && this.gridKey === key) return;
    if (this.grid) {
      this.drag.remove(this.grid);
      for (const lines of this.grid.children) { lines.geometry.dispose(); lines.material.dispose(); }
    }
    this.gridKey = key;
    const lines = (every, opacity) => {
      const points = [];
      const { min, max } = this.box;
      const x0 = Math.floor(min.x / every) * every, y0 = Math.floor(min.y / every) * every;
      for (let x = x0; x <= max.x + 1e-9; x += every) points.push(x, min.y, 0.002, x, max.y, 0.002);
      for (let y = y0; y <= max.y + 1e-9; y += every) points.push(min.x, y, 0.002, max.x, y, 0.002);
      const geometry = new THREE.BufferGeometry();
      geometry.setAttribute("position", new THREE.Float32BufferAttribute(points, 3));
      return new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ color: GRAPHITE, transparent: true, opacity, depthWrite: false }));
    };
    this.grid = new THREE.Group();
    this.grid.add(lines(step, 0.22), lines(step * MAJOR, 0.5));
    this.grid.visible = false;
    this.drag.add(this.grid);
  }

  // placeHandle keeps the island's handle over the island's middle, moved with it while it is dragged.
  placeHandle() {
    const rect = this.canvas.getBoundingClientRect();
    const at = this.handleAt.clone();
    const move = this.moves.find(({ ref }) => keyOf(ref) === keyOf(this.handleOf));
    if (move) at.applyMatrix4(carried(move.from, move.to));
    const p = at.project(this.camera);
    this.handle.style.transform = `translate(${((p.x + 1) / 2) * rect.width}px, ${((1 - p.y) / 2) * rect.height}px) translate(-50%, -50%)`;
  }

  // placeLabels keeps the measures over the points they measure.
  placeLabels() {
    const rect = this.canvas.getBoundingClientRect();
    for (const label of this.labels) {
      const p = label.at.clone().project(this.camera);
      const hidden = p.z > 1;
      label.node.style.transform = `translate(${((p.x + 1) / 2) * rect.width}px, ${((1 - p.y) / 2) * rect.height}px) translate(-50%, -50%)`;
      label.node.hidden = hidden;
    }
  }

  hit(e) {
    if (this.state.display !== "model" || !this.meshes) return null;
    this.ray(e.clientX, e.clientY);
    const hits = this.raycaster.intersectObjects(this.meshes.filter((m) => m.visible && !m.userData.gone), false);
    return hits.find((h) => h.object.userData.info.class !== "ceiling") || null;
  }

  resize() {
    const { clientWidth: w, clientHeight: h } = this.canvas;
    if (!w || !h) return;
    this.renderer.setSize(w, h, false);
    this.camera.aspect = w / h;
    // The middle of the view is left of the inspector's place and below the toolbar's (style.css, --aside and --tools).
    [this.aside, this.tools] = ["--aside", "--tools"].map((name) => parseFloat(getComputedStyle(this.canvas).getPropertyValue(name)) || 0);
    this.camera.setViewOffset(w, h, this.aside / 2, -this.tools / 2, w, h);
    const ratio = this.renderer.getPixelRatio();
    this.colourTarget.setSize(w * ratio, h * ratio);
    this.normalTarget.setSize(w * ratio, h * ratio);
    this.inkMaterial.uniforms.texel.value.set(1 / (w * ratio), 1 / (h * ratio));
    if (this.pointsMaterial) this.pointsMaterial.uniforms.scale.value = (h * ratio) / this.span;
    this.invalidate();
  }

  setClasses(classes) {
    for (const c of classes) this.classColours.set(c.key, new THREE.Color(c.colour));
    this.classById = classes;
  }

  // setRoom is the room of a plan (its layout): its walls for the cutaway, its size for the camera, which keeps its angle
  // and stands as near to a room of another size as it did, and the floor's grid, of cells of step.
  setRoom({ outline, walls, spec: { room: { height } } }, step) {
    const was = this.box;
    this.walls = walls;
    this.height = height;
    const box = new THREE.Box3();
    for (const p of outline) box.expandByPoint(new THREE.Vector3(p.x, p.y, 0));
    box.expandByPoint(new THREE.Vector3(0, 0, height).add(new THREE.Vector3(box.min.x, box.min.y, 0)));
    this.box = box;
    const centre = box.getCenter(new THREE.Vector3());
    const size = box.getSize(new THREE.Vector3()).length();
    this.sun.position.set(centre.x - size * 0.35, centre.y - size * 0.6, height * 2.2);
    this.renderer.shadowMap.needsUpdate = true;
    this.sun.target.position.copy(centre);
    const cam = this.sun.shadow.camera;
    cam.left = cam.bottom = -size * 0.7;
    cam.right = cam.top = size * 0.7;
    cam.near = 0.1;
    cam.far = size * 4;
    cam.updateProjectionMatrix();
    if (!was) this.resetView();
    else if (!was.equals(box)) {
      this.stopCoasting();
      const { target } = this.controls, before = was.getCenter(new THREE.Vector3());
      const away = this.camera.position.clone().sub(target).multiplyScalar(size / was.getSize(new THREE.Vector3()).length());
      target.add(centre).sub(before);
      this.camera.position.copy(target).add(away);
    }
    this.setGrid(step);
    this.invalidate();
  }

  resetView() {
    if (!this.box) return;
    const centre = this.box.getCenter(new THREE.Vector3());
    const size = this.box.getSize(new THREE.Vector3());
    const reach = Math.max(size.x, size.y, size.z) * 1.55 + 1.5;
    this.stopCoasting();
    this.controls.target.set(centre.x, centre.y, 0.9);
    this.camera.position.set(centre.x - reach * 0.55, centre.y - reach * 0.85, reach * 0.9 + 1);
    this.controls.update();
    this.invalidate();
  }

  topView() {
    if (!this.box) return;
    const centre = this.box.getCenter(new THREE.Vector3());
    const size = this.box.getSize(new THREE.Vector3());
    const { clientWidth: w, clientHeight: h } = this.canvas;
    const fit = Math.max((size.x * h) / (w - this.aside), (size.y * h) / (h - this.tools)) / this.span;
    this.stopCoasting();
    this.controls.target.set(centre.x, centre.y, 0);
    this.camera.position.set(centre.x, centre.y - 0.001, fit * 1.15 + this.height);
    this.controls.update();
    this.invalidate();
  }

  // textured gives a material the image of a texture once it is here; until then it has its flat colour.
  textured(material, m) {
    const key = `${textureURL(m)}|${m.size}`;
    if (!this.textures.has(key)) {
      const texture = new THREE.Texture();
      texture.colorSpace = THREE.SRGBColorSpace;
      texture.wrapS = texture.wrapT = THREE.RepeatWrapping;
      texture.repeat.set(1 / m.size[0], 1 / m.size[1]);
      texture.anisotropy = this.renderer.capabilities.getMaxAnisotropy();
      const ready = new THREE.ImageLoader().loadAsync(textureURL(m)).then((image) => { texture.image = image; texture.needsUpdate = true; }, () => this.textures.delete(key));
      this.textures.set(key, { texture, ready, tinted: !!m.tint });
    }
    material.userData.texture = key;
    const entry = this.textures.get(key), show = () => {
      material.map = entry.texture;
      material.color.set(0xffffff);
      material.needsUpdate = true;
      this.invalidate();
    };
    if (entry.texture.image) show();
    else entry.ready.then(() => { if (entry.texture.image) show(); });
    return material;
  }

  // forget drops the recoloured images no material has any more: every colour tried would stay otherwise.
  forget() {
    const used = new Set([this.built, ...this.layers.map((layer) => layer?.built)].flatMap((built) => [...(built?.values() || [])]).map((material) => material.userData.texture));
    for (const [key, { texture, tinted }] of this.textures) if (tinted && !used.has(key)) { texture.dispose(); this.textures.delete(key); }
  }

  // material makes a three.js material of a scene material, cel-shaded or not, or of a class colour.
  material(m, classKey) {
    const cel = this.state.cel;
    const params = { color: new THREE.Color(m.colour), transparent: m.opacity < 1, opacity: m.opacity };
    if (this.state.colour === "classes") {
      params.color = this.classColours.get(classKey) || UNCLASSED;
      params.transparent = false;
      params.opacity = 1;
    }
    const material = cel ? new THREE.MeshToonMaterial({ ...params, gradientMap: this.ramp }) : new THREE.MeshStandardMaterial({ ...params, metalness: m.metallic, roughness: m.roughness });
    return m.file && this.state.colour !== "classes" ? this.textured(material, m) : material;
  }

  // setModel shows a model the server made of the plan as it is, whose things stand as frameAt says.
  setModel(model, frameAt) {
    for (const mesh of this.meshes || []) { this.group.remove(mesh); mesh.geometry.dispose(); }
    this.model = model;
    this.meshes = [];
    for (const o of model.objects) {
      for (const m of o.meshes || []) {
        const geometry = new THREE.BufferGeometry();
        geometry.setAttribute("position", new THREE.BufferAttribute(decode(m.positions, Float32Array), 3));
        geometry.setAttribute("normal", new THREE.BufferAttribute(decode(m.normals, Float32Array), 3));
        geometry.setAttribute("uv", new THREE.BufferAttribute(decode(m.uvs, Float32Array), 2));
        geometry.setIndex(new THREE.BufferAttribute(decode(m.indices, Uint32Array), 1));
        const mesh = new THREE.Mesh(geometry);
        mesh.matrixAutoUpdate = false;
        // A click changes the finished surface of what it is on: a bar counter's end panel its panels, not its top.
        const surface = model.materials[m.material].surface || o.surface;
        mesh.userData = { ref: refOf(o), info: { class: o.class, label: o.label, surface, wall: o.wall }, material: m.material };
        const glass = model.materials[m.material].opacity < 1;
        mesh.castShadow = !glass && o.class !== "ceiling" && o.wall < 0;
        mesh.receiveShadow = !glass;
        this.group.add(mesh);
        this.meshes.push(mesh);
      }
    }
    this.dress();
    this.applyVisibility();
    // What is being dragged meanwhile stays where the pointer has it.
    const { shown } = this;
    this.stand(frameAt);
    if (shown) this.preview(shown);
  }

  // dress gives the meshes their materials: the model's own, and the layers over them (tryOn), all made anew.
  dress() {
    const old = this.built;
    this.built = new Map();
    for (const mesh of this.meshes || []) mesh.material = mesh.userData.own = this.made(this.built, mesh);
    unbuild(old);
    for (const layer of this.layers) if (layer) { unbuild(layer.built); layer.built = new Map(); }
    this.tryOn();
    this.forget();
    this.invalidate();
  }

  // tryOn puts the layers on the meshes of their surfaces, the last over the first, each finish in a material of the
  // mesh's own kind: a layer's finish of what the mesh is of (its own, ownTarget) over that of its surface.
  tryOn() {
    for (const mesh of this.meshes || []) {
      const { surface } = this.model.materials[mesh.userData.material], own = surface && ownTarget(surface, mesh.userData.ref);
      mesh.material = mesh.userData.own;
      for (const layer of this.layers) {
        const target = own && layer?.finishes[own] ? own : surface, fields = surface && layer?.finishes[target];
        if (fields) mesh.material = this.made(layer.built, mesh, fields, target);
      }
      const { ref, info } = mesh.userData;
      const obstacle = ref || (info.class === "wall" ? { type: "wall", index: info.wall } : null);
      if (this.blocked.has(keyOf(obstacle))) mesh.material = this.violet;
    }
  }

  // made is the material a mesh of the model has, made once for all meshes of its kind (its scene material, its class
  // and the target of the finish it shows) in built: of its scene material, or of the finish fields of a layer in place
  // of its own.
  made(built, { userData: { material, info } }, fields = null, target = "") {
    const key = `${material}|${info.class}|${target}`, source = this.model.materials[material];
    if (!built.has(key)) built.set(key, this.material(fields ? { ...source, file: undefined, texture: undefined, tint: undefined, ...fields } : source, info.class));
    return built.get(key);
  }

  // classes are the keys of the classes what is shown has: the model's, or the cloud's.
  classes() {
    if (this.state.display === "model") return new Set((this.model?.objects || []).map((o) => o.class));
    return new Set(this.classById.filter((c) => this.pointClasses?.has(c.id)).map((c) => c.key));
  }

  // setCloud shows the cloud as the server sends it: a count, then positions, normals, colours, classes and walls. It
  // returns the count.
  setCloud(buffer, spacing) {
    if (this.points) { this.group.remove(this.points); this.points.geometry.dispose(); }
    const view = new DataView(buffer);
    const n = view.getUint32(0, true);
    let offset = 4;
    const take = (Type, count) => {
      const array = new Type(buffer.slice(offset, offset + count * Type.BYTES_PER_ELEMENT));
      offset += count * Type.BYTES_PER_ELEMENT;
      return array;
    };
    const positions = take(Float32Array, n * 3), normals = take(Int8Array, n * 3), colours = take(Uint8Array, n * 3);
    const classes = take(Uint8Array, n), walls = take(Int8Array, n);
    this.pointClasses = new Set(classes);
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    geometry.setAttribute("normal", new THREE.BufferAttribute(normals, 3, true));
    geometry.setAttribute("colour", new THREE.BufferAttribute(colours, 3, true));
    geometry.setAttribute("cls", new THREE.BufferAttribute(new Float32Array(classes), 1));
    geometry.setAttribute("wall", new THREE.BufferAttribute(new Float32Array(walls), 1));
    if (!this.pointsMaterial) {
      const ids = Math.max(...this.classById.map((c) => c.id)) + 1;
      const classColours = Array.from({ length: ids }, (_, id) => this.classColours.get(this.classById.find((c) => c.id === id)?.key) || UNCLASSED);
      this.pointsMaterial = new THREE.ShaderMaterial({
        uniforms: {
          size: { value: 1 }, scale: { value: 1 }, hidden: { value: 0 }, ceiling: { value: -1 },
          classColours: { value: classColours }, useClass: { value: false }, cel: { value: false },
          normalPass: { value: false }, light: { value: new THREE.Vector3(-0.35, -0.6, 0.72).normalize() },
        },
        vertexShader: pointsVertex(ids),
        fragmentShader: pointsFragment,
      });
      this.resize();
    }
    this.spacing = spacing;
    this.points = new THREE.Points(geometry, this.pointsMaterial);
    this.points.frustumCulled = false;
    this.group.add(this.points);
    this.applyVisibility();
    this.invalidate();
    return n;
  }

  set(options) {
    const before = { ...this.state };
    Object.assign(this.state, options);
    if (before.cel !== this.state.cel || before.colour !== this.state.colour) {
      this.previewFinish(null, null);
      this.dress();
    }
    this.showHandle();
    this.applyVisibility();
    this.mark();
  }

  // previewFinish shows a finish on a surface until the preview ends: material is the scene material's
  // fields it changes (Finishes.material), null to end it.
  previewFinish(surface, material) { this.layer("trial", material && { [surface]: material }); }

  // aheadFinishes shows finishes on surfaces whose finish in the model shown is not the one to show (surface → the
  // fields of a scene material, Finishes.material): Finishes.ahead says which, as the plan and the model change.
  aheadFinishes(finishes) { this.layer("ahead", Object.keys(finishes).length ? finishes : null); }

  // layers are the layers of finishes over the model's own materials, the last over the first.
  get layers() { return [this.ahead, this.trial]; }

  // layer puts a layer of finishes in place of the one of that name (ahead, trial); null takes it off.
  layer(name, finishes) {
    const old = this[name];
    if (JSON.stringify(finishes) === JSON.stringify(old?.finishes ?? null)) return;
    this[name] = finishes && { finishes, built: new Map() };
    this.tryOn();
    unbuild(old?.built);
    this.forget();
    this.invalidate();
  }

  // reveal turns the camera round the room, coasting as a turn of the orbit does, to where a wall cut away is seen from
  // within (REVEAL off square to it, on the side it comes from); nothing for a wall in sight.
  reveal(line) {
    if (!this.hiddenWalls()[line.wall]) return;
    const { target } = this.controls, { x, y } = this.camera.position, off = local({ origin: target, dir: line.normal, normal: { x: -line.normal.y, y: line.normal.x } }, { x, y });
    const from = Math.atan2(off.t, off.s);
    this.stopCoasting();
    this.controls._sphericalDelta.theta = Math.sign(from || 1) * REVEAL - from;
    this.invalidate();
  }

  hiddenWalls() {
    const hidden = new Array(MAX_WALLS).fill(0);
    if (!this.state.cutaway) return hidden;
    // Whatever the camera's height: from above a wall still hides the units in front of it.
    const { x, y } = this.camera.position;
    this.walls.slice(0, MAX_WALLS).forEach((wall, i) => { if (local(wall, { x, y }).t < 0) hidden[i] = 1; });
    return hidden;
  }

  applyVisibility() {
    const hidden = this.hiddenWalls();
    this.renderer.shadowMap.needsUpdate = true;
    const model = this.state.display === "model";
    for (const mesh of this.meshes || []) {
      const info = mesh.userData.info;
      mesh.visible = model && !(info.wall >= 0 && hidden[info.wall]) && !(this.state.cutaway && info.class === "ceiling");
    }
    this.inkMaterial.uniforms.sparse.value = !model;
    if (this.points) {
      this.points.visible = !model;
      const u = this.pointsMaterial.uniforms;
      u.hidden.value = hidden.reduce((mask, on, i) => mask + (on ? 2 ** i : 0), 0);
      u.ceiling.value = this.state.cutaway ? this.classById.find((c) => c.key === "ceiling")?.id ?? -1 : -1;
      u.useClass.value = this.state.colour === "classes";
      u.cel.value = this.state.cel;
      u.size.value = this.state.pointSize * this.spacing * 0.8;
    }
    this.hidden = hidden.join("");
    if (this.obstacles.length) this.showShapes(this.shown);
  }

  draw() {
    if (this.hiddenWalls().join("") !== this.hidden) this.applyVisibility();
    if (this.labels.length) this.placeLabels();
    if (this.handleAt) this.placeHandle();
    const renderer = this.renderer;
    if (!this.state.cel) {
      renderer.setRenderTarget(null);
      renderer.render(this.scene, this.camera);
      return;
    }
    renderer.setRenderTarget(this.colourTarget);
    renderer.render(this.scene, this.camera);
    const selection = this.selection.visible, hover = this.hoverBox.visible, drag = this.drag.visible;
    this.selection.visible = this.hoverBox.visible = this.drag.visible = false;
    if (this.state.display === "model") {
      this.scene.overrideMaterial = this.normalMaterial;
      renderer.setRenderTarget(this.normalTarget);
      renderer.render(this.scene, this.camera);
      this.scene.overrideMaterial = null;
    } else if (this.pointsMaterial) {
      this.pointsMaterial.uniforms.normalPass.value = true;
      renderer.setRenderTarget(this.normalTarget);
      renderer.render(this.scene, this.camera);
      this.pointsMaterial.uniforms.normalPass.value = false;
    }
    this.selection.visible = selection;
    this.hoverBox.visible = hover;
    this.drag.visible = drag;
    renderer.setRenderTarget(null);
    renderer.render(this.inkScene, this.inkCamera);
  }
}
