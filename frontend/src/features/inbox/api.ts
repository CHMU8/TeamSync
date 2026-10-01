import { get, post } from '../../shared/http'
import type { Page } from '../projects/api'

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
  unreadNotifications: number
  openTodos: number
  unreadWorkNotifications: number
  unreadScheduleNotifications: number
}
export const inboxPendingCount = (counts: InboxCounts) =>
  counts.openTodos +
  counts.unreadNotifications +
  counts.unreadWorkNotifications +
  counts.unreadScheduleNotifications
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
  itemKey: string
  itemTitle: string
  itemType: string
  eventType: 'ASSIGNED' | 'VERIFY' | 'COMMENT' | 'MENTION' | 'STATUS'
  createdAt: string
  readAt: string | null
}
export const getInboxCounts = () => get<InboxCounts>('/inbox/counts')
export const listNotifications = (page = 1) =>
  get<Page<Notification>>(`/inbox/notifications?page=${page}&size=20`)
export const markNotificationRead = (id: string) =>
  post<void>(`/inbox/notifications/${encodeURIComponent(id)}/read`)
export const listTodos = (status: 'OPEN' | 'DONE' | 'CANCELLED' = 'OPEN', page = 1) =>
  get<Page<Todo>>(`/inbox/todos?status=${status}&page=${page}&size=20`)
export const completeTodo = (id: string) => post<void>(`/inbox/todos/${encodeURIComponent(id)}/complete`)
export const listWorkNotifications = (page = 1) =>
  get<Page<WorkNotification>>(`/inbox/work-notifications?page=${page}&size=20`)
export const markWorkNotificationRead = (id: string) =>
  post<void>(`/inbox/work-notifications/${encodeURIComponent(id)}/read`)
export const listScheduleNotifications = (page = 1) =>
  get<Page<ScheduleNotification>>(`/inbox/schedule-notifications?page=${page}&size=20`)
export const markScheduleNotificationRead = (id: string) =>
  post<void>(`/inbox/schedule-notifications/${encodeURIComponent(id)}/read`)
