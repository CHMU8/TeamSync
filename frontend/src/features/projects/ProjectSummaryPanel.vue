<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElAlert, ElButton, ElProgress, ElSkeleton } from 'element-plus'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { errorMessage } from '../../shared/http'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { getProjectSummary } from './api'
import type { ProjectWorkSummary } from './api'
import { useRoute, useRouter } from 'vue-router'
const props = defineProps<{ projectId: string }>()
const route = useRoute(),
  router = useRouter()
const scope = ref<'self' | 'descendants'>(route.query.summaryScope === 'self' ? 'self' : 'descendants')
const selectedRisk = ref(
  ['bugs', 'blocked', 'overdue'].includes(String(route.query.summaryRisk))
    ? String(route.query.summaryRisk)
    : '',
)
const riskLabels: Record<string, string> = { bugs: '未关闭 BUG', blocked: '阻塞工作', overdue: '逾期工作' }
const shownProjects = computed(
  () =>
    summary.value?.projects.filter(
      (project) =>
        !selectedRisk.value ||
        (selectedRisk.value === 'bugs'
          ? project.openBugs
          : selectedRisk.value === 'blocked'
            ? project.blockedItems
            : project.overdueItems) > 0,
    ) || [],
)
const summary = ref<ProjectWorkSummary | null>(null)
const busy = ref(true),
  error = ref('')
useVisibleErrors(error)
const progress = computed(() =>
  summary.value?.effectiveLeafTasks
    ? Math.round((summary.value.completedLeafTasks / summary.value.effectiveLeafTasks) * 100)
    : 0,
)
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await getProjectSummary(props.projectId, scope.value)
    if (current === requestId) summary.value = result
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch([() => props.projectId, scope], load, { immediate: true })
watch(scope, (value) => {
  selectedRisk.value = ''
  if (route.path === `/projects/${props.projectId}`)
    void router.replace({ query: { ...route.query, summaryScope: value } })
})
watch(
  () => props.projectId,
  () => {
    scope.value = route.query.summaryScope === 'self' ? 'self' : 'descendants'
    selectedRisk.value = ''
  },
)
function openRisk(risk: string) {
  if (summary.value?.projects.length === 1)
    void router.push(riskPath(summary.value.projects[0]!.projectId, risk))
  else selectedRisk.value = risk
}
function riskPath(projectId: string, risk: string) {
  return {
    path: `/projects/${projectId}/work-items`,
    query: {
      state: 'active',
      summaryFrom: `/projects/${props.projectId}?summaryScope=${scope.value}`,
      ...(risk === 'bugs' ? { type: 'BUG' } : { risk }),
    },
  }
}
</script>
<template>
  <article class="detail-panel section-panel project-summary-panel">
    <div class="section-title">
      <div>
        <h2>进度与风险</h2>
        <p class="muted">
          {{
            scope === 'descendants' ? '汇总本项目与可访问的下级项目' : '仅统计本项目'
          }}；按有效叶子任务计算进度。
        </p>
      </div>
      <SegmentedControl
        v-model="scope"
        label="项目汇总范围"
        :options="[
          { value: 'self', label: '本项目' },
          { value: 'descendants', label: '包含子项目' },
        ]"
      />
    </div>
    <div v-if="error">
      <ElAlert :title="error" type="error" :closable="false" /><ElButton @click="load">重试</ElButton>
    </div>
    <ElSkeleton v-else-if="busy" :rows="3" animated />
    <template v-else-if="summary">
      <div class="summary-metrics">
        <div>
          <strong>{{ summary.completedLeafTasks }} / {{ summary.effectiveLeafTasks }}</strong
          ><span>已完成叶子任务</span>
        </div>
        <button
          type="button"
          class="metric-button"
          :class="{ 'metric-bugs': summary.openBugs > 0 }"
          @click="openRisk('bugs')"
        >
          <strong>{{ summary.openBugs }}</strong
          ><span>未关闭 BUG</span>
        </button>
        <button
          type="button"
          class="metric-button"
          :class="{ 'metric-blocked': summary.blockedItems > 0 }"
          @click="openRisk('blocked')"
        >
          <strong>{{ summary.blockedItems }}</strong
          ><span>阻塞工作</span>
        </button>
        <button
          type="button"
          class="metric-button"
          :class="{ 'metric-overdue': summary.overdueItems > 0 }"
          @click="openRisk('overdue')"
        >
          <strong>{{ summary.overdueItems }}</strong
          ><span>逾期工作</span>
        </button>
      </div>
      <ElProgress v-if="summary.effectiveLeafTasks" :percentage="progress" :stroke-width="8" />
      <p v-else class="field-help">暂无可计算的叶子任务。</p>
      <details class="summary-breakdown" :open="!!selectedRisk || summary.projects.length === 1">
        <summary>
          {{ selectedRisk ? `${riskLabels[selectedRisk]} · ` : '' }}按项目查看 ·
          {{ shownProjects.length }} 个可访问项目
        </summary>
        <p v-if="!shownProjects.length" class="field-help">当前范围没有此类风险工作。</p>
        <div v-for="project in shownProjects" :key="project.projectId" class="summary-project-row">
          <RouterLink :to="`/projects/${project.projectId}`"
            ><strong>{{ project.projectName }}</strong
            ><span class="field-help">
              · {{ project.completedLeafTasks }} / {{ project.effectiveLeafTasks }} 叶子任务</span
            ></RouterLink
          >
          <div>
            <RouterLink :to="riskPath(project.projectId, 'bugs')">BUG {{ project.openBugs }}</RouterLink
            ><RouterLink :to="riskPath(project.projectId, 'blocked')"
              >阻塞 {{ project.blockedItems }}</RouterLink
            ><RouterLink :to="riskPath(project.projectId, 'overdue')"
              >逾期 {{ project.overdueItems }}</RouterLink
            >
          </div>
        </div>
      </details>
    </template>
  </article>
</template>
