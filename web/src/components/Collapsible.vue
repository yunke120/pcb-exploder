<script setup lang="ts">
// 可折叠面板：侧栏内容块统一用它包裹，实现渐进式披露。
// 无障碍：标题按钮带 aria-expanded / aria-controls，支持键盘操作与可见焦点。
import { computed, ref, useId } from 'vue'

const props = withDefaults(
  defineProps<{
    /** 面板标题 */
    title: string
    /** 标题右侧的简短状态徽标（如数量） */
    badge?: string | number | null
    /** 默认是否展开 */
    defaultOpen?: boolean
    /** 受控展开状态（提供时组件变为受控） */
    open?: boolean
    /** 展开后是否限制最大高度并内部滚动 */
    scrollable?: boolean
  }>(),
  { badge: null, defaultOpen: true, scrollable: false },
)

const emit = defineEmits<{ (e: 'update:open', v: boolean): void }>()

const uncontrolledOpen = ref(props.defaultOpen)
// 受控模式必须保持对 prop 的响应（setup 时解构会丢失响应性）
const isControlled = computed(() => props.open !== undefined)
const open = computed(() => (isControlled.value ? (props.open ?? false) : uncontrolledOpen.value))
const bodyId = useId()

const setOpen = (next: boolean): void => {
  if (!isControlled.value) uncontrolledOpen.value = next
  emit('update:open', next)
}
</script>

<template>
  <section :class="`panel${open ? ' panel--open' : ''}`">
    <div class="panel__head">
      <button
        type="button"
        class="panel__toggle"
        :aria-expanded="open"
        :aria-controls="bodyId"
        @click="setOpen(!open)"
      >
        <span class="panel__chevron" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="12" height="12" focusable="false">
            <path
              d="M6 3.5 10.5 8 6 12.5"
              fill="none"
              stroke="currentColor"
              stroke-width="1.75"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        </span>
        <span class="panel__title">{{ title }}</span>
      </button>
      <span v-if="badge != null" class="panel__badge">{{ badge }}</span>
      <div v-if="$slots.actions" class="panel__actions" @click.stop>
        <slot name="actions" />
      </div>
    </div>
    <div v-if="open" :id="bodyId" :class="`panel__body${scrollable ? ' panel__body--scroll' : ''}`">
      <slot />
    </div>
  </section>
</template>
