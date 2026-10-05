import { get, post, put } from '../../shared/http'

export interface Allocation {
  itemId: string
  itemKey: string
  title: string
  type: 'TASK' | 'BUG'
  status: string
  subsystemId: string | null
  ownerId: string | null
  userId: string
  workDate: string
  hours: number
}
export interface ScheduleVersion {
  versionNo: number
  reason: string
  conflictReason: string
  publishedBy: string
  publishedAt: string
}
export interface WeekSchedule {
  weekStart: string
  draftRevision: number
  publishedVersion: number
  canManage: boolean
  canEdit: boolean
  draft: Allocation[]
  published: Allocation[]
  history: ScheduleVersion[]
}
export interface CapacityDay {
  userId: string
  displayName: string
  workDate: string
  baseHours: number
  baseOverrideHours: number | null
  leaveHours: number
  reservedHours: number
  availableHours: number
  visibleProjectHours: number
  otherHours: number
  totalHours: number
  overloaded: boolean
  revision: number | null
}
export interface ScheduleConflict {
  code: string
  userId: string | null
  itemId: string | null
  workDate: string | null
  plannedHours: number | null
  availableHours: number | null
}
export interface PublishResult {
  version: number
  conflicts: ScheduleConflict[]
  publishedAt: string
}
export interface SchedulePublishPreview {
  draftRevision: number
  publishedVersion: number
  dateFrom: string
  dateTo: string
  previewToken: string
  changes: {
    itemId: string
    itemKey: string
    title: string
    userId: string
    userName: string
    workDate: string
    beforeHours: number
    afterHours: number
    kind: 'ADDED' | 'CHANGED' | 'REMOVED'
  }[]
  conflicts: ScheduleConflict[]
}
export interface ScheduleSettings {
  weekdayHours: number
  weekendHours: number
  revision: number
}
const path = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/schedule`
export const previewSchedule = (projectId: string) =>
  get<SchedulePublishPreview>(`${path(projectId)}/publish-preview`)
export const getSchedule = (projectId: string, weekStart: string) =>
  get<WeekSchedule>(`${path(projectId)}?weekStart=${encodeURIComponent(weekStart)}`)
export const editDraft = (
  projectId: string,
  body: { revision: number; itemId: string; userId: string; workDate: string; hours: number },
) => put<WeekSchedule>(`${path(projectId)}/draft`, body)
export const publishSchedule = (
  projectId: string,
  body: { revision: number; reason: string; conflictReason: string; previewToken?: string },
) => post<PublishResult>(`${path(projectId)}/publish`, body)
export const getCapacity = (projectId: string, weekStart: string) =>
  get<CapacityDay[]>(`${path(projectId)}/capacity?weekStart=${encodeURIComponent(weekStart)}`)
export const updateCapacity = (
  projectId: string,
  userId: string,
  date: string,
  body: { revision: number | null; baseHours: number | null; leaveHours: number; reservedHours: number },
) => put<CapacityDay>(`${path(projectId)}/capacity/${encodeURIComponent(userId)}/${date}`, body)
export const getScheduleSettings = () => get<ScheduleSettings>('/planning/settings')
export const updateScheduleSettings = (body: ScheduleSettings) =>
  put<ScheduleSettings>('/planning/settings', body)
