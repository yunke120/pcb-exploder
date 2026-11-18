// golden 对齐数据生成（一次性脚本）：
// 用原 React 版的 parseOdb（D:\007-repos\pcb-exploder\src\lib\odb.ts）
// 解析样例 odb.zip，输出完整 JSON 作为 Go 解析器的对齐基准。
//
// 运行（Node ≥22.7 原生支持 TS 类型剥离）：
//   cd web && node scripts/gen-golden.ts
// 产物：../fixtures/golden.json

import { writeFileSync, mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
import JSZip from 'jszip'
// 通过相对路径直接复用原仓库的解析器（依赖 jszip/three 由 web/node_modules 提供）
import { parseOdb, type FileEntry } from '../../../pcb-exploder/src/lib/odb.ts'

const ZIP = resolve(import.meta.dirname, '../../../pcb-exploder/odb.zip')
const OUT = resolve(import.meta.dirname, '../../fixtures/golden.json')

async function main(): Promise<void> {
  const data = new Uint8Array(await (await import('node:fs/promises')).readFile(ZIP))
  const zip = await JSZip.loadAsync(data)
  const entries: FileEntry[] = []
  zip.forEach((path, entry) => {
    if (!entry.dir) {
      entries.push({ path: path.replace(/\\/g, '/'), bytes: () => entry.async('uint8array') })
    }
  })
  console.error(`样例 zip 条目数: ${entries.length}`)
  const design = await parseOdb(entries)
  mkdirSync(resolve(OUT, '..'), { recursive: true })
  writeFileSync(OUT, JSON.stringify(design), 'utf8')
  console.error(
    `golden 已写入: ${OUT}（${design.layers.length} 层，netNames ${design.netNames.length} 条）`,
  )
}

void main()
