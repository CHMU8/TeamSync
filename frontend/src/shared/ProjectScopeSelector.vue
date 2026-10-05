<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElOption, ElSelect } from 'element-plus'
import { listSubsystems } from '../features/projects/api'
import type { Subsystem } from '../features/projects/api'
import { projectScope } from './project-scope'
import { errorMessage } from './http'
import { useVisibleErrors } from './useVisibleErrors'
const props = defineProps<{ projectId: string; disabled?: boolean }>()
const route = useRoute()
const router = useRouter()
const scopes = ref<Subsystem[]>([])
const error = ref('')
useVisibleErrors(error)
let requestId = 0
watch(
  () => props.projectId,
  async (projectId) => {
    const current = ++requestId
    scopes.value = []
    error.value = ''
    try {
      const result = await listSubsystems(projectId)
      if (current === requestId) scopes.value = result
    } catch (cause) {
      if (current === requestId) error.value = errorMessage(cause)
    }
  },
  { immediate: true },
)
const selected = computed(() => {
  const scope = projectScope(route)
  return scope === undefined ? 'ALL' : scope || 'PUBLIC'
})
const missingScope = computed(
  () =>
    selected.value !== 'ALL' &&
    selected.value !== 'PUBLIC' &&
    !scopes.value.some((scope) => scope.id === selected.value),
)
function change(value: string) {
  const query = { ...route.query, page: undefined, subsystemId: value === 'ALL' ? undefined : value }
  const path =
    typeof route.params.subsystemId === 'string' ? `/projects/${props.projectId}/work-items` : route.path
  void router.push({ path, query })
}
</script>
<template>
  <div class="project-scope-selector">
    <label>查看范围</label>
    <ElSelect
      :model-value="selected"
      aria-label="查看子系统范围"
      :disabled="disabled"
      @update:model-value="change"
    >
      <ElOption value="ALL" label="整个项目" />
      <ElOption value="PUBLIC" label="项目公共区" />
      <ElOption v-if="missingScope" :value="selected" label="当前范围不可访问" disabled />
      <ElOption v-for="scope in scopes" :key="scope.id" :value="scope.id" :label="scope.name" />
    </ElSelect>
    <span v-if="selected !== 'ALL'" class="field-help">切换视图时保留此范围</span>
  </div>
</template>
