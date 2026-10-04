<script setup lang="ts">
import { statusPresentation } from '../../shared/status-presentation'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElDialog, ElForm, ElFormItem, ElInput } from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { createProject, listProjectTreeSnapshot, projectStatusLabel } from './api'
import type { Project, ProjectTreeEntry } from './api'

interface TreeRow extends ProjectTreeEntry {
  depth: number
  childCount: number
}

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const entries = ref<ProjectTreeEntry[]>([])
const legacyTree = ref(false)
const treeScroll = ref<HTMLElement | null>(null)
const collapsed = ref<Set<string>>(new Set())
const drawerOpen = ref(false)
const dialogOpen = ref(false)
const parent = ref<Project | null>(null)
const form = reactive({ name: '' })
const busy = ref(false)
const saving = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
let requestId = 0

const projectMap = computed(() => new Map(entries.value.map((entry) => [entry.project.id, entry.project])))
const selectedId = computed(() => (typeof route.params.id === 'string' ? route.params.id : null))
const activePath = computed(() => {
  const ids = new Set<string>()
  let current = selectedId.value ? projectMap.value.get(selectedId.value) : undefined
  while (current && !ids.has(current.id)) {
    ids.add(current.id)
    current = current.parentId ? projectMap.value.get(current.parentId) : undefined
  }
  return ids
})
const parentPath = computed(() => {
  if (!parent.value) return '项目目录顶层'
  const names: string[] = []
  const visited = new Set<string>()
  let current: Project | undefined = parent.value
  while (current && !visited.has(current.id)) {
    visited.add(current.id)
    names.unshift(current.name)
    current = current.parentId ? projectMap.value.get(current.parentId) : undefined
  }
  return names.join(' / ')
})
const rows = computed<TreeRow[]>(() => {
  const children = new Map<string | null, ProjectTreeEntry[]>()
  for (const entry of entries.value) {
    const id = entry.project.parentId
    const visibleParent = id && projectMap.value.has(id) ? id : null
    const siblings = children.get(visibleParent) || []
    siblings.push(entry)
    children.set(visibleParent, siblings)
  }
  const result: TreeRow[] = []
  const visited = new Set<string>()
  const visit = (entry: ProjectTreeEntry, depth: number) => {
    if (visited.has(entry.project.id)) return
    visited.add(entry.project.id)
    const descendants = children.get(entry.project.id) || []
    result.push({ ...entry, depth, childCount: descendants.length })
    if (!collapsed.value.has(entry.project.id)) for (const child of descendants) visit(child, depth + 1)
  }
  for (const entry of children.get(null) || []) visit(entry, 0)
  return result
})

function revealSelected() {
  const container = treeScroll.value
  const selected = container?.querySelector<HTMLElement>('.sidebar-tree-row.is-current')
  if (!container || !selected || !container.getClientRects().length) return
  const viewport = container.getBoundingClientRect()
  const target = selected.getBoundingClientRect()
  if (target.top < viewport.top) container.scrollTop += target.top - viewport.top
  else if (target.bottom > viewport.bottom) container.scrollTop += target.bottom - viewport.bottom
}

async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await listProjectTreeSnapshot()
    if (current === requestId) {
      entries.value = result.entries
      legacyTree.value = result.legacy
      await nextTick()
      revealSelected()
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function toggle(id: string) {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}
function openCreate(project: Project | null) {
  parent.value = project
  form.name = ''
  saveError.value = ''
  dialogOpen.value = true
}
async function save() {
  if (saving.value) return
  if (!form.name.trim()) {
    saveError.value = '请填写项目名称'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    const result = await createProject({ name: form.name.trim(), parentId: parent.value?.id || null })
    dialogOpen.value = false
    if (parent.value) {
      const next = new Set(collapsed.value)
      next.delete(parent.value.id)
      collapsed.value = next
    }
    await load()
    drawerOpen.value = false
    await router.push(`/projects/${result.project.id}`)
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(() => route.fullPath, load, { immediate: true })
watch(() => auth.user?.activeRole, load)
onMounted(() => globalThis.addEventListener('teamsync:projects-changed', load))
onUnmounted(() => globalThis.removeEventListener('teamsync:projects-changed', load))
watch(selectedId, () => {
  const next = new Set(collapsed.value)
  for (const id of activePath.value) next.delete(id)
  collapsed.value = next
  drawerOpen.value = false
  nextTick(revealSelected)
})
watch(drawerOpen, (open) => {
  if (open) nextTick(revealSelected)
})
</script>

<template>
  <div class="sidebar-projects">
    <ElButton class="project-tree-mobile-trigger" @click="drawerOpen = true">项目目录</ElButton>
    <button
      v-if="drawerOpen"
      type="button"
      class="project-tree-scrim"
      aria-label="关闭项目目录"
      @click="drawerOpen = false"
    ></button>
    <section class="project-tree-panel" :class="{ 'is-open': drawerOpen }" aria-label="项目目录">
      <div class="project-tree-head">
        <h2>项目目录</h2>
        <ElButton
          v-if="auth.user?.platformAdmin && !legacyTree"
          text
          type="primary"
          size="small"
          @click="openCreate(null)"
          >＋ 顶层</ElButton
        >
        <button
          type="button"
          class="project-tree-mobile-close"
          aria-label="关闭项目目录"
          @click="drawerOpen = false"
        >
          ×
        </button>
      </div>
      <ElAlert
        v-if="legacyTree"
        title="项目目录暂不支持创建，请联系管理员更新服务。已有项目仍可正常浏览。"
        type="warning"
        :closable="false"
        show-icon
      />
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon>
        <ElButton text type="primary" @click="load">重试</ElButton>
      </ElAlert>
      <p v-else-if="busy && !entries.length" class="project-tree-empty">正在加载项目…</p>
      <p v-else-if="!entries.length" class="project-tree-empty">暂无可参与项目</p>
      <nav v-else ref="treeScroll" class="project-tree-scroll" aria-label="项目树">
        <div
          v-for="row in rows"
          :key="row.project.id"
          class="sidebar-tree-row"
          :class="{
            'is-current': selectedId === row.project.id,
          }"
          :style="{ paddingLeft: `${Math.min(row.depth, 8) * 14 + 4}px` }"
        >
          <button
            v-if="row.childCount"
            type="button"
            class="sidebar-tree-toggle"
            :aria-label="`${collapsed.has(row.project.id) ? '展开' : '收起'}“${row.project.name}”的子项目`"
            @click="toggle(row.project.id)"
          >
            {{ collapsed.has(row.project.id) ? '▸' : '▾' }}
          </button>
          <span v-else class="sidebar-tree-spacer" aria-hidden="true">·</span>
          <RouterLink
            :to="`/projects/${row.project.id}`"
            class="sidebar-tree-link"
            :aria-current="selectedId === row.project.id ? 'page' : undefined"
            :title="`${row.project.name} · ${row.project.projectKey} · ${projectStatusLabel(row.project.status)}`"
            @click="drawerOpen = false"
          >
            <span
              class="sidebar-tree-status"
              :class="`project-status--${row.project.status.toLowerCase()}`"
              :style="{
                backgroundColor: statusPresentation('project-status', row.project.status).style[
                  '--badge-color'
                ],
              }"
              aria-hidden="true"
            ></span>
            <span class="sidebar-tree-name">{{ row.project.name }}</span>
          </RouterLink>
          <button
            v-if="row.canCreateChild && !legacyTree"
            type="button"
            class="sidebar-tree-add"
            :aria-label="`在“${row.project.name}”下新建子项目`"
            :title="`在“${row.project.name}”下新建子项目`"
            @click="openCreate(row.project)"
          >
            ＋
          </button>
        </div>
      </nav>
    </section>
    <ElDialog
      v-model="dialogOpen"
      :title="parent ? '新建子项目' : '新建顶层项目'"
      width="min(460px, 92vw)"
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
      <p class="project-create-path">
        创建位置：<strong>{{ parentPath }}</strong>
      </p>
      <ElForm label-position="top" @submit.prevent="save">
        <ElFormItem label="项目名称">
          <ElInput v-model="form.name" maxlength="100" :disabled="saving" placeholder="输入项目名称" />
        </ElFormItem>
      </ElForm>
      <p class="field-help">项目编号会根据名称首字母自动生成。</p>
      <template #footer>
        <ElButton :disabled="saving" @click="dialogOpen = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="save">创建项目</ElButton>
      </template>
    </ElDialog>
  </div>
</template>
