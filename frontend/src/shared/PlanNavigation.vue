<script setup lang="ts">
import { useRoute } from 'vue-router'
import { projectScope, scopeQuery } from './project-scope'
import AppIcon from './AppIcon.vue'
import ProjectScopeSelector from './ProjectScopeSelector.vue'
import { projectPlanPath } from './workspace-navigation'
defineProps<{ projectId: string; scopeDisabled?: boolean }>()
const route = useRoute()
</script>

<template>
  <div class="plan-view-navigation">
    <nav class="workspace-view-switch" aria-label="计划视图">
      <RouterLink
        :to="{
          path: projectPlanPath(projectId),
          query: { ...scopeQuery(projectScope(route)), planId: route.query.planId },
        }"
        :class="{ 'is-current': route.path.endsWith('/timeline') }"
        :aria-current="route.path.endsWith('/timeline') ? 'page' : undefined"
        ><AppIcon name="gantt" />任务时间线</RouterLink
      >
      <RouterLink
        :to="{
          path: projectPlanPath(projectId, 'workload'),
          query: { ...scopeQuery(projectScope(route)), planId: route.query.planId },
        }"
        :class="{ 'is-current': route.path.endsWith('/workload') }"
        :aria-current="route.path.endsWith('/workload') ? 'page' : undefined"
        ><AppIcon name="users" />人员负荷</RouterLink
      >
    </nav>
    <ProjectScopeSelector :project-id="projectId" :disabled="scopeDisabled" />
    <p title="时间线安排任务日期；人员负荷安排每日计划工时。">
      时间线安排任务日期；人员负荷安排每日计划工时。
    </p>
  </div>
</template>
