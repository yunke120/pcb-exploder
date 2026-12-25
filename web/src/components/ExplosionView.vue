<script setup lang="ts">
// 3D 视图组件：把响应式 props 桥接到命令式 three.js 场景（three/scene.ts）。
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as THREE from 'three'
import { createBoardScene, type BoardScene } from '../three/scene'
import type { LayerItem, SpacingMark, WidthMark, ShortCircuitMark } from '../lib/appTypes'
import type { GlobalBox } from '../lib/geometry'

const props = defineProps<{
  items: LayerItem[]
  aspect: number
  explosion: number
  showLabels: boolean
  overlays: Record<string, THREE.Texture>
  g?: GlobalBox
  marks: SpacingMark[]
  widthMarks: WidthMark[]
  shortMarks: ShortCircuitMark[]
  viewMode: 'exploded' | 'flat'
}>()

const host = ref<HTMLElement | null>(null)
let scene: BoardScene | null = null

onMounted(() => {
  if (!host.value) return
  scene = createBoardScene(host.value)
  scene.update({ ...props })
})

// 任一 prop 变化 → 整体重建场景内容
watch(
  () => [
    props.items,
    props.aspect,
    props.explosion,
    props.showLabels,
    props.overlays,
    props.g,
    props.marks,
    props.widthMarks,
    props.shortMarks,
    props.viewMode,
  ],
  () => {
    scene?.update({ ...props })
  },
)

onUnmounted(() => {
  scene?.dispose()
  scene = null
})
</script>

<template>
  <div
    ref="host"
    style="position: absolute; inset: 0; background: radial-gradient(circle at 50% 40%, #1b3346, #0d1a26)"
  />
</template>
