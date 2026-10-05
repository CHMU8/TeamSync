<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import { computed, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import AppIcon from '../../shared/AppIcon.vue'
import { projectScope, scopeQuery } from '../../shared/project-scope'
import { workspacePage } from '../../shared/workspace-navigation'
import { errorMessage } from '../../shared/http'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { useAuthStore } from '../auth/store'
import { getProject, listMembers } from '../projects/api'
import type { ProjectDetail, ProjectMember } from '../projects/api'
import { createRelease, listReleases, releaseUrl } from './api'
import type { Release, ReleaseInput } from './api'
import ReleaseEditor from './ReleaseEditor.vue'
const route = useRoute(),
  router = useRouter(),
  auth = useAuthStore()
const projectId = () => String(route.params.id)
const project = ref<ProjectDetail | null>(null),
  members = ref<ProjectMember[]>([]),
  items = ref<Release[]>([])
const total = ref(0),
  page = ref(1),
  busy = ref(true),
  saving = ref(false),
  error = ref(''),
  saveError = ref(''),
  dialog = ref(false)
useVisibleErrors(error, saveError)
const canCreate = computed(
  () => project.value?.roles.includes('MANAGER') && project.value.project.status !== 'ARCHIVED',
)
const filters = reactive({ q: '', status: '' })
const form = ref<ReleaseInput>({
  versionLabel: '',
  title: '',
  ownerId: '',
  targetDate: null,
  description: '',
  releaseNotes: '',
  status: 'PLANNED',
})
const editor = ref<InstanceType<typeof ReleaseEditor> | null>(null)
const canLeave = async () => !dialog.value || (!saving.value && (editor.value?.confirmDiscard() ?? true))
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async () => {
  if (!(await canLeave())) return false
  dialog.value = false
})
async function closeDialog(done: () => void) {
  if (await canLeave()) done()
}
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [detail, people, result] = await Promise.all([
      getProject(projectId()),
      listMembers(projectId()),
      listReleases(projectId(), page.value, filters),
    ])
    if (current === requestId) {
      project.value = detail
      members.value = people
      items.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(
  () => route.fullPath,
  () => {
    filters.q = typeof route.query.q === 'string' ? route.query.q : ''
    filters.status = ['PLANNED', 'READY', 'RELEASED'].includes(String(route.query.status))
      ? String(route.query.status)
      : ''
    page.value = workspacePage(route.query.page)
    void load()
  },
  { immediate: true },
)
function filterChanged(page = 1) {
  void router.replace({
    query: {
      ...route.query,
      q: filters.q || undefined,
      status: filters.status || undefined,
      page: page > 1 ? String(page) : undefined,
    },
  })
}
function openCreate() {
  form.value = {
    versionLabel: '',
    title: '',
    ownerId: auth.user?.id || '',
    targetDate: project.value?.project.targetDate || null,
    description: '',
    releaseNotes: '',
    status: 'PLANNED',
  }
  saveError.value = ''
  dialog.value = true
}
async function create(input: ReleaseInput) {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  try {
    const result = await createRelease(projectId(), input)
    editor.value?.markSaved()
    dialog.value = false
    await router.push({
      path: releaseUrl(projectId(), result.release.id),
      query: scopeQuery(projectScope(route)),
    })
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <section>
    <RouterLink :to="`/projects/${projectId()}`" class="back-link">← 返回项目</RouterLink>
    <div class="page-heading">
      <div>
        <span class="eyebrow">{{ project?.project.projectKey || 'DELIVERY' }}</span>
        <h1>交付版本</h1>
        <p class="muted">按项目记录交付范围、发布检查和固定资料版本。</p>
      </div>
      <ElButton v-if="canCreate" type="primary" size="large" :disabled="busy" @click="openCreate"
        ><AppIcon name="plus" />新建交付版本</ElButton
      >
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <form class="search-toolbar" @submit.prevent="filterChanged()">
      <ElInput
        v-model="filters.q"
        aria-label="查找交付版本"
        placeholder="版本号或交付标题"
        maxlength="120"
        clearable
        @clear="filterChanged()"
      /><ElSelect
        v-model="filters.status"
        aria-label="交付状态筛选"
        clearable
        placeholder="全部交付状态"
        @change="filterChanged()"
        ><ElOption value="PLANNED" label="计划中" /><ElOption value="READY" label="待发布" /><ElOption
          value="RELEASED"
          label="已发布" /></ElSelect
      ><ElButton native-type="submit">查找</ElButton>
    </form>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" /><ElButton @click="load">重试</ElButton>
    </div>
    <ElSkeleton v-else-if="busy" :rows="5" animated class="state-card" />
    <div v-else-if="!items.length" class="state-card empty-card">
      <ElEmpty :description="filters.q || filters.status ? '没有符合条件的交付版本' : '尚未建立交付版本'"
        ><ElButton v-if="canCreate && !filters.q && !filters.status" type="primary" @click="openCreate"
          >创建第一个交付版本</ElButton
        ></ElEmpty
      >
    </div>
    <div v-else class="work-list">
      <RouterLink
        v-for="release in items"
        :key="release.id"
        :to="{ path: releaseUrl(projectId(), release.id), query: scopeQuery(projectScope(route)) }"
        class="work-card release-card"
        ><div class="work-card-title">
          <span class="project-key">{{ release.versionLabel }}</span
          ><StatusBadge kind="release-status" :value="release.status" />
          <span v-if="release.checkFailed" class="release-readiness warning"
            >{{ release.checkFailed }} 项{{ release.status === 'RELEASED' ? '发布时未通过' : '待处理' }}</span
          >
        </div>
        <h2>{{ release.title }}</h2>
        <p v-if="release.checkTotal !== undefined" class="field-help">
          {{ release.status === 'RELEASED' ? '发布时' : '当前' }}可见检查 {{ release.checkPassed }} /
          {{ release.checkTotal }} 通过 · 阻塞 {{ release.blockedItems }} 项{{
            release.partialAccess
              ? ' · 部分内容不在你的可见范围，不能据此确认完整版本'
              : release.checkTotal === 0
                ? ' · 尚未纳入工作项'
                : ''
          }}
        </p>
        <div class="work-card-foot">
          <span>负责人：{{ release.ownerName }}</span
          ><span>目标：{{ release.targetDate || '未设置' }}</span
          ><span class="card-arrow">→</span>
        </div>
        <p v-if="release.publishedAt" class="field-help">
          发布于 {{ new Date(release.publishedAt).toLocaleString('zh-CN') }}
        </p></RouterLink
      >
    </div>
    <ElPagination
      v-if="total > 20"
      :current-page="page"
      :page-size="20"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="filterChanged"
    />
    <ElDialog
      v-model="dialog"
      title="新建交付版本"
      width="min(700px, 94vw)"
      :close-on-click-modal="false"
      :before-close="closeDialog"
      :show-close="!saving"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        class="form-alert" /><ReleaseEditor
        v-if="dialog"
        ref="editor"
        :initial="form"
        :members="members"
        :busy="saving"
        @submit="create"
        @cancel="closeDialog(() => (dialog = false))"
    /></ElDialog>
  </section>
</template>
