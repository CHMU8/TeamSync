<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import StatusBadge from '../../shared/StatusBadge.vue'
import { workIsOverdue } from '../../shared/status-presentation'
import type { WorkSummary } from './api'
import { transitionLabel } from './workflow'
const props = withDefaults(
  defineProps<{
    items: WorkSummary[]
    itemLink: (item: WorkSummary) => RouteLocationRaw
    showProject?: boolean
    people?: { id: string; displayName: string }[]
  }>(),
  { showProject: false, people: () => [] },
)
const ownerName = (item: WorkSummary) =>
  props.people.find((person) => person.id === item.ownerId)?.displayName ||
  (item.ownerId ? '项目成员' : '未指派')
const nextAction = (item: WorkSummary) =>
  item.blocked
    ? '查看阻塞原因'
    : item.allowedTransitions?.length
      ? transitionLabel(item.status, item.allowedTransitions[0] || '')
      : '查看详情'
</script>
<template>
  <div class="work-table" role="table" aria-label="工作项列表">
    <div class="work-table-head" role="row">
      <span role="columnheader">工作项</span
      ><span role="columnheader">{{ showProject ? '项目 / 我的责任' : '负责人 / 目标版本' }}</span
      ><span role="columnheader">状态</span><span role="columnheader">优先级</span
      ><span role="columnheader">目标日期</span><span role="columnheader">下一步</span>
    </div>
    <RouterLink
      v-for="item in items"
      :key="item.id"
      :to="itemLink(item)"
      class="work-table-row"
      :class="{ 'has-risk': item.blocked || workIsOverdue(item) }"
      role="row"
    >
      <div class="work-table-subject" role="cell">
        <StatusBadge kind="work-type" :value="item.type" />
        <div>
          <strong>{{ item.title }}</strong
          ><span class="work-table-key"
            >{{ item.itemKey }}<span v-if="item.blocked" class="inline-risk"> · 阻塞</span></span
          >
        </div>
      </div>
      <div class="work-table-context" role="cell">
        <span>{{
          showProject
            ? item.projectName || item.itemKey.slice(0, item.itemKey.lastIndexOf('-'))
            : ownerName(item)
        }}</span
        ><small>{{
          showProject ? item.responsibilityReasons?.join(' · ') : item.targetVersion || '未设目标版本'
        }}</small>
      </div>
      <div role="cell"><StatusBadge kind="work-status" :value="item.status" /></div>
      <div role="cell"><StatusBadge kind="priority" :value="item.priority" size="small" /></div>
      <div class="work-table-date" :class="{ 'is-overdue': workIsOverdue(item) }" role="cell">
        <span>{{ item.targetDate || '未设置' }}</span
        ><small v-if="workIsOverdue(item)">已逾期</small>
      </div>
      <div class="work-table-action" role="cell">
        {{ nextAction(item) }} <span aria-hidden="true">→</span>
      </div>
    </RouterLink>
  </div>
</template>
