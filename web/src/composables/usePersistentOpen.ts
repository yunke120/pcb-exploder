// 展开状态持久化：记住用户上一次折叠/展开的选择（同一 key 跨会话保留）。
// 对应原 Collapsible.tsx 的 usePersistentOpen。

import { ref, watch, type Ref } from 'vue'

export function usePersistentOpen(key: string, fallback = true): { open: Ref<boolean>; setOpen: (v: boolean) => void } {
  const storageKey = `pcb-exploder:panel:${key}`
  const initial = (): boolean => {
    try {
      const v = localStorage.getItem(storageKey)
      return v === null ? fallback : v === '1'
    } catch {
      return fallback
    }
  }
  const open = ref<boolean>(initial())
  watch(open, (v) => {
    try {
      localStorage.setItem(storageKey, v ? '1' : '0')
    } catch {
      /* 隐私模式等场景忽略 */
    }
  })
  const setOpen = (v: boolean): void => {
    open.value = v
  }
  return { open, setOpen }
}
