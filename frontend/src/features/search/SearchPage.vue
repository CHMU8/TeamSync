<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElEmpty,
  ElInput,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { workspacePage } from '../../shared/workspace-navigation'
import { scopeQuery } from '../../shared/project-scope'
import { listProjectTree } from '../projects/api'
import type { Project } from '../projects/api'
import { search } from './api'
import { workLocation, workLabel } from '../workitems/api'
import type { SearchHit, SearchKind } from './api'
const route = useRoute(),
  router = useRouter()
const projects = ref<Project[]>([]),
  items = ref<SearchHit[]>([])
const total = ref(0),
  busy = ref(false),
  error = ref('')
useVisibleErrors(error)
const form = reactive({ q: '', kind: 'ALL' as SearchKind, projectId: '' })
const page = computed(() => workspacePage(route.query.page))
const keywords = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
let requestId = 0
onMounted(async () => {
  try {
    projects.value = await listProjectTree()
  } catch (cause) {
    error.value = errorMessage(cause)
  }
})
async function load() {
  const current = ++requestId
  form.q = keywords.value
  form.kind = ['WORK', 'DOCUMENT', 'PROJECT', 'RELEASE'].includes(String(route.query.kind))
    ? (route.query.kind as SearchKind)
    : 'ALL'
  form.projectId = typeof route.query.projectId === 'string' ? route.query.projectId : ''
  items.value = []
  total.value = 0
  error.value = ''
  if (!form.q.trim()) {
    busy.value = false
    return
  }
  busy.value = true
  try {
    const result = await search(form.q, form.kind, form.projectId, page.value)
    if (current === requestId) {
      items.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(() => route.fullPath, load, { immediate: true })
function submit(page = 1) {
  void router.push({
    path: '/search',
    query: {
      q: form.q.trim() || undefined,
      kind: form.kind === 'ALL' ? undefined : form.kind,
      projectId: form.projectId || undefined,
      page: page > 1 ? String(page) : undefined,
    },
  })
}
function destination(hit: SearchHit) {
  if (hit.kind === 'WORK') return workLocation(hit.projectId, hit.id, hit.workNumber, route.fullPath)
  const base = `/projects/${hit.projectId}`
  const path =
    hit.kind === 'DOCUMENT'
      ? `${base}/documents/${hit.id}`
      : hit.kind === 'RELEASE'
        ? `${base}/releases/${hit.id}`
        : base
  return {
    path,
    query:
      hit.kind === 'PROJECT'
        ? {}
        : hit.kind === 'RELEASE'
          ? { from: route.fullPath }
          : { ...scopeQuery(hit.subsystemId), from: route.fullPath },
  }
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">FIND IN YOUR WORKSPACE</span>
        <h1>统一搜索</h1>
        <p class="muted">在可访问的项目、工作项、资料与交付版本中查找关键词。</p>
      </div>
    </div>
    <form class="search-toolbar" @submit.prevent="submit()">
      <ElInput
        v-model="form.q"
        aria-label="搜索关键词"
        maxlength="120"
        placeholder="工单编号（如 2977）、标题或正文关键词"
        clearable
      />
      <ElSelect v-model="form.kind" aria-label="搜索类型"
        ><ElOption value="ALL" label="全部类型" /><ElOption value="WORK" label="工作项" /><ElOption
          value="DOCUMENT"
          label="资料" /><ElOption value="PROJECT" label="项目" /><ElOption value="RELEASE" label="交付版本"
      /></ElSelect>
      <ElSelect v-model="form.projectId" filterable clearable aria-label="搜索项目" placeholder="全部项目"
        ><ElOption v-for="project in projects" :key="project.id" :value="project.id" :label="project.name"
      /></ElSelect>
      <ElButton type="primary" native-type="submit" :loading="busy">搜索</ElButton>
    </form>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" /><ElButton @click="load">重试</ElButton>
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" class="state-card" animated />
    <div v-else-if="!keywords.trim()" class="state-card empty-card">
      <ElEmpty description="输入关键词开始搜索" />
    </div>
    <template v-else>
      <p class="muted">找到 {{ total }} 条结果</p>
      <div v-if="!items.length" class="state-card empty-card">
        <ElEmpty description="没有匹配的结果，试试其他关键词" />
      </div>
      <div v-else class="work-list">
        <RouterLink
          v-for="hit in items"
          :key="`${hit.kind}/${hit.id}`"
          :to="destination(hit)"
          class="work-card"
        >
          <div class="work-card-title">
            <StatusBadge
              :kind="hit.kind === 'WORK' ? 'work-type' : 'resource-type'"
              :value="hit.kind === 'WORK' ? hit.type : hit.kind"
            /><StatusBadge
              v-if="hit.kind === 'WORK' || hit.kind === 'PROJECT' || hit.kind === 'RELEASE'"
              :kind="
                hit.kind === 'WORK'
                  ? 'work-status'
                  : hit.kind === 'PROJECT'
                    ? 'project-status'
                    : 'release-status'
              "
              :value="hit.status"
            />
            <span class="project-key">{{ hit.kind === 'WORK' ? workLabel(hit) : hit.itemKey }}</span>
          </div>
          <h2>{{ hit.title }}</h2>
          <p class="search-summary">{{ hit.summary }}</p>
          <div class="work-card-foot">
            <span>{{ projects.find((p) => p.id === hit.projectId)?.name || '项目' }}</span
            ><span class="card-arrow">→</span>
          </div>
        </RouterLink>
      </div>
      <ElPagination
        v-if="total > 20"
        :current-page="page"
        :page-size="20"
        :total="total"
        layout="prev, pager, next"
        class="pagination"
        @current-change="submit"
      />
    </template>
  </section>
</template>
