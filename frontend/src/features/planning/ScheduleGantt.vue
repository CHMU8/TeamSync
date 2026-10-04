<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import { statusPresentation } from '../../shared/status-presentation'
import { computed } from 'vue'
import { ElEmpty } from 'element-plus'
import { workUrl } from '../workitems/api'
import type { Allocation } from './api'
import { buildGanttRows } from './gantt'

const props = defineProps<{
  projectId: string
  dates: string[]
  allocations: Allocation[]
  canEdit: boolean
  memberName: (id: string) => string
}>()
const emit = defineEmits<{ select: [allocation: Allocation] }>()
const rows = computed(() => buildGanttRows(props.allocations, props.dates))
const totalHours = computed(() => rows.value.reduce((sum, row) => sum + row.totalHours, 0))
const weeks = computed(() =>
  Array.from({ length: Math.ceil(props.dates.length / 7) }, (_, index) => ({
    start: props.dates[index * 7] || '',
    end: props.dates[Math.min((index + 1) * 7 - 1, props.dates.length - 1)] || '',
  })),
)
const today = new Date().toLocaleDateString('sv-SE')
function dayOf(value: string) {
  return new Date(`${value}T12:00:00`).toLocaleDateString('zh-CN', { weekday: 'short' })
}
function shortDate(value: string) {
  const [, month, day] = value.split('-')
  return `${Number(month)}/${Number(day)}`
}
function weekend(value: string) {
  const day = new Date(`${value}T12:00:00`).getDay()
  return day === 0 || day === 6
}
</script>

<template>
  <section class="gantt-panel detail-panel section-panel" aria-label="四周工时分配图">
    <div class="section-title gantt-intro">
      <div>
        <span class="eyebrow">TIMELINE</span>
        <h2>四周工时分配图</h2>
        <p class="muted">
          每条色块表示该成员在某日安排的小时数，空白表示未分配工时。{{
            canEdit ? '点击色块可带入草案编辑。' : '点击工作项可查看详情。'
          }}
        </p>
      </div>
      <div class="gantt-stats">
        <span
          ><strong>{{ rows.length }}</strong> 条任务安排</span
        >
        <span
          ><strong>{{ totalHours }}</strong> 计划工时</span
        >
      </div>
    </div>
    <ElEmpty v-if="!rows.length" description="未来四周还没有可查看的计划投入" :image-size="90" />
    <div v-else class="gantt-scroll" role="region" aria-label="四周工时分配图，可横向滚动" tabindex="0">
      <div class="gantt-canvas">
        <div class="gantt-week-header">
          <div class="gantt-label-cell gantt-sticky">工作项与负责人</div>
          <div v-for="week in weeks" :key="week.start" class="gantt-week">
            {{ shortDate(week.start) }} — {{ shortDate(week.end) }}
          </div>
        </div>
        <div class="gantt-day-header">
          <div class="gantt-label-cell gantt-sticky">点击任务名称查看完整内容</div>
          <div
            v-for="date in dates"
            :key="date"
            class="gantt-day-label"
            :class="{ 'is-weekend': weekend(date), 'is-today': date === today }"
          >
            <strong>{{ Number(date.slice(-2)) }}</strong>
            <small>{{ dayOf(date) }}</small>
          </div>
        </div>
        <div v-for="row in rows" :key="row.key" class="gantt-row">
          <div class="gantt-label-cell gantt-sticky">
            <RouterLink :to="workUrl(projectId, row.itemId)" class="gantt-task-link">
              <StatusBadge kind="work-type" :value="row.type" size="small" /><span>{{ row.itemKey }}</span>
              <strong :title="row.title">{{ row.title }}</strong>
            </RouterLink>
            <small>{{ memberName(row.userId) }} · 合计 {{ row.totalHours }} 小时</small
            ><StatusBadge kind="work-status" :value="row.status" size="small" />
          </div>
          <div
            v-for="(date, index) in dates"
            :key="date"
            class="gantt-slot"
            :class="{ 'is-weekend': weekend(date), 'is-today': date === today }"
          >
            <button
              v-if="row.days.get(date)"
              type="button"
              class="gantt-bar"
              :style="statusPresentation('work-type', row.type).style"
              :class="{
                'is-bug': row.type === 'BUG',
                'is-start': !row.days.has(dates[index - 1] || ''),
                'is-end': !row.days.has(dates[index + 1] || ''),
              }"
              :title="`${row.itemKey} · ${memberName(row.userId)} · ${date} · ${row.days.get(date)!.hours} 小时`"
              :aria-label="`${row.itemKey} ${memberName(row.userId)} ${date} ${row.days.get(date)!.hours} 小时${canEdit ? '，点击编辑草案' : ''}`"
              @click="emit('select', row.days.get(date)!)"
            >
              {{ row.days.get(date)!.hours }}h
            </button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.gantt-panel {
  overflow: hidden;
}
.gantt-intro {
  align-items: flex-end;
  gap: 20px;
}
.gantt-intro h2 {
  margin-bottom: 5px;
}
.gantt-intro .eyebrow {
  margin-bottom: 9px;
}
.gantt-intro .muted {
  margin-bottom: 0;
}
.gantt-stats {
  display: flex;
  gap: 10px;
  flex-shrink: 0;
}
.gantt-stats span {
  padding: 9px 13px;
  border: 1px solid #e2e9f3;
  border-radius: 12px;
  color: #64748b;
  background: #f8fafc;
  font-size: 12px;
}
.gantt-stats strong {
  color: #192942;
  font-size: 15px;
}
.gantt-scroll {
  margin-top: 25px;
  overflow-x: auto;
  border: 1px solid #e7edf5;
  border-radius: 15px;
  scrollbar-color: #cbd7e6 transparent;
}
.gantt-scroll:focus-visible {
  outline: 3px solid #b7d7f7;
  outline-offset: 2px;
}
.gantt-canvas {
  min-width: max(100%, 1540px);
}
.gantt-week-header,
.gantt-day-header,
.gantt-row {
  display: grid;
  grid-template-columns: 252px repeat(28, minmax(46px, 1fr));
}
.gantt-week-header {
  min-height: 36px;
  color: #51647e;
  background: #f4f8fb;
  border-bottom: 1px solid #e7edf5;
}
.gantt-week {
  grid-column: span 7;
  padding: 10px 14px;
  border-left: 1px solid #e7edf5;
  font-size: 12px;
  font-weight: 650;
}
.gantt-day-header {
  min-height: 49px;
  background: #fbfcfe;
  border-bottom: 1px solid #e7edf5;
}
.gantt-label-cell {
  min-width: 0;
  padding: 9px 15px;
  background: #fff;
  border-right: 1px solid #e7edf5;
}
.gantt-week-header .gantt-label-cell,
.gantt-day-header .gantt-label-cell {
  display: flex;
  align-items: center;
  color: #8390a4;
  background: inherit;
  font-size: 11px;
}
.gantt-sticky {
  position: sticky;
  left: 0;
  z-index: 2;
}
.gantt-day-label {
  display: grid;
  place-content: center;
  gap: 1px;
  text-align: center;
  border-left: 1px solid #edf1f6;
  font-size: 12px;
}
.gantt-day-label small {
  font-size: 10px;
  color: #9aa7b8;
}
.gantt-day-label.is-weekend,
.gantt-slot.is-weekend {
  background: #f8fafc;
}
.gantt-day-label.is-today {
  color: #147d79;
  background: #e9f7f4;
}
.gantt-row {
  min-height: 64px;
  border-bottom: 1px solid #edf1f6;
}
.gantt-row:last-child {
  border-bottom: 0;
}
.gantt-row .gantt-label-cell {
  display: grid;
  align-content: center;
  gap: 5px;
}
.gantt-row:nth-child(even) .gantt-label-cell {
  background: #fcfdff;
}
.gantt-task-link {
  display: flex;
  gap: 7px;
  min-width: 0;
  color: #1b3551;
  font-size: 12px;
}
.gantt-task-link:hover {
  color: #177b9b;
}
.gantt-task-link span {
  flex-shrink: 0;
  color: #64829c;
  font-weight: 700;
}
.gantt-task-link .status-badge {
  color: var(--badge-color);
}
.gantt-row .status-badge {
  justify-self: start;
}
.gantt-task-link strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gantt-label-cell small {
  color: #8795a7;
  font-size: 11px;
}
.gantt-slot {
  display: flex;
  align-items: center;
  padding: 0 1px;
  border-left: 1px solid #f0f3f7;
}
.gantt-slot.is-today {
  background: #f0faf7;
}
.gantt-bar {
  width: 100%;
  min-height: 31px;
  border: 1px solid var(--badge-border);
  border-radius: 2px;
  background: var(--badge-background);
  box-shadow: 0 2px 6px rgb(45 108 180 / 15%);
  color: var(--badge-color);
  cursor: pointer;
  font-size: 11px;
  font-weight: 700;
}
.gantt-bar.is-start {
  border-radius: 8px 2px 2px 8px;
}
.gantt-bar.is-end {
  border-radius: 2px 8px 8px 2px;
}
.gantt-bar.is-start.is-end {
  border-radius: 8px;
}
.gantt-bar:hover {
  filter: brightness(1.08);
  transform: translateY(-1px);
}
.gantt-bar:focus-visible {
  outline: 3px solid #93c5fd;
  outline-offset: 2px;
}
@media (max-width: 760px) {
  .gantt-intro {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
