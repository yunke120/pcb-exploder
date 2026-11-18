// 图纸 PDF 页边距配置（前端侧）。
//
// 配置来源优先级（Go 版）：
//   1. Go 服务端 /api/config/margins —— 读取 exe 旁 pdf-config.json（移植自 electron 主进程）
//   2. 内置默认值
//
// 四个数值的单位是 PDF 用户空间坐标（pt，1pt = 1/72 英寸 ≈ 0.3528mm），
// 含义是「在固定画幅的页面上，于四周预留出的留白带宽度」——图形据此内缩缩放。

export interface PdfMargins {
  top: number
  bottom: number
  left: number
  right: number
}

/** 默认留白（pt）：四向各 8pt ≈ 2.82mm */
export const DEFAULT_MARGIN_PT = 8

export const DEFAULT_MARGINS: PdfMargins = {
  top: DEFAULT_MARGIN_PT,
  bottom: DEFAULT_MARGIN_PT,
  left: DEFAULT_MARGIN_PT,
  right: DEFAULT_MARGIN_PT,
}

/** 把任意输入规整为非负有限数（pt），非法值回退到默认 */
function normalize(v: unknown, fallback: number): number {
  const n = typeof v === 'number' ? v : typeof v === 'string' ? parseFloat(v) : NaN
  if (!Number.isFinite(n) || n < 0) return fallback
  return n
}

/** 把部分/未知结构规整为完整边距对象 */
export function normalizeMargins(input: unknown): PdfMargins {
  const src = (input ?? {}) as Record<string, unknown>
  // 兼容 { margins: {...} } 包裹写法
  const flat = (src.margins ?? src) as Record<string, unknown>
  return {
    top: normalize(flat.top, DEFAULT_MARGINS.top),
    bottom: normalize(flat.bottom, DEFAULT_MARGINS.bottom),
    left: normalize(flat.left, DEFAULT_MARGINS.left),
    right: normalize(flat.right, DEFAULT_MARGINS.right),
  }
}

/**
 * 读取 PDF 边距配置。任何失败都回退到默认值，绝不阻断导出。
 * 返回实际生效的边距（pt）。
 */
export async function loadPdfMargins(): Promise<PdfMargins> {
  try {
    const resp = await fetch('/api/config/margins', { cache: 'no-store' })
    if (resp.ok) return normalizeMargins(await resp.json())
  } catch (e) {
    console.warn('读取 pdf-config 失败，回退默认边距：', e)
  }
  return { ...DEFAULT_MARGINS }
}
