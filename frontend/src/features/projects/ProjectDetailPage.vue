<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElAlert, ElButton, ElSkeleton, ElTag } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { getProject, priorityLabel } from './api'
import type { ProjectDetail } from './api'
const route = useRoute()
const detail = ref<ProjectDetail | null>(null)
const error = ref('')
const busy = ref(true)
const labels: Record<string, string> = {
  PRODUCT: '产品',
  DESIGN: 'UI 设计',
  DEVELOPMENT: '研发',
  TEST: '测试',
  MANAGER: '研发经理',
}
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  detail.value = null
  try {
    const result = await getProject(String(route.params.id))
    if (current === requestId) detail.value = result
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(() => route.params.id, load, { immediate: true })
</script>
<template>
  <section>
    <RouterLink to="/projects" class="back-link">← 返回项目空间</RouterLink
    ><ElSkeleton v-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <template v-else-if="detail"
      ><div class="page-heading">
        <div>
          <span class="eyebrow">{{ detail.project.projectKey }}</span>
          <h1>{{ detail.project.name }}</h1>
          <p class="muted">项目概览</p>
        </div>
        <ElTag effect="plain" size="large">{{ priorityLabel(detail.project.priority) }}</ElTag>
      </div>
      <article class="detail-panel">
        <h2>项目说明</h2>
        <p class="project-description">{{ detail.project.description || '项目负责人尚未填写说明。' }}</p>
        <dl class="project-facts">
          <div>
            <dt>当前状态</dt>
            <dd>{{ detail.project.status === 'PLANNING' ? '筹备中' : detail.project.status }}</dd>
          </div>
          <div>
            <dt>我在项目中的角色</dt>
            <dd>
              <ElTag v-for="role in detail.roles" :key="role" effect="plain">{{
                labels[role] || role
              }}</ElTag>
            </dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd>{{ new Date(detail.project.createdAt).toLocaleString('zh-CN') }}</dd>
          </div>
        </dl>
      </article></template
    >
  </section>
</template>
