import { strToU8, zipSync } from 'fflate'
import { planTaskOwnerId, planTaskTitle } from './plan-source'
import { dayNumber } from './project-gantt'
import { escapePlanXml as xml, exportRows } from './project-gantt-export'
import type { GanttExportContext } from './project-gantt-export'

const declaration = '<?xml version="1.0" encoding="utf-8"?>'
const tag = (name: string, value: unknown) => `<${name}>${xml(value)}</${name}>`
const attrs = (values: Record<string, unknown>) =>
  Object.entries(values)
    .map(([key, value]) => ` ${key}="${xml(value).replace(/\n/g, '&#10;').replace(/\t/g, '&#9;')}"`)
    .join('')
const setting = (name: string, value: unknown) => `<${name}${attrs({ V: value })}/>`
const seconds = (date: string | null, end = false) => (date ? dayNumber(date) * 86400 + (end ? 28800 : 0) : 0)

// Edraw's native format contains three ZIP entries. Its numeric dates use Unix
// seconds; ISO date attributes support independent project-file readers.
export function exportGanttEdpx(context: GanttExportContext, exportedAt = new Date()): Uint8Array {
  const rows = exportRows(context)
  const byId = new Map(rows.map((row) => [row.task.id, row]))
  const resourceIds = new Map<string, number>()
  for (const row of rows) {
    const id = planTaskOwnerId(row.task)
    if (id && !resourceIds.has(id)) resourceIds.set(id, resourceIds.size + 1)
  }
  const timestamp = exportedAt.toISOString().slice(0, 19)
  const starts = rows.flatMap((row) => (row.startDate ? [row.startDate] : [])).sort()
  const ends = rows.flatMap((row) => (row.endDate ? [row.endDate] : [])).sort()
  const keys = [0, 38, 1, 2, 3, 4, 5, 37, 24, 41, 6, 7, 20, 21]
  const columns = keys
    .map(
      (key) =>
        `<Column${attrs({ Key: key, Width: key === 1 ? 260 : key === 7 ? 360 : key === 0 ? 32 : 120, IsHide: 0, SortStatus: 0, FilterType: 0, ColSelectALL: 1 })}/>`,
    )
    .join('')
  const tasks = rows
    .map((row) => {
      const parent = row.task.parentId ? byId.get(row.task.parentId)?.uid || 0 : 0
      const predecessors = context.graph.dependencies
        .filter((edge) => edge.successorId === row.task.id)
        .flatMap((edge) => {
          const from = byId.get(edge.predecessorId)
          return from
            ? [
                `<PredecessorLink>${tag('PredecessorUID', from.uid)}${tag('Type', 1)}${tag('LinkLag', edge.lagDays * 4800)}${tag('LagFormat', 7)}${tag('CrossProject', 0)}</PredecessorLink>`,
              ]
            : []
        })
      const children = rows.filter((child) => child.task.parentId === row.task.id).map((child) => child.uid)
      const rid = resourceIds.get(planTaskOwnerId(row.task) || '')
      const attributes: Record<string, unknown> = {
        ID: row.uid,
        RowID: row.uid,
        ParentID: parent,
        Level: row.depth + 1,
        Wbs: row.wbs,
        Name: planTaskTitle(row.task),
        Notes: row.task.notes,
        Percent: row.progress / 100,
        Priority: row.task.priority ? [0, 2, 3, 4][row.task.priority] : 0,
        Start: seconds(row.startDate),
        Finish: seconds(row.endDate, true),
        ManualStart: seconds(row.startDate),
        ManualFinish: seconds(row.endDate, true),
        DurationSecs: row.duration * 28800,
        ManualDurationSecs: row.duration * 28800,
        DurationUnits: 7,
        Milestone: row.task.milestone ? 1 : 0,
        Manual: 1,
        ActualStart: seconds(row.actualStartDate),
        ActualFinish: seconds(row.actualEndDate, true),
        CriticalPath: 0,
        IsToggler: 0,
        HideID: 0,
        ShowByChild: 0,
        Childs: children.join(';'),
        Resources: rid ? row.owner : '',
        Predecessors: context.graph.dependencies
          .filter((edge) => edge.successorId === row.task.id)
          .map((edge) => byId.get(edge.predecessorId)?.uid)
          .filter(Boolean)
          .join(';'),
        FontColor: '#000000',
        BackGroundColor: '#ffffff',
        RowHeight: 32,
        ProgressStatus: 0,
        Work: 0,
        Cost: 0,
        BaselineCost: 0,
        RemainingCost: 0,
        BaseStart: 0,
        BaseFinish: 0,
        BaseLineNumber: -1,
      }
      if (row.startDate) attributes.DateStart = attributes.DateManualStart = `${row.startDate}T08:00:00`
      if (row.endDate) attributes.DateFinish = attributes.DateManualFinish = `${row.endDate}T16:00:00`
      if (row.task.milestone && row.startDate) {
        attributes.Finish = attributes.ManualFinish = attributes.Start
        attributes.DateFinish = attributes.DateManualFinish = attributes.DateStart
      }
      const resource = rid
        ? `<ResourceList><Resource${attrs({ ID: rid, Name: row.owner, Percent: 1, WorkSecs: 0, Type: 0, Cost: 0, CostPer: 0, CostUnit: 1, OvertimeUnit: 1, OvertimeCost: 0 })}/></ResourceList>`
        : '<ResourceList/>'
      return `<Task${attrs(attributes)}><Format Family="Microsoft YaHei" PointSize="10" Bold="${row.summary ? 1 : 0}" Italic="0" Underline="0" StrikeOut="0"/>${resource}${predecessors.join('')}<Texts/><BarChart/></Task>`
    })
    .join('')
  const resources = [...resourceIds]
    .map(
      ([id, uid]) =>
        `<Column${attrs({ ID: uid, Name: rows.find((row) => planTaskOwnerId(row.task) === id)!.owner, Type: 0, Unit: 1, Cost: 0, CostPer: 0, CostUnit: 1, OvertimeCost: 0, OvertimeUnit: 1, Notes: '', Email: '', Group: '' })}/>`,
    )
    .join('')
  const calendar = `<Calendars><Calendar>${tag('UID', 1)}${tag('Name', 'TeamSync 自然日')}${tag('NameU', 'TeamSync')}${tag('IsBaseCalendar', 1)}${tag('BaseCalendarUID', -1)}${tag('IsTemplateCalendar', 0)}${tag('MachineInfo', 'TeamSync')}<WeekDays>${Array.from({ length: 7 }, (_, index) => `<WeekDay>${tag('DayType', index + 1)}${tag('DayWorking', 1)}<WorkingTimes><WorkingTime>${tag('FromTime', '08:00:00')}${tag('ToTime', '16:00:00')}</WorkingTime></WorkingTimes></WeekDay>`).join('')}</WeekDays></Calendar></Calendars>`
  const document = `${declaration}<Document${attrs({ Version: '3.7.0', OS: 'Win', DocGuid: `{${context.planId || context.projectId}}` })}>${setting('CreatedVersion', 'TeamSync')}${setting('CreationDate', timestamp)}${setting('Creator', 'TeamSync')}${setting('LastSaved', timestamp)}${setting('Modifier', 'TeamSync')}${setting('DPi', 1)}${setting('ScreenWidth', 1920)}${setting('ScreenHeight', 1080)}${setting('CalendarUID', 1)}${setting('MinutesPerDay', 480)}${setting('MinutesPerWeek', 3360)}${setting('DaysPerMonth', 30)}${setting('DateFormat', 'yyyy/MM/dd')}${setting('GanttViewSplitterRate', 0.7)}${setting('m_isShowSpecificTime', 0)}<GanttOption>${setting('ProjectName', context.planName ? `${context.projectName} · ${context.planName}` : context.projectName)}${setting('WorkDay', '1;1;1;1;1;1;1')}${setting('MajorUnit', 3)}${setting('MinorUnit', 0)}${setting('ProjectUnit', 7)}${setting('BaselineCost', 0)}${setting('StartDate', seconds(starts[0] || null))}${setting('FinishDate', seconds(ends.at(-1) || null, true))}${setting('StartTime', 28800)}${setting('FinishTime', 57600)}${setting('UnitWidth', 100)}${setting('AutoZoom', 1)}${setting('Auto', 0)}${setting('ThemeIndex', 0)}</GanttOption><RowColumn><RowHeightList RowHeight="32"/><ColumnList>${columns}</ColumnList></RowColumn><TaskList>${tasks}</TaskList><ResourceInfo>${resources}</ResourceInfo>${calendar}<WaterMark Type="None"/><lineStyleInformation line_roundsize="0" line_width="1" line_Color="#000000" line_index="0"/></Document>`
  return zipSync(
    {
      'document.xml': strToU8(document),
      'page/page.xml': strToU8(`${declaration}<Page/>`),
      'rels/page_rels.xml': strToU8(`${declaration}<Relationships/>`),
    },
    { level: 6 },
  )
}
