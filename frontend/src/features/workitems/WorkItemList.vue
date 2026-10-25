<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { computed } from 'vue'
import StatusBadge from '../../shared/StatusBadge.vue'
import { workIsOverdue } from '../../shared/status-presentation'
import type { WorkSummary } from './api'
import { workLabel } from './api'
import { transitionLabel } from './workflow'
const props = withDefaults(
  defineProps<{
    items: WorkSummary[]
    itemLink: (item: WorkSummary) => RouteLocationRaw
    showProject?: boolean
    people?: { id: string; displayName: string }[]
    selectable?: boolean
    selectedIds?: string[]
    selectionDisabled?: boolean
  }>(),
  {
    showProject: false,
    people: () => [],
    selectable: false,
    selectedIds: () => [],
    selectionDisabled: false,
  },
)
const emit = defineEmits<{ 'update:selectedIds': [value: string[]] }>()
const selectableIds = computed(() => props.items.filter((item) => item.canEdit).map((item) => item.id))
const allSelected = computed(
  () => selectableIds.value.length > 0 && selectableIds.value.every((id) => props.selectedIds.includes(id)),
)
function select(id: string, checked: boolean) {
  emit(
    'update:selectedIds',
    checked ? [...new Set([...props.selectedIds, id])] : props.selectedIds.filter((value) => value !== id),
  )
}
const ownerName = (item: WorkSummary) =>
  props.people.find((person) => person.id === item.ownerId)?.displayName ||
  (item.ownerId ? '项目成员' : '未指派')
const nextAction = (item: WorkSummary) =>
  item.responsibilityReasons?.includes('待分派')
    ? '分派负责人'
    : item.blocked
      ? '查看阻塞原因'
      : item.allowedTransitions?.length
        ? transitionLabel(item.status, item.allowedTransitions[0] || '')
        : '查看详情'
</script>
<template>
  <div class="work-table" :class="{ 'with-selection': selectable }" role="table" aria-label="工作项列表">
    <div class="work-table-head" role="row">
      <label v-if="selectable" class="work-selection" role="columnheader">
        <input
          type="checkbox"
          aria-label="全选本页可编辑工作项"
          :checked="allSelected"
          :indeterminate="selectedIds.length > 0 && !allSelected"
          :disabled="selectionDisabled || !selectableIds.length"
          @change="
            emit('update:selectedIds', ($event.target as HTMLInputElement).checked ? [...selectableIds] : [])
          "
        />
      </label>
      <span role="columnheader">工作项</span
      ><span role="columnheader">{{ showProject ? '项目 / 我的责任' : '负责人 / 目标版本' }}</span
      ><span role="columnheader">状态</span><span role="columnheader">优先级</span
      ><span role="columnheader">目标日期</span><span role="columnheader">下一步</span>
    </div>
    <div
      v-for="item in items"
      :key="item.id"
      class="work-table-entry"
      :class="{ 'is-selected': selectedIds.includes(item.id) }"
      :role="selectable ? 'row' : 'presentation'"
    >
      <label
        v-if="selectable"
        class="work-selection"
        role="cell"
        :title="item.canEdit ? '选择工作项' : '此工作项已结束或当前无编辑权限'"
      >
        <input
          type="checkbox"
          :aria-label="`选择 ${item.itemKey}`"
          :checked="selectedIds.includes(item.id)"
          :disabled="!item.canEdit || selectionDisabled"
          @change="select(item.id, ($event.target as HTMLInputElement).checked)"
        />
      </label>
      <RouterLink
        :to="itemLink(item)"
        class="work-table-row"
        :class="{ 'has-risk': item.blocked || workIsOverdue(item) }"
        :role="selectable ? 'presentation' : 'row'"
      >
        <div class="work-table-subject" role="cell">
          <StatusBadge kind="work-type" :value="item.type" />
          <div>
            <strong>{{ item.title }}</strong
            ><span class="work-table-key"
              >{{ workLabel(item) }}<span v-if="item.blocked" class="inline-risk"> · 阻塞</span></span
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
  </div>
</template>

<style scoped>
.work-table-entry,
.work-table-head {
  position: relative;
}
.work-table-entry:not(:last-child) .work-table-row {
  border-bottom: 1px solid #e9edf3;
}
.work-selection {
  position: absolute;
  left: 16px;
  top: 0;
  bottom: 0;
  display: flex;
  align-items: center;
  z-index: 1;
}
.work-selection input {
  width: 18px;
  height: 18px;
  margin: 0;
  accent-color: #3977e3;
  cursor: pointer;
}
.work-selection input:disabled {
  cursor: default;
}
.with-selection .work-table-head,
.with-selection .work-table-row {
  padding-left: 48px;
}
.work-table-entry.is-selected .work-table-row {
  background: #edf4ff;
}
@media (max-width: 760px) {
  .work-selection {
    left: 12px;
    align-items: flex-start;
    padding-top: 18px;
  }
  .with-selection .work-table-row {
    padding-left: 40px;
  }
}
</style>
