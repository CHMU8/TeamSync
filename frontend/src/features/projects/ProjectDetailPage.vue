<script setup lang="ts">
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectSummaryPanel from './ProjectSummaryPanel.vue'
import ProjectLifecycle from './ProjectLifecycle.vue'
import ProjectJoinPanel from './ProjectJoinPanel.vue'
import StatusBadge from '../../shared/StatusBadge.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { flushPendingInputs, registerContextLeaveCheck } from '../../shared/navigation-guards'
import {
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElDialog,
  ElDropdownItem,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { renderMarkdown } from '../../shared/markdown'
import { creationLabel, preferredCreationType } from '../workitems/workflow'
import { projectRoleOptions } from '../../shared/project-roles'
import {
  addMember,
  archiveProject,
  createSubsystem,
  getProject,
  listManagedSubsystems,
  listMembers,
  listProjectTree,
  listSubsystems,
  priorityLabel,
  projectStatusLabel,
  removeMember,
  restoreProject,
  searchCandidates,
  setMemberRoles,
  updateProject,
  updateSubsystem,
} from './api'
import type {
  Project,
  ProjectDetail,
  ProjectMember,
  Subsystem,
  SubsystemChange,
  SubsystemSettings,
} from './api'
import type { AccountOption } from '../accounts/api'
import EntityDeleteButton from './EntityDeleteButton.vue'

const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const detail = ref<ProjectDetail | null>(null)
const projectTree = ref<Project[]>([])
const members = ref<ProjectMember[]>([])
const visibleSubsystems = ref<Subsystem[]>([])
const managedSubsystems = ref<SubsystemSettings[]>([])
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const busy = ref(true)
const saving = ref(false)
const projectDialog = ref(false)
const memberDialog = ref(false)
const subsystemDialog = ref(false)
const editingMember = ref<ProjectMember | null>(null)
const editingSubsystem = ref<SubsystemSettings | null>(null)
const candidates = ref<AccountOption[]>([])
const candidateQuery = ref('')
const projectForm = reactive({
  name: '',
  description: '',
  priority: 2,
  status: 'PLANNING',
  ownerId: '',
  targetDate: '' as string | null,
  revision: 0,
})
const memberForm = reactive({ userId: '', roles: [] as string[] })
const subsystemForm = reactive({
  name: '',
  description: '',
  ownerId: '',
  restricted: false,
  memberIds: [] as string[],
})
const editorProjectId = ref('')
const projectBaseline = ref('')
const memberBaseline = ref('')
const subsystemBaseline = ref('')
const dirty = computed(
  () =>
    (projectDialog.value && JSON.stringify(projectForm) !== projectBaseline.value) ||
    (memberDialog.value && JSON.stringify(memberForm) !== memberBaseline.value) ||
    (subsystemDialog.value && JSON.stringify(subsystemForm) !== subsystemBaseline.value),
)
async function canLeave() {
  flushPendingInputs()
  if (saving.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('当前项目的修改尚未保存，离开会丢弃这些输入。', '修改尚未保存', {
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
function resetEditors() {
  projectDialog.value = memberDialog.value = subsystemDialog.value = false
  editorProjectId.value = ''
  editingMember.value = null
  editingSubsystem.value = null
  candidates.value = []
  saveError.value = ''
}
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async (to, from) => {
  if (to.params.id === from.params.id) return
  if (!(await canLeave())) return false
  resetEditors()
})
const unregister = registerContextLeaveCheck(canLeave)
function beforeUnload(event: BeforeUnloadEvent) {
  flushPendingInputs()
  if (dirty.value || saving.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  requestId++
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
const roleOptions = projectRoleOptions
const roleLabel = (code: string) => roleOptions.find((role) => role.code === code)?.label || code
const isManager = computed(() => detail.value?.roles.includes('MANAGER') ?? false)
const archived = computed(() => detail.value?.project.status === 'ARCHIVED')
const canManage = computed(() => isManager.value && !archived.value)
const parentProject = computed(() =>
  projectTree.value.find((project) => project.id === detail.value?.project.parentId),
)
const childProjects = computed(() =>
  projectTree.value.filter((project) => project.parentId === detail.value?.project.id),
)
const visibleIds = computed(() => new Set(visibleSubsystems.value.map((sub) => sub.id)))
const shownSubsystems = computed(() =>
  isManager.value
    ? managedSubsystems.value.map((item) => ({
        ...item.subsystem,
        memberIds: item.memberIds,
        accessible: visibleIds.value.has(item.subsystem.id),
      }))
    : visibleSubsystems.value.map((sub) => ({ ...sub, memberIds: [] as string[], accessible: true })),
)
const projectId = () => String(route.params.id)
const memberName = (id: string | null) =>
  members.value.find((member) => member.id === id)?.displayName || '未指定'
let requestId = 0
let invitationHandled = ''

async function load() {
  const current = ++requestId
  const target = projectId()
  busy.value = true
  error.value = ''
  try {
    const currentDetail = await getProject(target)
    const manager = currentDetail.roles.includes('MANAGER')
    const [currentMembers, currentSubs, managed, tree] = await Promise.all([
      listMembers(target),
      listSubsystems(target),
      manager ? listManagedSubsystems(target) : Promise.resolve([] as SubsystemSettings[]),
      listProjectTree(),
    ])
    if (current === requestId) {
      detail.value = currentDetail
      members.value = currentMembers
      visibleSubsystems.value = currentSubs
      managedSubsystems.value = managed
      projectTree.value = tree
    }
  } catch (cause) {
    if (current === requestId) {
      detail.value = null
      error.value = errorMessage(cause)
    }
  } finally {
    if (current === requestId) busy.value = false
  }
  const invite = typeof route.query.invite === 'string' ? route.query.invite : ''
  const invitation = `${target}/${invite}`
  if (
    current === requestId &&
    canManage.value &&
    /^[a-z0-9]{3,64}$/.test(invite) &&
    invitationHandled !== invitation
  ) {
    invitationHandled = invitation
    editMember()
    candidateQuery.value = invite
    await findCandidates()
    if (current !== requestId || target !== projectId()) return
    const candidate = candidates.value.find((user) => user.username === invite)
    if (candidate) memberForm.userId = candidate.id
    else if (!saveError.value) saveError.value = '该账号不可加入或已是项目成员，请核对账号状态和项目成员列表'
    memberBaseline.value = JSON.stringify(memberForm)
  }
}
function editProject() {
  if (!detail.value) return
  Object.assign(projectForm, {
    name: detail.value.project.name,
    description: detail.value.project.description,
    priority: detail.value.project.priority,
    status: detail.value.project.status,
    ownerId: detail.value.project.ownerId,
    targetDate: detail.value.project.targetDate || '',
    revision: detail.value.project.revision,
  })
  editorProjectId.value = detail.value.project.id
  projectBaseline.value = JSON.stringify(projectForm)
  saveError.value = ''
  projectDialog.value = true
}
async function saveProject() {
  const target = editorProjectId.value
  if (!projectDialog.value || !target || target !== projectId() || !detail.value || saving.value) return
  if (projectForm.description.length > 2000) {
    saveError.value = '项目说明不能超过 2000 字符'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    await updateProject(target, { ...projectForm, targetDate: projectForm.targetDate || null })
    projectDialog.value = false
    ElMessage.success('项目信息已更新')
    await load()
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function changeArchive() {
  if (!detail.value || saving.value) return
  const isArchived = archived.value
  try {
    await ElMessageBox.confirm(
      isArchived ? '恢复后可继续编辑项目。' : '归档后项目将只读，成员和子系统也不能修改。',
      isArchived ? '恢复项目' : '归档项目',
      { type: 'warning' },
    )
  } catch {
    return
  }
  saving.value = true
  error.value = ''
  try {
    if (isArchived) await restoreProject(projectId(), detail.value.project.revision)
    else await archiveProject(projectId(), detail.value.project.revision)
    ElMessage.success(isArchived ? '项目已恢复' : '项目已归档')
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function editMember(member: ProjectMember | null = null) {
  editingMember.value = member
  Object.assign(memberForm, {
    userId: member?.id || '',
    roles: member ? [...(member.assignedRoles ?? member.roles)] : [],
  })
  editorProjectId.value = projectId()
  memberBaseline.value = JSON.stringify(memberForm)
  candidateQuery.value = ''
  candidates.value = []
  saveError.value = ''
  memberDialog.value = true
}
async function findCandidates() {
  if (candidateQuery.value.trim().length < 2) {
    saveError.value = '请至少输入 2 个字符搜索成员'
    return
  }
  saveError.value = ''
  const target = editorProjectId.value
  const query = candidateQuery.value.trim()
  try {
    const result = await searchCandidates(target, query)
    if (target === projectId() && memberDialog.value && candidateQuery.value.trim() === query)
      candidates.value = result
  } catch (cause) {
    if (target === projectId() && memberDialog.value && candidateQuery.value.trim() === query)
      saveError.value = errorMessage(cause)
  }
}
async function saveMember() {
  const target = editorProjectId.value
  if (!memberDialog.value || !target || target !== projectId() || saving.value) return
  if (!memberForm.roles.length || (!editingMember.value && !memberForm.userId)) {
    saveError.value = '请选择成员和至少一个项目角色'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    if (editingMember.value) await setMemberRoles(target, editingMember.value.id, memberForm.roles)
    else await addMember(target, memberForm.userId, memberForm.roles)
    memberDialog.value = false
    ElMessage.success('项目成员已更新')
    if (route.query.invite) await router.replace({ query: { ...route.query, invite: undefined } })
    await load()
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function deleteMember(member: ProjectMember) {
  try {
    await ElMessageBox.confirm(
      `移出 ${member.displayName} 后，其项目和受限子系统访问权会立即失效。`,
      '移出项目成员',
      { type: 'warning' },
    )
  } catch {
    return
  }
  error.value = ''
  try {
    await removeMember(projectId(), member.id)
    if (member.id === auth.user?.id) await router.replace('/projects')
    else await load()
    ElMessage.success('成员已移出项目')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
function editSubsystem(item: SubsystemSettings | null = null) {
  editingSubsystem.value = item
  Object.assign(subsystemForm, {
    name: item?.subsystem.name || '',
    description: item?.subsystem.description || '',
    ownerId: item?.subsystem.ownerId || '',
    restricted: item?.subsystem.restricted || false,
    memberIds: item ? [...item.memberIds] : [],
  })
  editorProjectId.value = projectId()
  subsystemBaseline.value = JSON.stringify(subsystemForm)
  saveError.value = ''
  subsystemDialog.value = true
}
async function saveSubsystem() {
  const target = editorProjectId.value
  if (!subsystemDialog.value || !target || target !== projectId() || saving.value) return
  if (subsystemForm.description.length > 2000) {
    saveError.value = '子系统说明不能超过 2000 字符'
    return
  }
  if (!subsystemForm.name.trim()) {
    saveError.value = '请填写子系统名称'
    return
  }
  if (subsystemForm.restricted && !subsystemForm.memberIds.length) {
    saveError.value = '受限子系统至少授权一名成员'
    return
  }
  if (
    subsystemForm.restricted &&
    subsystemForm.ownerId &&
    !subsystemForm.memberIds.includes(subsystemForm.ownerId)
  ) {
    saveError.value = '请将子系统负责人加入授权成员'
    return
  }
  if (editingSubsystem.value && editingSubsystem.value.subsystem.restricted !== subsystemForm.restricted) {
    try {
      await ElMessageBox.confirm('切换权限模式会立即改变成员可见范围，请确认。', '确认权限变更', {
        type: 'warning',
      })
    } catch {
      return
    }
  }
  const body: SubsystemChange = {
    name: subsystemForm.name,
    description: subsystemForm.description,
    ownerId: subsystemForm.ownerId || null,
    restricted: subsystemForm.restricted,
    memberIds: subsystemForm.restricted ? subsystemForm.memberIds : [],
  }
  if (target !== projectId() || !subsystemDialog.value) return
  saving.value = true
  saveError.value = ''
  try {
    if (editingSubsystem.value) await updateSubsystem(target, editingSubsystem.value.subsystem.id, body)
    else await createSubsystem(target, body)
    subsystemDialog.value = false
    ElMessage.success('子系统已保存')
    await load()
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(() => route.params.id, load, { immediate: true })
</script>

<template>
  <section>
    <RouterLink to="/projects" class="back-link">← 返回项目空间</RouterLink>
    <ElSkeleton v-if="busy" :rows="8" animated class="state-card" />
    <div v-else-if="error && !detail" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <template v-else-if="detail">
      <RouterLink v-if="parentProject" :to="`/projects/${parentProject.id}`" class="back-link"
        >← 上级项目：{{ parentProject.name }}</RouterLink
      >
      <div class="page-heading project-detail-heading">
        <div>
          <span class="eyebrow">{{ detail.project.projectKey }}</span>
          <h1>{{ detail.project.name }}</h1>
          <p class="muted">项目设置与可访问范围</p>
          <div class="project-status-strip">
            <StatusBadge kind="project-status" :value="detail.project.status" size="large" />
            <StatusBadge kind="priority" :value="detail.project.priority" size="large" />
          </div>
        </div>
        <div class="heading-actions">
          <RouterLink
            v-if="!archived"
            :to="`/projects/${projectId()}/work-items?create=${preferredCreationType(detail.roles)}`"
          >
            <ElButton type="primary"
              ><AppIcon name="plus" />{{ creationLabel(preferredCreationType(detail.roles)) }}</ElButton
            >
          </RouterLink>
          <ActionMenu
            v-if="canManage || isManager || detail.project.canDelete"
            label="项目设置"
            icon="settings"
            text
            :disabled="saving"
            :actions="[
              ...(isManager ? [{ key: 'skills', label: 'Skill 配置', icon: 'document' as const }] : []),
              ...(isManager ? [{ key: 'code', label: '代码关联配置', icon: 'link' as const }] : []),
              ...(canManage ? [{ key: 'edit', label: '编辑项目', icon: 'edit' as const }] : []),
              ...(isManager
                ? [{ key: 'archive', label: archived ? '恢复项目' : '归档项目', icon: 'archive' as const }]
                : []),
            ]"
            @select="
              $event === 'edit'
                ? editProject()
                : $event === 'skills'
                  ? router.push(`/projects/${projectId()}/skills`)
                  : $event === 'code'
                    ? router.push(`/projects/${projectId()}/code`)
                    : changeArchive()
            "
          >
            <template #extra>
              <EntityDeleteButton
                v-if="detail.project.canDelete"
                :project-id="projectId()"
                :kind="detail.project.parentId ? '子项目' : '项目'"
                @deleted="router.replace('/projects')"
              >
                <template #trigger="{ open, loading }"
                  ><ElDropdownItem divided class="is-danger" :disabled="loading || saving" @click="open"
                    ><AppIcon name="trash" />删除{{
                      detail.project.parentId ? '子项目' : '项目'
                    }}</ElDropdownItem
                  ></template
                >
              </EntityDeleteButton>
            </template>
          </ActionMenu>
        </div>
      </div>
      <ProjectNavigation :project-id="projectId()" />
      <ProjectJoinPanel v-if="isManager" :project-id="projectId()" :archived="archived" @changed="load" />
      <ProjectLifecycle
        :project="detail.project"
        :can-change="isManager"
        :can-switch-role="auth.user?.canSwitchRole"
        @changed="load"
      />
      <ProjectSummaryPanel :project-id="projectId()" />
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
      <article class="detail-panel section-panel">
        <h2>项目说明</h2>
        <div
          class="project-description markdown-preview rich-content"
          v-html="renderMarkdown(detail.project.description || '项目负责人尚未填写说明。')"
        ></div>
        <dl class="project-facts">
          <div>
            <dt>创建者</dt>
            <dd>{{ detail.project.creatorName || '待核验' }}</dd>
          </div>
          <div>
            <dt>项目负责人</dt>
            <dd>{{ memberName(detail.project.ownerId) }}</dd>
          </div>
          <div>
            <dt>目标日期</dt>
            <dd>{{ detail.project.targetDate || '未设置' }}</dd>
          </div>
          <div>
            <dt>我在项目中的角色</dt>
            <dd>
              <ElTag v-for="role in detail.roles" :key="role" effect="plain">{{ roleLabel(role) }}</ElTag>
            </dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd>{{ new Date(detail.project.createdAt).toLocaleString('zh-CN') }}</dd>
          </div>
        </dl>
      </article>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>子项目</h2>
            <p class="muted">
              在左侧项目树的当前项目旁点击“＋”创建下级；子项目会复制父项目当前成员和角色，之后可单独管理。
            </p>
          </div>
        </div>
        <ElEmpty v-if="!childProjects.length" description="暂无子项目" />
        <div v-else class="project-children">
          <RouterLink
            v-for="child in childProjects"
            :key="child.id"
            :to="`/projects/${child.id}`"
            class="project-child-link"
          >
            <strong>{{ child.name }}</strong>
            <span>{{ child.projectKey }}</span>
            <span>创建者：{{ child.creatorName || '待核验' }}</span>
            <StatusBadge
              kind="project-status"
              :value="child.status"
              class="`project-status--${child.status.toLowerCase()}`"
              size="small"
            />
          </RouterLink>
        </div>
      </article>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>项目成员</h2>
            <p class="muted">角色只在本项目生效；移出后访问权立即撤销。</p>
          </div>
          <ElButton v-if="canManage" type="primary" @click="editMember()">加入成员</ElButton>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>成员</th>
                <th>项目角色</th>
                <th>状态</th>
                <th v-if="canManage">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="member in members" :key="member.id">
                <td>
                  <strong>{{ member.displayName }}</strong
                  ><small>{{ member.username }}</small>
                </td>
                <td>
                  <ElTag v-for="role in member.roles" :key="role" effect="plain" class="inline-tag">{{
                    roleLabel(role)
                  }}</ElTag>
                </td>
                <td>
                  <ElTag :type="member.enabled ? 'success' : 'danger'" effect="light" size="small">{{
                    member.enabled ? '可登录' : '已停用'
                  }}</ElTag>
                </td>
                <td v-if="canManage" class="row-actions">
                  <ActionMenu
                    :label="`${member.displayName}的成员操作`"
                    :actions="[
                      { key: 'roles', label: '设置角色', icon: 'users' },
                      { key: 'remove', label: '移出项目', icon: 'trash', danger: true, divided: true },
                    ]"
                    @select="$event === 'roles' ? editMember(member) : deleteMember(member)"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </article>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>子系统</h2>
            <p class="muted">普通子系统继承项目权限；受限子系统仅授权成员可读取。</p>
          </div>
          <ElButton v-if="canManage" type="primary" @click="editSubsystem()">新建子系统</ElButton>
        </div>
        <ElEmpty v-if="!shownSubsystems.length" description="暂无可查看的子系统" />
        <div v-else class="subsystem-grid">
          <div v-for="sub in shownSubsystems" :key="sub.id" class="subsystem-card">
            <div class="subsystem-head">
              <h3>
                <RouterLink v-if="sub.accessible" :to="`/projects/${projectId()}/subsystems/${sub.id}`">{{
                  sub.name
                }}</RouterLink
                ><template v-else>{{ sub.name }}</template>
              </h3>
              <ElTag :type="sub.restricted ? 'warning' : 'success'" effect="plain">{{
                sub.restricted ? '受限' : '项目成员可见'
              }}</ElTag>
            </div>
            <div
              class="muted markdown-preview rich-content subsystem-description"
              v-html="
                renderMarkdown(
                  sub.accessible ? sub.description || '暂无说明' : '当前账号未获此子系统访问授权',
                )
              "
            ></div>
            <div class="subsystem-foot">
              <span>负责人：{{ memberName(sub.ownerId) }}</span
              ><span>创建者：{{ sub.creatorName || '待核验' }}</span
              ><RouterLink v-if="sub.accessible" :to="`/projects/${projectId()}/subsystems/${sub.id}`"
                ><ElButton text type="primary">进入子系统</ElButton></RouterLink
              ><span v-if="sub.restricted && isManager">已授权 {{ sub.memberIds.length }} 人</span>
              <ActionMenu
                v-if="canManage || sub.canDelete"
                :label="`${sub.name}的子系统操作`"
                :actions="canManage ? [{ key: 'manage', label: '管理子系统', icon: 'settings' }] : []"
                @select="
                  editSubsystem(managedSubsystems.find((item) => item.subsystem.id === sub.id) || null)
                "
              >
                <template #extra>
                  <EntityDeleteButton
                    v-if="sub.canDelete"
                    :project-id="projectId()"
                    :subsystem-id="sub.id"
                    kind="子系统"
                    @deleted="load"
                  >
                    <template #trigger="{ open, loading }"
                      ><ElDropdownItem
                        :divided="canManage"
                        class="is-danger"
                        :disabled="loading"
                        @click="open"
                        ><AppIcon name="trash" />删除子系统</ElDropdownItem
                      ></template
                    >
                  </EntityDeleteButton>
                </template>
              </ActionMenu>
            </div>
          </div>
        </div>
      </article>
    </template>
    <ElDialog
      v-model="projectDialog"
      title="编辑项目"
      width="min(560px, 92vw)"
      :before-close="closeEditor"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="saveProject"
        ><ElFormItem label="项目名称"
          ><ElInput v-model="projectForm.name" maxlength="100" :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目说明"
          ><RichTextEditor
            v-model="projectForm.description"
            label="项目说明"
            compact
            :max-length="2000"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目优先级"
          ><ElSelect v-model="projectForm.priority" :disabled="saving"
            ><ElOption
              v-for="priority in [0, 1, 2, 3]"
              :key="priority"
              :value="priority"
              :label="priorityLabel(priority)" /></ElSelect></ElFormItem
        ><ElFormItem label="项目目标日期"
          ><input
            v-model="projectForm.targetDate"
            type="date"
            class="plain-input"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="项目状态"
          ><ElSelect v-model="projectForm.status" :disabled="saving"
            ><ElOption
              v-for="status in ['PLANNING', 'ACTIVE', 'PAUSED', 'COMPLETED']"
              :key="status"
              :value="status"
              :label="projectStatusLabel(status)" /></ElSelect></ElFormItem
        ><ElFormItem label="项目负责人"
          ><ElSelect v-model="projectForm.ownerId" filterable :disabled="saving"
            ><ElOption
              v-for="member in members.filter((item) => item.enabled)"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect></ElFormItem
      ></ElForm>
      <template #footer
        ><ElButton :disabled="saving" @click="closeEditor(() => (projectDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveProject">保存</ElButton></template
      ></ElDialog
    >
    <ElDialog
      v-model="memberDialog"
      :title="editingMember ? '设置项目角色' : '加入项目成员'"
      width="min(560px, 92vw)"
      :before-close="closeEditor"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="saveMember"
        ><template v-if="!editingMember"
          ><ElFormItem label="搜索已创建的账号"
            ><div class="search-row">
              <ElInput
                v-model="candidateQuery"
                placeholder="输入用户名或姓名，至少 2 个字符"
                @keyup.enter="findCandidates"
              /><ElButton @click="findCandidates">搜索</ElButton>
            </div></ElFormItem
          ><ElFormItem label="选择成员"
            ><ElSelect v-model="memberForm.userId" filterable placeholder="请先搜索，再输入筛选"
              ><ElOption
                v-for="candidate in candidates"
                :key="candidate.id"
                :value="candidate.id"
                :label="`${candidate.displayName} (${candidate.username})`" /></ElSelect></ElFormItem
        ></template>
        <p v-else class="muted">{{ editingMember.displayName }} · {{ editingMember.username }}</p>
        <ElFormItem label="项目角色"
          ><ElCheckboxGroup v-model="memberForm.roles"
            ><ElCheckbox v-for="role in roleOptions" :key="role.code" :value="role.code">{{
              role.label
            }}</ElCheckbox></ElCheckboxGroup
          ></ElFormItem
        ></ElForm
      >
      <p class="field-help">角色仅在本项目生效；受限子系统仍需单独授权。平台管理员也须先加入项目。</p>
      <dl class="role-capability-list">
        <div v-for="role in roleOptions" :key="role.code">
          <dt>{{ role.label }}</dt>
          <dd>{{ role.description }}</dd>
        </div>
      </dl>
      <template #footer
        ><ElButton :disabled="saving" @click="closeEditor(() => (memberDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveMember">保存</ElButton></template
      ></ElDialog
    >
    <ElDialog
      v-model="subsystemDialog"
      :title="editingSubsystem ? '管理子系统' : '新建子系统'"
      width="min(620px, 94vw)"
      :before-close="closeEditor"
      :close-on-press-escape="!saving"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="saveSubsystem"
        ><ElFormItem label="子系统名称"
          ><ElInput v-model="subsystemForm.name" maxlength="100" :disabled="saving" /></ElFormItem
        ><ElFormItem label="说明"
          ><RichTextEditor
            v-model="subsystemForm.description"
            label="子系统说明"
            compact
            :max-length="2000"
            :disabled="saving" /></ElFormItem
        ><ElFormItem label="负责人"
          ><ElSelect v-model="subsystemForm.ownerId" filterable clearable placeholder="搜索姓名或账号"
            ><ElOption
              v-for="member in members.filter((item) => item.enabled)"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect
        ></ElFormItem>
        <ElFormItem label="访问范围"
          ><ElSelect v-model="subsystemForm.restricted"
            ><ElOption :value="false" label="项目所有成员可见" /><ElOption
              :value="true"
              label="仅授权成员可见" /></ElSelect></ElFormItem
        ><ElFormItem v-if="subsystemForm.restricted" label="授权成员"
          ><ElCheckboxGroup v-model="subsystemForm.memberIds"
            ><ElCheckbox
              v-for="member in members.filter((item) => item.enabled)"
              :key="member.id"
              :value="member.id"
              >{{ member.displayName }}</ElCheckbox
            ></ElCheckboxGroup
          >
          <p class="field-help">保存后，未勾选成员将无法读取该子系统。</p></ElFormItem
        ></ElForm
      >
      <template #footer
        ><ElButton :disabled="saving" @click="closeEditor(() => (subsystemDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveSubsystem">保存</ElButton></template
      ></ElDialog
    >
  </section>
</template>
