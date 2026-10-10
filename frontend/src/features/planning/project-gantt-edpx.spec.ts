import { strFromU8, unzipSync } from 'fflate'
import { describe, expect, it } from 'vitest'
import { newPlanTask } from './project-gantt'
import { exportGanttEdpx } from './project-gantt-edpx'
import type { GanttExportContext } from './project-gantt-export'

function context(): GanttExportContext {
  const parent = { ...newPlanTask('parent', '2026-09-15'), title: '阶段', sortOrder: 0 }
  const first = {
    ...newPlanTask('first', '2026-09-15', 'parent'),
    title: '任务 <&>',
    endDate: '2026-09-17',
    ownerId: 'owner',
    progress: 25,
    priority: 1,
    notes: '备注第一行\n第二行 <&> “完整”',
    sortOrder: 1,
  }
  const last = {
    ...newPlanTask('last', '2026-09-20', 'parent'),
    title: '里程碑',
    milestone: true,
    progress: 100,
    sortOrder: 2,
  }
  return {
    projectId: '12345678-1234-1234-1234-123456789abc',
    projectName: '导出验证',
    targetDate: null,
    revision: 2,
    members: [{ id: 'owner', displayName: '验收负责人' }],
    subsystems: [],
    graph: {
      tasks: [parent, first, last],
      dependencies: [{ predecessorId: 'first', successorId: 'last', lagDays: 2 }],
    },
  }
}
function native(input = context()) {
  const data = exportGanttEdpx(input, new Date('2026-10-09T08:00:00Z'))
  const files = unzipSync(data)
  const document = new DOMParser().parseFromString(strFromU8(files['document.xml']!), 'application/xml')
  expect(document.getElementsByTagName('parsererror')).toHaveLength(0)
  return { data, files, document }
}

describe('亿图原生 EDPX 导出', () => {
  it('生成与原生文件相同的三文件 ZIP 容器，保留全部任务和完整备注', () => {
    const input = context(),
      before = JSON.stringify(input)
    const { data, files, document } = native(input)
    expect([...data.slice(0, 2)]).toEqual([80, 75])
    expect(Object.keys(files).sort()).toEqual(['document.xml', 'page/page.xml', 'rels/page_rels.xml'])
    const tasks = [...document.querySelectorAll('TaskList > Task')]
    expect(tasks).toHaveLength(3)
    expect(tasks[1]!.getAttribute('Name')).toBe('任务 <&>')
    expect(tasks[1]!.getAttribute('Notes')).toBe(input.graph.tasks[1]!.notes)
    expect(tasks[1]!.getAttribute('ParentID')).toBe('1')
    expect(tasks[1]!.getAttribute('Wbs')).toBe('1.1')
    expect(JSON.stringify(input)).toBe(before)
  })
  it('保存自然日工期、数值进度、里程碑、负责人和结束到开始间隔', () => {
    const { document } = native()
    const task = document.querySelectorAll('TaskList > Task')[1]!
    expect(task.getAttribute('DurationSecs')).toBe('86400')
    expect(task.getAttribute('DurationUnits')).toBe('7')
    expect(task.getAttribute('Percent')).toBe('0.25')
    expect(task.getAttribute('DateStart')).toBe('2026-09-15T08:00:00')
    expect(task.getAttribute('DateFinish')).toBe('2026-09-17T16:00:00')
    expect(task.querySelector('ResourceList > Resource')!.getAttribute('Name')).toBe('验收负责人')
    const milestone = document.querySelectorAll('TaskList > Task')[2]!
    expect(milestone.getAttribute('Milestone')).toBe('1')
    expect(milestone.getAttribute('Start')).toBe(milestone.getAttribute('Finish'))
    expect(milestone.querySelector('PredecessorUID')!.textContent).toBe('2')
    expect(milestone.querySelector('LinkLag')!.textContent).toBe('9600')
    expect(document.querySelectorAll('WeekDay')).toHaveLength(7)
  })
  it('未排期保留空日期，缺少负责人时不添加虚构资源', () => {
    const input = context()
    input.graph = {
      tasks: [{ ...newPlanTask('empty', '2026-09-15'), startDate: null, endDate: null }],
      dependencies: [],
    }
    const { document } = native(input)
    const task = document.querySelector('TaskList > Task')!
    expect(task.getAttribute('Start')).toBe('0')
    expect(task.hasAttribute('DateStart')).toBe(false)
    expect(document.querySelectorAll('ResourceInfo > Column')).toHaveLength(0)
  })
})
