<script setup lang="ts">
import { randomUuid } from '../../shared/uuid'
import StatusBadge from '../../shared/StatusBadge.vue'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ActionMenu from '../../shared/ActionMenu.vue'
import {
  projectScope,
  scopeQuery,
  safeWorkspaceReturn,
  workspaceReturnLabel,
} from '../../shared/project-scope'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { errorMessage } from '../../shared/http'
import { renderMarkdown } from '../../shared/markdown'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { getProject, listMembers } from '../projects/api'
import type { ProjectDetail, ProjectMember } from '../projects/api'
import { fixedVersionUrl, listAllDocuments, listVersions } from '../documents/api'
import type { DocumentSummary, Version } from '../documents/api'
import { listAllWork, workStatusLabel, workTypeLabel, workUrl } from '../workitems/api'
import type { WorkSummary } from '../workitems/api'
import {
  getRelease,
  linkReleaseDocument,
  linkReleaseWorkBatch,
  publishRelease,
  releaseInput,
  removeReleaseDocument,
  removeReleaseWork,
  updateRelease,
} from './api'
import type { ReleaseDetail, ReleaseDocument, ReleaseInput, ReleaseWork } from './api'
import ReleaseEditor from './ReleaseEditor.vue'

const route = useRoute()
const projectId = () => String(route.params.id),
  releaseId = () => String(route.params.releaseId)
const project = ref<ProjectDetail | null>(null),
  detail = ref<ReleaseDetail | null>(null),
  members = ref<ProjectMember[]>([])
const busy = ref(true),
  saving = ref(false),
  optionsBusy = ref(false),
  error = ref(''),
  actionError = ref('')
useVisibleErrors(error, actionError)
const editing = ref(false),
  workDialog = ref(false),
  docDialog = ref(false),
  publishDialog = ref(false)
const editor = ref<InstanceType<typeof ReleaseEditor> | null>(null)
const editForm = ref<ReleaseInput>({
  versionLabel: '',
  title: '',
  ownerId: '',
  targetDate: null,
  description: '',
  releaseNotes: '',
  status: 'PLANNED',
})
const workOptions = ref<WorkSummary[]>([]),
  documents = ref<DocumentSummary[]>([]),
  versions = ref<Version[]>([])
const selectedWork = ref<string[]>([]),
  selectedDoc = ref(''),
  selectedVersion = ref('')
const publication = reactive({ releaseNotes: '', exceptionReason: '', requestKey: '' })
const publicationBaseline = ref('')
const publicationDirty = computed(
  () =>
    publishDialog.value &&
    JSON.stringify([publication.releaseNotes, publication.exceptionReason]) !== publicationBaseline.value,
)
const failedChecks = computed(() => detail.value?.checks.filter((check) => !check.passed) || [])
const passedChecks = computed(() => (detail.value?.checks.length || 0) - failedChecks.value.length)
async function canLeave() {
  if (saving.value) return false
  if (editing.value && !(await (editor.value?.confirmDiscard() ?? true))) return false
  const workDirty = workDialog.value && selectedWork.value.length > 0
  if (!publicationDirty.value && !workDirty) return true
  try {
    await ElMessageBox.confirm(
      workDirty
        ? '所选工作项尚未加入版本，离开会丢弃本次选择。'
        : '本次发布说明尚未登记，离开会丢弃这些输入。',
      workDirty ? '工作项尚未加入' : '发布尚未登记',
      {
        confirmButtonText: '放弃并继续',
        cancelButtonText: '继续填写',
        type: 'warning',
      },
    )
    publicationBaseline.value = JSON.stringify([publication.releaseNotes, publication.exceptionReason])
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async () => {
  if (!(await canLeave())) return false
  editing.value = workDialog.value = docDialog.value = publishDialog.value = false
  optionsRequestId += 1
  versionRequestId += 1
})
const unregister = registerContextLeaveCheck(canLeave)
function beforeUnload(event: BeforeUnloadEvent) {
  if (publicationDirty.value || (workDialog.value && selectedWork.value.length)) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
  requestId += 1
  optionsRequestId += 1
  versionRequestId += 1
})
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
async function closePublish(done: () => void) {
  if (await canLeave()) done()
}
let requestId = 0,
  optionsRequestId = 0,
  versionRequestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [p, release, people] = await Promise.all([
      getProject(projectId()),
      getRelease(projectId(), releaseId()),
      listMembers(projectId()),
    ])
    if (current === requestId) {
      project.value = p
      detail.value = release
      members.value = people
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
watch(() => route.fullPath, load, { immediate: true })
async function act(action: () => Promise<ReleaseDetail>, done?: () => void) {
  if (saving.value) return
  saving.value = true
  actionError.value = ''
  try {
    detail.value = await action()
    done?.()
  } catch (cause) {
    actionError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function openEdit() {
  if (!detail.value) return
  editForm.value = releaseInput(detail.value.release)
  actionError.value = ''
  editing.value = true
}
function saveInfo(input: ReleaseInput) {
  void act(
    () => updateRelease(projectId(), releaseId(), input),
    () => {
      editor.value?.markSaved()
      editing.value = false
      ElMessage.success('交付版本信息已保存')
    },
  )
}
function prepare() {
  if (!detail.value) return
  const input = { ...releaseInput(detail.value.release), status: 'READY' as const }
  void act(() => updateRelease(projectId(), releaseId(), input))
}
async function openWork() {
  workDialog.value = true
  selectedWork.value = []
  actionError.value = ''
  workOptions.value = []
  optionsBusy.value = true
  const current = ++optionsRequestId,
    pid = projectId()
  try {
    const items = await listAllWork(pid)
    if (current === optionsRequestId && workDialog.value && pid === projectId())
      workOptions.value = items.filter(
        (item) => item.targetVersion?.toLowerCase() !== detail.value?.release.versionLabel.toLowerCase(),
      )
  } catch (cause) {
    if (current === optionsRequestId && workDialog.value) actionError.value = errorMessage(cause)
  } finally {
    if (current === optionsRequestId) optionsBusy.value = false
  }
}
function saveWork() {
  const items = workOptions.value.filter((item) => selectedWork.value.includes(item.id)),
    current = detail.value
  if (!items.length || !current) {
    actionError.value = '请选择工作项'
    return
  }
  void act(
    () =>
      linkReleaseWorkBatch(
        projectId(),
        releaseId(),
        items.map(({ id, revision }) => ({ id, revision })),
        current.release.revision,
      ),
    () => (workDialog.value = false),
  )
}
async function unlinkWork(item: ReleaseWork) {
  const current = detail.value
  if (!current) return
  try {
    await ElMessageBox.confirm(`将“${item.title}”移出此版本，并清空其目标交付版本。`, '移出发布清单', {
      confirmButtonText: '移出',
      cancelButtonText: '保留',
      type: 'warning',
    })
  } catch {
    return
  }
  void act(() =>
    removeReleaseWork(projectId(), releaseId(), item.id, item.revision, current.release.revision),
  )
}
async function openDoc() {
  docDialog.value = true
  selectedDoc.value = selectedVersion.value = ''
  versions.value = []
  documents.value = []
  actionError.value = ''
  optionsBusy.value = true
  const current = ++optionsRequestId,
    pid = projectId()
  try {
    const docs = await listAllDocuments(pid, { state: 'published' })
    if (current === optionsRequestId && docDialog.value && pid === projectId()) documents.value = docs
  } catch (cause) {
    if (current === optionsRequestId && docDialog.value) actionError.value = errorMessage(cause)
  } finally {
    if (current === optionsRequestId) optionsBusy.value = false
  }
}
async function chooseDocument(documentId: string) {
  selectedVersion.value = ''
  versions.value = []
  optionsBusy.value = true
  const current = ++versionRequestId,
    pid = projectId()
  try {
    const result = await listVersions(pid, documentId)
    if (
      current === versionRequestId &&
      docDialog.value &&
      selectedDoc.value === documentId &&
      pid === projectId()
    ) {
      versions.value = result
      selectedVersion.value = result[0]?.id || ''
    }
  } catch (cause) {
    if (current === versionRequestId && docDialog.value) actionError.value = errorMessage(cause)
  } finally {
    if (current === versionRequestId) optionsBusy.value = false
  }
}
function saveDocument() {
  const current = detail.value
  if (!current) return
  if (!selectedDoc.value || !selectedVersion.value) {
    actionError.value = '请选择资料及固定版本'
    return
  }
  void act(
    () =>
      linkReleaseDocument(
        projectId(),
        releaseId(),
        selectedDoc.value,
        selectedVersion.value,
        current.release.revision,
      ),
    () => (docDialog.value = false),
  )
}
async function unlinkDocument(doc: ReleaseDocument) {
  const current = detail.value
  if (!current) return
  try {
    await ElMessageBox.confirm(`将“${doc.title}”移出此版本的资料清单。`, '移出固定资料', {
      confirmButtonText: '移出',
      cancelButtonText: '保留',
      type: 'warning',
    })
  } catch {
    return
  }
  void act(() => removeReleaseDocument(projectId(), releaseId(), doc.documentId, current.release.revision))
}
function openPublish() {
  if (!detail.value) return
  Object.assign(publication, {
    releaseNotes: detail.value.release.releaseNotes,
    exceptionReason: '',
    requestKey: randomUuid(),
  })
  publicationBaseline.value = JSON.stringify([publication.releaseNotes, publication.exceptionReason])
  actionError.value = ''
  publishDialog.value = true
}
function publish() {
  const current = detail.value
  if (!current) return
  if (!publication.releaseNotes.trim()) {
    actionError.value = '请填写发布说明'
    return
  }
  if (failedChecks.value.length && !publication.exceptionReason.trim()) {
    actionError.value = '仍有未通过检查的工作项，请填写例外原因'
    return
  }
  void act(
    () => publishRelease(projectId(), releaseId(), { ...publication, revision: current.release.revision }),
    () => {
      publicationBaseline.value = JSON.stringify([publication.releaseNotes, publication.exceptionReason])
      publishDialog.value = false
      ElMessage.success('发布记录已保存')
    },
  )
}
const workDestination = (item: ReleaseWork) => ({
  path: workUrl(item.projectId, item.id),
  query: { ...scopeQuery(item.subsystemId), from: route.fullPath },
})
const documentDestination = (doc: ReleaseDocument) => ({
  path: fixedVersionUrl(projectId(), doc.documentId, doc.versionId),
  query: { ...scopeQuery(doc.subsystemId), from: route.fullPath },
})
</script>
<template>
  <section>
    <RouterLink
      :to="
        safeWorkspaceReturn(route.query.from, projectId()) || {
          path: `/projects/${projectId()}/releases`,
          query: scopeQuery(projectScope(route)),
        }
      "
      class="back-link"
      >←
      {{
        workspaceReturnLabel(
          safeWorkspaceReturn(route.query.from, projectId()) || `/projects/${projectId()}/releases`,
          '返回交付版本',
        )
      }}</RouterLink
    >
    <ElSkeleton v-if="busy" :rows="8" animated class="state-card" />
    <div v-else-if="!detail" class="state-card">
      <ElAlert v-if="error" :title="error" type="error" :closable="false" /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <template v-else>
      <div class="page-heading">
        <div>
          <span class="eyebrow">{{ project?.project.projectKey }} · {{ detail.release.versionLabel }}</span>
          <h1>{{ detail.release.title }}</h1>
          <p class="muted">
            负责人：{{ detail.release.ownerName }} · 目标：{{ detail.release.targetDate || '未设置' }}
          </p>
        </div>
        <div class="heading-actions">
          <StatusBadge kind="release-status" :value="detail.release.status" /><ElButton
            v-if="detail.canManage"
            type="primary"
            :disabled="saving || detail.partialAccess"
            @click="openPublish"
            >登记发布</ElButton
          ><ActionMenu
            v-if="detail.canManage"
            label="交付版本设置"
            :disabled="saving"
            :actions="[
              { key: 'edit', label: '编辑版本信息', icon: 'edit' },
              ...(detail.release.status === 'PLANNED'
                ? [{ key: 'prepare', label: '标记为待发布', icon: 'tasks' as const }]
                : []),
            ]"
            @select="$event === 'edit' ? openEdit() : prepare()"
          />
        </div>
      </div>
      <ProjectNavigation :project-id="projectId()" />
      <ElAlert
        v-if="actionError && !editing && !workDialog && !docDialog && !publishDialog"
        :title="actionError"
        type="error"
        :closable="false"
        class="form-alert"
      />
      <ElAlert
        v-if="detail.partialAccess"
        title="部分关联内容不在当前可见范围内。发布需要完整的版本范围权限。"
        type="info"
        :closable="false"
        class="form-alert"
      />
      <p v-if="detail.release.description" class="release-description">{{ detail.release.description }}</p>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>{{ detail.publication ? '发布时的工作清单' : '发布准备检查' }}</h2>
            <p class="muted">
              {{
                detail.publication
                  ? '以下状态固定于登记发布时，点击工作项可查看当前状态。'
                  : '默认检查任务验收与 BUG 回归；有未通过项时，项目经理需填写例外原因。'
              }}
            </p>
          </div>
          <ElButton v-if="detail.canManage" :disabled="saving" @click="openWork">加入工作项</ElButton>
        </div>
        <div class="release-check-summary">
          <strong>{{ passedChecks }} / {{ detail.checks.length }}</strong
          ><span>当前可见工作项通过检查</span
          ><ElTag v-if="failedChecks.length" type="warning" effect="plain"
            >{{ failedChecks.length }} 项未通过</ElTag
          >
        </div>
        <ElEmpty v-if="!detail.workItems.length" description="当前清单暂无可查看的工作项" :image-size="70" />
        <div v-else class="release-work-list">
          <div v-for="item in detail.workItems" :key="item.id" class="release-work-row">
            <span
              class="release-check-mark"
              :class="{ 'is-passed': detail.checks.find((c) => c.itemId === item.id)?.passed }"
              aria-hidden="true"
              >{{ detail.checks.find((c) => c.itemId === item.id)?.passed ? '✓' : '!' }}</span
            >
            <div class="release-work-body">
              <RouterLink :to="workDestination(item)"
                ><span class="project-key">{{ item.itemKey }}</span> · {{ item.title }}</RouterLink
              >
              <p class="field-help">
                {{ workTypeLabel(item.type) }} ·
                {{ detail.checks.find((c) => c.itemId === item.id)?.message }}
              </p>
              <p v-if="item.type === 'BUG' && item.fixVersion" class="field-help">
                修复版本：{{ item.fixVersion }}
              </p>
              <details v-if="item.type === 'BUG' && (item.fixSummary || item.verificationNote)">
                <summary>{{ detail.publication ? '发布时的修复与回归记录' : '修复与回归记录' }}</summary>
                <p v-if="item.fixSummary" class="field-help">修复说明</p>
                <div
                  v-if="item.fixSummary"
                  class="markdown-preview rich-content"
                  v-html="renderMarkdown(item.fixSummary)"
                />
                <p v-if="item.verificationNote" class="field-help">测试回归</p>
                <div
                  v-if="item.verificationNote"
                  class="markdown-preview rich-content"
                  v-html="renderMarkdown(item.verificationNote)"
                />
              </details>
            </div>
            <StatusBadge kind="work-status" :value="item.status" /><ElButton
              v-if="detail.canManage"
              text
              :disabled="saving"
              @click="unlinkWork(item)"
              >移出</ElButton
            >
          </div>
        </div>
      </article>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>固定资料版本 · {{ detail.documents.length }}</h2>
            <p class="muted">资料发布新版后，此处引用仍指向选定的固定版本。</p>
          </div>
          <ElButton v-if="detail.canManage" :disabled="saving" @click="openDoc">加入固定资料</ElButton>
        </div>
        <ElEmpty
          v-if="!detail.documents.length"
          description="当前清单暂无可查看的固定资料"
          :image-size="70"
        />
        <div v-else class="attachment-list">
          <div v-for="doc in detail.documents" :key="doc.documentId" class="release-document-row">
            <RouterLink :to="documentDestination(doc)" class="attachment-link"
              ><strong>{{ doc.title }}</strong
              ><span>{{ doc.versionLabel }} · v{{ doc.versionNumber }}</span
              ><span>查看 →</span></RouterLink
            ><ElButton v-if="detail.canManage" text :disabled="saving" @click="unlinkDocument(doc)"
              >移出</ElButton
            >
          </div>
        </div>
      </article>
      <article class="detail-panel section-panel">
        <h2>{{ detail.publication ? '发布记录' : '发布说明草稿' }}</h2>
        <template v-if="detail.publication"
          ><p class="muted">
            {{ detail.publication.publisherName }} 于
            {{ new Date(detail.publication.publishedAt).toLocaleString('zh-CN') }} 登记发布
          </p>
          <ElAlert
            v-if="detail.publication.exceptionReason"
            :title="`例外原因：${detail.publication.exceptionReason}`"
            type="warning"
            :closable="false"
            class="form-alert"
          />
          <div
            class="markdown-preview rich-content"
            v-html="renderMarkdown(detail.publication.releaseNotes)"
          />
          <p class="field-help">工作项状态继续按原流程流转，BUG 部署关闭仍由负责人处理。</p></template
        ><template v-else
          ><div
            v-if="detail.release.releaseNotes"
            class="markdown-preview rich-content"
            v-html="renderMarkdown(detail.release.releaseNotes)"
          />
          <p v-else class="muted">尚未填写发布说明，可在版本设置中准备。</p></template
        >
      </article>
    </template>
    <ElDialog
      v-model="editing"
      title="编辑交付版本"
      width="min(700px, 94vw)"
      :before-close="closeEditor"
      :close-on-click-modal="false"
      :show-close="!saving"
      ><ElAlert
        v-if="actionError"
        :title="actionError"
        type="error"
        :closable="false"
        class="form-alert" /><ReleaseEditor
        v-if="editing"
        ref="editor"
        :initial="editForm"
        :members="members"
        :busy="saving"
        editing
        @submit="saveInfo"
        @cancel="closeEditor(() => (editing = false))"
    /></ElDialog>
    <ElDialog
      v-model="workDialog"
      title="加入工作项"
      width="min(600px, 94vw)"
      :before-close="closeEditor"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert v-if="actionError" :title="actionError" type="error" :closable="false" class="form-alert" />
      <p class="muted">将所选工作项的目标交付版本改为 {{ detail?.release.versionLabel }}。</p>
      <ElSelect
        v-model="selectedWork"
        multiple
        :multiple-limit="100"
        filterable
        placeholder="选择同项目工作项，可多选"
        aria-label="选择加入版本的工作项"
        :loading="optionsBusy"
        :disabled="saving || optionsBusy"
        ><ElOption
          v-for="item in workOptions"
          :key="item.id"
          :value="item.id"
          :label="`${item.itemKey} · ${item.title} · ${workStatusLabel(item.status)}`"
      /></ElSelect>
      <div v-if="selectedWork.length" class="release-work-preview">
        <p>将修改 {{ selectedWork.length }} 个工作项的目标版本：</p>
        <ul>
          <li v-for="item in workOptions.filter((item) => selectedWork.includes(item.id))" :key="item.id">
            {{ item.itemKey }} · {{ item.title }}：{{ item.targetVersion || '未设置' }} →
            {{ detail?.release.versionLabel }}
          </li>
        </ul>
        <p class="muted">提交前会统一检查权限和版本，任何一项不通过则整批不保存。</p>
      </div>
      <template #footer
        ><ElButton :disabled="saving" @click="closeEditor(() => (workDialog = false))">取消</ElButton
        ><ElButton
          type="primary"
          :loading="saving"
          :disabled="optionsBusy || !selectedWork.length"
          @click="saveWork"
          >{{ selectedWork.length ? `确认加入 ${selectedWork.length} 项` : '加入此版本' }}</ElButton
        ></template
      ></ElDialog
    >
    <ElDialog
      v-model="docDialog"
      title="加入固定资料版本"
      width="min(600px, 94vw)"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert v-if="actionError" :title="actionError" type="error" :closable="false" class="form-alert" />
      <p>选择正式资料</p>
      <ElSelect
        v-model="selectedDoc"
        filterable
        placeholder="选择正式资料"
        aria-label="交付资料"
        :disabled="saving"
        :loading="optionsBusy"
        @change="chooseDocument"
        ><ElOption v-for="doc in documents" :key="doc.id" :value="doc.id" :label="doc.title"
      /></ElSelect>
      <p>固定版本</p>
      <ElSelect
        v-model="selectedVersion"
        aria-label="交付资料固定版本"
        placeholder="选择版本"
        :disabled="saving || optionsBusy"
        ><ElOption
          v-for="version in versions"
          :key="version.id"
          :value="version.id"
          :label="`${version.versionLabel} · ${version.changeSummary}`" /></ElSelect
      ><template #footer
        ><ElButton :disabled="saving" @click="docDialog = false">取消</ElButton
        ><ElButton
          type="primary"
          :loading="saving"
          :disabled="optionsBusy || !selectedVersion"
          @click="saveDocument"
          >加入固定版本</ElButton
        ></template
      ></ElDialog
    >
    <ElDialog
      v-model="publishDialog"
      title="登记发布"
      width="min(650px, 94vw)"
      :close-on-click-modal="false"
      :before-close="closePublish"
      :show-close="!saving"
      ><ElAlert v-if="actionError" :title="actionError" type="error" :closable="false" class="form-alert" />
      <p class="muted">登记交付结果后，工作清单、检查结果与资料引用会保存为固定记录。</p>
      <ElAlert
        v-if="failedChecks.length"
        :title="`${failedChecks.length} 项检查未通过；例外发布需要项目经理填写原因。`"
        type="warning"
        :closable="false"
        class="form-alert"
      />
      <p>发布说明</p>
      <ElInput
        v-model="publication.releaseNotes"
        type="textarea"
        :rows="6"
        maxlength="20000"
        aria-label="发布说明"
        :disabled="saving"
        placeholder="本次交付内容、影响范围与使用说明"
      /><template v-if="failedChecks.length"
        ><p>例外原因</p>
        <ElInput
          v-model="publication.exceptionReason"
          type="textarea"
          :rows="3"
          maxlength="3000"
          aria-label="例外发布原因"
          :disabled="saving"
          placeholder="说明未通过项、接受的风险与后续安排"
      /></template>
      <p class="field-help">发布说明与例外原因对项目成员可见。</p>
      <template #footer
        ><ElButton :disabled="saving" @click="closePublish(() => (publishDialog = false))">继续准备</ElButton
        ><ElButton type="primary" :loading="saving" :disabled="detail?.partialAccess" @click="publish"
          >确认登记发布</ElButton
        ></template
      ></ElDialog
    >
  </section>
</template>
