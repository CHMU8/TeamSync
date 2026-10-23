<script setup lang="ts">
import { randomUuid } from '../../shared/uuid'
import StatusBadge from '../../shared/StatusBadge.vue'
import { statusPresentation } from '../../shared/status-presentation'
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import { projectScope, inScope } from '../../shared/project-scope'
import PlanNavigation from '../../shared/PlanNavigation.vue'
import PlanTableToolbar from './PlanTableToolbar.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import type { MenuAction } from '../../shared/icons'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElPopover,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import {
  defaultSplitRatio,
  ganttLayoutStorageKey,
  ganttSplitLayout,
  ganttTimelineRailWidth,
  normalizeSplitRatio,
} from './project-gantt-layout'

import { useAuthStore } from '../auth/store'
import { getProject, listMembers, listSubsystems } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import { listAllWork, workStatusLabel, workTypeLabel, workLocation } from '../workitems/api'
import type { WorkSummary } from '../workitems/api'
import { workPlanTaskUrl } from '../workitems/work-plan'
import { getProjectGantt, saveProjectGantt } from './project-gantt-api'
import type { PlanGraph, PlanStatus, PlanTask, ProjectGanttPlan } from './project-gantt-api'
import { planTaskTitle, planTaskOwnerId, planTaskStatus, planTargetDiffers } from './plan-source'
import {
  ganttColumns,
  ganttColumnStorageKey,
  defaultGanttNotesWidth,
  minGanttNotesWidth,
  maxGanttNotesWidth,
  moveGanttColumn,
  normalizeGanttColumns,
  resizeGanttNotes,
  toggleGanttColumn,
} from './project-gantt-columns'
import type { GanttColumnKey, GanttColumnPreferences } from './project-gantt-columns'
import {
  copyGraph,
  dayNumber,
  dayString,
  dependencyConflicts,
  descendants,
  indentTask,
  localToday,
  monday,
  newPlanTask,
  normalizeGraph,
  planRows,
  removeTask,
  reorderTask,
  scheduleDependencies,
  setTaskDate,
  shiftDate,
  shiftTask,
  timingWindows,
  validatePlan,
} from './project-gantt'
import type { PlanRow } from './project-gantt'
import { PlanSaveQueue } from './project-gantt-save'
import type { PlanSaveState } from './project-gantt-save'
import './project-gantt.css'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const pid = () => String(route.params.id)
const currentScope = computed(() => projectScope(route))
const selectedPlanId = computed(() =>
  typeof route.query.planId === 'string' ? route.query.planId : undefined,
)
const planMutating = ref(false)
const scopedWorks = computed(() =>
  works.value.filter((work) => inScope(work.subsystemId, currentScope.value)),
)
const project = ref<ProjectDetail | null>(null)
const plan = ref<ProjectGanttPlan | null>(null)
const graph = ref<PlanGraph>({ tasks: [], dependencies: [] })
const targetDifferences = computed(() =>
  graph.value.tasks.filter(
    (task) => inScope(task.subsystemId, currentScope.value) && planTargetDiffers(task),
  ),
)
const members = ref<ProjectMember[]>([]),
  subsystems = ref<Subsystem[]>([]),
  works = ref<WorkSummary[]>([])
const busy = ref(true),
  loadError = ref(''),
  editError = ref('')
const saveState = ref<PlanSaveState>({ dirty: false, saving: false, blocked: false, error: '' })
const selectedId = ref(''),
  query = ref(''),
  focusMode = ref(false),
  properties = ref(false)
const collapsed = ref(new Set<string>())
const viewport = ref<HTMLDivElement | null>(null)
const tableViewport = ref<HTMLDivElement | null>(null)
const splitViewport = ref<HTMLDivElement | null>(null)
const splitWidth = ref(1000)
const tableScrollbarWidth = ref(0)
const splitRatio = ref(defaultSplitRatio)
const timelineCollapsed = ref(false)
const splitDragging = ref<{ pointerId: number; startX: number; startWidth: number } | null>(null)
const notesResizing = ref<{
  pointerId: number
  startX: number
  startWidth: number
  startTableWidth: number
  expandPane: boolean
} | null>(null)
const zoom = ref<'day' | 'week' | 'month' | 'fit'>('day')
const zoomOptions = [
  { value: 'day', label: '日' },
  { value: 'week', label: '周' },
  { value: 'month', label: '月' },
] as const
const viewportWidth = ref(1000)
const columnPreferences = ref<GanttColumnPreferences>(normalizeGanttColumns(null))
const columnByKey = Object.fromEntries(ganttColumns.map((column) => [column.key, column])) as Record<
  GanttColumnKey,
  (typeof ganttColumns)[number]
>
const columnPicker = computed(() => columnPreferences.value.order.map((key) => columnByKey[key]))
const baseDataColumns = computed(() =>
  columnPreferences.value.order
    .filter((key) => key !== 'task' && columnPreferences.value.visible.includes(key))
    .map((key) => ({
      ...columnByKey[key],
      width: key === 'notes' ? columnPreferences.value.notesWidth : columnByKey[key].width,
    })),
)
const baseTaskWidth = 28 + columnByKey.task.width
const collapsedTableExtra = computed(() =>
  timelineCollapsed.value
    ? Math.max(
        0,
        splitWidth.value -
          ganttTimelineRailWidth -
          tableScrollbarWidth.value -
          baseTaskWidth -
          baseDataColumns.value.reduce((sum, column) => sum + column.width, 0),
      )
    : 0,
)
const visibleDataColumns = computed(() => {
  const fillKey = baseDataColumns.value.some((column) => column.key === 'notes')
    ? 'notes'
    : baseDataColumns.value.at(-1)?.key
  return baseDataColumns.value.map((column) => ({
    ...column,
    width: column.width + (column.key === fillKey ? collapsedTableExtra.value : 0),
  }))
})
const taskWidth = computed(
  () => baseTaskWidth + (baseDataColumns.value.length ? 0 : collapsedTableExtra.value),
)
const dataWidth = computed(() => visibleDataColumns.value.reduce((sum, column) => sum + column.width, 0))
const tableWidth = computed(() => taskWidth.value + dataWidth.value)
const tablePaneContentWidth = computed(() => tableWidth.value + tableScrollbarWidth.value)
const splitLayout = computed(() =>
  ganttSplitLayout(splitWidth.value, splitRatio.value, tablePaneContentWidth.value, timelineCollapsed.value),
)
const dataGridColumns = computed(() =>
  visibleDataColumns.value.map((column) => `${column.width}px`).join(' '),
)
const draggingColumn = ref<GanttColumnKey | null>(null)
const importDialog = ref(false),
  importIds = ref<string[]>([])
const exporting = ref(false)
const undoHistory = ref<PlanGraph[]>([]),
  redoHistory = ref<PlanGraph[]>([])
const today = localToday(),
  rowHeight = 40
const canEdit = computed(() =>
  Boolean(plan.value?.canEdit && !saveState.value.blocked && !planMutating.value),
)
const statusLabels: Record<PlanStatus, string> = {
  NOT_STARTED: '未开始',
  IN_PROGRESS: '进行中',
  PAUSED: '已暂停',
  DONE: '已完成',
}
const ownerName = (id: string | null) =>
  id ? members.value.find((member) => member.id === id)?.displayName || '原负责人' : '未分配'
const inputValue = (event: Event) => (event.target as HTMLInputElement).value
const inputNumber = (event: Event) => Number(inputValue(event))
let queue: PlanSaveQueue | null = null,
  saveTimer: ReturnType<typeof setTimeout> | undefined
let loadVersion = 0,
  historyKey = '',
  historyTime = 0,
  observer: ResizeObserver | undefined

function flushSave() {
  return queue?.flush()
}

interface Drag {
  id: string
  kind: 'move' | 'start' | 'end'
  clientX: number
  scrollLeft: number
  days: number
  pointerId: number
}
const dragging = ref<Drag | null>(null)
const renderedGraph = computed(() => {
  if (!dragging.value?.days) return graph.value
  const next = copyGraph(graph.value)
  applyDrag(next, dragging.value)
  return next
})
const allRows = computed(() => planRows(renderedGraph.value.tasks))
const selected = computed(() => allRows.value.find((row) => row.task.id === selectedId.value) || null)
const selectedTask = computed(() => selected.value?.task || null)
const selectedDescendants = computed(() =>
  selectedId.value ? descendants(graph.value.tasks, selectedId.value) : new Set<string>(),
)
const shownRows = computed(() => {
  const text = query.value.trim().toLocaleLowerCase()
  if (!text && currentScope.value === undefined) return planRows(renderedGraph.value.tasks, collapsed.value)
  const visible = new Set<string>()
  const byId = new Map(graph.value.tasks.map((task) => [task.id, task]))
  for (const row of allRows.value)
    if (
      inScope(row.task.subsystemId, currentScope.value) &&
      `${planTaskTitle(row.task)} ${row.task.sourceWorkOwnerName || ownerName(planTaskOwnerId(row.task))} ${row.task.sourceWorkKey || ''}`
        .toLocaleLowerCase()
        .includes(text)
    ) {
      let task: PlanTask | undefined = row.task
      while (task && !visible.has(task.id)) {
        visible.add(task.id)
        task = task.parentId ? byId.get(task.parentId) : undefined
      }
    }
  return (text ? allRows.value : planRows(renderedGraph.value.tasks, collapsed.value)).filter((row) =>
    visible.has(row.task.id),
  )
})
const timing = computed(() => timingWindows(renderedGraph.value, project.value?.project.targetDate || null))
const nameById = computed(() => new Map(graph.value.tasks.map((task) => [task.id, planTaskTitle(task)])))
const predecessors = (id: string) =>
  graph.value.dependencies
    .filter((edge) => edge.successorId === id)
    .map((edge) => nameById.value.get(edge.predecessorId) || '')
    .filter(Boolean)
const successors = (id: string) =>
  graph.value.dependencies
    .filter((edge) => edge.predecessorId === id)
    .map((edge) => nameById.value.get(edge.successorId) || '')
    .filter(Boolean)
const names = (values: string[]) => (values.length ? values.join('、') : '—')
function timingValue(id: string, key: GanttColumnKey): string | null {
  const value = timing.value.get(id)
  switch (key) {
    case 'earliestStartDate':
      return value?.earliestStartDate || null
    case 'earliestFinishDate':
      return value?.earliestFinishDate || null
    case 'latestStartDate':
      return value?.latestStartDate || null
    case 'latestFinishDate':
      return value?.latestFinishDate || null
    default:
      return null
  }
}
function readColumns(projectId: string) {
  splitRatio.value = defaultSplitRatio
  const userId = auth.user?.id
  if (!userId) {
    columnPreferences.value = normalizeGanttColumns(null)
    return
  }
  try {
    splitRatio.value = normalizeSplitRatio(
      JSON.parse(localStorage.getItem(ganttLayoutStorageKey(projectId, userId)) || 'null'),
    )
    columnPreferences.value = normalizeGanttColumns(
      JSON.parse(localStorage.getItem(ganttColumnStorageKey(projectId, userId)) || 'null'),
    )
  } catch {
    columnPreferences.value = normalizeGanttColumns(null)
  }
}
async function applyColumns(value: GanttColumnPreferences) {
  columnPreferences.value = value
  if (auth.user?.id)
    try {
      localStorage.setItem(ganttColumnStorageKey(pid(), auth.user.id), JSON.stringify(value))
    } catch {
      /* The selection still works for this page if browser storage is unavailable. */
    }
  await nextTick()
}
function syncVertical(source: 'table' | 'timeline') {
  const from = source === 'table' ? tableViewport.value : viewport.value
  const to = source === 'table' ? viewport.value : tableViewport.value
  if (from && to && Math.abs(from.scrollTop - to.scrollTop) > 1) to.scrollTop = from.scrollTop
}
function storeSplit() {
  if (!auth.user?.id) return
  try {
    localStorage.setItem(ganttLayoutStorageKey(pid(), auth.user.id), JSON.stringify(splitRatio.value))
  } catch {
    /* Current layout still works without storage. */
  }
}
function setSplitWidth(width: number) {
  if (timelineCollapsed.value) return
  const layout = splitLayout.value
  splitRatio.value = layout.available
    ? Math.max(layout.min, Math.min(layout.max, width)) / layout.available
    : defaultSplitRatio
}
function startSplit(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  ;(event.currentTarget as HTMLElement).focus()
  splitDragging.value = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startWidth: splitLayout.value.table,
  }
  ;(event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId)
}
function resetSplit() {
  splitRatio.value = defaultSplitRatio
  storeSplit()
}
async function toggleTimeline() {
  splitDragging.value = null
  timelineCollapsed.value = !timelineCollapsed.value
  await nextTick()
  attachSizeObserver()
  if (!timelineCollapsed.value) syncVertical('table')
}
function splitKeydown(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  setSplitWidth(
    event.key === 'Home'
      ? splitLayout.value.min
      : event.key === 'End'
        ? splitLayout.value.max
        : splitLayout.value.table + (event.key === 'ArrowRight' ? 24 : -24),
  )
  storeSplit()
}
function moveColumnTo(target: GanttColumnKey) {
  if (draggingColumn.value)
    void applyColumns(moveGanttColumn(columnPreferences.value, draggingColumn.value, target))
  draggingColumn.value = null
}
function startNotesResize(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  handle.focus()
  notesResizing.value = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startWidth:
      visibleDataColumns.value.find((column) => column.key === 'notes')?.width ||
      columnPreferences.value.notesWidth,
    startTableWidth: splitLayout.value.table,
    expandPane: tablePaneContentWidth.value <= splitLayout.value.table + 1,
  }
  handle.setPointerCapture?.(event.pointerId)
}
function notesResizeKeydown(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  const width =
    event.key === 'Home'
      ? minGanttNotesWidth
      : event.key === 'End'
        ? maxGanttNotesWidth
        : columnPreferences.value.notesWidth + (event.key === 'ArrowRight' ? 24 : -24)
  const previousWidth = columnPreferences.value.notesWidth
  const table = splitLayout.value.table
  const expandPane = tablePaneContentWidth.value <= table + 1
  const next = resizeGanttNotes(columnPreferences.value, width)
  void applyColumns(next)
  if (expandPane) {
    setSplitWidth(table + next.notesWidth - previousWidth)
    storeSplit()
  }
}
function moveColumnBy(key: GanttColumnKey, direction: -1 | 1) {
  const index = columnPreferences.value.order.indexOf(key),
    target = columnPreferences.value.order[index + direction]
  if (!target || target === 'task' || index < 1) return
  void applyColumns(
    direction < 0
      ? moveGanttColumn(columnPreferences.value, key, target)
      : moveGanttColumn(columnPreferences.value, target, key),
  )
}
const axis = computed(() => {
  const scheduled = graph.value.tasks.filter((task) => task.startDate && task.endDate)
  const starts = scheduled.map((task) => dayNumber(task.startDate!))
  const ends = scheduled.map((task) => dayNumber(task.endDate!))
  const start = dayNumber(monday(dayString(starts.length ? Math.min(...starts) - 5 : dayNumber(today))))
  const end = ends.length ? Math.max(...ends) + 7 : start + 41
  return {
    start,
    days: Math.max(
      zoom.value === 'month' ? 90 : zoom.value === 'week' ? 56 : zoom.value === 'fit' ? 21 : 42,
      end - start + 1,
    ),
  }
})
const dayWidth = computed(() =>
  zoom.value === 'day'
    ? 42
    : zoom.value === 'week'
      ? 18
      : zoom.value === 'month'
        ? 7
        : Math.max(4, Math.min(52, (viewportWidth.value - 18) / axis.value.days)),
)
const timelineWidth = computed(() => axis.value.days * dayWidth.value)
const dates = computed(() =>
  Array.from({ length: axis.value.days }, (_, i) => dayString(axis.value.start + i)),
)
const ticks = computed(() => {
  const groups: { key: string; title: string; days: number }[] = []
  for (const date of dates.value) {
    const key = zoom.value === 'month' ? date.slice(0, 7) : monday(date)
    const last = groups.at(-1)
    if (last?.key === key) last.days++
    else
      groups.push({
        key,
        title:
          zoom.value === 'month'
            ? `${date.slice(0, 4)} 年 ${Number(date.slice(5, 7))} 月`
            : `${Number(key.slice(5, 7))}/${Number(key.slice(8))} — ${Number(shiftDate(key, 6).slice(5, 7))}/${Number(shiftDate(key, 6).slice(8))}`,
        days: 1,
      })
  }
  return groups
})
const conflicts = computed(() => dependencyConflicts(renderedGraph.value.tasks, graph.value.dependencies))
const selectedPredecessors = computed(() =>
  graph.value.dependencies
    .filter((edge) => edge.successorId === selectedId.value)
    .map((edge) => edge.predecessorId),
)
const selectedSuccessors = computed(() =>
  graph.value.dependencies
    .filter((edge) => edge.predecessorId === selectedId.value)
    .map((edge) => edge.successorId),
)
const predecessorOptions = computed(() =>
  allRows.value.filter((row) => !row.summary && row.task.id !== selectedId.value),
)
const successorOptions = predecessorOptions
const parentOptions = computed(() =>
  allRows.value.filter((row) => !row.task.milestone && !selectedDescendants.value.has(row.task.id)),
)
const saveLabel = computed(() =>
  saveState.value.saving
    ? '正在保存…'
    : saveState.value.error
      ? '尚未保存'
      : saveState.value.dirty
        ? '等待保存…'
        : '已保存',
)
const weekDay = (date: string) => new Date(`${date}T00:00:00Z`).getUTCDay()
const barLeft = (row: PlanRow) =>
  row.startDate
    ? (dayNumber(row.startDate) - axis.value.start) * dayWidth.value +
      (row.task.milestone ? dayWidth.value / 2 - 7 : 3)
    : 0
const barWidth = (row: PlanRow) => (row.task.milestone ? 14 : Math.max(6, row.duration * dayWidth.value - 6))
const dependencyPaths = computed(() => {
  const positions = new Map(shownRows.value.map((row, index) => [row.task.id, { row, index }]))
  return graph.value.dependencies.flatMap((edge) => {
    const from = positions.get(edge.predecessorId),
      to = positions.get(edge.successorId)
    if (!from?.row.endDate || !to?.row.startDate) return []
    const x1 = barLeft(from.row) + barWidth(from.row) + 2,
      x2 = barLeft(to.row) - 2
    const y1 = from.index * rowHeight + 20,
      y2 = to.index * rowHeight + 20
    const turn = x1 + 12,
      middle = y1 + (y2 > y1 ? 20 : -20)
    return [
      {
        key: `${edge.predecessorId}-${edge.successorId}`,
        conflict: conflicts.value.has(edge.successorId),
        path: `M ${x1} ${y1} H ${turn} V ${middle} H ${x2 - 10} V ${y2} H ${x2}`,
      },
    ]
  })
})

async function load() {
  const ticket = ++loadVersion,
    projectId = pid()
  clearTimeout(saveTimer)
  queue?.dispose()
  queue = null
  busy.value = true
  loadError.value = ''
  editError.value = ''
  readColumns(projectId)
  try {
    const [detail, data, people, scopes, items] = await Promise.all([
      getProject(projectId),
      getProjectGantt(projectId, selectedPlanId.value),
      listMembers(projectId),
      listSubsystems(projectId),
      listAllWork(projectId),
    ])
    if (ticket !== loadVersion) return
    const validation = validatePlan(data)
    if (validation) throw new Error(validation)
    project.value = detail
    plan.value = data
    graph.value = copyGraph(data)
    members.value = people
    subsystems.value = scopes
    works.value = items
    selectedId.value = data.tasks[0]?.id || ''
    collapsed.value = new Set()
    undoHistory.value = []
    redoHistory.value = []
    saveState.value = { dirty: false, saving: false, blocked: false, error: '' }
    queue = new PlanSaveQueue(
      data,
      (input) => saveProjectGantt(projectId, input),
      (saved) => {
        if (ticket === loadVersion) {
          plan.value = saved
          graph.value = copyGraph(saved)
        }
      },
      (state) => {
        if (ticket === loadVersion) saveState.value = state
      },
    )
    busy.value = false
    await nextTick()
    attachSizeObserver()
    if (tableViewport.value) tableViewport.value.scrollLeft = 0
    await showTimeline()
    await focusTaskFromRoute()
  } catch (cause) {
    if (ticket === loadVersion) {
      loadError.value = errorMessage(cause)
      plan.value = null
    }
  } finally {
    if (ticket === loadVersion) busy.value = false
  }
}
function attachSizeObserver() {
  observer?.disconnect()
  const measure = () => {
    splitWidth.value = splitViewport.value?.clientWidth || 1000
    viewportWidth.value = viewport.value?.clientWidth || 500
    if (tableViewport.value)
      tableScrollbarWidth.value = Math.max(
        0,
        tableViewport.value.offsetWidth - tableViewport.value.clientWidth,
      )
  }
  measure()
  if (viewport.value) {
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(measure)
      observer.observe(viewport.value)
      if (tableViewport.value) observer.observe(tableViewport.value)
      if (splitViewport.value) observer.observe(splitViewport.value)
    }
  }
}
function queueSave() {
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    void queue?.flush()
  }, 650)
}
function commit(mutator: (next: PlanGraph) => void, key = '') {
  if (!canEdit.value) return
  const next = copyGraph(graph.value)
  try {
    mutator(next)
  } catch (cause) {
    editError.value = errorMessage(cause)
    return
  }
  const validation = validatePlan(next, false)
  if (validation) {
    editError.value = validation
    return
  }
  const normalized = normalizeGraph(next)
  if (JSON.stringify(normalized) === JSON.stringify(graph.value)) return
  if (!key || key !== historyKey || Date.now() - historyTime > 1600) {
    undoHistory.value.push(copyGraph(graph.value))
    if (undoHistory.value.length > 50) undoHistory.value.shift()
  }
  historyKey = key
  historyTime = Date.now()
  redoHistory.value = []
  graph.value = normalized
  editError.value = ''
  queue?.update(normalized)
  queueSave()
}
function updateTask(id: string, patch: Partial<PlanTask>, key = '') {
  commit((next) => {
    const task = next.tasks.find((row) => row.id === id)
    if (task) Object.assign(task, patch)
  }, key)
}
function changeDate(id: string, field: 'startDate' | 'endDate', value: string) {
  commit((next) => {
    const task = next.tasks.find((row) => row.id === id)
    if (task) setTaskDate(task, field, value || null)
  })
}
function changeActualDate(id: string, field: 'actualStartDate' | 'actualEndDate', value: string) {
  commit((next) => {
    const task = next.tasks.find((row) => row.id === id)
    if (!task) return
    task[field] = value || null
    if (task.milestone && task.actualStartDate && task.actualEndDate) {
      task.actualStartDate = task.actualEndDate = value || null
    }
  })
}
function changeDuration(id: string, days: number) {
  commit((next) => {
    const task = next.tasks.find((row) => row.id === id)
    if (task && !task.milestone && Number.isInteger(days) && days >= 1) {
      task.startDate ||= today
      task.endDate = shiftDate(task.startDate, days - 1)
    }
  })
}
function select(id: string, open = false) {
  const changed = selectedId.value !== id
  selectedId.value = id
  if (open) {
    properties.value = true
    if (changed)
      void nextTick(() => {
        const body = document.querySelector<HTMLElement>('.gantt-properties-body')
        if (body) body.scrollTop = 0
      })
  }
}
async function focusTaskFromRoute() {
  const id = route.query.taskId
  if (typeof id !== 'string' || !id || busy.value) return
  const task = graph.value.tasks.find(
    (item) => item.id === id && inScope(item.subsystemId, currentScope.value),
  )
  if (!task) {
    editError.value = '关联计划任务已移除或当前不可访问，请重新查看工作项的关联计划。'
    return
  }
  query.value = ''
  const expanded = new Set(collapsed.value)
  let parent = task.parentId
  while (parent) {
    expanded.delete(parent)
    parent = graph.value.tasks.find((item) => item.id === parent)?.parentId || null
  }
  collapsed.value = expanded
  select(id, true)
  await nextTick()
  const index = shownRows.value.findIndex((row) => row.task.id === id)
  if (index >= 0) {
    if (tableViewport.value) tableViewport.value.scrollTop = index * rowHeight
    if (viewport.value) {
      viewport.value.scrollTop = index * rowHeight
      const row = shownRows.value[index]!
      if (row.startDate)
        viewport.value.scrollLeft = Math.max(0, barLeft(row) - viewport.value.clientWidth / 3)
    }
  }
}
async function openProperty(id: string, field: 'owner' | 'notes' | 'predecessors' | 'successors') {
  select(id, true)
  await nextTick()
  const label = {
    owner: selectedTask.value?.sourceWorkId ? '来源业务负责人' : '计划负责人',
    notes: '计划任务备注',
    predecessors: '前置任务',
    successors: '后置任务',
  }[field]
  const body = document.querySelector<HTMLElement>('.gantt-properties-body')
  const input = [...(body?.querySelectorAll<HTMLElement>('[aria-label]') || [])].find(
    (item) => item.getAttribute('aria-label') === label,
  )
  if (body && input) {
    body.scrollTop += input.getBoundingClientRect().top - body.getBoundingClientRect().top - 50
  }
}
function toggle(id: string) {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}
async function addTask(child = false) {
  const parent = child ? selectedTask.value : null
  if (
    child &&
    (!parent ||
      parent.milestone ||
      graph.value.dependencies.some(
        (edge) => edge.predecessorId === parent.id || edge.successorId === parent.id,
      ))
  ) {
    ElMessage.warning('请选择没有依赖关系的普通任务作为上级')
    return
  }
  const id = randomUuid()
  commit((next) =>
    next.tasks.push(
      newPlanTask(id, today, parent?.id || null, parent ? parent.subsystemId : currentScope.value || null),
    ),
  )
  if (!graph.value.tasks.some((task) => task.id === id)) return
  if (parent) {
    const next = new Set(collapsed.value)
    next.delete(parent.id)
    collapsed.value = next
  }
  selectedId.value = id
  query.value = ''
  await nextTick()
  if (tableViewport.value) tableViewport.value.scrollLeft = 0
  await showToday()
  const input = tableViewport.value?.querySelector<HTMLInputElement>(`[data-task-id="${id}"] .plan-task-name`)
  input?.focus()
  input?.select()
}
function changeLevel(outdent: boolean) {
  commit((next) => {
    const message = indentTask(next, selectedId.value, outdent)
    if (message) throw new Error(message)
  })
}
function move(direction: -1 | 1) {
  commit((next) => {
    reorderTask(next, selectedId.value, direction)
  })
}
async function deleteSelected() {
  if (!selectedTask.value) return
  const id = selectedTask.value.id,
    title = selectedTask.value.title,
    count = selectedDescendants.value.size
  try {
    await ElMessageBox.confirm(
      `删除“${title}”${count > 1 ? `及其 ${count - 1} 个子任务` : ''}？可使用撤销恢复计划条目。`,
      '删除计划任务',
      { type: 'warning', confirmButtonText: '删除任务', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  commit((next) => removeTask(next, id))
  selectedId.value = graph.value.tasks[0]?.id || ''
}
function undo(redo = false) {
  if (!canEdit.value) return
  const source = redo ? redoHistory : undoHistory,
    target = redo ? undoHistory : redoHistory
  const previous = source.value.pop()
  if (!previous) return
  target.value.push(copyGraph(graph.value))
  graph.value = previous
  historyKey = ''
  editError.value = ''
  queue?.update(previous)
  queueSave()
  if (!previous.tasks.some((task) => task.id === selectedId.value))
    selectedId.value = previous.tasks[0]?.id || ''
}
function setMilestone(value: boolean) {
  if (!selectedTask.value) return
  updateTask(selectedId.value, {
    milestone: value,
    ...(value
      ? { startDate: selectedTask.value.startDate || today, endDate: selectedTask.value.startDate || today }
      : {}),
  })
}
function linkWork(id: string | null) {
  const work = works.value.find((item) => item.id === id)
  if (selectedTask.value?.sourceWorkId === id) return
  updateTask(
    selectedId.value,
    work
      ? {
          sourceWorkId: work.id,
          subsystemId: work.subsystemId,
          sourceWorkKey: work.itemKey,
          sourceWorkStatus: work.status,
          title: work.title,
          ownerId: members.value.some((member) => member.id === work.ownerId && member.enabled)
            ? work.ownerId
            : null,
          sourceWorkTitle: work.title,
          sourceWorkOwnerId: work.ownerId,
          sourceWorkOwnerName: ownerName(work.ownerId),
        }
      : {
          sourceWorkId: null,
          sourceWorkKey: null,
          sourceWorkStatus: null,
          sourceWorkTitle: null,
          sourceWorkOwnerId: null,
          sourceWorkOwnerName: null,
        },
  )
}
function setPredecessors(ids: string[]) {
  commit((next) => {
    const previous = next.dependencies.filter((edge) => edge.successorId === selectedId.value)
    next.dependencies = next.dependencies.filter((edge) => edge.successorId !== selectedId.value)
    next.dependencies.push(
      ...ids.map((id) => ({
        predecessorId: id,
        successorId: selectedId.value,
        lagDays: previous.find((edge) => edge.predecessorId === id)?.lagDays || 0,
      })),
    )
  })
}
function setSuccessors(ids: string[]) {
  commit((next) => {
    const previous = next.dependencies.filter((edge) => edge.predecessorId === selectedId.value)
    next.dependencies = next.dependencies.filter((edge) => edge.predecessorId !== selectedId.value)
    next.dependencies.push(
      ...ids.map((id) => ({
        predecessorId: selectedId.value,
        successorId: id,
        lagDays: previous.find((edge) => edge.successorId === id)?.lagDays || 0,
      })),
    )
  })
}
function setLag(id: string, value: number) {
  commit((next) => {
    const edge = next.dependencies.find(
      (row) => row.successorId === selectedId.value && row.predecessorId === id,
    )
    if (edge) edge.lagDays = value
  })
}
function setSuccessorLag(id: string, value: number) {
  commit((next) => {
    const edge = next.dependencies.find(
      (row) => row.predecessorId === selectedId.value && row.successorId === id,
    )
    if (edge) edge.lagDays = value
  })
}
function importWork() {
  const imported: string[] = []
  commit((next) => {
    for (const work of scopedWorks.value.filter((item) => importIds.value.includes(item.id))) {
      const id = randomUuid()
      imported.push(id)
      const task = newPlanTask(id, work.targetDate || today, null, work.subsystemId)
      task.title = work.title
      task.sourceWorkId = work.id
      task.sourceWorkKey = work.itemKey
      task.sourceWorkStatus = work.status
      task.sourceWorkTitle = work.title
      task.sourceWorkOwnerId = work.ownerId
      task.sourceWorkOwnerName = ownerName(work.ownerId)
      task.ownerId = members.value.some((member) => member.id === work.ownerId && member.enabled)
        ? work.ownerId
        : null
      task.progress = ['DONE', 'CLOSED'].includes(work.status) ? 100 : 0
      task.status = task.progress === 100 ? 'DONE' : 'NOT_STARTED'
      task.priority = [1, 2, 3].includes(work.priority) ? work.priority : null
      next.tasks.push(task)
    }
  })
  if (imported.some((id) => graph.value.tasks.some((task) => task.id === id))) {
    selectedId.value = imported[0] || ''
    importDialog.value = false
    importIds.value = []
  }
}
function applyDrag(next: PlanGraph, drag: Drag) {
  const task = next.tasks.find((row) => row.id === drag.id)
  if (!task) return
  if (drag.kind === 'move') shiftTask(next, task.id, drag.days)
  else if (task.startDate && task.endDate) {
    if (drag.kind === 'start')
      task.startDate = dayString(Math.min(dayNumber(task.endDate), dayNumber(task.startDate) + drag.days))
    else task.endDate = dayString(Math.max(dayNumber(task.startDate), dayNumber(task.endDate) + drag.days))
  }
}
function startDrag(event: PointerEvent, row: PlanRow, kind: Drag['kind']) {
  if (!canEdit.value || event.button !== 0) return
  event.preventDefault()
  event.stopPropagation()
  select(row.task.id)
  dragging.value = {
    id: row.task.id,
    kind,
    clientX: event.clientX,
    scrollLeft: viewport.value?.scrollLeft || 0,
    days: 0,
    pointerId: event.pointerId,
  }
  ;(event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId)
}
function pointerMove(event: PointerEvent) {
  const notes = notesResizing.value
  if (notes && notes.pointerId === event.pointerId) {
    columnPreferences.value = resizeGanttNotes(
      columnPreferences.value,
      notes.startWidth + event.clientX - notes.startX,
    )
    if (notes.expandPane)
      setSplitWidth(notes.startTableWidth + columnPreferences.value.notesWidth - notes.startWidth)
    return
  }
  const split = splitDragging.value
  if (split && split.pointerId === event.pointerId) {
    setSplitWidth(split.startWidth + event.clientX - split.startX)
    return
  }
  const drag = dragging.value
  if (!drag || event.pointerId !== drag.pointerId) return
  const days = Math.round(
    (event.clientX - drag.clientX + (viewport.value?.scrollLeft || 0) - drag.scrollLeft) / dayWidth.value,
  )
  if (drag.days !== days) dragging.value = { ...drag, days }
}
function pointerUp(event: PointerEvent) {
  if (notesResizing.value?.pointerId === event.pointerId) {
    notesResizing.value = null
    void applyColumns(columnPreferences.value)
    storeSplit()
    return
  }
  if (splitDragging.value?.pointerId === event.pointerId) {
    splitDragging.value = null
    storeSplit()
    return
  }
  const drag = dragging.value
  if (!drag || event.pointerId !== drag.pointerId) return
  dragging.value = null
  if (drag.days) {
    const oldStart = axis.value.start,
      oldScroll = viewport.value?.scrollLeft || 0
    commit((next) => applyDrag(next, drag))
    void nextTick(() => {
      if (viewport.value)
        viewport.value.scrollLeft = Math.max(0, oldScroll + (oldStart - axis.value.start) * dayWidth.value)
    })
  } else properties.value = true
}
function pointerCancel() {
  if (notesResizing.value) {
    void applyColumns(columnPreferences.value)
    storeSplit()
  }
  notesResizing.value = null
  dragging.value = null
  splitDragging.value = null
}
function setDateOnTimeline(event: MouseEvent, row: PlanRow) {
  if (!canEdit.value || row.summary) return
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const date = dayString(axis.value.start + Math.floor((event.clientX - rect.left) / dayWidth.value))
  changeDate(row.task.id, 'startDate', date)
}
async function showToday() {
  await nextTick()
  if (viewport.value)
    viewport.value.scrollLeft = Math.max(0, (dayNumber(today) - axis.value.start) * dayWidth.value - 90)
}
async function showTimeline() {
  await nextTick()
  const first = shownRows.value.find((row) => row.startDate)
  const dateOffset = first?.startDate
    ? (dayNumber(first.startDate) - axis.value.start) * dayWidth.value - 70
    : 0
  if (viewport.value) viewport.value.scrollLeft = Math.max(0, dateOffset)
}
async function changeZoom(value: typeof zoom.value) {
  const container = viewport.value,
    left = container?.scrollLeft || 0,
    width = dayWidth.value
  zoom.value = value
  await nextTick()
  if (container && container === viewport.value)
    container.scrollLeft = value === 'fit' ? 0 : Math.max(0, (left / width) * dayWidth.value)
}
async function reload() {
  if (saveState.value.saving) return
  if (saveState.value.dirty) {
    try {
      await ElMessageBox.confirm('重新加载会丢弃当前未保存的改动，使用服务端最新计划。', '重新加载计划', {
        type: 'warning',
        confirmButtonText: '重新加载',
        cancelButtonText: '继续编辑',
      })
    } catch {
      return
    }
  }
  await load()
}
async function leave() {
  if (planMutating.value) return false
  if (!saveState.value.dirty) return true
  clearTimeout(saveTimer)
  if (await queue?.flush()) return true
  try {
    await ElMessageBox.confirm('当前改动尚未保存。离开页面将丢弃这些改动，是否离开？', '计划尚未保存', {
      type: 'warning',
      confirmButtonText: '离开并丢弃',
      cancelButtonText: '继续编辑',
    })
    return true
  } catch {
    return false
  }
}
async function preparePlanAction() {
  if (busy.value || planMutating.value) return false
  if (!(await flushSave())) {
    ElMessage.warning('请先保存当前计划表的改动，再管理计划表。')
    return false
  }
  return true
}
async function selectPlan(planId: string) {
  if (planId === plan.value?.id || planMutating.value) return
  await router.push({ path: route.path, query: { ...route.query, planId, taskId: undefined } })
}
async function planTableChanged(data: ProjectGanttPlan) {
  if (data.id && data.id !== plan.value?.id) await selectPlan(data.id)
  else await load()
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (saveState.value.dirty) {
    event.preventDefault()
    event.returnValue = ''
  }
}
function keyboard(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    focusMode.value = false
    return
  }
  if ((event.target as HTMLElement).closest('input,textarea,[contenteditable=true],[role=separator]')) return
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'z') {
    event.preventDefault()
    undo(event.shiftKey)
  }
  if (event.key === 'Delete' && canEdit.value) {
    event.preventDefault()
    void deleteSelected()
  }
}
const taskActions = computed<MenuAction[]>(() => [
  { key: 'properties', label: '任务属性', icon: 'settings' },
  {
    key: 'dependencies',
    label: '设置前置依赖',
    icon: 'link',
    disabled: !canEdit.value || !!selected.value?.summary,
  },
  {
    key: 'outdent',
    label: '提升一级',
    disabled: !canEdit.value || !selected.value?.task.parentId,
    divided: true,
  },
  { key: 'indent', label: '下沉一级', disabled: !canEdit.value },
  { key: 'up', label: '上移任务', disabled: !canEdit.value },
  { key: 'down', label: '下移任务', disabled: !canEdit.value },
  { key: 'delete', label: '删除任务', icon: 'trash', danger: true, divided: true, disabled: !canEdit.value },
])
function taskAction(key: string) {
  if (!selected.value) return
  if (key === 'properties' || key === 'dependencies') properties.value = true
  if (key === 'outdent') changeLevel(true)
  if (key === 'indent') changeLevel(false)
  if (key === 'up') move(-1)
  if (key === 'down') move(1)
  if (key === 'delete') void deleteSelected()
}
function planAction(key: string) {
  if (key === 'schedule') commit(scheduleDependencies)
  if (key === 'timeline') showTimeline()
  if (key === 'fit') changeZoom('fit')
  if (key === 'focus') focusMode.value = !focusMode.value
}
async function downloadPlan(format: string) {
  if (exporting.value || !project.value || !plan.value || !['xlsx', 'xml', 'edpx'].includes(format)) return
  exporting.value = true
  try {
    if (!(await flushSave())) {
      ElMessage.warning('计划尚未保存成功，请先处理保存提示，再下载。')
      return
    }
    const context = {
      projectName: project.value.project.name,
      projectId: pid(),
      planId: plan.value.id,
      planName: plan.value.name,
      targetDate: project.value.project.targetDate,
      revision: plan.value.revision,
      graph: copyGraph(graph.value),
      members: members.value,
      subsystems: subsystems.value,
    }
    const { exportGanttExcel, exportGanttProjectXml, ganttExportFilename } =
      await import('./project-gantt-export')
    const edpx = format === 'edpx' ? (await import('./project-gantt-edpx')).exportGanttEdpx(context) : null
    const data = edpx
      ? new Uint8Array(edpx).buffer
      : format === 'xlsx'
        ? new Uint8Array(exportGanttExcel(context)).buffer
        : exportGanttProjectXml(context)
    const blob = new Blob([data], {
      type:
        format === 'xlsx'
          ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
          : format === 'edpx'
            ? 'application/octet-stream'
            : 'application/xml;charset=utf-8',
    })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = ganttExportFilename(
      `${context.projectName}-${context.planName}`,
      format as 'xlsx' | 'xml' | 'edpx',
    )
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (cause) {
    ElMessage.error(`下载失败：${errorMessage(cause)}`)
  } finally {
    exporting.value = false
  }
}
watch(() => JSON.stringify([route.params.id, selectedPlanId.value]), load, { immediate: true })
watch(currentScope, () => {
  selectedId.value = ''
  importIds.value = []
  importDialog.value = false
  properties.value = false
})
watch(
  () => [route.query.taskId, currentScope.value],
  () => {
    void focusTaskFromRoute()
  },
)
watch(focusMode, async () => {
  await nextTick()
  attachSizeObserver()
})
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
onMounted(() => {
  window.addEventListener('pointermove', pointerMove)
  window.addEventListener('pointerup', pointerUp)
  window.addEventListener('pointercancel', pointerCancel)
  window.addEventListener('beforeunload', beforeUnload)
})
onBeforeUnmount(() => {
  loadVersion++
  queue?.dispose()
  clearTimeout(saveTimer)
  observer?.disconnect()
  window.removeEventListener('pointermove', pointerMove)
  window.removeEventListener('pointerup', pointerUp)
  window.removeEventListener('pointercancel', pointerCancel)
  window.removeEventListener('beforeunload', beforeUnload)
})
</script>

<template>
  <section class="project-gantt-page" :class="{ 'gantt-focus': focusMode }" @keydown="keyboard">
    <div v-if="!focusMode" class="gantt-page-heading">
      <div>
        <RouterLink :to="`/projects/${pid()}`" class="back-link">← 返回项目</RouterLink>
        <h1>{{ project?.project.name || '项目' }} <span>任务时间线</span></h1>
        <p>安排任务日期、依赖和计划进度。</p>
      </div>
    </div>
    <ProjectNavigation v-if="!focusMode" :project-id="pid()" />
    <PlanNavigation v-if="!focusMode" :project-id="pid()" :scope-disabled="saveState.saving" />
    <ElSkeleton v-if="busy" :rows="9" animated class="state-card" />
    <div v-else-if="loadError" class="state-card">
      <ElAlert :title="loadError" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重新加载</ElButton
      >
    </div>
    <template v-else-if="plan">
      <PlanTableToolbar
        :project-id="pid()"
        :plan="plan"
        :disabled="saveState.saving || planMutating || saveState.blocked"
        :prepare="preparePlanAction"
        @select="selectPlan"
        @changed="planTableChanged"
        @busy="planMutating = $event"
      />
      <details v-if="targetDifferences.length" class="plan-target-differences section-panel">
        <summary>{{ targetDifferences.length }} 项计划结束日期与交付目标不同，点击核对</summary>
        <ul>
          <li v-for="task in targetDifferences" :key="task.id">
            <RouterLink :to="workLocation(pid(), task.sourceWorkId!, task.sourceWorkNumber, route.fullPath)"
              >{{ task.sourceWorkKey }} · {{ planTaskTitle(task) }}</RouterLink
            >
            · 计划结束 {{ task.endDate }} / 交付目标 {{ task.sourceWorkTargetDate }}
          </li>
        </ul>
      </details>
      <div v-if="saveState.error || editError" class="gantt-error">
        <ElAlert :title="editError || saveState.error" type="error" :closable="false" show-icon />
        <ElButton v-if="saveState.blocked" @click="reload">重新加载计划</ElButton>
        <ElButton v-else-if="saveState.error" :loading="saveState.saving" @click="flushSave"
          >重试保存</ElButton
        >
        <ElButton v-if="editError" text @click="editError = ''">关闭提示</ElButton>
      </div>
      <div class="gantt-editor" :class="{ 'has-properties': properties, 'is-readonly': !canEdit }">
        <div class="gantt-controls">
          <div class="gantt-toolbar" role="toolbar" aria-label="计划编辑工具">
            <div class="gantt-tool-group">
              <div class="split-action">
                <ElButton type="primary" :disabled="!canEdit" @click="addTask()"
                  ><AppIcon name="plus" />添加任务</ElButton
                >
                <ActionMenu
                  label="更多新增方式"
                  :disabled="!canEdit"
                  icon="down"
                  :actions="[
                    {
                      key: 'child',
                      label: '添加子任务',
                      icon: 'plus',
                      disabled: !selected || selected.task.milestone,
                    },
                    { key: 'link', label: '关联现有工作项', icon: 'link' },
                  ]"
                  @select="$event === 'child' ? addTask(true) : (importDialog = true)"
                />
              </div>
              <ActionMenu
                label="任务操作"
                text
                :disabled="!selected"
                :actions="taskActions"
                @select="taskAction"
              />
              <div class="gantt-history-tools">
                <ElButton
                  class="icon-button"
                  :disabled="!canEdit || !undoHistory.length"
                  aria-label="撤销"
                  title="撤销 · Ctrl/Cmd + Z"
                  @click="undo()"
                  ><AppIcon name="undo"
                /></ElButton>
                <ElButton
                  class="icon-button"
                  :disabled="!canEdit || !redoHistory.length"
                  aria-label="重做"
                  title="重做 · Ctrl/Cmd + Shift + Z"
                  @click="undo(true)"
                  ><AppIcon name="redo"
                /></ElButton>
              </div>
            </div>
            <div
              class="gantt-save-status"
              :class="{ 'save-error': saveState.error, 'save-working': saveState.dirty }"
              role="status"
              aria-live="polite"
            >
              <span class="save-dot"></span>{{ canEdit ? saveLabel : '只读计划' }}
              <span v-if="canEdit && !saveState.dirty" class="save-revision">修订 {{ plan.revision }}</span>
              <ElButton v-if="canEdit && saveState.dirty" text :loading="saveState.saving" @click="flushSave"
                >立即保存</ElButton
              >
            </div>
          </div>
          <div class="gantt-viewbar" role="toolbar" aria-label="计划视图工具">
            <ElInput
              v-model="query"
              placeholder="查找任务"
              clearable
              aria-label="查找计划任务"
              class="gantt-search"
            />
            <div class="gantt-view-controls">
              <SegmentedControl
                :model-value="zoom"
                :options="zoomOptions"
                label="时间刻度"
                @update:model-value="changeZoom"
              />
              <ElButton text @click="showToday">今天</ElButton>
              <ElPopover placement="bottom-start" trigger="click" :width="270">
                <template #reference
                  ><ElButton class="gantt-columns-trigger"
                    ><AppIcon name="settings" />显示列
                    <span class="control-count">{{ columnPreferences.visible.length }}</span></ElButton
                  ></template
                >
                <div class="gantt-column-picker" aria-label="甘特列选择">
                  <p>选择显示的列；拖动 ⋮⋮ 或用箭头调整顺序。</p>
                  <div
                    v-for="(column, index) in columnPicker"
                    :key="column.key"
                    class="gantt-column-option"
                    @dragover.prevent
                    @drop.prevent="moveColumnTo(column.key)"
                  >
                    <span
                      class="gantt-column-grip"
                      :draggable="column.key !== 'task'"
                      :title="column.key === 'task' ? '任务列固定在首位' : '拖动调整顺序'"
                      @dragstart="draggingColumn = column.key"
                      @dragend="draggingColumn = null"
                      >⋮⋮</span
                    >
                    <label>
                      <input
                        type="checkbox"
                        :checked="columnPreferences.visible.includes(column.key)"
                        :disabled="column.key === 'task'"
                        @change="applyColumns(toggleGanttColumn(columnPreferences, column.key))"
                      />{{ column.label }}
                    </label>
                    <button
                      type="button"
                      :disabled="index < 2"
                      :aria-label="`上移${column.label}`"
                      @click="moveColumnBy(column.key, -1)"
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      :disabled="index < 1 || index === columnPicker.length - 1"
                      :aria-label="`下移${column.label}`"
                      @click="moveColumnBy(column.key, 1)"
                    >
                      ↓
                    </button>
                  </div>
                </div>
              </ElPopover>
              <ActionMenu
                label="下载任务计划"
                icon="download"
                :disabled="exporting || saveState.blocked || !graph.tasks.length"
                :actions="[
                  { key: 'edpx', label: '亿图原生（.edpx）', icon: 'gantt' },
                  { key: 'xlsx', label: 'Excel（.xlsx）', icon: 'document' },
                  { key: 'xml', label: '亿图 / Project（.xml）', icon: 'gantt' },
                ]"
                @select="downloadPlan"
              >
                <template #extra>
                  <p class="gantt-download-scope">包含全部可访问任务及隐藏列。</p>
                </template>
              </ActionMenu>
              <ElButton
                class="canvas-focus-button"
                :aria-label="focusMode ? '退出专注' : '展开画布'"
                @click="focusMode = !focusMode"
                ><AppIcon name="expand" />{{ focusMode ? '退出专注' : '展开画布' }}</ElButton
              >
              <ActionMenu
                label="计划与视图设置"
                icon="more"
                :actions="[
                  { key: 'timeline', label: '定位时间轴', icon: 'gantt' },
                  { key: 'fit', label: '适合画布', icon: 'expand' },
                  {
                    key: 'schedule',
                    label: '按依赖自动排期',
                    icon: 'calendar',
                    divided: true,
                    disabled: !canEdit || !graph.dependencies.length,
                  },
                ]"
                @select="planAction"
              />
            </div>
          </div>
        </div>
        <div class="gantt-workspace">
          <div
            ref="splitViewport"
            class="gantt-split"
            :class="{
              'is-resizing': !!splitDragging,
              'is-column-resizing': !!notesResizing,
              'is-timeline-collapsed': timelineCollapsed,
            }"
            :style="{
              '--day-width': `${dayWidth}px`,
              '--task-width': `${taskWidth}px`,
              '--table-pane-width': `${splitLayout.table}px`,
              '--data-columns': dataGridColumns || 'none',
              '--week-offset': `${((7 - ((weekDay(dates[0] || today) + 6) % 7)) % 7) * dayWidth}px`,
            }"
          >
            <div
              ref="tableViewport"
              id="gantt-task-pane"
              class="gantt-viewport gantt-table-viewport"
              role="region"
              aria-label="计划任务表，可独立横向滚动"
              tabindex="0"
              :style="{ width: `${splitLayout.table}px` }"
              @scroll="syncVertical('table')"
            >
              <div class="gantt-canvas" :style="{ width: `${tableWidth}px` }">
                <div class="gantt-grid-head">
                  <div class="gantt-task-head gantt-sticky-left"><span>#</span><span>任务</span></div>
                  <div class="gantt-data-head" :style="{ width: `${dataWidth}px` }">
                    <span v-for="column in visibleDataColumns" :key="column.key">
                      {{ column.label }}
                      <span
                        v-if="column.key === 'notes'"
                        class="gantt-column-resizer"
                        role="separator"
                        aria-label="调整备注列宽"
                        aria-orientation="vertical"
                        aria-controls="gantt-task-pane"
                        :aria-valuenow="column.width"
                        :aria-valuemin="minGanttNotesWidth"
                        :aria-valuemax="maxGanttNotesWidth"
                        tabindex="0"
                        title="拖动调整备注列宽，双击恢复默认"
                        @pointerdown.stop="startNotesResize"
                        @keydown="notesResizeKeydown"
                        @dblclick.stop="
                          applyColumns(resizeGanttNotes(columnPreferences, defaultGanttNotesWidth))
                        "
                      ></span>
                    </span>
                  </div>
                </div>
                <div class="gantt-rows" :style="{ minHeight: '360px' }">
                  <div
                    v-for="(row, index) in shownRows"
                    :key="row.task.id"
                    class="gantt-grid-row"
                    :class="{ selected: selectedId === row.task.id, summary: row.summary }"
                    :data-task-id="row.task.id"
                    @click="select(row.task.id, true)"
                  >
                    <div class="gantt-task-cell gantt-sticky-left">
                      <span class="gantt-row-index">{{ index + 1 }}</span>
                      <div class="gantt-task-title" :style="{ paddingLeft: `${7 + row.depth * 15}px` }">
                        <button
                          v-if="row.summary"
                          class="gantt-tree-toggle"
                          :aria-label="`${collapsed.has(row.task.id) ? '展开' : '收起'} ${planTaskTitle(row.task)}`"
                          @click.stop="toggle(row.task.id)"
                        >
                          {{ collapsed.has(row.task.id) ? '▸' : '▾' }}</button
                        ><span v-else class="gantt-tree-spacer">{{ row.task.milestone ? '◆' : '·' }}</span>
                        <input
                          class="plan-task-name"
                          :value="planTaskTitle(row.task)"
                          :aria-label="`任务名称 ${planTaskTitle(row.task)}`"
                          :title="planTaskTitle(row.task)"
                          :readonly="!canEdit || !!row.task.sourceWorkId"
                          maxlength="200"
                          @input="
                            updateTask(row.task.id, { title: inputValue($event) }, `title-${row.task.id}`)
                          "
                          @dblclick="properties = true"
                        />
                        <span
                          v-if="row.task.sourceWorkId"
                          class="gantt-source-dot"
                          :title="`关联 ${row.task.sourceWorkKey || '工作项'} · 计划结束 ${row.endDate || '未设置'} / 交付目标 ${row.task.sourceWorkTargetDate || '未设置'}`"
                          >{{ planTargetDiffers(row.task) ? '!' : '↗' }}</span
                        >
                      </div>
                    </div>
                    <div class="gantt-data-cells" :style="{ width: `${dataWidth}px` }">
                      <template v-for="column in visibleDataColumns" :key="column.key">
                        <input
                          v-if="column.key === 'startDate' || column.key === 'endDate'"
                          type="date"
                          class="gantt-cell-date"
                          :value="(column.key === 'startDate' ? row.startDate : row.endDate) || ''"
                          :aria-label="`${column.label} ${planTaskTitle(row.task)}`"
                          :disabled="!canEdit || row.summary"
                          min="2000-01-01"
                          max="2099-12-31"
                          @change="changeDate(row.task.id, column.key, inputValue($event))"
                        />
                        <div v-else-if="column.key === 'duration'" class="gantt-duration-cell">
                          <input
                            type="number"
                            :value="row.duration"
                            :aria-label="`工期 ${planTaskTitle(row.task)}`"
                            min="1"
                            max="3651"
                            :disabled="!canEdit || row.summary || row.task.milestone"
                            @change="changeDuration(row.task.id, inputNumber($event))"
                          /><span>d</span>
                        </div>
                        <div v-else-if="column.key === 'progress'" class="gantt-progress-cell">
                          <input
                            type="number"
                            :value="row.progress"
                            :aria-label="`进度 ${planTaskTitle(row.task)}`"
                            min="0"
                            max="100"
                            :disabled="!canEdit || row.summary"
                            @change="updateTask(row.task.id, { progress: inputNumber($event) })"
                          /><span>%</span>
                        </div>
                        <button
                          v-else-if="column.key === 'predecessors' || column.key === 'successors'"
                          type="button"
                          class="gantt-cell-detail"
                          :aria-label="`编辑${column.label} ${planTaskTitle(row.task)}`"
                          :title="
                            names(
                              column.key === 'predecessors'
                                ? predecessors(row.task.id)
                                : successors(row.task.id),
                            )
                          "
                          @click.stop="openProperty(row.task.id, column.key)"
                        >
                          {{
                            names(
                              column.key === 'predecessors'
                                ? predecessors(row.task.id)
                                : successors(row.task.id),
                            )
                          }}
                        </button>
                        <select
                          v-else-if="column.key === 'priority'"
                          class="gantt-cell-select gantt-status-select"
                          :style="statusPresentation('priority', row.task.priority || '').style"
                          :aria-label="`优先级 ${planTaskTitle(row.task)}`"
                          :value="row.task.priority ?? ''"
                          :disabled="!canEdit"
                          @change="
                            updateTask(row.task.id, {
                              priority: inputValue($event) ? inputNumber($event) : null,
                            })
                          "
                        >
                          <option value="">未设置</option>
                          <option value="1">高</option>
                          <option value="2">中</option>
                          <option value="3">低</option>
                        </select>
                        <button
                          v-else-if="column.key === 'owner' || column.key === 'notes'"
                          type="button"
                          class="gantt-cell-detail"
                          :aria-label="`编辑${column.label} ${planTaskTitle(row.task)}`"
                          :title="
                            column.key === 'owner'
                              ? row.task.sourceWorkOwnerName || ownerName(planTaskOwnerId(row.task))
                              : row.task.notes
                          "
                          @click.stop="openProperty(row.task.id, column.key)"
                        >
                          {{
                            column.key === 'owner'
                              ? row.task.sourceWorkOwnerName || ownerName(planTaskOwnerId(row.task))
                              : row.task.notes || '—'
                          }}
                        </button>
                        <input
                          v-else-if="column.key === 'actualStartDate' || column.key === 'actualEndDate'"
                          type="date"
                          class="gantt-cell-date"
                          :value="
                            (column.key === 'actualStartDate' ? row.actualStartDate : row.actualEndDate) || ''
                          "
                          :aria-label="`${column.label} ${planTaskTitle(row.task)}`"
                          :disabled="!canEdit || row.summary"
                          min="2000-01-01"
                          max="2099-12-31"
                          @change="changeActualDate(row.task.id, column.key, inputValue($event))"
                        />
                        <StatusBadge
                          v-else-if="column.key === 'status' && row.task.sourceWorkId"
                          kind="work-status"
                          :value="row.task.sourceWorkStatus || ''"
                          :label="planTaskStatus(row.task)"
                          size="small"
                        />
                        <select
                          v-else-if="column.key === 'status'"
                          class="gantt-cell-select gantt-status-select"
                          :style="statusPresentation('plan-status', row.status).style"
                          :aria-label="`状态 ${planTaskTitle(row.task)}`"
                          :value="row.status"
                          :disabled="!canEdit || row.summary"
                          @change="updateTask(row.task.id, { status: inputValue($event) as PlanStatus })"
                        >
                          <option v-for="(label, value) in statusLabels" :key="value" :value="value">
                            {{ label }}
                          </option>
                        </select>
                        <span
                          v-else
                          class="gantt-cell-derived"
                          :aria-label="`${column.label} ${planTaskTitle(row.task)}`"
                          :title="`按可见任务的依赖和项目目标日期计算：${timingValue(row.task.id, column.key) || '未排期'}`"
                          >{{ timingValue(row.task.id, column.key) || '—' }}</span
                        >
                      </template>
                    </div>
                  </div>
                  <div v-if="!graph.tasks.length" class="gantt-empty">
                    <ElEmpty description="还没有计划任务"
                      ><ElButton v-if="canEdit" type="primary" @click="addTask()"
                        >创建第一个任务</ElButton
                      ></ElEmpty
                    >
                  </div>
                  <div v-else-if="!shownRows.length" class="gantt-empty">
                    <ElEmpty description="没有匹配的任务"
                      ><ElButton @click="query = ''">清空查找</ElButton></ElEmpty
                    >
                  </div>
                </div>
              </div>
            </div>
            <div
              v-show="!timelineCollapsed"
              class="gantt-splitter"
              role="separator"
              tabindex="0"
              aria-label="调整任务表与时间线宽度"
              aria-orientation="vertical"
              aria-controls="gantt-task-pane gantt-date-pane"
              :aria-valuenow="Math.round(splitLayout.table)"
              :aria-valuemin="Math.round(splitLayout.min)"
              :aria-valuemax="Math.round(splitLayout.max)"
              title="拖动调整左右宽度，双击恢复默认；也可使用方向键"
              @pointerdown="startSplit"
              @keydown="splitKeydown"
              @dblclick="resetSplit"
            >
              <span></span>
            </div>
            <div
              v-show="!timelineCollapsed"
              ref="viewport"
              id="gantt-date-pane"
              class="gantt-viewport gantt-timeline-viewport"
              role="region"
              aria-label="计划日期图，可独立横向滚动"
              tabindex="0"
              @scroll="syncVertical('timeline')"
            >
              <div class="gantt-canvas" :style="{ width: `${timelineWidth}px` }">
                <div class="gantt-grid-head">
                  <div class="gantt-time-head" :style="{ width: `${timelineWidth}px` }">
                    <div class="gantt-periods">
                      <div
                        v-for="tick in ticks"
                        :key="tick.key"
                        :style="{ width: `${tick.days * dayWidth}px` }"
                      >
                        {{ tick.title }}
                      </div>
                    </div>
                    <div class="gantt-days">
                      <div
                        v-for="(date, index) in dates"
                        :key="date"
                        :class="{ weekend: [0, 6].includes(weekDay(date)), today: date === today }"
                        :title="date"
                        :style="{ width: `${dayWidth}px` }"
                      >
                        <span v-if="dayWidth >= 14 || index % 7 === 0">{{ Number(date.slice(8)) }}</span>
                      </div>
                    </div>
                  </div>
                </div>
                <div class="gantt-rows" :style="{ minHeight: '360px' }">
                  <svg
                    v-if="shownRows.length"
                    class="gantt-links"
                    :width="timelineWidth"
                    :height="shownRows.length * rowHeight"
                    aria-hidden="true"
                  >
                    <defs>
                      <marker
                        id="gantt-arrow"
                        markerWidth="6"
                        markerHeight="6"
                        refX="5"
                        refY="3"
                        orient="auto"
                      >
                        <path d="M0,0 L6,3 L0,6" fill="#8caccb" />
                      </marker>
                      <marker
                        id="gantt-arrow-conflict"
                        markerWidth="6"
                        markerHeight="6"
                        refX="5"
                        refY="3"
                        orient="auto"
                      >
                        <path d="M0,0 L6,3 L0,6" fill="#df8172" />
                      </marker>
                    </defs>
                    <path
                      v-for="edge in dependencyPaths"
                      :key="edge.key"
                      :d="edge.path"
                      fill="none"
                      :stroke="edge.conflict ? '#df8172' : '#8caccb'"
                      stroke-width="1.5"
                      :marker-end="edge.conflict ? 'url(#gantt-arrow-conflict)' : 'url(#gantt-arrow)'"
                    />
                  </svg>
                  <div
                    v-for="row in shownRows"
                    :key="row.task.id"
                    class="gantt-grid-row"
                    :class="{ selected: selectedId === row.task.id, summary: row.summary }"
                    :data-task-id="row.task.id"
                    @click="select(row.task.id)"
                  >
                    <div
                      class="gantt-timeline-row"
                      :style="{ width: `${timelineWidth}px` }"
                      @dblclick="setDateOnTimeline($event, row)"
                    >
                      <div
                        v-if="row.startDate"
                        class="project-gantt-bar"
                        :class="{
                          'gantt-summary-bar': row.summary,
                          'gantt-milestone': row.task.milestone,
                          'has-conflict': conflicts.has(row.task.id),
                          'is-dragging': dragging?.id === row.task.id,
                        }"
                        :style="{
                          ...statusPresentation(
                            row.task.sourceWorkId ? 'work-status' : 'plan-status',
                            row.task.sourceWorkId ? row.task.sourceWorkStatus || 'TODO' : row.status,
                          ).style,
                          left: `${barLeft(row)}px`,
                          width: `${barWidth(row)}px`,
                        }"
                        role="button"
                        tabindex="0"
                        :aria-label="`时间条 ${planTaskTitle(row.task)}`"
                        :title="`${planTaskTitle(row.task)} · ${row.startDate} 至 ${row.endDate} · ${row.progress}%`"
                        @pointerdown="startDrag($event, row, 'move')"
                        @keydown.enter.stop="select(row.task.id, true)"
                      >
                        <div
                          v-if="!row.summary && !row.task.milestone"
                          class="gantt-bar-progress"
                          :style="{ width: `${row.progress}%` }"
                        ></div>
                        <span
                          v-if="!row.task.milestone && !row.summary && barWidth(row) > 95"
                          class="gantt-bar-label"
                          >{{ planTaskTitle(row.task) }}</span
                        >
                        <span
                          v-if="canEdit && !row.summary && !row.task.milestone"
                          class="gantt-resize gantt-resize-start"
                          :aria-label="`调整开始日期 ${planTaskTitle(row.task)}`"
                          @pointerdown.stop="startDrag($event, row, 'start')"
                        ></span>
                        <span
                          v-if="canEdit && !row.summary && !row.task.milestone"
                          class="gantt-resize gantt-resize-end"
                          :aria-label="`调整完成日期 ${planTaskTitle(row.task)}`"
                          @pointerdown.stop="startDrag($event, row, 'end')"
                        ></span>
                        <span
                          v-if="row.task.milestone || barWidth(row) <= 95 || row.summary"
                          class="gantt-bar-outside-label"
                          >{{ planTaskTitle(row.task) }}</span
                        >
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <div class="gantt-timeline-rail">
              <button
                type="button"
                class="gantt-timeline-toggle"
                :aria-label="timelineCollapsed ? '展开进度时间轴' : '收起进度时间轴'"
                :title="timelineCollapsed ? '展开进度时间轴' : '收起进度时间轴'"
                :aria-expanded="!timelineCollapsed"
                aria-controls="gantt-date-pane"
                @click="toggleTimeline"
              >
                <AppIcon :name="timelineCollapsed ? 'previous' : 'next'" />
              </button>
            </div>
          </div>
          <aside v-if="properties" class="gantt-properties" aria-label="任务属性面板">
            <div class="gantt-properties-head">
              <strong>任务属性</strong
              ><button aria-label="收起任务属性" @click="properties = false">×</button>
            </div>
            <div v-if="selected && selectedTask" class="gantt-properties-body">
              <div v-if="selectedTask.sourceWorkId" class="gantt-source-facts">
                <p>来源业务状态：{{ planTaskStatus(selectedTask) }}</p>
                <p>
                  计划结束：{{ selected.endDate || '未设置' }} · 交付目标：{{
                    selectedTask.sourceWorkTargetDate || '未设置'
                  }}
                </p>
                <p>
                  正式工时：{{ selectedTask.sourceScheduledHours || 0 }} 小时{{
                    selectedTask.sourceScheduleFirstDate
                      ? ` · ${selectedTask.sourceScheduleFirstDate} — ${selectedTask.sourceScheduleLastDate}`
                      : ' · 尚未正式安排'
                  }}
                </p>
                <ElAlert
                  v-if="planTargetDiffers(selectedTask)"
                  title="计划结束与业务目标日期不同，请与来源负责人核对交付安排。"
                  type="warning"
                  :closable="false"
                />
              </div>
              <ElFormItem label="名称"
                ><ElInput
                  :model-value="planTaskTitle(selectedTask)"
                  :disabled="!canEdit"
                  :readonly="!!selectedTask.sourceWorkId"
                  maxlength="200"
                  aria-label="属性任务名称"
                  @update:model-value="updateTask(selectedId, { title: $event }, `title-${selectedId}`)"
              /></ElFormItem>
              <ElFormItem label="备注" class="gantt-note-field"
                ><ElInput
                  :model-value="selectedTask.notes"
                  type="textarea"
                  :autosize="{ minRows: 7, maxRows: 15 }"
                  maxlength="2000"
                  :readonly="!canEdit"
                  aria-label="计划任务备注"
                  @update:model-value="updateTask(selectedId, { notes: $event }, `notes-${selectedId}`)"
              /></ElFormItem>
              <ElFormItem label="任务类型"
                ><ElSelect
                  :model-value="selectedTask.milestone ? 'milestone' : 'task'"
                  :disabled="!canEdit || selected.summary"
                  aria-label="计划任务类型"
                  @change="setMilestone($event === 'milestone')"
                  ><ElOption label="普通任务" value="task" /><ElOption
                    label="里程碑"
                    value="milestone" /></ElSelect
              ></ElFormItem>
              <p v-if="selected.summary" class="gantt-summary-note">
                汇总任务的日期、实际日期、状态和进度由当前可见子任务计算。拖动汇总条可整体移动下级任务。
              </p>
              <ElFormItem label="开始日期"
                ><input
                  type="date"
                  class="gantt-property-input"
                  :value="selected.startDate || ''"
                  :disabled="!canEdit || selected.summary"
                  aria-label="属性开始日期"
                  min="2000-01-01"
                  max="2099-12-31"
                  @change="changeDate(selectedId, 'startDate', inputValue($event))"
              /></ElFormItem>
              <ElFormItem label="完成日期"
                ><input
                  type="date"
                  class="gantt-property-input"
                  :value="selected.endDate || ''"
                  :disabled="!canEdit || selected.summary"
                  aria-label="属性完成日期"
                  min="2000-01-01"
                  max="2099-12-31"
                  @change="changeDate(selectedId, 'endDate', inputValue($event))"
              /></ElFormItem>
              <div class="gantt-property-pair">
                <ElFormItem label="工期（自然日）"
                  ><input
                    type="number"
                    class="gantt-property-input"
                    :value="selected.duration"
                    :disabled="!canEdit || selected.summary || selectedTask.milestone"
                    min="1"
                    max="3651"
                    aria-label="属性工期"
                    @change="changeDuration(selectedId, inputNumber($event))" /></ElFormItem
                ><ElFormItem label="计划进度（%）"
                  ><input
                    type="number"
                    class="gantt-property-input"
                    :value="selected.progress"
                    :disabled="!canEdit || selected.summary"
                    min="0"
                    max="100"
                    aria-label="属性进度"
                    @change="updateTask(selectedId, { progress: inputNumber($event) })"
                /></ElFormItem>
              </div>
              <div class="gantt-property-pair">
                <ElFormItem label="优先级">
                  <ElSelect
                    :model-value="selectedTask.priority"
                    clearable
                    :disabled="!canEdit"
                    aria-label="属性优先级"
                    placeholder="未设置"
                    @change="updateTask(selectedId, { priority: $event == null ? null : Number($event) })"
                  >
                    <ElOption label="高" :value="1" /><ElOption label="中" :value="2" /><ElOption
                      label="低"
                      :value="3"
                    />
                  </ElSelect>
                </ElFormItem>
                <ElFormItem :label="selectedTask.sourceWorkId ? '来源工作状态' : '任务状态'">
                  <ElInput
                    v-if="selectedTask.sourceWorkId"
                    :model-value="planTaskStatus(selectedTask)"
                    readonly
                    aria-label="来源工作状态"
                  />
                  <ElSelect
                    v-else
                    :model-value="selected.status"
                    :disabled="!canEdit || selected.summary"
                    aria-label="属性状态"
                    @change="updateTask(selectedId, { status: $event as PlanStatus })"
                  >
                    <ElOption
                      v-for="(label, value) in statusLabels"
                      :key="value"
                      :label="label"
                      :value="value"
                    />
                  </ElSelect>
                </ElFormItem>
              </div>
              <div class="gantt-property-pair">
                <ElFormItem label="实际开始时间"
                  ><input
                    type="date"
                    class="gantt-property-input"
                    :value="selected.actualStartDate || ''"
                    :disabled="!canEdit || selected.summary"
                    aria-label="属性实际开始时间"
                    min="2000-01-01"
                    max="2099-12-31"
                    @change="changeActualDate(selectedId, 'actualStartDate', inputValue($event))"
                /></ElFormItem>
                <ElFormItem label="实际结束时间"
                  ><input
                    type="date"
                    class="gantt-property-input"
                    :value="selected.actualEndDate || ''"
                    :disabled="!canEdit || selected.summary"
                    aria-label="属性实际结束时间"
                    min="2000-01-01"
                    max="2099-12-31"
                    @change="changeActualDate(selectedId, 'actualEndDate', inputValue($event))"
                /></ElFormItem>
              </div>
              <p class="gantt-calculation-note">实际日期由人填写；最早和最晚日期按依赖及项目目标日期计算。</p>
              <p v-if="selectedTask.sourceWorkId" class="gantt-source-note">
                名称、业务负责人和工作状态来自关联工作项；日期、计划进度和备注在计划中维护。
              </p>
              <ElFormItem :label="selectedTask.sourceWorkId ? '来源业务负责人' : '计划负责人'">
                <ElInput
                  v-if="selectedTask.sourceWorkId"
                  :model-value="selectedTask.sourceWorkOwnerName || ownerName(planTaskOwnerId(selectedTask))"
                  readonly
                  aria-label="来源业务负责人" />
                <ElSelect
                  v-else
                  :model-value="selectedTask.ownerId"
                  clearable
                  filterable
                  :disabled="!canEdit"
                  aria-label="计划负责人"
                  placeholder="未分配"
                  @change="updateTask(selectedId, { ownerId: $event || null })"
                  ><ElOption
                    v-for="member in members.filter(
                      (item) => item.enabled || item.id === selectedTask?.ownerId,
                    )"
                    :key="member.id"
                    :label="`${member.displayName}${member.enabled ? '' : '（已停用）'}`"
                    :value="member.id"
                    :disabled="!member.enabled"
                  />
                  <ElOption
                    v-if="selectedTask.ownerId && !members.some((item) => item.id === selectedTask?.ownerId)"
                    label="原负责人"
                    :value="selectedTask.ownerId"
                    disabled
                  /> </ElSelect
              ></ElFormItem>
              <ElFormItem label="上级任务"
                ><ElSelect
                  :model-value="selectedTask.parentId"
                  clearable
                  :disabled="!canEdit"
                  aria-label="计划上级任务"
                  placeholder="顶层任务"
                  @change="updateTask(selectedId, { parentId: $event || null })"
                  ><ElOption
                    v-for="row in parentOptions"
                    :key="row.task.id"
                    :label="`${'  '.repeat(row.depth)}${planTaskTitle(row.task)}`"
                    :value="row.task.id" /></ElSelect
              ></ElFormItem>
              <ElFormItem label="计划范围"
                ><ElSelect
                  :model-value="selectedTask.subsystemId || ''"
                  :disabled="!canEdit || !!selectedTask.sourceWorkId"
                  aria-label="计划所属子系统"
                  @change="updateTask(selectedId, { subsystemId: $event || null })"
                  ><ElOption label="项目公共区" value="" /><ElOption
                    v-for="scope in subsystems"
                    :key="scope.id"
                    :label="scope.name"
                    :value="scope.id" /></ElSelect
              ></ElFormItem>
              <div class="gantt-property-divider">关联与依赖</div>
              <ElFormItem label="关联工作项"
                ><ElSelect
                  :model-value="selectedTask.sourceWorkId"
                  clearable
                  filterable
                  :disabled="!canEdit"
                  placeholder="独立计划任务"
                  aria-label="属性关联工作项"
                  @change="linkWork($event || null)"
                  ><ElOption
                    v-for="work in scopedWorks"
                    :key="work.id"
                    :label="`${work.itemKey} · ${work.title}`"
                    :value="work.id" /></ElSelect
              ></ElFormItem>
              <RouterLink
                v-if="selectedTask.sourceWorkId"
                :to="
                  workLocation(
                    pid(),
                    selectedTask.sourceWorkId,
                    selectedTask.sourceWorkNumber,
                    workPlanTaskUrl(pid(), selectedTask, plan.id),
                  )
                "
                class="gantt-source-link"
                >{{ selectedTask.sourceWorkNumber ? `#${selectedTask.sourceWorkNumber} · ` : ''
                }}{{ selectedTask.sourceWorkKey || '查看工作项' }} ·
                {{ workStatusLabel(selectedTask.sourceWorkStatus || '') }} ↗</RouterLink
              >
              <ElFormItem label="前置任务（结束后开始）"
                ><ElSelect
                  :model-value="selectedPredecessors"
                  multiple
                  filterable
                  :disabled="!canEdit || selected.summary"
                  placeholder="选择前置任务"
                  aria-label="前置任务"
                  @change="setPredecessors($event)"
                  ><ElOption
                    v-for="row in predecessorOptions"
                    :key="row.task.id"
                    :label="planTaskTitle(row.task)"
                    :value="row.task.id" /></ElSelect
              ></ElFormItem>
              <div
                v-for="edge in graph.dependencies.filter((item) => item.successorId === selectedId)"
                :key="edge.predecessorId"
                class="gantt-lag-row"
              >
                <span>{{ graph.tasks.find((item) => item.id === edge.predecessorId)?.title }}</span
                ><label
                  >间隔
                  <input
                    type="number"
                    :value="edge.lagDays"
                    min="0"
                    max="365"
                    :disabled="!canEdit"
                    :aria-label="`依赖间隔 ${graph.tasks.find((item) => item.id === edge.predecessorId)?.title}`"
                    @change="setLag(edge.predecessorId, inputNumber($event))"
                  />
                  天</label
                >
              </div>
              <ElFormItem label="后置任务（结束后开始）"
                ><ElSelect
                  :model-value="selectedSuccessors"
                  multiple
                  filterable
                  :disabled="!canEdit || selected.summary"
                  placeholder="选择后置任务"
                  aria-label="后置任务"
                  @change="setSuccessors($event)"
                >
                  <ElOption
                    v-for="row in successorOptions"
                    :key="row.task.id"
                    :label="planTaskTitle(row.task)"
                    :value="row.task.id"
                  /> </ElSelect
              ></ElFormItem>
              <div
                v-for="edge in graph.dependencies.filter((item) => item.predecessorId === selectedId)"
                :key="edge.successorId"
                class="gantt-lag-row"
              >
                <span>{{ graph.tasks.find((item) => item.id === edge.successorId)?.title }}</span>
                <label
                  >间隔
                  <input
                    type="number"
                    :value="edge.lagDays"
                    min="0"
                    max="365"
                    :disabled="!canEdit"
                    :aria-label="`后置间隔 ${graph.tasks.find((item) => item.id === edge.successorId)?.title}`"
                    @change="setSuccessorLag(edge.successorId, inputNumber($event))"
                  />
                  天</label
                >
              </div>
            </div>
            <div v-else class="gantt-properties-empty">选择一个任务，编辑它的日期、负责人和依赖关系。</div>
          </aside>
        </div>
        <div class="gantt-footer">
          <div class="gantt-legend">
            <span><i class="legend-task"></i>任务</span><span><i class="legend-summary"></i>汇总</span
            ><span><i class="legend-milestone"></i>里程碑</span><span>颜色对应当前状态</span>
          </div>
          <span v-if="conflicts.size" class="gantt-conflict-note"
            >{{ conflicts.size }} 个任务早于前置任务完成，可使用“依赖排期”调整。</span
          >
          <span v-else>{{
            canEdit
              ? '点击表格直接编辑 · 拖动条块改期 · 拖动边缘调整工期'
              : '归档项目为只读；未归档项目的团队成员可编辑当前可见计划。'
          }}</span>
          <span>{{ graph.tasks.length }} 个可见任务</span>
        </div>
      </div>
    </template>
    <ElDialog v-model="importDialog" title="从工作项添加计划任务" width="min(600px, 92vw)" append-to-body>
      <p class="muted">为选中的工作项创建可独立编辑的计划条目，并保留来源链接。</p>
      <ElSelect
        v-model="importIds"
        multiple
        filterable
        placeholder="选择需求、任务或 BUG"
        aria-label="选择关联工作项"
        style="width: 100%"
      >
        <ElOption
          v-for="work in scopedWorks"
          :key="work.id"
          :value="work.id"
          :label="`${workTypeLabel(work.type)} · ${work.itemKey} · ${work.title}`"
        />
      </ElSelect>
      <template #footer
        ><ElButton @click="importDialog = false">取消</ElButton
        ><ElButton type="primary" :disabled="!importIds.length || !canEdit" @click="importWork"
          >添加到计划</ElButton
        ></template
      >
    </ElDialog>
  </section>
</template>
