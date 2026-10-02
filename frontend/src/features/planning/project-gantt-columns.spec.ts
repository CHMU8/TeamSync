import { describe, expect, it } from 'vitest'
import {
  defaultGanttColumns,
  ganttColumns,
  moveGanttColumn,
  normalizeGanttColumns,
  toggleGanttColumn,
} from './project-gantt-columns'

describe('甘特列选择', () => {
  it('默认是用户要求的十列，实际与最早最晚日期初始隐藏', () => {
    const value = normalizeGanttColumns(null)
    expect(value.visible).toEqual([
      'task',
      'startDate',
      'endDate',
      'duration',
      'progress',
      'predecessors',
      'successors',
      'priority',
      'owner',
      'notes',
    ])
    expect(value.visible).toEqual(defaultGanttColumns)
    expect(value.order).toHaveLength(ganttColumns.length)
  })
  it('可隐藏、再次显示并调整列顺序，任务列始终固定在首位', () => {
    let value = normalizeGanttColumns(null)
    value = toggleGanttColumn(value, 'notes')
    expect(value.visible).not.toContain('notes')
    value = toggleGanttColumn(value, 'actualStartDate')
    value = moveGanttColumn(value, 'actualStartDate', 'startDate')
    expect(value.order.slice(0, 3)).toEqual(['task', 'actualStartDate', 'startDate'])
    expect(value.visible).toContain('actualStartDate')
    expect(toggleGanttColumn(value, 'task')).toBe(value)
    expect(moveGanttColumn(value, 'task', 'endDate')).toBe(value)
  })
  it('恢复列偏好时丢弃重复、未知和错误值，并补齐新增列', () => {
    const value = normalizeGanttColumns({
      order: ['notes', 'notes', 'unknown', 'task'],
      visible: ['status', 'status', 'unknown'],
    })
    expect(value.order.slice(0, 2)).toEqual(['task', 'notes'])
    expect(value.visible).toEqual(['task', 'status'])
    expect(value.order).toHaveLength(ganttColumns.length)
  })
})
