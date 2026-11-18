<script setup lang="ts">
// 技术要求面板：印制板图 + 组件图两组。
import { PCB_TECH_PRESETS, ASSEMBLY_TECH_PRESETS } from '../lib/tech'
import TechSection from './TechSection.vue'

defineProps<{
  disabled: boolean
  // 印制板图
  pcbAuto: string[]
  pcbSelected: Set<string>
  pcbCustom: string[]
  pcbExportLabel: string
  pcbCopyCount: number
  // 组件图
  assemblySelected: Set<string>
  assemblyCustom: string[]
  assemblyExportLabel: string
  assemblyCopyCount: number
}>()

const emit = defineEmits<{
  (e: 'pcbEditAuto', index: number, text: string): void
  (e: 'pcbToggle', id: string): void
  (e: 'pcbAddCustom', text: string): void
  (e: 'pcbRemoveCustom', index: number): void
  (e: 'exportPcb'): void
  (e: 'copyPcb'): void
  (e: 'assemblyToggle', id: string): void
  (e: 'assemblyAddCustom', text: string): void
  (e: 'assemblyRemoveCustom', index: number): void
  (e: 'exportAssembly'): void
  (e: 'copyAssembly'): void
}>()
</script>

<template>
  <TechSection
    title="印制板图"
    :auto="pcbAuto"
    :presets="PCB_TECH_PRESETS"
    :selected="pcbSelected"
    :custom="pcbCustom"
    :disabled="disabled"
    :export-label="pcbExportLabel"
    :copy-count="pcbCopyCount"
    @edit-auto="(i, t) => emit('pcbEditAuto', i, t)"
    @toggle="(id) => emit('pcbToggle', id)"
    @add-custom="(t) => emit('pcbAddCustom', t)"
    @remove-custom="(i) => emit('pcbRemoveCustom', i)"
    @export="emit('exportPcb')"
    @copy="emit('copyPcb')"
  />
  <TechSection
    title="组件图"
    :presets="ASSEMBLY_TECH_PRESETS"
    :selected="assemblySelected"
    :custom="assemblyCustom"
    :disabled="disabled"
    :export-label="assemblyExportLabel"
    :copy-count="assemblyCopyCount"
    @toggle="(id) => emit('assemblyToggle', id)"
    @add-custom="(t) => emit('assemblyAddCustom', t)"
    @remove-custom="(i) => emit('assemblyRemoveCustom', i)"
    @export="emit('exportAssembly')"
    @copy="emit('copyAssembly')"
  />
</template>
