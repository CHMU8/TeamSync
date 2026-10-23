<script setup lang="ts">
import type { PlanTableSummary } from './project-gantt-api'
const props = defineProps<{ plans: PlanTableSummary[]; modelValue: string | null; disabled?: boolean }>()
const emit = defineEmits<{ change: [id: string] }>()
function select(event: Event) {
  const input = event.target as HTMLSelectElement
  const id = input.value
  // Keep the displayed selection with the loaded graph until navigation or
  // unsaved-change confirmation accepts the requested table.
  input.value = props.modelValue || ''
  emit('change', id)
}
</script>

<template>
  <select class="plan-table-select" :value="modelValue || ''" :disabled="disabled" @change="select">
    <option v-if="!modelValue" value="" disabled>选择计划表</option>
    <option v-for="plan in plans" :key="plan.id" :value="plan.id">
      {{ plan.name }} · {{ plan.status === 'ACTIVE' ? '使用中' : '未使用' }}
    </option>
  </select>
</template>

<style scoped>
.plan-table-select {
  width: 320px;
  min-width: 0;
  max-width: 100%;
  min-height: 34px;
  padding: 5px 28px 5px 11px;
  border: 1px solid #d6dde8;
  border-radius: 8px;
  background: #fff;
  color: #344054;
  font: inherit;
  font-size: 14px;
  text-overflow: ellipsis;
  cursor: pointer;
}
.plan-table-select:focus-visible {
  outline: 2px solid #409eff;
  outline-offset: 2px;
}
.plan-table-select:disabled {
  background: #f5f7fa;
  color: #909399;
  cursor: not-allowed;
}
</style>
