// three.js 场景管理器 —— 对应原 ExplosionView.tsx（react-three-fiber + drei）的命令式实现。
//
// 原版用到的 r3f/drei 能力非常浅（Canvas + OrbitControls + Html 标签），这里用原生
// three.js 等价实现：WebGLRenderer(alpha) + OrbitControls(阻尼) + 手动投影的 DOM 标签。
// 场景内容（各层平面/叠加层/间距标注）在 update() 中整体重建 —— 图层数量级 <20，
// 重建成本可忽略，换来与声明式渲染一致的正确性。

import * as THREE from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import type { GlobalBox } from '../lib/geometry'
import type { LayerItem, SpacingMark, WidthMark, ShortCircuitMark } from '../lib/appTypes'

export type ViewMode = 'exploded' | 'flat'

export interface SceneState {
  items: LayerItem[]
  aspect: number
  explosion: number
  showLabels: boolean
  overlays: Record<string, THREE.Texture>
  g?: GlobalBox
  marks: SpacingMark[]
  widthMarks: WidthMark[]
  shortMarks: ShortCircuitMark[]
  viewMode: ViewMode
}

export interface BoardScene {
  update(state: SceneState): void
  dispose(): void
}

const BASE_SPACING = 0.07

/** 平面展开网格参数 */
const FLAT_GAP = 0.22
const FLAT_TARGET = 2.4

/** 每个可见图层在 3D 世界中的位置与缩放 */
interface Placement {
  x: number
  y: number
  z: number
  scale: number
}

/** 爆炸展开：各层沿 Z 轴等距展开 */
function explodedPlacements(n: number, spacing: number): Placement[] {
  return Array.from({ length: n }, (_, i) => ({
    x: 0,
    y: 0,
    z: (i - (n - 1) / 2) * spacing,
    scale: 1,
  }))
}

/** 平面展开：各层在 XY 平面内按网格铺开，单层保持原有宽高比 */
function flatPlacements(n: number, planeW: number, planeH: number): Placement[] {
  const cols = Math.ceil(Math.sqrt(n))
  const rows = Math.ceil(n / cols)
  const scale = Math.max(
    0.05,
    Math.min(
      (FLAT_TARGET - (cols - 1) * FLAT_GAP) / (cols * planeW),
      (FLAT_TARGET - (rows - 1) * FLAT_GAP) / (rows * planeH),
      1,
    ),
  )
  const cw = planeW * scale
  const ch = planeH * scale
  const gw = cols * cw + (cols - 1) * FLAT_GAP
  const gh = rows * ch + (rows - 1) * FLAT_GAP
  const out: Placement[] = []
  for (let i = 0; i < n; i++) {
    const col = i % cols
    const row = Math.floor(i / cols)
    out.push({
      x: -gw / 2 + col * (cw + FLAT_GAP) + cw / 2,
      y: gh / 2 - row * (ch + FLAT_GAP) - ch / 2,
      z: 0,
      scale,
    })
  }
  return out
}

/** 板坐标(mm) → 该层平面局部 3D 坐标（与渲染管线同一映射，保证对齐） */
function boardToPlane(
  bx: number,
  by: number,
  g: GlobalBox,
  planeW: number,
  planeH: number,
): { x: number; y: number } {
  return {
    x: ((bx - g.minX) / g.w) * planeW - planeW / 2,
    y: ((by - g.minY) / g.h) * planeH - planeH / 2,
  }
}

/** 手动投影的 DOM 标签（drei Html 的等价物） */
interface LabelEntry {
  pos: THREE.Vector3
  el: HTMLDivElement
  center: boolean
  /** 屏幕像素偏移（用于让标签避开标记点） */
  offsetY?: number
}

function makeLabelEl(center: boolean): HTMLDivElement {
  const el = document.createElement('div')
  el.style.position = 'absolute'
  el.style.top = '0'
  el.style.left = '0'
  el.style.willChange = 'transform'
  el.style.pointerEvents = 'none'
  if (center) el.dataset.center = '1'
  return el
}

export function createBoardScene(host: HTMLElement): BoardScene {
  const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true })
  renderer.setPixelRatio(window.devicePixelRatio)
  renderer.setSize(host.clientWidth || 800, host.clientHeight || 600)
  renderer.domElement.style.display = 'block'
  renderer.domElement.style.width = '100%'
  renderer.domElement.style.height = '100%'
  host.appendChild(renderer.domElement)

  // 标签层：叠在画布上方，不拦截鼠标（拖拽旋转仍作用于 canvas）
  const labelLayer = document.createElement('div')
  Object.assign(labelLayer.style, {
    position: 'absolute',
    inset: '0',
    overflow: 'hidden',
    pointerEvents: 'none',
  } satisfies Partial<CSSStyleDeclaration>)
  host.appendChild(labelLayer)

  const scene = new THREE.Scene()
  // 近裁剪面取足够小的值：深度放大时相机贴近/穿过图层，仍不会被近裁剪面整屏裁掉
  const camera = new THREE.PerspectiveCamera(
    42,
    (host.clientWidth || 800) / (host.clientHeight || 600),
    0.002,
    1000,
  )
  camera.position.set(1.4, 1.4, 1.2)
  camera.up.set(0, 0, 1)

  const controls = new OrbitControls(camera, renderer.domElement)
  controls.enableDamping = true
  controls.dampingFactor = 0.1
  // 限制最近距离，避免持续滚轮放大把相机推入目标点导致画面消失
  controls.minDistance = 0.05
  // 滚轮以鼠标位置为缩放中心：放大时光标下的图形保持在原位，不会飞到画面外导致“显示消失”
  controls.zoomToCursor = true

  // 光照对 basic material 实际无效果，保留以对齐原版场景
  scene.add(new THREE.AmbientLight(0xffffff, 0.8))
  const dirLight = new THREE.DirectionalLight(0xffffff, 0.6)
  dirLight.position.set(2, 2, 3)
  scene.add(dirLight)

  // 可重建的内容组
  const content = new THREE.Group()
  scene.add(content)

  const labels: LabelEntry[] = []

  function clearContent(): void {
    content.traverse((obj) => {
      const mesh = obj as THREE.Mesh
      if (mesh.geometry) mesh.geometry.dispose()
      const mat = mesh.material
      if (Array.isArray(mat)) mat.forEach((m) => m.dispose())
      else if (mat) mat.dispose()
    })
    for (const l of labels) l.el.remove()
    labels.length = 0
    content.clear()
  }

  /** 组装图层网格与标注（对齐原版 LayerMesh / SpacingMarker） */
  function build(state: SceneState): void {
    const planeW = state.aspect >= 1 ? 1 : state.aspect
    const planeH = state.aspect >= 1 ? 1 / state.aspect : 1

    const ordered = state.items.filter((i) => i.texture).sort((a, b) => a.meta.order - b.meta.order)
    const n = ordered.length
    const spacing = BASE_SPACING * state.explosion
    const placements =
      state.viewMode === 'flat'
        ? flatPlacements(n, planeW, planeH)
        : explodedPlacements(n, spacing)

    ordered.forEach((item, i) => {
      const placement = placements[i]
      if (!placement || !item.texture) return
      const group = new THREE.Group()
      group.position.set(placement.x, placement.y, placement.z)
      group.scale.set(placement.scale, placement.scale, 1)

      // 半透明底板，体现该层的“薄片”范围
      const baseGeo = new THREE.PlaneGeometry(planeW, planeH)
      const baseMat = new THREE.MeshBasicMaterial({
        color: item.meta.color,
        transparent: true,
        opacity: 0.1,
        side: THREE.DoubleSide,
        depthWrite: false,
      })
      group.add(new THREE.Mesh(baseGeo, baseMat))

      // 着色后的图层纹理
      const texGeo = new THREE.PlaneGeometry(planeW, planeH)
      const texMat = new THREE.MeshBasicMaterial({
        map: item.texture,
        transparent: true,
        side: THREE.DoubleSide,
        depthWrite: false,
      })
      const texMesh = new THREE.Mesh(texGeo, texMat)
      texMesh.position.set(0, 0, 0.001)
      group.add(texMesh)

      // 网络高亮（叠加混合）与孤立铜高亮（正常混合，鲜红色覆盖保证醒目）
      const overlayEntries = Object.entries(state.overlays).filter(([k]) =>
        k.startsWith(item.id + '::'),
      )
      overlayEntries.forEach(([key, overlay], k) => {
        const alert = key.endsWith('::__isolated__') || key.endsWith('::__conflict__')
        const geo = new THREE.PlaneGeometry(planeW, planeH)
        const mat = new THREE.MeshBasicMaterial({
          map: overlay,
          transparent: true,
          side: THREE.DoubleSide,
          depthWrite: false,
          blending: alert ? THREE.NormalBlending : THREE.AdditiveBlending,
          toneMapped: false,
        })
        const mesh = new THREE.Mesh(geo, mat)
        mesh.position.set(0, 0, 0.002 + k * 0.0005)
        group.add(mesh)
      })

      // 图层标签（drei Html 的 top-left 锚定样式；原版标签在缩放的 group 内，锚点需同比例缩放）
      if (state.showLabels) {
        const el = makeLabelEl(false)
        el.style.whiteSpace = 'nowrap'
        el.style.fontSize = '11px'
        el.style.fontFamily = 'Georgia, serif'
        el.style.color = '#e8f0f8'
        el.style.background = 'rgba(17,32,47,0.7)'
        el.style.padding = '2px 6px'
        el.style.borderRadius = '4px'
        el.style.borderLeft = `3px solid ${item.meta.color}`
        el.textContent = item.meta.name
        labelLayer.appendChild(el)
        labels.push({
          pos: new THREE.Vector3(
            placement.x + -planeW / 2 * placement.scale,
            placement.y + (planeH / 2 + 0.04) * placement.scale,
            placement.z,
          ),
          el,
          center: false,
        })
      }

      content.add(group)
    })

    // 单网络最小铜宽位置标记（黄色准星 + 宽度标签）
    if (state.g) {
      for (const mark of state.widthMarks) {
        const idx = ordered.findIndex((i) => i.id === mark.layerId)
        if (idx < 0) continue
        const placement = placements[idx]
        if (!placement) continue
        const p = boardToPlane(mark.x, mark.y, state.g, planeW, planeH)
        const wx = placement.x + p.x * placement.scale
        const wy = placement.y + p.y * placement.scale
        const zz = placement.z + 0.004
        const r = 0.014
        const mat = new THREE.MeshBasicMaterial({
          color: '#ffd400',
          transparent: true,
          opacity: 1,
          depthTest: false,
          toneMapped: false,
          side: THREE.DoubleSide,
        })
        const ring = new THREE.Mesh(new THREE.RingGeometry(r * 0.45, r, 16), mat)
        ring.position.set(wx, wy, zz)
        content.add(ring)
        const ch = new THREE.Mesh(new THREE.PlaneGeometry(r * 2.6, r * 0.2), mat)
        ch.position.set(wx, wy, zz + 0.0002)
        content.add(ch)
        const cv = new THREE.Mesh(new THREE.PlaneGeometry(r * 0.2, r * 2.6), mat)
        cv.position.set(wx, wy, zz + 0.0002)
        content.add(cv)
        // 宽度标签
        const el = makeLabelEl(true)
        el.style.whiteSpace = 'nowrap'
        el.style.fontSize = '11px'
        el.style.fontFamily = 'Menlo, Consolas, monospace'
        el.style.fontWeight = '700'
        el.style.color = '#1a1400'
        el.style.background = '#ffd400'
        el.style.padding = '2px 7px'
        el.style.borderRadius = '4px'
        el.style.boxShadow = '0 1px 4px rgba(0,0,0,0.5)'
        el.textContent = `${mark.width.toFixed(3)} mm`
        labelLayer.appendChild(el)
        labels.push({
          pos: new THREE.Vector3(wx, wy, zz + 0.002),
          el,
          center: true,
          offsetY: -18,
        })
      }
    }

    // 跨层短路定位：在涉及的每个铜层上绘制红色准星和网名标签。
    if (state.g) {
      for (const mark of state.shortMarks) {
        const idx = ordered.findIndex((i) => i.id === mark.layerId)
        if (idx < 0) continue
        const placement = placements[idx]
        if (!placement) continue
        const p = boardToPlane(mark.x, mark.y, state.g, planeW, planeH)
        const x = placement.x + p.x * placement.scale
        const y = placement.y + p.y * placement.scale
        const z = placement.z + 0.006
        const mat = new THREE.MeshBasicMaterial({ color: '#ff3030', depthTest: false, toneMapped: false, side: THREE.DoubleSide })
        const ring = new THREE.Mesh(new THREE.RingGeometry(0.009, 0.013, 24), mat)
        ring.position.set(x, y, z)
        content.add(ring)
        const h = new THREE.Mesh(new THREE.PlaneGeometry(0.042, 0.002), mat)
        h.position.set(x, y, z + 0.0002)
        content.add(h)
        const v = new THREE.Mesh(new THREE.PlaneGeometry(0.002, 0.042), mat)
        v.position.set(x, y, z + 0.0002)
        content.add(v)
        const el = makeLabelEl(true)
        el.style.whiteSpace = 'nowrap'
        el.style.fontSize = '10px'
        el.style.fontWeight = '700'
        el.style.color = '#fff'
        el.style.background = '#b71c1c'
        el.style.padding = '2px 6px'
        el.style.borderRadius = '3px'
        el.textContent = mark.label
        labelLayer.appendChild(el)
        labels.push({ pos: new THREE.Vector3(x, y, z + 0.002), el, center: true, offsetY: -20 })
      }
    }

    // 最小间距标注（最近点连线 + 距离标签）
    if (state.g) {
      for (const mark of state.marks) {
        const idx = ordered.findIndex((i) => i.id === mark.layerId)
        if (idx < 0) continue
        const placement = placements[idx]
        if (!placement) continue
        const g = state.g
        const la = boardToPlane(mark.pA[0], mark.pA[1], g, planeW, planeH)
        const lb = boardToPlane(mark.pB[0], mark.pB[1], g, planeW, planeH)
        const a = { x: placement.x + la.x * placement.scale, y: placement.y + la.y * placement.scale }
        const b = { x: placement.x + lb.x * placement.scale, y: placement.y + lb.y * placement.scale }
        const mx = (a.x + b.x) / 2
        const my = (a.y + b.y) / 2
        const len = Math.hypot(b.x - a.x, b.y - a.y)
        const ang = Math.atan2(b.y - a.y, b.x - a.x)
        const zz = placement.z + 0.003
        // 最近点连线（亮红色细线，贴合所在层）
        if (len > 1e-6) {
          const geo = new THREE.PlaneGeometry(len, 0.0012)
          const mat = new THREE.MeshBasicMaterial({
            color: '#ff2b2b',
            transparent: true,
            opacity: 1,
            depthTest: false,
            toneMapped: false,
            side: THREE.DoubleSide,
          })
          const mesh = new THREE.Mesh(geo, mat)
          mesh.position.set(mx, my, zz)
          mesh.rotation.set(0, 0, ang)
          content.add(mesh)
        }
        // 距离标签
        const el = makeLabelEl(true)
        el.style.whiteSpace = 'nowrap'
        el.style.fontSize = '12px'
        el.style.fontFamily = 'Menlo, Consolas, monospace'
        el.style.fontWeight = '600'
        el.style.color = '#ffffff'
        el.style.background = '#ff2b2b'
        el.style.padding = '2px 7px'
        el.style.borderRadius = '4px'
        el.style.boxShadow = '0 1px 4px rgba(0,0,0,0.5)'
        el.textContent = `${mark.distance.toFixed(3)} mm`
        labelLayer.appendChild(el)
        labels.push({ pos: new THREE.Vector3(mx, my, zz + 0.02), el, center: true })
      }
    }
  }

  const projected = new THREE.Vector3()
  function renderFrame(): void {
    controls.update()
    renderer.render(scene, camera)
    const w = renderer.domElement.clientWidth
    const h = renderer.domElement.clientHeight
    for (const l of labels) {
      projected.copy(l.pos).project(camera)
      if (projected.z > 1) {
        l.el.style.display = 'none'
        continue
      }
      l.el.style.display = ''
      const x = (projected.x * 0.5 + 0.5) * w
      const y = (-projected.y * 0.5 + 0.5) * h + (l.offsetY ?? 0)
      // center=false：元素左上角对准锚点（drei Html 默认行为）
      l.el.style.transform = `translate(${x}px, ${y}px)${l.center ? ' translate(-50%, -50%)' : ''}`
    }
  }

  let raf = 0
  const loop = (): void => {
    renderFrame()
    raf = requestAnimationFrame(loop)
  }
  loop()

  const resize = (): void => {
    const w = host.clientWidth
    const h = host.clientHeight
    if (w === 0 || h === 0) return
    renderer.setSize(w, h)
    camera.aspect = w / h
    camera.updateProjectionMatrix()
  }
  const ro = new ResizeObserver(resize)
  ro.observe(host)

  return {
    update(state: SceneState): void {
      clearContent()
      build(state)
      renderFrame()
    },
    dispose(): void {
      cancelAnimationFrame(raf)
      ro.disconnect()
      clearContent()
      controls.dispose()
      renderer.dispose()
      renderer.domElement.remove()
      labelLayer.remove()
    },
  }
}
