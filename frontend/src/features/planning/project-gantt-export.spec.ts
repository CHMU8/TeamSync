import { strFromU8, unzipSync } from 'fflate'
import { describe, expect, it } from 'vitest'
import { newPlanTask } from './project-gantt'
import { exportGanttExcel, exportGanttProjectXml, ganttExportFilename } from './project-gantt-export'
import type { GanttExportContext } from './project-gantt-export'

function context(): GanttExportContext {
  const root = newPlanTask('root', '2026-09-15')
  root.title = '阶段一'
  root.sortOrder = 0
  const work = newPlanTask('work', '2026-09-15', 'root')
  Object.assign(work, {
    title: '旧名称',
    endDate: '2026-09-17',
    progress: 25,
    priority: 1,
    sortOrder: 1,
    sourceWorkId: 'source',
    sourceWorkTitle: '来源名称 <&> “A”',
    sourceWorkOwnerId: 'member',
    sourceWorkOwnerName: '负责人甲',
    actualStartDate: '2026-09-16',
    actualEndDate: '2026-09-17',
    notes: '完整备注 <&>\r\n=1+1\n' + '长备注'.repeat(300),
  })
  const milestone = newPlanTask('milestone', '2026-09-20', 'root')
  Object.assign(milestone, {
    title: '=HYPERLINK("x")',
    milestone: true,
    endDate: '2026-09-20',
    progress: 100,
    sortOrder: 2,
  })
  return {
    projectName: '项目 <&>',
    projectId: 'abcdefgh12345678',
    targetDate: '2026-09-30',
    revision: 8,
    graph: {
      tasks: [root, work, milestone],
      dependencies: [{ predecessorId: 'work', successorId: 'milestone', lagDays: 2 }],
    },
    members: [{ id: 'member', displayName: '负责人甲' }],
    subsystems: [],
  }
}
function document(text: string) {
  const doc = new DOMParser().parseFromString(text, 'application/xml')
  expect(doc.getElementsByTagName('parsererror')).toHaveLength(0)
  return doc
}
const named = (parent: Document | Element, name: string) => [...parent.getElementsByTagNameNS('*', name)]
const value = (parent: Document | Element, name: string) => named(parent, name)[0]?.textContent
function workbook(input: GanttExportContext) {
  const bytes = exportGanttExcel(input, new Date('2026-10-09T06:00:00Z'))
  const files = unzipSync(bytes)
  for (const [name, data] of Object.entries(files))
    if (name.endsWith('.xml') || name.endsWith('.rels')) document(strFromU8(data))
  return files
}
const cell = (sheet: Document, reference: string) =>
  named(sheet, 'c').find((item) => item.getAttribute('r') === reference)!

describe('任务计划本地导出', () => {
  it('Excel 保留全部列、完整备注、任务层级及来源名称，且不会修改原计划', () => {
    const input = context(),
      before = JSON.stringify(input)
    const files = workbook(input),
      sheet = document(strFromU8(files['xl/worksheets/sheet1.xml']!))
    expect(named(sheet, 'row')).toHaveLength(4)
    expect(cell(sheet, 'B3').textContent).toBe('1.1')
    expect(cell(sheet, 'C3').textContent).toBe(input.graph.tasks[1]!.sourceWorkTitle)
    expect(cell(sheet, 'K3').textContent).toBe('负责人甲')
    expect(cell(sheet, 'L3').textContent).toBe(input.graph.tasks[1]!.notes)
    expect(named(sheet, 'row')[0]!.children).toHaveLength(23)
    expect(named(sheet, 'row')[2]!.getAttribute('outlineLevel')).toBe('1')
    expect(JSON.stringify(input)).toBe(before)
  })
  it('Excel 使用数值进度和日期格式，并保留里程碑与汇总值', () => {
    const sheet = document(strFromU8(workbook(context())['xl/worksheets/sheet1.xml']!))
    expect(value(cell(sheet, 'G3'), 'v')).toBe('0.25')
    expect(cell(sheet, 'G3').getAttribute('s')).toBe('4')
    expect(cell(sheet, 'D3').getAttribute('s')).toBe('3')
    expect(value(cell(sheet, 'F2'), 'v')).toBe('6')
    expect(value(cell(sheet, 'G2'), 'v')).toBe('0.44')
    expect(cell(sheet, 'T4').textContent).toBe('里程碑')
  })
  it('任务名和备注中的公式内容作为普通文字写入 Excel', () => {
    const sheet = document(strFromU8(workbook(context())['xl/worksheets/sheet1.xml']!))
    expect(cell(sheet, 'C4').getAttribute('t')).toBe('inlineStr')
    expect(cell(sheet, 'C4').textContent).toBe('=HYPERLINK("x")')
    expect(named(sheet, 'f')).toHaveLength(0)
  })
  it('Excel 依赖表保留任务编号和自然日间隔', () => {
    const sheet = document(strFromU8(workbook(context())['xl/worksheets/sheet2.xml']!))
    expect(named(sheet, 'row')).toHaveLength(2)
    expect(value(cell(sheet, 'A2'), 'v')).toBe('2')
    expect(value(cell(sheet, 'C2'), 'v')).toBe('3')
    expect(value(cell(sheet, 'E2'), 'v')).toBe('2')
  })
  it('Project XML 保留层级、完整备注、来源负责人和前置关系', () => {
    const input = context(),
      doc = document(exportGanttProjectXml(input)),
      tasks = named(doc, 'Task')
    expect(tasks).toHaveLength(3)
    expect(value(tasks[1]!, 'OutlineNumber')).toBe('1.1')
    expect(value(tasks[1]!, 'Name')).toBe(input.graph.tasks[1]!.sourceWorkTitle)
    expect(value(tasks[1]!, 'Notes')).toBe(input.graph.tasks[1]!.notes)
    expect(value(tasks[1]!, 'Start')).toBe('2026-09-15T08:00:00')
    expect(value(tasks[1]!, 'Finish')).toBe('2026-09-17T16:00:00')
    expect(value(tasks[1]!, 'Duration')).toBe('PT24H0M0S')
    expect(value(tasks[2]!, 'Milestone')).toBe('1')
    expect(value(tasks[2]!, 'Start')).toBe(value(tasks[2]!, 'Finish'))
    expect(value(tasks[2]!, 'PredecessorUID')).toBe('2')
    expect(value(tasks[2]!, 'LinkLag')).toBe('9600')
    expect(value(named(doc, 'Resource')[0]!, 'Name')).toBe('负责人甲')
    expect(value(named(doc, 'Assignment')[0]!, 'TaskUID')).toBe('2')
    expect(named(doc, 'WeekDay')).toHaveLength(7)
  })
  it('未排期任务保留空白日期，空计划也生成有效文件', () => {
    const input = context()
    input.graph = {
      tasks: [{ ...newPlanTask('unscheduled', '2026-09-15'), startDate: null, endDate: null }],
      dependencies: [],
    }
    const task = named(document(exportGanttProjectXml(input)), 'Task')[0]!
    expect(named(task, 'Start')).toHaveLength(0)
    expect(named(task, 'Finish')).toHaveLength(0)
    const sheet = document(strFromU8(workbook(input)['xl/worksheets/sheet1.xml']!))
    expect(cell(sheet, 'D2').textContent).toBe('')
    input.graph = { tasks: [], dependencies: [] }
    expect(named(document(exportGanttProjectXml(input)), 'Task')).toHaveLength(0)
    expect(named(document(strFromU8(workbook(input)['xl/worksheets/sheet1.xml']!)), 'row')).toHaveLength(1)
  })
  it('文件名使用明确格式并去除不适合本地文件名的字符', () => {
    const filename = ganttExportFilename('研发/项目:*\n', 'xlsx', '2026-10-09')
    expect(filename).not.toMatch(/[<>:"/\\|?*\r\n]/)
    expect(filename).toContain('任务计划-2026-10-09.xlsx')
    expect(ganttExportFilename('项目', 'xml', '2026-10-09')).toBe('项目-任务计划-2026-10-09.xml')
  })
})
