import type { Allocation } from './api'

export interface GanttRow {
  key: string
  itemId: string
  itemKey: string
  title: string
  type: Allocation['type']
  status: string
  userId: string
  totalHours: number
  firstDate: string
  lastDate: string
  days: Map<string, Allocation>
}

export function buildGanttRows(allocations: Allocation[], dates: string[]): GanttRow[] {
  const inRange = new Set(dates)
  const rows = new Map<string, GanttRow>()
  for (const allocation of allocations) {
    if (!inRange.has(allocation.workDate)) continue
    const key = `${allocation.itemId}:${allocation.userId}`
    let row = rows.get(key)
    if (!row) {
      row = {
        key,
        itemId: allocation.itemId,
        itemKey: allocation.itemKey,
        title: allocation.title,
        type: allocation.type,
        status: allocation.status,
        userId: allocation.userId,
        totalHours: 0,
        firstDate: allocation.workDate,
        lastDate: allocation.workDate,
        days: new Map(),
      }
      rows.set(key, row)
    }
    const prior = row.days.get(allocation.workDate)
    row.totalHours += allocation.hours - (prior?.hours || 0)
    row.days.set(allocation.workDate, allocation)
    if (allocation.workDate < row.firstDate) row.firstDate = allocation.workDate
    if (allocation.workDate > row.lastDate) row.lastDate = allocation.workDate
  }
  return [...rows.values()].sort(
    (left, right) =>
      left.firstDate.localeCompare(right.firstDate) ||
      left.itemKey.localeCompare(right.itemKey, 'zh-CN') ||
      left.userId.localeCompare(right.userId),
  )
}
