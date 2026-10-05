<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { projectScope, inScope } from '../../shared/project-scope'
import PlanNavigation from '../../shared/PlanNavigation.vue'
import AppIcon from '../../shared/AppIcon.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, nextTick, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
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
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { renderMarkdown } from '../../shared/markdown'
import { getProject, listMembers } from '../projects/api'
import type { ProjectDetail, ProjectMember } from '../projects/api'
import { getWork, listAllWork, workUrl } from '../workitems/api'
import type { WorkDetail, WorkSummary } from '../workitems/api'
import {
  editDraft,
  getCapacity,
  getSchedule,
  getScheduleSettings,
  publishSchedule,
  previewSchedule,
  updateCapacity,
  updateScheduleSettings,
} from './api'
import type {
  Allocation,
  CapacityDay,
  ScheduleConflict,
  SchedulePublishPreview,
  ScheduleSettings,
  WeekSchedule,
} from './api'
import ScheduleGantt from './ScheduleGantt.vue'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const projectId = () => String(route.params.id)
const currentScope = computed(() => projectScope(route))
function dateString(date: Date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}
function mondayOf(date: Date) {
  const result = new Date(date)
  result.setDate(result.getDate() - ((result.getDay() + 6) % 7))
  return dateString(result)
}
function addDays(value: string, days: number) {
  const date = new Date(`${value}T12:00:00`)
  date.setDate(date.getDate() + days)
  return dateString(date)
}
const weekStart = ref(mondayOf(new Date()))
const dates = computed(() => Array.from({ length: 7 }, (_, index) => addDays(weekStart.value, index)))
const ganttDates = computed(() => Array.from({ length: 28 }, (_, index) => addDays(weekStart.value, index)))
const project = ref<ProjectDetail | null>(null)
const members = ref<ProjectMember[]>([])
const schedule = ref<WeekSchedule | null>(null)
const ganttSchedules = ref<WeekSchedule[]>([])
const capacity = ref<CapacityDay[]>([])
const tasks = ref<WorkSummary[]>([])
const settings = ref<ScheduleSettings | null>(null)
const tab = ref<'draft' | 'published' | 'capacity'>('published')
const viewMode = ref<'gantt' | 'list'>('gantt')
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const formError = ref('')
useVisibleErrors(error, formError)
const publishDialog = ref(false)
const publishPreview = ref<SchedulePublishPreview | null>(null)
const previewing = ref(false)
const capacityDialog = ref(false)
const settingsDialog = ref(false)
const allocationForm = reactive({ itemId: '', userId: '', workDate: '', hours: 1 })
const selectedWork = ref<WorkDetail | null>(null)
const selectingTask = ref(false)
const allocationDirty = computed(() => Boolean(allocationForm.itemId || allocationForm.userId))
async function canLeave() {
  if (saving.value || selectingTask.value) return false
  if (!allocationDirty.value) return true
  try {
    await ElMessageBox.confirm('当前工时尚未加入草案，离开会丢弃这条输入。', '工时尚未保存', {
      confirmButtonText: '丢弃并继续',
      cancelButtonText: '继续填写',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async (to, from) => {
  if (to.params.id === from.params.id && to.query.subsystemId === from.query.subsystemId) return
  if (!(await canLeave())) return false
  clearAllocation()
})
const allocationPeople = computed(() => {
  const work = selectedWork.value
  if (!work || work.item.id !== allocationForm.itemId) return []
  const ids = new Set([work.item.ownerId, ...work.collaboratorIds])
  return members.value.filter((member) => member.enabled && ids.has(member.id))
})
const publication = reactive({ reason: '', conflictReason: '' })
const capacityForm = reactive({
  userId: '',
  displayName: '',
  workDate: '',
  revision: null as number | null,
  baseOverrideHours: null as number | null,
  leaveHours: 0,
  reservedHours: 0,
})
const settingsForm = reactive({ weekdayHours: 8, weekendHours: 0, revision: 0 })
const canManage = computed(() => schedule.value?.canManage && project.value?.project.status !== 'ARCHIVED')
const canEdit = computed(
  () =>
    (schedule.value?.canEdit ?? schedule.value?.canManage) && project.value?.project.status !== 'ARCHIVED',
)
const selectedRows = computed(() =>
  ((tab.value === 'draft' ? schedule.value?.draft : schedule.value?.published) || []).filter((row) =>
    inScope(row.subsystemId, currentScope.value),
  ),
)
const ganttAllocations = computed(() =>
  ganttSchedules.value
    .flatMap((week) => (tab.value === 'draft' ? week.draft : week.published))
    .filter((row) => inScope(row.subsystemId, currentScope.value)),
)
const activeTasks = computed(() =>
  tasks.value.filter(
    (item) =>
      inScope(item.subsystemId, currentScope.value) &&
      ['TASK', 'BUG'].includes(item.type) &&
      !['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(item.status) &&
      !tasks.value.some(
        (child) =>
          child.parentId === item.id && !['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(child.status),
      ),
  ),
)
function conflictDescription(conflict: ScheduleConflict) {
  const labels: Record<string, string> = {
    OVER_CAPACITY: '人员超载',
    AFTER_TARGET_DATE: '超过交付目标日期',
    DEPENDENCY_DATE: '前置依赖日期冲突',
  }
  return [
    labels[conflict.code] || conflict.code,
    conflict.workDate,
    conflict.userId ? memberName(conflict.userId) : '',
    conflict.itemId ? tasks.value.find((task) => task.id === conflict.itemId)?.title : '',
    conflict.plannedHours !== null
      ? conflict.code === 'OVER_CAPACITY'
        ? `${conflict.plannedHours} / ${conflict.availableHours} 小时`
        : `计划投入 ${conflict.plannedHours} 小时`
      : '',
  ]
    .filter(Boolean)
    .join(' · ')
}
const memberName = (id: string) => members.value.find((member) => member.id === id)?.displayName || '原成员'
const capacityKey = (userId: string, date: string) => `${userId}:${date}`
const capacityMap = computed(
  () => new Map(capacity.value.map((day) => [capacityKey(day.userId, day.workDate), day])),
)
const shownPeople = computed(() => members.value.filter((member) => member.enabled))
const formatDate = (value: string) =>
  new Date(`${value}T12:00:00`).toLocaleDateString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    weekday: 'short',
  })
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [currentProject, currentSchedule, currentMembers] = await Promise.all([
      getProject(projectId()),
      getSchedule(projectId(), weekStart.value),
      listMembers(projectId()),
    ])
    const manager = currentSchedule.canManage
    const editor = currentSchedule.canEdit ?? manager
    const [currentCapacity, currentTasks, currentSettings, followingWeeks] = await Promise.all([
      manager ? getCapacity(projectId(), weekStart.value) : Promise.resolve([] as CapacityDay[]),
      editor ? listAllWork(projectId()) : Promise.resolve([] as WorkSummary[]),
      auth.user?.platformAdmin ? getScheduleSettings() : Promise.resolve(null),
      viewMode.value === 'gantt'
        ? Promise.all([1, 2, 3].map((week) => getSchedule(projectId(), addDays(weekStart.value, week * 7))))
        : Promise.resolve([] as WeekSchedule[]),
    ])
    if (current !== requestId) return
    project.value = currentProject
    schedule.value = currentSchedule
    ganttSchedules.value = [currentSchedule, ...followingWeeks]
    members.value = currentMembers
    capacity.value = currentCapacity
    tasks.value = currentTasks
    settings.value = currentSettings
    if (!editor && tab.value !== 'published') tab.value = 'published'
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(
  () => route.params.id,
  () => clearAllocation(),
)
watch([() => route.params.id, weekStart, viewMode], load, { immediate: true })
async function selectGanttAllocation(row: Allocation) {
  if (!canEdit.value) {
    await router.push(workUrl(projectId(), row.itemId))
    return
  }
  tab.value = 'draft'
  await chooseTask(row.itemId)
  allocationForm.userId = row.userId
  allocationForm.workDate = row.workDate
  allocationForm.hours = row.hours
  weekStart.value = mondayOf(new Date(`${row.workDate}T12:00:00`))
  await nextTick()
  document.getElementById('schedule-entry')?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}
let taskRequestId = 0
async function chooseTask(id: string) {
  const current = ++taskRequestId
  allocationForm.itemId = id
  allocationForm.userId = ''
  selectedWork.value = null
  selectingTask.value = true
  formError.value = ''
  try {
    const item = await getWork(projectId(), id)
    if (current !== taskRequestId) return
    selectedWork.value = item
    allocationForm.userId = item.item.ownerId || ''
    if (!allocationForm.workDate) {
      const today = dateString(new Date())
      allocationForm.workDate = dates.value.includes(today) ? today : weekStart.value
    }
  } catch (cause) {
    if (current === taskRequestId) formError.value = errorMessage(cause)
  } finally {
    if (current === taskRequestId) selectingTask.value = false
  }
}
function clearAllocation() {
  taskRequestId += 1
  selectingTask.value = false
  selectedWork.value = null
  Object.assign(allocationForm, { itemId: '', userId: '', workDate: '', hours: 1 })
}
async function saveAllocation() {
  if (saving.value || selectingTask.value) return
  if (!schedule.value || !allocationForm.itemId || !allocationForm.userId || !allocationForm.workDate) {
    formError.value = '请选择工作项、成员和日期'
    return
  }
  const hours = Number(allocationForm.hours)
  if (!allocationPeople.value.some((member) => member.id === allocationForm.userId)) {
    formError.value = '请选择此工作项的负责人或协作者；可先在工作项详情中调整协作者'
    return
  }
  if (!dates.value.includes(allocationForm.workDate)) {
    formError.value = '请选择当前显示周内的日期'
    return
  }
  if (!Number.isFinite(hours) || hours <= 0 || hours > 24) {
    formError.value = '每日投入须大于 0 且不超过 24 小时'
    return
  }
  saving.value = true
  formError.value = ''
  try {
    await editDraft(projectId(), { revision: schedule.value.draftRevision, ...allocationForm, hours })
    clearAllocation()
    await load()
    tab.value = 'draft'
    ElMessage.success('草案已保存，团队可继续编辑，经理发布后计入正式排期')
  } catch (cause) {
    formError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function removeAllocation(row: Allocation) {
  if (!schedule.value) return
  saving.value = true
  formError.value = ''
  try {
    await editDraft(projectId(), {
      revision: schedule.value.draftRevision,
      itemId: row.itemId,
      userId: row.userId,
      workDate: row.workDate,
      hours: 0,
    })
    await load()
  } catch (cause) {
    formError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openPublish() {
  formError.value = ''
  if (saving.value || previewing.value) return
  if (allocationDirty.value) {
    formError.value = '编辑区还有未保存的投入，请先保存草案或清空编辑，再发布'
    tab.value = 'draft'
    nextTick(() =>
      document.getElementById('schedule-entry')?.scrollIntoView({ behavior: 'smooth', block: 'center' }),
    )
    return
  }
  publishDialog.value = true
  publishPreview.value = null
  previewing.value = true
  const target = projectId()
  try {
    const result = await previewSchedule(target)
    if (projectId() === target) publishPreview.value = result
  } catch (cause) {
    if (projectId() === target) formError.value = errorMessage(cause)
  } finally {
    previewing.value = false
  }
}
async function publish() {
  if (!schedule.value || saving.value || allocationDirty.value || !publishPreview.value || previewing.value)
    return
  if (!publishPreview.value.changes.length) {
    formError.value = '草案与正式排期一致，没有需要发布的变更'
    return
  }
  if (publishPreview.value.conflicts.length && !publication.conflictReason.trim()) {
    formError.value = '请先查看冲突，并填写接受冲突的原因'
    return
  }
  if (schedule.value.publishedVersion && !publication.reason.trim()) {
    formError.value = '调整已发布的排期时，请说明本次变更原因'
    return
  }
  if (publication.reason.length > 2000 || publication.conflictReason.length > 2000) {
    formError.value = '发布说明和冲突原因均不能超过 2000 字符'
    return
  }
  saving.value = true
  formError.value = ''
  try {
    await publishSchedule(projectId(), {
      revision: publishPreview.value.draftRevision,
      previewToken: publishPreview.value.previewToken,
      ...publication,
    })
    publishDialog.value = false
    publication.reason = ''
    publication.conflictReason = ''
    await load()
    tab.value = 'published'
  } catch (cause) {
    formError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function openCapacity(day: CapacityDay) {
  Object.assign(capacityForm, {
    userId: day.userId,
    displayName: day.displayName,
    workDate: day.workDate,
    revision: day.revision,
    baseOverrideHours: day.baseOverrideHours,
    leaveHours: day.leaveHours,
    reservedHours: day.reservedHours,
  })
  formError.value = ''
  capacityDialog.value = true
}
async function saveCapacity() {
  saving.value = true
  formError.value = ''
  try {
    const base = capacityForm.baseOverrideHours as number | string | null
    await updateCapacity(projectId(), capacityForm.userId, capacityForm.workDate, {
      revision: capacityForm.revision,
      baseHours: base === null || base === '' ? null : Number(base),
      leaveHours: Number(capacityForm.leaveHours),
      reservedHours: Number(capacityForm.reservedHours),
    })
    capacityDialog.value = false
    await load()
  } catch (cause) {
    formError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function openSettings() {
  if (!settings.value) return
  Object.assign(settingsForm, settings.value)
  formError.value = ''
  settingsDialog.value = true
}
async function saveSettings() {
  saving.value = true
  formError.value = ''
  try {
    settings.value = await updateScheduleSettings({ ...settingsForm })
    settingsDialog.value = false
    await load()
  } catch (cause) {
    formError.value = errorMessage(cause)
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
        <span class="eyebrow">PROJECT SCHEDULE</span>
        <h1>人员负荷</h1>
        <p class="muted">
          按成员和日期安排工作项每天投入的小时数；经理发布后计入团队容量。任务日期、依赖和进度在项目甘特计划中编辑。
        </p>
      </div>
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <PlanNavigation :project-id="projectId()" />
    <ProjectScopeSelector :project-id="projectId()" :disabled="saving" />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElSkeleton v-if="busy" :rows="7" animated class="state-card" />
    <template v-else-if="schedule && project">
      <div class="planning-summary detail-panel section-panel">
        <div>
          <span class="eyebrow">{{ project.project.projectKey }}</span>
          <div class="planning-week-title">
            <h2>{{ formatDate(weekStart) }} — {{ formatDate(addDays(weekStart, 6)) }}</h2>
            <div class="week-controls" role="group" aria-label="周切换">
              <ElButton class="icon-button" aria-label="上一周" @click="weekStart = addDays(weekStart, -7)"
                ><AppIcon name="previous"
              /></ElButton>
              <ElButton text @click="weekStart = mondayOf(new Date())">本周</ElButton>
              <ElButton class="icon-button" aria-label="下一周" @click="weekStart = addDays(weekStart, 7)"
                ><AppIcon name="next"
              /></ElButton>
            </div>
          </div>
          <p class="muted">
            {{ schedule.publishedVersion ? `已发布 v${schedule.publishedVersion}` : '尚未发布排期' }}
            <template v-if="canEdit"> · 草案修订 {{ schedule.draftRevision }}</template>
          </p>
        </div>
        <div class="heading-actions">
          <ElButton v-if="auth.user?.platformAdmin && settings" @click="openSettings">团队工作日历</ElButton>
          <ElButton v-if="canManage" type="primary" @click="openPublish">发布草案</ElButton>
        </div>
      </div>
      <SegmentedControl
        v-model="tab"
        label="工时工作区"
        :options="[
          { value: 'published', label: '团队已发布' },
          ...(canEdit ? [{ value: 'draft', label: '团队草案' }] : []),
          ...(schedule.canManage ? [{ value: 'capacity', label: '人员周视图' }] : []),
        ]"
        class="section-tabs"
      />
      <ElAlert
        v-if="formError && !publishDialog && !capacityDialog && !settingsDialog"
        :title="formError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <template v-if="tab !== 'capacity'">
        <div class="planning-view-bar">
          <div>
            <strong>工时视图</strong>
            <span>{{ viewMode === 'gantt' ? '当前周起连续四周的每日投入' : '当前一周的逐日工时' }}</span>
          </div>
          <SegmentedControl
            v-model="viewMode"
            label="工时显示方式"
            :options="[
              { value: 'gantt', label: '四周工时图' },
              { value: 'list', label: '明细列表' },
            ]"
          />
        </div>
        <article v-if="tab === 'draft' && canEdit" id="schedule-entry" class="detail-panel section-panel">
          <div class="section-title">
            <div>
              <h2>安排每日投入</h2>
              <p class="muted">只为可执行的任务或 BUG 排期。发布会提交本项目所有周的草案。</p>
            </div>
          </div>
          <div class="planning-entry-form">
            <ElSelect
              v-model="allocationForm.itemId"
              filterable
              placeholder="选择工作项"
              :disabled="saving"
              @change="chooseTask"
            >
              <ElOption
                v-for="item in activeTasks"
                :key="item.id"
                :value="item.id"
                :label="`${item.itemKey} · ${item.title}`"
              />
            </ElSelect>
            <ElSelect
              v-model="allocationForm.userId"
              filterable
              placeholder="负责人或协作者"
              :loading="selectingTask"
              :disabled="saving || selectingTask || !selectedWork"
            >
              <ElOption
                v-for="member in allocationPeople"
                :key="member.id"
                :value="member.id"
                :label="`${member.displayName} (${member.username})`"
              />
            </ElSelect>
            <ElSelect v-model="allocationForm.workDate" placeholder="日期">
              <ElOption v-for="date in dates" :key="date" :value="date" :label="formatDate(date)" />
            </ElSelect>
            <ElInput v-model.number="allocationForm.hours" type="number" min="0.25" max="24" step="0.25">
              <template #append>小时</template>
            </ElInput>
            <ElButton type="primary" :loading="saving" :disabled="selectingTask" @click="saveAllocation"
              >保存草案</ElButton
            >
            <ElButton v-if="allocationDirty" :disabled="saving" @click="clearAllocation">清空编辑</ElButton>
          </div>
          <p v-if="selectedWork && !allocationPeople.length" class="field-help">
            此工作项尚无可排期成员，请先在工作项详情中指定负责人或协作者。
          </p>
        </article>
        <ScheduleGantt
          v-if="viewMode === 'gantt'"
          :project-id="projectId()"
          :dates="ganttDates"
          :allocations="ganttAllocations"
          :can-edit="!!canEdit"
          :member-name="memberName"
          @select="selectGanttAllocation"
        />
        <article v-else class="detail-panel section-panel">
          <div class="section-title">
            <h2>{{ tab === 'draft' ? '本周草案' : '本周正式排期' }}</h2>
            <ElTag effect="plain">{{ selectedRows.length }} 条投入</ElTag>
          </div>
          <ElEmpty
            v-if="!selectedRows.length"
            :description="tab === 'draft' ? '本周暂无草案投入' : '本周未排期'"
          />
          <div v-else class="planning-allocation-list">
            <div
              v-for="row in selectedRows"
              :key="`${row.itemId}:${row.userId}:${row.workDate}`"
              class="planning-allocation-row"
            >
              <span class="planning-date">{{ formatDate(row.workDate) }}</span>
              <RouterLink :to="workUrl(projectId(), row.itemId)">
                <strong>{{ row.itemKey }} · {{ row.title }}</strong>
                <StatusBadge
                  kind="work-status"
                  :value="row.status"
                  class="`work-status--${row.status.toLowerCase()} planning-status-tag`"
                  size="small"
                />
              </RouterLink>
              <span>{{ memberName(row.userId) }}</span>
              <strong>{{ row.hours }} 小时</strong>
              <ElButton
                v-if="tab === 'draft' && canEdit"
                text
                :disabled="saving"
                @click="removeAllocation(row)"
                >移除</ElButton
              >
            </div>
          </div>
        </article>
        <article v-if="schedule.canManage && schedule.history.length" class="detail-panel section-panel">
          <h2>发布记录</h2>
          <div class="planning-history">
            <div v-for="entry in schedule.history" :key="entry.versionNo">
              <strong>v{{ entry.versionNo }}</strong>
              <span>{{ new Date(entry.publishedAt).toLocaleString('zh-CN') }}</span>
              <div
                class="markdown-preview rich-content"
                v-html="renderMarkdown(entry.reason || '首次发布')"
              ></div>
              <small v-if="entry.conflictReason">
                保留冲突：
                <span
                  class="markdown-preview rich-content"
                  v-html="renderMarkdown(entry.conflictReason)"
                ></span>
              </small>
            </div>
          </div>
        </article>
      </template>
      <article v-else class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>人员周负荷</h2>
            <p class="muted">总投入含其他项目及当前无权查看的排期；仅显示汇总工时。</p>
          </div>
        </div>
        <div class="planning-table-wrap">
          <table class="planning-capacity-table">
            <thead>
              <tr>
                <th>成员</th>
                <th v-for="date in dates" :key="date">{{ formatDate(date) }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="person in shownPeople" :key="person.id">
                <th>{{ person.displayName }}</th>
                <td v-for="date in dates" :key="date">
                  <template v-if="capacityMap.get(capacityKey(person.id, date))">
                    <button
                      type="button"
                      class="capacity-cell"
                      :class="{ overloaded: capacityMap.get(capacityKey(person.id, date))?.overloaded }"
                      :disabled="!canManage"
                      @click="openCapacity(capacityMap.get(capacityKey(person.id, date))!)"
                    >
                      <strong>
                        {{ capacityMap.get(capacityKey(person.id, date))?.totalHours }} /
                        {{ capacityMap.get(capacityKey(person.id, date))?.availableHours }} 小时
                      </strong>
                      <small v-if="capacityMap.get(capacityKey(person.id, date))?.otherHours">
                        其他占用 {{ capacityMap.get(capacityKey(person.id, date))?.otherHours }}
                      </small>
                      <small v-if="capacityMap.get(capacityKey(person.id, date))?.overloaded">超载</small>
                    </button>
                  </template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </article>
    </template>
    <ElDialog
      v-model="publishDialog"
      title="发布项目排期"
      width="min(560px, 94vw)"
      :close-on-click-modal="!saving"
    >
      <ElAlert
        v-if="formError"
        :title="formError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p class="muted">发布完整项目草案，包含所有周次。请先核对人员、日期和每日投入；保留此前正式版本。</p>
      <ElSkeleton v-if="previewing" :rows="3" animated />
      <div v-else-if="publishPreview" class="schedule-publication-preview">
        <p>
          本次范围：{{ publishPreview.dateFrom || '暂无安排' }} — {{ publishPreview.dateTo || '暂无安排' }} ·
          {{ publishPreview.changes.length }} 条变更
        </p>
        <p v-if="!publishPreview.changes.length" class="field-help">草案与已发布排期一致。</p>
        <div class="table-scroll publication-change-list">
          <table class="data-table">
            <thead>
              <tr>
                <th>工作 / 成员</th>
                <th>日期</th>
                <th>原投入 → 新投入</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="change in publishPreview.changes"
                :key="`${change.itemId}:${change.userId}:${change.workDate}`"
              >
                <td>
                  {{ change.itemKey }} · {{ change.title }}<small>{{ change.userName }}</small>
                </td>
                <td>{{ change.workDate }}</td>
                <td>{{ change.beforeHours }} → {{ change.afterHours }} 小时</td>
              </tr>
            </tbody>
          </table>
        </div>
        <ElAlert
          v-if="publishPreview.conflicts.length"
          :title="`${publishPreview.conflicts.length} 项冲突需要说明原因`"
          type="warning"
          :closable="false"
        />
        <ul v-if="publishPreview.conflicts.length">
          <li v-for="(conflict, index) in publishPreview.conflicts" :key="index">
            {{ conflictDescription(conflict) }}
          </li>
        </ul>
      </div>
      <ElButton v-if="!previewing" @click="openPublish">重新预览</ElButton>
      <p>发布或变更说明</p>
      <RichTextEditor
        v-model="publication.reason"
        label="发布或变更说明"
        compact
        :max-length="2000"
        :disabled="saving"
      />
      <p>保留冲突的原因（如有超载、依赖或目标日期冲突）</p>
      <RichTextEditor
        v-model="publication.conflictReason"
        label="保留冲突的原因"
        compact
        :max-length="2000"
        :disabled="saving"
      />
      <template #footer>
        <ElButton :disabled="saving" @click="publishDialog = false">取消</ElButton>
        <ElButton
          type="primary"
          :loading="saving"
          :disabled="previewing || !publishPreview?.changes.length"
          @click="publish"
          >确认发布</ElButton
        >
      </template>
    </ElDialog>
    <ElDialog
      v-model="capacityDialog"
      :title="`${capacityForm.displayName} · ${formatDate(capacityForm.workDate)}`"
      width="min(500px, 94vw)"
      :close-on-click-modal="!saving"
    >
      <ElAlert
        v-if="formError"
        :title="formError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p class="muted">可用容量 = 工作时数 − 请假 − 固定预留；工作时数留空时使用团队默认日历。</p>
      <label class="planning-field"
        >当日工作时数（留空用默认）
        <ElInput
          v-model.number="capacityForm.baseOverrideHours"
          type="number"
          min="0"
          max="24"
          step="0.25"
          clearable
        />
      </label>
      <label class="planning-field"
        >请假时数
        <ElInput v-model.number="capacityForm.leaveHours" type="number" min="0" max="24" step="0.25" />
      </label>
      <label class="planning-field"
        >会议和固定事务预留
        <ElInput v-model.number="capacityForm.reservedHours" type="number" min="0" max="24" step="0.25" />
      </label>
      <template #footer>
        <ElButton :disabled="saving" @click="capacityDialog = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="saveCapacity">保存容量</ElButton>
      </template>
    </ElDialog>
    <ElDialog
      v-model="settingsDialog"
      title="团队默认工作日历"
      width="min(460px, 94vw)"
      :close-on-click-modal="!saving"
    >
      <ElAlert
        v-if="formError"
        :title="formError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p class="muted">仅平台管理员可调整默认时数；个人日期例外仍单独生效。</p>
      <label class="planning-field"
        >周一至周五每日工时
        <ElInput v-model.number="settingsForm.weekdayHours" type="number" min="0" max="24" step="0.25" />
      </label>
      <label class="planning-field"
        >周末每日工时
        <ElInput v-model.number="settingsForm.weekendHours" type="number" min="0" max="24" step="0.25" />
      </label>
      <template #footer>
        <ElButton :disabled="saving" @click="settingsDialog = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="saveSettings">保存日历</ElButton>
      </template>
    </ElDialog>
  </section>
</template>
