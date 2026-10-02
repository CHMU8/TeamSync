import type { PlanDependency, PlanGraph, PlanStatus, PlanTask } from './project-gantt-api'

const dayMs = 86400000
export const dayNumber = (value: string) => Date.parse(`${value}T00:00:00Z`) / dayMs
export const dayString = (value: number) => new Date(value * dayMs).toISOString().slice(0, 10)
export const shiftDate = (value: string, days: number) => dayString(dayNumber(value) + days)
export const localToday = () => {
  const date = new Date()
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}
export const monday = (value: string) => {
  const weekday = new Date(`${value}T00:00:00Z`).getUTCDay()
  return shiftDate(value, -((weekday + 6) % 7))
}
export const copyGraph = (graph: PlanGraph): PlanGraph => ({
  tasks: graph.tasks.map((task) => ({ ...task })),
  dependencies: graph.dependencies.map((edge) => ({ ...edge })),
})
export const taskDuration = (task: Pick<PlanTask, 'startDate' | 'endDate' | 'milestone'>) =>
  !task.startDate || !task.endDate
    ? 0
    : task.milestone
      ? 0
      : dayNumber(task.endDate) - dayNumber(task.startDate) + 1

export interface PlanRow {
  task: PlanTask
  depth: number
  summary: boolean
  startDate: string | null
  endDate: string | null
  progress: number
  duration: number
  actualStartDate: string | null
  actualEndDate: string | null
  status: PlanStatus
}
function tree(tasks: PlanTask[]) {
  const children = new Map<string | null, PlanTask[]>()
  const ids = new Set(tasks.map((task) => task.id))
  for (const task of [...tasks].sort((a, b) => a.sortOrder - b.sortOrder)) {
    const parent = task.parentId && ids.has(task.parentId) ? task.parentId : null
    const siblings = children.get(parent) || []
    siblings.push(task)
    children.set(parent, siblings)
  }
  return children
}
export function descendants(tasks: PlanTask[], id: string): Set<string> {
  const children = tree(tasks)
  const result = new Set<string>()
  const pending = [id]
  while (pending.length) {
    const current = pending.pop()!
    if (result.has(current)) continue
    result.add(current)
    pending.push(...(children.get(current) || []).map((task) => task.id))
  }
  return result
}
export function planRows(tasks: PlanTask[], collapsed = new Set<string>()): PlanRow[] {
  const children = tree(tasks)
  type Span = {
    startDate: string | null
    endDate: string | null
    actualStartDate: string | null
    actualEndDate: string | null
    states: PlanStatus[]
    weight: number
    completed: number
  }
  const spans = new Map<string, Span>()
  function span(task: PlanTask): Span {
    const cached = spans.get(task.id)
    if (cached) return cached
    const childTasks = children.get(task.id) || []
    const values = childTasks.map(span)
    const starts = values.map((value) => value.startDate).filter((value): value is string => !!value)
    const ends = values.map((value) => value.endDate).filter((value): value is string => !!value)
    const weight = Math.max(1, taskDuration(task))
    const value = childTasks.length
      ? {
          startDate: starts.sort()[0] || null,
          endDate: ends.sort().at(-1) || null,
          actualStartDate:
            values
              .map((item) => item.actualStartDate)
              .filter((date): date is string => !!date)
              .sort()[0] || null,
          actualEndDate: values.every((item) => item.actualEndDate)
            ? values
                .map((item) => item.actualEndDate!)
                .sort()
                .at(-1) || null
            : null,
          states: values.flatMap((item) => item.states),
          weight: values.reduce((sum, item) => sum + item.weight, 0),
          completed: values.reduce((sum, item) => sum + item.completed, 0),
        }
      : {
          startDate: task.startDate,
          endDate: task.endDate,
          actualStartDate: task.actualStartDate,
          actualEndDate: task.actualEndDate,
          states: [task.status],
          weight,
          completed: task.progress * weight,
        }
    spans.set(task.id, value)
    return value
  }
  const result: PlanRow[] = []
  const seen = new Set<string>()
  function visit(task: PlanTask, depth: number) {
    if (seen.has(task.id)) throw new Error('任务层级存在循环，请重新加载计划')
    seen.add(task.id)
    const value = span(task)
    const summary = !!children.get(task.id)?.length
    result.push({
      task,
      depth,
      summary,
      startDate: value.startDate,
      endDate: value.endDate,
      progress: Math.round(value.completed / value.weight),
      duration: taskDuration({ ...value, milestone: summary ? false : task.milestone }),
      actualStartDate: value.actualStartDate,
      actualEndDate: value.actualEndDate,
      status: summary
        ? value.states.every((status) => status === 'DONE')
          ? 'DONE'
          : value.states.every((status) => status === 'NOT_STARTED')
            ? 'NOT_STARTED'
            : value.states.every((status) => status === 'PAUSED')
              ? 'PAUSED'
              : 'IN_PROGRESS'
        : task.status,
    })
    if (!collapsed.has(task.id)) for (const child of children.get(task.id) || []) visit(child, depth + 1)
  }
  for (const task of children.get(null) || []) visit(task, 0)
  return result
}
export function normalizeGraph(graph: PlanGraph): PlanGraph {
  const next = copyGraph(graph)
  const rows = planRows(next.tasks)
  const indexes = new Map(rows.map((row, index) => [row.task.id, { row, index }]))
  next.tasks = next.tasks
    .map((task) => {
      const item = indexes.get(task.id)
      if (!item) return task
      return item.row.summary
        ? {
            ...task,
            sortOrder: item.index,
            startDate: null,
            endDate: null,
            progress: 0,
            actualStartDate: null,
            actualEndDate: null,
            status: 'NOT_STARTED' as PlanStatus,
          }
        : { ...task, sortOrder: item.index }
    })
    .sort((a, b) => a.sortOrder - b.sortOrder)
  return next
}

export interface TimingWindow {
  earliestStartDate: string | null
  earliestFinishDate: string | null
  latestStartDate: string | null
  latestFinishDate: string | null
}
const emptyWindow = (): TimingWindow => ({
  earliestStartDate: null,
  earliestFinishDate: null,
  latestStartDate: null,
  latestFinishDate: null,
})

// Forward and backward passes use natural days, inclusive task duration and
// finish-to-start dependencies. Only tasks returned by the current scope enter
// this graph, so a hidden task cannot contribute to another member's dates.
export function timingWindows(graph: PlanGraph, projectTargetDate: string | null): Map<string, TimingWindow> {
  const rows = planRows(graph.tasks)
  const leaves = new Map(rows.filter((row) => !row.summary).map((row) => [row.task.id, row]))
  const incoming = new Map<string, PlanDependency[]>()
  const outgoing = new Map<string, PlanDependency[]>()
  for (const edge of graph.dependencies) {
    if (!leaves.has(edge.predecessorId) || !leaves.has(edge.successorId)) continue
    incoming.set(edge.successorId, [...(incoming.get(edge.successorId) || []), edge])
    outgoing.set(edge.predecessorId, [...(outgoing.get(edge.predecessorId) || []), edge])
  }
  const remaining = new Map([...leaves.keys()].map((id) => [id, incoming.get(id)?.length || 0]))
  const pending = [...leaves.keys()].filter((id) => !remaining.get(id))
  const order: string[] = []
  for (let index = 0; index < pending.length; index++) {
    const id = pending[index]!
    order.push(id)
    for (const edge of outgoing.get(id) || []) {
      const left = (remaining.get(edge.successorId) || 0) - 1
      remaining.set(edge.successorId, left)
      if (!left) pending.push(edge.successorId)
    }
  }
  const earliest = new Map<string, { start: number; finish: number }>()
  for (const id of order) {
    const row = leaves.get(id)!
    const before = incoming.get(id) || []
    if (!row.startDate || !row.endDate || before.some((edge) => !earliest.has(edge.predecessorId))) continue
    const start = Math.max(
      dayNumber(row.startDate),
      ...before.map((edge) => earliest.get(edge.predecessorId)!.finish + edge.lagDays + 1),
    )
    earliest.set(id, { start, finish: start + Math.max(1, row.duration) - 1 })
  }
  const finish = projectTargetDate
    ? dayNumber(projectTargetDate)
    : earliest.size
      ? Math.max(...[...earliest.values()].map((dates) => dates.finish))
      : null
  const latest = new Map<string, { start: number; finish: number }>()
  if (finish !== null)
    for (const id of [...order].reverse()) {
      if (!earliest.has(id)) continue
      const after = outgoing.get(id) || []
      if (after.some((edge) => !latest.has(edge.successorId))) continue
      const end = after.length
        ? Math.min(...after.map((edge) => latest.get(edge.successorId)!.start - edge.lagDays - 1))
        : finish
      latest.set(id, { start: end - Math.max(1, leaves.get(id)!.duration) + 1, finish: end })
    }
  const result = new Map<string, TimingWindow>()
  for (const id of leaves.keys()) {
    const early = earliest.get(id),
      late = latest.get(id)
    result.set(id, {
      earliestStartDate: early ? dayString(early.start) : null,
      earliestFinishDate: early ? dayString(early.finish) : null,
      latestStartDate: late ? dayString(late.start) : null,
      latestFinishDate: late ? dayString(late.finish) : null,
    })
  }
  const children = tree(graph.tasks)
  function summary(task: PlanTask): TimingWindow {
    const cached = result.get(task.id)
    if (cached) return cached
    const values = (children.get(task.id) || []).map(summary)
    if (!values.length) {
      const empty = emptyWindow()
      result.set(task.id, empty)
      return empty
    }
    const bounds = (field: keyof TimingWindow, last: boolean) =>
      values.every((item) => item[field])
        ? last
          ? values
              .map((item) => item[field]!)
              .sort()
              .at(-1)!
          : values.map((item) => item[field]!).sort()[0]!
        : null
    const value: TimingWindow = {
      earliestStartDate: bounds('earliestStartDate', false),
      earliestFinishDate: bounds('earliestFinishDate', true),
      latestStartDate: bounds('latestStartDate', false),
      latestFinishDate: bounds('latestFinishDate', true),
    }
    result.set(task.id, value)
    return value
  }
  for (const task of graph.tasks) if (!result.has(task.id)) summary(task)
  return result
}
export function validatePlan(graph: PlanGraph, checkTitles = true): string | null {
  if (graph.tasks.length > 1000 || graph.dependencies.length > 4000)
    return '一个计划最多包含 1000 个任务和 4000 条依赖'
  const byId = new Map(graph.tasks.map((task) => [task.id, task]))
  if (byId.size !== graph.tasks.length) return '任务编号不能重复'
  const parentIds = new Set(graph.tasks.map((task) => task.parentId).filter(Boolean))
  for (const task of graph.tasks) {
    if (checkTitles && (!task.title.trim() || task.title.length > 200 || task.notes.length > 2000))
      return '请填写任务名称；名称最多 200 字，备注最多 2000 字'
    if (!Number.isInteger(task.progress) || task.progress < 0 || task.progress > 100)
      return '计划进度须为 0 至 100 的整数'
    if (
      task.priority !== null &&
      (!Number.isInteger(task.priority) || task.priority < 1 || task.priority > 3)
    )
      return '优先级须为高、中、低，或留空'
    if (!['NOT_STARTED', 'IN_PROGRESS', 'PAUSED', 'DONE'].includes(task.status)) return '请选择有效的计划状态'
    for (const date of [task.actualStartDate, task.actualEndDate]) {
      if (!date) continue
      const number = dayNumber(date)
      if (
        !Number.isFinite(number) ||
        !/^\d{4}-\d{2}-\d{2}$/.test(date) ||
        dayString(number) !== date ||
        date < '2000-01-01' ||
        date > '2099-12-31'
      )
        return '实际日期须为 2000 至 2099 年内的有效日期'
    }
    if (task.actualStartDate && task.actualEndDate && task.actualEndDate < task.actualStartDate)
      return '实际结束时间不能早于实际开始时间'
    if (
      task.milestone &&
      task.actualStartDate &&
      task.actualEndDate &&
      task.actualStartDate !== task.actualEndDate
    )
      return '里程碑的实际开始和结束须在同一天'
    if (Boolean(task.startDate) !== Boolean(task.endDate)) return '请同时填写开始日期和完成日期，或同时留空'
    if (task.startDate && task.endDate) {
      for (const value of [task.startDate, task.endDate]) {
        const number = dayNumber(value)
        if (
          !Number.isFinite(number) ||
          !/^\d{4}-\d{2}-\d{2}$/.test(value) ||
          dayString(number) !== value ||
          value < '2000-01-01' ||
          value > '2099-12-31'
        )
          return '日期须为 2000 至 2099 年内的有效日期'
      }
      if (task.endDate < task.startDate || dayNumber(task.endDate) - dayNumber(task.startDate) > 3650)
        return '完成日期不能早于开始日期，单项工期最多十年'
      if (task.milestone && task.startDate !== task.endDate) return '里程碑只占一个日期，工期为零'
    }
    const seen = new Set([task.id])
    let cursor = task
    let depth = 1
    while (cursor.parentId) {
      const parent = byId.get(cursor.parentId)
      if (!parent || seen.has(parent.id)) return '上级任务须在当前计划中，任务层级不能循环'
      if (parent.milestone) return '里程碑不能包含子任务'
      if (parent.subsystemId && parent.subsystemId !== cursor.subsystemId)
        return '子任务须与上级位于同一子系统，或归属公共区的上级'
      seen.add(parent.id)
      cursor = parent
      if (++depth > 8) return '任务层级最多支持八层'
    }
  }
  const seenEdges = new Set<string>()
  const outgoing = new Map<string, string[]>()
  for (const edge of graph.dependencies) {
    const key = `${edge.predecessorId}:${edge.successorId}`
    if (
      !byId.has(edge.predecessorId) ||
      !byId.has(edge.successorId) ||
      edge.predecessorId === edge.successorId ||
      seenEdges.has(key)
    )
      return '依赖须连接当前计划的不同任务，且不能重复'
    if (parentIds.has(edge.predecessorId) || parentIds.has(edge.successorId))
      return '请在具体子任务或里程碑之间建立依赖'
    if (!Number.isInteger(edge.lagDays) || edge.lagDays < 0 || edge.lagDays > 365)
      return '依赖间隔须为 0 至 365 天'
    seenEdges.add(key)
    outgoing.set(edge.predecessorId, [...(outgoing.get(edge.predecessorId) || []), edge.successorId])
  }
  const states = new Map<string, number>()
  function visit(id: string): boolean {
    if (states.get(id) === 1) return false
    if (states.get(id) === 2) return true
    states.set(id, 1)
    for (const successor of outgoing.get(id) || []) if (!visit(successor)) return false
    states.set(id, 2)
    return true
  }
  for (const id of byId.keys()) if (!visit(id)) return '任务依赖不能形成循环'
  return null
}
export function newPlanTask(
  id: string,
  date: string,
  parentId: string | null = null,
  subsystemId: string | null = null,
): PlanTask {
  return {
    id,
    parentId,
    subsystemId,
    sourceWorkId: null,
    ownerId: null,
    title: '新任务',
    notes: '',
    startDate: date,
    endDate: shiftDate(date, 2),
    progress: 0,
    priority: null,
    actualStartDate: null,
    actualEndDate: null,
    status: 'NOT_STARTED',
    milestone: false,
    sortOrder: 100000,
  }
}
export function setTaskDate(task: PlanTask, field: 'startDate' | 'endDate', value: string | null): void {
  if (!value) {
    task.startDate = task.endDate = null
    return
  }
  if (task.milestone) {
    task.startDate = task.endDate = value
    return
  }
  if (field === 'startDate') {
    const duration = Math.max(1, taskDuration(task))
    task.startDate = value
    task.endDate = shiftDate(value, duration - 1)
  } else {
    task.startDate = task.startDate && task.startDate <= value ? task.startDate : value
    task.endDate = value
  }
}
export function shiftTask(graph: PlanGraph, taskId: string, days: number): void {
  const ids = descendants(graph.tasks, taskId)
  for (const task of graph.tasks)
    if (ids.has(task.id) && task.startDate && task.endDate) {
      task.startDate = shiftDate(task.startDate, days)
      task.endDate = shiftDate(task.endDate, days)
    }
}
export function indentTask(graph: PlanGraph, id: string, outdent = false): string | null {
  const task = graph.tasks.find((item) => item.id === id)
  if (!task) return '请先选择任务'
  const rows = planRows(graph.tasks)
  if (outdent) {
    const parent = graph.tasks.find((item) => item.id === task.parentId)
    if (!parent) return '当前任务已位于顶层'
    task.parentId = parent.parentId
    task.sortOrder = parent.sortOrder + 0.5
  } else {
    const siblings = rows.filter((row) => row.task.parentId === task.parentId)
    const index = siblings.findIndex((row) => row.task.id === id)
    const parent = siblings[index - 1]?.task
    if (!parent) return '上方没有可作为上级的同级任务'
    if (parent.milestone) return '里程碑不能作为上级任务'
    if (graph.dependencies.some((edge) => edge.predecessorId === parent.id || edge.successorId === parent.id))
      return '请先取消上级任务的依赖关系，再添加子任务'
    task.parentId = parent.id
  }
  return validatePlan(graph, false)
}
export function reorderTask(graph: PlanGraph, id: string, direction: -1 | 1): boolean {
  const task = graph.tasks.find((item) => item.id === id)
  if (!task) return false
  const siblings = graph.tasks
    .filter((item) => item.parentId === task.parentId)
    .sort((a, b) => a.sortOrder - b.sortOrder)
  const other = siblings[siblings.findIndex((item) => item.id === id) + direction]
  if (!other) return false
  const previous = task.sortOrder
  task.sortOrder = other.sortOrder
  other.sortOrder = previous
  return true
}
export function removeTask(graph: PlanGraph, id: string): void {
  const ids = descendants(graph.tasks, id)
  graph.tasks = graph.tasks.filter((task) => !ids.has(task.id))
  graph.dependencies = graph.dependencies.filter(
    (edge) => !ids.has(edge.predecessorId) && !ids.has(edge.successorId),
  )
}
export function dependencyConflicts(tasks: PlanTask[], edges: PlanDependency[]): Set<string> {
  const byId = new Map(tasks.map((task) => [task.id, task]))
  const result = new Set<string>()
  for (const edge of edges) {
    const from = byId.get(edge.predecessorId),
      to = byId.get(edge.successorId)
    if (
      from?.endDate &&
      to?.startDate &&
      dayNumber(to.startDate) < dayNumber(from.endDate) + 1 + edge.lagDays
    )
      result.add(to.id)
  }
  return result
}
export function scheduleDependencies(graph: PlanGraph): void {
  const byId = new Map(graph.tasks.map((task) => [task.id, task]))
  const incoming = new Map<string, PlanDependency[]>()
  for (const edge of graph.dependencies)
    incoming.set(edge.successorId, [...(incoming.get(edge.successorId) || []), edge])
  const visited = new Set<string>()
  function visit(task: PlanTask) {
    if (visited.has(task.id)) return
    visited.add(task.id)
    const predecessors = incoming.get(task.id) || []
    for (const edge of predecessors) visit(byId.get(edge.predecessorId)!)
    if (!predecessors.length || predecessors.some((edge) => !byId.get(edge.predecessorId)?.endDate)) return
    const earliest = Math.max(
      ...predecessors.map((edge) => dayNumber(byId.get(edge.predecessorId)!.endDate!) + 1 + edge.lagDays),
    )
    const duration = Math.max(1, taskDuration(task))
    task.startDate = dayString(earliest)
    task.endDate = dayString(earliest + (task.milestone ? 0 : duration - 1))
  }
  for (const task of graph.tasks) visit(task)
}
