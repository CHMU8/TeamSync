<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { notificationChannel, personalPath, workspacePage } from '../../shared/workspace-navigation'
import type { NotificationChannel } from '../../shared/workspace-navigation'
import {
  ElAlert,
  ElButton,
  ElEmpty,
  ElMessage,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import { listProjectTree } from '../projects/api'
import type { Project } from '../projects/api'
import { errorMessage } from '../../shared/http'
import { fixedVersionUrl } from '../documents/api'
import { workLocation, workLabel } from '../workitems/api'
import {
  completeTodo,
  announceInboxChange,
  getInboxCounts,
  listNotifications,
  listProjectNotifications,
  markProjectNotificationRead,
  listScheduleNotifications,
  listTodos,
  listWorkNotifications,
  markNotificationRead,
  markNotificationsRead,
  markScheduleNotificationRead,
  markWorkNotificationRead,
} from './api'
import type {
  InboxCounts,
  Notification,
  ScheduleNotification,
  Todo,
  WorkNotification,
  ProjectNotification,
} from './api'

const props = withDefaults(
  defineProps<{ embedded?: boolean; section?: 'todos' | 'updates'; channel?: NotificationChannel }>(),
  { section: 'todos', channel: 'notifications' },
)
const emit = defineEmits<{ counts: [value: InboxCounts] }>()
const route = useRoute()
const router = useRouter()
const projects = ref<Project[]>([])
const projectFilter = ref('')
const readState = ref<'all' | 'unread' | 'read'>('all')
const selectedIds = ref<string[]>([])
const noticeFilters = () => ({ projectId: projectFilter.value, readState: readState.value })
const tab = computed<'notifications' | 'todos' | 'work' | 'schedule' | 'project'>(() =>
  props.section === 'todos' ? 'todos' : notificationChannel(props.channel),
)
const noticeOptions = computed(() => [
  { value: 'notifications' as const, label: `资料通知 · ${counts.value.unreadNotifications}` },
  { value: 'work' as const, label: `工作项 · ${counts.value.unreadWorkNotifications}` },
  { value: 'schedule' as const, label: `排期 · ${counts.value.unreadScheduleNotifications}` },
  { value: 'project' as const, label: `加入项目 · ${counts.value.unreadProjectNotifications || 0}` },
])
function changeChannel(value: NotificationChannel) {
  void router.push(personalPath('updates', { ...noticeFilters(), channel: value }))
}
function changeFilters() {
  void router.push(personalPath('updates', { ...noticeFilters(), channel: props.channel }))
}
function changePage(value: number) {
  void router.push(
    personalPath(props.section, {
      ...noticeFilters(),
      channel: props.channel,
      status: todoStatus.value,
      page: String(value),
    }),
  )
}
function changeTodoStatus(value: 'OPEN' | 'DONE' | 'CANCELLED') {
  void router.push(personalPath('todos', { status: value }))
}
const todoStatus = ref<'OPEN' | 'DONE' | 'CANCELLED'>('OPEN')
const notificationPage = ref(1)
const todoPage = ref(1)
const notifications = ref<Notification[]>([])
const workNotifications = ref<WorkNotification[]>([])
const scheduleNotifications = ref<ScheduleNotification[]>([])
const projectNotifications = ref<ProjectNotification[]>([])
const projectTotal = ref(0)
const todos = ref<Todo[]>([])
const notificationTotal = ref(0)
const workTotal = ref(0)
const workPage = ref(1)
const schedulePage = ref(1)
const scheduleTotal = ref(0)
const todoTotal = ref(0)
const counts = ref<InboxCounts>({
  unreadNotifications: 0,
  openTodos: 0,
  unreadWorkNotifications: 0,
  unreadScheduleNotifications: 0,
})
const busy = ref(true)
const error = ref('')
useVisibleErrors(error)
const acting = ref('')
const currentNotifications = computed(() =>
  tab.value === 'notifications'
    ? notifications.value
    : tab.value === 'work'
      ? workNotifications.value
      : tab.value === 'project'
        ? projectNotifications.value
        : scheduleNotifications.value,
)
const unreadIds = computed(() =>
  currentNotifications.value.filter((item) => !item.readAt).map((item) => item.id),
)
const allSelected = computed(
  () => unreadIds.value.length > 0 && unreadIds.value.every((id) => selectedIds.value.includes(id)),
)
function selectNotice(id: string, checked: boolean) {
  selectedIds.value = checked
    ? [...new Set([...selectedIds.value, id])]
    : selectedIds.value.filter((value) => value !== id)
}
function selectPage(checked: boolean) {
  selectedIds.value = checked ? [...unreadIds.value] : []
}
const notificationReturn = computed(() =>
  personalPath('updates', {
    ...noticeFilters(),
    channel: props.channel,
    page: String(notificationPage.value),
  }),
)
const eventLabel = (value: string) =>
  (({ PUBLISHED: '资料更新', MENTION: '有人 @ 我', REPLY: '讨论回复' }) as Record<string, string>)[value] ||
  value
const todoLabel = (value: string) =>
  (({ VERSION_CONFIRM: '确认资料版本', MENTION: '处理 @ 提及' }) as Record<string, string>)[value] || value
const target = (item: Notification | Todo) => ({
  path: fixedVersionUrl(item.projectId, item.documentId, item.versionId),
  query: {
    from: personalPath(props.section, {
      ...noticeFilters(),
      channel: props.channel,
      status: todoStatus.value,
      page: String(props.section === 'todos' ? todoPage.value : notificationPage.value),
    }),
  },
})
const workEventLabel = (value: string, type: string) =>
  value === 'VERIFY'
    ? type === 'BUG'
      ? 'BUG 提交验证'
      : type === 'REQUIREMENT'
        ? '需求提交评审 / 验收'
        : '任务提交验收'
    : (
        {
          ASSIGNED: '工作项分派',
          NEEDS_ASSIGNMENT: '待分派，请确认负责人',
          OWNER_CHANGED: '负责人已变更 / 接单',
          COMMENT: '工作项反馈',
          MENTION: '有人 @ 我',
          STATUS: '工作项状态变化',
        } as Record<string, string>
      )[value] || value
let requestId = 0
let disposed = false
let timer: ReturnType<typeof globalThis.setInterval> | undefined
async function refresh(silent = false) {
  if (disposed) return
  if (silent && (busy.value || acting.value)) return
  const current = ++requestId
  if (!silent) busy.value = true
  error.value = ''
  try {
    const [summary, notices, work, workNotices, planNotices, projectNotices] = await Promise.all([
      getInboxCounts(),
      listNotifications(notificationPage.value, noticeFilters()),
      listTodos(todoStatus.value, todoPage.value),
      listWorkNotifications(workPage.value, noticeFilters()),
      listScheduleNotifications(schedulePage.value, noticeFilters()),
      listProjectNotifications(notificationPage.value, noticeFilters()),
    ])
    if (current === requestId) {
      counts.value = summary
      emit('counts', summary)
      notifications.value = notices.items
      notificationTotal.value = notices.total
      workNotifications.value = workNotices.items
      workTotal.value = workNotices.total
      scheduleNotifications.value = planNotices.items
      scheduleTotal.value = planNotices.total
      projectNotifications.value = projectNotices.items
      projectTotal.value = projectNotices.total
      todos.value = work.items
      todoTotal.value = work.total
      selectedIds.value = selectedIds.value.filter((id) => unreadIds.value.includes(id))
      if (props.section === 'updates') {
        const total =
          tab.value === 'notifications'
            ? notices.total
            : tab.value === 'work'
              ? workNotices.total
              : tab.value === 'project'
                ? projectNotices.total
                : planNotices.total
        const lastPage = Math.max(1, Math.ceil(total / 20))
        if (notificationPage.value > lastPage)
          void router.replace(
            personalPath('updates', { ...noticeFilters(), channel: props.channel, page: String(lastPage) }),
          )
      }
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function load() {
  return refresh(false)
}
async function readProject(id: string) {
  if (acting.value) return
  acting.value = id
  try {
    await markProjectNotificationRead(id)
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
const projectEventLabel = (value: string) =>
  (
    ({
      REQUESTED: '新成员申请加入',
      APPROVED: '加入申请已批准',
      REJECTED: '加入申请未通过',
      CANCELLED: '加入申请已撤回',
    }) as Record<string, string>
  )[value] || value
const projectTarget = (item: ProjectNotification) =>
  item.eventType === 'REQUESTED' ? `/projects/${item.projectId}#project-join` : '/join'
async function read(id: string) {
  if (acting.value) return
  acting.value = id
  try {
    await markNotificationRead(id)
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
async function done(id: string) {
  if (acting.value) return
  const originalPage = todoPage.value
  const originalStatus = todoStatus.value
  acting.value = id
  try {
    await completeTodo(id)
    if (
      !disposed &&
      props.section === 'todos' &&
      todoPage.value === originalPage &&
      todoStatus.value === originalStatus &&
      todos.value.length === 1 &&
      originalPage > 1
    ) {
      await router.replace(personalPath('todos', { status: originalStatus, page: String(originalPage - 1) }))
    }
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
async function readWork(id: string) {
  if (acting.value) return
  acting.value = id
  try {
    await markWorkNotificationRead(id)
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
async function readSchedule(id: string) {
  if (acting.value) return
  acting.value = id
  try {
    await markScheduleNotificationRead(id)
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
async function readSelected() {
  if (acting.value || props.section !== 'updates' || !selectedIds.value.length) return
  const channel = props.channel
  const ids = [...selectedIds.value]
  const originalPath = route.fullPath
  acting.value = 'batch'
  try {
    const result = await markNotificationsRead(channel, ids)
    announceInboxChange()
    ElMessage.success(`已将 ${result.updated} 条通知标记为已读`)
    if (!disposed && originalPath === route.fullPath) {
      selectedIds.value = []
      await load()
    }
  } catch (cause) {
    if (!disposed && originalPath === route.fullPath) error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
watch(
  () => [
    props.section,
    props.channel,
    route.query.page,
    route.query.status,
    route.query.projectId,
    route.query.readState,
  ],
  () => {
    const currentPage = workspacePage(route.query.page)
    notificationPage.value = workPage.value = schedulePage.value = todoPage.value = currentPage
    todoStatus.value =
      route.query.status === 'DONE' || route.query.status === 'CANCELLED' ? route.query.status : 'OPEN'
    projectFilter.value = typeof route.query.projectId === 'string' ? route.query.projectId : ''
    readState.value =
      route.query.readState === 'unread' || route.query.readState === 'read' ? route.query.readState : 'all'
    selectedIds.value = []
    void load()
  },
  { immediate: true },
)
onMounted(() => {
  timer = globalThis.setInterval(() => refresh(true), 30_000)
  void listProjectTree()
    .then((value) => {
      if (!disposed) projects.value = value
    })
    .catch((cause) => {
      if (!disposed) error.value = errorMessage(cause)
    })
})
onUnmounted(() => {
  disposed = true
  requestId++
  if (timer !== undefined) globalThis.clearInterval(timer)
})
</script>
<template>
  <section>
    <div v-if="!embedded" class="page-heading">
      <div>
        <span class="eyebrow">MY WORK</span>
        <h1>通知与待办</h1>
        <p class="muted">
          这里处理资料确认和协作消息；需要执行或验收的任务，请进入“我的工作项”。标记已读不会改变工作状态。
        </p>
      </div>
      <RouterLink to="/my-work?tab=work"><ElButton type="primary">我的工作项</ElButton></RouterLink>
    </div>
    <p v-if="section === 'todos'" class="workspace-view-help">
      确认资料版本和处理提及；这些待办与工作项状态分别记录。
    </p>
    <template v-else>
      <SegmentedControl
        :model-value="notificationChannel(channel)"
        label="通知类别"
        class="section-tabs"
        :options="noticeOptions"
        @update:model-value="changeChannel"
      />
      <p class="workspace-view-help">标记已读只处理消息，不会确认资料或完成工作项。</p>
      <div class="notification-filters">
        <ElSelect
          v-model="projectFilter"
          filterable
          clearable
          placeholder="全部项目"
          aria-label="通知项目"
          :disabled="!!acting"
          @change="changeFilters"
        >
          <ElOption v-for="project in projects" :key="project.id" :value="project.id" :label="project.name" />
        </ElSelect>
        <ElSelect v-model="readState" aria-label="通知阅读状态" :disabled="!!acting" @change="changeFilters">
          <ElOption value="all" label="全部通知" /><ElOption value="unread" label="只看未读" /><ElOption
            value="read"
            label="已读通知"
          />
        </ElSelect>
      </div>
      <div v-if="!busy && unreadIds.length" class="notification-batch" role="group" aria-label="批量处理通知">
        <label
          ><input
            type="checkbox"
            :checked="allSelected"
            :indeterminate="selectedIds.length > 0 && !allSelected"
            :disabled="!!acting"
            @change="selectPage(($event.target as HTMLInputElement).checked)"
          />全选本页未读</label
        >
        <span>已选 {{ selectedIds.length }} 条</span>
        <ElButton
          :disabled="!selectedIds.length || !!acting"
          :loading="acting === 'batch'"
          @click="readSelected"
          >标记选中已读</ElButton
        >
      </div>
    </template>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElSkeleton v-if="busy" :rows="6" animated class="state-card" />
    <template v-else-if="tab === 'todos'">
      <SegmentedControl
        :model-value="todoStatus"
        @update:model-value="changeTodoStatus"
        label="待办状态"
        class="list-filter"
        :options="[
          { value: 'OPEN', label: '待处理' },
          { value: 'DONE', label: '已完成' },
          { value: 'CANCELLED', label: '已取消' },
        ]"
      />
      <div v-if="!todos.length" class="state-card empty-card">
        <ElEmpty
          :description="
            todoStatus === 'OPEN'
              ? '暂无待处理事项'
              : todoStatus === 'DONE'
                ? '暂无已完成事项'
                : '暂无已取消事项'
          "
        />
      </div>
      <div v-else class="inbox-list inbox-rows" role="list" aria-label="资料待办列表">
        <article v-for="item in todos" :key="item.id" class="inbox-item inbox-row" role="listitem">
          <div class="inbox-row-type">
            <StatusBadge kind="todo-status" :value="item.status" /><span>{{ todoLabel(item.kind) }}</span>
          </div>
          <div class="inbox-row-subject">
            <RouterLink :to="target(item)">{{ item.documentTitle }}</RouterLink>
            <p>{{ item.projectKey }} · {{ item.versionLabel }}</p>
          </div>
          <time class="inbox-row-time" :datetime="item.createdAt">{{
            new Date(item.createdAt).toLocaleString('zh-CN')
          }}</time>
          <div class="inbox-actions">
            <RouterLink :to="target(item)"><ElButton text size="small">查看资料</ElButton></RouterLink
            ><ElButton
              v-if="item.status === 'OPEN'"
              type="primary"
              plain
              size="small"
              :loading="acting === item.id"
              @click="done(item.id)"
              >{{ item.kind === 'VERSION_CONFIRM' ? '确认已阅读此版本' : '标记已处理' }}</ElButton
            >
          </div>
        </article>
      </div>
      <ElPagination
        v-if="todoTotal > 20"
        v-model:current-page="todoPage"
        :page-size="20"
        :total="todoTotal"
        layout="prev, pager, next"
        class="pagination"
        @current-change="changePage"
      />
    </template>
    <template v-else-if="tab === 'notifications'"
      ><div v-if="!notifications.length" class="state-card empty-card">
        <ElEmpty description="暂无通知" />
      </div>
      <div v-else class="inbox-list inbox-rows" role="list" aria-label="资料通知列表">
        <article
          v-for="item in notifications"
          :key="item.id"
          class="inbox-item inbox-row with-selection"
          :class="{ 'is-unread': !item.readAt }"
          role="listitem"
        >
          <input
            type="checkbox"
            class="notice-selection"
            :aria-label="`选择通知：${item.documentTitle}`"
            :checked="selectedIds.includes(item.id)"
            :disabled="!!item.readAt || !!acting"
            @change="selectNotice(item.id, ($event.target as HTMLInputElement).checked)"
          />
          <div class="inbox-row-type">
            <StatusBadge kind="read-state" :value="item.readAt ? 'READ' : 'UNREAD'" /><span>{{
              eventLabel(item.eventType)
            }}</span>
          </div>
          <div class="inbox-row-subject">
            <RouterLink :to="target(item)">{{ item.documentTitle }}</RouterLink>
            <p>{{ item.projectKey }} · {{ item.versionLabel }}</p>
          </div>
          <time class="inbox-row-time" :datetime="item.createdAt">{{
            new Date(item.createdAt).toLocaleString('zh-CN')
          }}</time>
          <div class="inbox-actions">
            <RouterLink :to="target(item)"><ElButton text size="small">查看资料</ElButton></RouterLink
            ><ElButton
              v-if="!item.readAt"
              type="primary"
              plain
              size="small"
              :loading="acting === item.id"
              @click="read(item.id)"
              >标记已读</ElButton
            >
          </div>
        </article>
      </div>
      <ElPagination
        v-if="notificationTotal > 20"
        v-model:current-page="notificationPage"
        :page-size="20"
        :total="notificationTotal"
        layout="prev, pager, next"
        class="pagination"
        @current-change="changePage"
      />
    </template>
    <template v-else-if="tab === 'project'">
      <ElEmpty v-if="!projectNotifications.length" description="暂无加入项目通知" />
      <div v-else class="inbox-list inbox-rows" role="list" aria-label="加入项目通知列表">
        <article
          v-for="item in projectNotifications"
          :key="item.id"
          class="inbox-item inbox-row with-selection"
          :class="{ 'is-unread': !item.readAt }"
          role="listitem"
        >
          <input
            type="checkbox"
            class="notice-selection"
            :aria-label="`选择通知：${item.projectName}`"
            :checked="selectedIds.includes(item.id)"
            :disabled="!!item.readAt || !!acting"
            @change="selectNotice(item.id, ($event.target as HTMLInputElement).checked)"
          />
          <div class="inbox-row-type">
            <StatusBadge kind="read-state" :value="item.readAt ? 'READ' : 'UNREAD'" /><span>{{
              projectEventLabel(item.eventType)
            }}</span>
          </div>
          <div class="inbox-row-subject">
            <RouterLink :to="projectTarget(item)">{{ item.projectName }}</RouterLink>
            <p>{{ item.projectKey }}</p>
          </div>
          <time>{{ new Date(item.createdAt).toLocaleString('zh-CN') }}</time>
          <div class="inbox-actions">
            <RouterLink :to="projectTarget(item)"><ElButton text>查看申请</ElButton></RouterLink
            ><ElButton v-if="!item.readAt" :loading="acting === item.id" @click="readProject(item.id)"
              >标记已读</ElButton
            >
          </div>
        </article>
      </div>
      <ElPagination
        v-if="projectTotal > 20"
        v-model:current-page="notificationPage"
        :page-size="20"
        :total="projectTotal"
        layout="prev,pager,next"
        @current-change="changePage"
      />
    </template>
    <template v-else-if="tab === 'work'"
      ><div v-if="!workNotifications.length" class="state-card empty-card">
        <ElEmpty description="暂无工作项通知" />
      </div>
      <div v-else class="inbox-list inbox-rows" role="list" aria-label="工作项通知列表">
        <article
          v-for="item in workNotifications"
          :key="item.id"
          class="inbox-item inbox-row with-selection"
          :class="{ 'is-unread': !item.readAt }"
          role="listitem"
        >
          <input
            type="checkbox"
            class="notice-selection"
            :aria-label="`选择通知：${item.itemTitle}`"
            :checked="selectedIds.includes(item.id)"
            :disabled="!!item.readAt || !!acting"
            @change="selectNotice(item.id, ($event.target as HTMLInputElement).checked)"
          />
          <div class="inbox-row-type">
            <StatusBadge kind="work-type" :value="item.itemType" /><StatusBadge
              kind="read-state"
              :value="item.readAt ? 'READ' : 'UNREAD'"
              size="small"
            />
          </div>
          <div class="inbox-row-subject">
            <RouterLink
              :to="workLocation(item.projectId, item.itemId, item.workNumber, notificationReturn)"
              >{{ item.itemTitle }}</RouterLink
            >
            <p>{{ workLabel(item) }} · {{ workEventLabel(item.eventType, item.itemType) }}</p>
          </div>
          <time class="inbox-row-time" :datetime="item.createdAt">{{
            new Date(item.createdAt).toLocaleString('zh-CN')
          }}</time>
          <div class="inbox-actions">
            <RouterLink :to="workLocation(item.projectId, item.itemId, item.workNumber, notificationReturn)"
              ><ElButton text size="small">查看工作项</ElButton></RouterLink
            ><ElButton
              v-if="!item.readAt"
              type="primary"
              plain
              size="small"
              :loading="acting === item.id"
              @click="readWork(item.id)"
              >标记已读</ElButton
            >
          </div>
        </article>
      </div>
      <ElPagination
        v-if="workTotal > 20"
        v-model:current-page="workPage"
        :page-size="20"
        :total="workTotal"
        layout="prev, pager, next"
        class="pagination"
        @current-change="changePage"
    /></template>
    <template v-else
      ><div v-if="!scheduleNotifications.length" class="state-card empty-card">
        <ElEmpty description="暂无排期通知" />
      </div>
      <div v-else class="inbox-list inbox-rows" role="list" aria-label="排期通知列表">
        <article
          v-for="item in scheduleNotifications"
          :key="item.id"
          class="inbox-item inbox-row with-selection"
          :class="{ 'is-unread': !item.readAt }"
          role="listitem"
        >
          <input
            type="checkbox"
            class="notice-selection"
            :aria-label="`选择通知：${item.projectKey} 排期 v${item.versionNo}`"
            :checked="selectedIds.includes(item.id)"
            :disabled="!!item.readAt || !!acting"
            @change="selectNotice(item.id, ($event.target as HTMLInputElement).checked)"
          />
          <div class="inbox-row-type">
            <StatusBadge kind="read-state" :value="item.readAt ? 'READ' : 'UNREAD'" /><span>排期已发布</span>
          </div>
          <div class="inbox-row-subject">
            <RouterLink :to="`/projects/${item.projectId}/plan/workload`"
              >{{ item.projectKey }} · 排期 v{{ item.versionNo }}</RouterLink
            >
            <p>查看当前有权访问的团队排期</p>
          </div>
          <time class="inbox-row-time" :datetime="item.createdAt">{{
            new Date(item.createdAt).toLocaleString('zh-CN')
          }}</time>
          <div class="inbox-actions">
            <RouterLink :to="`/projects/${item.projectId}/plan/workload`"
              ><ElButton text size="small">查看排期</ElButton></RouterLink
            ><ElButton
              v-if="!item.readAt"
              type="primary"
              plain
              size="small"
              :loading="acting === item.id"
              @click="readSchedule(item.id)"
              >标记已读</ElButton
            >
          </div>
        </article>
      </div>
      <ElPagination
        v-if="scheduleTotal > 20"
        v-model:current-page="schedulePage"
        :page-size="20"
        :total="scheduleTotal"
        layout="prev, pager, next"
        class="pagination"
        @current-change="changePage"
    /></template>
  </section>
</template>

<style scoped>
.notification-filters,
.notification-batch {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin: 14px 0;
}
.notification-filters .el-select {
  width: 220px;
}
.notification-batch {
  padding: 10px 14px;
  border: 1px solid #e0e5ee;
  border-radius: 10px;
  background: #fff;
  font-size: 13px;
}
.notification-batch label {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}
.notification-batch span {
  color: #64748b;
}
.notification-batch input,
.notice-selection {
  width: 18px;
  height: 18px;
  accent-color: #3977e3;
  margin: 0;
  cursor: pointer;
}
.notice-selection:disabled {
  cursor: default;
}
.inbox-row.with-selection {
  grid-template-columns: 22px 100px minmax(180px, 1fr) 136px auto;
}
@media (max-width: 1120px) {
  .inbox-row.with-selection {
    grid-template-columns: 22px 90px minmax(150px, 1fr) auto;
  }
}
@media (max-width: 760px) {
  .notification-filters {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }
  .notification-filters .el-select {
    width: 100%;
    min-width: 0;
  }
  .inbox-row.with-selection {
    grid-template-columns: 20px 65px minmax(0, 1fr);
  }
  .inbox-row.with-selection .inbox-actions {
    grid-column: 2 / -1;
  }
}
</style>
