<script setup lang="ts">
// 拖拽/点选入口：递归遍历目录项收集相对路径，向上抛 files 事件。
import { ref } from 'vue'
import type { DroppedItem } from '../lib/remote'

defineProps<{ busy: boolean }>()
const emit = defineEmits<{ (e: 'files', items: DroppedItem[]): void }>()

const over = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)

/** 递归遍历目录项，收集所有文件及其相对路径 */
async function traverse(entry: any, base: string, out: DroppedItem[]): Promise<void> {
  if (entry.isFile) {
    const file: File = await new Promise((res, rej) => entry.file(res, rej))
    out.push({ file, path: base ? `${base}/${entry.name}` : entry.name })
  } else if (entry.isDirectory) {
    const reader = entry.createReader()
    let batch: any[] = []
    do {
      batch = await new Promise<any[]>((res, rej) => reader.readEntries(res, rej))
      for (const e of batch) await traverse(e, base ? `${base}/${entry.name}` : entry.name, out)
    } while (batch.length > 0)
  }
}

async function handleDrop(e: DragEvent): Promise<void> {
  e.preventDefault()
  over.value = false
  const dt = e.dataTransfer!
  const items = dt.items
  const collected: DroppedItem[] = []
  if (items && items.length && (items[0] as any).webkitGetAsEntry) {
    const entries = Array.from(items)
      .map((it) => (it as any).webkitGetAsEntry())
      .filter(Boolean)
    for (const ent of entries) await traverse(ent, '', collected)
  }
  if (collected.length === 0 && dt.files.length) {
    for (const f of Array.from(dt.files)) collected.push({ file: f, path: f.name })
  }
  if (collected.length) emit('files', collected)
}
</script>

<template>
  <div
    :class="`dropzone${over ? ' over' : ''}`"
    role="button"
    tabindex="0"
    @click="inputRef?.click()"
    @keydown.enter.prevent="inputRef?.click()"
    @keydown.space.prevent="inputRef?.click()"
    @dragover.prevent="over = true"
    @dragleave="over = false"
    @drop="handleDrop"
  >
    <strong>{{ busy ? '正在解析图层…' : '拖入 ODB++ 文件夹 / .zip' }}</strong>
    <small>支持 ODB++ 目录树（steps/&lt;step&gt;/layers/…）或对应的 .zip 压缩包</small>
    <input
      ref="inputRef"
      type="file"
      multiple
      accept=".zip"
      style="display: none"
      @change="
        (e) => {
          const target = e.target as HTMLInputElement
          const files = Array.from(target.files || [])
          if (files.length) {
            emit(
              'files',
              files.map((f) => ({ file: f, path: (f as any).webkitRelativePath || f.name })),
            )
          }
          target.value = ''
        }
      "
    />
  </div>
</template>
