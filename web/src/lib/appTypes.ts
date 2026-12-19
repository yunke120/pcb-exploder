// 应用层共享类型与纯函数（对应原 App.tsx 顶部的类型与工具函数）。

import type * as THREE from 'three'
import type { LayerMeta } from './layers'
import type { Net } from './nets'
import type { ViewBox } from './geometry'
import type { OdbLayer } from './odbTypes'

/** 侧栏图层条目（含渲染产物纹理） */
export interface LayerItem {
  id: string
  name: string
  meta: LayerMeta
  vb?: ViewBox
  texture?: THREE.Texture
  /** ODB++ 解析结果（图元 + 符号），用于网络高亮与 PDF 导出 */
  odb?: OdbLayer
  /** 该层识别出的网络列表 */
  nets?: Net[]
}

/** 跨层合并后的网络：同一显式网名（如 AGND）分布于多层时归并为一条 */
export interface MergedNetMember {
  layerId: string
  netId: number
  layerName: string
  primCount: number
}
export interface MergedNet {
  name: string
  members: MergedNetMember[]
  /** 跨层图元总数，用于排序与展示 */
  totalCount: number
}

/** 单网络最小铜宽在 3D 视图中的位置标记 */
export interface WidthMark {
  layerId: string
  width: number
  x: number
  y: number
  kind: string
}

/** 用于 3D 视图中标注最小间距的结果（含两网络各自的颜色） */
export interface SpacingMark {
  layerId: string
  distance: number
  pA: [number, number]
  pB: [number, number]
  colorA: string
  colorB: string
}

/** 预置的“优选”高亮色（深色背景 + 叠加混合下清晰可辨），优先用于前若干个网络 */
const NET_PALETTE = [
  '#ff5d8f', // 粉红
  '#ffd166', // 金黄
  '#06d6a0', // 青绿
  '#4cc9f0', // 天蓝
  '#b388ff', // 紫
  '#ff9f1c', // 橙
  '#f15bb5', // 品红
  '#9ef01a', // 黄绿
  '#ef476f', // 红
  '#00bbf9', // 蓝
  '#fb8500', // 琥珀
  '#80ffdb', // 浅青
  '#c1121f', // 深红
  '#7ae582', // 绿
  '#e0aaff', // 浅紫
  '#ffadad', // 浅粉
]

/** FNV-1a 字符串哈希，用于把网络 key 稳定映射到配色槽位 */
function hashStr(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

/** HSL → #RRGGBB（仅用于超出预置板时按需生成，保证色相均匀分布） */
function hslToHex(h: number, s: number, l: number): string {
  h = ((h % 360) + 360) % 360
  s /= 100
  l /= 100
  const c = (1 - Math.abs(2 * l - 1)) * s
  const x = c * (1 - Math.abs(((h / 60) % 2) - 1))
  const m = l - c / 2
  let r = 0
  let g = 0
  let b = 0
  if (h < 60) [r, g, b] = [c, x, 0]
  else if (h < 120) [r, g, b] = [x, c, 0]
  else if (h < 180) [r, g, b] = [0, c, x]
  else if (h < 240) [r, g, b] = [0, x, c]
  else if (h < 300) [r, g, b] = [x, 0, c]
  else [r, g, b] = [c, 0, x]
  const to = (v: number) =>
    Math.round((v + m) * 255)
      .toString(16)
      .padStart(2, '0')
  return `#${to(r)}${to(g)}${to(b)}`
}

/** 由槽位序号得到颜色：前若干用预置板，超出后用黄金角色相生成，确保互不相同 */
function colorFromIndex(i: number): string {
  if (i < NET_PALETTE.length) return NET_PALETTE[i]
  const hue = ((i - NET_PALETTE.length) * 137.508) % 360
  return hslToHex(hue, 90, 62)
}

/**
 * 为当前选中的多个网络分配互不相同的颜色。
 * 槽位数 = max(预置板长度, 选中数)，按哈希升序分配并线性探测避让，
 * 并在颜色层面去重，保证“当前选中集内颜色互异”，且单个网络在增删其他网络时颜色尽量稳定。
 */
export function assignNetColors(keys: string[]): Record<string, string> {
  const size = Math.max(NET_PALETTE.length, keys.length, 1)
  const withHash = keys.map((k) => ({ k, h: hashStr(k) }))
  withHash.sort((a, b) => a.h - b.h)
  const used = new Set<number>()
  const usedColors = new Set<string>()
  const res: Record<string, string> = {}
  for (const { k, h } of withHash) {
    let idx = h % size
    let guard = 0
    while ((used.has(idx) || usedColors.has(colorFromIndex(idx))) && guard <= size) {
      idx = (idx + 1) % size
      guard++
    }
    used.add(idx)
    const col = colorFromIndex(idx)
    usedColors.add(col)
    res[k] = col
  }
  return res
}

/**
 * 将选中的网络 key 解析为若干 {layer, net} 实例。
 * 显式网络名（如 AGND）会展开到所有含该名的铜层；非显式（合成 Net N）仅单层单网。
 */
export function resolveSelectedKey(
  key: string,
  items: LayerItem[],
): { layer: LayerItem; net: Net }[] {
  const out: { layer: LayerItem; net: Net }[] = []
  if (key.includes('::')) {
    const sep = key.indexOf('::')
    const layerId = key.slice(0, sep)
    const netId = Number(key.slice(sep + 2))
    const layer = items.find((i) => i.id === layerId)
    const net = layer?.nets?.find((n) => n.id === netId)
    if (layer && net) out.push({ layer, net })
  } else {
    for (const layer of items) {
      if (!layer.nets) continue
      for (const net of layer.nets) {
        if (net.explicit && net.name === key) out.push({ layer, net })
      }
    }
  }
  return out
}

/** Cross-layer short-circuit marker placed on each copper layer touched by the via. */
export interface ShortCircuitMark {
  layerId: string
  x: number
  y: number
  label: string
}
