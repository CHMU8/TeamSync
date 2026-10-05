import { describe, expect, it } from 'vitest'
import { defaultSplitRatio, ganttSplitLayout, normalizeSplitRatio } from './project-gantt-layout'

describe('任务表与日期图的空间分配', () => {
  it.each([340, 927, 1097, 1600])('在 %i 像素工作区内始终保留两侧可视区域', (width) => {
    const layout = ganttSplitLayout(width, defaultSplitRatio)
    expect(layout.table).toBeGreaterThan(120)
    expect(layout.available - layout.table).toBeGreaterThan(150)
    expect(layout.table + 10).toBeLessThan(width)
  })
  it('拖到极限或加载错误偏好也不能吞掉另一侧', () => {
    expect(normalizeSplitRatio(null)).toBe(defaultSplitRatio)
    expect(normalizeSplitRatio(NaN)).toBe(defaultSplitRatio)
    const wide = ganttSplitLayout(1097, 999)
    expect(wide.available - wide.table).toBeGreaterThanOrEqual(280)
    expect(ganttSplitLayout(1097, -5).table).toBeGreaterThanOrEqual(260)
    expect(ganttSplitLayout(0, defaultSplitRatio).table).toBe(0)
  })
})
