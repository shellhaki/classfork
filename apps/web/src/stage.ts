import * as THREE from "three";
import { RoundedBoxGeometry } from "three/addons/geometries/RoundedBoxGeometry.js";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";

// The landing page's computers. One stands alone until fork() sends 28 copies
// to their seats, at the speed measured on our server (docs/results.md).
const COPIES = 28;
const WHOLE_CLASS = 2.97; // seconds
const FLIGHT = 0.77; // the slowest single fork
const PLASTIC = [0xff7a45, 0x5bbcff, 0xa2dc3f, 0xb98cff, 0xff8fbb, 0x4fd3ad];

interface Computer {
  body: THREE.Group;
  paint: (count: number, big?: boolean) => void;
  count: number;
  seat: THREE.Vector3;
  turn: number;
  lift: number;
}

export interface Stage {
  fork(at?: number): void;
  gather(): void;
  stop(): void;
}

export function makeStage(canvas: HTMLCanvasElement, options: { still: boolean; onState: (forked: boolean) => void }): Stage {
  const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: true });
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
  renderer.toneMapping = THREE.NeutralToneMapping;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.VSMShadowMap;

  const scene = new THREE.Scene();
  const room = new THREE.PMREMGenerator(renderer);
  scene.environment = room.fromScene(new RoomEnvironment(), 0.03).texture;
  scene.environmentIntensity = 0.75;
  const sun = new THREE.DirectionalLight(0xfff4e6, 2.1);
  sun.position.set(-7, 13, 11);
  sun.castShadow = true;
  sun.shadow.mapSize.set(2048, 2048);
  sun.shadow.radius = 7;
  sun.shadow.blurSamples = 16;
  sun.shadow.bias = -0.0004;
  Object.assign(sun.shadow.camera, { left: -20, right: 20, top: 20, bottom: -20, near: 1, far: 60 });
  scene.add(sun);

  const camera = new THREE.PerspectiveCamera(24, 1, 1, 100);
  const world = new THREE.Group();
  scene.add(world);

  const shell = new RoundedBoxGeometry(1.7, 1.4, 0.9, 6, 0.2);
  const face = new RoundedBoxGeometry(1.42, 0.92, 0.08, 4, 0.1);
  const glass = new THREE.PlaneGeometry(1.24, 0.75);
  const grip = new THREE.TorusGeometry(0.3, 0.065, 12, 28, Math.PI);
  const key = new THREE.CapsuleGeometry(0.035, 0.34, 4, 10).rotateZ(Math.PI / 2);
  const lamp = new THREE.SphereGeometry(0.05, 16, 12);
  const dark = new THREE.MeshPhysicalMaterial({ color: 0x17120f, roughness: 0.35, clearcoat: 1, clearcoatRoughness: 0.15 });
  const lit = new THREE.MeshBasicMaterial({ color: 0xffffff });
  const plastic = (color: number) => new THREE.MeshPhysicalMaterial({ color, roughness: 0.32, clearcoat: 0.8, clearcoatRoughness: 0.22 });
  const colours = PLASTIC.map(plastic);

  function computer(material: THREE.Material): Computer {
    const body = new THREE.Group();
    const add = (geometry: THREE.BufferGeometry, m: THREE.Material, x: number, y: number, z: number) => {
      const mesh = new THREE.Mesh(geometry, m);
      mesh.position.set(x, y, z);
      mesh.castShadow = mesh.receiveShadow = true;
      body.add(mesh);
      return mesh;
    };
    add(shell, material, 0, 0.7, 0);
    add(grip, material, 0, 1.37, 0);
    add(face, dark, 0, 0.82, 0.43);
    add(key, dark, 0.42, 0.2, 0.45);
    add(lamp, lit, -0.6, 0.2, 0.45).castShadow = false;

    const screen = document.createElement("canvas");
    screen.width = 372;
    screen.height = 225;
    const ink = screen.getContext("2d")!;
    const texture = new THREE.CanvasTexture(screen);
    texture.colorSpace = THREE.SRGBColorSpace;
    texture.anisotropy = 8;
    add(glass, new THREE.MeshBasicMaterial({ map: texture, toneMapped: false }), 0, 0.82, 0.474).castShadow = false;
    const paint = (count: number) => {
      ink.fillStyle = "#17120f";
      ink.fillRect(0, 0, 372, 225);
      ink.fillStyle = "#b8aea6";
      ink.font = "600 34px Onest, sans-serif";
      ink.fillText("visits", 20, 48);
      ink.fillStyle = "#ffd43a";
      ink.font = "800 158px Onest, sans-serif";
      ink.fillText(String(count), 12, 202);
      texture.needsUpdate = true;
    };
    return { body, paint, count: 43, seat: new THREE.Vector3(), turn: 0, lift: 0 };
  }

  const teacher = computer(plastic(0xffcc1a));
  teacher.paint(43);
  world.add(teacher.body);
  const copies = Array.from({ length: COPIES }, (_, i) => {
    const copy = computer(colours[(i * 5 + Math.floor(i / 7) * 2) % 6]);
    copy.body.visible = false;
    copy.paint(43);
    world.add(copy.body);
    return copy;
  });
  // Fonts load after the first paint.
  void document.fonts.load("800 158px Onest").then(() => { for (const c of [teacher, ...copies]) c.paint(c.count); draw(); });

  const floor = new THREE.Mesh(new THREE.PlaneGeometry(28, 28).rotateX(-Math.PI / 2).translate(0, 0, -7), new THREE.ShadowMaterial({ opacity: 0.17 }));
  floor.receiveShadow = true;
  scene.add(floor);

  // A class photo: four rows behind the teacher's machine, wide or tall.
  let wide = true;
  function seats() {
    const across = wide ? 7 : 4;
    copies.forEach((copy, i) => {
      const row = Math.floor(i / across);
      const x = (i % across - (across - 1) / 2) * 2.12;
      copy.seat.set(x + (wide ? (row % 2 ? 0.35 : -0.35) : 0), 0, -2.6 - row * (wide ? 3.1 : 2.6) + Math.abs(x) * 0.12);
      copy.turn = -x * 0.045;
    });
  }

  let spread = 0; // seconds since the fork; negative when gathering
  let state: "one" | "out" | "back" = "one";
  let last = 0, frame = 0, seen = true, stopped = false;
  const aim = new THREE.Vector2(), look = new THREE.Vector2();
  const from = new THREE.Vector3();
  const ease = (t: number) => 1 - (1 - t) ** 3;

  function place(copy: Computer, i: number) {
    const start = (i / (COPIES - 1)) * (WHOLE_CLASS - FLIGHT);
    const t = state === "one" ? 0 : Math.min(Math.max((spread - start) / FLIGHT, 0), 1);
    const e = ease(t);
    copy.body.visible = t > 0;
    if (!copy.body.visible) return;
    from.set(0, 0.3, 0.2);
    copy.body.position.lerpVectors(from, copy.seat, e);
    copy.body.position.y += Math.sin(Math.PI * e) * (2 + (i % 3) * 0.5) + copy.lift;
    copy.body.rotation.set(0, copy.turn + (1 - e) * (i % 2 ? 1.6 : -1.6), 0);
    copy.body.scale.setScalar(0.45 + 0.55 * e);
  }

  function draw() { if (!stopped) renderer.render(scene, camera); }

  function tick(now: number) {
    frame = 0;
    if (stopped) return;
    const step = Math.min((now - last) / 1000 || 0, 0.05);
    last = now;
    let busy = false;
    if (state === "out" && spread < WHOLE_CLASS) { spread += step; busy = true; }
    if (state === "back") {
      spread -= step * 3;
      busy = true;
      if (spread <= 0) { spread = 0; state = "one"; }
    }
    copies.forEach(place);
    for (const c of [teacher, ...copies]) {
      const want = c === hovered ? 0.22 : 0;
      if (Math.abs(want - c.lift) > 0.002) { c.lift += (want - c.lift) * Math.min(step * 14, 1); busy = true; } else c.lift = want;
    }
    // The teacher's machine squashes a little as copies leave it.
    const beat = state === "out" && spread < WHOLE_CLASS ? Math.sin(spread * 30) * 0.02 : 0;
    const size = state === "one" && spread === 0 ? 1 : 1 - Math.min(spread / WHOLE_CLASS, 1) * 0.12;
    big += (size - big) * Math.min(step * 8, 1);
    if (Math.abs(size - big) > 0.001) busy = true;
    teacher.body.scale.set(TEACHER * big * (1 + beat), TEACHER * big * (1 - beat), TEACHER * big);
    teacher.body.position.set(0, teacher.lift, 0.6);
    look.lerp(aim, Math.min(step * 5, 1));
    if (look.distanceTo(aim) > 0.001) busy = true;
    view();
    draw();
    if (busy) run();
  }
  const TEACHER = 1.5;
  let big = 1;
  let zoom = 1; // 0: one machine fills the view, 1: the class does

  function view() {
    const target = Math.min(spread / 1.2, 1);
    zoom = ease(target);
    const near = wide ? 17 : 15, far = wide ? 28 * Math.max(1, 1.2 / camera.aspect) : 31;
    const distance = near + (far - near) * zoom;
    camera.position.set(look.x * 1.6, (wide ? 4.6 : 5) + zoom * (wide ? 12 : 13) - look.y * 0.8, distance);
    camera.lookAt(0, 1.05 + zoom * (wide ? -0.2 : -0.4), zoom * (wide ? -5.2 : -5));
  }

  function run() { if (!frame && seen && !stopped) { frame = requestAnimationFrame(tick); } }
  function wake() { if (!frame) last = performance.now(); run(); }

  function size() {
    const { width, height } = canvas.getBoundingClientRect();
    if (!width || !height) return;
    renderer.setSize(width, height, false);
    camera.aspect = width / height;
    wide = camera.aspect > 0.95;
    seats();
    camera.updateProjectionMatrix();
    wake();
  }
  const resized = new ResizeObserver(size);
  resized.observe(canvas);
  const visible = new IntersectionObserver(([entry]) => { seen = entry.isIntersecting; if (seen) wake(); });
  visible.observe(canvas);

  const ray = new THREE.Raycaster();
  let hovered: Computer | undefined;
  const parts = new Map<THREE.Object3D, Computer>();
  for (const c of [teacher, ...copies]) c.body.children.forEach((part) => parts.set(part, c));
  function under(event: PointerEvent) {
    const box = canvas.getBoundingClientRect();
    const at = new THREE.Vector2(((event.clientX - box.left) / box.width) * 2 - 1, 1 - ((event.clientY - box.top) / box.height) * 2);
    if (!options.still && event.pointerType === "mouse") aim.copy(at);
    ray.setFromCamera(at, camera);
    const hit = ray.intersectObjects([teacher, ...copies].filter((c) => c.body.visible).map((c) => c.body), true)[0];
    return hit && parts.get(hit.object);
  }
  const moved = (event: PointerEvent) => {
    if (event.pointerType !== "mouse") return;
    hovered = under(event);
    canvas.style.cursor = hovered ? "pointer" : "";
    wake();
  };
  const left = () => { hovered = undefined; aim.set(0, 0); wake(); };
  const pressed = (event: PointerEvent) => {
    const c = under(event);
    if (!c) return;
    c.paint(++c.count);
    c.lift = 0.3;
    wake();
  };
  canvas.addEventListener("pointermove", moved);
  canvas.addEventListener("pointerleave", left);
  canvas.addEventListener("click", pressed as EventListener);

  return {
    fork(at = 0) {
      for (const copy of copies) { copy.count = teacher.count; copy.paint(copy.count); }
      state = "out";
      spread = options.still ? WHOLE_CLASS : at;
      options.onState(true);
      wake();
    },
    gather() {
      state = options.still ? "one" : "back";
      spread = options.still ? 0 : Math.min(spread, WHOLE_CLASS);
      options.onState(false);
      wake();
    },
    stop() {
      stopped = true;
      cancelAnimationFrame(frame);
      resized.disconnect();
      visible.disconnect();
      canvas.removeEventListener("pointermove", moved);
      canvas.removeEventListener("pointerleave", left);
      canvas.removeEventListener("click", pressed as EventListener);
      scene.traverse((o) => {
        if (!(o instanceof THREE.Mesh)) return;
        o.geometry.dispose();
        const m = o.material as THREE.MeshBasicMaterial;
        m.map?.dispose();
        m.dispose();
      });
      room.dispose();
      renderer.dispose();
    },
  };
}
