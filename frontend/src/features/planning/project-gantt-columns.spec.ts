import { describe, expect, it } from 'vitest'
import {
  defaultGanttColumns,
  ganttColumns,
  moveGanttColumn,
  normalizeGanttColumns,
  resizeGanttNotes,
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
  it('旧偏好使用更宽的备注列，拖拽后的宽度在刷新和切换显示列后保留', () => {
    const initial = normalizeGanttColumns({ visible: defaultGanttColumns })
    expect(initial.notesWidth).toBe(320)
    const resized = resizeGanttNotes(initial, 680)
    const hidden = toggleGanttColumn(resized, 'notes')
    const restored = normalizeGanttColumns(JSON.parse(JSON.stringify(hidden)))
    expect(restored.visible).not.toContain('notes')
    expect(toggleGanttColumn(restored, 'notes').notesWidth).toBe(680)
    expect(resized.order).toEqual(initial.order)
  })
  it('损坏的列宽偏好恢复默认，拖拽到极限仍保留可用宽度', () => {
    expect(normalizeGanttColumns({ notesWidth: '680' }).notesWidth).toBe(320)
    expect(normalizeGanttColumns({ notesWidth: NaN }).notesWidth).toBe(320)
    const initial = normalizeGanttColumns(null)
    expect(resizeGanttNotes(initial, -200).notesWidth).toBe(160)
    expect(resizeGanttNotes(initial, 8000).notesWidth).toBe(1200)
  })
})
