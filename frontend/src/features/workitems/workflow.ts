import type { ProjectMember } from '../projects/api'
import { emptyWorkInput, workStatusLabel } from './api'
import type { WorkSummary, WorkType } from './api'

const statuses: Record<WorkType, string[]> = {
  REQUIREMENT: ['DRAFT', 'IN_REVIEW', 'CONFIRMED', 'IN_PROGRESS', 'IN_ACCEPTANCE', 'DONE', 'CANCELLED'],
  TASK: ['TODO', 'IN_PROGRESS', 'IN_ACCEPTANCE', 'DONE', 'CANCELLED'],
  BUG: ['NEW', 'FIXING', 'VERIFYING', 'READY_TO_DEPLOY', 'CLOSED'],
}
export const workStatuses = (type: string) =>
  statuses[type as WorkType] || [...new Set(Object.values(statuses).flat())]

export const creationTypes = (roles: string[]): WorkType[] =>
  roles.some((role) => ['PRODUCT', 'MANAGER'].includes(role))
    ? ['REQUIREMENT', 'TASK', 'BUG']
    : ['TASK', 'BUG']
export function preferredCreationType(roles: string[], context = ''): WorkType {
  if (creationTypes(roles).includes(context as WorkType)) return context as WorkType
  if (roles.includes('PRODUCT') && !roles.some((role) => ['DEVELOPMENT', 'MANAGER'].includes(role)))
    return 'REQUIREMENT'
  if (roles.includes('TEST') && !roles.some((role) => ['DEVELOPMENT', 'MANAGER'].includes(role))) return 'BUG'
  return 'TASK'
}
export const creationLabel = (type: WorkType) =>
  ({ REQUIREMENT: '新建需求', TASK: '新建任务', BUG: '提交 BUG' })[type]

export const canAssignWork = (type: WorkType, roles: string[]) =>
  roles.includes('MANAGER') ||
  (type === 'REQUIREMENT' && roles.includes('PRODUCT')) ||
  (type === 'TASK' && roles.length > 0) ||
  (type === 'BUG' && roles.some((role) => ['TEST', 'DEVELOPMENT'].includes(role)))

export function canAssignMember(type: WorkType, purpose: 'owner' | 'reviewer', member: ProjectMember) {
  if (!member.enabled) return false
  const roles =
    type === 'REQUIREMENT'
      ? ['PRODUCT', 'MANAGER']
      : type === 'BUG'
        ? [purpose === 'owner' ? 'DEVELOPMENT' : 'TEST', 'MANAGER']
        : null
  return !roles || member.roles.some((role) => roles.includes(role))
}

export function taskFromParent(parent: WorkSummary) {
  return workFromParent(parent, 'TASK')
}

export function workFromParent(parent: WorkSummary, type: 'TASK' | 'BUG') {
  return {
    ...emptyWorkInput(type, parent.subsystemId, parent.id),
    priority: parent.priority,
    targetDate: type === 'TASK' ? parent.targetDate : null,
    targetVersion: parent.targetVersion || '',
  }
}

export function transitionLabel(from: string, to: string) {
  if (to === 'NEW') return from === 'VERIFYING' ? '测试退回' : '重新打开'
  if (to === 'IN_PROGRESS') return from === 'IN_ACCEPTANCE' ? '验收退回' : '开始处理'
  if (to === 'DRAFT') return '评审退回'
  return (
    (
      {
        IN_REVIEW: '提交评审',
        CONFIRMED: '确认需求',
        IN_ACCEPTANCE: '提交验收',
        DONE: '验收通过',
        TRIAGE: '确认缺陷',
        FIXING: '开始修复',
        VERIFYING: '提交测试',
        READY_TO_DEPLOY: '测试通过，待部署',
        CLOSED: '确认部署并关闭',
        REOPENED: from === 'VERIFYING' ? '验证不通过' : '重新打开',
        WONT_FIX: '不处理',
        CANCELLED: '取消工作项',
      } as Record<string, string>
    )[to] || workStatusLabel(to)
  )
}

export const workHistoryLabel = (action: string) =>
  (
    ({
      CREATED: '创建工作项',
      CLAIMED: '接单成为负责人',
      BUG_EVIDENCE_SUPPLEMENTED: '补录历史 BUG 证据',
      DELIVERY_VERSION_ASSIGNED: '调整交付版本',
      DELIVERY_VERSION_REMOVED: '移出交付版本',
      UPDATED: '更新内容或指派',
      STATUS_CHANGED: '变更状态',
      BLOCKED: '标记阻塞',
      UNBLOCKED: '解除阻塞',
      DOCUMENT_LINKED: '关联资料',
      DEPENDENCY_ADDED: '添加前置依赖',
      ATTACHMENT_ADDED: '添加附件',
    }) as Record<string, string>
  )[action] || action

export function workNextStep(item: WorkSummary, reviewer: string) {
  if (item.blocked)
    return ['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(item.status)
      ? '当前工作项已结束，但仍有阻塞标记；请由负责人或项目经理确认后解除，以免影响交付检查。'
      : '当前工作受阻，请先沟通阻塞原因，解决后由负责人或项目经理解除阻塞。'
  if (item.type === 'REQUIREMENT' && item.status === 'DRAFT')
    return '完善需求内容后提交评审，由产品或项目经理确认需求。'
  if (item.status === 'IN_REVIEW') return '等待产品或项目经理评审需求。'
  if (item.status === 'IN_ACCEPTANCE')
    return `等待${item.reviewerId ? reviewer : item.type === 'REQUIREMENT' ? '产品或项目经理' : '项目经理'}验收；通过后完成，退回后继续处理。`
  if (item.status === 'VERIFYING') return `等待${item.reviewerId ? reviewer : '测试或项目经理'}回归验证。`
  if (item.status === 'READY_TO_DEPLOY') return '测试已通过，等待负责人或项目经理确认部署后关闭。'
  if (['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(item.status))
    return '当前工作项已结束，可查看交付内容和操作记录。'
  if (!item.ownerId) return '尚未指派负责人；请由项目经理分派，具备相应岗位权限的成员也可接单。'
  if (item.status === 'CONFIRMED') return '需求已确认，可拆分任务；准备实施时由负责人或项目经理开始处理。'
  if (item.status === 'TODO') return '负责人确认任务内容后开始处理，完成后提交验收。'
  return item.type === 'BUG'
    ? '负责人修复后提交验证，填写修复说明和可验证版本。'
    : `负责人完成工作后提交验收，由${item.reviewerId ? reviewer : item.type === 'TASK' ? '项目经理' : '产品或项目经理'}确认交付结果。`
}
