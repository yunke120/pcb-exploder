<script setup lang="ts">
// 技术要求分组（印制板图 / 组件图共用）。
// 选择键约定：自动项 "a:<index>"、预置项 "p:<index>"；自定义条目始终包含（不可取消勾选）。
import { computed, ref } from 'vue'
import Collapsible from './Collapsible.vue'
import { usePersistentOpen } from '../composables/usePersistentOpen'

const props = withDefaults(
  defineProps<{
    title: string
    /** 自动生成建议（可编辑文本，仅印制板图有） */
    auto?: string[]
    /** 预置通用要求（固定文本） */
    presets: string[]
    selected: Set<string>
    custom: string[]
    disabled: boolean
    exportLabel: string
    /** 当前勾选（含自定义）条目数，用于复制按钮文案 */
    copyCount: number
  }>(),
  { auto: () => [] },
)

const emit = defineEmits<{
  (e: 'editAuto', index: number, text: string): void
  (e: 'toggle', id: string): void
  (e: 'addCustom', text: string): void
  (e: 'removeCustom', index: number): void
  (e: 'export'): void
  (e: 'copy'): void
}>()

const draft = ref('')

const submitCustom = (): void => {
  const t = draft.value.trim()
  if (!t) return
  emit('addCustom', t)
  draft.value = ''
}

const total = computed(() => props.auto.length + props.presets.length + props.custom.length)
const checkedCount = computed(
  () =>
    props.auto.filter((_, i) => props.selected.has(`a:${i}`)).length +
    props.presets.filter((_, i) => props.selected.has(`p:${i}`)).length +
    props.custom.length,
)
const { open, setOpen } = usePersistentOpen(`tech-${props.title}`, false)
</script>

<template>
  <Collapsible :title="title" :badge="`${checkedCount}/${total}`" :open="open" @update:open="setOpen">
    <template v-if="auto.length > 0">
      <div class="tech-sub">自动生成建议（带数值项可编辑）</div>
      <div v-for="(o, i) in auto" :key="`a-${i}`" class="tech-item">
        <input
          type="checkbox"
          :checked="selected.has(`a:${i}`)"
          @change="emit('toggle', `a:${i}`)"
        />
        <input
          type="text"
          class="input tech-auto-input"
          aria-label="技术要求条目"
          :value="o"
          @input="(e) => emit('editAuto', i, (e.target as HTMLInputElement).value)"
        />
      </div>
    </template>

    <div class="tech-sub">通用要求</div>
    <div class="list list--tech">
      <label v-for="(o, i) in presets" :key="`p-${i}`" class="tech-item">
        <input
          type="checkbox"
          :checked="selected.has(`p:${i}`)"
          @change="emit('toggle', `p:${i}`)"
        />
        <span>{{ o }}</span>
      </label>
    </div>

    <template v-if="custom.length > 0">
      <div class="tech-sub">自定义条目</div>
      <div v-for="(t, i) in custom" :key="`c-${i}-${t}`" class="tech-item tech-custom">
        <span class="tech-custom-text">{{ t }}</span>
        <button
          type="button"
          class="tech-del"
          title="删除"
          :aria-label="`删除条目：${t}`"
          @click="emit('removeCustom', i)"
        >
          ×
        </button>
      </div>
    </template>

    <div class="row tech-add-row">
      <input
        v-model="draft"
        type="text"
        class="input"
        placeholder="新增技术要求条目…"
        aria-label="新增技术要求条目"
        @keydown.enter="submitCustom"
      />
      <button type="button" class="btn" @click="submitCustom">添加</button>
    </div>

    <div class="tech-actions">
      <button
        type="button"
        class="btn"
        :disabled="copyCount === 0 || disabled"
        title="仅复制当前勾选的技术要求条目"
        @click="emit('copy')"
      >
        复制技术要求{{ copyCount > 0 ? `（${copyCount}）` : '' }}
      </button>
      <button type="button" class="btn btn--primary" :disabled="disabled" @click="emit('export')">
        {{ exportLabel }}
      </button>
    </div>
  </Collapsible>
</template>
