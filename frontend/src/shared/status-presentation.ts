export const statusTones = {
  slate: ['#526176', '#f0f3f8', '#d7dee8'],
  violet: ['#6d40b5', '#f3edff', '#dcccfa'],
  blue: ['#175fc2', '#edf4ff', '#bed5fc'],
  rose: ['#b42350', '#fff0f4', '#f7c3d2'],
  indigo: ['#4445b4', '#f0f0ff', '#ccccf4'],
  purple: ['#8640a0', '#f8effb', '#e6c8ef'],
  teal: ['#05776a', '#eaf8f5', '#b5e1d7'],
  amber: ['#965600', '#fff7e6', '#f0d397'],
  green: ['#217442', '#ecf9ef', '#b8dfc3'],
  cyan: ['#066e87', '#eaf9fc', '#ade0eb'],
  orange: ['#ab471d', '#fff1e9', '#f4c4aa'],
  emerald: ['#136c52', '#e4f7ee', '#aad8c5'],
  olive: ['#586e17', '#f4f8e8', '#d3e3a4'],
  draft: ['#75617e', '#f5f0f7', '#dfd1e6'],
  cancelled: ['#7a5662', '#f7f0f2', '#dac5cd'],
  sand: ['#6e5c45', '#f6f1ea', '#dfd2bf'],
  red: ['#b72828', '#fff0ee', '#f4c0b8'],
  steel: ['#405798', '#eff3fc', '#c4cfed'],
} as const
type Tone = keyof typeof statusTones
type Definition = readonly [label: string, tone: Tone]
export const statusDefinitions = {
  'resource-type': {
    PROJECT: ['项目', 'violet'],
    WORK: ['工作项', 'blue'],
    DOCUMENT: ['资料', 'cyan'],
    RELEASE: ['交付版本', 'green'],
  },
  'work-type': { REQUIREMENT: ['需求', 'violet'], TASK: ['任务', 'blue'], BUG: ['BUG', 'rose'] },
  'work-status': {
    DRAFT: ['草稿', 'draft'],
    IN_REVIEW: ['待评审', 'purple'],
    CONFIRMED: ['已确认', 'teal'],
    TODO: ['待处理', 'indigo'],
    IN_PROGRESS: ['进行中', 'blue'],
    IN_ACCEPTANCE: ['待验收', 'amber'],
    DONE: ['已完成', 'green'],
    CANCELLED: ['已取消', 'cancelled'],
    NEW: ['未修复', 'rose'],
    TRIAGE: ['待分派', 'steel'],
    FIXING: ['修复中', 'orange'],
    VERIFYING: ['待测试', 'cyan'],
    READY_TO_DEPLOY: ['待部署', 'olive'],
    CLOSED: ['已关闭', 'emerald'],
    REOPENED: ['重新打开', 'red'],
    WONT_FIX: ['不处理', 'sand'],
  },
  'project-status': {
    PLANNING: ['筹备中', 'violet'],
    ACTIVE: ['进行中', 'blue'],
    PAUSED: ['已暂停', 'amber'],
    COMPLETED: ['已完成', 'green'],
    ARCHIVED: ['已归档', 'slate'],
  },
  priority: {
    0: ['P0 · 最高', 'red'],
    1: ['P1 · 高', 'orange'],
    2: ['P2 · 中', 'blue'],
    3: ['P3 · 低', 'slate'],
  },
  'document-status': {
    DRAFT: ['草稿', 'amber'],
    PUBLISHED: ['已发布', 'green'],
    CHANGED: ['有新草稿', 'violet'],
  },
  'release-status': {
    PLANNED: ['计划中', 'violet'],
    READY: ['待发布', 'amber'],
    RELEASED: ['已发布', 'green'],
  },
  'todo-status': { OPEN: ['待处理', 'amber'], DONE: ['已完成', 'green'], CANCELLED: ['已取消', 'slate'] },
  'read-state': { UNREAD: ['未读', 'blue'], READ: ['已读', 'slate'] },
  'plan-status': {
    NOT_STARTED: ['未开始', 'slate'],
    IN_PROGRESS: ['进行中', 'blue'],
    PAUSED: ['已暂停', 'amber'],
    DONE: ['已完成', 'green'],
  },
  severity: {
    BLOCKER: ['阻断', 'red'],
    CRITICAL: ['严重', 'orange'],
    MAJOR: ['主要', 'amber'],
    MINOR: ['轻微', 'cyan'],
  },
  risk: { BLOCKED: ['阻塞', 'red'], OVERDUE: ['逾期', 'orange'] },
} satisfies Record<string, Record<string, Definition>>
export type StatusKind = keyof typeof statusDefinitions
export function statusPresentation(kind: StatusKind, value: string | number) {
  const definitions = statusDefinitions[kind] as Record<string, Definition>
  const [label, tone] = definitions[String(value)] || ([String(value) || '未设置', 'slate'] as const)
  const [color, background, border] = statusTones[tone]
  return {
    label,
    tone,
    style: { '--badge-color': color, '--badge-background': background, '--badge-border': border },
  }
}
export function localDay() {
  const date = new Date()
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}
export function workIsOverdue(item: { status: string; targetDate: string | null }, today = localDay()) {
  return (
    !!item.targetDate &&
    item.targetDate < today &&
    !['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(item.status)
  )
}
