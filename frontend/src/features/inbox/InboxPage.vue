<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { ElAlert, ElButton, ElEmpty, ElPagination, ElSkeleton, ElTag } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { fixedVersionUrl } from '../documents/api'
import { workUrl } from '../workitems/api'
import {
  completeTodo,
  announceInboxChange,
  getInboxCounts,
  listNotifications,
  listScheduleNotifications,
  listTodos,
  listWorkNotifications,
  markNotificationRead,
  markScheduleNotificationRead,
  markWorkNotificationRead,
} from './api'
import type { InboxCounts, Notification, ScheduleNotification, Todo, WorkNotification } from './api'

const tab = ref<'notifications' | 'todos' | 'work' | 'schedule'>('todos')
const todoStatus = ref<'OPEN' | 'DONE' | 'CANCELLED'>('OPEN')
const notificationPage = ref(1)
const todoPage = ref(1)
const notifications = ref<Notification[]>([])
const workNotifications = ref<WorkNotification[]>([])
const scheduleNotifications = ref<ScheduleNotification[]>([])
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
const eventLabel = (value: string) =>
  (({ PUBLISHED: '资料更新', MENTION: '有人 @ 我', REPLY: '讨论回复' }) as Record<string, string>)[value] ||
  value
const todoLabel = (value: string) =>
  (({ VERSION_CONFIRM: '确认资料版本', MENTION: '处理 @ 提及' }) as Record<string, string>)[value] || value
const target = (item: Notification | Todo) => fixedVersionUrl(item.projectId, item.documentId, item.versionId)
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
          COMMENT: '工作项反馈',
          MENTION: '有人 @ 我',
          STATUS: '工作项状态变化',
        } as Record<string, string>
      )[value] || value
let requestId = 0
let timer: ReturnType<typeof globalThis.setInterval> | undefined
async function refresh(silent = false) {
  if (silent && (busy.value || acting.value)) return
  const current = ++requestId
  if (!silent) busy.value = true
  error.value = ''
  try {
    const [summary, notices, work, workNotices, planNotices] = await Promise.all([
      getInboxCounts(),
      listNotifications(notificationPage.value),
      listTodos(todoStatus.value, todoPage.value),
      listWorkNotifications(workPage.value),
      listScheduleNotifications(schedulePage.value),
    ])
    if (current === requestId) {
      counts.value = summary
      notifications.value = notices.items
      notificationTotal.value = notices.total
      workNotifications.value = workNotices.items
      workTotal.value = workNotices.total
      scheduleNotifications.value = planNotices.items
      scheduleTotal.value = planNotices.total
      todos.value = work.items
      todoTotal.value = work.total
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
async function read(id: string) {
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
  acting.value = id
  try {
    await completeTodo(id)
    if (todos.value.length === 1 && todoPage.value > 1) todoPage.value -= 1
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    acting.value = ''
  }
}
async function readWork(id: string) {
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
watch(todoStatus, () => {
  todoPage.value = 1
  load()
})
onMounted(() => {
  load()
  timer = globalThis.setInterval(() => refresh(true), 30_000)
})
onUnmounted(() => {
  if (timer !== undefined) globalThis.clearInterval(timer)
})
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">MY WORK</span>
        <h1>通知与待办</h1>
        <p class="muted">
          这里处理资料确认和协作消息；需要执行或验收的任务，请进入“我的工作项”。标记已读不会改变工作状态。
        </p>
      </div>
      <RouterLink to="/work-items/mine"><ElButton type="primary">我的工作项</ElButton></RouterLink>
    </div>
    <div class="inbox-tabs">
      <ElButton :type="tab === 'todos' ? 'primary' : 'default'" @click="tab = 'todos'"
        >资料待办 · {{ counts.openTodos }}</ElButton
      ><ElButton :type="tab === 'notifications' ? 'primary' : 'default'" @click="tab = 'notifications'"
        >资料通知 · {{ counts.unreadNotifications }}</ElButton
      ><ElButton :type="tab === 'work' ? 'primary' : 'default'" @click="tab = 'work'"
        >工作项通知 · {{ counts.unreadWorkNotifications }}</ElButton
      ><ElButton :type="tab === 'schedule' ? 'primary' : 'default'" @click="tab = 'schedule'"
        >排期通知 · {{ counts.unreadScheduleNotifications }}</ElButton
      >
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElSkeleton v-if="busy" :rows="6" animated class="state-card" />
    <template v-else-if="tab === 'todos'"
      ><div class="list-filter">
        <ElButton :type="todoStatus === 'OPEN' ? 'primary' : 'default'" text @click="todoStatus = 'OPEN'"
          >待处理</ElButton
        ><ElButton :type="todoStatus === 'DONE' ? 'primary' : 'default'" text @click="todoStatus = 'DONE'"
          >已完成</ElButton
        ><ElButton
          :type="todoStatus === 'CANCELLED' ? 'primary' : 'default'"
          text
          @click="todoStatus = 'CANCELLED'"
          >已取消</ElButton
        >
      </div>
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
      <div v-else class="inbox-list">
        <article v-for="item in todos" :key="item.id" class="detail-panel inbox-item">
          <div>
            <ElTag type="warning" effect="plain">{{ todoLabel(item.kind) }}</ElTag
            ><span class="inbox-time">{{ new Date(item.createdAt).toLocaleString('zh-CN') }}</span>
          </div>
          <h2>{{ item.documentTitle }}</h2>
          <p class="muted">{{ item.projectKey }} · {{ item.versionLabel }}</p>
          <div class="inbox-actions">
            <RouterLink :to="target(item)"><ElButton>查看资料</ElButton></RouterLink
            ><ElButton
              v-if="item.status === 'OPEN'"
              type="primary"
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
        @current-change="load"
      />
    </template>
    <template v-else-if="tab === 'notifications'"
      ><div v-if="!notifications.length" class="state-card empty-card">
        <ElEmpty description="暂无通知" />
      </div>
      <div v-else class="inbox-list">
        <article v-for="item in notifications" :key="item.id" class="detail-panel inbox-item">
          <div>
            <ElTag :type="item.readAt ? 'info' : 'success'" effect="plain">{{
              eventLabel(item.eventType)
            }}</ElTag
            ><span class="inbox-time">{{ new Date(item.createdAt).toLocaleString('zh-CN') }}</span>
          </div>
          <h2>{{ item.documentTitle }}</h2>
          <p class="muted">
            {{ item.projectKey }} · {{ item.versionLabel }}{{ item.readAt ? ' · 已读' : ' · 未读' }}
          </p>
          <div class="inbox-actions">
            <RouterLink :to="target(item)"><ElButton>查看资料</ElButton></RouterLink
            ><ElButton v-if="!item.readAt" type="primary" :loading="acting === item.id" @click="read(item.id)"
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
        @current-change="load"
      />
    </template>
    <template v-else-if="tab === 'work'"
      ><div v-if="!workNotifications.length" class="state-card empty-card">
        <ElEmpty description="暂无工作项通知" />
      </div>
      <div v-else class="inbox-list">
        <article v-for="item in workNotifications" :key="item.id" class="detail-panel inbox-item">
          <div>
            <ElTag :type="item.readAt ? 'info' : 'warning'" effect="plain">{{
              workEventLabel(item.eventType, item.itemType)
            }}</ElTag
            ><span class="inbox-time">{{ new Date(item.createdAt).toLocaleString('zh-CN') }}</span>
          </div>
          <h2>{{ item.itemTitle }}</h2>
          <p class="muted">
            {{ item.projectKey }} · {{ item.itemKey }}{{ item.readAt ? ' · 已读' : ' · 未读' }}
          </p>
          <div class="inbox-actions">
            <RouterLink :to="workUrl(item.projectId, item.itemId)"><ElButton>查看工作项</ElButton></RouterLink
            ><ElButton
              v-if="!item.readAt"
              type="primary"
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
        @current-change="load"
    /></template>
    <template v-else
      ><div v-if="!scheduleNotifications.length" class="state-card empty-card">
        <ElEmpty description="暂无排期通知" />
      </div>
      <div v-else class="inbox-list">
        <article v-for="item in scheduleNotifications" :key="item.id" class="detail-panel inbox-item">
          <div>
            <ElTag :type="item.readAt ? 'info' : 'warning'" effect="plain">项目排期已发布</ElTag
            ><span class="inbox-time">{{ new Date(item.createdAt).toLocaleString('zh-CN') }}</span>
          </div>
          <h2>{{ item.projectKey }} · 排期 v{{ item.versionNo }}</h2>
          <p class="muted">{{ item.readAt ? '已读' : '未读' }} · 查看当前有权访问的排期</p>
          <div class="inbox-actions">
            <RouterLink :to="`/projects/${item.projectId}/schedule`"><ElButton>查看排期</ElButton></RouterLink
            ><ElButton
              v-if="!item.readAt"
              type="primary"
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
        @current-change="load"
    /></template>
  </section>
</template>
