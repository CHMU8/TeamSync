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
  it('全屏放大表格区域时不在最后一列之后留下空白，多余宽度交还时间轴', () => {
    const layout = ganttSplitLayout(1900, 0.82, 1320)
    expect(layout.table).toBe(1320)
    expect(layout.available - layout.table).toBe(538)
    expect(ganttSplitLayout(1900, 0.82, 228).table).toBe(228)
  })
  it('拉宽备注列或打开属性面板后仍为时间轴保留可视空间', () => {
    const wideNotes = ganttSplitLayout(1900, 0.9, 2200)
    expect(wideNotes.available - wideNotes.table).toBe(280)
    const withProperties = ganttSplitLayout(1100, 0.9, 1320)
    expect(withProperties.table).toBe(778)
    expect(withProperties.available - withProperties.table).toBe(280)
  })
  it('收起时间轴后只保留右侧抽屉按钮，任务表占满剩余空间', () => {
    const closed = ganttSplitLayout(1900, 0.44, 1320, true)
    expect(closed.table).toBe(1868)
    expect(closed.min).toBe(closed.max)
    const reopened = ganttSplitLayout(1900, 0.44, 1320)
    expect(reopened.table).toBeCloseTo(1858 * 0.44)
    expect(reopened.available - reopened.table).toBeGreaterThanOrEqual(280)
  })
})
