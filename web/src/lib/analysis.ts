// 铜分析：单网络最小铜宽统计 + 孤立铜检测。
//
// 最小铜尺寸：走线/圆弧返回线宽，焊盘返回最小外形尺寸；铺铜局部缩颈暂不分析。
// 孤立铜：逐层网络重建后未关联到明确网名、且未被标记为网名冲突的合成铜分组。

import type { LayerItem } from './appTypes'
import type { Net } from './nets'
import type { OdbFeature, OdbLayer, OdbSymbol } from './odbTypes'

export type CopperWidthKind = '走线' | '圆弧' | '焊盘最小尺寸'

export interface NetWidthHit {
  /** 宽度 mm */
  width: number
  kind: CopperWidthKind
  /** 命中图元在 layer.features 中的索引 */
  featureIndex: number
  /** 命中位置（板坐标 mm，用于 3D 标记） */
  x: number
  y: number
}

/** 单层最小铜宽结果（hit=null 表示该层仅有铺铜/不可测图元） */
export interface LayerWidthResult {
  layerId: string
  layerName: string
  hit: NetWidthHit | null
}

/** 焊盘符号的最小铜宽尺寸（mm）；donut 取铜环径向宽度 */
function padMinWidth(sym: OdbSymbol): number | null {
  switch (sym.kind) {
    case 'round':
    case 'unknown':
      return sym.d ?? sym.w
    case 'square':
    case 'rect':
    case 'oval':
    case 'oct':
      return Math.min(sym.w, sym.h)
    case 'donut': {
      const outer = sym.d ?? sym.w
      const inner = sym.inner ?? outer * 0.5
      return (outer - inner) / 2
    }
    default:
      return null
  }
}

/** 计算图元上的代表点（走线取中点、圆弧取弧中点、焊盘取圆心），用于 3D 标记 */
function featurePoint(f: OdbFeature): { x: number; y: number } | null {
  if (f.kind === 'pad' && f.x != null && f.y != null) return { x: f.x, y: f.y }
  if (
    (f.kind === 'line' || f.kind === 'arc') &&
    f.x1 != null &&
    f.y1 != null &&
    f.x2 != null &&
    f.y2 != null
  ) {
    if (f.kind === 'arc' && f.cx != null && f.cy != null) {
      const r = Math.hypot(f.x1 - f.cx, f.y1 - f.cy)
      if (r < 1e-6) return { x: f.x1, y: f.y1 }
      const a1 = Math.atan2(f.y1 - f.cy, f.x1 - f.cx)
      const a2 = Math.atan2(f.y2 - f.cy, f.x2 - f.cx)
      let da = a2 - a1
      while (da > Math.PI) da -= 2 * Math.PI
      while (da < -Math.PI) da += 2 * Math.PI
      const am = a1 + da / 2
      return { x: f.cx + Math.cos(am) * r, y: f.cy + Math.sin(am) * r }
    }
    return { x: (f.x1 + f.x2) / 2, y: (f.y1 + f.y2) / 2 }
  }
  return null
}

/**
 * 单个网络在某一层内的最小图元铜尺寸（含位置）。
 * 走线/圆弧返回实际线宽；焊盘返回最小外形尺寸或 Donut 铜环径向宽度。
 * 焊盘尺寸与走线宽度属于不同物理量，UI 必须明确标注。
 */
export function minNetCopperWidth(layer: OdbLayer, net: Net): NetWidthHit | null {
  const syms = layer.symbols
  let best: NetWidthHit | null = null
  for (const fi of net.primitiveIdxs) {
    const f = layer.features[fi]
    if (!f || f.polarity === 'N') continue
    let width: number | null = null
    let kind: CopperWidthKind
    if (f.kind === 'line' || f.kind === 'arc') {
      const sym = syms[f.symbol]
      if (!sym) continue // 符号缺失时不伪造默认 1 mm 宽度
      width = sym.d ?? Math.min(sym.w, sym.h)
      kind = f.kind === 'line' ? '走线' : '圆弧'
    } else if (f.kind === 'pad' && f.x != null && f.y != null) {
      const sym = syms[f.symbol]
      if (!sym) continue
      width = padMinWidth(sym)
      kind = '焊盘最小尺寸'
    } else {
      continue // 铺铜等面状图元不参与线宽统计
    }
    if (width == null || !Number.isFinite(width) || width <= 0) continue
    if (!best || width < best.width) {
      const pos = featurePoint(f)
      if (!pos) continue
      best = { width, kind, featureIndex: fi, x: pos.x, y: pos.y }
    }
  }
  return best
}

export interface IsolatedCopperLayer {
  layerId: string
  layerName: string
  /** 该层的孤立铜分组（合成网络）数量 */
  islands: number
  /** 该层孤立铜图元在 layer.features 中的索引 */
  indices: number[]
}

export interface IsolatedCopperResult {
  /** 孤立铜分组总数（按层累计） */
  islands: number
  /** 孤立铜图元总数 */
  featureCount: number
  layers: IsolatedCopperLayer[]
}

/**
 * 检查各铜层是否存在未关联网名的合成铜分组（explicit=false 且 conflict=false）。
 * 网名冲突是独立的电气告警，不能误报为孤立铜。
 * 这不是跨层物理孤岛的最终判定；当前结果仅代表解析器逐层重建后的未命名分组。
 * 结果包含每层需高亮的图元索引；铜层以外（无 nets）自动跳过。
 */
export function findIsolatedCopper(items: LayerItem[]): IsolatedCopperResult {
  const layers: IsolatedCopperLayer[] = []
  let islands = 0
  let featureCount = 0
  for (const item of items) {
    if (!item.odb || !item.nets || item.nets.length === 0) continue
    const isoNets = item.nets.filter((n) => !n.explicit && !n.conflict)
    if (isoNets.length === 0) continue
    const idxSet = new Set<number>()
    for (const n of isoNets) for (const i of n.primitiveIdxs) idxSet.add(i)
    if (idxSet.size === 0) continue
    const indices = [...idxSet].sort((a, b) => a - b)
    layers.push({
      layerId: item.id,
      layerName: item.meta.name,
      islands: isoNets.length,
      indices,
    })
    islands += isoNets.length
    featureCount += indices.length
  }
  return { islands, featureCount, layers }
}
