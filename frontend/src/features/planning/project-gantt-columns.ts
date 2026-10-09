export const ganttColumns = [
  { key: 'task', label: '任务', width: 200 },
  { key: 'startDate', label: '开始时间', width: 110 },
  { key: 'endDate', label: '完成时间', width: 110 },
  { key: 'duration', label: '工期', width: 58 },
  { key: 'progress', label: '计划进度', width: 82 },
  { key: 'predecessors', label: '前置任务', width: 132 },
  { key: 'successors', label: '后置任务', width: 132 },
  { key: 'priority', label: '优先级', width: 76 },
  { key: 'owner', label: '责任人', width: 110 },
  { key: 'notes', label: '备注', width: 320 },
  { key: 'actualStartDate', label: '实际开始时间', width: 120 },
  { key: 'actualEndDate', label: '实际结束时间', width: 120 },
  { key: 'status', label: '状态', width: 92 },
  { key: 'earliestStartDate', label: '最早开始时间', width: 120 },
  { key: 'earliestFinishDate', label: '最早完成时间', width: 120 },
  { key: 'latestStartDate', label: '最晚开始时间', width: 120 },
  { key: 'latestFinishDate', label: '最晚完成时间', width: 120 },
] as const

export type GanttColumnKey = (typeof ganttColumns)[number]['key']
export type GanttColumn = (typeof ganttColumns)[number]
export interface GanttColumnPreferences {
  order: GanttColumnKey[]
  visible: GanttColumnKey[]
  notesWidth: number
}

export const minGanttNotesWidth = 160
export const maxGanttNotesWidth = 1200
export const defaultGanttNotesWidth = ganttColumns.find((column) => column.key === 'notes')!.width

export function normalizeGanttNotesWidth(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value)
    ? Math.max(minGanttNotesWidth, Math.min(maxGanttNotesWidth, Math.round(value)))
    : defaultGanttNotesWidth
}

export const defaultGanttColumns: GanttColumnKey[] = ganttColumns.slice(0, 10).map((item) => item.key)
const allKeys = ganttColumns.map((item) => item.key)
const allowed = new Set<string>(allKeys)

export function normalizeGanttColumns(value: unknown): GanttColumnPreferences {
  const input = typeof value === 'object' && value !== null ? (value as Partial<GanttColumnPreferences>) : {}
  const unique = (items: unknown) =>
    Array.isArray(items)
      ? [
          ...new Set(
            items.filter((item): item is GanttColumnKey => typeof item === 'string' && allowed.has(item)),
          ),
        ]
      : []
  const savedOrder = unique(input.order)
  const order: GanttColumnKey[] = ['task', ...savedOrder.filter((key) => key !== 'task')]
  for (const key of allKeys) if (!order.includes(key)) order.push(key)
  const savedVisible = Array.isArray(input.visible) ? unique(input.visible) : defaultGanttColumns
  return {
    order,
    visible: ['task', ...savedVisible.filter((key) => key !== 'task')],
    notesWidth: normalizeGanttNotesWidth(input.notesWidth),
  }
}

export function resizeGanttNotes(value: GanttColumnPreferences, width: number): GanttColumnPreferences {
  return { ...value, notesWidth: normalizeGanttNotesWidth(width) }
}

export function toggleGanttColumn(
  value: GanttColumnPreferences,
  key: GanttColumnKey,
): GanttColumnPreferences {
  if (key === 'task') return value
  return {
    ...value,
    visible: value.visible.includes(key)
      ? value.visible.filter((item) => item !== key)
      : [...value.visible, key],
  }
}

export function moveGanttColumn(
  value: GanttColumnPreferences,
  key: GanttColumnKey,
  target: GanttColumnKey,
): GanttColumnPreferences {
  if (key === 'task' || target === 'task' || key === target) return value
  const order = value.order.filter((item) => item !== key)
  order.splice(order.indexOf(target), 0, key)
  return { ...value, order }
}

export function ganttColumnStorageKey(projectId: string, userId: string) {
  return `teamsync:gantt:columns:v1:${projectId}:${userId}`
}
