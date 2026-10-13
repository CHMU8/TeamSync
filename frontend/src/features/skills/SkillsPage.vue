<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElDrawer,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElPagination,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import AppIcon from '../../shared/AppIcon.vue'
import { errorMessage } from '../../shared/http'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { renderMarkdown } from '../../shared/markdown'
import { listProjectTree } from '../projects/api'
import type { Project } from '../projects/api'
import {
  adoptSkill,
  getSkill,
  getSkillVersion,
  inspectSkill,
  listSkills,
  publishSkill,
  saveSkill,
  withdrawSkill,
  visibilityLabel,
  workTypeLabel,
} from './api'
import type {
  Skill,
  SkillDetail,
  SkillFiles,
  SkillInput,
  SkillMetadata,
  SkillVisibility,
  VersionDetail,
  WorkType,
} from './api'
import { copyText, downloadSkillDraft, makeSkillDocument, newSkillFiles, readSkillImport } from './package'
import SkillCandidatePanel from './SkillCandidatePanel.vue'

const route = useRoute()
const workTypes: WorkType[] = ['REQUIREMENT', 'TASK', 'BUG']
const visibilityOptions: SkillVisibility[] = ['PRIVATE', 'PROJECT', 'INSTANCE']
const scopeTabs = [
  { key: 'shared', label: '共享 Skill' },
  { key: 'mine', label: '我的 Skill' },
  { key: 'builtin', label: '内置示例' },
]
const items = ref<Skill[]>([])
const total = ref(0)
const page = ref(1)
const scope = ref('shared')
const q = ref('')
const kind = ref('')
const projects = ref<Project[]>([])
const loading = ref(false)
const error = ref('')
const importInput = ref<HTMLInputElement>()
let listSerial = 0
async function load() {
  const serial = ++listSerial
  loading.value = true
  error.value = ''
  try {
    const result = await listSkills({
      scope: scope.value,
      q: q.value,
      workType: kind.value,
      page: page.value,
      size: 12,
    })
    if (serial !== listSerial) return
    items.value = result.items
    total.value = result.total
  } catch (cause) {
    if (serial === listSerial) error.value = errorMessage(cause)
  } finally {
    if (serial === listSerial) loading.value = false
  }
}
function filter() {
  page.value = 1
  void load()
}
function selectScope(value: string) {
  scope.value = value
  filter()
}
const drawer = ref(false)
const detail = ref<SkillDetail | null>(null)
const version = ref<VersionDetail | null>(null)
const selectedVersion = ref('')
const selectedFile = ref('SKILL.md')
const detailLoading = ref(false)
const detailBusy = ref(false)
const detailError = ref('')
const using = ref(false)
let detailSerial = 0
async function openSkill(skill: Skill) {
  drawer.value = true
  detailLoading.value = true
  detailError.value = ''
  detail.value = null
  version.value = null
  using.value = false
  const serial = ++detailSerial
  try {
    const result = await getSkill(skill.id)
    if (serial !== detailSerial) return
    detail.value = result
    // Preserve a personal pinned reference; do not replace it with latest.
    selectedVersion.value = result.skill.adoptedVersionId || result.skill.latestVersion?.id || ''
    if (selectedVersion.value) await loadVersion(selectedVersion.value, serial)
  } catch (cause) {
    if (serial === detailSerial) detailError.value = errorMessage(cause)
  } finally {
    if (serial === detailSerial) detailLoading.value = false
  }
}
async function loadVersion(id: string, serial = ++detailSerial) {
  version.value = null
  detailError.value = ''
  detailLoading.value = true
  selectedFile.value = 'SKILL.md'
  using.value = false
  try {
    const result = await getSkillVersion(id)
    if (serial === detailSerial) version.value = result
  } catch (cause) {
    if (serial === detailSerial) detailError.value = errorMessage(cause)
  } finally {
    if (serial === detailSerial) detailLoading.value = false
  }
}
function closeDetail() {
  detailSerial++
  version.value = null
  using.value = false
}
const versionFiles = computed(() => Object.keys(version.value?.version.files || {}))
const displayedText = computed(() => version.value?.version.files[selectedFile.value] || '')
const markdown = computed(() => {
  if (!selectedFile.value.endsWith('.md')) return ''
  const body =
    selectedFile.value === 'SKILL.md'
      ? displayedText.value.replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, '')
      : displayedText.value
  return renderMarkdown(body)
})
async function adopt() {
  if (!version.value || detailBusy.value) return
  const target = version.value.version.id
  detailBusy.value = true
  detailError.value = ''
  try {
    const result = await adoptSkill(target)
    if (version.value?.version.id === target) detail.value = result
    ElMessage.success('已引用此固定版本')
    void load()
  } catch (cause) {
    detailError.value = errorMessage(cause)
  } finally {
    detailBusy.value = false
  }
}
async function withdraw() {
  if (!version.value || detailBusy.value) return
  const target = version.value.version.id
  try {
    await ElMessageBox.confirm(
      '下架后停止新引用和下载；已下载的本地副本仍然存在。项目正在引用的版本须先解除配置。',
      '下架此版本',
      { confirmButtonText: '下架版本', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  detailBusy.value = true
  detailError.value = ''
  try {
    const result = await withdrawSkill(target)
    detail.value = result
    if (version.value?.version.id === target) version.value.version.withdrawn = true
    void load()
  } catch (cause) {
    detailError.value = errorMessage(cause)
  } finally {
    detailBusy.value = false
  }
}
async function copyUsage() {
  if (!version.value) return
  try {
    await copyText(
      `请使用合拍 MCP 的 get_skill 读取固定版本 ${version.value.version.id}（${version.value.skill.title} ${version.value.version.versionLabel}），按其规则处理我接下来提供的材料。先读取项目配置与真实来源，再生成候选工作项并调用 preview_work_items；我确认后再提交。缺少依据的内容请标为待确认。`,
    )
    ElMessage.success('已复制调用说明')
  } catch (cause) {
    detailError.value = errorMessage(cause)
  }
}

const editorOpen = ref(false)
const editorBusy = ref(false)
const editorError = ref('')
const editorMode = ref<'form' | 'source'>('form')
const editingId = ref<string | null>(null)
const editingPublished = ref(false)
const sourceVersionId = ref<string>()
const fileName = ref('SKILL.md')
const newFileName = ref('')
const editor = reactive({
  slug: '',
  title: '',
  summary: '',
  workType: 'TASK' as WorkType,
  visibility: 'PRIVATE' as SkillVisibility,
  projectId: null as string | null,
  revision: 0,
  files: {} as SkillFiles,
  instructions: '',
  frontmatter: {} as Record<string, unknown>,
  versionLabel: '1.0.0',
  releaseNotes: '',
})
const baseline = ref('')
const snapshot = () =>
  JSON.stringify({
    slug: editor.slug,
    title: editor.title,
    summary: editor.summary,
    workType: editor.workType,
    visibility: editor.visibility,
    projectId: editor.projectId,
    files: editor.files,
    instructions: editor.instructions,
    frontmatter: editor.frontmatter,
    versionLabel: editor.versionLabel,
    releaseNotes: editor.releaseNotes,
  })
const dirty = computed(() => editorOpen.value && snapshot() !== baseline.value)
async function canLeave() {
  if (editorBusy.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('当前 Skill 修改尚未保存。', '修改尚未保存', {
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(canLeave)
const unregister = registerContextLeaveCheck(canLeave)
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || editorBusy.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  listSerial++
  detailSerial++
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
function hydrate(files: SkillFiles, metadata: SkillMetadata) {
  editor.files = { ...files }
  editor.slug = metadata.name
  editor.summary = metadata.description
  editor.instructions = metadata.body.trim()
  editor.frontmatter = metadata.frontmatter
  fileName.value = 'SKILL.md'
  editorMode.value = 'form'
}
async function beginEditor(skill?: Skill, copy = false) {
  if (editorBusy.value || !(await canLeave())) return
  editorError.value = ''
  editorBusy.value = true
  try {
    let files = newSkillFiles(),
      title = '新的团队 Skill',
      workType: WorkType = 'TASK',
      visibility: SkillVisibility = 'PRIVATE',
      projectId: string | null = null,
      revision = 0
    editingId.value = null
    editingPublished.value = false
    sourceVersionId.value = undefined
    if (skill && !copy) {
      const current = await getSkill(skill.id)
      if (!current.skill.canEdit || !current.draftFiles) throw new Error('无权编辑此 Skill')
      files = current.draftFiles
      title = current.skill.title
      workType = current.skill.workType
      visibility = current.skill.visibility
      projectId = current.skill.projectId
      revision = current.skill.revision
      editingId.value = skill.id
      editingPublished.value = current.versions.length > 0
    } else if (copy && version.value) {
      files = { ...version.value.version.files }
      title = `${version.value.skill.title}（我的版本）`
      workType = version.value.skill.workType
      sourceVersionId.value = version.value.version.id
    }
    const checked = await inspectSkill({ files })
    hydrate(checked.files, checked.metadata)
    Object.assign(editor, {
      title,
      workType,
      visibility,
      projectId,
      revision,
      versionLabel: '1.0.0',
      releaseNotes: '',
    })
    if (copy) {
      const copyName = `${editor.slug.slice(0, 48).replace(/-$/, '')}-copy`
      editor.slug = copyName
      editor.files['SKILL.md'] = makeSkillDocument(
        { ...checked.metadata, name: copyName },
        editor.instructions,
      )
    }
    editorOpen.value = true
    baseline.value = snapshot()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    editorBusy.value = false
  }
}
function effectiveFiles(): SkillFiles {
  return editorMode.value === 'source'
    ? { ...editor.files }
    : {
        ...editor.files,
        'SKILL.md': makeSkillDocument(
          {
            name: editor.slug,
            description: editor.summary,
            body: editor.instructions,
            frontmatter: editor.frontmatter,
          },
          editor.instructions,
        ),
      }
}
async function switchEditorMode(mode: 'form' | 'source') {
  if (mode === editorMode.value || editorBusy.value) return
  editorError.value = ''
  editorBusy.value = true
  try {
    if (mode === 'source') editor.files = effectiveFiles()
    else {
      const checked = await inspectSkill({ files: editor.files })
      hydrate(checked.files, checked.metadata)
    }
    editorMode.value = mode
  } catch (cause) {
    editorError.value = errorMessage(cause)
  } finally {
    editorBusy.value = false
  }
}
async function persistDraft() {
  const input: SkillInput = {
    slug: editor.slug,
    title: editor.title,
    workType: editor.workType,
    visibility: editor.visibility,
    projectId: editor.visibility === 'PROJECT' ? editor.projectId : null,
    files: effectiveFiles(),
    revision: editor.revision,
  }
  if (sourceVersionId.value) input.sourceVersionId = sourceVersionId.value
  const result = await saveSkill(editingId.value, input)
  editingId.value = result.skill.id
  editor.revision = result.skill.revision
  editor.files = result.draftFiles || input.files
  baseline.value = snapshot()
  void load()
  return result
}
async function save(publish = false) {
  if (editorBusy.value) return
  editorBusy.value = true
  editorError.value = ''
  try {
    const result = await persistDraft()
    if (publish) {
      const published = await publishSkill(result.skill.id, {
        revision: result.skill.revision,
        versionLabel: editor.versionLabel,
        releaseNotes: editor.releaseNotes,
      })
      editor.revision = published.skill.revision
      editingPublished.value = true
      baseline.value = snapshot()
      ElMessage.success('固定版本已发布')
      void load()
    } else ElMessage.success('草稿已保存')
  } catch (cause) {
    editorError.value = errorMessage(cause)
  } finally {
    editorBusy.value = false
  }
}
async function importFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || editorBusy.value || !(await canLeave())) return
  editorBusy.value = true
  error.value = ''
  try {
    const checked = await inspectSkill(await readSkillImport(file))
    hydrate(checked.files, checked.metadata)
    Object.assign(editor, {
      title: checked.metadata.name,
      workType: 'TASK',
      visibility: 'PRIVATE',
      projectId: null,
      revision: 0,
      versionLabel: '1.0.0',
      releaseNotes: '',
    })
    editingId.value = null
    editingPublished.value = false
    sourceVersionId.value = undefined
    editorOpen.value = true
    baseline.value = snapshot()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    editorBusy.value = false
  }
}
function addFile() {
  const name = newFileName.value.trim()
  if (
    !name ||
    name.startsWith('/') ||
    name.includes('\\') ||
    name.includes(':') ||
    name.split('/').some((p) => !p || p === '.' || p === '..')
  ) {
    editorError.value = '请填写 Skill 内的相对文件路径'
    return
  }
  if (name in editor.files) {
    editorError.value = '此文件已存在'
    return
  }
  editor.files[name] = ''
  fileName.value = name
  newFileName.value = ''
}
function removeFile() {
  if (fileName.value === 'SKILL.md') return
  delete editor.files[fileName.value]
  fileName.value = 'SKILL.md'
}
async function exportDraft() {
  editorError.value = ''
  try {
    const files = effectiveFiles()
    await inspectSkill({ files })
    downloadSkillDraft(editor.slug, files)
  } catch (cause) {
    editorError.value = errorMessage(cause)
  }
}
watch(
  () => [route.query.versionId, route.query.skillId],
  async () => {
    const vid = typeof route.query.versionId === 'string' ? route.query.versionId : ''
    const sid = typeof route.query.skillId === 'string' ? route.query.skillId : ''
    if (!vid && !sid) return
    drawer.value = true
    detailLoading.value = true
    detailError.value = ''
    const serial = ++detailSerial
    try {
      if (vid) {
        const result = await getSkillVersion(vid)
        if (serial !== detailSerial) return
        version.value = result
        selectedVersion.value = vid
        detail.value = await getSkill(result.skill.id)
      } else {
        const result = await getSkill(sid)
        if (serial === detailSerial) await openSkill(result.skill)
      }
    } catch (cause) {
      if (serial === detailSerial) detailError.value = errorMessage(cause)
    } finally {
      if (serial === detailSerial) detailLoading.value = false
    }
  },
  { immediate: true },
)
void load()
void listProjectTree()
  .then((result) => {
    projects.value = result
  })
  .catch((cause) => {
    error.value = errorMessage(cause)
  })
</script>

<template>
  <section class="skill-page">
    <div class="page-heading">
      <div>
        <h1>Skill 库</h1>
        <p class="muted">把团队的工作方法、内容模板和验收规范保存下来，按固定版本复用。</p>
      </div>
      <div class="skill-actions">
        <ElButton :disabled="editorBusy" @click="importInput?.click()">导入 Skill</ElButton
        ><ElButton type="primary" :disabled="editorBusy" @click="beginEditor()"
          ><AppIcon name="plus" />新建 Skill</ElButton
        >
      </div>
    </div>
    <input ref="importInput" type="file" accept=".md,.zip" hidden @change="importFile" />
    <div class="skill-filters">
      <div class="skill-tabs" role="group" aria-label="Skill 范围">
        <button
          v-for="tab in scopeTabs"
          :key="tab.key"
          :class="{ active: scope === tab.key }"
          @click="selectScope(tab.key)"
        >
          {{ tab.label }}
        </button>
      </div>
      <select class="skill-select" v-model="kind" aria-label="适用类型筛选" @change="filter">
        <option value="">全部用途</option>
        <option v-for="type in workTypes" :key="type" :value="type" :label="workTypeLabel(type)" /></select
      ><ElInput
        v-model="q"
        aria-label="搜索 Skill"
        placeholder="搜索名称、用途或标识"
        clearable
        @keyup.enter="filter"
        @clear="filter"
      /><ElButton @click="filter">搜索</ElButton>
    </div>
    <ElAlert v-if="error" :title="error" type="error" show-icon :closable="false" />
    <ElSkeleton v-if="loading" :rows="6" animated />
    <ElEmpty v-else-if="!items.length" description="暂无符合条件的 Skill；可以先从内置示例复制修改。" />
    <div v-else class="skill-grid">
      <article v-for="skill in items" :key="skill.id" class="skill-card">
        <div class="skill-card-meta">
          <ElTag size="small">{{ workTypeLabel(skill.workType) }}</ElTag
          ><span>{{ visibilityLabel(skill.visibility) }}</span>
        </div>
        <button class="skill-title" @click="openSkill(skill)">{{ skill.title }}</button>
        <p>{{ skill.description }}</p>
        <div class="skill-card-foot">
          <span
            >{{ skill.builtin ? '合拍内置' : skill.ownerName || '作者' }} ·
            {{ skill.latestVersion?.versionLabel || '未发布' }}</span
          ><ElTag v-if="skill.adoptedVersionId" size="small" type="success">已引用</ElTag>
        </div>
        <div class="skill-actions">
          <ElButton @click="openSkill(skill)">查看与使用</ElButton
          ><ElButton v-if="skill.canEdit" text @click="beginEditor(skill)">编辑草稿</ElButton>
        </div>
      </article>
    </div>
    <ElPagination
      v-if="total > 12"
      v-model:current-page="page"
      :page-size="12"
      :total="total"
      layout="prev,pager,next,total"
      @current-change="load"
    />

    <ElDrawer
      v-model="drawer"
      size="min(1040px, 100vw)"
      :title="detail?.skill.title || 'Skill 详情'"
      @closed="closeDetail"
    >
      <ElAlert v-if="detailError" :title="detailError" type="error" show-icon :closable="false" /><ElSkeleton
        v-if="detailLoading"
        :rows="5"
        animated
      />
      <template v-if="detail"
        ><p>{{ detail.skill.description }}</p>
        <p class="muted">
          {{ detail.skill.builtin ? '合拍内置' : detail.skill.ownerName }} ·
          {{ workTypeLabel(detail.skill.workType) }} · {{ visibilityLabel(detail.skill.visibility) }}
        </p>
        <div class="skill-version-bar">
          <select
            class="skill-select"
            v-model="selectedVersion"
            aria-label="固定 Skill 版本"
            :disabled="detailBusy"
            @change="loadVersion(selectedVersion)"
          >
            <option
              v-for="entry in detail.versions"
              :key="entry.id"
              :value="entry.id"
              :label="`${entry.versionLabel}${entry.withdrawn ? '（已下架）' : ''}${entry.id === detail.skill.adoptedVersionId ? '（本人引用）' : ''}`"
            /></select
          ><ElTag
            v-if="
              version &&
              detail.skill.adoptedVersionId &&
              detail.skill.adoptedVersionId !== detail.skill.latestVersion?.id
            "
            type="warning"
            >有新版本，引用仍保持原版本</ElTag
          >
        </div>
        <ElEmpty v-if="!detail.versions.length" description="此 Skill 只有作者草稿，发布版本后才能引用。"
      /></template>
      <template v-if="version"
        ><ElAlert
          v-if="version.version.withdrawn"
          title="此固定版本已下架，不能新引用、下载或执行。"
          type="warning"
          :closable="false"
        />
        <div class="skill-actions detail-actions">
          <ElButton type="primary" :disabled="version.version.withdrawn || detailBusy" @click="using = !using"
            >使用此版本</ElButton
          ><ElButton :loading="detailBusy" :disabled="version.version.withdrawn" @click="adopt"
            >引用此版本</ElButton
          ><ElButton :disabled="detailBusy" @click="beginEditor(version.skill, true)">复制后修改</ElButton
          ><a
            v-if="!version.version.withdrawn"
            :href="`/api/v1/skill-versions/${encodeURIComponent(version.version.id)}/download`"
            ><ElButton>下载 Skill</ElButton></a
          ><ElButton
            v-if="version.skill.canEdit"
            text
            type="danger"
            :disabled="detailBusy || version.version.withdrawn"
            @click="withdraw"
            >下架版本</ElButton
          >
        </div>
        <div v-if="using" class="skill-use">
          <p>已连接 MCP 的客户端可以直接读取这个固定版本。</p>
          <ElButton @click="copyUsage">复制 MCP 调用说明</ElButton>
          <details>
            <summary>通过业务 CLI 安装</summary>
            <pre>teamsync skill install {{ version.version.id }} --dir ./my-skills</pre>
            <p class="muted">安装后在你的 AI 客户端配置该 Skill 目录；连接仍使用自己的个人令牌。</p>
          </details>
          <SkillCandidatePanel :version="version" :projects="projects" />
        </div>
        <p v-if="version.version.releaseNotes" class="muted">版本说明：{{ version.version.releaseNotes }}</p>
        <div class="skill-file-view">
          <nav aria-label="Skill 文件">
            <button
              v-for="file in versionFiles"
              :key="file"
              :class="{ active: selectedFile === file }"
              @click="selectedFile = file"
            >
              {{ file }}
            </button>
          </nav>
          <div class="skill-file-content">
            <div v-if="markdown" class="markdown-body" v-html="markdown" />
            <pre v-else>{{ displayedText }}</pre>
          </div>
        </div>
        <p class="muted">
          固定版本 {{ version.version.versionLabel }} · 指纹 {{ version.version.contentHash.slice(0, 12) }} ·
          引用不会自动升级。
        </p></template
      >
    </ElDrawer>

    <ElDialog
      v-model="editorOpen"
      :title="editingId ? '编辑 Skill 草稿' : '新建 Skill'"
      width="min(1120px, 96vw)"
      :close-on-click-modal="false"
      :before-close="closeEditor"
      class="skill-editor-dialog"
    >
      <ElAlert v-if="editorError" :title="editorError" type="error" show-icon :closable="false" />
      <ElForm label-position="top" :disabled="editorBusy"
        ><div class="skill-form-grid">
          <ElFormItem label="名称"
            ><ElInput v-model="editor.title" aria-label="Skill 名称" maxlength="120" /></ElFormItem
          ><ElFormItem label="标识（小写英文、数字与连字符）"
            ><ElInput
              v-model="editor.slug"
              aria-label="Skill 标识"
              :disabled="!!editingId"
              maxlength="64" /></ElFormItem
          ><ElFormItem label="适用工作项"
            ><select
              class="skill-select"
              v-model="editor.workType"
              :disabled="editorBusy || editingPublished"
              aria-label="Skill 适用类型"
            >
              <option
                v-for="type in workTypes"
                :key="type"
                :label="workTypeLabel(type)"
                :value="type"
              /></select></ElFormItem
          ><ElFormItem label="共享范围"
            ><select
              class="skill-select"
              v-model="editor.visibility"
              :disabled="editorBusy"
              aria-label="Skill 共享范围"
            >
              <option
                v-for="value in visibilityOptions"
                :key="value"
                :label="visibilityLabel(value)"
                :value="value"
              /></select
          ></ElFormItem>
        </div>
        <ElFormItem v-if="editor.visibility === 'PROJECT'" label="共享项目"
          ><select
            class="skill-select"
            v-model="editor.projectId"
            :disabled="editorBusy"
            aria-label="Skill 共享项目"
          >
            <option :value="null">请选择项目</option>
            <option
              v-for="project in projects.filter((p) => p.status !== 'ARCHIVED')"
              :key="project.id"
              :value="project.id"
              :label="project.name"
            /></select
        ></ElFormItem>
        <div class="skill-tabs editor-mode">
          <button
            type="button"
            :class="{ active: editorMode === 'form' }"
            :disabled="editorBusy"
            @click="switchEditorMode('form')"
          >
            表单编辑</button
          ><button
            type="button"
            :class="{ active: editorMode === 'source' }"
            :disabled="editorBusy"
            @click="switchEditorMode('source')"
          >
            源码编辑
          </button>
        </div>
        <template v-if="editorMode === 'form'"
          ><ElFormItem label="用途与触发场景"
            ><ElInput
              v-model="editor.summary"
              aria-label="Skill 用途"
              type="textarea"
              :rows="2" /></ElFormItem
          ><ElFormItem label="输入、执行步骤与缺失信息处理"
            ><ElInput v-model="editor.instructions" aria-label="Skill 执行步骤" type="textarea" :rows="10"
          /></ElFormItem>
          <div class="skill-form-grid">
            <ElFormItem label="输出模板（Markdown）"
              ><ElInput
                v-model="editor.files['assets/template.md']"
                aria-label="Skill 输出模板"
                type="textarea"
                :rows="8" /></ElFormItem
            ><ElFormItem label="输出校验规范（JSON Schema）"
              ><ElInput
                v-model="editor.files['assets/output.schema.json']"
                aria-label="Skill 输出 Schema"
                type="textarea"
                :rows="8"
            /></ElFormItem>
          </div>
          <p class="muted">
            模板指导模型；Schema 检查提交字段。建议同时提供合格输出示例，可在源码编辑中维护其他文件。
          </p></template
        >
        <template v-else
          ><div class="skill-source-toolbar">
            <select class="skill-select" v-model="fileName" :disabled="editorBusy" aria-label="编辑文件">
              <option
                v-for="name in Object.keys(editor.files)"
                :key="name"
                :label="name"
                :value="name"
              /></select
            ><ElButton :disabled="fileName === 'SKILL.md'" @click="removeFile">移除此文件</ElButton
            ><ElInput
              v-model="newFileName"
              aria-label="新增文件路径"
              placeholder="例如 references/examples.md"
            /><ElButton @click="addFile">添加文件</ElButton>
          </div>
          <ElInput
            v-model="editor.files[fileName]"
            :aria-label="`文件源码 ${fileName}`"
            class="skill-source"
            type="textarea"
            :rows="20"
          />
          <p class="muted">
            保存时校验 Agent Skills 格式和所有文本文件；平台保存文件并提供下载，不执行其中的脚本。
          </p></template
        >
        <div class="skill-publish-fields">
          <ElFormItem label="新发布版本"
            ><ElInput v-model="editor.versionLabel" aria-label="发布版本号" placeholder="1.0.0" /></ElFormItem
          ><ElFormItem label="版本说明"
            ><ElInput v-model="editor.releaseNotes" aria-label="Skill 版本说明" maxlength="2000"
          /></ElFormItem>
        </div> </ElForm
      ><template #footer
        ><div class="skill-actions">
          <ElButton :disabled="editorBusy" @click="exportDraft">导出草稿</ElButton
          ><ElButton :disabled="editorBusy" @click="closeEditor(() => (editorOpen = false))">关闭</ElButton
          ><ElButton :loading="editorBusy" @click="save()">保存草稿</ElButton
          ><ElButton type="primary" :loading="editorBusy" @click="save(true)">发布固定版本</ElButton>
        </div></template
      >
    </ElDialog>
  </section>
</template>

<style scoped>
.skill-select {
  width: 100%;
  min-height: 34px;
  border: 1px solid #d8dfe9;
  border-radius: 5px;
  padding: 6px 10px;
  background: white;
  color: #34465e;
  font: inherit;
  font-size: 14px;
}
.skill-select:disabled {
  background: #f4f6f9;
  color: #8692a3;
}
.skill-version-bar > .skill-select {
  width: 240px;
  max-width: 100%;
}
.skill-page {
  display: grid;
  gap: 20px;
}
.skill-actions,
.skill-version-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.skill-filters {
  display: grid;
  grid-template-columns: auto 150px minmax(180px, 1fr) auto;
  align-items: center;
  gap: 12px;
}
.skill-tabs {
  display: flex;
  gap: 4px;
  background: #edf1f6;
  border-radius: 10px;
  padding: 4px;
}
.skill-tabs button {
  border: 0;
  background: transparent;
  padding: 9px 15px;
  border-radius: 7px;
  color: #526174;
  cursor: pointer;
  white-space: nowrap;
}
.skill-tabs button.active {
  background: white;
  color: #2459b4;
  box-shadow: 0 1px 4px #1b315414;
}
.skill-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}
.skill-card {
  display: flex;
  flex-direction: column;
  gap: 15px;
  padding: 22px;
  border: 1px solid #e1e7ef;
  border-radius: 14px;
  background: white;
  min-width: 0;
}
.skill-card-meta,
.skill-card-foot {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: #66758b;
}
.skill-title {
  border: 0;
  background: none;
  padding: 0;
  text-align: left;
  font: inherit;
  font-size: 19px;
  font-weight: 650;
  color: #192e4b;
  cursor: pointer;
}
.skill-card p {
  font-size: 14px;
  line-height: 1.7;
  color: #536279;
  flex: 1;
  overflow-wrap: anywhere;
  margin: 0;
}
.skill-card-foot {
  margin-top: 5px;
}
.skill-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}
.skill-form-grid .el-select {
  width: 100%;
}
.editor-mode {
  width: max-content;
  margin: 8px 0 18px;
}
.skill-source-toolbar {
  display: flex;
  gap: 10px;
  align-items: center;
  margin: 16px 0;
  flex-wrap: wrap;
}
.skill-source-toolbar > .el-input {
  flex: 1;
  min-width: 180px;
}
.skill-source :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 13px;
  line-height: 1.7;
}
.skill-publish-fields {
  display: grid;
  grid-template-columns: 150px 1fr;
  gap: 18px;
  margin-top: 24px;
  padding-top: 18px;
  border-top: 1px solid #e1e7ef;
}
.detail-actions {
  margin: 20px 0;
}
.skill-file-view {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  border: 1px solid #e1e7ef;
  border-radius: 10px;
  overflow: hidden;
  margin: 20px 0;
}
.skill-file-view nav {
  background: #f6f8fb;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.skill-file-view nav button {
  border: 0;
  background: transparent;
  padding: 9px;
  text-align: left;
  overflow-wrap: anywhere;
  border-radius: 6px;
  cursor: pointer;
  font-size: 12px;
  color: #43536a;
}
.skill-file-view nav button.active {
  background: #e7effd;
  color: #2459b4;
}
.skill-file-content {
  padding: 22px;
  min-width: 0;
  max-height: 65vh;
  overflow: auto;
}
.skill-file-content pre,
.skill-use pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 13px;
  line-height: 1.7;
}
.skill-use {
  padding: 18px;
  border: 1px solid #d5e4fc;
  border-radius: 10px;
  background: #f8fbff;
}
.skill-use details {
  margin: 16px 0;
}
.skill-version-bar {
  margin: 16px 0;
}
.skill-page .el-pagination {
  justify-content: center;
}
.skill-actions a {
  color: inherit;
  text-decoration: none;
}
@media (max-width: 1100px) {
  .skill-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .skill-filters {
    grid-template-columns: 1fr 150px;
  }
  .skill-filters > .skill-tabs {
    grid-column: 1/-1;
  }
}
@media (max-width: 650px) {
  .skill-grid,
  .skill-form-grid,
  .skill-publish-fields {
    grid-template-columns: 1fr;
  }
  .skill-file-view {
    grid-template-columns: 1fr;
  }
  .skill-file-view nav {
    flex-direction: row;
    flex-wrap: wrap;
  }
  .skill-filters {
    grid-template-columns: 1fr auto;
  }
  .skill-filters > .el-select {
    grid-column: 1/-1;
  }
  .skill-tabs button {
    padding: 9px 12px;
  }
  .skill-card {
    padding: 18px;
  }
  .skill-file-content {
    padding: 16px;
  }
}
</style>
