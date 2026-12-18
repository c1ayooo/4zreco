import { useEffect, useRef } from 'react'
import type { ForgeAgent, ForgePart } from '@/lib/forge-data'
import { readStagePalette, type StagePalette } from '../palette'
import { FORMS } from './forge-forms'

/**
 * 星核：FORGE 大屏中央的黑洞与吸积盘。
 *
 * 分两层画布：
 * - .gl 是 WebGL：星场、黑洞吸积盘着色器、58 圈轨道线与 1100 粒尘埃；
 * - .fx 是 2D：总线、曲线网与流光画在这里，画在 .gl 之上。
 * 着色器、粒子参数与星核相位动画取自 web/public/agent-display（PolyForm
 * Noncommercial 1.0.0，Required Notice: Copyright (c) 2026 赛博老爸）。
 * 零件点云用原页第一个演示工单的几何（forge-forms.ts），相位表也照原页推进。
 *
 * 两种底色各走一条渲染路线：
 * - 暗色：WebGL 加色混合的深空星核（默认）；
 * - 亮色：加色混合在白底上会洗成一片近白，于是 .gl 只清成纸色，星核改由
 *   2D 层以墨色画（星尘、吸积弧、视界盘），总线与流光改用 multiply 复合，
 *   整块画布读作纸面工程图。没有 WebGL 时同样落在 2D 路线。
 *
 * 坐标系是屏幕像素（画布铺满 .forge-screen），星核中心取 stage 元素中心，
 * 舞台缩放（--s）改变时星核仍然居中。
 */
export interface ForgeCoreProps {
  agents: ForgeAgent[]
  parts: ForgePart[]
  /** 屏幕坐标里的舞台矩形（每次布局后由调用方传入）。 */
  stage: { x: number; y: number; w: number; h: number } | null
  /** 左栏端口 x 与各槽位的中心 y、卡片高度（屏幕坐标）。 */
  leftPorts: { x: number; ys: number[]; hs?: number[] } | null
  /** 右栏端口 x 与各零件的中心 y、卡片高度（屏幕坐标）。 */
  rightPorts: { x: number; ys: number[]; hs?: number[] } | null
  reduced: boolean
}

const ICE = '#9cd0ff'
const HOT = '#ffad5e'
const HOLE = 0.42
const CAM = 5

/** 令牌 hex → WebGL 的 0..1 通道；读不到时按深空画布兜底。 */
function rgb01(color: string): [number, number, number] {
  const s = (color || '').trim()
  if (!s.startsWith('#')) return [0.0196, 0.0275, 0.039]
  const n = s.length === 4 ? parseInt(s[1] + s[1] + s[2] + s[2] + s[3] + s[3], 16) : parseInt(s.slice(1, 7), 16)
  if (!Number.isFinite(n)) return [0.0196, 0.0275, 0.039]
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255]
}

/* ---------------- 矩阵（与 vendored 页同一套列主序） ---------------- */
type Mat3 = [number, number, number, number, number, number, number, number, number]

const mRotX = (a: number): Mat3 => {
  const c = Math.cos(a)
  const s = Math.sin(a)
  return [1, 0, 0, 0, c, s, 0, -s, c]
}
const mRotY = (a: number): Mat3 => {
  const c = Math.cos(a)
  const s = Math.sin(a)
  return [c, 0, -s, 0, 1, 0, s, 0, c]
}
const mMul = (a: Mat3, b: Mat3): Mat3 => {
  const out = new Array(9) as Mat3
  for (let i = 0; i < 3; i += 1) {
    for (let j = 0; j < 3; j += 1) {
      out[i * 3 + j] = a[j] * b[i * 3] + a[3 + j] * b[i * 3 + 1] + a[6 + j] * b[i * 3 + 2]
    }
  }
  return out
}

/* ---------------- 着色器（原样取自 vendored 页） ---------------- */
const PROJ = [
  'uniform vec2 uRes; uniform vec2 uCtr; uniform float uScl; uniform float uCam;',
  'vec2 toScreen(vec3 pv, out float k){ float d = uCam - pv.z; k = uCam / max(d, 0.25); return uCtr + vec2(pv.x, -pv.y) * uScl * k; }',
  'vec4 toClip(vec2 sp){ return vec4(sp.x / uRes.x * 2.0 - 1.0, 1.0 - sp.y / uRes.y * 2.0, 0.0, 1.0); }',
  'mat3 rX(float a){ float c = cos(a), s = sin(a); return mat3(1.0,0.0,0.0, 0.0,c,s, 0.0,-s,c); }',
  'mat3 rY(float a){ float c = cos(a), s = sin(a); return mat3(c,0.0,-s, 0.0,1.0,0.0, s,0.0,c); }',
  'mat3 rZ(float a){ float c = cos(a), s = sin(a); return mat3(c,s,0.0, -s,c,0.0, 0.0,0.0,1.0); }',
].join('\n')

const VS_ORBIT = [
  'precision highp float;',
  'attribute vec4 aOrb; attribute vec2 aMisc;',
  'uniform mat3 uView; uniform float uTime, uDust, uDpr, uHole, uDT, uFlat;',
  PROJ,
  'varying vec3 vC; varying float vA;',
  'void main(){',
  '  float a = aOrb.w + uDust * uDT * aMisc.x;',
  '  vec3 p = vec3(cos(a) * aOrb.z, 0.0, sin(a) * aOrb.z);',
  '  p = rY(uTime * 0.025 * (0.6 + aOrb.x)) * rZ(aOrb.y) * rX(aOrb.x) * p;',
  '  vec3 pv = uView * p;',
  '  float k; vec2 sp = toScreen(pv, k);',
  // 最外圈轨道环压成横向扁带：左右铺满，上下收向中轴。
  '  sp.y = uCtr.y + (sp.y - uCtr.y) * uFlat;',
  '  gl_Position = toClip(sp);',
  '  float occ = (pv.z < 0.0 && length(sp - uCtr) < uHole) ? 0.0 : 1.0;',
  '  float depthF = 0.5 + 0.5 * smoothstep(-2.2, 2.2, pv.z);',
  '  vA = (uDust > 0.5 ? (0.3 + 0.7 * aMisc.y) : aMisc.y) * occ * depthF;',
  '  vC = mix(vec3(0.72, 0.8, 0.9), vec3(0.95, 0.97, 1.0), aMisc.y);',
  '  gl_PointSize = (1.1 + aMisc.y * 2.4) * uDpr * k;',
  '}',
].join('\n')

const VS_STAR = [
  'precision highp float;',
  'attribute vec4 aS;',
  'uniform float uTime, uDpr;',
  'varying vec3 vC; varying float vA;',
  'void main(){',
  '  gl_Position = vec4(aS.x * 2.0 - 1.0, 1.0 - aS.y * 2.0, 0.0, 1.0);',
  '  vA = (0.05 + 0.22 * fract(aS.w * 7.13)) * (0.6 + 0.4 * sin(uTime * (0.4 + fract(aS.w * 3.7)) + aS.w * 50.0));',
  '  vC = vec3(0.78, 0.86, 1.0);',
  '  gl_PointSize = aS.z * uDpr;',
  '}',
].join('\n')

const VS_HOLE = [
  'precision highp float;',
  'attribute vec2 aQ; uniform vec2 uRes; uniform vec2 uCtr; uniform float uHalf; varying vec2 vP;',
  'void main(){ vP = uCtr + aQ * uHalf; gl_Position = vec4(vP.x / uRes.x * 2.0 - 1.0, 1.0 - vP.y / uRes.y * 2.0, 0.0, 1.0); }',
].join('\n')

const FS_HOLE = [
  'precision highp float;',
  'uniform vec2 uCtr; uniform float uR, uTime, uEnergy, uPulse, uWarm, uAlpha; varying vec2 vP;',
  'float sq(float x){ return x * x; }',
  'void main(){',
  '  vec2 q = vP - uCtr; q.y = -q.y;',
  '  float r = length(q) / uR; float ang = atan(q.y, q.x);',
  '  vec3 tint = mix(vec3(0.80, 0.88, 1.0), vec3(1.0, 0.80, 0.62), uWarm);',
  '  float beam = 0.5 + 0.5 * cos(ang - 2.3);',
  '  float glow = exp(-max(r - 1.0, 0.0) * 2.5) * 0.17 * (0.75 + uEnergy * 0.7);',
  '  float s1 = 0.5 + 0.5 * sin(ang * 9.0 + r * 13.0 - uTime * 1.2);',
  '  float s2 = 0.5 + 0.5 * sin(ang * 17.0 - r * 21.0 + uTime * 0.8 + 1.7);',
  '  float band = exp(-sq((r - 1.28) / 0.34));',
  '  float acc = band * (s1 * 0.6 + s2 * 0.4) * 0.11 * (0.6 + uEnergy);',
  '  float ring = exp(-sq((r - 1.0) / 0.02)) * (0.45 + 0.95 * beam) * (0.85 + uEnergy * 0.6);',
  '  float ring2 = exp(-sq((r - 1.05) / 0.07)) * 0.22 * (0.4 + beam);',
  '  float halo = exp(-sq((r - 1.62) / 0.045)) * 0.05;',
  '  float pr = 1.0 + uPulse * 3.6;',
  '  float shock = uPulse > 0.0 ? exp(-sq((r - pr) / (0.05 + uPulse * 0.12))) * (1.0 - uPulse) * 0.55 : 0.0;',
  '  vec3 col = tint * (glow * (0.6 + 0.6 * beam) + acc + ring + ring2 + halo + shock);',
  '  float disc = 1.0 - smoothstep(0.985, 1.0, r);',
  '  vec3 dcol = vec3(0.004, 0.005, 0.008) + tint * 0.035 * smoothstep(0.55, 1.0, r) * beam;',
  '  gl_FragColor = vec4(col * (1.0 - disc) + dcol * disc, disc) * uAlpha;',
  '}',
].join('\n')

const FS_SOFT = [
  'precision mediump float;',
  'varying vec3 vC; varying float vA; uniform float uLine;',
  'void main(){',
  '  float a = vA;',
  '  if (uLine < 0.5) { vec2 q = gl_PointCoord - 0.5; float d = dot(q, q) * 4.0; a *= exp(-d * 3.2) * step(d, 1.0); }',
  '  gl_FragColor = vec4(vC * a, a);',
  '}',
].join('\n')

// 星核点云：14 条旋臂 × 10 条轨道 × 170 粒，绕视界公转；参数与 vendored 页一致，
// 只保留「吸积」形态（零件成形那部分依赖演示工单，本页不用）。
const VS_CORE = [
  'precision highp float;',
  'attribute vec4 aO; attribute vec4 aRA; attribute vec4 aRB; attribute vec4 aRC; attribute vec3 aT; attribute float aPart;',
  'uniform float uTime, uRing, uForm, uExplode, uOrbScale, uDpr, uPt, uFocus, uHole, uHot, uWhole;',
  'uniform mediump float uLine;',
  'uniform mat3 uView, uFormRot;',
  'uniform vec3 uPartOff[10]; uniform vec3 uPartCtr[10]; uniform float uPartSpin[10]; uniform float uPartDone[10]; uniform float uPartHot[10];',
  PROJ,
  'varying vec3 vC; varying float vA;',
  'void main(){',
  '  float s = aO.x + uTime * aO.z;',
  '  float r = aRC.w * (1.0 + aRB.z * sin(aRB.x * s + aRB.y));',
  '  vec3 p = vec3(cos(s) * r, sin(s) * r, aRB.z * 0.9 * sin((aRB.x + 1.0) * s + aRB.y * 1.7));',
  '  float tw = aRB.w * s + aRB.y;',
  '  vec3 n = vec3(cos(s), sin(s), 0.0) * cos(tw) + vec3(0.0, 0.0, 1.0) * sin(tw);',
  '  p += n * aO.y * aRA.w;',
  '  p = rZ(aRA.z) * rY(aRA.y + uTime * aRC.y) * rX(aRA.x + uTime * aRC.x) * p;',
  '  p *= uOrbScale;',
  '  float rr = 1.0 + (aRC.w - 0.89) * 0.55 + aO.y * 0.05;',
  '  vec3 pr = vec3(cos(s) * rr, aO.y * 0.022 + sin(s * 2.0 + uTime * 1.7) * 0.014, sin(s) * rr);',
  '  pr = rX(0.16) * pr;',
  '  int pi = int(aPart + 0.5);',
  '  vec3 ctr = uPartCtr[pi];',
  '  vec3 f = ctr + rY(uPartSpin[pi]) * (aT - ctr) + uPartOff[pi] * uExplode;',
  '  f = uFormRot * f;',
  '  float d = aO.w * 0.35;',
  '  float kr = clamp((uRing - d) / 0.65, 0.0, 1.0); kr = kr * kr * (3.0 - 2.0 * kr);',
  '  float kf = clamp((uForm - d) / 0.65, 0.0, 1.0); kf = kf * kf * (3.0 - 2.0 * kf);',
  '  vec3 pos = mix(mix(p, pr, kr), f, kf);',
  '  float sw = sin(kf * 3.14159) * (0.9 + aO.w * 1.4) + sin(kr * 3.14159) * 0.7;',
  '  pos = rY(sw) * pos * (1.0 + sin(kf * 3.14159) * 0.22 * aO.w);',
  '  vec3 pv = uView * pos;',
  '  float k; vec2 sp = toScreen(pv, k);',
  '  gl_Position = toClip(sp);',
  '  float occ = (pv.z < 0.0 && length(sp - uCtr) < uHole) ? 0.0 : 1.0;',
  '  occ = mix(occ, 1.0, kf);',
  '  float laneC = 1.0 - abs(aO.y);',
  '  vec3 cOrb = mix(mix(vec3(0.52, 0.74, 1.0), vec3(1.0, 0.70, 0.52), aRC.z), vec3(0.95, 0.97, 1.0), laneC * 0.38);',
  '  vec3 cRing = mix(vec3(1.0, 0.84, 0.64), vec3(1.0, 0.97, 0.92), laneC * 0.6);',
  '  float done = uPartDone[pi]; float hot = uPartHot[pi] * (0.86 + 0.14 * sin(uTime * 18.0 + aO.w * 40.0));',
  '  vec3 cForm = mix(vec3(0.44, 0.68, 0.98), vec3(0.80, 0.95, 1.0), done);',
  '  cForm = mix(cForm, vec3(0.74, 0.92, 1.0), uWhole * 0.75);',
  '  cForm = mix(cForm, vec3(1.0, 0.6, 0.26), hot);',
  '  vC = mix(mix(cOrb, cRing, kr), cForm, kf);',
  '  float foc = uFocus < 0.0 ? 1.0 : (abs(aPart - uFocus) < 0.5 ? 1.35 : 0.3);',
  '  float aForm = mix(mix(0.46, 0.82, max(done, hot)), 0.8, uWhole) * foc;',
  '  float aOrb = mix(0.42, 0.55, kr);',
  '  float depthF = 0.62 + 0.38 * clamp(pv.z * 0.6 + 0.5, 0.0, 1.0);',
  '  vA = mix(aOrb, aForm, kf) * occ * depthF;',
  '  if (uLine > 0.5) { float lf = 1.0 - kf; vA *= 0.6 * lf * lf * lf; }',
  '  gl_PointSize = uPt * uDpr * k * (0.75 + aO.w * 0.5) * (1.0 + hot * 0.7 * kf) * mix(1.0, 1.25, kf);',
  '}',
].join('\n')

function seeded(seed: number) {
  let a = seed
  return () => {
    a = (a * 1664525 + 1013904223) % 4294967296
    return a / 4294967296
  }
}

// 与 vendored 页相同的 PRNG（点云旋臂的布局要逐点一致）。
function mulberry32(a: number) {
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const clamp = (n: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, n))
const ease = (t: number) => {
  const c = clamp(t, 0, 1)
  return c * c * (3 - 2 * c)
}
const easeIO = (t: number) => {
  const c = clamp(t, 0, 1)
  return c < 0.5 ? 4 * c * c * c : 1 - Math.pow(-2 * c + 2, 3) / 2
}

export function ForgeCore({ agents, parts, stage, leftPorts, rightPorts, reduced }: ForgeCoreProps) {
  const glRef = useRef<HTMLCanvasElement>(null)
  const fxRef = useRef<HTMLCanvasElement>(null)
  // 动画帧里读最新数据（避免每次数据更新重建 rAF 循环）。
  const dataRef = useRef({ agents, parts, stage, leftPorts, rightPorts, reduced })
  dataRef.current = { agents, parts, stage, leftPorts, rightPorts, reduced }

  useEffect(() => {
    const glCanvas = glRef.current
    const fxCanvas = fxRef.current
    const fxc = fxCanvas && fxCanvas.getContext('2d')
    if (!glCanvas || !fxCanvas || !fxc) return
    let gl: WebGLRenderingContext | null = null
    try {
      gl = glCanvas.getContext('webgl', { antialias: true, alpha: false, premultipliedAlpha: false }) as WebGLRenderingContext | null
    } catch {
      gl = null
    }

    /* ---------- WebGL 初始化 ---------- */
    type Prog = WebGLProgram & { u: Record<string, WebGLUniformLocation | null>; a: Record<string, number> }
    const build = (g: WebGLRenderingContext, vs: string, fs: string): Prog => {
      const make = (type: number, src: string) => {
        const s = g.createShader(type)!
        g.shaderSource(s, src)
        g.compileShader(s)
        if (!g.getShaderParameter(s, g.COMPILE_STATUS)) console.error(g.getShaderInfoLog(s))
        return s
      }
      const p = g.createProgram()! as Prog
      g.attachShader(p, make(g.VERTEX_SHADER, vs))
      g.attachShader(p, make(g.FRAGMENT_SHADER, fs))
      g.linkProgram(p)
      if (!g.getProgramParameter(p, g.LINK_STATUS)) console.error(g.getProgramInfoLog(p))
      p.u = {}
      p.a = {}
      return p
    }

    let P_STAR: Prog | null = null
    let P_HOLE: Prog | null = null
    let P_ORB: Prog | null = null
    let P_CORE: Prog | null = null
    const buf = (g: WebGLRenderingContext, data: Float32Array | Uint16Array, target?: number) => {
      const b = g.createBuffer()!
      g.bindBuffer(target ?? g.ARRAY_BUFFER, b)
      g.bufferData(target ?? g.ARRAY_BUFFER, data, g.STATIC_DRAW)
      return b
    }
    let starBuf: WebGLBuffer | null = null
    let ringBuf: WebGLBuffer | null = null
    let ringMiscBuf: WebGLBuffer | null = null
    let ringIdx: WebGLBuffer | null = null
    let dustBuf: WebGLBuffer | null = null
    let dustMiscBuf: WebGLBuffer | null = null
    let quadBuf: WebGLBuffer | null = null
    let orbitIdxCount = 0
    let dustN = 0
    let starN = 0
    let coreN = 0
    const coreBufs: WebGLBuffer[] = []
    let coreTgt: WebGLBuffer | null = null
    let corePart: WebGLBuffer | null = null

    if (gl) {
      const g = gl
      P_STAR = build(g, VS_STAR, FS_SOFT)
      P_HOLE = build(g, VS_HOLE, FS_HOLE)
      P_ORB = build(g, VS_ORBIT, FS_SOFT)
      P_CORE = build(g, VS_CORE, FS_SOFT)

      const rand = seeded(4242)
      const rings: { ix: number; iz: number; r: number; a: number }[] = []
      const M = 58
      const SEG = 128
      for (let i = 0; i < M; i += 1) {
        rings.push({ ix: (rand() - 0.5) * 1.55, iz: (rand() - 0.5) * 0.95, r: 1.12 + Math.pow(rand(), 0.85) * 1.0, a: 0.1 + rand() * 0.16 })
      }
      const ov = new Float32Array(M * SEG * 4)
      const om = new Float32Array(M * SEG * 2)
      const oi = new Uint16Array(M * SEG * 2)
      let q = 0
      for (let i = 0; i < M; i += 1) {
        for (let j = 0; j < SEG; j += 1) {
          const v = i * SEG + j
          const rg = rings[i]
          ov[v * 4] = rg.ix
          ov[v * 4 + 1] = rg.iz
          ov[v * 4 + 2] = rg.r
          ov[v * 4 + 3] = (j / SEG) * Math.PI * 2
          om[v * 2] = 0
          om[v * 2 + 1] = rg.a
          oi[q++] = v
          oi[q++] = i * SEG + ((j + 1) % SEG)
        }
      }
      ringBuf = buf(g, ov)
      ringMiscBuf = buf(g, om)
      ringIdx = buf(g, oi, g.ELEMENT_ARRAY_BUFFER)
      orbitIdxCount = q

      dustN = 2400
      const dv = new Float32Array(dustN * 4)
      const dm = new Float32Array(dustN * 2)
      for (let i = 0; i < dustN; i += 1) {
        const rg = rings[Math.floor(rand() * M)]
        const a0 = rand() * Math.PI * 2
        const sp = (0.22 + rand() * 0.3) / rg.r
        const br = Math.pow(rand(), 1.6)
        dv[i * 4] = rg.ix
        dv[i * 4 + 1] = rg.iz
        dv[i * 4 + 2] = rg.r
        dv[i * 4 + 3] = a0
        dm[i * 2] = sp
        dm[i * 2 + 1] = br
      }
      dustBuf = buf(g, dv)
      dustMiscBuf = buf(g, dm)

      starN = 900
      const sv = new Float32Array(starN * 4)
      for (let i = 0; i < starN; i += 1) {
        sv[i * 4] = rand()
        sv[i * 4 + 1] = rand()
        sv[i * 4 + 2] = 0.8 + Math.pow(rand(), 4) * 2.2
        sv[i * 4 + 3] = rand()
      }
      starBuf = buf(g, sv)
      quadBuf = buf(g, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]))

      // 星核点云（原页的吸积形态）：14 条旋臂 × 10 条轨道 × 170 粒。
      const TAU = Math.PI * 2
      const RIB = 14
      const LANE = 10
      const PER = 170
      coreN = RIB * LANE * PER
      const oA = new Float32Array(coreN * 4)
      const oB = new Float32Array(coreN * 4)
      const oC = new Float32Array(coreN * 4)
      const oD = new Float32Array(coreN * 4)
      const orb = mulberry32(20261024)
      let i = 0
      for (let r = 0; r < RIB; r += 1) {
        const ex = orb() * TAU
        const ey = orb() * TAU
        const ez = orb() * TAU
        const width = 0.06 + orb() * 0.11
        const f1 = 1 + Math.floor(orb() * 3)
        const ph = orb() * TAU
        const amp = 0.05 + orb() * 0.15
        const tw = (1 + Math.floor(orb() * 2)) * (orb() < 0.5 ? -1 : 1)
        const rx = (orb() - 0.5) * 0.22
        const ry = (orb() - 0.5) * 0.3
        const cm = orb() < 0.42 ? 0.72 + orb() * 0.28 : orb() * 0.3
        const rad = 0.72 + orb() * 0.34
        const flow = (0.16 + orb() * 0.22) * (orb() < 0.5 ? -1 : 1)
        for (let l = 0; l < LANE; l += 1) {
          const lo = (l / (LANE - 1)) * 2 - 1
          for (let k = 0; k < PER; k += 1) {
            oA[i * 4] = (k / PER) * TAU
            oA[i * 4 + 1] = lo
            oA[i * 4 + 2] = flow
            oA[i * 4 + 3] = orb()
            oB[i * 4] = ex
            oB[i * 4 + 1] = ey
            oB[i * 4 + 2] = ez
            oB[i * 4 + 3] = width
            oC[i * 4] = f1
            oC[i * 4 + 1] = ph
            oC[i * 4 + 2] = amp
            oC[i * 4 + 3] = tw
            oD[i * 4] = rx
            oD[i * 4 + 1] = ry
            oD[i * 4 + 2] = cm
            oD[i * 4 + 3] = rad
            i += 1
          }
        }
      }
      coreBufs.push(buf(g, oA), buf(g, oB), buf(g, oC), buf(g, oD))
      coreTgt = buf(g, FORMS[0].tgt)
      corePart = buf(g, FORMS[0].part)
      g.disable(g.DEPTH_TEST)
      g.enable(g.BLEND)
    }

    const U = (p: Prog, n: string) => {
      if (!(n in p.u)) p.u[n] = gl!.getUniformLocation(p, n)
      return p.u[n]
    }
    const attr = (p: Prog, name: string, b: WebGLBuffer | null, size: number) => {
      if (!b) return
      if (!(name in p.a)) p.a[name] = gl!.getAttribLocation(p, name)
      const loc = p.a[name]
      if (loc < 0) return
      gl!.bindBuffer(gl!.ARRAY_BUFFER, b)
      gl!.enableVertexAttribArray(loc)
      gl!.vertexAttribPointer(loc, size, gl!.FLOAT, false, 0, 0)
    }
    const unbind = () => {
      if (!gl) return
      for (let i = 0; i < 8; i += 1) gl.disableVertexAttribArray(i)
    }

    /* ---------- 2D 层（总线 / 曲线网 / 流光 / 标注 / 无 WebGL 时的星核） ---------- */
    // 原页把静态曲线网画在离屏画布上，每帧只贴一张图；流光是每帧更新的彗星。
    const web = document.createElement('canvas')
    const wctx = web.getContext('2d')!
    type Curve = { s1: number[]; s2: number[] | null; f: number; a?: number; p?: number; c?: string }
    type Bus = { x: number; y0: number; y1: number; label: string }
    type Comet = { k: 0 | 1; c: number; t: number; v: number; a?: number; col?: string; hot?: boolean; bf?: boolean }
    type Flake = { x: number; y: number; col: string; t: number; big?: boolean }
    type Ember = { x: number; y: number; vx: number; vy: number; t: number; col: string }
    type Ripple = { x: number; y: number; t: number; col: string; big?: boolean }

    const hexA = (h: string, a: number) => {
      const s = (h || '').trim()
      if (!s.startsWith('#')) return `rgba(156,208,255,${a})`
      const n = s.length === 4 ? parseInt(s[1] + s[1] + s[2] + s[2] + s[3] + s[3], 16) : parseInt(s.slice(1), 16)
      return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${a})`
    }
    const bzPt = (s: number[], t: number): [number, number] => {
      const u = 1 - t
      const a = u * u * u
      const b = 3 * u * u * t
      const c = 3 * u * t * t
      const d = t * t * t
      return [a * s[0] + b * s[2] + c * s[4] + d * s[6], a * s[1] + b * s[3] + c * s[5] + d * s[7]]
    }
    const bzLen = (s: number[]) => {
      let l = 0
      let px = s[0]
      let py = s[1]
      for (let i = 1; i <= 12; i += 1) {
        const p = bzPt(s, i / 12)
        l += Math.hypot(p[0] - px, p[1] - py)
        px = p[0]
        py = p[1]
      }
      return l
    }
    const twoSeg = (s1: number[], s2: number[]): Curve => {
      const l1 = bzLen(s1)
      const l2 = bzLen(s2)
      return { s1, s2, f: l1 / (l1 + l2) }
    }
    const curvePt = (cv: Curve, t: number): [number, number] =>
      cv.s2 && t >= cv.f ? bzPt(cv.s2, (t - cv.f) / (1 - cv.f)) : bzPt(cv.s1, cv.s2 ? t / cv.f : t)
    const endOf = (cv: Curve): [number, number] => {
      const s = cv.s2 ?? cv.s1
      return [s[6], s[7]]
    }
    // 出射方向与目标同侧的切线（原页 tangentAt）。
    const tangentAt = (th: number, toward: number): [number, number] => {
      let tx = -Math.sin(th)
      let ty = Math.cos(th)
      if (Math.abs(tx) < 0.25) {
        if (ty > 0 !== toward > 0) {
          tx = -tx
          ty = -ty
        }
      } else if (tx < 0) {
        tx = -tx
        ty = -ty
      }
      return [tx, ty]
    }
    const pathTwo = (c: CanvasRenderingContext2D, cv: Curve) => {
      const s = cv.s1
      c.moveTo(s[0], s[1])
      c.bezierCurveTo(s[2], s[3], s[4], s[5], s[6], s[7])
      if (cv.s2) {
        const q = cv.s2
        c.bezierCurveTo(q[2], q[3], q[4], q[5], q[6], q[7])
      }
    }

    let curvesIn: Curve[] = []
    let curvesOut: Curve[] = []
    let busIn: Bus | null = null
    let busOut: Bus | null = null
    let inByAgent: number[][] = []
    let outByPart: number[][] = []
    let webKey = ''
    let bs = 1
    // 底色与令牌：主题切换（.dark / data-series）后重读一次，静态曲线网随之重画。
    let paper = !document.documentElement.classList.contains('dark')
    let pal: StagePalette = readStagePalette(getComputedStyle(document.documentElement))
    let themeKey = `${paper ? 'paper' : 'space'}|${document.documentElement.dataset.series ?? ''}`

    const drawBus = (c: CanvasRenderingContext2D, b: Bus, n: number) => {
      const h = b.y1 - b.y0
      c.fillStyle = paper ? hexA(pal.surface, 0.92) : 'rgba(6,8,11,0.88)'
      c.fillRect(b.x - 5 * bs, b.y0 - 6, 10 * bs, h + 12)
      c.strokeStyle = paper ? hexA(pal.ink, 0.26) : 'rgba(170,200,235,0.32)'
      c.lineWidth = 1
      c.strokeRect(b.x - 5 * bs + 0.5, b.y0 - 6 + 0.5, 10 * bs - 1, h + 11)
      const ticks = Math.max(1, Math.floor(h / (5 * bs)))
      for (let i = 0; i <= ticks; i += 1) {
        const yy = b.y0 + (i / ticks) * h
        c.fillStyle = paper
          ? hexA(pal.ink, i % 8 === 0 ? 0.45 : 0.16)
          : i % 8 === 0 ? 'rgba(200,220,245,0.55)' : 'rgba(170,200,235,0.22)'
        c.fillRect(b.x - 3 * bs, yy, (i % 8 === 0 ? 6 : 4) * bs, 1)
      }
      c.font = `500 ${Math.round(8.5 * bs)}px "JetBrains Mono", ui-monospace, monospace`
      c.textAlign = 'center'
      c.fillStyle = paper ? hexA(pal.ink2, 0.85) : 'rgba(170,190,215,0.65)'
      c.fillText(b.label, b.x, b.y0 - 14 * bs)
      c.fillStyle = paper ? hexA(pal.ink3, 0.8) : 'rgba(120,135,155,0.6)'
      c.fillText(`${n} CH`, b.x, b.y1 + 20 * bs)
      c.textAlign = 'start'
    }

    const buildWeb = (st: { x: number; y: number; w: number; h: number }, lp: NonNullable<ForgeCoreProps['leftPorts']>, rp: NonNullable<ForgeCoreProps['rightPorts']>, ags: ForgeAgent[], prts: ForgePart[]) => {
      curvesIn = []
      curvesOut = []
      inByAgent = ags.map(() => [])
      outByPart = prts.map(() => [])
      const rr = mulberry32(77)
      bs = clamp(st.w / 900, 0.7, 1.5)
      const Rh = Math.max(6, Math.min(st.w * 0.2, st.h * 0.27) * HOLE)
      // 线束在星核上的落点压成横向扁椭圆：左右铺开、上下收向中轴。
      const VS = 0.46
      const cx0 = st.x + st.w / 2
      const cy0 = st.y + st.h * 0.52
      const bx = lp.x + 34 * bs
      const b0 = st.y + st.h * 0.25
      const b1 = st.y + st.h * 0.83
      busIn = { x: bx, y0: b0, y1: b1, label: 'STATE IN' }
      const nPer = 44
      const total = Math.max(1, ags.length * nPer - 1)
      // 按落点高度排序后再分通道：线不互相穿插，总线两端自然向中轴收拢。
      const ends: { th: number; re: number; a: number; k: number }[] = []
      ags.forEach((_, i) => {
        for (let k = 0; k < nPer; k += 1) {
          ends.push({ th: Math.PI * (0.62 + 0.76 * rr()), re: Rh * (2.0 + rr() * 0.7), a: i, k })
        }
      })
      ends.sort((p, q) => Math.sin(p.th) * p.re - Math.sin(q.th) * q.re)
      ends.forEach((e, j) => {
        const py = lp.ys[e.a]
        if (py === undefined) return
        const hh = lp.hs?.[e.a] ?? 64
        const px = lp.x + 5 * bs
        const y0 = py + (e.k / (nPer - 1) - 0.5) * hh * 0.62
        const by = b0 + (j / Math.max(1, total)) * (b1 - b0)
        const ex = cx0 + Math.cos(e.th) * e.re
        const ey = cy0 + Math.sin(e.th) * e.re * VS
        const T = tangentAt(e.th, ey - by)
        const d1 = bx - px
        const d2 = ex - bx
        const cv = twoSeg(
          [px, y0, px + d1 * 0.5, y0, bx - d1 * 0.5, by, bx, by],
          [bx, by, bx + d2 * 0.42, by + (ey - by) * 0.45, ex - T[0] * e.re * 0.35, ey - T[1] * e.re * VS * 0.35, ex, ey],
        )
        cv.a = e.a
        inByAgent[e.a].push(curvesIn.length)
        curvesIn.push(cv)
      })
      const ox = rp.x - 34 * bs
      const o0 = st.y + st.h * 0.15
      const o1 = st.y + st.h * 0.86
      busOut = { x: ox, y0: o0, y1: o1, label: 'DISPATCH OUT' }
      const nOut = 18
      const oTot = Math.max(1, prts.length * nOut - 1)
      const splitY = o0 + (o1 - o0) * 0.72
      // 出线同理：按离开星核的高度排序后再分通道，上下收口不穿插。
      const outs: { th: number; re: number; p: number; k: number }[] = []
      prts.forEach((_, i) => {
        for (let k = 0; k < nOut; k += 1) {
          outs.push({ th: Math.PI * (-0.38 + 0.76 * rr()), re: Rh * (2.0 + rr() * 0.7), p: i, k })
        }
      })
      outs.sort((p, q) => Math.sin(p.th) * p.re - Math.sin(q.th) * q.re)
      outs.forEach((e, j) => {
        const py = rp.ys[e.p]
        if (py === undefined) return
        const hh = rp.hs?.[e.p] ?? 64
        const ex2 = rp.x - 2
        const ey2 = py + (e.k / (nOut - 1) - 0.5) * hh * 0.62
        const oy = o0 + (j / Math.max(1, oTot)) * (splitY - o0)
        const sx = cx0 + Math.cos(e.th) * e.re
        const sy = cy0 + Math.sin(e.th) * e.re * VS
        const T2 = tangentAt(e.th, oy - sy)
        const cv = twoSeg(
          [sx, sy, sx + T2[0] * e.re * 0.35, sy + T2[1] * e.re * VS * 0.35, ox - (ox - sx) * 0.42, oy + (sy - oy) * 0.45, ox, oy],
          [ox, oy, ox + (ex2 - ox) * 0.5, oy, ex2 - (ex2 - ox) * 0.5, ey2, ex2, ey2],
        )
        cv.p = e.p
        cv.c = prts[e.p].color
        outByPart[e.p].push(curvesOut.length)
        curvesOut.push(cv)
      })
    }

    const paintWeb = (dpr: number) => {
      const c = wctx
      c.setTransform(1, 0, 0, 1, 0, 0)
      c.clearRect(0, 0, web.width, web.height)
      c.setTransform(dpr, 0, 0, dpr, 0, 0)
      // 亮色纸面用 multiply：加色在白底上不产生墨迹，只有相乘才会把纸压深。
      c.globalCompositeOperation = paper ? 'multiply' : 'lighter'
      c.lineWidth = 0.6
      for (const cv of curvesIn) {
        const col = agsColor(cv.a)
        const e = endOf(cv)
        const g = c.createLinearGradient(cv.s1[0], cv.s1[1], e[0], e[1])
        g.addColorStop(0, hexA(col, 0.24))
        g.addColorStop(0.4, hexA(col, 0.1))
        g.addColorStop(1, paper ? hexA(pal.ink2, 0.08) : 'rgba(215,228,245,0.06)')
        c.strokeStyle = g
        c.beginPath()
        pathTwo(c, cv)
        c.stroke()
      }
      for (const cv of curvesOut) {
        const e = endOf(cv)
        const col = cv.c || ICE
        const g = c.createLinearGradient(cv.s1[0], cv.s1[1], e[0], e[1])
        g.addColorStop(0, hexA(col, 0.05))
        g.addColorStop(0.5, hexA(col, 0.1))
        g.addColorStop(1, hexA(col, 0.28))
        c.strokeStyle = g
        c.beginPath()
        pathTwo(c, cv)
        c.stroke()
      }
      c.globalCompositeOperation = 'source-over'
      if (busIn) drawBus(c, busIn, curvesIn.length)
      if (busOut) drawBus(c, busOut, curvesOut.length)
    }

    // 取 agent 颜色（真实executor标识色，缺省冰蓝）。
    let agsColor = (_i?: number) => ICE
    const setAgentColors = (ags: ForgeAgent[]) => {
      const map = ags.map((a) => a.color || ICE)
      agsColor = (i?: number) => (i === undefined ? ICE : map[i] || ICE)
    }

    const comets: Comet[] = []
    const distill: { t: number; d: number; col: string; o: { c: number; p: number } }[] = []
    const embers: Ember[] = []
    const flakes: Flake[] = []
    const ripples: Ripple[] = []
    const accIn: number[] = []
    const accOut: number[] = []
    let accDel = 0

    const headDot = (c: CanvasRenderingContext2D, x: number, y: number, col: string, a: number, r: number) => {
      c.fillStyle = hexA(col, 0.85 * a)
      c.fillRect(x - r, y - r, r * 2, r * 2)
      c.fillStyle = paper ? hexA(pal.ink, 0.8 * a) : `rgba(255,255,255,${0.95 * a})`
      c.fillRect(x - r * 0.5, y - r * 0.5, r, r)
    }

    const pickOut = (phase: string, active: number) => {
      if (!outByPart.length) return null
      const p = phase === 'build' && active >= 0 && Math.random() < 0.55 ? active : Math.floor(Math.random() * outByPart.length)
      const pool = outByPart[p]
      if (!pool || !pool.length) return null
      return { c: pool[Math.floor(Math.random() * pool.length)], p }
    }

    const spawnComets = (dt: number, phase: string, active: number, ags: ForgeAgent[], prts: ForgePart[], rm: boolean) => {
      const mult = rm ? 0.35 : 1
      const owner = active >= 0 && prts[active] ? ags.findIndex((a) => prts[active].agent !== 'ledger' && a.id.startsWith(prts[active].agent)) : -1
      ags.forEach((ag, i) => {
        const pool = inByAgent[i]
        if (!pool || !pool.length) return
        let rate = 4.5
        if (phase === 'ingest') rate = 14
        else if (phase === 'collapse') rate = 9
        else if (phase === 'build') rate = i === owner ? 18 : 4.5
        else if (phase === 'form' || phase === 'split' || phase === 'assemble') rate = 6
        if (ag.status !== 'TX') rate *= 0.4
        if (accIn[i] === undefined) accIn[i] = Math.random()
        accIn[i] += dt * rate * mult
        while (accIn[i] >= 1) {
          accIn[i] -= 1
          comets.push({ k: 0, c: pool[Math.floor(Math.random() * pool.length)], t: 0, v: 0.3 + Math.random() * 0.22, a: i })
        }
      })
      prts.forEach((prt, i) => {
        const pool = outByPart[i]
        if (!pool || !pool.length) return
        const hotP = phase === 'build' && active === i
        const rate = hotP ? 7 : phase === 'build' || phase === 'assemble' ? 1 : 0.6
        if (accOut[i] === undefined) accOut[i] = Math.random()
        accOut[i] += dt * rate * mult
        while (accOut[i] >= 1) {
          accOut[i] -= 1
          comets.push({ k: 1, c: pool[Math.floor(Math.random() * pool.length)], t: 0, v: 0.42 + Math.random() * 0.25, hot: hotP, col: prt.color })
        }
      })
      // 交付相位：把出线当交付通道，用琥珀色补一层更密的流。
      if (phase === 'deliver' && curvesOut.length) {
        accDel += dt * 14 * mult
        while (accDel >= 1) {
          accDel -= 1
          const c = Math.floor(Math.random() * curvesOut.length)
          comets.push({ k: 1, c, t: 0, v: 0.45 + Math.random() * 0.25, col: HOT })
        }
      }
      if (comets.length > 1400) comets.splice(0, comets.length - 1400)
    }

    const drawComets = (c: CanvasRenderingContext2D, dt: number, phase: string, active: number, rm: boolean) => {
      c.globalCompositeOperation = paper ? 'multiply' : 'lighter'
      c.lineCap = 'round'
      const bsc = Math.max(0.7, bs)
      for (let i = comets.length - 1; i >= 0; i -= 1) {
        const m = comets[i]
        if (m.k === 0) {
          const cv = curvesIn[m.c]
          if (!cv) {
            comets.splice(i, 1)
            continue
          }
          m.t += dt * m.v * (0.62 + m.t * 1.1)
          if (!m.bf && cv.s2 && m.t >= cv.f) {
            m.bf = true
            if (flakes.length < 220) flakes.push({ x: cv.s1[6], y: cv.s1[7], t: 0, col: agsColor(m.a) })
          }
          if (m.t >= 1) {
            comets.splice(i, 1)
            if (!rm && Math.random() < 0.62 && distill.length < 200) {
              const o = pickOut(phase, active)
              if (o) distill.push({ t: 0, d: 0.35 + Math.random() * 0.45, col: agsColor(m.a), o })
            }
            continue
          }
          const a = m.t > 0.9 ? (1 - m.t) * 10 : Math.min(1, m.t * 8)
          const p0 = curvePt(cv, m.t)
          const p1 = curvePt(cv, Math.max(0, m.t - 0.025))
          const p2 = curvePt(cv, Math.max(0, m.t - 0.05))
          c.strokeStyle = hexA(agsColor(m.a), 0.5 * a)
          c.lineWidth = 1
          c.beginPath()
          c.moveTo(p2[0], p2[1])
          c.lineTo(p1[0], p1[1])
          c.lineTo(p0[0], p0[1])
          c.stroke()
          c.fillStyle = paper ? hexA(pal.ink, 0.9 * a) : `rgba(240,246,255,${0.9 * a})`
          c.fillRect(p0[0] - 1, p0[1] - 1, 2, 2)
        } else {
          const cv = curvesOut[m.c]
          if (!cv) {
            comets.splice(i, 1)
            continue
          }
          m.t += dt * m.v * (1.2 - m.t * 0.45)
          const col = m.col || ICE
          if (!m.bf && cv.s2 && m.t >= cv.f) {
            m.bf = true
            if (flakes.length < 220) flakes.push({ x: cv.s1[6], y: cv.s1[7], t: 0, col, big: true })
          }
          if (m.t >= 1) {
            comets.splice(i, 1)
            const e = endOf(cv)
            if (ripples.length < 140) ripples.push({ x: e[0], y: e[1], t: 0, col, big: !!m.hot })
            continue
          }
          const fade = Math.min(1, m.t * 7) * Math.min(1, (1 - m.t) * 9)
          const p0 = curvePt(cv, m.t)
          const p1 = curvePt(cv, Math.max(0, m.t - 0.03))
          const p2 = curvePt(cv, Math.max(0, m.t - 0.06))
          const p3 = curvePt(cv, Math.max(0, m.t - 0.095))
          c.strokeStyle = hexA(col, 0.13 * fade)
          c.lineWidth = 5 * bsc
          c.beginPath()
          c.moveTo(p3[0], p3[1])
          c.lineTo(p2[0], p2[1])
          c.lineTo(p1[0], p1[1])
          c.lineTo(p0[0], p0[1])
          c.stroke()
          c.strokeStyle = hexA(col, 0.8 * fade)
          c.lineWidth = 1.5 * bsc
          c.beginPath()
          c.moveTo(p2[0], p2[1])
          c.lineTo(p1[0], p1[1])
          c.lineTo(p0[0], p0[1])
          c.stroke()
          headDot(c, p0[0], p0[1], col, fade, (m.hot ? 1.6 : 1.2) * bsc)
          if (Math.random() < 0.22 && embers.length < 420) {
            embers.push({ x: p0[0], y: p0[1], vx: (Math.random() - 0.5) * 14, vy: (Math.random() - 0.5) * 14, t: 0, col })
          }
        }
      }
      // 星核里看不到粒子：只在时间上「蒸馏」，到点后从右侧视界边缘冒出来。
      for (let i = distill.length - 1; i >= 0; i -= 1) {
        const ds = distill[i]
        ds.t += dt / ds.d
        if (ds.t < 1) continue
        distill.splice(i, 1)
        comets.push({ k: 1, c: ds.o.c, t: 0, v: 0.42 + Math.random() * 0.25, col: ds.col, hot: phase === 'build' && ds.o.p === active })
      }
      for (let i = embers.length - 1; i >= 0; i -= 1) {
        const em = embers[i]
        em.t += dt / 0.55
        if (em.t >= 1) {
          embers.splice(i, 1)
          continue
        }
        em.x += em.vx * dt
        em.y += em.vy * dt
        c.fillStyle = hexA(em.col, 0.7 * (1 - em.t))
        c.fillRect(em.x - 0.75, em.y - 0.75, 1.5, 1.5)
      }
      // 总线被穿过的位置闪一下。
      for (let i = flakes.length - 1; i >= 0; i -= 1) {
        const fl = flakes[i]
        fl.t += dt / 0.45
        if (fl.t >= 1) {
          flakes.splice(i, 1)
          continue
        }
        const fw = (fl.big ? 11 : 7) * bsc
        if (fl.big) {
          c.strokeStyle = hexA(fl.col, 0.25 * (1 - fl.t))
          c.lineWidth = 5 * bsc
          c.beginPath()
          c.moveTo(fl.x - fw, fl.y)
          c.lineTo(fl.x + fw, fl.y)
          c.stroke()
        }
        c.strokeStyle = hexA(fl.col, 0.9 * (1 - fl.t))
        c.lineWidth = 1.5
        c.beginPath()
        c.moveTo(fl.x - fw, fl.y)
        c.lineTo(fl.x + fw, fl.y)
        c.stroke()
      }
      // 到达工位 / 结果时，端口竖条闪一下。
      for (let i = ripples.length - 1; i >= 0; i -= 1) {
        const rp = ripples[i]
        rp.t += dt / (rp.big ? 0.8 : 0.6)
        if (rp.t >= 1) {
          ripples.splice(i, 1)
          continue
        }
        const al = 1 - rp.t
        c.fillStyle = hexA(rp.col, 0.9 * al)
        c.fillRect(rp.x - 1, rp.y - (rp.big ? 7 : 5) * bsc, 2, (rp.big ? 14 : 10) * bsc)
      }
      c.globalCompositeOperation = 'source-over'
    }

    const rand2 = seeded(77)
    const dust = Array.from({ length: 520 }, () => ({
      x: rand2(),
      y: rand2(),
      r: 0.35 + rand2() * 1.15,
      a: 0.06 + rand2() * 0.32,
      ph: rand2() * Math.PI * 2,
    }))
    let autoYaw = 0
    let dustT = 0
    let raf = 0
    let last = 0

    // 星核展示相位：吸积 → 坍缩成环 → 交付闪光 → 消散回环；不投影人形零件。
    // 这是星核的展示动画，不是账本进度。
    const PHASES = ['ingest', 'collapse', 'deliver', 'dissolve'] as const
    const PDUR: Record<string, number> = { ingest: 6, collapse: 2.2, deliver: 3.4, dissolve: 2.6 }
    let ph = 0
    let pt = 0
    let ring = 0
    let formV = 0
    let explode = 1
    let energy = 0.45
    let warm = 0
    let holeK = 1
    let holeA = 1
    let whole = 0
    let pulse = -1
    let active = -1
    const doneA = new Float32Array(10)
    const hotA = new Float32Array(10)
    const progA = new Float32Array(10)
    const partOff = new Float32Array(30)
    const partCtr = new Float32Array(30)
    const partSpin = new Float32Array(10)

    const draw = (now: number) => {
      raf = requestAnimationFrame(draw)
      if (now - last < 32) return
      const dt = last ? Math.min(0.05, (now - last) / 1000) : 0.016
      last = now
      const { agents: ags, parts: prts, stage: st, leftPorts: lp, rightPorts: rp, reduced: rm } = dataRef.current
      const dpr = Math.min(window.devicePixelRatio || 1, 1.75)
      const w = fxCanvas.clientWidth
      const h = fxCanvas.clientHeight
      if (!w || !h) return
      if (fxCanvas.width !== Math.round(w * dpr)) fxCanvas.width = Math.round(w * dpr)
      if (fxCanvas.height !== Math.round(h * dpr)) fxCanvas.height = Math.round(h * dpr)
      if (gl && (glCanvas.width !== Math.round(w * dpr) || glCanvas.height !== Math.round(h * dpr))) {
        glCanvas.width = Math.round(w * dpr)
        glCanvas.height = Math.round(h * dpr)
      }
      fxc.setTransform(dpr, 0, 0, dpr, 0, 0)
      fxc.clearRect(0, 0, w, h)
      if (!st) return

      const cx = st.x + st.w / 2
      const cy = st.y + st.h * 0.52
      const S = Math.min(st.w * 0.2, st.h * 0.27)
      const t = rm ? 0 : now / 1000
      const busy = ags.filter((a) => a.status === 'TX').length

      // 主题或系列变了：重读令牌，并让静态曲线网按新底色重画。
      const root = document.documentElement
      const nowKey = `${root.classList.contains('dark') ? 'space' : 'paper'}|${root.dataset.series ?? ''}`
      if (nowKey !== themeKey) {
        themeKey = nowKey
        paper = nowKey.startsWith('paper')
        pal = readStagePalette(getComputedStyle(root))
        webKey = ''
      }

      // 星核只做「吸积 → 坍缩成环 → 交付闪一下 → 消散」，不投影人形零件。
      const f = FORMS[0]
      const phase = PHASES[ph]
      const dur = PDUR[phase]
      if (!rm) pt += dt
      if (pt >= dur) {
        pt -= dur
        ph = (ph + 1) % PHASES.length
        if (PHASES[ph] === 'deliver') pulse = 0
      }
      const p = clamp(pt / dur, 0, 1)
      if (phase === 'ingest') {
        ring = 0
        energy = 0.45 + 0.4 * p
        warm = 0
        holeK = 1
        holeA = 1
      } else if (phase === 'collapse') {
        ring = easeIO(p)
        energy = 0.85 + 0.35 * p
        holeK = 1 + 0.12 * ease(p)
        holeA = 1
      } else if (phase === 'deliver') {
        ring = 1
        energy = 1.3 - 0.6 * p
        warm = 0.25 * (1 - p)
        holeA = 0
      } else {
        ring = 0
        energy = 0.6
        warm = 0
        holeK = 1
        holeA = ease((p - 0.35) / 0.65)
      }
      formV = 0
      explode = 0
      whole = 0
      if (pulse >= 0) {
        pulse += dt / 1.6
        if (pulse >= 1) pulse = -1
      }
      const hr = S * HOLE * holeK * dpr

      // 零件锚点/爆炸位移（每帧写 uniform 数组）
      for (let i = 0; i < 10; i += 1) {
        const e = f.ex[i] || [0, 0, 0]
        const a = f.anchors[i] || [0, 0, 0]
        partOff[i * 3] = e[0]
        partOff[i * 3 + 1] = e[1]
        partOff[i * 3 + 2] = e[2]
        partCtr[i * 3] = a[0]
        partCtr[i * 3 + 1] = a[1]
        partCtr[i * 3 + 2] = a[2]
        partSpin[i] = (f.spin[i] || 0) * t * (rm ? 0.3 : 1)
      }

      /* ---------- WebGL：星场 / 黑洞 / 轨道 / 尘埃 ---------- */
      // 亮色纸面不跑加色混合：.gl 只清成纸色，星核交给下面的 2D 墨线。
      if (gl && paper) {
        const g = gl
        const [cr, cg, cb] = rgb01(pal.background)
        g.viewport(0, 0, glCanvas.width, glCanvas.height)
        g.clearColor(cr, cg, cb, 1)
        g.clear(g.COLOR_BUFFER_BIT)
      }
      if (gl && P_STAR && P_HOLE && P_ORB && !paper) {
        const g = gl
        autoYaw += rm ? 0 : dt * 0.07
        dustT += rm ? 0 : dt * (1 + energy * 0.6)
        const VIEW = mMul(mRotX(0.36), mRotY(autoYaw))
        g.viewport(0, 0, glCanvas.width, glCanvas.height)
        g.clearColor(0.0196, 0.0275, 0.039, 1)
        g.clear(g.COLOR_BUFFER_BIT)

        g.blendFunc(g.ONE, g.ONE)
        g.useProgram(P_STAR)
        g.uniform1f(U(P_STAR, 'uTime'), t)
        g.uniform1f(U(P_STAR, 'uDpr'), dpr)
        g.uniform1f(U(P_STAR, 'uLine'), 0)
        attr(P_STAR, 'aS', starBuf, 4)
        g.drawArrays(g.POINTS, 0, starN)
        unbind()

        g.blendFunc(g.ONE, g.ONE_MINUS_SRC_ALPHA)
        g.useProgram(P_HOLE)
        g.uniform2f(U(P_HOLE, 'uRes'), glCanvas.width, glCanvas.height)
        g.uniform2f(U(P_HOLE, 'uCtr'), cx * dpr, cy * dpr)
        g.uniform1f(U(P_HOLE, 'uAlpha'), holeA)
        g.uniform1f(U(P_HOLE, 'uHalf'), hr * 6)
        g.uniform1f(U(P_HOLE, 'uR'), hr)
        g.uniform1f(U(P_HOLE, 'uTime'), t)
        g.uniform1f(U(P_HOLE, 'uEnergy'), energy)
        g.uniform1f(U(P_HOLE, 'uPulse'), pulse)
        g.uniform1f(U(P_HOLE, 'uWarm'), warm)
        attr(P_HOLE, 'aQ', quadBuf, 2)
        g.drawArrays(g.TRIANGLE_STRIP, 0, 4)
        unbind()
        // 视界消失后不再遮挡后方的轨道与点云
        const hrOccl = holeA > 0.5 ? hr : 0

        g.blendFunc(g.ONE, g.ONE)
        g.useProgram(P_ORB)
        g.uniform2f(U(P_ORB, 'uRes'), glCanvas.width, glCanvas.height)
        g.uniform2f(U(P_ORB, 'uCtr'), cx * dpr, cy * dpr)
        g.uniform1f(U(P_ORB, 'uScl'), S * dpr)
        g.uniform1f(U(P_ORB, 'uCam'), CAM)
        g.uniformMatrix3fv(U(P_ORB, 'uView'), false, VIEW)
        g.uniform1f(U(P_ORB, 'uTime'), t)
        g.uniform1f(U(P_ORB, 'uDpr'), dpr)
        g.uniform1f(U(P_ORB, 'uHole'), hrOccl)
        g.uniform1f(U(P_ORB, 'uDT'), dustT)
        g.uniform1f(U(P_ORB, 'uFlat'), 0.42)
        g.uniform1f(U(P_ORB, 'uLine'), 1)
        g.uniform1f(U(P_ORB, 'uDust'), 0)
        attr(P_ORB, 'aOrb', ringBuf, 4)
        attr(P_ORB, 'aMisc', ringMiscBuf, 2)
        g.bindBuffer(g.ELEMENT_ARRAY_BUFFER, ringIdx)
        g.drawElements(g.LINES, orbitIdxCount, g.UNSIGNED_SHORT, 0)
        unbind()
        g.uniform1f(U(P_ORB, 'uDust'), 1)
        g.uniform1f(U(P_ORB, 'uLine'), 0)
        attr(P_ORB, 'aOrb', dustBuf, 4)
        attr(P_ORB, 'aMisc', dustMiscBuf, 2)
        g.drawArrays(g.POINTS, 0, dustN)
        unbind()

        // 点云：吸积旋臂（24k 粒）→ 坍缩成环 → 成形为零件 → 拆解 → 逐件 → 合拢。
        if (P_CORE && coreN > 0) {
          g.useProgram(P_CORE)
          g.uniform2f(U(P_CORE, 'uRes'), glCanvas.width, glCanvas.height)
          g.uniform2f(U(P_CORE, 'uCtr'), cx * dpr, cy * dpr)
          g.uniform1f(U(P_CORE, 'uScl'), S * dpr)
          g.uniform1f(U(P_CORE, 'uCam'), CAM)
          g.uniformMatrix3fv(U(P_CORE, 'uView'), false, VIEW)
          g.uniformMatrix3fv(U(P_CORE, 'uFormRot'), false, new Float32Array(f.rot))
          g.uniform1f(U(P_CORE, 'uTime'), t)
          g.uniform1f(U(P_CORE, 'uRing'), ring)
          g.uniform1f(U(P_CORE, 'uForm'), formV)
          g.uniform1f(U(P_CORE, 'uExplode'), explode)
          g.uniform1f(U(P_CORE, 'uOrbScale'), 1 + Math.sin(t * 1.3) * 0.025 + (energy - 0.6) * 0.05)
          g.uniform1f(U(P_CORE, 'uDpr'), dpr)
          g.uniform1f(U(P_CORE, 'uPt'), w < 760 ? 1.7 : 1.55)
          g.uniform1f(U(P_CORE, 'uFocus'), -1)
          g.uniform1f(U(P_CORE, 'uWhole'), whole)
          g.uniform1f(U(P_CORE, 'uHot'), 0)
          g.uniform1f(U(P_CORE, 'uHole'), hrOccl)
          g.uniform3fv(U(P_CORE, 'uPartOff[0]'), partOff)
          g.uniform3fv(U(P_CORE, 'uPartCtr[0]'), partCtr)
          g.uniform1fv(U(P_CORE, 'uPartSpin[0]'), partSpin)
          g.uniform1fv(U(P_CORE, 'uPartDone[0]'), doneA)
          g.uniform1fv(U(P_CORE, 'uPartHot[0]'), hotA)
          attr(P_CORE, 'aO', coreBufs[0], 4)
          attr(P_CORE, 'aRA', coreBufs[1], 4)
          attr(P_CORE, 'aRB', coreBufs[2], 4)
          attr(P_CORE, 'aRC', coreBufs[3], 4)
          attr(P_CORE, 'aT', coreTgt, 3)
          attr(P_CORE, 'aPart', corePart, 1)
          // 不再投影人形，线框拖影一并去掉：只留点云本身。
          g.uniform1f(U(P_CORE, 'uLine'), 0)
          g.drawArrays(g.POINTS, 0, coreN)
          unbind()
        }
      } else if (!gl || paper) {
        // 无 WebGL：2D 星核（星尘 + 三条吸积弧 + 视界辉光 + 黑盘）。
        // 亮色纸面也走这条：墨色代替加色，星核在冷白底上仍然读得出层次。
        for (const d of dust) {
          const near = clamp(1 - Math.hypot(d.x * w - cx, d.y * h - cy) / (S * 2.4), 0, 1)
          const tw = 0.7 + Math.sin(t * 0.9 + d.ph) * 0.3
          fxc.globalAlpha = d.a * tw * (0.5 + near)
          fxc.fillStyle = paper ? pal.ink : '#cfe3f7'
          fxc.fillRect(d.x * w, d.y * h, d.r, d.r)
        }
        fxc.globalAlpha = 1
        const R = Math.max(40, Math.min(st.w * 0.19, st.h * 0.3))
        const glow = fxc.createRadialGradient(cx, cy, R * 0.2, cx, cy, R * 2.4)
        glow.addColorStop(0, paper ? hexA(pal.primary, 0.16) : 'rgba(156,208,255,0.34)')
        glow.addColorStop(0.35, paper ? hexA(pal.primary, 0.06) : 'rgba(120,170,220,0.12)')
        glow.addColorStop(1, paper ? hexA(pal.background, 0) : 'rgba(5,7,10,0)')
        fxc.fillStyle = glow
        fxc.beginPath()
        fxc.arc(cx, cy, R * 2.4, 0, Math.PI * 2)
        fxc.fill()
        for (let i = 0; i < 3; i += 1) {
          const rot = -0.36 + i * 0.34 + Math.sin(t * 0.12 + i) * 0.02
          const rx = R * (1.55 + i * 0.18)
          const ry = R * (0.34 + i * 0.05)
          fxc.save()
          fxc.translate(cx, cy)
          fxc.rotate(rot)
          const grd = fxc.createLinearGradient(-rx, 0, rx, 0)
          grd.addColorStop(0.35, i === 1
            ? paper ? hexA(pal.actor3, 0.34) : 'rgba(255,173,94,0.34)'
            : paper ? hexA(pal.ink, 0.24) : 'rgba(156,208,255,0.3)')
          grd.addColorStop(0.75, paper ? hexA(pal.ink2, 0.12) : 'rgba(156,208,255,0.1)')
          grd.addColorStop(1, paper ? hexA(pal.ink2, 0) : 'rgba(156,208,255,0)')
          fxc.strokeStyle = grd
          fxc.lineWidth = 1.1
          fxc.beginPath()
          fxc.ellipse(0, 0, rx, ry, 0, Math.PI * (0.06 + i * 0.04), Math.PI * (1.68 + i * 0.05))
          fxc.stroke()
          fxc.restore()
        }
        fxc.fillStyle = paper ? pal.ink : '#04060a'
        fxc.beginPath()
        fxc.arc(cx, cy, R * 0.62, 0, Math.PI * 2)
        fxc.fill()
        fxc.strokeStyle = paper ? hexA(pal.primary, 0.85) : 'rgba(156,208,255,0.9)'
        fxc.lineWidth = 1.2
        fxc.beginPath()
        fxc.arc(cx, cy, R * 0.66, 0, Math.PI * 2)
        fxc.stroke()
      }

      /* ---------- 2D 总线、曲线网与流光 ---------- */
      if (st.w > 2 && lp && rp) {
        setAgentColors(ags)
        const key = [
          Math.round(st.x),
          Math.round(st.y),
          Math.round(st.w),
          Math.round(st.h),
          Math.round(lp.x),
          lp.ys.map((v) => Math.round(v)).join('.'),
          Math.round(rp.x),
          rp.ys.map((v) => Math.round(v)).join('.'),
          dpr,
        ].join('|')
        if (key !== webKey) {
          webKey = key
          web.width = fxCanvas.width
          web.height = fxCanvas.height
          buildWeb(st, lp, rp, ags, prts)
          paintWeb(dpr)
        }
        fxc.drawImage(web, 0, 0, w, h)
        if (!rm) {
          spawnComets(dt, phase, active, ags, prts, rm)
          drawComets(fxc, dt, phase, active, rm)
        }
      }

      if (busy > 0 && (!gl || paper)) {
        fxc.strokeStyle = HOT
        fxc.globalAlpha = 0.16 + Math.min(0.3, busy * 0.03)
        fxc.lineWidth = 1
        fxc.beginPath()
        fxc.arc(cx, cy, S * 0.92, 0, Math.PI * 2)
        fxc.stroke()
        fxc.globalAlpha = 1
      }
    }
    raf = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(raf)
  }, [])

  return (
    <>
      <canvas
        ref={glRef}
        className="gl"
        aria-label="视界熔炉：中央星核演示吸积、坍缩与脉冲，事实与 Token 见底部遥测面板。"
      />
      <canvas ref={fxRef} className="fx" aria-hidden="true" />
    </>
  )
}
