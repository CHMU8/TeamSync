import { strToU8, zipSync } from 'fflate'
import type { ProjectMember, Subsystem } from '../projects/api'
import { workStatusLabel } from '../workitems/api'
import { planTaskOwnerId, planTaskTitle } from './plan-source'
import type { PlanGraph, PlanStatus } from './project-gantt-api'
import { dayNumber, localToday, planRows, timingWindows } from './project-gantt'

export interface GanttExportContext {
  projectName: string
  projectId: string
  planId?: string | null
  planName?: string
  targetDate: string | null
  revision: number
  graph: PlanGraph
  members: Pick<ProjectMember, 'id' | 'displayName'>[]
  subsystems: Pick<Subsystem, 'id' | 'name'>[]
}

const statusLabels: Record<PlanStatus, string> = {
  NOT_STARTED: '未开始',
  IN_PROGRESS: '进行中',
  PAUSED: '已暂停',
  DONE: '已完成',
}
export const escapePlanXml = (value: unknown) =>
  String(value ?? '')
    .replace(/\p{Cc}/gu, (character) => ('\t\n\r'.includes(character) ? character : ''))
    .replace(
      /[&<>"']/g,
      (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;' })[character]!,
    )
    .replace(/\r/g, '&#13;')
const xml = escapePlanXml
const tag = (name: string, value: unknown) => `<${name}>${xml(value)}</${name}>`
const declaration = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
const owner = (context: GanttExportContext, task: PlanGraph['tasks'][number]) => {
  const id = planTaskOwnerId(task)
  return id
    ? (task.sourceWorkId && task.sourceWorkOwnerName) ||
        context.members.find((member) => member.id === id)?.displayName ||
        '原负责人'
    : '未分配'
}

export function exportRows(context: GanttExportContext) {
  const rows = planRows(context.graph.tasks)
  const counters: number[] = []
  return rows.map((row, index) => {
    counters.length = row.depth + 1
    counters[row.depth] = (counters[row.depth] || 0) + 1
    return { ...row, uid: index + 1, wbs: counters.join('.'), owner: owner(context, row.task) }
  })
}

export function ganttExportFilename(
  projectName: string,
  extension: 'xlsx' | 'xml' | 'edpx',
  date = localToday(),
) {
  const name =
    Array.from(
      projectName
        .replace(/[<>:"/\\|?*]/g, '_')
        .replace(/\p{Cc}/gu, '_')
        .replace(/[. ]+$/, ''),
    )
      .slice(0, 100)
      .join('') || '项目'
  return `${name}-任务计划-${date}.${extension}`
}

type Cell = string | number | { value: number; style: number }
interface Sheet {
  name: string
  rows: Cell[][]
  widths: number[]
  depths?: number[]
}
function columnName(index: number) {
  let value = index + 1
  let name = ''
  while (value) {
    name = String.fromCharCode(65 + ((value - 1) % 26)) + name
    value = Math.floor((value - 1) / 26)
  }
  return name
}
function worksheet(sheet: Sheet) {
  const width = Math.max(...sheet.rows.map((row) => row.length))
  const range = `A1:${columnName(width - 1)}${sheet.rows.length}`
  const rows = sheet.rows.map((row, index) => {
    const cells = row.map((cell, column) => {
      const reference = `${columnName(column)}${index + 1}`
      const style = index === 0 ? 1 : typeof cell === 'object' ? cell.style : 2
      if (typeof cell === 'string')
        return `<c r="${reference}" s="${style}" t="inlineStr"><is><t xml:space="preserve">${xml(cell)}</t></is></c>`
      return `<c r="${reference}" s="${style}"><v>${typeof cell === 'number' ? cell : cell.value}</v></c>`
    })
    const depth = Math.min(7, sheet.depths?.[index] || 0)
    const lines = Math.max(
      1,
      ...row.map((cell, column) =>
        typeof cell !== 'string'
          ? 1
          : cell
              .split(/\r?\n/)
              .reduce(
                (sum, line) =>
                  sum +
                  Math.max(
                    1,
                    Math.ceil(
                      Array.from(line).reduce(
                        (size, character) => size + (character.charCodeAt(0) > 127 ? 2 : 1),
                        0,
                      ) / Math.max(1, (sheet.widths[column] || 20) - 2),
                    ),
                  ),
                0,
              ),
      ),
    )
    const height = index === 0 ? 30 : Math.min(390, Math.max(26, lines * 16 + 10))
    return `<row r="${index + 1}" ht="${height}" customHeight="1"${depth ? ` outlineLevel="${depth}"` : ''}>${cells.join('')}</row>`
  })
  return `${declaration}<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetPr><outlinePr summaryBelow="0"/></sheetPr><dimension ref="${range}"/><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetFormatPr defaultRowHeight="18"/><cols>${sheet.widths.map((size, index) => `<col min="${index + 1}" max="${index + 1}" width="${size}" customWidth="1"/>`).join('')}</cols><sheetData>${rows.join('')}</sheetData><autoFilter ref="${range}"/></worksheet>`
}

const styles = `${declaration}<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy/mm/dd"/></numFmts><fonts count="2"><font><sz val="11"/><name val="微软雅黑"/></font><font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="微软雅黑"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF2563EB"/><bgColor indexed="64"/></patternFill></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="5"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="center" horizontal="center" wrapText="1"/></xf><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf><xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"><alignment vertical="top"/></xf><xf numFmtId="9" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"><alignment vertical="top"/></xf></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

export function exportGanttExcel(context: GanttExportContext, exportedAt = new Date()): Uint8Array {
  const rows = exportRows(context)
  const byId = new Map(rows.map((row) => [row.task.id, row]))
  const timing = timingWindows(context.graph, context.targetDate)
  const date = (value: string | null | undefined): Cell =>
    value ? { value: dayNumber(value) + 25569, style: 3 } : ''
  const related = (id: string, before: boolean) =>
    context.graph.dependencies
      .filter((edge) => (before ? edge.successorId : edge.predecessorId) === id)
      .map((edge) => {
        const row = byId.get(before ? edge.predecessorId : edge.successorId)
        return row
          ? `${row.uid} · ${planTaskTitle(row.task)}${edge.lagDays ? `（间隔 ${edge.lagDays} 天）` : ''}`
          : ''
      })
      .filter(Boolean)
      .join('\n')
  const sheets: Sheet[] = [
    {
      name: '任务计划',
      widths: [7, 12, 38, 14, 14, 13, 13, 32, 32, 12, 18, 65, 14, 14, 14, 14, 14, 14, 14, 14, 18, 22, 18],
      depths: [0, ...rows.map((row) => row.depth)],
      rows: [
        [
          '序号',
          '层级编号',
          '任务',
          '开始时间',
          '完成时间',
          '工期（自然日）',
          '计划进度',
          '前置任务',
          '后置任务',
          '优先级',
          '责任人',
          '备注',
          '实际开始时间',
          '实际结束时间',
          '计划状态',
          '最早开始时间',
          '最早完成时间',
          '最晚开始时间',
          '最晚完成时间',
          '任务类型',
          '关联工作项',
          '来源工作状态',
          '计划范围',
        ],
        ...rows.map((row): Cell[] => {
          const window = timing.get(row.task.id)
          return [
            row.uid,
            row.wbs,
            planTaskTitle(row.task),
            date(row.startDate),
            date(row.endDate),
            row.duration,
            { value: row.progress / 100, style: 4 },
            related(row.task.id, true),
            related(row.task.id, false),
            row.task.priority ? ['', '高', '中', '低'][row.task.priority]! : '未设置',
            row.owner,
            row.task.notes,
            date(row.actualStartDate),
            date(row.actualEndDate),
            statusLabels[row.status],
            date(window?.earliestStartDate),
            date(window?.earliestFinishDate),
            date(window?.latestStartDate),
            date(window?.latestFinishDate),
            row.summary ? '汇总任务' : row.task.milestone ? '里程碑' : '普通任务',
            row.task.sourceWorkKey || '',
            row.task.sourceWorkStatus ? workStatusLabel(row.task.sourceWorkStatus) : '',
            row.task.subsystemId
              ? context.subsystems.find((scope) => scope.id === row.task.subsystemId)?.name || '原范围'
              : '项目公共区',
          ]
        }),
      ],
    },
    {
      name: '依赖关系',
      widths: [16, 42, 16, 42, 20],
      rows: [
        ['前置任务序号', '前置任务', '后置任务序号', '后置任务', '间隔（自然日）'],
        ...context.graph.dependencies.flatMap((edge): Cell[][] => {
          const from = byId.get(edge.predecessorId),
            to = byId.get(edge.successorId)
          return from && to
            ? [[from.uid, planTaskTitle(from.task), to.uid, planTaskTitle(to.task), edge.lagDays]]
            : []
        }),
      ],
    },
    {
      name: '项目信息',
      widths: [22, 90],
      rows: [
        ['项目', '内容'],
        ['项目名称', context.projectName],
        ...(context.planName ? [['计划表名称', context.planName]] : []),
        ...(context.planId ? [['计划表编号', context.planId]] : []),
        ['项目目标日期', date(context.targetDate)],
        ['导出时间', exportedAt.toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' })],
        ['计划修订', context.revision],
        ['任务数量', rows.length],
        ['依赖数量', context.graph.dependencies.length],
        ['导出范围', '当前账号可访问的全部计划任务，包含隐藏列、折叠和搜索未显示的任务。'],
        ['工期口径', '按自然日计算，包含开始日与完成日。负责人不代表正式人力工时。'],
        ['本地编辑', '本地文件中的修改不会自动更新在线计划。'],
      ],
    },
  ]
  const files: Record<string, Uint8Array> = {
    '[Content_Types].xml': strToU8(
      `${declaration}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>${sheets.map((_, index) => `<Override PartName="/xl/worksheets/sheet${index + 1}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`).join('')}</Types>`,
    ),
    '_rels/.rels': strToU8(
      `${declaration}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    ),
    'xl/workbook.xml': strToU8(
      `${declaration}<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><bookViews><workbookView/></bookViews><sheets>${sheets.map((sheet, index) => `<sheet name="${xml(sheet.name)}" sheetId="${index + 1}" r:id="rId${index + 1}"/>`).join('')}</sheets></workbook>`,
    ),
    'xl/_rels/workbook.xml.rels': strToU8(
      `${declaration}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${sheets.map((_, index) => `<Relationship Id="rId${index + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet${index + 1}.xml"/>`).join('')}<Relationship Id="rId${sheets.length + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
    ),
    'xl/styles.xml': strToU8(styles),
  }
  sheets.forEach((sheet, index) => {
    files[`xl/worksheets/sheet${index + 1}.xml`] = strToU8(worksheet(sheet))
  })
  return zipSync(files, { level: 6 })
}

export function exportGanttProjectXml(context: GanttExportContext): string {
  const rows = exportRows(context)
  const byId = new Map(rows.map((row) => [row.task.id, row]))
  const resourceIds = new Map<string, number>()
  for (const row of rows) {
    const id = planTaskOwnerId(row.task)
    if (id && !resourceIds.has(id)) resourceIds.set(id, resourceIds.size + 1)
  }
  const starts = rows.flatMap((row) => (row.startDate ? [row.startDate] : [])).sort()
  const ends = rows.flatMap((row) => (row.endDate ? [row.endDate] : [])).sort()
  const calendar = `<Calendars><Calendar>${tag('UID', 1)}${tag('Name', 'TeamSync 自然日')}${tag('IsBaseCalendar', 1)}${tag('BaseCalendarUID', -1)}<WeekDays>${Array.from({ length: 7 }, (_, index) => `<WeekDay>${tag('DayType', index + 1)}${tag('DayWorking', 1)}<WorkingTimes><WorkingTime>${tag('FromTime', '08:00:00')}${tag('ToTime', '16:00:00')}</WorkingTime></WorkingTimes></WeekDay>`).join('')}</WeekDays></Calendar></Calendars>`
  const tasks = rows.map((row) => {
    const time = row.task.milestone ? '16:00:00' : '08:00:00'
    const start = row.startDate ? `${row.startDate}T${time}` : null
    const finish = row.endDate ? `${row.endDate}T16:00:00` : null
    const predecessors = context.graph.dependencies
      .filter((edge) => edge.successorId === row.task.id)
      .flatMap((edge) => {
        const previous = byId.get(edge.predecessorId)
        return previous
          ? [
              `<PredecessorLink>${tag('PredecessorUID', previous.uid)}${tag('Type', 1)}${tag('CrossProject', 0)}${tag('LinkLag', edge.lagDays * 4800)}${tag('LagFormat', 7)}</PredecessorLink>`,
            ]
          : []
      })
    return `<Task>${tag('UID', row.uid)}${tag('ID', row.uid)}${tag('Name', planTaskTitle(row.task))}${tag('Type', 0)}${tag('IsNull', 0)}${tag('WBS', row.wbs)}${tag('OutlineNumber', row.wbs)}${tag('OutlineLevel', row.depth + 1)}${row.task.priority ? tag('Priority', [500, 900, 500, 100][row.task.priority]) : ''}${start ? tag('Start', start) : ''}${finish ? tag('Finish', finish) : ''}${tag('Duration', `PT${row.duration * 8}H0M0S`)}${tag('DurationFormat', 7)}${tag('Milestone', row.task.milestone ? 1 : 0)}${tag('Summary', row.summary ? 1 : 0)}${tag('PercentComplete', row.progress)}${row.actualStartDate ? tag('ActualStart', `${row.actualStartDate}T${time}`) : ''}${row.actualEndDate ? tag('ActualFinish', `${row.actualEndDate}T16:00:00`) : ''}${tag('CalendarUID', 1)}${tag('Notes', row.task.notes)}${predecessors.join('')}${tag('Active', 1)}${tag('Manual', 1)}${start ? tag('ManualStart', start) : ''}${finish ? tag('ManualFinish', finish) : ''}${tag('ManualDuration', `PT${row.duration * 8}H0M0S`)}</Task>`
  })
  const resources = [...resourceIds].map(([id, uid]) => {
    const row = rows.find((item) => planTaskOwnerId(item.task) === id)!
    return `<Resource>${tag('UID', uid)}${tag('ID', uid)}${tag('Name', row.owner)}${tag('Type', 1)}${tag('CalendarUID', 1)}</Resource>`
  })
  const assignments = rows.flatMap((row) => {
    const id = planTaskOwnerId(row.task)
    const resource = id ? resourceIds.get(id) : null
    return resource
      ? [
          `<Assignment>${tag('UID', row.uid)}${tag('TaskUID', row.uid)}${tag('ResourceUID', resource)}${tag('Units', 1)}</Assignment>`,
        ]
      : []
  })
  return `${declaration}<Project xmlns="http://schemas.microsoft.com/project">${tag('SaveVersion', 14)}${tag('UID', (context.planId || context.projectId).replace(/-/g, '').slice(0, 16))}${tag('Name', context.planName ? `${context.projectName} · ${context.planName}` : context.projectName)}${tag('Title', context.planName ? `${context.projectName} · ${context.planName}` : context.projectName)}${tag('Author', 'TeamSync')}${tag('Revision', context.revision)}${tag('ScheduleFromStart', 1)}${tag('StartDate', `${starts[0] || localToday()}T08:00:00`)}${ends.length ? tag('FinishDate', `${ends.at(-1)}T16:00:00`) : ''}${tag('CurrencyCode', 'CNY')}${tag('CalendarUID', 1)}${tag('DefaultStartTime', '08:00:00')}${tag('DefaultFinishTime', '16:00:00')}${tag('MinutesPerDay', 480)}${tag('MinutesPerWeek', 3360)}${tag('DaysPerMonth', 30)}${calendar}<Tasks>${tasks.join('')}</Tasks><Resources>${resources.join('')}</Resources><Assignments>${assignments.join('')}</Assignments></Project>`
}
