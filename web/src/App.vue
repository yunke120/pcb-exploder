<script setup lang="ts">
// 应用编排 —— 对应原 React 版 App.tsx：状态块一一映射为 ref/computed/watch。
// 解析请求走 Go 后端（lib/remote.ts）；渲染、间距、PDF 导出复用纯 TS 模块。

import { computed, ref, watch } from 'vue'
import DropZone from './components/DropZone.vue'
import LayerPanel from './components/LayerPanel.vue'
import NetPanel from './components/NetPanel.vue'
import ExplosionView from './components/ExplosionView.vue'
import ExportPanel from './components/ExportPanel.vue'
import TechPanel from './components/TechPanel.vue'
import IsolatedPanel from './components/IsolatedPanel.vue'
import { exportLayersPdf, type PdfLayout, type PdfLayer } from './lib/pdfExport'
import { loadPdfMargins } from './lib/pdfConfig'
import { PCB_TECH_PRESETS, ASSEMBLY_TECH_PRESETS, pcbAutoSuggestions } from './lib/tech'
import { compareStackOrder } from './lib/layers'
import { computeGlobalBox, type ViewBox, type GlobalBox } from './lib/geometry'
import { type Net } from './lib/nets'
import type { ShortCircuit, ViaConnection } from './lib/odbTypes'
import { renderOdbToTexture } from './lib/render'
import { parseOdbRemote, type DroppedItem } from './lib/remote'
import { minSpacing, odbNetShapes, type SpacingResult } from './lib/spacing'
import {
  findIsolatedCopper,
  minNetCopperWidth,
  type IsolatedCopperResult,
  type LayerWidthResult,
} from './lib/analysis'
import {
  assignNetColors,
  resolveSelectedKey,
  type LayerItem,
  type MergedNet,
  type SpacingMark,
  type WidthMark,
  type ShortCircuitMark,
} from './lib/appTypes'
import * as THREE from 'three'

// ---- 核心状态（对应 App.tsx 的 useState 五件套） ----
const items = ref<LayerItem[]>([])
const aspect = ref(1)
const explosion = ref(1.4)
const showLabels = ref(true)
/** 视图模式：exploded=沿 Z 轴层叠展开；flat=各层在 XY 平面内网格铺开 */
const viewMode = ref<'exploded' | 'flat'>('exploded')
const visible = ref<Set<string>>(new Set())
const busy = ref(false)
const error = ref<string | null>(null)
// “最新值”镜像：异步回调与导出函数读取，避免闭包过期（对应 itemsRef/gbRef/profileRef）
let itemsRefValue: LayerItem[] = []
let gbValue: GlobalBox | null = null
let profileValue: ViewBox | null = null

// 网络高亮：选中的网络 key 集合（layerId::netId 或显式网名）与对应叠加纹理
const selectedNets = ref<Set<string>>(new Set())
const netOverlays = ref<Record<string, THREE.Texture>>({})
const netColors = computed<Record<string, string>>(() => assignNetColors([...selectedNets.value]))
const FALLBACK_NET_COLOR = '#16f0ff'

// 最小间距计算：仅当恰好选中 2 个网络时有效。
const spacingResults = ref<SpacingResult[]>([])
const spacingPair = ref<[string, string] | null>(null)

// 单网络最小铜宽：仅当恰好选中 1 个网络时可获取（逐层计算并在图中标记位置）。
const widthResults = ref<LayerWidthResult[]>([])
const widthComputed = ref(false)
const shortCircuits = ref<ShortCircuit[]>([])
const viaLinks = ref<ViaConnection[]>([])
const conflictOverlays = ref<Record<string, THREE.Texture>>({})
const shortCircuitMarks = computed<ShortCircuitMark[]>(() => shortCircuits.value.flatMap((s) => s.pads.map((p) => ({ layerId: `odb-${p.layerName}`, x: s.x, y: s.y, label: s.netNames.join(' / ') }))))
const shortCircuitAlerts = computed(() => shortCircuits.value.map((s) => ({ ...s, layers: [...new Set(s.pads.map((p) => p.layerName))] })))
const widthMarks = computed<WidthMark[]>(() =>
  widthResults.value.flatMap((r) =>
    r.hit
      ? [{ layerId: r.layerId, width: r.hit.width, x: r.hit.x, y: r.hit.y, kind: r.hit.kind }]
      : [],
  ),
)

// 孤立铜检查：合成网络（explicit=false）视作孤立铜，人工触发检查后叠加红色高亮。
const ISOLATED_COPPER_COLOR = '#ff1744'
const isolatedResult = ref<IsolatedCopperResult | null>(null)
const isolatedChecking = ref(false)
const isolatedChecked = ref(false)
const isolatedHighlighted = ref(false)
const isolatedOverlays = ref<Record<string, THREE.Texture>>({})
const allOverlays = computed<Record<string, THREE.Texture>>(() => ({
  ...netOverlays.value,
  ...isolatedOverlays.value,
  ...conflictOverlays.value,
}))

// 印制板图 / 组件图技术要求（选择键：自动项 a:<idx>、预置项 p:<idx>）
const pcbAuto = ref<string[]>([])
const pcbSelected = ref<Set<string>>(new Set())
const pcbCustom = ref<string[]>([])
const assemblySelected = ref<Set<string>>(new Set())
const assemblyCustom = ref<string[]>([])
/** 轻提示（如复制成功），自动清除 */
const notice = ref<string | null>(null)

// 选中集合变化时清空旧的单网/双网分析结果
watch(selectedNets, (s) => {
  widthResults.value = []
  widthComputed.value = false
  if (s.size !== 2) {
    spacingResults.value = []
    spacingPair.value = null
  }
})

// 轻提示自动清除（连续提示时重置计时器）
let noticeTimer: number | undefined
watch(notice, (n) => {
  if (noticeTimer !== undefined) clearTimeout(noticeTimer)
  if (!n) return
  noticeTimer = window.setTimeout(() => (notice.value = null), 2500)
})

/** 计算两个选中网络在每一层（两网同时存在）的最小间距 */
function computeSpacing(): void {
  if (selectedNets.value.size !== 2) return
  const keys = [...selectedNets.value]
  const listA = resolveSelectedKey(keys[0], itemsRefValue)
  const listB = resolveSelectedKey(keys[1], itemsRefValue)
  const results: SpacingResult[] = []
  for (const layer of itemsRefValue) {
    if (!layer.nets) continue
    const na = listA.find((m) => m.layer.id === layer.id)
    const nb = listB.find((m) => m.layer.id === layer.id)
    if (!na || !nb) continue // 该层只有其中一个网络 → 不计算
    const shapesA = layer.odb ? odbNetShapes(layer.odb, na.net) : []
    const shapesB = layer.odb ? odbNetShapes(layer.odb, nb.net) : []
    if (shapesA.length === 0 || shapesB.length === 0) continue
    const r = minSpacing(shapesA, shapesB)
    if (r)
      results.push({
        layerId: layer.id,
        layerName: layer.meta.name,
        distance: r.distance,
        pA: r.pA,
        pB: r.pB,
      })
  }
  results.sort((a, b) => a.distance - b.distance)
  spacingResults.value = results
  spacingPair.value = [keys[0], keys[1]]
}

/** 逐层计算选中单个网络的最小铜宽及位置标记 */
function computeMinWidth(): void {
  if (selectedNets.value.size !== 1) return
  const key = [...selectedNets.value][0]
  const results: LayerWidthResult[] = []
  for (const { layer, net } of resolveSelectedKey(key, itemsRefValue)) {
    if (!layer.odb) continue
    results.push({
      layerId: layer.id,
      layerName: layer.meta.name,
      hit: minNetCopperWidth(layer.odb, net),
    })
  }
  widthResults.value = results
  widthComputed.value = true
}

/** 释放孤立铜高亮纹理 */
function disposeConflictOverlays(): void {
  for (const t of Object.values(conflictOverlays.value)) t.dispose()
  conflictOverlays.value = {}
}

function showConflictHighlights(layers: import('./lib/odbTypes').OdbLayer[], g: GlobalBox, asp: number): void {
  disposeConflictOverlays()
  const out: Record<string, THREE.Texture> = {}
  for (const layer of layers) {
    const indices = new Set<number>((layer.nets ?? []).filter((n) => n.conflict).flatMap((n) => n.primitiveIdxs))
    if (indices.size === 0) continue
    try {
      out[`odb-${layer.name}::__conflict__`] = renderOdbToTexture(layer, g, asp, '#ff1744', indices, 2048)
    } catch (e) { console.warn('短路图元高亮失败:', layer.name, e) }
  }
  conflictOverlays.value = out
}

function disposeIsolatedOverlays(): void {
  for (const t of Object.values(isolatedOverlays.value)) t.dispose()
  isolatedOverlays.value = {}
}

/** 为最近一次孤立铜检查结果生成各层高亮叠加纹理 */
function showIsolatedHighlight(): void {
  disposeIsolatedOverlays()
  const res = isolatedResult.value
  const g = gbValue
  if (!res || !g || res.layers.length === 0) {
    isolatedHighlighted.value = false
    return
  }
  const asp = aspect.value || 1
  const out: Record<string, THREE.Texture> = {}
  for (const row of res.layers) {
    const layer = itemsRefValue.find((i) => i.id === row.layerId)
    if (!layer?.odb || !layer.texture) continue
    try {
      out[`${layer.id}::__isolated__`] = renderOdbToTexture(
        layer.odb,
        g,
        asp,
        ISOLATED_COPPER_COLOR,
        new Set(row.indices),
        2048, // 高亮叠加层无需基础纹理的 4096 满分辨率，可明显降低显存与耗时
      )
    } catch (e) {
      console.warn('孤立铜高亮渲染失败:', row.layerName, e)
    }
  }
  isolatedOverlays.value = out
  isolatedHighlighted.value = Object.keys(out).length > 0
}

function clearIsolatedHighlight(): void {
  disposeIsolatedOverlays()
  isolatedHighlighted.value = false
}

function setIsolatedHighlight(on: boolean): void {
  if (on) showIsolatedHighlight()
  else clearIsolatedHighlight()
}

/** 人工检查各铜层是否存在孤立铜，存在则高亮 */
async function runIsolatedCheck(): Promise<void> {
  if (isolatedChecking.value) return
  clearIsolatedHighlight()
  isolatedResult.value = null
  isolatedChecked.value = false
  isolatedChecking.value = true
  // 让出一帧，使按钮先渲染为“正在检查…”再执行同步纹理生成
  await new Promise<void>((resolve) => requestAnimationFrame(() => setTimeout(resolve, 0)))
  try {
    const res = findIsolatedCopper(itemsRefValue)
    isolatedResult.value = res
    isolatedChecked.value = true
    if (res.islands > 0) showIsolatedHighlight()
  } finally {
    isolatedChecking.value = false
  }
}

// 给 3D 视图的标注附上两网络各自的高亮色
const spacingMarks = computed<SpacingMark[]>(() => {
  if (!spacingPair.value || spacingResults.value.length === 0) return []
  const colorA = netColors.value[spacingPair.value[0]] ?? FALLBACK_NET_COLOR
  const colorB = netColors.value[spacingPair.value[1]] ?? FALLBACK_NET_COLOR
  return spacingResults.value.map((r) => ({
    layerId: r.layerId,
    distance: r.distance,
    pA: r.pA,
    pB: r.pB,
    colorA,
    colorB,
  }))
})

// 跨层合并：仅对“显式命名”的网络按名称归并，每个网名只产生一条。
// 以 “Net” 开头的名称（解析器合成的占位名）不参与网络高亮。
const netConflicts = computed(() =>
  items.value.flatMap((layer) =>
    (layer.nets ?? [])
      .filter((net) => net.conflict)
      .map((net) => ({
        layerName: layer.meta.name,
        netNames: net.conflictNetNames ?? [],
        primitiveCount: net.primitiveIdxs.length,
      })),
  ),
)

const mergedNets = computed<MergedNet[]>(() => {
  const byName = new Map<string, MergedNet>()
  for (const layer of items.value) {
    if (!layer.nets || layer.nets.length === 0) continue
    for (const net of layer.nets) {
      if (!net.explicit) continue
      if (/^\s*net/i.test(net.name)) continue
      let m = byName.get(net.name)
      if (!m) {
        m = { name: net.name, members: [], totalCount: 0 }
        byName.set(net.name, m)
      }
      m.members.push({
        layerId: layer.id,
        netId: net.id,
        layerName: layer.meta.name,
        primCount: net.primitiveIdxs.length,
      })
      m.totalCount += net.primitiveIdxs.length
    }
  }
  return [...byName.values()].sort((a, b) => b.totalCount - a.totalCount)
})

// ---- ODB++ 解析（走 Go 后端） ----
async function handleOdb(dropped: DroppedItem[]): Promise<void> {
  const design = await parseOdbRemote(dropped)
  shortCircuits.value = design.shortCircuits ?? []
  viaLinks.value = design.viaLinks ?? []
  const renderable = design.layers.filter((l) => l.meta.renderable && l.features.length > 0)
  if (renderable.length === 0) {
    error.value = 'ODB++ 未解析出可渲染图层，请确认目录结构包含 steps/<step>/layers/<name>/features。'
    return
  }
  const vbs: ViewBox[] = renderable.map((l) => l.vb)
  if (design.profile) vbs.push(design.profile)
  const g = computeGlobalBox(vbs)
  const asp = g.w / g.h || 1
  profileValue = design.profile ?? null

  // 释放旧纹理
  for (const old of itemsRefValue) old.texture?.dispose()
  for (const t of Object.values(netOverlays.value)) t.dispose()
  disposeIsolatedOverlays()
  disposeConflictOverlays()
  isolatedResult.value = null
  isolatedChecking.value = false
  isolatedChecked.value = false
  isolatedHighlighted.value = false
  widthResults.value = []
  widthComputed.value = false

  const withTex: LayerItem[] = renderable.map((l) => ({
    id: `odb-${l.name}`,
    name: l.name,
    meta: l.meta,
    vb: l.vb,
    odb: l,
    texture: renderOdbToTexture(l, g, asp, l.meta.color),
    nets: l.nets,
  }))
  const nonRender: LayerItem[] = design.layers
    .filter((l) => !l.meta.renderable)
    .map((l) => ({ id: `odb-${l.name}`, name: l.name, meta: l.meta, odb: l, nets: l.nets }))

  const finalItems = [...withTex, ...nonRender]
  gbValue = g
  itemsRefValue = finalItems
  items.value = finalItems
  aspect.value = asp
  selectedNets.value = new Set()
  netOverlays.value = {}
  visible.value = new Set(withTex.map((t) => t.id))
  showConflictHighlights(design.layers, g, asp)

  // 技术要求：自动生成建议（印制板图）+ 默认全选预置条目，自定义条目清空
  const copperLayers = design.layers.filter(
    (l) => l.meta.kind === 'topCopper' || l.meta.kind === 'bottomCopper' || l.meta.kind === 'innerCopper',
  ).length
  const auto = pcbAutoSuggestions(g, copperLayers)
  pcbAuto.value = auto
  pcbSelected.value = new Set([...auto.map((_, i) => `a:${i}`), ...PCB_TECH_PRESETS.map((_, i) => `p:${i}`)])
  pcbCustom.value = []
  assemblySelected.value = new Set(ASSEMBLY_TECH_PRESETS.map((_, i) => `p:${i}`))
  assemblyCustom.value = []
}

async function handleFiles(dropped: DroppedItem[]): Promise<void> {
  busy.value = true
  error.value = null
  try {
    await handleOdb(dropped)
  } catch (err) {
    console.error(err)
    error.value = '处理过程中发生错误：' + (err as Error).message
  } finally {
    busy.value = false
  }
}

function toggle(id: string): void {
  const next = new Set(visible.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  visible.value = next
}

function toggleSetItem(prev: Set<string>, id: string): Set<string> {
  const next = new Set(prev)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  return next
}

// 收集当前勾选（可见）的可渲染图层，按堆叠顺序排列为 PdfLayer[]
function collectExportLayers(): PdfLayer[] {
  return itemsRefValue
    .filter((i) => i.odb && i.texture && visible.value.has(i.id))
    .sort((a, b) => a.meta.order - b.meta.order)
    .map((i) => ({ color: i.meta.color, odb: i.odb! }))
}

// 导出当前勾选图层为原生矢量 PDF（无技术要求）
function exportPdf(layout: PdfLayout): void {
  const g = gbValue
  const layers = collectExportLayers()
  if (!g || layers.length === 0) return
  void (async () => {
    try {
      // 边距来自 exe 旁的 pdf-config.json（Go /api/config/margins）
      const margins = await loadPdfMargins()
      await exportLayersPdf(layers, { g, layout, margins })
    } catch (e) {
      console.error('PDF 导出失败:', e)
      error.value = 'PDF 导出失败：' + (e as Error).message
    }
  })()
}

const togglePcb = (id: string): void => {
  pcbSelected.value = toggleSetItem(pcbSelected.value, id)
}
const toggleAssembly = (id: string): void => {
  assemblySelected.value = toggleSetItem(assemblySelected.value, id)
}
const editPcbAuto = (index: number, text: string): void => {
  const next = [...pcbAuto.value]
  next[index] = text
  pcbAuto.value = next
}
const addPcbCustom = (text: string): void => {
  pcbCustom.value = [...pcbCustom.value, text]
}
const removePcbCustom = (idx: number): void => {
  pcbCustom.value = pcbCustom.value.filter((_, i) => i !== idx)
}
const addAssemblyCustom = (text: string): void => {
  assemblyCustom.value = [...assemblyCustom.value, text]
}
const removeAssemblyCustom = (idx: number): void => {
  assemblyCustom.value = assemblyCustom.value.filter((_, i) => i !== idx)
}

// ---- 复制技术要求：仅复制勾选条目（自动 + 预置）+ 全部自定义 ----
async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    ta.remove()
  }
}

function buildPcbCopyText(): string {
  const lines: string[] = []
  pcbAuto.value.forEach((t, i) => {
    if (pcbSelected.value.has(`a:${i}`)) lines.push(t)
  })
  PCB_TECH_PRESETS.forEach((t, i) => {
    if (pcbSelected.value.has(`p:${i}`)) lines.push(t)
  })
  lines.push(...pcbCustom.value)
  return lines.map((t, i) => `${i + 1}. ${t}`).join('\n')
}

function buildAssemblyCopyText(): string {
  const lines: string[] = []
  ASSEMBLY_TECH_PRESETS.forEach((t, i) => {
    if (assemblySelected.value.has(`p:${i}`)) lines.push(t)
  })
  lines.push(...assemblyCustom.value)
  return lines.map((t, i) => `${i + 1}. ${t}`).join('\n')
}

function copyPcb(): void {
  const text = buildPcbCopyText()
  const n = text.split('\n').filter(Boolean).length
  if (n === 0) return
  copyText(text).then(() => {
    notice.value = `已复制 ${n} 条印制板图技术要求`
  })
}

function copyAssembly(): void {
  const text = buildAssemblyCopyText()
  const n = text.split('\n').filter(Boolean).length
  if (n === 0) return
  copyText(text).then(() => {
    notice.value = `已复制 ${n} 条组件图技术要求`
  })
}

const pcbCopyCount = computed(() => {
  let n = pcbCustom.value.length
  pcbAuto.value.forEach((_, i) => {
    if (pcbSelected.value.has(`a:${i}`)) n++
  })
  PCB_TECH_PRESETS.forEach((_, i) => {
    if (pcbSelected.value.has(`p:${i}`)) n++
  })
  return n
})

const assemblyCopyCount = computed(() => {
  let n = assemblyCustom.value.length
  ASSEMBLY_TECH_PRESETS.forEach((_, i) => {
    if (assemblySelected.value.has(`p:${i}`)) n++
  })
  return n
})

// ---- 导出：印制板图 = 全部铜箔层（含负片）；组件图 = 顶/底丝印 ----
// 页序统一按 ODB++ matrix 的 ROW 升序 = 物理叠层从上至下。
const isCopperKind = (k: string) => k === 'topCopper' || k === 'bottomCopper' || k === 'innerCopper'

function exportPcb(): void {
  const g = gbValue
  if (!g) return
  const copper = itemsRefValue
    .filter((i) => i.odb && i.texture && isCopperKind(i.meta.kind))
    .sort((a, b) => compareStackOrder({ row: a.odb!.row ?? NaN, name: a.odb!.name }, { row: b.odb!.row ?? NaN, name: b.odb!.name }))
    // 印制板图为单色工程图纸：所有铜箔层统一黑色绘制
    .map((i) => ({ color: i.meta.color, odb: i.odb!, black: true }))
  if (copper.length === 0) {
    error.value = '未解析到铜箔层，无法导出印制板图'
    return
  }
  void (async () => {
    try {
      const margins = await loadPdfMargins()
      await exportLayersPdf(copper, { g, layout: 'perPage', prefix: '印制板图', margins })
    } catch (e) {
      console.error('印制板图导出失败:', e)
      error.value = '印制板图导出失败：' + (e as Error).message
    }
  })()
}

function exportAssembly(): void {
  const g = gbValue
  if (!g) return
  // 底层丝印镜像（等同 PCB 软件的 V+B 看底面）：
  // 只镜像板框区域内的板面图形，A2 图框与标题栏保持正向可读。
  const region = profileValue ?? undefined
  const silks = itemsRefValue
    .filter((i) => i.odb && i.texture && (i.meta.kind === 'topSilkscreen' || i.meta.kind === 'bottomSilkscreen'))
    .sort((a, b) => compareStackOrder({ row: a.odb!.row ?? NaN, name: a.odb!.name }, { row: b.odb!.row ?? NaN, name: b.odb!.name }))
    .map((i) => {
      const isBottom = i.meta.kind === 'bottomSilkscreen'
      return {
        color: i.meta.color,
        odb: i.odb!,
        ...(isBottom && region ? { mirrorX: true, mirrorRegion: region } : {}),
      }
    })
  if (silks.length === 0) {
    error.value = '未解析到丝印层，无法导出组件图'
    return
  }
  void (async () => {
    try {
      const margins = await loadPdfMargins()
      await exportLayersPdf(silks, { g, layout: 'perPage', prefix: '组件图', margins })
    } catch (e) {
      console.error('组件图导出失败:', e)
      error.value = '组件图导出失败：' + (e as Error).message
    }
  })()
}

const pcbExportLabel = computed(() => {
  const n = items.value.filter((i) => i.texture && isCopperKind(i.meta.kind)).length
  return n > 0 ? `导出印制板图（${n} 层铜箔）` : '导出印制板图'
})
const assemblyExportLabel = computed(() => {
  const n = items.value.filter(
    (i) => i.texture && (i.meta.kind === 'topSilkscreen' || i.meta.kind === 'bottomSilkscreen'),
  ).length
  return n > 0 ? `导出组件图（${n} 层丝印）` : '导出组件图'
})

const visibleItems = computed(() => items.value.filter((i) => i.texture && visible.value.has(i.id)))
const hasRenderable = computed(() => items.value.some((i) => i.texture))

// 选中网络变化时，为每个网络渲染一张专属颜色的高亮叠加纹理。
// cancelled 标志防竞态（对应原 useEffect cleanup）。
watch(
  [selectedNets, netColors, items, aspect],
  (_newVals, _oldVals, onCleanup) => {
    let cancelled = false
    onCleanup(() => {
      cancelled = true
    })
    void (async () => {
      type Req = { oKey: string; layerId: string; net: Net; color: string }
      const requests: Req[] = []
      for (const key of selectedNets.value) {
        const color = netColors.value[key] ?? FALLBACK_NET_COLOR
        if (key.includes('::')) {
          // 非显式（合成）网络：单层单网
          const sep = key.indexOf('::')
          const layerId = key.slice(0, sep)
          const netId = Number(key.slice(sep + 2))
          const layer = itemsRefValue.find((i) => i.id === layerId)
          const net = layer?.nets?.find((n) => n.id === netId)
          if (net) requests.push({ oKey: `${layerId}::${key}`, layerId, net, color })
        } else {
          // 显式网络：按名称展开到所有含该网的铜层，但整体共享同一颜色
          for (const layer of itemsRefValue) {
            if (!layer.nets) continue
            for (const net of layer.nets) {
              if (net.explicit && net.name === key)
                requests.push({ oKey: `${layer.id}::${key}`, layerId: layer.id, net, color })
            }
          }
        }
      }
      if (requests.length === 0) {
        Object.values(netOverlays.value).forEach((t) => t.dispose())
        netOverlays.value = {}
        return
      }
      const g: GlobalBox =
        gbValue ?? computeGlobalBox(itemsRefValue.filter((i) => i.vb).map((i) => i.vb!))
      const asp = aspect.value || 1
      const out: Record<string, THREE.Texture> = {}
      for (const r of requests) {
        const layer = itemsRefValue.find((i) => i.id === r.layerId)
        if (!layer?.vb) continue
        try {
          if (!layer.odb) continue
          out[r.oKey] = renderOdbToTexture(layer.odb, g, asp, r.color, new Set(r.net.primitiveIdxs))
        } catch (e) {
          console.warn('网络高亮渲染失败:', layer.name, e)
        }
      }
      if (cancelled) {
        Object.values(out).forEach((t) => t.dispose())
        return
      }
      Object.values(netOverlays.value).forEach((t) => t.dispose())
      netOverlays.value = out
    })()
  },
)
</script>

<template>
  <div class="app">
    <header class="header">
      <div class="header__brand">
        <h1>PCB 爆炸图查看器</h1>
        <span class="sub">ODB++ Layer Exploder · Go 版</span>
      </div>
      <a href="/drc" class="header__stat" style="text-decoration:none; color:#8dbdff">DRC 审查</a>
      <div v-if="hasRenderable" class="header__stats">
        <span class="header__stat">
          图层 <b>{{ visibleItems.length }}</b
          >/{{ items.filter((i) => i.texture).length }}
        </span>
        <span class="header__stat">
          板框 <b>{{ aspect >= 1 ? '横向' : '纵向' }}</b>
        </span>
      </div>
    </header>

    <div class="workspace">
      <aside class="side">
        <DropZone :busy="busy" @files="handleFiles" />
        <div v-if="error" class="banner banner--error" role="alert">
          <span>{{ error }}</span>
          <button type="button" class="banner__close" aria-label="关闭错误提示" @click="error = null">
            ×
          </button>
        </div>
        <div v-if="notice" class="banner banner--success" role="status">
          <span>{{ notice }}</span>
          <button type="button" class="banner__close" aria-label="关闭提示" @click="notice = null">
            ×
          </button>
        </div>
        <ExportPanel :disabled="visibleItems.length === 0" :count="visibleItems.length" @export="exportPdf" />
        <TechPanel
          :disabled="!hasRenderable"
          :pcb-auto="pcbAuto"
          :pcb-selected="pcbSelected"
          :pcb-custom="pcbCustom"
          :pcb-export-label="pcbExportLabel"
          :pcb-copy-count="pcbCopyCount"
          :assembly-selected="assemblySelected"
          :assembly-custom="assemblyCustom"
          :assembly-export-label="assemblyExportLabel"
          :assembly-copy-count="assemblyCopyCount"
          @pcb-edit-auto="editPcbAuto"
          @pcb-toggle="togglePcb"
          @pcb-add-custom="addPcbCustom"
          @pcb-remove-custom="removePcbCustom"
          @export-pcb="exportPcb"
          @copy-pcb="copyPcb"
          @assembly-toggle="toggleAssembly"
          @assembly-add-custom="addAssemblyCustom"
          @assembly-remove-custom="removeAssemblyCustom"
          @export-assembly="exportAssembly"
          @copy-assembly="copyAssembly"
        />
        <LayerPanel
          :items="items"
          :visible="visible"
          :explosion="explosion"
          :show-labels="showLabels"
          :view-mode="viewMode"
          @toggle="toggle"
          @update:explosion="(v) => (explosion = v)"
          @update:show-labels="(v) => (showLabels = v)"
          @update:view-mode="(v) => (viewMode = v)"
        />
        <NetPanel
          :merged-nets="mergedNets"
          :conflicts="netConflicts"
          :short-circuits="shortCircuitAlerts"
          :via-links="viaLinks"
          :selected="selectedNets"
          :colors="netColors"
          :spacing-results="spacingResults"
          :spacing-computed="spacingPair != null"
          :width-results="widthResults"
          :width-computed="widthComputed"
          @toggle="
            (key) => {
              selectedNets = toggleSetItem(selectedNets, key)
            }
          "
          @clear="selectedNets = new Set()"
          @compute-spacing="computeSpacing"
          @compute-min-width="computeMinWidth"
        />
        <IsolatedPanel
          :disabled="!hasRenderable"
          :checking="isolatedChecking"
          :checked="isolatedChecked"
          :result="isolatedResult"
          :highlighted="isolatedHighlighted"
          @check="runIsolatedCheck"
          @set-highlight="setIsolatedHighlight"
        />
      </aside>

      <main class="main">
        <ExplosionView
          v-if="hasRenderable"
          :items="visibleItems"
          :aspect="aspect"
          :explosion="explosion"
          :show-labels="showLabels"
          :overlays="allOverlays"
          :g="gbValue ?? undefined"
          :marks="spacingMarks"
          :width-marks="widthMarks"
          :short-marks="shortCircuitMarks"
          :view-mode="viewMode"
        />
        <div v-else class="empty-hint">
          <div>拖入 ODB++ 文件夹（或对应的 .zip）</div>
          <div>
            即可将各层以爆炸图形式展开 · 快捷键 <kbd>Enter</kbd> 也可选择文件
          </div>
        </div>
        <div v-if="hasRenderable" class="legend-tag">
          <b>板框比例</b> {{ aspect >= 1 ? '横向' : '纵向' }} · {{ aspect.toFixed(3) }}<br />
          <b>可见图层</b> {{ visibleItems.length }} / {{ items.filter((i) => i.texture).length }}
        </div>
      </main>
    </div>
  </div>
</template>
