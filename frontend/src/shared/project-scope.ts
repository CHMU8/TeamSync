import type { RouteLocationNormalizedLoaded } from 'vue-router'

export function projectScope(
  route: Pick<RouteLocationNormalizedLoaded, 'params' | 'query'>,
): string | null | undefined {
  if (typeof route.params.subsystemId === 'string') return route.params.subsystemId
  const value = route.query.subsystemId
  return typeof value === 'string' ? (value === 'PUBLIC' || value === '' ? null : value) : undefined
}
export const scopeQuery = (scope: string | null | undefined) =>
  scope === undefined ? {} : { subsystemId: scope || 'PUBLIC' }
export const inScope = (subsystemId: string | null, scope: string | null | undefined) =>
  scope === undefined || subsystemId === scope

export function safeWorkspaceReturn(value: unknown, projectId: string): string | null {
  if (typeof value !== 'string' || !value.startsWith('/')) return null
  const url = new URL(value, 'https://teamsync.invalid')
  if (url.origin !== 'https://teamsync.invalid') return null
  const base = `/projects/${encodeURIComponent(projectId)}`
  const allowed = [
    '/search',
    `${base}/work-items`,
    `${base}/board`,
    `${base}/documents`,
    `${base}/plan/timeline`,
    `${base}/plan/workload`,
  ]
  const releaseBase = `${base}/releases`
  const releasePath =
    url.pathname.startsWith(`${releaseBase}/`) &&
    /^[A-Za-z0-9-]{1,64}$/.test(url.pathname.slice(releaseBase.length + 1))
  return allowed.includes(url.pathname) || url.pathname === releaseBase || releasePath
    ? `${url.pathname}${url.search}`
    : null
}

export function workspaceReturnLabel(path: string, fallback = '返回工作项列表') {
  if (path.startsWith('/my-work')) return '返回我的工作'
  if (path.startsWith('/search')) return '返回搜索结果'
  const url = new URL(path, 'https://teamsync.invalid')
  if (/\/releases\/[^/]+$/.test(url.pathname)) return '返回发布清单'
  if (url.pathname.endsWith('/releases')) return '返回交付版本'
  if (url.pathname.endsWith('/board')) return '返回任务看板'
  if (url.pathname.endsWith('/documents')) return '返回资料中心'
  if (url.pathname.endsWith('/plan/timeline')) return '返回任务时间线'
  if (url.pathname.endsWith('/plan/workload')) return '返回人员负荷'
  return fallback
}
export function projectSummaryReturn(value: unknown): string | null {
  if (typeof value !== 'string' || !value.startsWith('/')) return null
  const url = new URL(value, 'https://teamsync.invalid')
  if (url.origin !== 'https://teamsync.invalid' || !/^\/projects\/[A-Za-z0-9-]{1,64}$/.test(url.pathname))
    return null
  const query = new URLSearchParams()
  if (url.searchParams.get('summaryScope') === 'self') query.set('summaryScope', 'self')
  else query.set('summaryScope', 'descendants')
  return `${url.pathname}?${query}`
}
