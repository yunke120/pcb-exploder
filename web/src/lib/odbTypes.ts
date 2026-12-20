// ODB++ 解析结果的类型定义 —— 与 Go 后端 internal/odb/types.go 的 JSON 契约对齐。
// 后端已完成解析（原 odb.ts 的解析逻辑直译为 Go），前端只消费几何数据。

import type { LayerMeta } from './layers'
import type { Net } from './nets'
import type { ViewBox } from './geometry'

export type OdbSymKind = 'rect' | 'round' | 'oval' | 'oct' | 'donut' | 'square' | 'unknown'

export interface OdbSymbol {
  kind: OdbSymKind
  w: number // mm
  h: number // mm
  r?: number // 圆角半径 mm（rect）
  d?: number // 直径 mm（round/donut）
  inner?: number // 内径 mm（donut）
  /** 符号自身旋转角度（度，逆时针为正）；未带后缀时省略 */
  rot?: number
}

export type OdbFeatKind = 'pad' | 'line' | 'arc' | 'surface'

export interface OdbContour {
  type: 'I' | 'H'
  points: number[][] // [x,y] mm; nested contours use even-odd fill
}

export interface OdbCopperComponent {
  index: number
  contours: OdbContour[]
  netName?: string
  netNames?: string[]
  netConflict?: boolean
  netAssignmentSource?: string
}

export interface OdbFeature {
  kind: OdbFeatKind
  symbol: number
  polarity: 'P' | 'N'
  x?: number
  y?: number
  x1?: number
  y1?: number
  x2?: number
  y2?: number
  cx?: number
  cy?: number
  rotation?: number
  mirror?: boolean
  arcCw?: boolean
  dcode?: number
  attributes?: Record<string, string>
  drillType?: string
  poly?: number[][] // 外轮廓点 [x,y] mm
  holes?: number[][][] // 旧版内孔轮廓（兼容）
  contours?: OdbContour[] // 完整 Surface 轮廓：多岛、孔及任意嵌套层级
  geometryIncomplete?: boolean // true 表示部分轮廓无效或未支持
}

export interface OdbLayer {
  name: string
  type: string
  row: number | null
  polarity: 'POSITIVE' | 'NEGATIVE'
  startName?: string
  endName?: string
  addType?: string
  attributes?: Record<string, string>
  meta: LayerMeta
  symbols: Record<number, OdbSymbol>
  features: OdbFeature[]
  vb: ViewBox
  /** ODB++ 数据中 #Layer_Color 定义的颜色（#RRGGBB）；未定义时省略 */
  color?: string
  /** 铜层重建出的网络（含真实网名）；非铜层省略 */
  nets?: Net[]
  copperContours?: OdbContour[]
  copperComponents?: OdbCopperComponent[]
  copperGeometryReconstructed?: boolean
  copperGeometryApproximate?: boolean
  copperGeometryError?: string
  netAssignmentSource?: 'eda-fid' | 'netlist-seed' | 'eda-pln-fid-l'
}

export interface OdbDesign {
  layers: OdbLayer[]
  profile?: ViewBox
  /** 完整 step profile 轮廓，供服务端 DRC 爬电路径/板边分析使用 */
  profileContours?: OdbContour[]
  profileGeometryIncomplete?: boolean
  edaDataWarnings?: string[]
  netNames: string[]
  viaLinks?: ViaConnection[]
  shortCircuits?: ShortCircuit[]
}

export interface ViaPadRef {
  layerName: string
  featureIndex: number
  componentIndex?: number
  netName?: string
  netNames?: string[]
}
export interface ViaConnection {
  drillLayer: string
  drillType: string
  x: number
  y: number
  startLayer: string
  endLayer: string
  pads: ViaPadRef[]
  holeNetNames?: string[]
}
export interface ShortCircuit {
  drillLayer: string
  x: number
  y: number
  netNames: string[]
  pads: ViaPadRef[]
}
