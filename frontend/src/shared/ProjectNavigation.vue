<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import { useRoute } from 'vue-router'
import { projectScope, scopeQuery } from './project-scope'

import type { IconName } from './icons'
import { projectPlanPath } from './workspace-navigation'
const props = defineProps<{ projectId: string }>()
const route = useRoute()
const entries: { path: string; label: string; icon: IconName }[] = [
  { path: '', label: '概览', icon: 'projects' },
  { path: '/work-items', label: '工作项', icon: 'tasks' },
  { path: '/board', label: '看板', icon: 'portfolio' },
  { path: '/plan', label: '计划', icon: 'gantt' },
  { path: '/documents', label: '资料', icon: 'document' },
  { path: '/releases', label: '交付', icon: 'archive' },
  { path: '/code', label: '代码', icon: 'link' },
]
function active(path: string) {
  const base = `/projects/${props.projectId}`
  return path
    ? route.path.startsWith(`${base}${path}`) ||
        (path === '/work-items' && route.path.startsWith(`${base}/subsystems/`))
    : route.path === base
}
</script>

<template>
  <nav class="project-navigation" aria-label="项目导航">
    <RouterLink
      v-for="entry in entries"
      :key="entry.path"
      :to="{
        path: entry.path === '/plan' ? projectPlanPath(projectId) : `/projects/${projectId}${entry.path}`,
        query: entry.path ? scopeQuery(projectScope(route)) : {},
      }"
      :class="{ 'is-current': active(entry.path) }"
      :aria-current="active(entry.path) ? 'page' : undefined"
    >
      <AppIcon :name="entry.icon" />{{ entry.label }}
    </RouterLink>
  </nav>
</template>
