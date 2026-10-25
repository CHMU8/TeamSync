export type PlanView = 'timeline' | 'workload'
export type PersonalView = 'work' | 'todos' | 'updates'
export type NotificationChannel = 'notifications' | 'work' | 'schedule' | 'project'
type Query = Record<string, unknown>

export const projectPlanPath = (projectId: string, view: PlanView = 'timeline') =>
  `/projects/${encodeURIComponent(projectId)}/plan/${view}`
export const personalView = (value: unknown): PersonalView =>
  value === 'todos' || value === 'updates' ? value : 'work'
export const notificationChannel = (value: unknown): NotificationChannel =>
  value === 'work' || value === 'schedule' || value === 'project' ? value : 'notifications'
export const workspacePage = (value: unknown): number => {
  const page = typeof value === 'string' ? Number(value) : 1
  return Number.isSafeInteger(page) && page > 0 && page <= 1_000_000 ? page : 1
}
export function personalPath(view: PersonalView = 'work', query: Query = {}) {
  const params = new URLSearchParams({ tab: view })
  if (view === 'updates') {
    params.set('channel', notificationChannel(query.channel))
    if (typeof query.projectId === 'string' && query.projectId)
      params.set('projectId', query.projectId.slice(0, 200))
    if (query.readState === 'unread' || query.readState === 'read') params.set('readState', query.readState)
  }
  if (view === 'todos' && (query.status === 'DONE' || query.status === 'CANCELLED'))
    params.set('status', query.status)
  if (view === 'work') {
    for (const key of ['mode', 'state', 'projectId', 'type', 'status', 'risk', 'q']) {
      const value = query[key]
      if (typeof value === 'string' && value) params.set(key, value.slice(0, 200))
    }
  }
  const page = workspacePage(query.page)
  if (page > 1) params.set('page', String(page))
  return `/my-work?${params}`
}
export function legacyInboxPath(query: Query = {}) {
  const tab = query.tab
  return tab === 'notifications' || tab === 'work' || tab === 'schedule'
    ? personalPath('updates', { ...query, channel: tab })
    : personalPath('todos', query)
}
export function personalReturnPath(value: unknown): string | null {
  if (typeof value !== 'string') return null
  if (value === '/work-items/mine') return personalPath('work')
  if (!/^\/my-work(?:\?|$)/.test(value)) return null
  const url = new URL(value, 'https://teamsync.invalid')
  if (url.pathname !== '/my-work' || url.origin !== 'https://teamsync.invalid') return null
  return personalPath(personalView(url.searchParams.get('tab')), Object.fromEntries(url.searchParams))
}
