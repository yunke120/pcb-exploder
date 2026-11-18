// 与 Go 后端通信：把拖入的 ODB++ 数据上传到 /api/odb/parse，
// 由 Go 完成解压与解析（原 React 版在浏览器内用 jszip + TS 解析）。

import JSZip from 'jszip'
import type { OdbDesign } from './odbTypes'

/** 拖入项：file 为浏览器 File 对象，path 为相对路径（目录拖入）或文件名 */
export interface DroppedItem {
  file: File
  path: string
}

/**
 * 把拖入项整理为 multipart 上传：
 * - 单个 zip → 'file' 字段，由后端解压；
 * - 目录 / 零散文件 / 混合与多 zip 场景 → 前端先用 jszip 展开 zip，
 *   统一以 'files' 字段（filename = 相对路径）上传。
 */
export async function parseOdbRemote(dropped: DroppedItem[]): Promise<OdbDesign> {
  const fd = new FormData()
  const zips = dropped.filter((d) => /\.zip$/i.test(d.file.name))
  if (dropped.length === 1 && zips.length === 1) {
    fd.append('file', dropped[0].file, dropped[0].file.name)
  } else {
    for (const d of dropped) {
      if (/\.zip$/i.test(d.file.name)) {
        const zip = await JSZip.loadAsync(await d.file.arrayBuffer())
        for (const [path, entry] of Object.entries(zip.files)) {
          if (!entry.dir) {
            // zip 条目是异步内容，逐条 await 后以相对路径追加
            const buf = await entry.async('arraybuffer')
            fd.append('files', new Blob([buf]), path.replace(/\\/g, '/'))
          }
        }
      } else {
        fd.append('files', d.file, d.path.replace(/\\/g, '/'))
      }
    }
  }

  const resp = await fetch('/api/odb/parse', { method: 'POST', body: fd })
  const data: unknown = await resp.json().catch(() => null)
  if (!resp.ok) {
    const msg =
      data && typeof data === 'object' && 'error' in data
        ? String((data as { error: unknown }).error)
        : `解析请求失败（HTTP ${resp.status}）`
    throw new Error(msg)
  }
  return data as OdbDesign
}
