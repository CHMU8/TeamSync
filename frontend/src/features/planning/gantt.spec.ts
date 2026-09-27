import { describe, expect, it } from 'vitest'
import type { Allocation } from './api'
import { buildGanttRows } from './gantt'

const item = (userId: string, workDate: string, hours: number): Allocation => ({
  itemId: 'task-1',
  itemKey: 'TS-1',
  title: '准备接口',
  type: 'TASK',
  status: 'IN_PROGRESS',
  subsystemId: null,
  ownerId: 'alice',
  userId,
  workDate,
  hours,
})

describe('甘特图排期整理', () => {
  it('同一任务的不同成员分别成行，并保留未安排的日期空档', () => {
    const dates = ['2026-09-28', '2026-09-29', '2026-09-30', '2026-10-01']
    const rows = buildGanttRows(
      [item('alice', dates[0]!, 3), item('alice', dates[2]!, 4), item('bob', dates[1]!, 2)],
      dates,
    )

    expect(rows).toHaveLength(2)
    expect(rows[0]).toMatchObject({
      userId: 'alice',
      totalHours: 7,
      firstDate: dates[0],
      lastDate: dates[2],
    })
    expect(rows[0]?.days.has(dates[1]!)).toBe(false)
    expect(rows[1]).toMatchObject({ userId: 'bob', totalHours: 2 })
  })

  it('忽略范围外日期，并用同一天的最新投入避免重复累计', () => {
    const rows = buildGanttRows(
      [item('alice', '2026-09-28', 2), item('alice', '2026-09-28', 5), item('alice', '2026-10-05', 9)],
      ['2026-09-28'],
    )
    expect(rows).toHaveLength(1)
    expect(rows[0]?.totalHours).toBe(5)
    expect(rows[0]?.days.get('2026-09-28')?.hours).toBe(5)
  })
})
