export const defaultSplitRatio = 0.44
export const ganttTimelineRailWidth = 32
export function normalizeSplitRatio(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value)
    ? Math.max(0.1, Math.min(0.9, value))
    : defaultSplitRatio
}
export function ganttSplitLayout(
  width: number,
  ratio: number,
  tableContentWidth = Infinity,
  timelineCollapsed = false,
) {
  const available = Math.max(0, width - ganttTimelineRailWidth - (timelineCollapsed ? 0 : 10))
  if (timelineCollapsed) return { available, min: available, max: available, table: available }
  const contentWidth = Number.isFinite(tableContentWidth) ? Math.max(0, tableContentWidth) : Infinity
  const min = Math.min(260, available * 0.4, contentWidth)
  const max = Math.max(min, Math.min(contentWidth, available - Math.min(280, available * 0.5)))
  return { available, min, max, table: Math.max(min, Math.min(max, available * normalizeSplitRatio(ratio))) }
}
export const ganttLayoutStorageKey = (projectId: string, userId: string) =>
  `teamsync:gantt:split:v1:${projectId}:${userId}`
