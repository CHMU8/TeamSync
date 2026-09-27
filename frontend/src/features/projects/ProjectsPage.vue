<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { defineAsyncComponent, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
  ElTag,
} from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { renderMarkdown } from '../../shared/markdown'
import { createProject, listProjects, priorityLabel, projectStatusLabel } from './api'
import type { Project } from './api'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))
const auth = useAuthStore()
const router = useRouter()
const projects = ref<Project[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const error = ref('')
const dialog = ref(false)
const saving = ref(false)
const saveError = ref('')
useVisibleErrors(error, saveError)
const form = reactive({ key: '', name: '', description: '', priority: 2 })
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await listProjects(page.value)
    if (current === requestId) {
      projects.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function openCreate() {
  Object.assign(form, { key: '', name: '', description: '', priority: 2 })
  saveError.value = ''
  dialog.value = true
}
async function save() {
  if (saving.value) return
  if (!form.name.trim() || !/^[A-Za-z][A-Za-z0-9]{0,11}$/.test(form.key)) {
    saveError.value = '请填写项目名称，以及以字母开头、最多 12 位的项目代号'
    return
  }
  if (form.description.length > 2000) {
    saveError.value = '项目说明不能超过 2000 字符'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    const result = await createProject(form)
    dialog.value = false
    await router.push(`/projects/${result.project.id}`)
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">PROJECT SPACE</span>
        <h1>项目空间</h1>
        <p class="muted">在各自的项目中保持同步，找到下一步要推进的事。</p>
      </div>
      <div class="heading-actions">
        <RouterLink to="/boards/projects"><ElButton>项目优先级看板</ElButton></RouterLink>
        <ElButton v-if="auth.user?.platformAdmin" type="primary" size="large" @click="openCreate"
          >＋ 新建项目</ElButton
        >
      </div>
    </div>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!projects.length" class="state-card empty-card">
      <ElEmpty description="暂无参与的项目"
        ><ElButton v-if="auth.user?.platformAdmin" type="primary" @click="openCreate"
          >创建第一个项目</ElButton
        >
        <p v-else class="muted">加入项目后，协作内容会显示在这里。</p></ElEmpty
      >
    </div>
    <template v-else
      ><div class="workspace-hero">
        <div>
          <span class="eyebrow">YOUR WORKSPACE</span>
          <h2>从想法到交付，保持同一节奏。</h2>
          <p>在项目中汇合资料、工作项和计划，让每个人都知道下一步。</p>
        </div>
        <div class="workspace-hero-stat">
          <strong>{{ total }}</strong>
          <span>可参与项目</span>
        </div>
      </div>
      <div class="project-grid">
        <RouterLink
          v-for="project in projects"
          :key="project.id"
          :to="`/projects/${project.id}`"
          class="project-card"
          ><div class="project-card-top">
            <span class="project-key">{{ project.projectKey }}</span
            ><ElTag :type="project.priority < 2 ? 'warning' : 'info'" effect="plain">{{
              priorityLabel(project.priority)
            }}</ElTag>
          </div>
          <h2>{{ project.name }}</h2>
          <div
            class="project-card-description markdown-preview rich-content"
            v-html="renderMarkdown(project.description || '这个项目还没有填写说明。')"
          ></div>
          <div class="project-card-foot">
            <span class="status-dot" aria-hidden="true"></span
            ><span>{{ projectStatusLabel(project.status) }}</span
            ><span class="card-arrow" aria-hidden="true">→</span>
          </div></RouterLink
        >
      </div>
      <ElPagination
        v-if="total > 12"
        v-model:current-page="page"
        :page-size="12"
        :total="total"
        layout="prev, pager, next"
        class="pagination"
        @current-change="load"
    /></template>
    <ElDialog
      v-model="dialog"
      title="新建项目"
      width="min(560px, 92vw)"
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
      <ElForm label-position="top" @submit.prevent="save"
        ><ElFormItem label="项目名称"
          ><ElInput
            v-model="form.name"
            maxlength="100"
            placeholder="例如：客户服务平台"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目代号"
          ><ElInput
            v-model="form.key"
            maxlength="12"
            placeholder="例如：SERVICE"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目说明"
          ><RichTextEditor
            v-model="form.description"
            label="项目说明"
            compact
            :max-length="2000"
            placeholder="说明项目目标与协作范围"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目优先级"
          ><ElSelect v-model="form.priority" :disabled="saving"
            ><ElOption
              v-for="priority in [0, 1, 2, 3]"
              :key="priority"
              :label="priorityLabel(priority)"
              :value="priority" /></ElSelect></ElFormItem
      ></ElForm>
      <template #footer
        ><ElButton :disabled="saving" @click="dialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="save">创建项目</ElButton></template
      >
    </ElDialog>
  </section>
</template>
