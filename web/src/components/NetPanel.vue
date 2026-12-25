<script setup lang="ts">
// 网络高亮面板：跨层合并网络的可搜索列表 + 双网最小间距计算。
import { computed, ref } from 'vue'
import type { MergedNet } from '../lib/appTypes'
import type { LayerWidthResult } from '../lib/analysis'
import type { SpacingResult } from '../lib/spacing'
import type { ViaConnection, ViaPadRef } from '../lib/odbTypes'
import Collapsible from './Collapsible.vue'
import { usePersistentOpen } from '../composables/usePersistentOpen'

const props = defineProps<{
  mergedNets: MergedNet[]
  conflicts: { layerName: string; netNames: string[]; primitiveCount: number }[]
  shortCircuits: { drillLayer: string; x: number; y: number; netNames: string[]; layers: string[] }[]
  viaLinks: ViaConnection[]
  selected: Set<string>
  /** 每个网络 key 对应的高亮颜色 */
  colors: Record<string, string>
  spacingResults: SpacingResult[]
  /** 是否已执行过间距计算（用于区分「未计算」与「计算后无共同层」） */
  spacingComputed: boolean
  /** 单网络在各层的最小铜宽结果 */
  widthResults: LayerWidthResult[]
  /** 是否已执行过最小铜宽获取 */
  widthComputed: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle', key: string): void
  (e: 'clear'): void
  (e: 'computeSpacing'): void
  (e: 'computeMinWidth'): void
}>()

const FALLBACK_NET_COLOR = '#16f0ff'

/**
 * 是否需要隐藏该网络名（面板不展示，也不作为可选高亮项）。
 * 规则：以 “Net” 开头的名称一律隐藏——它们是解析器合成的占位名（Net 1、Net 2…），
 * 或网表中无意义的自动编号，对用户没有区分意义。
 */
function isHiddenNetName(name: string): boolean {
  return /^\s*net/i.test(name)
}

const query = ref('')

// 只保留“有真实网名的显式网络”，且每个网名只出现一次（跨层已按名称合并）。
const visibleNets = computed(() => props.mergedNets.filter((m) => !isHiddenNetName(m.name)))

const q = computed(() => query.value.trim().toLowerCase())
const totalNets = computed(() => visibleNets.value.length)
const selectedCount = computed(() => props.selected.size)
const netPanel = usePersistentOpen('nets', false)

const visibleViaLinks = computed(() => props.viaLinks.slice(0, 10))

const rows = computed(() =>
  visibleNets.value.filter((m) => !q.value || m.name.toLowerCase().includes(q.value)),
)

function formatMm(v: number): string {
  if (v >= 100) return v.toFixed(1)
  if (v >= 1) return v.toFixed(2)
  return v.toFixed(3)
}

function formatViaCopperRef(ref: ViaPadRef): string {
  return ref.componentIndex !== undefined
    ? `${ref.layerName} 铜区#${ref.componentIndex}`
    : `${ref.layerName} pad#${ref.featureIndex}`
}
</script>

<template>
  <Collapsible
    v-if="totalNets > 0 || conflicts.length > 0 || shortCircuits.length > 0 || viaLinks.length > 0"
    title="网络高亮"
    :badge="selectedCount > 0 ? `已选 ${selectedCount}` : `${totalNets}`"
    :open="netPanel.open.value"
    @update:open="netPanel.setOpen"
  >
    <template #actions>
      <button v-if="selectedCount > 0" type="button" class="link-btn" @click="emit('clear')">
        清除
      </button>
    </template>

    <div v-if="conflicts.length > 0" class="hint" role="alert">
      <strong>检测到 {{ conflicts.length }} 处网名冲突</strong>：以下铜图元在几何上连通，但对应多个不同的网表网络。系统已将冲突图元在 3D 视图中标红，不会再任选一个网名作为结果。
      <ul>
        <li v-for="(c, i) in conflicts" :key="`${c.layerName}-${i}`">
          {{ c.layerName }}：{{ c.netNames.join(' / ') }}（{{ c.primitiveCount }} 个图元）
        </li>
      </ul>
    </div>

    <div v-if="viaLinks.length > 0" class="hint">
      已识别 {{ viaLinks.length }} 个镀铜跨层连接（仅纳入 ODB++ 明确标记为 plated/via 的钻孔）。
      <ul>
        <li v-for="(v, i) in visibleViaLinks" :key="`${v.drillLayer}-${i}`">
          {{ v.drillLayer }}：{{ v.startLayer }} ↔ {{ v.endLayer }}；接触铜层：{{ v.pads.map(formatViaCopperRef).join(' / ') }}（{{ v.pads.length }} 个连接区域）<span v-if="v.holeNetNames?.length">；FID H：{{ v.holeNetNames.join(' / ') }}</span>
        </li>
      </ul>
      <span v-if="viaLinks.length > visibleViaLinks.length">另有 {{ viaLinks.length - visibleViaLinks.length }} 个连接未在此列表展开。</span>
    </div>

    <div v-if="shortCircuits.length > 0" class="hint" role="alert">
      <strong>检测到 {{ shortCircuits.length }} 处跨层短路</strong>：由镀铜钻孔连接了不同网名的铜层。3D 视图已在相关铜层标出红色定位标记。
      <ul>
        <li v-for="(s, i) in shortCircuits" :key="`${s.drillLayer}-${i}`">
          {{ s.drillLayer }}：{{ s.netNames.join(' / ') }}；X={{ formatMm(s.x) }} mm，Y={{ formatMm(s.y) }} mm；{{ s.layers.join(' ↔ ') }}
        </li>
      </ul>
    </div>

    <input
      v-model="query"
      class="input input--search"
      type="search"
      placeholder="搜索网络名…"
      aria-label="搜索网络名"
    />

    <div v-if="rows.length === 0" class="empty">没有匹配 “{{ query }}” 的网络</div>
    <div v-else class="list list--nets">
      <label
        v-for="m in rows"
        :key="m.name"
        :class="`net-row${selected.has(m.name) ? ' net-row--on' : ''}`"
      >
        <input type="checkbox" :checked="selected.has(m.name)" @change="emit('toggle', m.name)" />
        <span
          class="net-color"
          :style="{ background: colors[m.name] ?? FALLBACK_NET_COLOR }"
          aria-hidden="true"
        />
        <span class="net-name" :title="m.members.map((mm) => mm.layerName).join('、')">
          {{ m.name }}
        </span>
        <span
          v-if="m.members.length > 1"
          class="tag tag--quiet"
          :title="m.members.map((mm) => mm.layerName).join('、')"
        >
          ×{{ m.members.length }}
        </span>
        <span class="net-sub">{{ m.totalCount }}</span>
      </label>
    </div>

    <div v-if="selected.size === 1" class="spacing-box">
      <button type="button" class="btn btn--primary btn--block" @click="emit('computeMinWidth')">
        获取最小铜尺寸
      </button>
      <ul v-if="widthResults.length > 0" class="spacing-list">
        <li v-for="r in widthResults" :key="r.layerId">
          <span class="spacing-layer" :title="r.layerName">
            {{ r.layerName }}<template v-if="r.hit">（{{ r.hit.kind }}）</template>
          </span>
          <span v-if="r.hit" class="spacing-dist">{{ formatMm(r.hit.width) }} mm</span>
          <span v-else class="spacing-none" title="该层仅有铺铜或无可测铜图元">—</span>
        </li>
      </ul>
      <div v-if="widthComputed && widthResults.length === 0" class="empty">该网络未找到所在铜层</div>
      <div v-else-if="widthComputed" class="hint">
        已在 3D 图中用黄色准星标出各层最小铜尺寸位置（隐藏图层不显示标记）。
      </div>
      <div v-if="!widthComputed" class="hint">
        点击后逐层统计走线/圆弧宽度与焊盘最小尺寸，并在图中标记各类最小值位置。注意：焊盘尺寸不等同于走线宽度；铺铜局部缩颈暂不参与。
      </div>
    </div>

    <div v-if="selected.size === 2" class="spacing-box">
      <button type="button" class="btn btn--primary btn--block" @click="emit('computeSpacing')">
        计算最小间距
      </button>
      <ul v-if="spacingResults.length > 0" class="spacing-list">
        <li v-for="r in spacingResults" :key="r.layerId">
          <span class="spacing-layer">{{ r.layerName }}</span>
          <span class="spacing-dist">{{ formatMm(r.distance) }} mm</span>
        </li>
      </ul>
      <div v-else-if="spacingComputed" class="empty">两网络无共同出现的层</div>
      <div v-else class="hint">
        勾选 2 个网络后点击计算，将自动求两网在每一层的最小间距，并在图中标注最近点。
      </div>
    </div>

    <div class="hint">勾选网络后，对应铜层将以专属颜色高亮；跨层同名网络共享同一颜色。</div>
  </Collapsible>
</template>
