<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { projectScope, scopeQuery } from '../../shared/project-scope'
import { workspacePage } from '../../shared/workspace-navigation'
import AppIcon from '../../shared/AppIcon.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElInput,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { getProject, listSubsystems } from '../projects/api'
import type { ProjectDetail, Subsystem } from '../projects/api'
import { createDocument, documentTypeLabel, listDocuments } from './api'
import type { DocumentSummary, DocumentType } from './api'
import { renderMarkdown } from './markdown'

const route = useRoute()
const router = useRouter()
const projectId = () => String(route.params.id)
const project = ref<ProjectDetail | null>(null)
const subsystems = ref<Subsystem[]>([])
const documents = ref<DocumentSummary[]>([])
const page = ref(1)
const total = ref(0)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const dialog = ref(false)
const filters = reactive({ q: '', type: '', state: '' })
function filterChanged(page = 1) {
  void router.push({ query: { ...route.query, ...filters, page: page > 1 ? String(page) : undefined } })
}
const form = reactive({ type: 'MARKDOWN' as DocumentType, title: '', subsystemId: '' })
const apiTemplate = `## 接口用途\n待填写\n\n## 路径与方法\n待填写\n\n## 认证方式\n待填写\n\n## 请求字段与必填规则\n待填写\n\n## 响应结构与错误码\n待填写\n\n## 请求与响应示例\n待填写\n\n## 分页与兼容性\n待填写\n\n## 目标环境与关联任务\n待填写`
const designTemplate = `## 适用页面或模块\n待填写\n\n## 本版设计说明\n待填写\n\n## 关联需求与影响范围\n待填写`
const typeOptions = computed(() => {
  const roles = project.value?.roles || []
  const choices: { value: DocumentType; label: string }[] = [{ value: 'MARKDOWN', label: 'Markdown 文档' }]
  if (roles.some((role) => ['PRODUCT', 'DESIGN', 'MANAGER'].includes(role))) {
    choices.unshift({ value: 'PROTOTYPE', label: '原型' }, { value: 'UI', label: 'UI 设计' })
  }
  if (roles.some((role) => ['DEVELOPMENT', 'MANAGER'].includes(role)))
    choices.push({ value: 'API', label: '接口文档' })
  return choices
})
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [detail, scopes, result] = await Promise.all([
      getProject(projectId()),
      listSubsystems(projectId()),
      listDocuments(projectId(), page.value, { ...filters, subsystemId: projectScope(route) }),
    ])
    if (current === requestId) {
      project.value = detail
      subsystems.value = scopes
      documents.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function openCreate() {
  Object.assign(form, {
    type: typeOptions.value[0]?.value || 'MARKDOWN',
    title: '',
    subsystemId: projectScope(route) || '',
  })
  saveError.value = ''
  dialog.value = true
}
async function create() {
  if (saving.value) return
  if (!form.title.trim()) {
    saveError.value = '请填写资料标题'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    const result = await createDocument(projectId(), {
      type: form.type,
      title: form.title,
      summary: '',
      body: form.type === 'API' ? apiTemplate : ['PROTOTYPE', 'UI'].includes(form.type) ? designTemplate : '',
      linkUrl: '',
      linkKind: null,
      openApiSource: '',
      subsystemId: form.subsystemId || null,
    })
    dialog.value = false
    await router.push({
      path: `/projects/${projectId()}/documents/${result.document.id}`,
      query: { ...scopeQuery(projectScope(route)), from: route.fullPath },
    })
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(
  () => route.fullPath,
  () => {
    page.value = workspacePage(route.query.page)
    for (const key of Object.keys(filters) as (keyof typeof filters)[])
      filters[key] = typeof route.query[key] === 'string' ? String(route.query[key]) : ''
    void load()
  },
  { immediate: true },
)
</script>

<template>
  <section>
    <RouterLink :to="`/projects/${projectId()}`" class="back-link">← 返回项目</RouterLink>
    <div class="page-heading">
      <div>
        <span class="eyebrow">{{ project?.project.projectKey || 'DOCUMENTS' }}</span>
        <h1>资料中心</h1>
        <p class="muted">保存草稿，发布固定版本，并在同一资料中沟通变更。</p>
      </div>
      <ElButton
        v-if="project && project.project.status !== 'ARCHIVED'"
        type="primary"
        size="large"
        @click="openCreate"
        ><AppIcon name="plus" />新建资料</ElButton
      >
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <ProjectScopeSelector :project-id="projectId()" :disabled="saving" />
    <form class="search-toolbar" @submit.prevent="filterChanged()">
      <ElInput
        v-model="filters.q"
        aria-label="资料关键词"
        placeholder="搜索标题或正文"
        maxlength="120"
        clearable
        @clear="filterChanged()"
      />
      <ElSelect
        v-model="filters.type"
        clearable
        aria-label="资料类型筛选"
        placeholder="全部类型"
        @change="filterChanged()"
        ><ElOption value="MARKDOWN" label="Markdown 文档" /><ElOption value="API" label="接口文档" /><ElOption
          value="PROTOTYPE"
          label="原型" /><ElOption value="UI" label="UI 设计"
      /></ElSelect>
      <ElSelect
        v-model="filters.state"
        clearable
        aria-label="资料发布情况"
        placeholder="全部资料"
        @change="filterChanged()"
        ><ElOption value="published" label="已有正式版本" /><ElOption value="draft" label="尚未发布"
      /></ElSelect>
      <ElButton native-type="submit">查找</ElButton>
    </form>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!documents.length" class="state-card empty-card">
      <ElEmpty description="暂无可查看的资料" />
    </div>
    <div v-else class="document-grid">
      <RouterLink
        v-for="document in documents"
        :key="document.id"
        :to="{
          path: `/projects/${projectId()}/documents/${document.id}`,
          query: { ...scopeQuery(projectScope(route)), from: route.fullPath },
        }"
        class="project-card document-card"
      >
        <div class="project-card-top">
          <span class="project-key">{{ documentTypeLabel(document.type) }}</span
          ><StatusBadge
            kind="document-status"
            :value="document.currentVersionId ? 'PUBLISHED' : 'DRAFT'"
            :label="document.currentVersionId ? `正式版 v${document.latestVersionNumber}` : '草稿'"
          /><StatusBadge
            v-if="document.currentVersionId && document.draftDirty"
            kind="document-status"
            value="CHANGED"
            size="small"
          />
        </div>
        <h2>{{ document.title }}</h2>
        <div
          class="document-card-summary markdown-preview rich-content"
          v-html="renderMarkdown(document.summary || '暂无摘要')"
        ></div>
        <div class="project-card-foot">
          <span>{{
            document.subsystemId
              ? subsystems.find((item) => item.id === document.subsystemId)?.name || '子系统'
              : '项目公共区'
          }}</span
          ><span v-if="document.draftDirty && document.currentVersionId"> · 有未发布草稿</span
          ><span class="card-arrow">→</span>
        </div>
      </RouterLink>
    </div>
    <ElPagination
      v-if="total > 20"
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="filterChanged"
    />
    <ElDialog
      v-model="dialog"
      title="新建资料"
      width="min(540px, 92vw)"
      :close-on-click-modal="!saving"
      :show-close="!saving"
    >
      <ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="create"
        ><ElFormItem label="资料类型"
          ><ElSelect v-model="form.type" :disabled="saving"
            ><ElOption
              v-for="choice in typeOptions"
              :key="choice.value"
              :value="choice.value"
              :label="choice.label" /></ElSelect
        ></ElFormItem>
        <ElFormItem label="资料标题"
          ><ElInput v-model="form.title" maxlength="200" :disabled="saving"
        /></ElFormItem>
        <ElFormItem label="归属范围"
          ><ElSelect
            v-model="form.subsystemId"
            placeholder="项目公共区"
            :disabled="saving || projectScope(route) !== undefined"
            ><ElOption value="" label="项目公共区" /><ElOption
              v-for="scope in subsystems"
              :key="scope.id"
              :value="scope.id"
              :label="scope.name" /></ElSelect></ElFormItem
      ></ElForm>
      <template #footer
        ><ElButton :disabled="saving" @click="dialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="create">创建草稿</ElButton></template
      >
    </ElDialog>
  </section>
</template>
