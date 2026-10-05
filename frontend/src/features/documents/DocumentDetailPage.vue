<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import ActionMenu from '../../shared/ActionMenu.vue'
import {
  projectScope,
  scopeQuery,
  safeWorkspaceReturn,
  workspaceReturnLabel,
} from '../../shared/project-scope'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import { ElAlert, ElButton, ElEmpty, ElOption, ElSelect, ElSkeleton } from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { personalReturnPath } from '../../shared/workspace-navigation'
import { announceInboxChange, completeTodo, listTodos } from '../inbox/api'
import { getProject } from '../projects/api'
import type { ProjectDetail } from '../projects/api'
import {
  documentTypeLabel,
  fixedVersionUrl,
  getDocument,
  getVersion,
  listVersions,
  setFollowing,
} from './api'
import type { DocumentDetail, Version } from './api'
import DocumentEditor from './DocumentEditor.vue'
import DiscussionPanel from './DiscussionPanel.vue'
import VersionReader from './VersionReader.vue'
import { renderMarkdown } from './markdown'

const route = useRoute()
const auth = useAuthStore()
const projectId = () => String(route.params.id)
const documentId = () => String(route.params.documentId)
const fixedVersionId = () => (route.params.versionId ? String(route.params.versionId) : null)
const detail = ref<DocumentDetail | null>(null)
const project = ref<ProjectDetail | null>(null)
const versions = ref<Version[]>([])
const fixedVersion = ref<Version | null>(null)
const tab = ref<'published' | 'draft' | 'versions' | 'discussion'>('published')
const editor = ref<{ confirmLeave: () => Promise<boolean> } | null>(null)
const canLeaveDraft = () => tab.value !== 'draft' || (editor.value?.confirmLeave() ?? true)
async function changeTab(value: string) {
  if (value !== 'published' && value !== 'draft' && value !== 'versions' && value !== 'discussion') return
  if (value === tab.value) return
  if (await canLeaveDraft()) tab.value = value
}
onBeforeRouteLeave(canLeaveDraft)
onBeforeRouteUpdate(canLeaveDraft)
const compareId = ref('')
const selectedLine = ref<number | null>(null)
const busy = ref(true)
const acting = ref(false)
const error = ref('')
const confirmationIds = ref<string[]>([])
const confirming = ref(false)
const confirmationDone = ref(false)
useVisibleErrors(error)
const archived = computed(() => project.value?.project.status === 'ARCHIVED')
const manager = computed(() => project.value?.roles.includes('MANAGER') || false)
const shownVersion = computed(() =>
  fixedVersionId() ? fixedVersion.value : detail.value?.currentVersion || null,
)
const lead = computed(() =>
  tab.value === 'draft' && detail.value?.draft && !fixedVersionId()
    ? detail.value.draft
    : shownVersion.value || detail.value?.document,
)
const returnPath = computed(
  () => personalReturnPath(route.query.from) || safeWorkspaceReturn(route.query.from, projectId()),
)
const compareVersion = computed(
  () => versions.value.find((version) => version.id === compareId.value) || null,
)
let requestId = 0
let loadedResource = ''
async function load(silent = false) {
  const resource = `${projectId()}/${documentId()}/${fixedVersionId() || ''}`
  const current = ++requestId
  if (!silent) busy.value = true
  error.value = ''
  confirmationIds.value = []
  confirmationDone.value = false
  try {
    const [currentDetail, currentProject, history, selected] = await Promise.all([
      getDocument(projectId(), documentId()),
      getProject(projectId()),
      listVersions(projectId(), documentId()),
      fixedVersionId() ? getVersion(projectId(), documentId(), fixedVersionId()!) : Promise.resolve(null),
    ])
    if (current === requestId) {
      detail.value = currentDetail
      project.value = currentProject
      versions.value = history
      fixedVersion.value = selected
      if (resource !== loadedResource) {
        tab.value =
          !currentDetail.currentVersion && currentDetail.draft && !fixedVersionId() ? 'draft' : 'published'
        loadedResource = resource
      }
      if (history.length > 1)
        compareId.value =
          history.find((item) => item.id !== (selected?.id || currentDetail.currentVersion?.id))?.id || ''
      const version = selected || currentDetail.currentVersion
      if (version && !archived.value) {
        if (current === requestId) busy.value = false
        try {
          const todos = await listTodos('OPEN', 1, {
            projectId: projectId(),
            documentId: documentId(),
            versionId: version.id,
            kind: 'VERSION_CONFIRM',
          })
          if (current === requestId)
            confirmationIds.value = todos.items
              .filter(
                (todo) =>
                  todo.projectId === projectId() &&
                  todo.documentId === documentId() &&
                  todo.versionId === version.id &&
                  todo.kind === 'VERSION_CONFIRM' &&
                  todo.status === 'OPEN',
              )
              .map((todo) => todo.id)
        } catch (cause) {
          if (current === requestId) error.value = `读取阅读确认待办失败：${errorMessage(cause)}`
        }
      }
    }
  } catch (cause) {
    if (current === requestId) {
      detail.value = null
      error.value = errorMessage(cause)
    }
  } finally {
    if (current === requestId) busy.value = false
  }
}
async function confirmReading() {
  if (confirming.value || !confirmationIds.value.length) return
  const resource = loadedResource
  const versionId = shownVersion.value?.id
  const ids = [...confirmationIds.value]
  confirming.value = true
  error.value = ''
  try {
    for (const id of ids) await completeTodo(id)
    announceInboxChange()
    if (resource === loadedResource && versionId === shownVersion.value?.id) {
      confirmationIds.value = []
      confirmationDone.value = true
    }
  } catch (cause) {
    if (resource === loadedResource) error.value = errorMessage(cause)
    announceInboxChange()
  } finally {
    confirming.value = false
  }
}
async function follow() {
  if (!detail.value || acting.value) return
  acting.value = true
  error.value = ''
  try {
    await setFollowing(projectId(), documentId(), !detail.value.following)
    detail.value = { ...detail.value, following: !detail.value.following }
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = false
  }
}
async function copyFixed() {
  if (!shownVersion.value) return
  try {
    await globalThis.navigator.clipboard.writeText(
      globalThis.location.origin + fixedVersionUrl(projectId(), documentId(), shownVersion.value.id),
    )
  } catch {
    error.value = '复制链接失败，请从地址栏复制固定版本链接'
  }
}
function lineSelected(line: number) {
  selectedLine.value = line
  tab.value = 'discussion'
}
function published() {
  tab.value = 'published'
  load(true)
}
watch(
  () => [route.params.id, route.params.documentId, route.params.versionId],
  () => load(),
  { immediate: true },
)
</script>

<template>
  <section>
    <RouterLink
      :to="
        returnPath || {
          path: `/projects/${projectId()}/documents`,
          query: scopeQuery(projectScope(route)),
        }
      "
      class="back-link"
      >←
      {{
        workspaceReturnLabel(returnPath || `/projects/${projectId()}/documents`, '返回资料中心')
      }}</RouterLink
    >
    <ElSkeleton v-if="busy" :rows="9" animated class="state-card" />
    <div v-else-if="error && !detail" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load()"
        >重试</ElButton
      >
    </div>
    <template v-else-if="detail"
      ><div class="page-heading">
        <div>
          <span class="eyebrow"
            >{{ documentTypeLabel(detail.document.type) }} · {{ project?.project.projectKey }}</span
          >
          <h1>{{ lead?.title }}</h1>
          <div
            class="muted markdown-preview rich-content document-lead"
            v-html="renderMarkdown(lead?.summary || '暂无摘要')"
          ></div>
        </div>
        <div class="heading-actions">
          <StatusBadge
            kind="document-status"
            :value="tab === 'draft' ? 'DRAFT' : shownVersion ? 'PUBLISHED' : 'DRAFT'"
            :label="
              tab === 'draft'
                ? '编辑草稿 · 未发布'
                : fixedVersion
                  ? `固定版本 ${fixedVersion.versionLabel}`
                  : shownVersion
                    ? `当前正式版 ${shownVersion.versionLabel}`
                    : '未发布草稿'
            "
          /><ElButton v-if="shownVersion && !fixedVersionId()" :loading="acting" @click="follow">{{
            detail.following ? '取消关注' : '关注更新'
          }}</ElButton
          ><ActionMenu
            v-if="shownVersion"
            label="资料操作"
            :actions="[{ key: 'copy', label: '复制固定版本链接', icon: 'copy' }]"
            @select="copyFixed"
          />
        </div>
      </div>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
      <ElAlert
        v-if="detail.document.draftDirty && tab !== 'draft' && detail.draft && !fixedVersionId()"
        title="有未发布的草稿改动；当前展示正式版本。"
        type="info"
        :closable="false"
        class="form-alert"
      />
      <div
        v-if="tab === 'published' && (confirmationIds.length || confirmationDone)"
        class="reading-confirmation section-panel"
      >
        <p>
          {{
            confirmationDone ? '已确认阅读此固定版本。' : '此固定版本需要你确认阅读。确认只完成对应资料待办。'
          }}
        </p>
        <ElButton v-if="confirmationIds.length" type="primary" :loading="confirming" @click="confirmReading"
          >确认已阅读此版本</ElButton
        >
        <RouterLink v-if="returnPath?.startsWith('/my-work')" :to="returnPath"
          ><ElButton>返回我的资料待办</ElButton></RouterLink
        >
      </div>
      <div v-if="fixedVersion" class="version-note">
        <RouterLink
          :to="{
            path: `/projects/${projectId()}/documents/${documentId()}`,
            query: { ...scopeQuery(projectScope(route)), from: route.query.from },
          }"
          >查看当前正式版与草稿 →</RouterLink
        >
      </div>
      <SegmentedControl
        :model-value="tab"
        @update:model-value="changeTab"
        label="资料视图"
        class="section-tabs"
        :options="[
          { value: 'published', label: '正式内容', disabled: !shownVersion },
          ...(detail.draft && !fixedVersionId()
            ? [{ value: 'draft', label: `编辑草稿${detail.document.draftDirty ? ' · 待发布' : ''}` }]
            : []),
          { value: 'versions', label: '版本历史' },
          { value: 'discussion', label: '版本讨论', disabled: !shownVersion },
        ]"
      />
      <VersionReader
        v-if="tab === 'published' && shownVersion"
        :version="shownVersion"
        :type="detail.document.type"
        :project-id="projectId()"
        :document-id="documentId()"
        @line-selected="lineSelected"
      />
      <DocumentEditor
        v-else-if="tab === 'draft' && detail.draft && !fixedVersionId()"
        ref="editor"
        :draft="detail.draft"
        :type="detail.document.type"
        :project-id="projectId()"
        :document-id="documentId()"
        :next-version-number="detail.document.latestVersionNumber + 1"
        :draft-dirty="detail.document.draftDirty"
        :archived="archived"
        :reusable-version-id="detail.currentVersion?.id"
        :reusable-attachment-count="detail.currentVersion?.attachments.length || 0"
        @changed="load(true)"
        @published="published"
      />
      <article v-else-if="tab === 'versions'" class="detail-panel section-panel">
        <h2>版本历史</h2>
        <p class="muted">每个正式版本都保留发布时的正文、链接说明和附件。点击版本可获得固定链接。</p>
        <ElEmpty v-if="!versions.length" description="尚未发布版本" />
        <div v-else class="version-history">
          <RouterLink
            v-for="version in versions"
            :key="version.id"
            :to="{
              path: fixedVersionUrl(projectId(), documentId(), version.id),
              query: { ...scopeQuery(projectScope(route)), from: route.query.from },
            }"
            class="version-row"
            ><strong>{{ version.versionLabel }}</strong>
            <div
              class="markdown-preview rich-content version-row-summary"
              v-html="renderMarkdown(version.changeSummary)"
            ></div>
            <small>{{ new Date(version.publishedAt).toLocaleString('zh-CN') }}</small
            ><span>查看 →</span></RouterLink
          >
        </div>
        <div v-if="shownVersion && versions.length > 1" class="compare-panel">
          <h3>比较正文</h3>
          <ElSelect v-model="compareId" placeholder="选择另一版本"
            ><ElOption
              v-for="version in versions.filter((item) => item.id !== shownVersion?.id)"
              :key="version.id"
              :value="version.id"
              :label="version.versionLabel"
          /></ElSelect>
          <div v-if="compareVersion" class="compare-grid">
            <div>
              <strong>{{ compareVersion.versionLabel }}</strong>
              <pre>{{ compareVersion.body }}</pre>
            </div>
            <div>
              <strong>{{ shownVersion.versionLabel }}</strong>
              <pre>{{ shownVersion.body }}</pre>
            </div>
          </div>
        </div>
      </article>
      <DiscussionPanel
        v-else-if="tab === 'discussion' && shownVersion"
        :key="shownVersion.id"
        :project-id="projectId()"
        :document-id="documentId()"
        :version-id="shownVersion.id"
        :user-id="auth.user?.id || ''"
        :manager="manager"
        :archived="archived"
        :selected-line="selectedLine"
      />
    </template>
  </section>
</template>
