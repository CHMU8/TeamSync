<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { ElButton } from 'element-plus'
import StatusBadge from '../../shared/StatusBadge.vue'
import ActionMenu from '../../shared/ActionMenu.vue'
import { workIsOverdue } from '../../shared/status-presentation'
import type { WorkTreeNode } from './api'
import { workLabel } from './api'
import { flattenWorkTree } from './work-tree'
const props = withDefaults(
  defineProps<{
    nodes: WorkTreeNode[]
    people: { id: string; displayName: string }[]
    itemLink: (item: WorkTreeNode) => RouteLocationRaw
    selectable?: boolean
    selectedIds?: string[]
    selectionDisabled?: boolean
    canCreateChildren?: boolean
  }>(),
  { selectable: false, selectedIds: () => [], selectionDisabled: false, canCreateChildren: false },
)
const emit = defineEmits<{
  'update:selectedIds': [value: string[]]
  create: [type: 'TASK' | 'BUG', parentId: string]
}>()
const collapsed = ref(new Set<string>())
watch(
  () => props.nodes,
  () => {
    collapsed.value = new Set()
  },
)
const allRows = computed(() => flattenWorkTree(props.nodes))
const rows = computed(() => flattenWorkTree(props.nodes, collapsed.value))
const eligibleIds = computed(() =>
  allRows.value.filter(({ item }) => item.matchesFilter && item.canEdit).map(({ item }) => item.id),
)
const allSelected = computed(
  () => eligibleIds.value.length > 0 && eligibleIds.value.every((id) => props.selectedIds.includes(id)),
)
const branchIds = computed(() =>
  allRows.value.filter(({ item }) => item.children.length).map(({ item }) => item.id),
)
const owner = (item: WorkTreeNode) =>
  props.people.find((p) => p.id === item.ownerId)?.displayName || (item.ownerId ? '项目成员' : '未指派')
function toggle(id: string) {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}
function select(id: string, checked: boolean) {
  emit(
    'update:selectedIds',
    checked ? [...new Set([...props.selectedIds, id])] : props.selectedIds.filter((value) => value !== id),
  )
}
</script>
<template>
  <div class="tree-view">
    <div v-if="branchIds.length" class="tree-controls">
      <ElButton text @click="collapsed = new Set()">展开全部</ElButton
      ><ElButton text @click="collapsed = new Set(branchIds)">收起全部</ElButton>
      <span>按现有父子关系展示；筛选时保留上级作层级上下文。</span>
    </div>
    <div class="work-tree" role="treegrid" aria-label="工作项层级">
      <div class="tree-head" role="row">
        <span role="columnheader">
          <input
            v-if="selectable"
            type="checkbox"
            aria-label="全选本页匹配工作项，包括收起子项"
            :checked="allSelected"
            :indeterminate="selectedIds.length > 0 && !allSelected"
            :disabled="selectionDisabled || !eligibleIds.length || eligibleIds.length > 100"
            :title="
              eligibleIds.length > 100
                ? '本页超过 100 项，请逐项选择；每批最多 100 项'
                : '包括本页收起的匹配子项'
            "
            @change="
              emit('update:selectedIds', ($event.target as HTMLInputElement).checked ? [...eligibleIds] : [])
            "
          />工作项 </span
        ><span role="columnheader">负责人 / 目标版本</span><span role="columnheader">状态</span
        ><span role="columnheader">优先级</span><span role="columnheader">目标日期</span>
      </div>
      <div
        v-for="row in rows"
        :key="row.item.id"
        class="tree-row"
        :class="{ 'is-context': !row.item.matchesFilter, 'is-selected': selectedIds.includes(row.item.id) }"
        role="row"
        :aria-level="row.depth + 1"
        :aria-expanded="row.item.children.length ? !collapsed.has(row.item.id) : undefined"
        :data-item-id="row.item.id"
      >
        <div class="tree-subject" role="gridcell" :style="{ '--tree-depth': Math.min(row.depth, 6) }">
          <input
            v-if="selectable"
            type="checkbox"
            :aria-label="`选择 ${row.item.itemKey}`"
            :checked="selectedIds.includes(row.item.id)"
            :disabled="
              selectionDisabled ||
              !row.item.matchesFilter ||
              !row.item.canEdit ||
              (!selectedIds.includes(row.item.id) && selectedIds.length >= 100)
            "
            @change="select(row.item.id, ($event.target as HTMLInputElement).checked)"
          />
          <button
            v-if="row.item.children.length"
            class="tree-toggle"
            :aria-label="`${collapsed.has(row.item.id) ? '展开' : '收起'} ${row.item.itemKey}`"
            @click="toggle(row.item.id)"
          >
            {{ collapsed.has(row.item.id) ? '▸' : '▾' }}</button
          ><span v-else class="tree-leaf" aria-hidden="true">·</span>
          <div class="tree-title">
            <RouterLink :to="itemLink(row.item)"
              ><StatusBadge kind="work-type" :value="row.item.type" size="small" />{{
                row.item.title
              }}</RouterLink
            ><small
              >{{ workLabel(row.item) }}<span v-if="!row.item.matchesFilter"> · 层级上下文</span
              ><span v-if="row.item.blocked"> · 阻塞</span></small
            >
          </div>
          <ActionMenu
            v-if="canCreateChildren && ['REQUIREMENT', 'TASK'].includes(row.item.type)"
            class="tree-actions"
            :label="`${row.item.itemKey} 的子项操作`"
            :actions="[
              { key: 'TASK', label: '拆分子任务', icon: 'plus' },
              { key: 'BUG', label: '关联 BUG', icon: 'tasks' },
            ]"
            @select="emit('create', $event as 'TASK' | 'BUG', row.item.id)"
          />
        </div>
        <div class="tree-owner" role="gridcell">
          {{ owner(row.item) }}<small>{{ row.item.targetVersion || '未设目标版本' }}</small>
        </div>
        <div class="tree-status" role="gridcell">
          <StatusBadge kind="work-status" :value="row.item.status" size="small" />
        </div>
        <div class="tree-priority" role="gridcell">
          <StatusBadge kind="priority" :value="row.item.priority" size="small" />
        </div>
        <div class="tree-date" :class="{ 'is-overdue': workIsOverdue(row.item) }" role="gridcell">
          {{ row.item.targetDate || '未设置' }}<small v-if="workIsOverdue(row.item)">已逾期</small>
        </div>
      </div>
    </div>
    <p v-if="selectable" class="field-help">批量选择包含本页匹配项，层级上下文不可选；每批最多 100 项。</p>
  </div>
</template>
<style scoped>
.tree-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin: 10px 0;
}
.tree-controls span {
  font-size: 12px;
  color: #7a8799;
}
.work-tree {
  border: 1px solid #e0e5ee;
  border-radius: 12px;
  overflow: hidden;
  background: #fff;
}
.tree-head,
.tree-row {
  display: grid;
  grid-template-columns: minmax(250px, 2.4fr) minmax(100px, 1fr) 94px 90px 100px;
  gap: 14px;
  align-items: center;
  padding: 13px 16px;
}
.tree-head {
  background: #f8fafc;
  color: #728095;
  font-size: 12px;
}
.tree-head > :first-child {
  display: flex;
  gap: 10px;
  align-items: center;
}
.tree-row {
  border-top: 1px solid #e9edf3;
  min-height: 76px;
  font-size: 12px;
}
.tree-row.is-selected {
  background: #edf4ff;
}
.tree-row.is-context {
  background: #f8fafc;
}
.tree-subject {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  min-width: 0;
  padding-left: calc(var(--tree-depth) * 16px);
}
.tree-toggle,
.tree-leaf {
  flex: 0 0 22px;
  width: 22px;
  text-align: center;
  border: 0;
  background: transparent;
  color: #697a91;
  line-height: 24px;
}
.tree-toggle {
  cursor: pointer;
  font-size: 17px;
  border-radius: 4px;
}
.tree-toggle:focus-visible {
  outline: 2px solid #3977e3;
}
.tree-title {
  flex: 1;
  min-width: 0;
}
.tree-actions {
  margin-left: auto;
  flex-shrink: 0;
}
.tree-title a {
  display: block;
  line-height: 1.7;
  font-weight: 600;
  color: #334155;
  overflow-wrap: anywhere;
}
.tree-title .status-badge {
  margin-right: 7px;
}
.tree-row small {
  display: block;
  margin-top: 4px;
  color: #8090a4;
  font-size: 10px;
}
.tree-owner {
  overflow-wrap: anywhere;
}
.tree-date.is-overdue {
  color: #a9471f;
}
.work-tree input {
  width: 17px;
  height: 17px;
  flex-shrink: 0;
  margin: 3px 0;
  accent-color: #3977e3;
}
.work-tree input:disabled {
  cursor: default;
}
@media (max-width: 1120px) {
  .tree-head,
  .tree-row {
    grid-template-columns: minmax(220px, 2fr) minmax(90px, 1fr) 84px 80px;
    gap: 10px;
  }
  .tree-priority,
  .tree-head > :nth-child(4) {
    display: none;
  }
}
@media (max-width: 760px) {
  .tree-head {
    display: none;
  }
  .tree-row {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 10px;
    padding: 14px 12px;
  }
  .tree-subject {
    grid-column: 1/-1;
  }
  .tree-owner {
    grid-column: 1;
  }
  .tree-status {
    grid-column: 2;
    grid-row: 2;
  }
  .tree-date {
    grid-column: 1/-1;
  }
  .tree-subject {
    padding-left: calc(var(--tree-depth) * 10px);
  }
}
</style>
