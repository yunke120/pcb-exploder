<script setup lang="ts">
// 导出 PDF 面板：布局选择 + 导出按钮。
import { ref } from 'vue'
import type { PdfLayout } from '../lib/pdfExport'
import Collapsible from './Collapsible.vue'
import { usePersistentOpen } from '../composables/usePersistentOpen'

defineProps<{ disabled: boolean; count: number }>()
const emit = defineEmits<{ (e: 'export', layout: PdfLayout): void }>()

const layout = ref<PdfLayout>('grid')
const { open, setOpen } = usePersistentOpen('export')
</script>

<template>
  <Collapsible title="导出 PDF" :open="open" @update:open="setOpen">
    <div class="field">
      <label class="field__label" for="pdf-layout">布局</label>
      <select id="pdf-layout" v-model="layout" class="input" :disabled="disabled">
        <option value="grid">平面网格（单页）</option>
        <option value="perPage">每层一页</option>
      </select>
    </div>
    <button
      type="button"
      class="btn btn--primary btn--block"
      :disabled="disabled"
      @click="emit('export', layout)"
    >
      导出 PDF{{ count > 0 ? `（${count} 层）` : '' }}
    </button>
    <div class="hint">从 ODB++ 直接生成矢量 PDF（放大不失真），仅导出当前勾选的图层，白底。</div>
  </Collapsible>
</template>
