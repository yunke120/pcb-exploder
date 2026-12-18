<script setup lang="ts">
// 孤立铜检查面板：检测未关联到网表网名的铜图元，并支持高亮/清除高亮。
import { computed } from 'vue'
import type { IsolatedCopperResult } from '../lib/analysis'
import Collapsible from './Collapsible.vue'
import { usePersistentOpen } from '../composables/usePersistentOpen'

const props = defineProps<{
  disabled: boolean
  /** 是否正在检查（计算高亮纹理中） */
  checking: boolean
  /** 是否已执行过检查 */
  checked: boolean
  result: IsolatedCopperResult | null
  /** 当前是否在 3D 中显示孤立铜高亮 */
  highlighted: boolean
}>()

const emit = defineEmits<{
  (e: 'check'): void
  (e: 'setHighlight', on: boolean): void
}>()

const panel = usePersistentOpen('isolated', true)

const islandCount = computed(() => props.result?.islands ?? 0)
const featureCount = computed(() => props.result?.featureCount ?? 0)
const layerSummary = computed(() =>
  (props.result?.layers ?? []).map((l) => `${l.layerName} ${l.islands} 处`).join('、'),
)
const badge = computed<string | null>(() => {
  if (!props.checked) return null
  return islandCount.value > 0 ? `${islandCount.value} 处` : '无'
})
</script>

<template>
  <Collapsible
    title="孤立铜检查"
    :badge="badge"
    :open="panel.open.value"
    @update:open="panel.setOpen"
  >
    <button
      type="button"
      class="btn btn--primary btn--block"
      :disabled="disabled || checking"
      @click="emit('check')"
    >
      {{ checking ? '正在检查…' : checked ? '重新检查孤立铜' : '检查孤立铜' }}
    </button>

    <template v-if="checked">
      <template v-if="islandCount > 0">
        <div class="hint">
          发现 <b>{{ islandCount }}</b> 处孤立铜（{{ featureCount }} 个图元）{{
            highlighted ? '，已在图中高亮。' : '。'
          }}
        </div>
        <div v-if="layerSummary" class="hint">{{ layerSummary }}</div>
        <div class="analysis-actions">
          <button
            v-if="highlighted"
            type="button"
            class="btn btn--block"
            @click="emit('setHighlight', false)"
          >
            清除孤立铜高亮
          </button>
          <button
            v-else
            type="button"
            class="btn btn--block"
            @click="emit('setHighlight', true)"
          >
            高亮孤立铜
          </button>
        </div>
      </template>
      <div v-else class="empty">未发现孤立铜</div>
    </template>
    <div v-else class="hint">检查各铜层中未绑定任何网表的连通铜图元，发现后自动高亮。</div>
    <div class="hint">孤立铜指未关联到任何网表网名的连通铜图元。</div>
  </Collapsible>
</template>
