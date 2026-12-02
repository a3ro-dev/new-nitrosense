// Mode loops for nitro-app: a fan rotor whose speed and glow follow the performance mode.
// Each loop is 4 s and seamless: the rotor turns a whole number of blade pitches per loop, and every pulse
// divides the loop. Render into the app:
//   raea render modes.tsx --composition mode-<name> -o ../../cmd/nitro-app/frontend/media/modes/<name>.mp4 --kbps 700
import { AbsoluteFill, Composition, registerRoot, useCurrentFrame } from "raea";
import { Bloom, Entity } from "raea/3d";
import { Camera3d } from "raea/camera";
import { LinearRgba, Srgba } from "raea/color";
import { AmbientLight, DirectionalLight, PointLight } from "raea/light";
import { Cuboid, Cylinder, Mesh3d, Torus } from "raea/mesh";
import { StandardMaterial } from "raea/pbr";
import { Quat, Transform } from "raea/transform";

const FPS = 30;
const LOOP = 120; // frames
const BLADES = 31; // a laptop blower impeller: many thin upright blades
const BG = "#0b0b0c";

type Mode = { id: string; accent: string; pitches: number; glow: number; pulses: number };
// pitches: blade pitches turned per loop (speed); glow: emissive strength of the ring; pulses: ring pulses per loop.
const MODES: Mode[] = [
  { id: "whisper", accent: "#7fb4d9", pitches: 3, glow: 1.2, pulses: 1 },
  { id: "eco", accent: "#7fc99a", pitches: 4, glow: 1.3, pulses: 1 },
  { id: "quiet", accent: "#a9b3d6", pitches: 6, glow: 1.4, pulses: 1 },
  { id: "balanced", accent: "#ece9e2", pitches: 10, glow: 1.8, pulses: 2 },
  { id: "performance", accent: "#ff5a3c", pitches: 18, glow: 3.2, pulses: 4 },
  { id: "ultimate", accent: "#ff2a1f", pitches: 27, glow: 5.5, pulses: 8 },
];

const glowOf = (hex: string, k: number) => LinearRgba.from(Srgba.hex(hex)).mul(k);
const FACE = Quat.fromEuler("XYZ", Math.PI / 2, 0, 0); // a cylinder runs along Y; turn it to face +Z
const RING = Quat.fromEuler("XYZ", 0, 0, 0); // shortcut: set by eye from a render; the torus already lies in the rotor plane here

function Rotor({ mode }: { mode: Mode }) {
  const f = useCurrentFrame() % LOOP;
  const t = f / LOOP; // 0..1 over the loop
  const spin = -t * mode.pitches * ((2 * Math.PI) / BLADES);
  const pulse = 0.5 - 0.5 * Math.cos(t * mode.pulses * 2 * Math.PI); // 0..1, seamless
  const ring = mode.glow * (0.6 + 0.4 * pulse);
  return (
    <AbsoluteFill style={{ backgroundColor: BG }}>
      <Camera3d transform={Transform.fromXyz(0, 0.15, 5.6).lookingAt([0, -0.05, 0])} projection={{ Perspective: { fov: (34 * Math.PI) / 180 } }} />
      <Bloom intensity={0.35} threshold={0.9} />
      <AmbientLight brightness={70} />
      <DirectionalLight transform={Transform.fromXyz(-3, 5, 5).lookingAt([0, 0, 0])} illuminance={7000} />
      <PointLight transform={Transform.fromXyz(0, 1.4, 0.8)} color={mode.accent} intensity={90000 * mode.glow} range={10} />
      {/* the whole fan leans back so the impeller reads as a disc */}
      <Entity transform={Transform.IDENTITY.withRotation(Quat.fromEuler("XYZ", -0.82, 0, 0))}>
        <Mesh3d transform={Transform.fromXyz(0, 0, -0.1).withRotation(FACE)}>
          <Cylinder radius={1.62} half_height={0.02} />
          <StandardMaterial base_color="#151518" metallic={0.4} perceptual_roughness={0.55} />
        </Mesh3d>
        <Entity transform={Transform.IDENTITY.withRotation(Quat.fromEuler("XYZ", 0, 0, spin))}>
          {Array.from({ length: BLADES }, (_, i) => {
            const a = (i * 2 * Math.PI) / BLADES;
            return (
              <Entity key={i} transform={Transform.IDENTITY.withRotation(Quat.fromEuler("XYZ", 0, 0, a))}>
                <Mesh3d transform={Transform.fromXyz(1.12, 0, 0.06).withRotation(Quat.fromEuler("XYZ", 0, 0, 0.42))}>
                  <Cuboid half_size={[0.36, 0.014, 0.15]} />
                  <StandardMaterial base_color="#3a3a40" metallic={0.5} perceptual_roughness={0.35} />
                </Mesh3d>
              </Entity>
            );
          })}
          <Mesh3d transform={Transform.fromXyz(0, 0, 0.06).withRotation(FACE)}>
            <Cylinder radius={0.7} half_height={0.16} />
            <StandardMaterial base_color="#1d1d21" metallic={0.7} perceptual_roughness={0.28} emissive={glowOf(mode.accent, 0.05 * mode.glow)} />
          </Mesh3d>
          {/* a mark on the hub so the spin reads at low speed */}
          <Mesh3d transform={Transform.fromXyz(0.42, 0, 0.23)}>
            <Cuboid half_size={[0.16, 0.035, 0.01]} />
            <StandardMaterial base_color={mode.accent} emissive={glowOf(mode.accent, 0.8 * mode.glow)} />
          </Mesh3d>
        </Entity>
        {/* shroud: the accent ring, pulsing with the mode */}
        <Mesh3d transform={Transform.fromXyz(0, 0, 0.06).withRotation(RING)}>
          <Torus major_radius={1.62} minor_radius={0.045} />
          <StandardMaterial base_color={mode.accent} perceptual_roughness={0.4} emissive={glowOf(mode.accent, ring)} />
        </Mesh3d>
        <Mesh3d transform={Transform.fromXyz(0, 0, -0.1).withRotation(RING)}>
          <Torus major_radius={1.86} minor_radius={0.014} />
          <StandardMaterial base_color="#34343a" perceptual_roughness={0.6} emissive={glowOf(mode.accent, 0.4 * ring * pulse)} />
        </Mesh3d>
      </Entity>
    </AbsoluteFill>
  );
}

registerRoot(() => (
  <>
    {MODES.map((m) => (
      <Composition key={m.id} id={"mode-" + m.id} component={() => <Rotor mode={m} />} width={640} height={360} fps={FPS} durationInFrames={LOOP} />
    ))}
  </>
));
