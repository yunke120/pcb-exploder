<script setup lang="ts">
// 视图与图层管理面板：视图模式、爆炸间距、标签开关、图层显隐。
import { computed, ref } from 'vue'
import type { LayerItem } from '../lib/appTypes'
import Collapsible from './Collapsible.vue'
import { usePersistentOpen } from '../composables/usePersistentOpen'

const props = defineProps<{
  items: LayerItem[]
  visible: Set<string>
  explosion: number
  showLabels: boolean
  viewMode: 'exploded' | 'flat'
}>()

const emit = defineEmits<{
  (e: 'toggle', id: string): void
  (e: 'update:explosion', v: number): void
  (e: 'update:showLabels', v: boolean): void
  (e: 'update:viewMode', v: 'exploded' | 'flat'): void
}>()

const renderable = computed(() => props.items.filter((i) => i.texture))
const others = computed(() => props.items.filter((i) => !i.texture))

// 图层较多时提供筛选，避免长列表刷屏
const layerQuery = ref('')
const lq = computed(() => layerQuery.value.trim().toLowerCase())
const shownLayers = computed(() =>
  lq.value ? renderable.value.filter((i) => i.meta.name.toLowerCase().includes(lq.value)) : renderable.value,
)

const visibleCount = computed(() => renderable.value.filter((i) => props.visible.has(i.id)).length)
const allVisible = computed(
  () => renderable.value.length > 0 && visibleCount.value === renderable.value.length,
)

/** 批量显示 / 隐藏所有可渲染图层 */
const toggleAll = (): void => {
  if (allVisible.value) renderable.value.forEach((i) => props.visible.has(i.id) && emit('toggle', i.id))
  else renderable.value.forEach((i) => !props.visible.has(i.id) && emit('toggle', i.id))
}

const viewPanel = usePersistentOpen('view')
const layerPanel = usePersistentOpen('layers', false)
const otherPanel = usePersistentOpen('others', false)
</script>

<template>
  <Collapsible title="视图" :open="viewPanel.open.value" @update:open="viewPanel.setOpen">
    <div class="field">
      <span class="field__label">视图模式</span>
      <div class="seg" role="group" aria-label="视图模式">
        <button
          type="button"
          :class="`seg-btn ${viewMode === 'exploded' ? 'active' : ''}`"
          :aria-pressed="viewMode === 'exploded'"
          title="各层沿 Z 轴等距层叠展开"
          @click="emit('update:viewMode', 'exploded')"
        >
          爆炸展开
        </button>
        <button
          type="button"
          :class="`seg-btn ${viewMode === 'flat' ? 'active' : ''}`"
          :aria-pressed="viewMode === 'flat'"
          title="各层在同一平面内按网格铺开"
          @click="emit('update:viewMode', 'flat')"
        >
          平面展开
        </button>
      </div>
    </div>

    <div class="field">
      <div class="field__row">
        <span class="field__label">爆炸间距</span>
        <span class="field__value">{{ explosion.toFixed(2) }}×</span>
      </div>
      <input
        type="range"
        aria-label="爆炸间距"
        min="0"
        max="4"
        step="0.05"
        :value="explosion"
        :disabled="viewMode === 'flat'"
        @input="(e) => emit('update:explosion', parseFloat((e.target as HTMLInputElement).value))"
      />
      <div v-if="viewMode === 'flat'" class="hint">平面展开模式下各层并排铺开，无需调整爆炸间距。</div>
    </div>

    <label class="check-row">
      <input
        type="checkbox"
        :checked="showLabels"
        @change="(e) => emit('update:showLabels', (e.target as HTMLInputElement).checked)"
      />
      <span>显示图层标签</span>
    </label>
  </Collapsible>

  <Collapsible
    title="平面图层"
    :badge="`${visibleCount}/${renderable.length}`"
    :open="layerPanel.open.value"
    @update:open="layerPanel.setOpen"
  >
    <template #actions>
      <button v-if="renderable.length > 0" type="button" class="link-btn" @click="toggleAll">
        {{ allVisible ? '全不选' : '全选' }}
      </button>
    </template>
    <div v-if="renderable.length === 0" class="empty">尚未导入可渲染的 ODB++ 层</div>
    <template v-else>
      <input
        v-if="renderable.length > 6"
        v-model="layerQuery"
        class="input input--search"
        type="search"
        placeholder="筛选图层…"
        aria-label="筛选图层"
      />
      <div class="list list--layers">
        <label v-for="i in shownLayers" :key="i.id" class="layer-row">
          <input type="checkbox" :checked="visible.has(i.id)" @change="emit('toggle', i.id)" />
          <span class="swatch" :style="{ background: i.meta.color }" aria-hidden="true" />
          <span class="name" :title="i.meta.name">{{ i.meta.name }}</span>
          <span
            v-if="i.odb?.netAssignmentSource"
            class="tag"
            :title="i.odb.netAssignmentSource === 'eda-fid' ? '网络归属来自 EDA data FID 显式映射' : i.odb.netAssignmentSource === 'eda-pln-fid-l' ? '负极性背景铜通过 PLN FID L 与几何包含关系映射网络；未归属区域需查看 DRC 覆盖警告' : '网络归属来自 netlist seed 几何推断'"
          >{{ i.odb.netAssignmentSource === 'eda-fid' ? 'EDA FID' : i.odb.netAssignmentSource === 'eda-pln-fid-l' ? 'PLN FID' : 'Seed 推断' }}</span>
          <span
            v-if="i.odb?.polarity === 'NEGATIVE'"
            class="tag"
            :title="i.odb.copperGeometryError || (i.odb.copperGeometryReconstructed ? (i.odb.netAssignmentSource === 'eda-pln-fid-l' ? '铜区已重建；部分连通区域通过 PLN FID L 赋网，未归属区域见 DRC 覆盖警告' : '铜区已重建，但尚无可用 PLN FID L 网络映射') : '负极性铜区尚未重建')"
          >{{ i.odb.copperGeometryReconstructed ? '负极性铜区' : '未重建' }}</span>
        </label>
        <div v-if="shownLayers.length === 0" class="empty">没有匹配的图层</div>
      </div>
    </template>
  </Collapsible>

  <Collapsible
    v-if="others.length > 0"
    title="其他文件"
    :badge="others.length"
    :open="otherPanel.open.value"
    @update:open="otherPanel.setOpen"
  >
    <div class="list list--layers">
      <div v-for="i in others" :key="i.id" class="layer-row layer-row--static">
        <span class="swatch swatch--dim" :style="{ background: i.meta.color }" aria-hidden="true" />
        <span class="name" :title="i.meta.name">{{ i.meta.name }}</span>
        <span class="tag">{{ i.meta.kind === 'drill' ? '钻孔' : '板框' }}</span>
      </div>
    </div>
  </Collapsible>
</template>
