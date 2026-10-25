import { get, post } from '../../shared/http'
import type { Page } from '../projects/api'
import type { NotificationChannel } from '../../shared/workspace-navigation'

export interface Notification {
  id: string
  projectId: string
  projectKey: string
  documentId: string
  documentTitle: string
  versionId: string
  versionLabel: string
  commentId: string | null
  eventType: 'PUBLISHED' | 'MENTION' | 'REPLY'
  createdAt: string
  readAt: string | null
}
export interface Todo {
  id: string
  projectId: string
  projectKey: string
  documentId: string
  documentTitle: string
  versionId: string
  versionLabel: string
  commentId: string | null
  kind: 'VERSION_CONFIRM' | 'MENTION'
  status: 'OPEN' | 'DONE' | 'CANCELLED'
  createdAt: string
  completedAt: string | null
}
export interface InboxCounts {
  unreadProjectNotifications?: number
  unreadNotifications: number
  openTodos: number
  unreadWorkNotifications: number
  unreadScheduleNotifications: number
}
export const inboxPendingCount = (counts: InboxCounts) =>
  counts.openTodos +
  counts.unreadNotifications +
  counts.unreadWorkNotifications +
  counts.unreadScheduleNotifications +
  (counts.unreadProjectNotifications || 0)
export function announceInboxChange() {
  globalThis.dispatchEvent(new Event('teamsync:inbox-changed'))
}
export interface ScheduleNotification {
  id: string
  projectId: string
  projectKey: string
  versionNo: number
  createdAt: string
  readAt: string | null
}
export interface WorkNotification {
  id: string
  projectId: string
  projectKey: string
  itemId: string
  workNumber?: number
  itemKey: string
  itemTitle: string
  itemType: string
  eventType: 'ASSIGNED' | 'VERIFY' | 'COMMENT' | 'MENTION' | 'STATUS' | 'NEEDS_ASSIGNMENT' | 'OWNER_CHANGED'
  createdAt: string
  readAt: string | null
}
export const getInboxCounts = () => get<InboxCounts>('/inbox/counts')
export interface NotificationFilters {
  projectId?: string
  readState?: 'all' | 'unread' | 'read'
}
function noticeQuery(page: number, filters: NotificationFilters) {
  const query = new URLSearchParams({ page: String(page), size: '20' })
  if (filters.projectId) query.set('projectId', filters.projectId)
  if (filters.readState && filters.readState !== 'all') query.set('readState', filters.readState)
  return query.toString()
}
export const listNotifications = (page = 1, filters: NotificationFilters = {}) =>
  get<Page<Notification>>(`/inbox/notifications?${noticeQuery(page, filters)}`)
export const markNotificationRead = (id: string) =>
  post<void>(`/inbox/notifications/${encodeURIComponent(id)}/read`)
export const listTodos = (
  status: 'OPEN' | 'DONE' | 'CANCELLED' = 'OPEN',
  page = 1,
  filters: { projectId?: string; documentId?: string; versionId?: string; kind?: Todo['kind'] } = {},
) => {
  const query = new URLSearchParams({ status, page: String(page), size: '20' })
  for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
  return get<Page<Todo>>(`/inbox/todos?${query}`)
}
export const completeTodo = (id: string) => post<void>(`/inbox/todos/${encodeURIComponent(id)}/complete`)
export const listWorkNotifications = (page = 1, filters: NotificationFilters = {}) =>
  get<Page<WorkNotification>>(`/inbox/work-notifications?${noticeQuery(page, filters)}`)
export const markWorkNotificationRead = (id: string) =>
  post<void>(`/inbox/work-notifications/${encodeURIComponent(id)}/read`)
export const listScheduleNotifications = (page = 1, filters: NotificationFilters = {}) =>
  get<Page<ScheduleNotification>>(`/inbox/schedule-notifications?${noticeQuery(page, filters)}`)
export const markScheduleNotificationRead = (id: string) =>
  post<void>(`/inbox/schedule-notifications/${encodeURIComponent(id)}/read`)
export const markNotificationsRead = (channel: NotificationChannel, ids: string[]) => {
  const kind = {
    notifications: 'notifications',
    work: 'work-notifications',
    schedule: 'schedule-notifications',
    project: 'project-notifications',
  }[channel]
  return post<{ updated: number }>(`/inbox/${kind}/read-batch`, { ids })
}

export interface ProjectNotification {
  id: string
  projectId: string
  projectKey: string
  projectName: string
  requestId: string
  requestStatus: string
  eventType: string
  createdAt: string
  readAt: string | null
}
export const listProjectNotifications = (page = 1, filters: NotificationFilters = {}) =>
  get<Page<ProjectNotification>>(`/inbox/project-notifications?${noticeQuery(page, filters)}`)
export const markProjectNotificationRead = (id: string) =>
  post<void>(`/inbox/project-notifications/${encodeURIComponent(id)}/read`)
